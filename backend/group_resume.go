package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"time"
)

// These fields are the original WA profile computed by the authenticated
// client's real equipment/skill calculator. They are display and ready-check
// hints only, not a new server attestation or inventory authority.
func partyProfileNumber(v any, fallback, min, max int) int {
	n, ok := v.(float64)
	if !ok || n < float64(min) || n > float64(max) {
		return fallback
	}
	if float64(int(n)) != n {
		return fallback
	}
	return int(n)
}

func lobbySend(q *lobbyPeer, v any) {
	if q == nil || q.lobbyClosed {
		return
	}
	select {
	case q.send <- v:
	default:
		q.conn.Close()
	}
}

func lobbyPartyMembers(parties map[*lobbyPeer]*lobbyPeer, active map[uint64]*lobbyPeer, leader *lobbyPeer, runs *runHub) []map[string]any {
	members := []map[string]any{}
	for q, l := range parties {
		if l != leader {
			continue
		}
		look := map[string]any{}
		if raw, ok := q.state["look"].(json.RawMessage); ok {
			json.Unmarshal(raw, &look)
		} else if v, ok := q.state["look"].(map[string]any); ok {
			look = v
		}
		job := look["job"]
		if job == nil {
			job = "swordsman"
		}
		gender := look["gender"]
		if gender == nil {
			gender = "male"
		}
		profile, _ := q.profile.(map[string]any)
		inRun := runs.presence(q.runGroup).live[q.id]
		members = append(members, map[string]any{"mid": q.id, "id": q.id, "name": q.name, "job": job, "gender": gender,
			"promotion": look["promotion"], "level": partyProfileNumber(profile["level"], 1, 1, 999),
			"jobLevel":     partyProfileNumber(profile["jobLevel"], 1, 1, 999),
			"baseJobLevel": partyProfileNumber(profile["baseJobLevel"], 0, 1, 50),
			"gs":           partyProfileNumber(profile["gs"], 0, 0, 1_000_000),
			"online":       active[q.id] == q, "channel": q.room.channel, "inRun": inRun})
	}
	sort.Slice(members, func(i, j int) bool { return members[i]["mid"].(uint64) < members[j]["mid"].(uint64) })
	return members
}

const groupReconnectGrace = time.Minute

type groupRunPresence struct {
	keep bool
	live map[uint64]bool
}

func (h *runHub) presence(group string) groupRunPresence {
	if group == "" {
		return groupRunPresence{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[group]
	if r == nil {
		return groupRunPresence{}
	}
	now := time.Now()
	if !r.endedAt.IsZero() {
		return groupRunPresence{keep: now.Before(r.endedAt.Add(groupReconnectGrace))}
	}
	out := groupRunPresence{keep: len(r.peers) > 0 || now.Before(r.expires), live: map[uint64]bool{}}
	for id := range r.peers {
		out.live[id] = true
	}
	return out
}

func (h *runHub) resumeStage(group, key string, id uint64) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[group]
	if r == nil || !r.allowed[id] || !r.endedAt.IsZero() {
		return "", false
	}
	if r.dropPlan.stage == arenaStage && r.arena.registered[id] != key {
		return "", false
	}
	for other := range r.peers {
		if other != id {
			return r.dropPlan.stage, true
		}
	}
	return "", false
}

func runPresenceIDs(r *runRoom) []uint64 {
	ids := make([]uint64, 0, len(r.allowed))
	for id := range r.allowed {
		ids = append(ids, id)
	}
	return ids
}

// Notify only after releasing the run mutex. Lobby updates take lobby mutex
// first and may read a run snapshot, never in the opposite lock order.
func (h *runHub) announcePresence(ids []uint64) {
	if len(ids) != 0 && h.onPresence != nil {
		h.onPresence(ids)
	}
}

// Extends the original op:runstate used by restore; stock solo callers are
// unchanged. The browser snapshot supplies the local character state only.
// The bound run key, current group and drop metadata come from the server.
func opGroupResume(w http.ResponseWriter, r *http.Request, db *sql.DB, runs *runHub, id uint64, a opRequest) {
	if !validOpKey(a.GK) || !validOpKey(a.Key) || !validOpKey(a.Char) {
		opFail(w, "bad", 400)
		return
	}
	stageID, ok := runs.resumeStage(a.GK, a.Key, id)
	if !ok {
		opFail(w, "closed", 409)
		return
	}
	if stageID == arenaStage {
		var key string
		err := db.QueryRowContext(r.Context(), `SELECT rr.run_key FROM op_runs rr
   JOIN game_runs g ON g.account_id=rr.account_id AND g.run_key=rr.run_key AND g.stage=rr.stage
   WHERE rr.group_key=? AND rr.account_id=? AND rr.run_key=? AND rr.stage=? AND rr.finished=0
   AND BINARY g.char_id=BINARY ?`, a.GK, id, a.Key, arenaStage, a.Char).Scan(&key)
		if errors.Is(err, sql.ErrNoRows) {
			opFail(w, "closed", 409)
			return
		}
		if err != nil {
			opFail(w, "internal", 500)
			return
		}
		reply(w, 200, map[string]any{"s": "open", "run": key, "runKey": key, "stage": stageID, "gk": a.GK, "sl": false})
		return
	}
	var key, stage string
	var seed uint32
	err := db.QueryRowContext(r.Context(), `SELECT m.run_key,rr.stage,d.seed
  FROM op_group_drop_members m
  JOIN op_runs rr ON rr.account_id=m.account_id AND rr.run_key=m.run_key AND rr.group_key=m.group_key
  JOIN game_runs g ON g.account_id=m.account_id AND g.run_key=m.run_key AND g.stage=rr.stage
  JOIN op_group_drop_runs d ON d.group_key=m.group_key AND d.stage=rr.stage
  WHERE m.group_key=? AND m.account_id=? AND m.run_key=? AND BINARY g.char_id=BINARY ?
  AND rr.finished=0 AND d.terminal_account IS NULL`, a.GK, id, a.Key, a.Char).Scan(&key, &stage, &seed)
	if errors.Is(err, sql.ErrNoRows) {
		opFail(w, "closed", 409)
		return
	}
	if err != nil {
		opFail(w, "internal", 500)
		return
	}
	catalog, ok := soloDropData.Stages[stage]
	if stage != stageID || !ok || seed == 0 {
		opFail(w, "closed", 409)
		return
	}
	reply(w, 200, map[string]any{"s": "open", "run": key, "runKey": key, "stage": stage, "gk": a.GK, "sl": true, "seed": seed, "cap": soloMakeCap(catalog)})
}
