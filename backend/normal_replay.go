package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"slices"
	"sync"
	"time"
)

//go:embed normal_replay_schema.sql
var normalReplayDDL string

type normalReplaySpec struct {
	arenaEnvelope
	Key      string             `json:"key"`
	Stage    string             `json:"stage"`
	DropSeed uint32             `json:"dropSeed"`
	Cap      soloDropCap        `json:"cap"`
	Diff     map[string]float64 `json:"diff"`
}
type normalPlayback struct {
	arenaPlayback
	Level      int                `json:"level"`
	TotalKills int                `json:"totalKills"`
	MVPs       []string           `json:"mvps"`
	Ended      bool               `json:"ended"`
	Secs       float64            `json:"secs"`
	Disc       float64            `json:"disc"`
	BaseEXP    float64            `json:"baseExp"`
	JobEXP     float64            `json:"jobExp"`
	DR         map[string][][]int `json:"dr"`
	SK         []string           `json:"sk"`
}
type normalReplayRequest struct {
	Key    string             `json:"key"`
	Diff   map[string]float64 `json:"diff"`
	Replay *arenaReplay       `json:"replay"`
}

type normalVerifier func(context.Context, normalReplaySpec) (normalPlayback, error)

var normalReplayService struct {
	sync.RWMutex
	verify      normalVerifier
	schemaReady bool
}

// Staged rollout: only the ordinary Prontera map enters this path until the
// independent replay tests cover the other stage scripts, rare timing and resumes.
func normalProofStage(stage string) bool { return stage == "prontera" }

