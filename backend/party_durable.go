package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

//go:embed party_durable_schema.sql
var durablePartyDDL string

const durablePartyTTL = 24 * time.Hour
const durableSnapshotLimit = 128 * 1024

func startLobbyParty(parent context.Context, h *runHub, key string, leader uint64, ids map[uint64]bool, trip map[string]any, peers map[*lobbyPeer]bool) bool {
	if !h.create(key, leader, ids, trip) {
		return false
	}
	if !h.durableEnabled {
		return true
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	members := make([]durablePartyMember, 0, len(peers))
	for p := range peers {
		look, e := json.Marshal(p.state["look"])
		if e != nil {
			return false
		}
		profile, e := json.Marshal(p.profile)
		if e != nil {
			return false
		}
		members = append(members, durablePartyMember{p.id, p.name, p.room.world, p.room.channel, look, profile})
	}
	e := storeDurableParty(ctx, h.db, key, leader, trip, members)
	h.mu.Lock()
	defer h.mu.Unlock()
	if e != nil {
		delete(h.rooms, key)
		return false
	}
	h.rooms[key].durable = true
	h.rooms[key].expires = time.Now().Add(durablePartyTTL)
	return true
}

func findDurableRoom(ctx context.Context, db *sql.DB, id uint64, char string) string {
	var group string
	_ = db.QueryRowContext(ctx, `SELECT m.group_key FROM party_durable_members m JOIN party_durable_rooms r ON r.group_key=m.group_key
 WHERE m.account_id=? AND m.char_id=? AND m.snapshot IS NOT NULL AND r.ended_at IS NULL AND r.expires_at>UTC_TIMESTAMP(6)
 ORDER BY m.last_checkpoint DESC LIMIT 1`, id, char).Scan(&group)
	return group
}

func partyDurableSchema(db *sql.DB) error {
	for _, q := range strings.Split(durablePartyDDL, ";") {
		if q = strings.TrimSpace(q); q != "" {
			table := strings.Fields(q)[5]
			var have int
			if e := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?", table).Scan(&have); e != nil {
				return e
			}
			if have == 0 {
				if _, e := db.Exec(q); e != nil {
					return e
				}
			}
		}
	}
	return nil
}

type durablePartyMember struct {
	ID             uint64
	Name           string
	World, Channel int
	Look           json.RawMessage
	Profile        json.RawMessage
}

type durableParty struct {
	Key, Stage string
	Leader     uint64
	Trip       map[string]any
	Members    []durablePartyMember
	ArenaRuns  map[uint64]string
	Expires    time.Time
}

func storeDurableParty(ctx context.Context, db *sql.DB, key string, leader uint64, trip map[string]any, members []durablePartyMember) error {
	raw, e := json.Marshal(trip)
	if e != nil || len(raw) > 8192 || len(members) < 2 || len(members) > 4 {
		return errTradeMissing
	}
	stage, _ := trip["stage"].(string)
	if stage != arenaStage {
		if _, ok := soloDropData.Stages[stage]; !ok {
			return errTradeMissing
		}
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "INSERT INTO party_durable_rooms(group_key,leader_id,stage,trip,expires_at) VALUES(?,?,?,?,UTC_TIMESTAMP(6)+INTERVAL 24 HOUR)", key, leader, stage, raw); e != nil {
		return e
	}
	for _, m := range members {
		p, e := json.Marshal(m)
		if e != nil || len(p) > 24576 {
			return errTradeMissing
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO party_durable_members(group_key,account_id,profile) VALUES(?,?,?)", key, m.ID, p); e != nil {
			return e
		}
	}
	return tx.Commit()
}

