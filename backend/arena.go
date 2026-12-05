package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
)

//go:embed arena_schema.sql
var arenaDDL string

const arenaStage = "mvp_arena"
const arenaPrizeCard = 94147
const arenaMaxReplayBytes = 6 << 20

// Bundled 7e733d390 builds this list as unique stage bosses and rare
// bosses, excluding goblin_king_t and enemies without a Boss class.
var arenaBosses = []string{
	"eclipse", "toad", "dragon_fly", "vocal", "mastering", "tarou_bite", "tarou_plague",
	"tarou_burrow", "golden_thief_bug", "ghostring", "penomena", "drake", "deviace", "strouf",
	"king_dramoh", "kraken", "angeling", "deviling", "vagabond_wolf", "eddga", "skeleton_general",
	"cat_o_nine_tail", "hyegun", "moonlight", "dancing_dragon", "live_peach_tree", "wanderer",
	"wooden_golem", "rice_cake_boy", "spring_rabbit", "bacsojin", "dark_snake_lord", "gef_argiope",
	"kobold_axe", "kobold_hammer", "kobold_mace", "kobold_leader", "goblin_leader", "goblin_king", "high_orc",
}

func arenaSchema(db *sql.DB) error {
	tables := []string{"arena_runs", "arena_prizes"}
	for i, stmt := range strings.Split(strings.TrimSuffix(strings.TrimSpace(arenaDDL), ";"), ";") {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?", tables[i]).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			if _, err := db.Exec(stmt); err != nil {
				return fmt.Errorf("建立競技場資料表 %s 失敗: %w", tables[i], err)
			}
		}
	}
	return nil
}

type arenaReplay struct {
	Ticks   int      `json:"ticks"`
	Moves   []int    `json:"moves"`
	Checks  []string `json:"checks"`
	Actions [][]int  `json:"actions"`
}
type arenaEnvelope struct {
	Seed   uint32          `json:"seed"`
	Char   json.RawMessage `json:"char"`
	Bank   uint8           `json:"bank"`
	Ach    json.RawMessage `json:"ach,omitempty"`
	Pets   json.RawMessage `json:"pets,omitempty"`
	Replay *arenaReplay    `json:"replay,omitempty"`
}
type arenaPlayback struct {
	Ticks  int            `json:"ticks"`
	Checks []string       `json:"checks"`
	Won    bool           `json:"won"`
	Kills  map[string]int `json:"kills"`
	Error  string         `json:"error,omitempty"`
}
type arenaJob struct {
	Owner, Lease uint64
	Key          string
	Attempts     int
	Data         arenaEnvelope
}
type arenaRequest struct {
	Key    string         `json:"key"`
	Char   string         `json:"char"`
	Bank   uint8          `json:"bank"`
	Replay *arenaReplay   `json:"replay"`
	Kills  map[string]int `json:"kills"`
}
type arenaReply struct {
	Got    *int `json:"got,omitempty"`
	Queued bool `json:"queued,omitempty"`
}

func arenaGot(v int) arenaReply { return arenaReply{Got: &v} }

// Require ordinary real-time play without tying eligibility to a session age.
func arenaElapsedValid(ticks int, elapsedMS int64) bool {
	steps := int64(ticks)
	if steps < 0 || steps/60 > (1<<63-1)/1000-1 {
		return false
	}
	runMS := steps/60*1000 + steps%60*1000/60
	return runMS-10000 <= elapsedMS
}