func normalReplaySchema(db *sql.DB) error {
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='normal_replays'`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	_, err := db.Exec(normalReplayDDL)
	return err
}
func startNormalProof(ctx context.Context, db *sql.DB, root string) {
	if err := normalReplaySchema(db); err != nil {
		log.Printf("一般副本實驗重播資料表: %v", err)
		return
	}
	normalReplayService.Lock()
	normalReplayService.schemaReady = true
	normalReplayService.Unlock()
	browser, err := endlessBrowser()
	if err != nil {
		log.Printf("一般副本實驗重播未啟動: %v", err)
		return
	}
	normalReplayService.Lock()
	normalReplayService.verify = localReplayBrowser[normalReplaySpec, normalPlayback](browser, root, "/_normal_replay/", "normalVerifier", arenaMaxReplayBytes)
	verify := normalReplayService.verify
	normalReplayService.Unlock()
	go serveNormalReplayQueue(ctx, db, verify)
	go func() {
		<-ctx.Done()
		normalReplayService.Lock()
		normalReplayService.verify = nil
		normalReplayService.Unlock()
	}()
}

func normalDifficulty(in map[string]float64) (map[string]float64, float64) {
	out := make(map[string]float64)
	mult := 1.0
	for _, d := range []struct {
		key       string
		max, solo float64
	}{
		{"count", 3, 3.5}, {"damage", 1.5, 1.75}, {"hp", 2, 2.5}, {"speed", 1.5, 1.75}, {"events", 2, 2.5},
	} {
		n := min(d.solo, max(1, in[d.key]))
		out[d.key] = n
		mult += .2 * (min(n, d.max) - 1) / (d.max - 1)
		if n > d.max {
			mult += .1 * (n - d.max) / (d.solo - d.max)
		}
	}
	for _, k := range []string{"bank", "easy"} {
		if in[k] == 1 {
			out[k] = 1
		}
	}
	out["pace"] = 1
	if in["pace"] == 2 || in["pace"] == 3 {
		out["pace"] = in["pace"]
	}
	out["pick"] = min(2, max(1, in["pick"]))
	return out, mult
}

func normalReplayLoad(tx *sql.Tx, id uint64, key string) (normalReplaySpec, normalPlayback, error) {
	var spec normalReplaySpec
	var out normalPlayback
	var raw, proof []byte
	err := tx.QueryRow("SELECT specification,playback FROM normal_replays WHERE account_id=? AND run_key=?", id, key).Scan(&raw, &proof)
	if err != nil {
		return spec, out, err
	}
	if err = json.Unmarshal(raw, &spec); err == nil && len(proof) > 0 {
		err = json.Unmarshal(proof, &out)
	}
	return spec, out, err
}
func normalReplayStart(ctx context.Context, db *sql.DB, id uint64, a normalReplayRequest) (normalReplaySpec, error) {
	var result normalReplaySpec
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	var stage, char string
	var group sql.NullString
	var done bool
	err = tx.QueryRow(`SELECT o.stage,g.char_id,o.group_key,o.finished FROM op_runs o JOIN game_runs g
        ON g.account_id=o.account_id AND g.run_key=o.run_key WHERE o.account_id=? AND o.run_key=? FOR UPDATE`, id, a.Key).Scan(&stage, &char, &group, &done)
	if err != nil {
		return result, err
	}
	if !normalProofStage(stage) || group.Valid || done || char == "" || char == "dev" {
		return result, errTradeMissing
	}
	result, _, err = normalReplayLoad(tx, id, a.Key)
	if err == nil {
		return result, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}
	cfg, err := soloReadConfig(tx, id, a.Key)
	if err != nil {
		return result, err
	}
	diff, mult := normalDifficulty(a.Diff)
	if math.Abs(mult-cfg.Mult) > 1e-6 || int(diff["pace"]) != cfg.Speed || (diff["easy"] == 1) != cfg.Easy {
		return result, errTradeMissing
	}
	snap, err := arenaSnapshot(tx, id, char)
	if err != nil {
		return result, err
	}
	seed, err := newTowerSeed()
	if err != nil {
		return result, err
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(snap.Char, &fields) != nil {
		return result, errTradeMissing
	}
	character, err := progressionDecodeCharacter(fields)
	if err != nil || character.LevelRules != progressionRules {
		return result, errTradeMissing
	}
	snap.Seed, snap.Bank = seed, uint8(diff["bank"])
	result = normalReplaySpec{arenaEnvelope: snap, Key: a.Key, Stage: stage, DropSeed: cfg.Seed, Cap: soloMakeCap(soloDropData.Stages[stage]), Diff: diff}
	raw, err := json.Marshal(result)
	if err != nil {
		return result, err
	}
	if _, err = tx.Exec("INSERT INTO normal_replays(account_id,run_key,specification) VALUES(?,?,?)", id, a.Key, raw); err != nil {
		return result, err
	}
	return result, tx.Commit()
}

func normalReplayValid(r *arenaReplay, elapsed int64, pace int) bool {
	if r == nil || r.Ticks < 1 || r.Ticks > 120000 || !arenaElapsedValid(r.Ticks, elapsed*int64(max(1, pace))) || len(r.Checks) != r.Ticks/30 || len(r.Moves)%3 != 0 {
		return false
	}
	for _, h := range r.Checks {
		if !towerCheckRE.MatchString(h) {
			return false
		}
	}
	var total, last int
	for i := 0; i < len(r.Moves); i += 3 {
		x, y, n := r.Moves[i], r.Moves[i+1], r.Moves[i+2]
		if x < -1024 || x > 1024 || y < -1024 || y > 1024 || x*x+y*y > 1025*1025 || n < 1 || n > r.Ticks-total {
			return false
		}
		total += n
	}
	for _, a := range r.Actions {
		if len(a) != 3 || a[0] < last || a[0] > r.Ticks || a[1] < 0 || a[1] > 14 || a[2] < -1 || a[2] > 32 || a[2] < 0 && a[1] != 1 {
			return false
		}
		last = a[0]
	}
	return true
}

type normalReplayStatus struct {
	State string `json:"state"`
}

func normalReplayFinish(ctx context.Context, db *sql.DB, id uint64, a normalReplayRequest) (normalReplayStatus, error) {
	var status normalReplayStatus
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return status, err
	}
	defer tx.Rollback()
	var raw []byte
	var elapsed int64
	// Lock in the same order as the settlement path.
	err = tx.QueryRow(`SELECT TIMESTAMPDIFF(MICROSECOND,started_at,UTC_TIMESTAMP(6)) DIV 1000 FROM op_runs WHERE account_id=? AND run_key=? FOR UPDATE`, id, a.Key).Scan(&elapsed)
	if err != nil {
		return status, err
	}
	err = tx.QueryRow(`SELECT state,specification FROM normal_replays WHERE account_id=? AND run_key=? FOR UPDATE`, id, a.Key).Scan(&status.State, &raw)
	if err != nil {
		return status, err
	}
	if status.State != "open" || a.Replay == nil {
		return status, tx.Commit()
	}
	var spec normalReplaySpec
	if err = json.Unmarshal(raw, &spec); err != nil {
		return status, err
	}
	if !normalReplayValid(a.Replay, elapsed, int(spec.Diff["pace"])) {
		return status, errTradeMissing
	}
	trace, err := json.Marshal(a.Replay)
	if err != nil {
		return status, err
	}
	if _, err = tx.Exec("UPDATE normal_replays SET trace=?,state='queued',retry_at=UTC_TIMESTAMP(6) WHERE account_id=? AND run_key=?", trace, id, a.Key); err != nil {
		return status, err
	}
	status.State = "queued"
	return status, tx.Commit()
}

type normalReplayJob struct {
	owner   uint64
	key     string
	attempt int
	spec    normalReplaySpec
}

func nextNormalReplay(ctx context.Context, db *sql.DB) (normalReplayJob, error) {
	var j normalReplayJob
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return j, err
	}
	defer tx.Rollback()
	// A restart does not leave an expired last attempt stuck as "running".
	if _, err = tx.Exec(`UPDATE normal_replays SET state='failed' WHERE state='running' AND attempt>=3 AND retry_at<UTC_TIMESTAMP(6)`); err != nil {
		return j, err
	}
	var spec, trace []byte
	if err = tx.QueryRow(`SELECT account_id,run_key,attempt,specification,trace FROM normal_replays
        WHERE state IN ('queued','running') AND retry_at<=UTC_TIMESTAMP(6) AND attempt<3 ORDER BY retry_at LIMIT 1 FOR UPDATE`).Scan(&j.owner, &j.key, &j.attempt, &spec, &trace); err != nil {
		return j, err
	}
	if err = json.Unmarshal(spec, &j.spec); err != nil {
		return j, err
	}
	if err = json.Unmarshal(trace, &j.spec.Replay); err != nil {
		return j, err
	}
	j.attempt++
	if _, err = tx.Exec(`UPDATE normal_replays SET attempt=?,state='running',retry_at=UTC_TIMESTAMP(6)+INTERVAL 4 MINUTE WHERE account_id=? AND run_key=?`, j.attempt, j.owner, j.key); err != nil {
		return j, err
	}
	return j, tx.Commit()
}

func saveNormalReplay(ctx context.Context, db *sql.DB, j normalReplayJob, out normalPlayback, verificationErr error) error {
	state := "verified"
	var payload any
	if verificationErr != nil {
		state = "queued"
		if j.attempt >= 3 {
			state = "failed"
		}
	} else if out.Error != "" || out.Ticks != j.spec.Replay.Ticks || !slices.Equal(out.Checks, j.spec.Replay.Checks) || out.Secs < 0 || out.Secs > 2400 || out.Disc < 0 || out.Disc > 100000 {
		state = "rejected"
		log.Printf("normal replay rejected (%s): %s", j.key, out.Error)
	} else {
		raw, err := json.Marshal(out)
		if err != nil {
			return err
		}
		payload = raw
	}
	_, err := db.ExecContext(ctx, `UPDATE normal_replays SET playback=?,state=?,retry_at=UTC_TIMESTAMP(6)+INTERVAL 15 SECOND
       WHERE account_id=? AND run_key=? AND state='running' AND attempt=?`, payload, state, j.owner, j.key, j.attempt)
	return err
}

func serveNormalReplayQueue(ctx context.Context, db *sql.DB, verify normalVerifier) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		lookup, cancel := context.WithTimeout(ctx, 5*time.Second)
		job, err := nextNormalReplay(lookup, db)
		cancel()
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("normal replay queue: %v", err)
			}
			continue
		}
		run, stop := context.WithTimeout(ctx, 3*time.Minute)
		out, err := verify(run, job.spec)
		stop()
		done, cancel := context.WithTimeout(ctx, 5*time.Second)
		finishErr := saveNormalReplay(done, db, job, out, err)
		cancel()
		if finishErr != nil && ctx.Err() == nil {
			log.Printf("normal replay save: %v", finishErr)
		}
	}
}

var normalReplayBusy = errors.New("proof worker busy")

func normalProofRoutes(mux *http.ServeMux, db *sql.DB) {
	handle := func(start bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var id uint64
			token := sha256.Sum256([]byte(r.Header.Get("x-session")))
			err := db.QueryRowContext(r.Context(), "SELECT account_id FROM sessions WHERE token_hash=? AND expires_at>UTC_TIMESTAMP()", token[:]).Scan(&id)
			if err != nil {
				opFail(w, "unauthorized", 401)
				return
			}
			var a normalReplayRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, arenaMaxReplayBytes)).Decode(&a) != nil || !validOpKey(a.Key) {
				opFail(w, "bad", 400)
				return
			}
			normalReplayService.RLock()
			verify := normalReplayService.verify
			normalReplayService.RUnlock()
			if start && verify == nil {
				opFail(w, "verificationUnavailable", 503)
				return
			}
			if start {
				spec, err := normalReplayStart(r.Context(), db, id, a)
				if err == nil {
					reply(w, 200, spec)
					return
				}
				normalReplayFailure(w, err)
				return
			}
			status, err := normalReplayFinish(r.Context(), db, id, a)
			if err != nil {
				normalReplayFailure(w, err)
				return
			}
			reply(w, 200, status)
		}
	}
	mux.HandleFunc("POST /api/normal-proof/start", handle(true))
	mux.HandleFunc("POST /api/normal-proof/finish", handle(false))
}
func normalReplayFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, errTradeMissing) || errors.Is(err, sql.ErrNoRows) {
		opFail(w, "verificationRejected", 409)
		return
	}
	if errors.Is(err, normalReplayBusy) {
		opFail(w, "verificationBusy", 429)
		return
	}
	log.Printf("normal replay: %v", err)
	opFail(w, "verificationUnavailable", 503)
}

func normalVerifiedSettlement(tx *sql.Tx, id uint64, a opRequest) (opRequest, *normalProgressClaim, error) {
	normalReplayService.RLock()
	enabled := normalReplayService.schemaReady
	normalReplayService.RUnlock()
	if !enabled {
		return a, nil, nil
	}
	spec, out, err := normalReplayLoad(tx, id, a.Key)
	if errors.Is(err, sql.ErrNoRows) {
		return a, nil, nil
	} // Runs without this explicitly staged verifier are unchanged.
	if err != nil {
		return a, nil, err
	}
	if out.Ticks == 0 {
		return a, nil, normalReplayBusy
	}
	outReq := opRequest{Key: a.Key, Secs: math.Round(out.Secs), Disc: math.Round(out.Disc*1e3) / 1e3}
	if outReq.Kills, err = json.Marshal(out.Kills); err != nil {
		return a, nil, err
	}
	if outReq.SK, err = json.Marshal(out.SK); err != nil {
		return a, nil, err
	}
	if outReq.DR, err = json.Marshal(out.DR); err != nil {
		return a, nil, err
	}
	if _, _, err = soloDecodeClaims(outReq); err != nil {
		return a, nil, fmt.Errorf("verified stage %s result: %w", spec.Stage, err)
	}
	return outReq, &normalProgressClaim{spec, out}, nil
}

type normalProgressClaim struct {
	spec normalReplaySpec
	out  normalPlayback
}

func (claim *normalProgressClaim) apply(doc map[string]json.RawMessage) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(claim.spec.Char, &fields); err != nil {
		return err
	}
	start, err := progressionDecodeCharacter(fields)
	if err != nil {
		return err
	}
	out := claim.out
	_, err = progressionApplyVerified(doc, start.ID, claim.spec.Stage, progressionCurrent(start), progressionEvidence{
		BaseXP: out.BaseEXP, JobXP: out.JobEXP, Seconds: out.Secs, RunLevel: out.Level, TotalKills: out.TotalKills,
		Kills: out.Kills, MVPs: out.MVPs, Won: out.Won,
	})
	return err
}