func loadDurableParty(ctx context.Context, db *sql.DB, key string, id uint64) (durableParty, error) {
	p := durableParty{Key: key, ArenaRuns: map[uint64]string{}}
	var trip []byte
	var remaining int64
	e := db.QueryRowContext(ctx, `SELECT r.leader_id,r.stage,r.trip,TIMESTAMPDIFF(SECOND,UTC_TIMESTAMP(6),r.expires_at)
 FROM party_durable_rooms r JOIN party_durable_members m ON m.group_key=r.group_key AND m.account_id=?
 WHERE r.group_key=? AND r.ended_at IS NULL AND r.expires_at>UTC_TIMESTAMP(6)`, id, key).Scan(&p.Leader, &p.Stage, &trip, &remaining)
	if e != nil {
		return p, e
	}
	p.Expires = time.Now().Add(time.Duration(remaining) * time.Second)
	if e = json.Unmarshal(trip, &p.Trip); e != nil {
		return p, e
	}
	rows, e := db.QueryContext(ctx, "SELECT account_id,profile,run_key FROM party_durable_members WHERE group_key=? ORDER BY account_id", key)
	if e != nil {
		return p, e
	}
	defer rows.Close()
	for rows.Next() {
		var mid uint64
		var profile []byte
		var run sql.NullString
		if e = rows.Scan(&mid, &profile, &run); e != nil {
			return p, e
		}
		var m durablePartyMember
		if e = json.Unmarshal(profile, &m); e != nil {
			return p, e
		}
		m.ID = mid
		p.Members = append(p.Members, m)
		if run.Valid && p.Stage == arenaStage {
			p.ArenaRuns[mid] = run.String
		}
	}
	return p, rows.Err()
}

func (h *runHub) restoreDurableParty(ctx context.Context, key string, id uint64) (durableParty, error) {
	p, e := loadDurableParty(ctx, h.db, key, id)
	if e != nil {
		return p, e
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[key] != nil {
		return p, nil
	}
	// The persistent room count is independent of the number of active sockets.
	for k, r := range h.rooms {
		if len(r.peers) == 0 && time.Now().After(r.expires) {
			delete(h.rooms, k)
		}
	}
	if len(h.rooms) >= 256 {
		return p, errTradeMissing
	}
	allowed := map[uint64]bool{}
	for _, m := range p.Members {
		allowed[m.ID] = true
	}
	h.rooms[key] = &runRoom{key: key, host: p.Leader, allowed: allowed, peers: map[uint64]*runPeer{}, expires: p.Expires, everJoined: true, durable: true, restored: true, dropPlan: makeGroupDropPlan(p.Trip), arena: arenaGroupWitness{registered: p.ArenaRuns}}
	return p, nil
}

func partyCharacterOwned(ctx context.Context, db *sql.DB, id uint64, char string) (bool, error) {
	var raw []byte
	if e := db.QueryRowContext(ctx, "SELECT doc FROM account_saves WHERE account_id=?", id).Scan(&raw); e != nil {
		return false, e
	}
	var doc map[string]json.RawMessage
	if e := json.Unmarshal(raw, &doc); e != nil {
		return false, e
	}
	return endlessCharacterOwned(doc, char)
}

func partyBindDurable(ctx context.Context, db *sql.DB, id uint64, group, key, char, stage string) error {
	// Do not require legacy, non-persistent tests/rooms to have this membership.
	var n int
	if e := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM party_durable_rooms WHERE group_key=?", group).Scan(&n); e != nil {
		return e
	}
	if n == 0 {
		return nil
	}
	if ok, e := partyCharacterOwned(ctx, db, id, char); e != nil || !ok {
		if e == nil || errors.Is(e, sql.ErrNoRows) {
			return errTradeMissing
		}
		return e
	}
	v, e := db.ExecContext(ctx, `UPDATE party_durable_members m
 JOIN party_durable_rooms r ON r.group_key=m.group_key
 JOIN game_runs g ON g.account_id=m.account_id AND BINARY g.run_key=BINARY ? AND BINARY g.char_id=BINARY ? AND g.stage=r.stage
 JOIN op_runs o ON o.account_id=g.account_id AND o.run_key=g.run_key AND BINARY o.group_key=r.group_key AND o.stage=g.stage
 SET m.run_key=?,m.char_id=? WHERE m.group_key=? AND m.account_id=? AND r.stage=? AND o.finished=0
 AND r.ended_at IS NULL AND r.expires_at>UTC_TIMESTAMP(6)
 AND (m.run_key IS NULL OR m.run_key=? AND m.char_id=?)`, key, char, key, char, group, id, stage, key, char)
	if e != nil {
		return e
	}
	if n, _ := v.RowsAffected(); n > 0 {
		return nil
	}
	return db.QueryRowContext(ctx, `SELECT 1 FROM party_durable_members m JOIN party_durable_rooms r ON r.group_key=m.group_key
 WHERE m.group_key=? AND m.account_id=? AND m.run_key=? AND m.char_id=? AND r.ended_at IS NULL AND r.expires_at>UTC_TIMESTAMP(6)`, group, id, key, char).Scan(&n)
}

