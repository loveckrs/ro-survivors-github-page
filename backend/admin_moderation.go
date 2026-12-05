package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed admin_moderation_schema.sql
var adminModerationDDL string

func adminModerationSchema(db *sql.DB) error {
	for _, table := range []string{"moderation_accounts", "moderation_notices", "moderation_audit"} {
		var exists int
		if e := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?", table).Scan(&exists); e != nil {
			return e
		}
		if exists != 0 {
			continue
		}
		found := false
		for _, stmt := range strings.Split(adminModerationDDL, ";") {
			if i := strings.Index(stmt, "CREATE TABLE IF NOT EXISTS "+table+" ("); i >= 0 {
				if _, e := db.Exec(stmt[i:]); e != nil {
					return fmt.Errorf("建立管理資料表 %s 失敗: %w", table, e)
				}
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("缺少管理資料表定義 %s", table)
		}
	}
	return nil
}

type maintenanceNotice struct {
	State   string `json:"state"`
	Message string `json:"message"`
	At      int64  `json:"at,omitempty"`
}

type gameplayState struct {
	Banned, Muted, Maintenance bool
	BanUntil, MuteUntil        int64
}

func serverMaintenance(ctx context.Context, db *sql.DB) (maintenanceNotice, error) {
	n := maintenanceNotice{State: "ok"}
	// Expiry is an effective state, not a scheduled mutation. Retain the
	// published notice and audit history, and use the database clock on every
	// read so a restart cannot revive an expired warning.
	e := db.QueryRowContext(ctx, `SELECT state,message,
  COALESCE(TIMESTAMPDIFF(MICROSECOND,'1970-01-01 00:00:00',announced_at) DIV 1000,0)
  FROM moderation_notices WHERE id=1 AND (state<>'warn' OR announced_at>UTC_TIMESTAMP(3))`).Scan(&n.State, &n.Message, &n.At)
	if errors.Is(e, sql.ErrNoRows) {
		return n, nil
	}
	return n, e
}

