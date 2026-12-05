package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"time"
)

//go:embed arena_group_schema.sql
var arenaGroupDDL string

func arenaGroupSchema(db *sql.DB) error {
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='arena_group_finishes'").Scan(&n); err != nil {
		return err
	}
	if n != 0 {
		return nil
	}
	// The production DSN executes one statement, not a multi-statement script.
	_, err := db.Exec(arenaGroupDDL)
	return err
}

var arenaBossSet = func() map[string]bool {
	out := make(map[string]bool, len(arenaBosses))
	for _, id := range arenaBosses {
		out[id] = true
	}
	return out
}()

const arenaBossSpawn = 60 * time.Second // Original arena deck: all bosses spawn at 1:00.
const arenaNetworkTolerance = 2 * time.Second

type arenaGroupWitness struct {
	started    time.Time
	ended      bool
	registered map[uint64]string
	played     map[uint64]bool
	live       map[uint64]string
	dead       map[string]bool
	// Deduplicate network entity IDs within the current host epoch.
	seen map[uint64]bool
}

type arenaGroupFinish struct {
	key     string
	host    uint64
	members map[uint64]string
	cleared bool
}

func (h *runHub) registerGroupArena(group string, id uint64, run string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	room := h.rooms[group]
	if room == nil || room.dropPlan.stage != arenaStage || !room.allowed[id] || room.arena.ended ||
		len(room.peers) == 0 && time.Now().After(room.expires) {
		return false
	}
	g := &room.arena
	if g.registered == nil {
		g.registered = map[uint64]string{}
	}
	if original := g.registered[id]; original != "" && original != run {
		return false
	}
	g.registered[id] = run
	return true
}

func (a *arenaGroupWitness) goSince(now time.Time, seconds *float64) {
	if a.started.IsZero() && !a.ended && seconds != nil && *seconds >= 0 && *seconds <= 10 {
		a.started = now.Add(time.Duration(*seconds * float64(time.Second)))
	}
}

func (a *arenaGroupWitness) playedAt(id uint64, now time.Time) {
	if a.ended || a.started.IsZero() || now.Before(a.started) || a.registered[id] == "" {
		return
	}
	if a.played == nil {
		a.played = map[uint64]bool{}
	}
	a.played[id] = true
}

func (a *arenaGroupWitness) hostChanged() {
	// Do not consider stale mob IDs from the previous host a second kill.
	// Already observed boss kinds stay counted; the new host resends living mobs.
	a.live, a.seen = nil, nil
}

func (a *arenaGroupWitness) observe(now time.Time, raw []byte) {
	if a.ended || a.started.IsZero() || now.Sub(a.started) < arenaBossSpawn-arenaNetworkTolerance {
		return
	}
	var pkt struct {
		New  [][]json.RawMessage `json:"n"`
		Dead []uint64            `json:"d"`
		Gone []uint64            `json:"g"`
	}
	if json.Unmarshal(raw, &pkt) != nil || len(pkt.New) > 256 || len(pkt.Dead) > 2048 || len(pkt.Gone) > 2048 {
		return
	}
	if a.live == nil {
		a.live, a.seen = map[uint64]string{}, map[uint64]bool{}
	}
	if a.dead == nil {
		a.dead = map[string]bool{}
	}
	for _, fields := range pkt.New {
		if len(fields) != 7 || len(a.seen) >= len(arenaBosses)*4 {
			continue
		}
		var id uint64
		var boss string
		var maxHP, hp int
		if json.Unmarshal(fields[0], &id) != nil || id == 0 || json.Unmarshal(fields[1], &boss) != nil ||
			!arenaBossSet[boss] || a.seen[id] || a.dead[boss] ||
			json.Unmarshal(fields[3], &maxHP) != nil || json.Unmarshal(fields[6], &hp) != nil ||
			maxHP < 1 || hp < 1 || hp > maxHP {
			continue
		}
		a.live[id] = boss
		a.seen[id] = true
	}
	for _, id := range pkt.Dead {
		if boss := a.live[id]; boss != "" {
			a.dead[boss] = true
			delete(a.live, id)
		}
	}
	for _, id := range pkt.Gone {
		delete(a.live, id)
	}
}

func (a *arenaGroupWitness) finish(group string, host uint64, now time.Time, peers map[uint64]*runPeer, win bool) *arenaGroupFinish {
	if a.ended || a.registered[host] == "" {
		return nil
	}
	a.ended = true
	out := &arenaGroupFinish{key: group, host: host, members: make(map[uint64]string)}
	for id := range peers {
		if key := a.registered[id]; key != "" && a.played[id] {
			out.members[id] = key
		}
	}
	out.cleared = win && !a.started.IsZero() && now.Sub(a.started) >= arenaBossSpawn-arenaNetworkTolerance &&
		len(a.dead) == len(arenaBosses) && len(out.members) >= 2 && out.members[host] != ""
	return out
}