func partyAcquireWriter(ctx context.Context, db *sql.DB, id uint64, group, key, char, tab, ticket string) ([]byte, error) {
	if !validOpKey(key) || !validOpKey(char) || tab == "" || len(tab) > 64 {
		return nil, errTradeMissing
	}
	if ok, e := partyCharacterOwned(ctx, db, id, char); e != nil || !ok {
		if e == nil {
			e = errTradeMissing
		}
		return nil, e
	}
	secret := make([]byte, 16)
	if _, e := rand.Read(secret); e != nil {
		return nil, e
	}
	hash := sha256.Sum256([]byte(ticket))
	res, e := db.ExecContext(ctx, `UPDATE party_durable_members m JOIN party_durable_rooms r ON r.group_key=m.group_key
 JOIN op_runs o ON o.account_id=m.account_id AND BINARY o.run_key=m.run_key AND BINARY o.group_key=r.group_key AND o.stage=r.stage
 SET m.writer=?,m.writer_tab=?,m.ticket=NULL,m.ticket_expiry=NULL
 WHERE m.group_key=? AND m.account_id=? AND m.run_key=? AND m.char_id=? AND o.finished=0
 AND r.ended_at IS NULL AND r.expires_at>UTC_TIMESTAMP(6)
 AND (m.writer_tab IS NULL OR m.writer_tab=? OR m.ticket=? AND m.ticket_expiry>UTC_TIMESTAMP(6))`, secret, tab, group, id, key, char, tab, hash[:])
	if e != nil {
		return nil, e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, errTradeMissing
	}
	return secret, nil
}

func validPartySnapshot(raw json.RawMessage, stage, key string) bool {
	if len(raw) == 0 || len(raw) > durableSnapshotLimit {
		return false
	}
	var v struct {
		V         int
		Time      float64
		Stage, RK string
		Player    *struct{ X, Y float64 }
	}
	if json.Unmarshal(raw, &v) != nil || v.V != 1 || v.Stage != stage || v.RK != key || v.Player == nil || v.Time < 0 || v.Time > 604800 || v.Player.X < -1e6 || v.Player.X > 1e6 || v.Player.Y < -1e6 || v.Player.Y > 1e6 {
		return false
	}
	return true
}

func partyWriteCheckpoint(ctx context.Context, db *sql.DB, id uint64, group string, writer []byte, raw json.RawMessage) error {
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var stage, key string
	var fresh bool
	if e = tx.QueryRowContext(ctx, `SELECT r.stage,m.run_key,m.last_checkpoint IS NULL OR m.last_checkpoint<=UTC_TIMESTAMP(6)-INTERVAL 4 SECOND
 FROM party_durable_members m JOIN party_durable_rooms r ON r.group_key=m.group_key WHERE m.group_key=? AND m.account_id=?
 AND m.writer=? AND r.ended_at IS NULL AND r.expires_at>UTC_TIMESTAMP(6) FOR UPDATE`, group, id, writer).Scan(&stage, &key, &fresh); e != nil {
		return e
	}
	if !fresh || !validPartySnapshot(raw, stage, key) {
		return nil
	}
	if _, e = tx.ExecContext(ctx, "UPDATE party_durable_members SET snapshot=?,last_checkpoint=UTC_TIMESTAMP(6) WHERE group_key=? AND account_id=?", []byte(raw), group, id); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE party_durable_rooms SET expires_at=UTC_TIMESTAMP(6)+INTERVAL 24 HOUR WHERE group_key=?", group); e != nil {
		return e
	}
	return tx.Commit()
}

