package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

func towerStarted(s towerRun) map[string]any {
	out := map[string]any{"t": "started", "run": s.ID, "seed": s.Seed, "wave": s.Wave, "last": s.Last, "char": s.Snapshot, "best": s.Best}
	if len(s.Preset) > 0 {
		out["preset"] = s.Preset
	}
	return out
}
func towerResumed(s towerRun, restore bool) map[string]any {
	out := map[string]any{"t": "resumed", "ticks": s.Stream.Ticks, "checks": len(s.Stream.Checks)}
	if restore {
		x := towerStarted(s)
		delete(x, "t")
		x["runs"], x["picks"], x["checks"] = s.Stream.Runs, s.Stream.Picks, s.Stream.Checks
		out["restore"] = x
	}
	return out
}
func endlessSocket(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	up := websocket.Upgrader{HandshakeTimeout: 5 * time.Second}
	c, e := up.Upgrade(w, r, nil)
	if e != nil {
		return
	}
	defer c.Close()
	var writer sync.Mutex
	send := func(x any) error {
		writer.Lock()
		defer writer.Unlock()
		_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return c.WriteJSON(x)
	}
	sendErr := func(e error) {
		why := endlessWhy(e)
		if why == "unavailable" {
			log.Printf("endless tower socket: %v", e)
		}
		_ = send(map[string]any{"t": "error", "why": why})
	}
	c.SetReadLimit(256 << 10)
	_ = c.SetReadDeadline(time.Now().Add(7 * time.Second))
	var m towerMessage
	if e = c.ReadJSON(&m); e != nil {
		return
	}
	if m.T != "start" && m.T != "resume" {
		sendErr(endlessRule("bad"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	owner, e := endlessAuth(ctx, db, m.Token)
	if e != nil {
		cancel()
		sendErr(endlessRule("auth"))
		return
	}
	policy := newPublicSocketPolicy(r.Context(), db, owner)
	state, allowed := policy.allowed(c)
	if !allowed {
		cancel()
		return
	}
	if state.Maintenance && m.T == "start" {
		cancel()
		sendErr(endlessRule("maintenance"))
		return
	}
	token := m.Token
	var s towerRun
	if m.T == "start" {
		s, e = towerStart(ctx, db, owner, m)
	} else {
		s, e = towerResume(ctx, db, owner, m)
	}
	cancel()
	if e != nil {
		sendErr(e)
		return
	}
	if s.State == "saved" {
		if m.Restore {
			sendErr(endlessRule("gone"))
			return
		}
		_ = send(map[string]any{"t": "saved", "status": s.Result})
		return
	}
	// Subscribe before the successful handshake reply, but always send the
	// started/resumed packet first. A concurrent prize can queue meanwhile.
	mailNotice, unsubscribe := mailPushSubscribe(owner)
	defer unsubscribe()
	mailCtx, stopMail := context.WithCancel(r.Context())
	defer stopMail()
	if m.T == "start" {
		e = send(towerStarted(s))
	} else {
		e = send(towerResumed(s, m.Restore))
	}
	if e != nil {
		return
	}
	go func() {
		for {
			select {
			case <-mailCtx.Done():
				return
			case _, ok := <-mailNotice:
				if !ok {
					return
				}
				if _, allowed := policy.allowed(c); !allowed {
					return
				}
				if send(map[string]string{"t": "mail"}) != nil {
					_ = c.Close()
					return
				}
			}
		}
	}()
	for {
		_ = c.SetReadDeadline(time.Now().Add(70 * time.Second))
		m = towerMessage{}
		if e = c.ReadJSON(&m); e != nil {
			return
		}
		if _, allowed := policy.allowed(c); !allowed {
			return
		}
		ctx, cancel = context.WithTimeout(r.Context(), 6*time.Second)
		switch m.T {
		case "ping":
			_, e = db.ExecContext(ctx, "UPDATE endless_local_runs SET updated_at=UTC_TIMESTAMP(3) WHERE id=? AND account_id=? AND state='open' AND lease=?", s.ID, owner, s.Lease)
		case "in":
			e = towerUpdateStream(ctx, db, owner, s.ID, s.Lease, m)
		case "suspend", "end":
			if _, e = endlessAuth(ctx, db, token); e != nil {
				cancel()
				sendErr(endlessRule("gone"))
				return
			}
			if m.T == "suspend" && s.Mode == "tower" {
				e = towerSuspend(ctx, db, owner, s.ID, s.Lease, m)
				cancel()
				if e != nil {
					sendErr(e)
				} else {
					_ = send(map[string]any{"t": "suspended"})
				}
				return
			}
			var status string
			status, e = towerFinish(ctx, db, owner, s.ID, s.Lease, m)
			cancel()
			if e != nil {
				sendErr(e)
			} else {
				_ = send(map[string]any{"t": "saved", "status": status})
			}
			return
		default:
			e = endlessRule("bad")
		}
		cancel()
		if e != nil {
			sendErr(e)
			return
		}
	}
}
