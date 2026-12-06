package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strings"
)

//go:embed endless_schema.sql
var endlessDDL string

func endlessSchema(db *sql.DB) error {
	tables := []string{"endless_progress", "endless_verified_results", "endless_local_runs", "endless_local_meta", "endless_rank_jobs"}
	ddl := strings.TrimSpace(endlessDDL) + "\n" + strings.TrimSpace(endlessLocalDDL) + "\n" + strings.TrimSpace(endlessVerifyDDL)
	for i, stmt := range strings.Split(strings.TrimSuffix(ddl, ";"), ";") {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?", tables[i]).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			if _, err := db.Exec(stmt); err != nil {
				return fmt.Errorf("建立無盡塔資料表 %s 失敗: %w", tables[i], err)
			}
		}
	}
	return nil
}

type endlessProgress struct {
	Reached int            `json:"reached"`
	Best    int            `json:"best"`
	Earned  int64          `json:"earned"`
	Spent   int64          `json:"spent"`
	Ups     map[string]int `json:"ups"`
	Skills  []string       `json:"skills"`
}
type endlessFloors struct {
	Next  int `json:"next"`
	Cards int `json:"cards"`
}
type endlessVerified struct {
	Level     int      `json:"level"`
	JobLevel  int      `json:"jobLevel"`
	MVPs      []string `json:"mvps"`
	Promotion *string  `json:"promotion"`
}
type endlessRecord struct {
	Progress    endlessProgress `json:"progress"`
	Floors      endlessFloors   `json:"floors"`
	Verified    endlessVerified `json:"verified"`
	VerifiedSet bool            `json:"-"`
	BestScore   int64           `json:"bestScore"`
	Suspended   any             `json:"suspended"`
}

func emptyEndlessRecord() endlessRecord {
	return endlessRecord{Progress: endlessProgress{Reached: 1, Ups: map[string]int{}, Skills: []string{}}, Floors: endlessFloors{Next: 1}, Verified: endlessVerified{Level: 1, JobLevel: 1, MVPs: []string{}}}
}

func endlessAuth(ctx context.Context, db *sql.DB, token string) (id uint64, err error) {
	if token == "" {
		return 0, sql.ErrNoRows
	}
	h := sha256.Sum256([]byte(token))
	err = db.QueryRowContext(ctx, "SELECT account_id FROM sessions WHERE token_hash=? AND expires_at>UTC_TIMESTAMP()", h[:]).Scan(&id)
	return
}

func endlessCharacterOwned(doc map[string]json.RawMessage, char string) (bool, error) {
	if char == "" || char == "dev" || len(char) > 128 {
		return false, nil
	}
	if doc["characters.v1"] == nil {
		return false, nil
	}
	var content string
	if err := json.Unmarshal(doc["characters.v1"], &content); err != nil {
		return false, err
	}
	var chars []struct {
		ID  string `json:"id"`
		Dev bool   `json:"dev"`
	}
	if err := json.Unmarshal([]byte(content), &chars); err != nil {
		return false, err
	}
	for _, c := range chars {
		if c.ID == char && !c.Dev {
			return true, nil
		}
	}
	return false, nil
}