func arenaReplayValid(r *arenaReplay, elapsedMS int64) bool {
	if r == nil || r.Ticks < 60*60 || !arenaElapsedValid(r.Ticks, elapsedMS) || len(r.Checks) != r.Ticks/30 || len(r.Moves)%3 != 0 {
		return false
	}
	for _, h := range r.Checks {
		if !towerCheckRE.MatchString(h) {
			return false
		}
	}
	total := 0
	for i := 0; i < len(r.Moves); i += 3 {
		x, y, n := r.Moves[i], r.Moves[i+1], r.Moves[i+2]
		if x < -1024 || x > 1024 || y < -1024 || y > 1024 || x*x+y*y > 1025*1025 || n < 1 || n > r.Ticks-total {
			return false
		}
		total += n
	}
	// The engine's movement update does not run during some paused/final
	// ticks. The replay reproduces those skips and validates final hashes.
	if total == 0 {
		return false
	}
	last := 0
	for _, a := range r.Actions {
		if len(a) != 3 || a[0] < last || a[0] > r.Ticks || a[1] < 0 || a[1] > 14 || a[2] < -1 || a[2] > 32 || a[2] < 0 && a[1] != 1 {
			return false
		}
		last = a[0]
	}
	return true
}
func arenaMatches(spec arenaEnvelope, out arenaPlayback) bool {
	r := spec.Replay
	if r == nil || out.Error != "" || !out.Won || out.Ticks != r.Ticks || !slices.Equal(out.Checks, r.Checks) {
		return false
	}
	for _, boss := range arenaBosses {
		if out.Kills[boss] < 1 {
			return false
		}
	}
	return true
}

// Client STAT allocation: starts with 48 points, each Base Lv adds
// floor(previous level / 5)+3, and each stat increment costs
// floor((current stat - 1)/10)+2. Both level and raw stats cap at 99.
func arenaStatsValid(raw json.RawMessage) bool {
	var c struct {
		Level int            `json:"level"`
		Stats map[string]int `json:"stats"`
	}
	if json.Unmarshal(raw, &c) != nil || c.Level < 1 || c.Level > 99 {
		return false
	}
	available := 48
	for lv := 1; lv < c.Level; lv++ {
		available += lv/5 + 3
	}
	for _, key := range []string{"str", "agi", "vit", "int", "dex", "luk"} {
		n := c.Stats[key]
		if n < 1 || n > 99 {
			return false
		}
		for x := 1; x < n; x++ {
			available -= (x-1)/10 + 2
		}
	}
	return available >= 0
}

// The existing character snapshot projector uses the account-owned character
// and only its equipped inventory; historical client-authored kills, run
// points and inventory outside the equipped loadout are not part of the proof.
func arenaSnapshot(tx *sql.Tx, id uint64, char string) (arenaEnvelope, error) {
	var raw []byte
	var out arenaEnvelope
	if err := tx.QueryRow("SELECT doc FROM account_saves WHERE account_id=? FOR UPDATE", id).Scan(&raw); err != nil {
		return out, err
	}
	save, err := parseTradeSave(raw)
	if err != nil {
		return out, err
	}
	// Arena uses the current account save, not a previous tower checkpoint.
	snap, _, err := towerSnapshot(save.doc, save, char, emptyEndlessRecord())
	if err != nil {
		return out, err
	}
	if err = rankSafeSnapshot(snap); err != nil {
		return out, err
	}
	if !arenaStatsValid(snap) {
		return out, endlessRule("stats")
	}
	out.Char = snap
	for key, target := range map[string]*json.RawMessage{"achievements.v1": &out.Ach, "pets.v1": &out.Pets} {
		var enc string
		if raw := save.doc[key]; len(raw) > 0 && json.Unmarshal(raw, &enc) == nil && rankSafeSnapshot(json.RawMessage(enc)) == nil {
			*target = json.RawMessage(enc)
		}
	}
	return out, nil
}

