package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
)

//go:embed endless_verify_schema.sql
var endlessVerifyDDL string

const towerClaimLease = 20 * time.Minute

// Keep the persisted status within endless_local_runs.result VARCHAR(16).
const towerVerifyFailed = "verifyFailed"

type rankEnvelope struct {
	Wave   int             `json:"wave"`
	Seed   uint32          `json:"seed"`
	Char   json.RawMessage `json:"char"`
	Preset json.RawMessage `json:"preset,omitempty"`
	Stream towerStream     `json:"stream"`
}
type rankJob struct {
	RunID, Owner, Lease uint64
	Attempts            int
	CharID              string
	Date                time.Time
	Replay              rankEnvelope
}
type rankPlayback struct {
	Ticks  int        `json:"ticks"`
	Checks []string   `json:"checks"`
	Claim  towerClaim `json:"claim"`
	Error  string     `json:"error,omitempty"`
}

func queueTowerVerification(tx *sql.Tx, s towerRun) error {
	replay := rankEnvelope{s.Wave, s.Seed, s.Snapshot, s.Preset, s.Stream}
	if err := rankSafeSnapshot(s.Snapshot); err != nil {
		return err
	}
	raw, err := json.Marshal(replay)
	if err != nil {
		return err
	}
	if len(raw) > 8<<20 {
		return endlessRule("bad")
	}
	_, err = tx.Exec("INSERT IGNORE INTO endless_rank_jobs(run_id,account_id,char_id,payload) VALUES(?,?,?,?)", s.ID, s.Owner, s.Char, raw)
	return err
}

// The headless verifier receives a server-issued character snapshot, not
// HTML or custom script. Reject markup-bearing fields before using the
// game's existing renderers, including strings in nested loadout fields.
func rankSafeSnapshot(raw json.RawMessage) error {
	if len(raw) == 0 || len(raw) > 256<<10 {
		return endlessRule("bad")
	}
	var tree map[string]any
	if json.Unmarshal(raw, &tree) != nil || tree == nil {
		return endlessRule("bad")
	}
	var walk func(any, int) bool
	walk = func(v any, d int) bool {
		if d > 20 {
			return false
		}
		switch x := v.(type) {
		case string:
			return len(x) <= 1024 && !strings.ContainsAny(x, "<>\x00")
		case []any:
			for _, a := range x {
				if !walk(a, d+1) {
					return false
				}
			}
		case map[string]any:
			for k, a := range x {
				if k == "__proto__" || k == "constructor" || k == "prototype" || !walk(k, d+1) || !walk(a, d+1) {
					return false
				}
			}
		}
		return true
	}
	if !walk(tree, 0) {
		return endlessRule("bad")
	}
	return nil
}
func nextRankJob(ctx context.Context, db *sql.DB) (rankJob, error) {
	var j rankJob
	var raw []byte
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return j, e
	}
	defer tx.Rollback()
	e = tx.QueryRowContext(ctx, `SELECT run_id,account_id,char_id,attempts,lease,payload,created_at FROM endless_rank_jobs
 WHERE state IN ('queued','working') AND available_at<=UTC_TIMESTAMP() ORDER BY available_at,run_id LIMIT 1 FOR UPDATE`).Scan(&j.RunID, &j.Owner, &j.CharID, &j.Attempts, &j.Lease, &raw, &j.Date)
	if e != nil {
		return j, e
	}
	if e = json.Unmarshal(raw, &j.Replay); e != nil {
		return j, e
	}
	j.Attempts++
	j.Lease++
	if _, e = tx.ExecContext(ctx, "UPDATE endless_rank_jobs SET state='working',attempts=?,lease=?,available_at=UTC_TIMESTAMP()+INTERVAL ? SECOND WHERE run_id=?", j.Attempts, j.Lease, int(towerClaimLease/time.Second), j.RunID); e != nil {
		return j, e
	}
	return j, tx.Commit()
}
func rankMatches(j rankJob, out rankPlayback) bool {
	a, b := j.Replay.Stream.Claim, out.Claim
	if a == nil || out.Error != "" || out.Ticks != j.Replay.Stream.Ticks || out.Ticks < 1 || len(out.Checks) != out.Ticks/30 || !slices.Equal(j.Replay.Stream.Checks, out.Checks) {
		return false
	}
	return a.Cleared == b.Cleared && a.Wave == b.Wave && a.BestWave == b.BestWave && a.Points == b.Points && a.Score == b.Score
}
func finishRankJob(ctx context.Context, db *sql.DB, j rankJob, out rankPlayback, replayErr error) error {
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return e
	}
	defer tx.Rollback()
	// Same lock order as tower settlement: save row, run row, then ranking job.
	var rev uint64
	if e = tx.QueryRow("SELECT rev FROM account_saves WHERE account_id=? FOR UPDATE", j.Owner).Scan(&rev); e != nil {
		return e
	}
	s, e := towerByID(tx, j.RunID, j.Owner)
	if e != nil {
		return e
	}
	var runState string
	var lease uint64
	if e = tx.QueryRow("SELECT state,lease FROM endless_rank_jobs WHERE run_id=? FOR UPDATE", j.RunID).Scan(&runState, &lease); e != nil {
		return e
	}
	if runState != "working" || lease != j.Lease {
		return tx.Commit()
	}
	state, result, verdict := "rejected", "cheat", "replay_mismatch"
	if replayErr != nil || out.Error != "" {
		if j.Attempts < 3 {
			tries := max(1, j.Attempts)
			if _, e = tx.Exec("UPDATE endless_rank_jobs SET state='queued',available_at=UTC_TIMESTAMP()+INTERVAL ? SECOND,verdict='worker_retry' WHERE run_id=?", 30*tries, j.RunID); e != nil {
				return e
			}
			return tx.Commit()
		}
		state, result, verdict = "failed", towerVerifyFailed, "worker_failed"
	} else if rankMatches(j, out) {
		var character struct{ Name, Job, Promotion string }
		if json.Unmarshal(j.Replay.Char, &character) != nil {
			return endlessRule("bad")
		}
		if character.Promotion != "" {
			character.Job = character.Promotion
		}
		if !endlessJobFilter.MatchString(character.Job) || character.Name == "" || len(character.Name) > 128 {
			return endlessRule("bad")
		}
		s.Stream = j.Replay.Stream
		if !towerClaimOK(s, out.Claim) {
			return endlessRule("bad")
		}
		if e = towerApplyProgressTx(tx, s, &out.Claim); e != nil {
			return e
		}
		if s.Mode == "tower" && out.Claim.Score > 0 {
			if _, e = tx.Exec("INSERT INTO endless_verified_results(account_id,char_id,char_name,job,score,wave,verified_at) VALUES(?,?,?,?,?,?,?)", j.Owner, j.CharID, character.Name, character.Job, out.Claim.Score, out.Claim.Wave, j.Date); e != nil {
				return e
			}
		}
		state, result, verdict = "verified", "verified", "replay_match"
	}
	if _, e = tx.Exec("UPDATE endless_rank_jobs SET state=?,verdict=? WHERE run_id=?", state, verdict, j.RunID); e != nil {
		return e
	}
	if _, e = tx.Exec("UPDATE endless_local_runs SET result=?,updated_at=UTC_TIMESTAMP(3) WHERE id=?", result, j.RunID); e != nil {
		return e
	}
	return tx.Commit()
}