func persistGroupArena(db *sql.DB, finish *arenaGroupFinish) {
	members, err := json.Marshal(finish.members)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	// When players refresh their result, this record remains tied to their
	// original authenticated ready room and individual registered run keys.
	_, err = db.ExecContext(ctx, `INSERT INTO arena_group_finishes(group_key,host_account,eligible,confirmations,cleared)
	 VALUES(?,?,?,'{}',?) ON DUPLICATE KEY UPDATE group_key=group_key`, finish.key, finish.host, members, finish.cleared)
	if err != nil {
		log.Printf("競技場組隊結算未能保存: %v", err)
	}
}

func arenaGroupKillsOK(kills map[string]int) bool {
	if len(kills) < len(arenaBosses) || len(kills) > 128 {
		return false
	}
	for _, boss := range arenaBosses {
		if kills[boss] < 1 {
			return false
		}
	}
	return true
}

// Unlike solo replay, this checks the original host's live boss events and
// corroborates the same completed round with separately authenticated
// participants. It does not recompute multiplayer damage or trust a single
// final win packet, and never writes to the leaderboard.
func arenaGroupPrize(ctx context.Context, db *sql.DB, group string, owner uint64, a arenaRequest) (arenaReply, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return arenaReply{}, err
	}
	defer tx.Rollback()
	var eligibleRaw, confirmationsRaw []byte
	var cleared bool
	var host uint64
	err = tx.QueryRowContext(ctx, "SELECT host_account,eligible,confirmations,cleared FROM arena_group_finishes WHERE group_key=? FOR UPDATE", group).Scan(&host, &eligibleRaw, &confirmationsRaw, &cleared)
	if errors.Is(err, sql.ErrNoRows) {
		// The win socket and HTTP are separate connections. A player's report
		// can arrive a little before the relay persists the final snapshot.
		return arenaReply{Queued: true}, tx.Commit()
	}
	if err != nil {
		return arenaReply{}, err
	}
	var eligible map[uint64]string
	var confirmations map[uint64]bool
	if json.Unmarshal(eligibleRaw, &eligible) != nil || json.Unmarshal(confirmationsRaw, &confirmations) != nil ||
		confirmations == nil || len(eligible) < 2 || len(eligible) > 4 || !cleared ||
		eligible[host] == "" || eligible[owner] != a.Key {
		return arenaReply{}, endlessRule("replayMismatch")
	}
	if !confirmations[owner] {
		if !arenaGroupKillsOK(a.Kills) {
			return arenaReply{}, endlessRule("replayMismatch")
		}
		confirmations[owner] = true
		raw, err := json.Marshal(confirmations)
		if err != nil {
			return arenaReply{}, err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE arena_group_finishes SET confirmations=? WHERE group_key=?", raw, group); err != nil {
			return arenaReply{}, err
		}
	}
	// Require the current host plus a separate participating player's result.
	// An account which already won still confirms the room for its teammates.
	if len(confirmations) < 2 || !confirmations[host] {
		return arenaReply{Queued: true}, tx.Commit()
	}
	ids := make([]uint64, 0, len(confirmations))
	for id, confirmed := range confirmations {
		if !confirmed || !validOpKey(eligible[id]) {
			return arenaReply{}, endlessRule("replayMismatch")
		}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	got := 0
	var mailRecipients []uint64
	for _, id := range ids {
		var present uint64
		if err = tx.QueryRowContext(ctx, "SELECT id FROM accounts WHERE id=? FOR UPDATE", id).Scan(&present); errors.Is(err, sql.ErrNoRows) && id != owner {
			continue
		}
		if err != nil {
			return arenaReply{}, err
		}
		var prizeRun string
		err = tx.QueryRowContext(ctx, "SELECT run_key FROM arena_prizes WHERE account_id=?", id).Scan(&prizeRun)
		if errors.Is(err, sql.ErrNoRows) {
			mail, err := arenaEnqueuePrize(ctx, tx, id)
			if err != nil {
				return arenaReply{}, err
			}
			prizeRun = eligible[id]
			if _, err = tx.ExecContext(ctx, "INSERT INTO arena_prizes(account_id,run_key,mail_id) VALUES(?,?,?)", id, prizeRun, mail); err != nil {
				return arenaReply{}, fmt.Errorf("group arena prize: %w", err)
			}
			mailRecipients = append(mailRecipients, id)
		} else if err != nil {
			return arenaReply{}, err
		}
		if id == owner && prizeRun == a.Key {
			got = 1
		}
	}
	return arenaGot(got), mailCommitDelivered(tx, mailRecipients...)
}