func arenaStart(ctx context.Context, db *sql.DB, id uint64, a arenaRequest) (arenaEnvelope, error) {
	var out arenaEnvelope
	if !validOpKey(a.Key) || a.Char == "" || a.Char == "dev" || len(a.Char) > 128 || a.Bank > 1 {
		return out, endlessRule("bad")
	}
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	var group string
	var stage, character string
	var finished bool
	e = tx.QueryRowContext(ctx, `SELECT g.stage,g.char_id,COALESCE(o.group_key,''),o.finished
 FROM game_runs g JOIN op_runs o ON o.account_id=g.account_id AND o.run_key=g.run_key
 WHERE g.account_id=? AND g.run_key=?`, id, a.Key).Scan(&stage, &character, &group, &finished)
	if errors.Is(e, sql.ErrNoRows) || e == nil && (stage != arenaStage || character != a.Char || group != "" || finished) {
		return out, endlessRule("bad")
	}
	if e != nil {
		return out, e
	}
	snap, e := arenaSnapshot(tx, id, a.Char)
	if e != nil {
		return out, e
	}
	var state, priorChar string
	var ctxRaw []byte
	e = tx.QueryRowContext(ctx, "SELECT char_id,seed,bank,snapshot,contexts,state FROM arena_runs WHERE account_id=? AND run_key=? FOR UPDATE", id, a.Key).Scan(&priorChar, &out.Seed, &out.Bank, &out.Char, &ctxRaw, &state)
	if e == nil {
		if state != "open" || priorChar != a.Char || out.Bank != a.Bank {
			return out, endlessRule("bad")
		}
		if e = json.Unmarshal(ctxRaw, &out); e != nil {
			return arenaEnvelope{}, e
		}
		return out, tx.Commit()
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return out, e
	}
	// An older run may still be in progress. Never delete its proof snapshot
	// based only on wall-clock age.
	seed, e := newTowerSeed()
	if e != nil {
		return out, e
	}
	out = snap
	out.Seed = seed
	out.Bank = a.Bank
	ctxRaw, e = json.Marshal(map[string]json.RawMessage{"ach": out.Ach, "pets": out.Pets})
	if e != nil {
		return arenaEnvelope{}, e
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO arena_runs(account_id,run_key,char_id,seed,bank,snapshot,contexts) VALUES(?,?,?,?,?,?,?)", id, a.Key, a.Char, seed, a.Bank, []byte(out.Char), ctxRaw)
	if e != nil {
		return arenaEnvelope{}, e
	}
	return out, tx.Commit()
}

func arenaPrize(ctx context.Context, db *sql.DB, id uint64, a arenaRequest) (arenaReply, error) {
	if !validOpKey(a.Key) {
		return arenaReply{}, endlessRule("bad")
	}
	var group, stage string
	e := db.QueryRowContext(ctx, "SELECT COALESCE(group_key,''),stage FROM op_runs WHERE account_id=? AND run_key=?", id, a.Key).Scan(&group, &stage)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return arenaReply{}, e
	}
	if group != "" {
		if stage != arenaStage || a.Replay != nil {
			return arenaReply{}, endlessRule("bad")
		}
		return arenaGroupPrize(ctx, db, group, id, a)
	}
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return arenaReply{}, e
	}
	defer tx.Rollback()
	var state, prizeRun string
	var hasStoredProof bool
	var elapsed int64
	// Always take the owner row before arena run/prize rows. Different
	// completed runs for the same account cannot pay concurrently.
	var owner uint64
	if e = tx.QueryRowContext(ctx, "SELECT id FROM accounts WHERE id=? FOR UPDATE", id).Scan(&owner); e != nil {
		return arenaReply{}, e
	}
	e = tx.QueryRowContext(ctx, "SELECT run_key FROM arena_prizes WHERE account_id=?", id).Scan(&prizeRun)
	if e == nil {
		got := 0
		if prizeRun == a.Key {
			got = 1
		}
		return arenaGot(got), tx.Commit()
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return arenaReply{}, e
	}
	e = tx.QueryRowContext(ctx, "SELECT state,TIMESTAMPDIFF(MICROSECOND,created_at,UTC_TIMESTAMP(3)) DIV 1000,replay IS NOT NULL FROM arena_runs WHERE account_id=? AND run_key=? FOR UPDATE", id, a.Key).Scan(&state, &elapsed, &hasStoredProof)
	if errors.Is(e, sql.ErrNoRows) {
		return arenaReply{}, endlessRule("verificationUnavailable")
	}
	if e != nil {
		return arenaReply{}, e
	}
	switch state {
	case "queued", "working":
		return arenaReply{Queued: true}, tx.Commit()
	case "rejected":
		return arenaReply{}, endlessRule("replayMismatch")
	case "failed":
		if hasStoredProof {
			return arenaReply{}, endlessRule("verificationFailedSaved")
		}
		return arenaReply{}, endlessRule("verificationUnavailable")
	case "verified": // An already awarded account with an independent winning run.
		return arenaGot(0), tx.Commit()
	case "open":
		if !arenaReplayValid(a.Replay, elapsed) {
			return arenaReply{}, endlessRule("bad")
		}
		var w, q int // queue limits are per account, separate from one-time prize.
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(state IN ('queued','working')),0) FROM arena_runs WHERE account_id=? AND state<>'open' AND (state IN ('queued','working') OR available_at>=UTC_TIMESTAMP()-INTERVAL 1 DAY)", id).Scan(&w, &q); e != nil {
			return arenaReply{}, e
		}
		if q >= 2 || w >= 64 {
			return arenaReply{}, endlessRule("busy")
		}
		encoded, e := json.Marshal(a.Replay)
		if e != nil {
			return arenaReply{}, e
		}
		if len(encoded) > arenaMaxReplayBytes {
			return arenaReply{}, endlessRule("replayTooLarge")
		}
		if _, e = tx.ExecContext(ctx, "UPDATE arena_runs SET replay=?,state='queued',available_at=UTC_TIMESTAMP() WHERE account_id=? AND run_key=? AND state='open'", encoded, id, a.Key); e != nil {
			return arenaReply{}, e
		}
		return arenaReply{Queued: true}, tx.Commit()
	default:
		return arenaReply{}, endlessRule("bad")
	}
}
func arenaHTTP(w http.ResponseWriter, r *http.Request, db *sql.DB, id uint64, start bool) {
	var a arenaRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, arenaMaxReplayBytes))
	if err := dec.Decode(&a); err != nil {
		var max *http.MaxBytesError
		if errors.As(err, &max) {
			failure(w, http.StatusRequestEntityTooLarge, "replayTooLarge")
			return
		}
		failure(w, 400, "bad")
		return
	}
	var trailing json.RawMessage
	if err := dec.Decode(&trailing); err != io.EOF {
		var max *http.MaxBytesError
		if errors.As(err, &max) {
			failure(w, http.StatusRequestEntityTooLarge, "replayTooLarge")
			return
		}
		failure(w, 400, "bad")
		return
	}
	var out any
	var e error
	if start {
		out, e = arenaStart(r.Context(), db, id, a)
	} else {
		out, e = arenaPrize(r.Context(), db, id, a)
	}
	if e == nil {
		reply(w, 200, out)
		return
	}
	switch endlessWhy(e) {
	case "char", "bad", "stats", "replayMismatch":
		failure(w, 400, endlessWhy(e))
	case "busy":
		failure(w, 409, "busy")
	case "replayTooLarge":
		failure(w, http.StatusRequestEntityTooLarge, "replayTooLarge")
	case "verificationFailedSaved":
		failure(w, http.StatusConflict, "verificationFailedSaved")
	case "verificationUnavailable":
		failure(w, 501, "verificationUnavailable")
	default:
		log.Printf("arena API: %v", e)
		failure(w, 500, "internal")
	}
}