// Until values are measured in Unix milliseconds (zero is permanent when
// the corresponding flag is true). The database clock governs expiration.
func accountModeration(ctx context.Context, db *sql.DB, id uint64) (gameplayState, error) {
	p := gameplayState{}
	if id == 0 {
		return p, nil
	}
	e := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(kind='ban'),0),
  COALESCE(MAX(IF(kind='ban',TIMESTAMPDIFF(MICROSECOND,'1970-01-01 00:00:00',expires_at) DIV 1000,NULL)),0),
  COALESCE(MAX(kind='mute'),0),
  COALESCE(MAX(IF(kind='mute',TIMESTAMPDIFF(MICROSECOND,'1970-01-01 00:00:00',expires_at) DIV 1000,NULL)),0)
  FROM moderation_accounts WHERE account_id=? AND (expires_at IS NULL OR expires_at>UTC_TIMESTAMP(3))`, id).
		Scan(&p.Banned, &p.BanUntil, &p.Muted, &p.MuteUntil)
	return p, e
}

func gameplayPolicy(ctx context.Context, db *sql.DB, id uint64) (gameplayState, error) {
	p, e := accountModeration(ctx, db, id)
	if e != nil {
		return p, e
	}
	n, e := serverMaintenance(ctx, db)
	p.Maintenance = n.State == "maintenance"
	return p, e
}

type adminAccount struct {
	ID                    uint64
	Name                  string
	CreatedAt             time.Time
	Banned, Muted         bool
	BanUntil, MuteUntil   *time.Time
	BanReason, MuteReason string
}

func (a *localAdmin) accounts(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	term := strings.TrimSpace(r.URL.Query().Get("q"))
	if !isAdminText(term, 64, true) {
		failure(w, 400, "bad")
		return
	}
	id, _ := strconv.ParseUint(term, 10, 64)
	// LOCATE treats operator input literally (no search wildcards).
	rows, e := a.db.QueryContext(ctx, `SELECT a.id,a.name,a.created_at,b.account_id IS NOT NULL,b.expires_at,
  COALESCE(b.reason,''),m.account_id IS NOT NULL,m.expires_at,COALESCE(m.reason,'') FROM accounts a
  LEFT JOIN moderation_accounts b ON b.account_id=a.id AND b.kind='ban' AND (b.expires_at IS NULL OR b.expires_at>UTC_TIMESTAMP(3))
  LEFT JOIN moderation_accounts m ON m.account_id=a.id AND m.kind='mute' AND (m.expires_at IS NULL OR m.expires_at>UTC_TIMESTAMP(3))
  WHERE ?='' OR a.id=? OR LOCATE(?,a.name)>0 OR EXISTS(
   SELECT 1 FROM character_names WHERE owner_key=CONCAT('a:',a.id) AND LOCATE(?,name)>0)
  ORDER BY a.id DESC LIMIT 100`, term, id, term, term)
	if e != nil {
		failure(w, 503, "database")
		return
	}
	defer rows.Close()
	out := make([]adminAccount, 0)
	for rows.Next() {
		var row adminAccount
		if e = rows.Scan(&row.ID, &row.Name, &row.CreatedAt, &row.Banned, &row.BanUntil, &row.BanReason, &row.Muted, &row.MuteUntil, &row.MuteReason); e != nil {
			failure(w, 500, "database")
			return
		}
		out = append(out, row)
	}
	if rows.Err() != nil {
		failure(w, 500, "database")
		return
	}
	reply(w, 200, out)
}

func readAdminJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		failure(w, 400, "bad")
		return false
	}
	return true
}

func isAdminText(s string, max int, emptyOK bool) bool {
	if s == "" {
		return emptyOK
	}
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max {
		return false
	}
	for _, c := range s {
		if unicode.IsControl(c) && c != '\n' && c != '\t' {
			return false
		}
	}
	return true
}

const adminSanctionMaxMinutes = 365 * 24 * 60

type adminSanctionRequest struct {
	Reason  string `json:"reason"`
	Minutes int    `json:"minutes"`
}

func (a *localAdmin) sanction(w http.ResponseWriter, r *http.Request) {
	id, ok := adminRunID(r)
	action := r.PathValue("action")
	if !ok || !(action == "ban" || action == "unban" || action == "mute" || action == "unmute") {
		failure(w, 400, "bad")
		return
	}
	var req adminSanctionRequest
	if !readAdminJSON(w, r, &req) {
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	remove := strings.HasPrefix(action, "un")
	if !isAdminText(req.Reason, 300, false) || req.Minutes < 0 || req.Minutes > adminSanctionMaxMinutes || remove && req.Minutes != 0 {
		failure(w, 400, "bad")
		return
	}
	kind := strings.TrimPrefix(action, "un")
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	tx, e := a.db.BeginTx(ctx, nil)
	if e != nil {
		failure(w, 503, "database")
		return
	}
	defer tx.Rollback()
	var name string
	if e = tx.QueryRowContext(ctx, "SELECT name FROM accounts WHERE id=? FOR UPDATE", id).Scan(&name); e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			failure(w, 404, "accountMissing")
		} else {
			failure(w, 500, "database")
		}
		return
	}
	if remove {
		result, e := tx.ExecContext(ctx, "DELETE FROM moderation_accounts WHERE account_id=? AND kind=? AND (expires_at IS NULL OR expires_at>UTC_TIMESTAMP(3))", id, kind)
		if e != nil {
			failure(w, 500, "database")
			return
		}
		if count, e := result.RowsAffected(); e != nil || count != 1 {
			failure(w, 409, "conflict")
			return
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO moderation_audit(account_id,account_name,action,reason) VALUES(?,?,?,?)", id, name, action, req.Reason)
		if e != nil {
			failure(w, 500, "database")
			return
		}
	} else {
		_, e = tx.ExecContext(ctx, `INSERT INTO moderation_accounts(account_id,kind,reason,expires_at)
   VALUES(?,?,?,IF(?=0,NULL,UTC_TIMESTAMP(3)+INTERVAL ? MINUTE))
   ON DUPLICATE KEY UPDATE reason=VALUES(reason),expires_at=VALUES(expires_at)`, id, kind, req.Reason, req.Minutes, req.Minutes)
		if e != nil {
			failure(w, 500, "database")
			return
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO moderation_audit(account_id,account_name,action,reason,expires_at)
   SELECT account_id,?,?,reason,expires_at FROM moderation_accounts WHERE account_id=? AND kind=?`, name, action, id, kind)
		if e != nil {
			failure(w, 500, "database")
			return
		}
	}
	if tx.Commit() != nil {
		failure(w, 500, "database")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}

