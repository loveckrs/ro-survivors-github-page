package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

//go:embed admin.html
var adminHTML []byte

//go:embed admin.js
var adminJS []byte

//go:embed admin.css
var adminCSS []byte

type localAdmin struct {
	db            *sql.DB
	version, root string
	ctx           context.Context
	started       time.Time
	viewers       chan struct{}
}

func localSecret() (string, error) {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func localRequest(r *http.Request, host string) bool {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	return err == nil && net.ParseIP(ip).IsLoopback() && r.Host == host
}

func adminServer(db *sql.DB, root, version string, lifetime context.Context) (*http.Server, error) {
	started := time.Now()
	secret, err := localSecret()
	if err != nil {
		return nil, err
	}
	// No administrative route is registered on the public game listener.
	ln, err := net.Listen("tcp4", "127.0.0.1:8081")
	if err != nil {
		return nil, err
	}
	host := ln.Addr().String()
	origin := "http://" + host
	a := &localAdmin{db: db, version: version, root: root, ctx: lifetime, started: started, viewers: make(chan struct{}, 2)}
	s := &http.Server{Handler: a.handler(host, secret), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second}
	go func() {
		if e := s.Serve(ln); e != nil && !errors.Is(e, http.ErrServerClosed) {
			log.Printf("本機管理台: %v", e)
		}
	}()
	// A startup-only key, not written to disk, query string, or child process arguments.
	fmt.Printf("\n本機管理台：%s\n本次登入金鑰：%s\n\n", origin, secret)
	if runtime.GOOS == "windows" && os.Getenv("RO_ADMIN_NO_OPEN") != "1" {
		go func() {
			ctx, cancel := context.WithTimeout(lifetime, 8*time.Second)
			defer cancel()
			if e := exec.CommandContext(ctx, "rundll32.exe", "url.dll,FileProtocolHandler", origin).Run(); e != nil {
				log.Printf("請手動開啟管理台 %s", origin)
			}
		}()
	}
	return s, nil
}

func (a *localAdmin) handler(host, secret string) http.Handler {
	mux := http.NewServeMux()
	asset := func(mime string, b []byte) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", mime)
			_, _ = w.Write(b)
		}
	}
	mux.HandleFunc("GET /{$}", asset("text/html; charset=utf-8", adminHTML))
	mux.HandleFunc("GET /admin.css", asset("text/css; charset=utf-8", adminCSS))
	mux.HandleFunc("GET /admin.js", asset("text/javascript; charset=utf-8", adminJS))
	mux.HandleFunc("GET /console/status", a.status)
	mux.HandleFunc("GET /console/reports", a.reports)
	mux.HandleFunc("GET /console/tower", a.tower)
	mux.HandleFunc("POST /console/reports/{id}/{state}", a.reviewReport)
	mux.HandleFunc("POST /console/tower/{id}/view", a.viewTower)
	mux.HandleFunc("POST /console/tower/{id}/retry", a.retryTower)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if !localRequest(r, host) {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/console/") {
			if origin := r.Header.Get("Origin"); (origin != "" || r.Method != "GET") && origin != "http://"+host {
				failure(w, http.StatusForbidden, "origin")
				return
			}
			target := "Bearer " + secret
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(target)) != 1 {
				failure(w, http.StatusUnauthorized, "key")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func (a *localAdmin) status(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	if a.db.PingContext(ctx) != nil {
		failure(w, 503, "database")
		return
	}
	_, browserErr := endlessBrowser()
	metrics := map[string]*int64{}
	for _, q := range []struct{ key, sql string }{
		{"towerQueue", "SELECT COUNT(*) FROM endless_rank_jobs WHERE state IN ('queued','working')"},
		{"arenaQueue", "SELECT COUNT(*) FROM arena_runs WHERE state IN ('queued','working')"},
		{"openReports", "SELECT COUNT(*) FROM player_reports WHERE state='open'"},
	} {
		var count int64
		if a.db.QueryRowContext(ctx, q.sql).Scan(&count) == nil {
			metrics[q.key] = &count
		} else {
			metrics[q.key] = nil
		}
	}
	reply(w, 200, map[string]any{"version": a.version, "database": true, "browser": browserErr == nil, "startedAt": a.started.UTC(), "metrics": metrics})
}

type adminReportRow struct {
	ID, ReporterID, TargetID        uint64
	Reporter, Target, Reason, State string
	CreatedAt                       time.Time
	ReviewedAt                      *time.Time
}

func (a *localAdmin) reports(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	filter := r.URL.Query().Get("state")
	if filter != "open" && filter != "reviewed" && filter != "dismissed" && filter != "all" {
		failure(w, 400, "state")
		return
	}
	q := "SELECT id,reporter_id,target_id,reporter_character,target_character,reason,state,created_at,reviewed_at FROM player_reports"
	var args []any
	if filter != "all" {
		q += " WHERE state=?"
		args = append(args, filter)
	}
	rows, err := a.db.QueryContext(ctx, q+" ORDER BY id DESC LIMIT 100", args...)
	if err != nil {
		failure(w, 503, "reportsUnavailable")
		return
	}
	defer rows.Close()
	out := make([]adminReportRow, 0)
	for rows.Next() {
		var row adminReportRow
		if rows.Scan(&row.ID, &row.ReporterID, &row.TargetID, &row.Reporter, &row.Target, &row.Reason, &row.State, &row.CreatedAt, &row.ReviewedAt) != nil {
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

func adminRunID(r *http.Request) (uint64, bool) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func (a *localAdmin) reviewReport(w http.ResponseWriter, r *http.Request) {
	id, ok := adminRunID(r)
	state := r.PathValue("state")
	if !ok || (state != "open" && state != "reviewed" && state != "dismissed") {
		failure(w, 400, "state")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	result, err := a.db.ExecContext(ctx, "UPDATE player_reports SET state=?,reviewed_at=IF(?='open',NULL,UTC_TIMESTAMP(3)) WHERE id=? AND state<>?", state, state, id, state)
	if err != nil {
		failure(w, 500, "database")
		return
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		failure(w, 409, "conflict")
		return
	}
	log.Printf("管理台操作：檢舉 #%d 設為 %s", id, state)
	reply(w, 200, map[string]bool{"ok": true})
}