// All writers take the account's save row first, then the tower row. The save
// read verifies character ownership; none of its client-supplied scores count.
func endlessLoad(tx *sql.Tx, id uint64, char string, lock bool) (endlessRecord, error) {
	rec := emptyEndlessRecord()
	q := "SELECT reached,best,earned,spent,upgrades,skills,floor_next,floor_cards,verified FROM endless_progress WHERE account_id=? AND char_id=?"
	if lock {
		q += " FOR UPDATE"
	}
	var up, skills, verified []byte
	err := tx.QueryRow(q, id, char).Scan(&rec.Progress.Reached, &rec.Progress.Best, &rec.Progress.Earned, &rec.Progress.Spent, &up, &skills, &rec.Floors.Next, &rec.Floors.Cards, &verified)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, nil
	}
	if err != nil {
		return rec, err
	}
	if err = json.Unmarshal(up, &rec.Progress.Ups); err != nil {
		return rec, err
	}
	if err = json.Unmarshal(skills, &rec.Progress.Skills); err != nil {
		return rec, err
	}
	if len(verified) > 0 && string(verified) != "null" {
		rec.VerifiedSet = true
		if err = json.Unmarshal(verified, &rec.Verified); err != nil {
			return rec, err
		}
	}
	if rec.Progress.Ups == nil {
		rec.Progress.Ups = map[string]int{}
	}
	if rec.Progress.Skills == nil {
		rec.Progress.Skills = []string{}
	}
	if rec.Verified.MVPs == nil {
		rec.Verified.MVPs = []string{}
	}
	return rec, nil
}

func endlessStore(tx *sql.Tx, id uint64, char string, rec endlessRecord) error {
	ups, err := json.Marshal(rec.Progress.Ups)
	if err != nil {
		return err
	}
	skills, err := json.Marshal(rec.Progress.Skills)
	if err != nil {
		return err
	}
	// Never modify earned, verified or best through a configuration request.
	_, err = tx.Exec(`INSERT INTO endless_progress(account_id,char_id,spent,upgrades,skills,floor_next,floor_cards)
 VALUES(?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE spent=VALUES(spent),upgrades=VALUES(upgrades),skills=VALUES(skills),floor_next=VALUES(floor_next),floor_cards=VALUES(floor_cards)`, id, char, rec.Progress.Spent, ups, skills, rec.Floors.Next, rec.Floors.Cards)
	return err
}

var endlessUpgradeRules = map[string][2]int{
	"damage": {999, 1}, "crit": {999, 1}, "critDmg": {999, 1}, "boss": {999, 1}, "dot": {999, 1},
	"haste": {999, 1}, "cast": {999, 1}, "double": {50, 1}, "area": {999, 1}, "reach": {999, 1},
	"targets": {3, 15}, "proj": {5, 10}, "repeat": {3, 15}, "pierce": {5, 10}, "hp": {999, 1},
	"guard": {40, 1}, "flee": {50, 1}, "regen": {12, 3}, "lifesteal": {10, 3}, "speed": {12, 3},
}

func endlessUpgradeCost(id string, level int) (int64, bool) {
	rule, ok := endlessUpgradeRules[id]
	if !ok || level < 0 || level >= rule[0] {
		return 0, false
	}
	n := math.Ceil(float64(rule[1]*(level+1)) * math.Pow(1.08, float64(level)))
	// The original grows beyond integer storage at sufficiently high ranks. Such
	// a cost cannot be paid by an integer balance in MariaDB.
	if math.IsInf(n, 0) || n >= math.Ldexp(1, 63) {
		return 0, false
	}
	return int64(n), true
}

type endlessRequest struct {
	Char   string   `json:"char"`
	ID     string   `json:"id"`
	Skills []string `json:"skills"`
}

var endlessSkillID = regexp.MustCompile(`^[a-z][a-z0-9_]{0,79}$`)

// This API only stores preferences. The client displays its learned skill
// pool, and a gameplay verifier must validate class, talents, gear and fixed
// starting skills when a run starts, not treat preferences as entitlements.
func endlessSkillsValid(skills []string) bool {
	if skills == nil || len(skills) > 5 {
		return false
	}
	seen := map[string]bool{}
	for _, s := range skills {
		if !endlessSkillID.MatchString(s) || seen[s] {
			return false
		}
		seen[s] = true
	}
	return true
}

