package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"path/filepath"
	"time"
)

type arenaVerifier func(context.Context, arenaEnvelope) (arenaPlayback, error)

func arenaBrowserRunner(browser, root string) arenaVerifier {
	shared := localReplayBrowser[arenaEnvelope, arenaPlayback](browser, root, "/_arena_replay/", "arenaVerifier", arenaMaxReplayBytes+(64<<10))
	return func(ctx context.Context, p arenaEnvelope) (arenaPlayback, error) {
		if err := rankSafeSnapshot(p.Char); err != nil {
			return arenaPlayback{}, err
		}
		for _, raw := range []json.RawMessage{p.Ach, p.Pets} {
			if len(raw) > 0 && string(raw) != "null" {
				if err := rankSafeSnapshot(raw); err != nil {
					return arenaPlayback{}, err
				}
			}
		}
		if p.Replay == nil {
			return arenaPlayback{}, endlessRule("bad")
		}
		return shared(ctx, p)
	}
}

// Bound worker resources, not gameplay time. Longer proofs get more
// headless processing time, while one job cannot hold the worker forever.
func arenaReplayBudget(proof *arenaReplay) time.Duration {
	mins := 9
	if proof != nil && proof.Ticks > 0 {
		mins += min(81, proof.Ticks/12000)
	}
	return time.Duration(mins) * time.Minute
}
func arenaReplayLeaseSeconds(proof *arenaReplay) int {
	return int((arenaReplayBudget(proof) + time.Minute) / time.Second)
}

func startArenaRanking(ctx context.Context, db *sql.DB, root string) {
	browser, e := endlessBrowser()
	if e != nil {
		log.Printf("競技場重播驗證尚未啟動: %v；獎品不會從未驗證戰績發出", e)
		return
	}
	log.Printf("競技場單人重播驗證已啟動: %s", filepath.Base(browser))
	go serveArenaQueue(ctx, db, arenaBrowserRunner(browser, root))
}
func serveArenaQueue(ctx context.Context, db *sql.DB, verify arenaVerifier) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		lookup, cancel := context.WithTimeout(ctx, 5*time.Second)
		job, e := arenaNextJob(lookup, db)
		cancel()
		if errors.Is(e, sql.ErrNoRows) || errors.Is(e, context.Canceled) {
			continue
		}
		if e != nil {
			log.Printf("arena queue fetch: %v", e)
			continue
		}
		rc, stop := context.WithTimeout(ctx, arenaReplayBudget(job.Data.Replay))
		replay, e := verify(rc, job.Data)
		stop()
		if ctx.Err() != nil {
			return
		}
		if e != nil || replay.Error != "" {
			log.Printf("arena replay result for %s: %v %s", job.Key, e, replay.Error)
		}
		done, finish := context.WithTimeout(ctx, 6*time.Second)
		e = arenaFinishJob(done, db, job, replay, e)
		finish()
		if e != nil {
			log.Printf("arena queue write: %v", e)
		}
	}
}