type adminModerationAudit struct {
	ID                      uint64
	AccountID               *uint64
	AccountName             *string
	Action, Reason, Message string
	ExpiresAt               *time.Time
	CreatedAt               time.Time
}

func (a *localAdmin) moderationAudit(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	rows, e := a.db.QueryContext(ctx, `SELECT id,account_id,account_name,action,reason,message,expires_at,created_at
  FROM moderation_audit ORDER BY id DESC LIMIT 100`)
	if e != nil {
		failure(w, 503, "database")
		return
	}
	defer rows.Close()
	out := make([]adminModerationAudit, 0)
	for rows.Next() {
		var row adminModerationAudit
		if e = rows.Scan(&row.ID, &row.AccountID, &row.AccountName, &row.Action, &row.Reason, &row.Message, &row.ExpiresAt, &row.CreatedAt); e != nil {
			failure(w, 500, "database")
			return
		}
		out = append(out, row)
	}
	if rows.Err() != nil {
		failure(w, 500, "database")
		return
	}
	reply(w, 200, out)
}

type adminNoticeRequest struct {
	State   string `json:"state"`
	Message string `json:"message"`
	Reason  string `json:"reason"`
	At      int64  `json:"at,omitempty"`
}

func (a *localAdmin) notice(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	n, e := serverMaintenance(ctx, a.db)
	if e != nil {
		failure(w, 503, "database")
		return
	}
	reply(w, 200, n)
}

func (a *localAdmin) setNotice(w http.ResponseWriter, r *http.Request) {
	var req adminNoticeRequest
	if !readAdminJSON(w, r, &req) {
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	req.Reason = strings.TrimSpace(req.Reason)
	now := time.Now()
	if !isAdminText(req.Reason, 300, false) || !isAdminText(req.Message, 750, req.State == "ok") ||
		!(req.State == "ok" || req.State == "info" || req.State == "warn" || req.State == "maintenance") ||
		req.State == "warn" && (req.At <= now.UnixMilli() || req.At > now.Add(30*24*time.Hour).UnixMilli()) ||
		req.State != "warn" && req.At != 0 {
		failure(w, 400, "bad")
		return
	}
	if req.State == "ok" && (req.Message != "" || req.At != 0) {
		failure(w, 400, "bad")
		return
	}
	var at *time.Time
	if req.At > 0 {
		v := time.UnixMilli(req.At).UTC()
		at = &v
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	tx, e := a.db.BeginTx(ctx, nil)
	if e != nil {
		failure(w, 503, "database")
		return
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `INSERT INTO moderation_notices(id,state,message,announced_at) VALUES(1,?,?,?)
  ON DUPLICATE KEY UPDATE state=VALUES(state),message=VALUES(message),announced_at=VALUES(announced_at),updated_at=UTC_TIMESTAMP(3)`, req.State, req.Message, at); e != nil {
		failure(w, 500, "database")
		return
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO moderation_audit(action,reason,message,expires_at) VALUES(?,?,?,?)", "notice_"+req.State, req.Reason, req.Message, at); e != nil || tx.Commit() != nil {
		failure(w, 500, "database")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