func arenaNextJob(ctx context.Context, db *sql.DB) (arenaJob, error) {
	var j arenaJob
	var raw, ctxRaw []byte
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return j, e
	}
	defer tx.Rollback()
	e = tx.QueryRowContext(ctx, `SELECT account_id,run_key,attempts,lease,seed,bank,snapshot,contexts,replay FROM arena_runs
 WHERE state IN ('queued','working') AND available_at<=UTC_TIMESTAMP() ORDER BY available_at,account_id,run_key LIMIT 1 FOR UPDATE`).Scan(&j.Owner, &j.Key, &j.Attempts, &j.Lease, &j.Data.Seed, &j.Data.Bank, &j.Data.Char, &ctxRaw, &raw)
	if e != nil {
		return j, e
	}
	if e = json.Unmarshal(ctxRaw, &j.Data); e != nil {
		return j, e
	}
	if e = json.Unmarshal(raw, &j.Data.Replay); e != nil {
		return j, e
	}
	j.Lease++
	j.Attempts++
	_, e = tx.ExecContext(ctx, "UPDATE arena_runs SET state='working',lease=?,attempts=?,available_at=UTC_TIMESTAMP()+INTERVAL ? SECOND WHERE account_id=? AND run_key=?", j.Lease, j.Attempts, arenaReplayLeaseSeconds(j.Data.Replay), j.Owner, j.Key)
	if e != nil {
		return j, e
	}
	return j, tx.Commit()
}