func endlessRoutes(mux *http.ServeMux, db *sql.DB) {
	bind := func(pattern string, h func(http.ResponseWriter, *http.Request, uint64)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			id, e := endlessAuth(r.Context(), db, r.Header.Get("x-session"))
			if errors.Is(e, sql.ErrNoRows) {
				failure(w, 401, "auth")
				return
			}
			if e != nil {
				failure(w, 500, "internal")
				return
			}
			h(w, r, id)
		})
	}
	bind("GET /api/endless", func(w http.ResponseWriter, r *http.Request, id uint64) {
		endlessHTTP(w, r, db, id, endlessRequest{Char: r.URL.Query().Get("char")}, "read")
	})
	for path, action := range map[string]string{"upgrade": "upgrade", "skills": "skills", "floors/reset": "floorReset"} {
		mux.HandleFunc("POST /api/endless/"+path, func(w http.ResponseWriter, r *http.Request) {
			id, e := endlessAuth(r.Context(), db, r.Header.Get("x-session"))
			if errors.Is(e, sql.ErrNoRows) {
				failure(w, 401, "auth")
				return
			}
			if e != nil {
				failure(w, 500, "internal")
				return
			}
			var a endlessRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&a) != nil {
				failure(w, 400, "bad")
				return
			}
			endlessHTTP(w, r, db, id, a, action)
		})
	}
	bind("GET /api/ladder", func(w http.ResponseWriter, r *http.Request, id uint64) { endlessLadder(w, r, db, id) })
	bind("POST /api/arena/start", func(w http.ResponseWriter, r *http.Request, id uint64) { arenaHTTP(w, r, db, id, true) })
	bind("POST /api/arena-prize", func(w http.ResponseWriter, r *http.Request, id uint64) { arenaHTTP(w, r, db, id, false) })
	// The client requests this from an upstream admin session. Local account
	// sessions do not carry an administrator role, so there is no valid caller.
	mux.HandleFunc("GET /api/admin/endless-run/{id}", func(w http.ResponseWriter, r *http.Request) { failure(w, 403, "forbidden") })
}

func endlessHTTP(w http.ResponseWriter, r *http.Request, db *sql.DB, id uint64, a endlessRequest, action string) {
	if a.Char == "" || a.Char == "dev" || len(a.Char) > 128 {
		failure(w, 400, "char")
		return
	}
	ctx := r.Context()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: action == "read"})
	if err != nil {
		failure(w, 500, "internal")
		return
	}
	defer tx.Rollback()
	q := "SELECT doc FROM account_saves WHERE account_id=?"
	if action != "read" {
		q += " FOR UPDATE"
	}
	var raw []byte
	if err = tx.QueryRowContext(ctx, q, id).Scan(&raw); err != nil {
		failure(w, 500, "internal")
		return
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil {
		failure(w, 500, "internal")
		return
	}
	owns, err := endlessCharacterOwned(doc, a.Char)
	if err != nil {
		failure(w, 500, "internal")
		return
	}
	if !owns {
		failure(w, 404, "char")
		return
	}
	rec, err := endlessLoad(tx, id, a.Char, action != "read")
	if err != nil {
		failure(w, 500, "internal")
		return
	}
	out := any(rec)
	switch action {
	case "read":
		if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(score),0) FROM endless_verified_results WHERE account_id=? AND char_id=?", id, a.Char).Scan(&rec.BestScore); err != nil {
			failure(w, 500, "internal")
			return
		}
		if err = towerReadMeta(ctx, tx, id, a.Char, &rec); err != nil {
			failure(w, 500, "internal")
			return
		}
		var verified any
		if rec.VerifiedSet {
			verified = rec.Verified
		}
		pending, verdict, err := towerRankState(ctx, tx, id, a.Char)
		if err != nil {
			failure(w, 500, "internal")
			return
		}
		out = map[string]any{"progress": rec.Progress, "floors": rec.Floors, "verified": verified, "bestScore": rec.BestScore, "suspended": rec.Suspended, "rankPending": pending, "rankVerdict": verdict}
	case "upgrade":
		level := rec.Progress.Ups[a.ID]
		cost, ok := endlessUpgradeCost(a.ID, level)
		if !ok {
			failure(w, 400, "bad")
			return
		}
		if rec.Progress.Earned-rec.Progress.Spent < cost {
			failure(w, 409, "missing")
			return
		}
		rec.Progress.Ups[a.ID] = level + 1
		rec.Progress.Spent += cost
		out = map[string]any{"progress": rec.Progress}
	case "skills":
		if !endlessSkillsValid(a.Skills) {
			failure(w, 400, "bad")
			return
		}
		rec.Progress.Skills = a.Skills
		out = map[string]any{"progress": rec.Progress}
	case "floorReset":
		pending, _, err := towerRankState(ctx, tx, id, a.Char)
		if err != nil {
			failure(w, 500, "internal")
			return
		}
		if pending {
			failure(w, 409, "pending")
			return
		}
		if _, err = tx.ExecContext(ctx, "UPDATE endless_local_meta SET floor_preset=NULL WHERE account_id=? AND char_id=?", id, a.Char); err != nil {
			failure(w, 500, "internal")
			return
		}
		if _, err = tx.ExecContext(ctx, "UPDATE endless_local_runs SET state='saved',result='empty',snapshot='{}',preset=NULL,stream='{}' WHERE account_id=? AND char_id=? AND mode='floors' AND state='open'", id, a.Char); err != nil {
			failure(w, 500, "internal")
			return
		}
		rec.Floors = endlessFloors{Next: 1}
		out = map[string]any{"floors": rec.Floors}
	default:
		failure(w, 500, "internal")
		return
	}
	if action != "read" {
		if err = endlessStore(tx, id, a.Char, rec); err != nil {
			failure(w, 500, "internal")
			return
		}
	}
	if err = tx.Commit(); err != nil {
		failure(w, 500, "internal")
		return
	}
	reply(w, 200, out)
}

