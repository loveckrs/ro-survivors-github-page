package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
)

// Bundled stage data (soul_linker-JI7_ZzFw.js): Louyang's White Lady
// (bacsojin) appears at second 840; dark_snake_lord has a 0.2 chance.
// The frontend requests the roll after the MVP falls. It submits only the
// registered run ID and the decision never grants inventory or currency.
const rareStage = "louyang"
const rareMVPSecond = 840

const rareRollTable = `CREATE TABLE IF NOT EXISTS op_rare_rolls (
	account_id BIGINT UNSIGNED NOT NULL,
	run_key VARCHAR(128) NOT NULL,
	after_seconds SMALLINT UNSIGNED NOT NULL DEFAULT 840,
	rare TINYINT(1) NULL,
	PRIMARY KEY (account_id,run_key),
	FOREIGN KEY (account_id,run_key) REFERENCES op_runs(account_id,run_key) ON DELETE CASCADE
) ENGINE=InnoDB`

func rareWaitSeconds(speed float64) int {
	// The frontend's allowed pace choices are [1, 2, 3]. Invalid or old
	// clients use the original pace, not an unchecked divisor.
	switch speed {
	case 2:
		return rareMVPSecond / 2
	case 3:
		return rareMVPSecond / 3
	default:
		return rareMVPSecond
	}
}

func rareRollDecision(ctx context.Context, db *sql.DB, account uint64, run string, roll func() (bool, error)) (bool, int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, 500, err
	}
	defer tx.Rollback()
	var stage string
	var finished bool
	var elapsed int
	err = tx.QueryRowContext(ctx, "SELECT stage,finished,TIMESTAMPDIFF(SECOND,started_at,CURRENT_TIMESTAMP()) FROM op_runs WHERE account_id=? AND run_key=? FOR UPDATE", account, run).Scan(&stage, &finished, &elapsed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, 404, err
	}
	if err != nil {
		return false, 500, err
	}
	if stage != rareStage {
		return false, 200, nil
	}
	var decision sql.NullBool
	wait := rareMVPSecond
	err = tx.QueryRowContext(ctx, "SELECT after_seconds,rare FROM op_rare_rolls WHERE account_id=? AND run_key=? FOR UPDATE", account, run).Scan(&wait, &decision)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, 500, err
	}
	if decision.Valid {
		return decision.Bool, 200, nil
	}
	if finished {
		return false, 409, nil
	}
	if elapsed < wait {
		return false, 425, nil
	}
	ok, err := soloFestivalUsed(tx, account, run)
	if err != nil {
		return false, 500, err
	}
	if !ok {
		ok, err = roll()
		if err != nil {
			return false, 500, err
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO op_rare_rolls(account_id,run_key,after_seconds,rare) VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE rare=VALUES(rare)", account, run, wait, ok)
	if err != nil {
		return false, 500, err
	}
	if err = tx.Commit(); err != nil {
		return false, 500, err
	}
	return ok, 200, nil
}

func rareRoute(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	var account uint64
	h := sha256.Sum256([]byte(r.Header.Get("x-session")))
	err := db.QueryRowContext(r.Context(), "SELECT account_id FROM sessions WHERE token_hash=? AND expires_at>UTC_TIMESTAMP()", h[:]).Scan(&account)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, 401, "unauthorized")
		return
	}
	if err != nil {
		failure(w, 500, "internal")
		return
	}
	var req struct {
		Run string `json:"run"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil || !validOpKey(req.Run) {
		failure(w, 400, "bad")
		return
	}
	got, status, _ := rareRollDecision(r.Context(), db, account, req.Run, func() (bool, error) {
		n, err := rand.Int(rand.Reader, big.NewInt(5))
		return err == nil && n.Sign() == 0, err
	})
	switch status {
	case 200:
		reply(w, 200, map[string]bool{"rare": got})
	case 404:
		failure(w, status, "missing")
	case 409:
		failure(w, status, "closed")
	case 425:
		failure(w, status, "wait")
	default:
		failure(w, status, "internal")
	}
}