func arenaFinishJob(ctx context.Context, db *sql.DB, j arenaJob, out arenaPlayback, vErr error) error {
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var owner, lease uint64
	var state string
	var mailRecipients []uint64
	if e = tx.QueryRowContext(ctx, "SELECT id FROM accounts WHERE id=? FOR UPDATE", j.Owner).Scan(&owner); e != nil {
		return e
	}
	if e = tx.QueryRowContext(ctx, "SELECT state,lease FROM arena_runs WHERE account_id=? AND run_key=? FOR UPDATE", j.Owner, j.Key).Scan(&state, &lease); e != nil {
		return e
	}
	if state != "working" || lease != j.Lease {
		return tx.Commit()
	}
	state = "rejected"
	if vErr != nil || out.Error != "" {
		state = "failed"
		if j.Attempts < 3 {
			_, e = tx.ExecContext(ctx, "UPDATE arena_runs SET state='queued',available_at=UTC_TIMESTAMP()+INTERVAL ? SECOND WHERE account_id=? AND run_key=?", 30*j.Attempts, j.Owner, j.Key)
			if e != nil {
				return e
			}
			return tx.Commit()
		}
	} else if arenaMatches(j.Data, out) {
		var exists int
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM arena_prizes WHERE account_id=?", j.Owner).Scan(&exists); e != nil {
			return e
		}
		if exists == 0 {
			id, e := arenaEnqueuePrize(ctx, tx, j.Owner)
			if e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "INSERT INTO arena_prizes(account_id,run_key,mail_id) VALUES(?,?,?)", j.Owner, j.Key, id); e != nil {
				return e
			}
			mailRecipients = append(mailRecipients, j.Owner)
		}
		state = "verified"
	}
	if state == "failed" {
		// Keep the authenticated proof for an operator retry after fixing
		// browser/resource issues. No mailbox reward was created.
		_, e = tx.ExecContext(ctx, "UPDATE arena_runs SET state=?,available_at=UTC_TIMESTAMP() WHERE account_id=? AND run_key=?", state, j.Owner, j.Key)
	} else {
		_, e = tx.ExecContext(ctx, "UPDATE arena_runs SET state=?,replay=NULL,available_at=UTC_TIMESTAMP() WHERE account_id=? AND run_key=?", state, j.Owner, j.Key)
	}
	if e != nil {
		return e
	}
	return mailCommitDelivered(tx, mailRecipients...)
}

func arenaEnqueuePrize(ctx context.Context, tx *sql.Tx, id uint64) (int64, error) {
	title, _ := json.Marshal(mailText{ES: "Premio: Desafío de Ms008", EN: "Prize: Ms008 Challenge", ZH: "Ms008 的挑戰獎品"})
	body, _ := json.Marshal(mailText{ES: "Has vencido a todos los jefes del Desafío de Ms008.", EN: "You defeated all bosses of the Ms008 Challenge.", ZH: "你已擊敗 Ms008 挑戰中的所有頭目。"})
	attachment, _ := json.Marshal(mailAttachment{Cards: map[int]int64{arenaPrizeCard: 1}, Bound: true})
	res, e := tx.ExecContext(ctx, "INSERT INTO game_mail(account_id,kind,title,body,attachment) VALUES(?, 'gift', ?, ?, ?)", id, title, body, attachment)
	if e != nil {
		return 0, e
	}
	return res.LastInsertId()
}
