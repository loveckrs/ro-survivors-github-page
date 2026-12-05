package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
)

const groupFestivalClaimTable = `CREATE TABLE IF NOT EXISTS op_group_festival_claims (
	group_key VARCHAR(128) NOT NULL,
	account_id BIGINT UNSIGNED NOT NULL,
	granted JSON NOT NULL,
	PRIMARY KEY (group_key, account_id),
	FOREIGN KEY (group_key,account_id) REFERENCES op_group_members(group_key,account_id) ON DELETE CASCADE
) ENGINE=InnoDB`

// The first accepted summary is immutable. Late callers can see the finished
// group view but may not change a frozen ballot or its eligibility.
func groupRecordProgress(tx *sql.Tx, ctx context.Context, gk string, id uint64, a opRequest, members []opMember, result json.RawMessage) error {
	if len(result) > 0 {
		return nil
	}
	for _, m := range members {
		if m.ID == id && m.Done {
			return nil
		}
	}
	var ballotOpened bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM op_group_ballots WHERE group_key=?)", gk).Scan(&ballotOpened); err != nil {
		return err
	}
	if ballotOpened {
		return nil
	}
	var acceptedKey string
	err := tx.QueryRowContext(ctx, "SELECT run_key FROM op_group_drop_members WHERE group_key=? AND account_id=?", gk, id).Scan(&acceptedKey)
	if err == nil && acceptedKey != a.Key {
		return errTradeMissing
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if errors.Is(err, sql.ErrNoRows) {
		var configured bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM op_group_drop_runs WHERE group_key=?)", gk).Scan(&configured); err != nil {
			return err
		}
		if configured {
			return errTradeMissing
		}
	}
	res, e := tx.ExecContext(ctx, "UPDATE op_runs SET finished=1,progress=?,last_tick=CURRENT_TIMESTAMP() WHERE account_id=? AND run_key=? AND group_key=? AND finished=0", opStats(a), id, a.Key, gk)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return errTradeMissing
	}
	_, e = tx.ExecContext(ctx, "UPDATE op_group_members SET done=1 WHERE group_key=? AND account_id=?", gk, id)
	return e
}

// Louyang uses the existing solo-looking "loot" op with gs:1. This separate
// receipt credits only per-player event materials, leaving voted gear/card
// ownership and the normal group receipt to gclaim.
func opGroupFestivalLoot(w http.ResponseWriter, r *http.Request, db *sql.DB, runs *runHub, id uint64, a opRequest) {
	if !opValidStats(a) {
		opFail(w, "bad", 400)
		return
	}
	ctx := r.Context()
	var gk sql.NullString
	var stageID string
	err := db.QueryRowContext(ctx, "SELECT group_key,stage FROM op_runs WHERE account_id=? AND run_key=?", id, a.Key).Scan(&gk, &stageID)
	stage, known := soloDropData.Stages[stageID]
	if err != nil || !gk.Valid || !known || len(stage.Festival) == 0 {
		opFail(w, "missing", 404)
		return
	}
	if err = opEnsureGroup(ctx, db, runs, gk.String); err != nil {
		opFail(w, "missing", 404)
		return
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		opFail(w, "internal", 500)
		return
	}
	defer tx.Rollback()
	members, _, result, err := opReadGroup(tx, gk.String, id)
	if err != nil {
		opFail(w, "missing", 404)
		return
	}
	if err = groupRecordProgress(tx, ctx, gk.String, id, a, members, result); err != nil {
		if errors.Is(err, errTradeMissing) {
			opFail(w, "missing", 404)
			return
		}
		opFail(w, "internal", 500)
		return
	}
	grant := emptyGrant()
	var raw []byte
	var rev uint64
	var doc json.RawMessage
	err = tx.QueryRowContext(ctx, "SELECT granted FROM op_group_festival_claims WHERE group_key=? AND account_id=?", gk.String, id).Scan(&raw)
	again := err == nil
	if again {
		if err = json.Unmarshal(raw, &grant); err == nil {
			err = tx.QueryRowContext(ctx, selectSave, id).Scan(&rev, &doc)
		}
	} else if errors.Is(err, sql.ErrNoRows) {
		var host, elapsed sql.NullInt64
		var observed []byte
		var witnessStage string
		err = tx.QueryRowContext(ctx, `SELECT stage,terminal_account,terminal_elapsed,observed_kills
    FROM op_group_drop_runs WHERE group_key=?`, gk.String).Scan(&witnessStage, &host, &elapsed, &observed)
		if errors.Is(err, sql.ErrNoRows) || err == nil && !host.Valid {
			// Original loot client retries 5xx. Persist the summary so both votes
			// and per-player materials can resolve when the host's final packet wins
			// its race with HTTP. Do not create a permanent empty receipt here.
			if err = tx.Commit(); err != nil {
				opFail(w, "internal", 500)
				return
			}
			opFail(w, "wait", 503)
			return
		}
		if err != nil || witnessStage != stageID || !elapsed.Valid {
			opFail(w, "internal", 500)
			return
		}
		var progress []byte
		err = tx.QueryRowContext(ctx, "SELECT progress FROM op_runs WHERE account_id=? AND run_key=? AND group_key=? AND finished=1", id, a.Key, gk.String).Scan(&progress)
		if errors.Is(err, sql.ErrNoRows) {
			opFail(w, "closed", 409)
			return
		}
		if err != nil {
			opFail(w, "internal", 500)
			return
		}
		var accepted opRequest
		proof, proofErr := readGroupRewardObservation(observed)
		if json.Unmarshal(progress, &accepted) != nil || proofErr != nil {
			opFail(w, "internal", 500)
			return
		}
		kills, _, e := soloDecodeClaims(accepted)
		if e != nil {
			opFail(w, "bad", 400)
			return
		}
		for creature, n := range kills {
			kills[creature] = min(n, proof.Kills[creature])
		}
		secs := min(accepted.Secs, min(float64(stage.RunLength), float64(elapsed.Int64+soloSpawnToleranceSeconds)))
		rare, rareErr := groupRecordedRare(tx, gk.String, host.Int64, stage, kills)
		if rareErr != nil {
			opFail(w, "internal", 500)
			return
		}
		grant.Materials = soloFestivalMaterials(stage, secs, kills, rare)
		opAnnotateFestivalBalls(&grant)
		raw, err = json.Marshal(grant)
		if err == nil {
			_, err = tx.ExecContext(ctx, "INSERT INTO op_group_festival_claims(group_key,account_id,granted) VALUES(?,?,?)", gk.String, id, raw)
		}
		if err == nil {
			if len(grant.Materials) > 0 {
				rev, doc, err = opApplyGrant(tx, id, grant)
			} else {
				err = tx.QueryRowContext(ctx, selectSave, id).Scan(&rev, &doc)
			}
		}
	}
	if err != nil {
		opFail(w, "internal", 500)
		return
	}
	if err = tx.Commit(); err != nil {
		opFail(w, "internal", 500)
		return
	}
	reply(w, 200, map[string]any{"rev": rev, "doc": doc, "granted": grant, "trade": tradeViewAfterGrant(ctx, db, id, rev), "again": again})
}