func partyDurableRoutes(mux *http.ServeMux, db *sql.DB, runs *runHub) {
	runs.durableEnabled = true
	mux.HandleFunc("POST /api/party/resume", func(w http.ResponseWriter, r *http.Request) {
		id, e := endlessAuth(r.Context(), db, r.Header.Get("x-session"))
		if e != nil {
			failure(w, 401, "unauthorized")
			return
		}
		var a struct {
			Char, Group string
			Claim       bool
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&a) != nil || !validOpKey(a.Char) {
			failure(w, 400, "bad")
			return
		}
		found, e := partyCharacterOwned(r.Context(), db, id, a.Char)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			failure(w, 500, "internal")
			return
		}
		if !found {
			failure(w, 404, "missing")
			return
		}
		var group, key, stage string
		var snapshot []byte
		e = db.QueryRowContext(r.Context(), `SELECT r.group_key,m.run_key,r.stage,m.snapshot FROM party_durable_members m
   JOIN party_durable_rooms r ON r.group_key=m.group_key
   JOIN op_runs o ON o.account_id=m.account_id AND BINARY o.run_key=m.run_key AND BINARY o.group_key=r.group_key AND o.stage=r.stage
   WHERE m.account_id=? AND m.char_id=? AND m.snapshot IS NOT NULL AND o.finished=0 AND r.ended_at IS NULL
   AND r.expires_at>UTC_TIMESTAMP(6) AND (?='' OR r.group_key=?)
   ORDER BY m.last_checkpoint DESC LIMIT 1`, id, a.Char, a.Group, a.Group).Scan(&group, &key, &stage, &snapshot)
		if errors.Is(e, sql.ErrNoRows) {
			failure(w, 404, "missing")
			return
		}
		if e != nil {
			failure(w, 500, "internal")
			return
		}
		p, e := loadDurableParty(r.Context(), db, group, id)
		if e != nil || !validPartySnapshot(snapshot, stage, key) {
			failure(w, 409, "closed")
			return
		}
		proof := map[string]any{"s": "open", "run": key, "runKey": key, "stage": stage, "gk": group, "sl": stage != arenaStage}
		if stage != arenaStage {
			var seed uint32
			st, known := soloDropData.Stages[stage]
			if !known || db.QueryRowContext(r.Context(), `SELECT d.seed FROM op_group_drop_runs d JOIN op_group_drop_members m ON m.group_key=d.group_key
   WHERE BINARY d.group_key=BINARY ? AND d.stage=? AND d.terminal_account IS NULL AND m.account_id=? AND BINARY m.run_key=BINARY ?`, group, stage, id, key).Scan(&seed) != nil || seed == 0 {
				failure(w, 409, "closed")
				return
			}
			proof["cap"], proof["seed"] = soloMakeCap(st), seed
		}
		out := map[string]any{"trip": p.Trip, "snap": json.RawMessage(snapshot), "proof": proof}
		if a.Claim {
			if a.Group == "" || a.Group != group {
				failure(w, 400, "bad")
				return
			}
			var secret [24]byte
			if _, e := rand.Read(secret[:]); e != nil {
				failure(w, 500, "internal")
				return
			}
			ticket := hex.EncodeToString(secret[:])
			hash := sha256.Sum256([]byte(ticket))
			result, e := db.ExecContext(r.Context(), `UPDATE party_durable_members m JOIN party_durable_rooms r ON r.group_key=m.group_key
   SET m.ticket=?,m.ticket_expiry=UTC_TIMESTAMP(6)+INTERVAL 5 MINUTE WHERE m.group_key=? AND m.account_id=?
   AND m.run_key=? AND m.char_id=? AND r.ended_at IS NULL AND r.expires_at>UTC_TIMESTAMP(6)`, hash[:], group, id, key, a.Char)
			if e != nil {
				failure(w, 500, "internal")
				return
			}
			if n, _ := result.RowsAffected(); n != 1 {
				failure(w, 409, "closed")
				return
			}
			out["ticket"] = ticket
		}
		w.Header().Set("Cache-Control", "no-store")
		reply(w, 200, out)
	})
}

func maintainDurablePartyRetention(ctx context.Context, db *sql.DB) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		cleanup, cancel := context.WithTimeout(ctx, 10*time.Second)
		// Cascade only this bounded set of expired room checkpoints.
		_, _ = db.ExecContext(cleanup, "DELETE FROM party_durable_rooms WHERE expires_at<=UTC_TIMESTAMP(6) ORDER BY expires_at LIMIT 200")
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
