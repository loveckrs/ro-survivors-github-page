package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

const groupReceiptTable = `CREATE TABLE IF NOT EXISTS op_group_receipts (
	group_key VARCHAR(128) NOT NULL,
	account_id BIGINT UNSIGNED NOT NULL,
	run_key VARCHAR(128) NOT NULL,
	PRIMARY KEY (group_key,account_id),
	FOREIGN KEY (group_key,account_id) REFERENCES op_group_members(group_key,account_id) ON DELETE CASCADE
) ENGINE=InnoDB`

const groupBallotTable = `CREATE TABLE IF NOT EXISTS op_group_ballots (
	group_key VARCHAR(128) NOT NULL PRIMARY KEY,
	closes_at DATETIME NOT NULL,
	FOREIGN KEY (group_key) REFERENCES op_groups(group_key) ON DELETE CASCADE
) ENGINE=InnoDB`

func groupBallot(tx *sql.Tx, key string, collectingUntil time.Time, members []opMember) (bool, time.Time, error) {
	complete := len(members) > 0
	for _, member := range members {
		if !member.Done {
			complete = false
		}
	}
	// The collection deadline is separate from the 20 second pick window:
	// a missing teammate must not make the remaining teammates auto-pass.
	if time.Now().UTC().Before(collectingUntil) {
		if !complete {
			return false, collectingUntil, nil
		}
		// HTTP summary can race the last authenticated WebSocket message.
		// Keep it until the proof arrives, without letting it stall forever.
		var terminal sql.NullInt64
		err := tx.QueryRow("SELECT terminal_account FROM op_group_drop_runs WHERE group_key=?", key).Scan(&terminal)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, time.Time{}, err
		}
		if err == nil && !terminal.Valid {
			return false, collectingUntil, nil
		}
	}
	if _, err := tx.Exec("INSERT IGNORE INTO op_group_ballots(group_key,closes_at) VALUES(?,UTC_TIMESTAMP()+INTERVAL 20 SECOND)", key); err != nil {
		return false, time.Time{}, err
	}
	var closes time.Time
	err := tx.QueryRow("SELECT closes_at FROM op_group_ballots WHERE group_key=?", key).Scan(&closes)
	return err == nil, closes, err
}

// Group drop selection deliberately retains the branch's bounded starter pool.
// The browser's per-monster drop report isn't authoritative evidence of kills.
func groupStarterDrops(tx *sql.Tx, key string) ([]opDrop, error) {
	out := []opDrop{}
	var eligible bool
	err := tx.QueryRow(`SELECT EXISTS(
		SELECT 1 FROM op_runs r
		INNER JOIN op_group_members m ON m.group_key=r.group_key AND m.account_id=r.account_id
		WHERE r.group_key=? AND r.finished=1 AND m.done=1 AND r.stage<>'mvp_arena'
		AND TIMESTAMPDIFF(SECOND,r.started_at,r.last_tick)>=10
		AND CAST(JSON_VALUE(r.progress,'$.secs') AS DECIMAL(12,2))>=10
	)`, key).Scan(&eligible)
	if err != nil {
		return nil, err
	}
	if eligible {
		out = append(out, opDrop{Kind: "gear", Ref: opRewardItem(key, 0), Quality: 0, Need: true})
	}
	return out, nil
}

func groupReceipt(tx *sql.Tx, key string, member opMember) (string, bool, error) {
	var run string
	err := tx.QueryRow("SELECT run_key FROM op_group_receipts WHERE group_key=? AND account_id=?", key, member.ID).Scan(&run)
	if err == nil {
		return run, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, err
	}
	if member.Claimed {
		// Upgrade legacy claimed groups without reminting on retry. If
		// there is no historic grant, the caller must not try to create one.
		err = tx.QueryRow(`SELECT c.run_key FROM op_claims c INNER JOIN op_runs r
			ON r.account_id=c.account_id AND r.run_key=c.run_key
			WHERE r.account_id=? AND r.group_key=? ORDER BY r.started_at DESC,r.run_key LIMIT 1`, member.ID, key).Scan(&run)
		return run, true, err
	}
	err = tx.QueryRow(`SELECT run_key FROM op_runs
		WHERE account_id=? AND group_key=? AND finished=1 ORDER BY started_at,run_key LIMIT 1`, member.ID, key).Scan(&run)
	return run, false, err
}

func readClaimedGroup(tx *sql.Tx, id uint64, run string) (uint64, json.RawMessage, opGrant, error) {
	var (
		grant opGrant
		rev   uint64
		doc   json.RawMessage
		raw   []byte
	)
	if err := tx.QueryRow("SELECT granted FROM op_claims WHERE account_id=? AND run_key=?", id, run).Scan(&raw); err != nil {
		return 0, nil, grant, err
	}
	if err := json.Unmarshal(raw, &grant); err != nil {
		return 0, nil, grant, err
	}
	err := tx.QueryRow("SELECT rev,doc FROM account_saves WHERE account_id=?", id).Scan(&rev, &doc)
	return rev, doc, grant, err
}