type towerVerifier func(context.Context, rankEnvelope) (rankPlayback, error)

func serveRankQueue(ctx context.Context, db *sql.DB, verify towerVerifier) {
	timer := time.NewTicker(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		j, e := nextRankJob(ctx, db)
		if errors.Is(e, sql.ErrNoRows) {
			continue
		}
		if e != nil {
			log.Printf("endless ranking queue: %v", e)
			continue
		}
		replayCtx, cancel := context.WithTimeout(ctx, 9*time.Minute)
		replay, e := verify(replayCtx, j.Replay)
		cancel()
		if e != nil || replay.Error != "" {
			log.Printf("endless ranking browser run %d: %v %s", j.RunID, e, replay.Error)
		}
		finishCtx, finish := context.WithTimeout(ctx, 8*time.Second)
		if err := finishRankJob(finishCtx, db, j, replay, e); err != nil {
			log.Printf("endless ranking store run %d: %v", j.RunID, err)
		}
		finish()
	}
}
func towerRankState(ctx context.Context, tx *sql.Tx, account uint64, char string) (pending bool, verdict string, err error) {
	var state string
	err = tx.QueryRowContext(ctx, "SELECT state,verdict FROM endless_rank_jobs WHERE account_id=? AND char_id=? ORDER BY run_id DESC LIMIT 1", account, char).Scan(&state, &verdict)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
		return
	}
	pending = state == "queued" || state == "working"
	if verdict == "" {
		verdict = state
	}
	return
}
func towerRankCanStart(tx *sql.Tx, owner uint64) error {
	var count int
	if e := tx.QueryRow("SELECT COUNT(*) FROM endless_rank_jobs WHERE account_id=? AND state IN ('queued','working')", owner).Scan(&count); e != nil {
		return fmt.Errorf("read ranking quota: %w", e)
	}
	if count >= 2 {
		return endlessRule("pending")
	}
	return nil
}