// The original tower reset charges 500 Kafra and preserves earned points.
func endlessResetUpgrades(w http.ResponseWriter, r *http.Request, db *sql.DB, id uint64, char string) {
	if char == "" || char == "dev" || len(char) > 128 {
		failure(w, 400, "char")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		failure(w, 500, "internal")
		return
	}
	defer tx.Rollback()
	var rev uint64
	var doc []byte
	if err = tx.QueryRow(selectSave+" FOR UPDATE", id).Scan(&rev, &doc); err != nil {
		failure(w, 500, "internal")
		return
	}
	save, err := parseTradeSave(doc)
	if err != nil {
		failure(w, 500, "internal")
		return
	}
	owns, err := endlessCharacterOwned(save.doc, char)
	if err != nil {
		failure(w, 500, "internal")
		return
	}
	if !owns {
		failure(w, 404, "char")
		return
	}
	rec, err := endlessLoad(tx, id, char, true)
	if err != nil {
		failure(w, 500, "internal")
		return
	}
	if len(rec.Progress.Ups) == 0 || rec.Progress.Spent == 0 {
		failure(w, 409, "nothing")
		return
	}
	if save.Kafra < 500 {
		failure(w, 409, "missing")
		return
	}
	ledger, err := loadTradeLedger(tx, id)
	if err != nil {
		failure(w, 500, "internal")
		return
	}
	save.Kafra -= 500
	ledger.UnsafeKafra=max(0,ledger.UnsafeKafra-500)
	// Spend old/nontradable points before new/tradable points.
	ledger.Kafra = min(ledger.Kafra, save.Kafra)
	rec.Progress.Ups = map[string]int{}
	rec.Progress.Spent = 0
	updated, err := updateTradeSave(tx, id, save)
	if err == nil {
		err = writeTradeWallet(tx, id, ledger)
	}
	if err == nil {
		err = endlessStore(tx, id, char, rec)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		failure(w, 500, "internal")
		return
	}
	reply(w, 200, map[string]any{"rev": rev + 1, "doc": json.RawMessage(updated), "trade": tradePublic(save, ledger), "progress": rec.Progress})
}
