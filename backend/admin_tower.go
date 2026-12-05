package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type adminTowerRow struct {
	ID        uint64
	Mode      string
	Wave      int
	State     string
	Verdict   string
	Attempts  int
	CreatedAt time.Time
	HasReplay bool
	CanRetry  bool
}

func (a *localAdmin) tower(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	rows, err := a.db.QueryContext(ctx, `SELECT j.run_id,r.mode,r.wave,j.state,j.verdict,j.attempts,j.created_at,
 j.payload IS NOT NULL AND j.created_at>=UTC_TIMESTAMP()-INTERVAL 7 DAY,
 j.state='failed' AND j.verdict='worker_failed' AND j.payload IS NOT NULL AND j.created_at>=UTC_TIMESTAMP()-INTERVAL 7 DAY
 AND NOT EXISTS(SELECT 1 FROM endless_local_runs newer WHERE newer.account_id=r.account_id AND newer.char_id=r.char_id AND newer.id>r.id)
 FROM endless_rank_jobs j JOIN endless_local_runs r ON r.id=j.run_id ORDER BY j.run_id DESC LIMIT 80`)
	if err != nil {
		failure(w, 503, "database")
		return
	}
	defer rows.Close()
	out := make([]adminTowerRow, 0)
	for rows.Next() {
		var row adminTowerRow
		if rows.Scan(&row.ID, &row.Mode, &row.Wave, &row.State, &row.Verdict, &row.Attempts, &row.CreatedAt, &row.HasReplay, &row.CanRetry) != nil {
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

func (a *localAdmin) retryTower(w http.ResponseWriter, r *http.Request) {
	id, ok := adminRunID(r)
	if !ok {
		failure(w, 400, "id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	err := adminRetryTower(ctx, a.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, 409, "conflict")
		return
	}
	if err != nil {
		failure(w, 500, "database")
		return
	}
	log.Printf("管理台操作：無盡塔 #%d 重新排入驗證", id)
	reply(w, 200, map[string]bool{"ok": true})
}

func adminRetryTower(ctx context.Context, db *sql.DB, id uint64) error {
	var owner uint64
	if err := db.QueryRowContext(ctx, "SELECT account_id FROM endless_rank_jobs WHERE run_id=?", id).Scan(&owner); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var rev uint64
	if err = tx.QueryRowContext(ctx, "SELECT rev FROM account_saves WHERE account_id=? FOR UPDATE", owner).Scan(&rev); err != nil {
		return err
	}
	var char, result string
	if err = tx.QueryRowContext(ctx, "SELECT char_id,result FROM endless_local_runs WHERE id=? AND account_id=? FOR UPDATE", id, owner).Scan(&char, &result); err != nil {
		return err
	}
	if result != towerVerifyFailed && result != "verifyUnavailabl" && result != "verifyUnavailable" {
		return sql.ErrNoRows
	}
	var newer bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM endless_local_runs WHERE account_id=? AND char_id=? AND id>?)", owner, char, id).Scan(&newer); err != nil {
		return err
	}
	if newer {
		return sql.ErrNoRows
	}
	var pending int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM endless_rank_jobs WHERE account_id=? AND state IN ('queued','working')", owner).Scan(&pending); err != nil {
		return err
	}
	if pending >= 2 {
		return sql.ErrNoRows
	}
	res, err := tx.ExecContext(ctx, `UPDATE endless_rank_jobs SET state='queued',attempts=0,available_at=UTC_TIMESTAMP(),verdict='admin_retry'
 WHERE run_id=? AND state='failed' AND verdict='worker_failed' AND payload IS NOT NULL AND created_at>=UTC_TIMESTAMP()-INTERVAL 7 DAY`, id)
	if err != nil {
		return err
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		if e != nil {
			return e
		}
		return sql.ErrNoRows
	}
	if _, err = tx.ExecContext(ctx, "UPDATE endless_local_runs SET result='pending',updated_at=UTC_TIMESTAMP(3) WHERE id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}

func maintainAdminReplayRetention(ctx context.Context, db *sql.DB) {
	purge := func() {
		c, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		_, e := db.ExecContext(c, "UPDATE endless_rank_jobs SET payload=NULL WHERE payload IS NOT NULL AND state IN ('failed','rejected','verified') AND created_at<UTC_TIMESTAMP()-INTERVAL 7 DAY ORDER BY run_id LIMIT 250")
		if e != nil && ctx.Err() == nil {
			log.Printf("清除過期無盡塔重播: %v", e)
		}
	}
	t := time.NewTicker(15 * time.Minute)
	defer t.Stop()
	purge()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			purge()
		}
	}
}

func (a *localAdmin) viewTower(w http.ResponseWriter, r *http.Request) {
	id, ok := adminRunID(r)
	if !ok {
		failure(w, 400, "id")
		return
	}
	select {
	case a.viewers <- struct{}{}:
	default:
		failure(w, 429, "viewers")
		return
	}
	launched := false
	defer func() {
		if !launched {
			<-a.viewers
		}
	}()
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var raw []byte
	var started time.Time
	e := a.db.QueryRowContext(ctx, "SELECT payload,created_at FROM endless_rank_jobs WHERE run_id=? AND payload IS NOT NULL AND created_at>=UTC_TIMESTAMP()-INTERVAL 7 DAY", id).Scan(&raw, &started)
	if errors.Is(e, sql.ErrNoRows) {
		failure(w, 404, "replayMissing")
		return
	}
	if e != nil {
		failure(w, 500, "database")
		return
	}
	var p rankEnvelope
	if len(raw) > 8<<20 || json.Unmarshal(raw, &p) != nil || rankSafeSnapshot(p.Char) != nil {
		failure(w, 409, "replayMissing")
		return
	}
	url, err := startAdminTowerViewer(a.ctx, a.root, id, started, p, func() { <-a.viewers })
	if err != nil {
		log.Printf("管理台無盡塔重播 #%d: %v", id, err)
		failure(w, 503, "viewer")
		return
	}
	launched = true
	log.Printf("管理台操作：開啟無盡塔重播 #%d", id)
	reply(w, 200, map[string]string{"url": url})
}

func startAdminTowerViewer(ctx context.Context, root string, id uint64, started time.Time, p rankEnvelope, done func()) (string, error) {
	token, err := localSecret()
	if err != nil {
		return "", err
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	host := ln.Addr().String()
	path := "/_tower_demo/" + token
	data := map[string]any{"id": id, "started": started, "build": endlessBuild, "char": p.Char, "seed": p.Seed, "waveStart": p.Wave, "preset": p.Preset, "runs": p.Stream.Runs, "picks": p.Stream.Picks, "checks": p.Stream.Checks}
	if p.Stream.Claim != nil {
		data["score"] = p.Stream.Claim.Score
	}
	files := http.FileServer(http.Dir(root))
	srv := &http.Server{ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !localRequest(r, host) || (r.Method != "GET" && r.Method != "HEAD") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self' data: blob:; script-src 'self' 'unsafe-inline' 'unsafe-eval' blob:; connect-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; worker-src 'self' blob:; frame-ancestors 'none'; object-src 'none'; base-uri 'self'; form-action 'none'")
		if r.URL.Path == path {
			reply(w, 200, data)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/ws") || strings.HasPrefix(r.URL.Path, "/_") {
			http.NotFound(w, r)
			return
		}
		// Preserve the original renderer, but do not install a game service worker on this origin.
		if strings.EqualFold(r.URL.Path, "/sw.js") {
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})
	lifetime, cancel := context.WithTimeout(ctx, 45*time.Minute)
	go func() { <-lifetime.Done(); _ = srv.Close() }()
	go func() { defer done(); defer cancel(); _ = srv.Serve(ln) }()
	return "http://" + host + "/?demo=" + strconv.FormatUint(id, 10) + "&roAdminDemo=" + token + "&mute", nil
}
