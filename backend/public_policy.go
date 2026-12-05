package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/gorilla/websocket"
)

// Original browser protocol: 4004 triggers an authenticated refresh, which
// displays the banned reason from the HTTP response. 4003 is maintenance.
const publicBannedClose = 4004
const publicMaintenanceClose = 4003

func publicMissingMigration(err error) bool {
	var dbErr *mysql.MySQLError
	return errors.As(err, &dbErr) && dbErr.Number == 1146
}

func publicPolicy(ctx context.Context, db *sql.DB, account uint64) (gameplayState, error) {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	// An administrator can install the optional tables without a restart.
	// Evaluate them independently so a missing notices table never clears an
	// existing sanction (and a missing sanctions table never clears maintenance).
	st, err := accountModeration(ctx, db, account)
	if err != nil && !publicMissingMigration(err) {
		return gameplayState{}, err
	}
	notice, err := serverMaintenance(ctx, db)
	if err != nil && !publicMissingMigration(err) {
		return gameplayState{}, err
	}
	st.Maintenance = notice.State == "maintenance"
	return st, nil
}

func publicNotice(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
		defer cancel()
		n, err := serverMaintenance(ctx, db)
		if publicMissingMigration(err) {
			reply(w, 200, maintenanceNotice{State: "ok"})
			return
		}
		if err != nil {
			failure(w, 503, "unavailable")
			return
		}
		reply(w, 200, n)
	}
}

func publicWriteBan(w http.ResponseWriter, state gameplayState) {
	reply(w, http.StatusForbidden, map[string]any{"error": "banned", "until": state.BanUntil})
}

func publicGameGate(db *sql.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Static files, the health probe and logout remain available.
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/logout" ||
			r.URL.Path == "/api/health" || r.URL.Path == "/api/version" {
			next.ServeHTTP(w, r)
			return
		}
		blocksForMaintenance := false
		if r.Method == "POST" {
			switch r.URL.Path {
			case "/api/login", "/api/register", "/api/enter", "/api/run", "/api/arena/start", "/api/recover":
				blocksForMaintenance = true
			}
		}
		var owner uint64
		if token := r.Header.Get("x-session"); token != "" && len(token) <= 256 {
			hash := sha256.Sum256([]byte(token))
			err := db.QueryRowContext(r.Context(), "SELECT account_id FROM sessions WHERE token_hash=? AND expires_at>UTC_TIMESTAMP()", hash[:]).Scan(&owner)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				failure(w, 503, "unavailable")
				return
			}
		}
		if owner != 0 || blocksForMaintenance {
			state, err := publicPolicy(r.Context(), db, owner)
			if err != nil {
				failure(w, 503, "unavailable")
				return
			}
			if state.Banned {
				publicWriteBan(w, state)
				return
			}
			// Never prevent active players from saving or receiving committed
			// rewards just because the admin paused new games.
			if state.Maintenance && blocksForMaintenance {
				failure(w, 503, "maintenance")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type publicSocketPolicy struct {
	ctx   context.Context
	db    *sql.DB
	owner uint64

	mu    sync.Mutex
	next  time.Time
	state gameplayState
	err   error
}

func newPublicSocketPolicy(ctx context.Context, db *sql.DB, owner uint64) *publicSocketPolicy {
	return &publicSocketPolicy{ctx: ctx, db: db, owner: owner}
}

func (p *publicSocketPolicy) current() (gameplayState, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if p.next.Before(now) {
		p.state, p.err = publicPolicy(p.ctx, p.db, p.owner)
		p.next = now.Add(3 * time.Second)
	}
	return p.state, p.err
}

func publicClose(c *websocket.Conn, code int, reason string) {
	_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(time.Second))
	_ = c.Close()
}

func (p *publicSocketPolicy) allowed(c *websocket.Conn) (gameplayState, bool) {
	s, err := p.current()
	if err != nil {
		publicClose(c, websocket.CloseInternalServerErr, "policy unavailable")
		return s, false
	}
	if s.Banned {
		publicClose(c, publicBannedClose, "banned")
		return s, false
	}
	return s, true
}

func publicChatMuted(state gameplayState) map[string]any {
	return map[string]any{"t": "chatErr", "e": "muted", "until": state.MuteUntil}
}
