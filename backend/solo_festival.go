package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
)

//go:embed solo_festival_schema.sql
var soloFestivalIncenseDDL string

// The original festival material ID is ku=7555. The original bundled local
// stage consumes one at the start of a new run and grants incenseChance=1.
const soloFestivalIncenseItem = "7555"

func soloFestivalUsed(tx *sql.Tx, id uint64, key string) (bool, error) {
	var used bool
	err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM op_solo_festival_incense WHERE account_id=? AND run_key=?)", id, key).Scan(&used)
	return used, err
}

// Called with the account/run op_runs row already locked. A retried POST
// returns the current saved balance but may not charge another incense.
func soloFestivalRegister(ctx context.Context, tx *sql.Tx, id uint64, key string, created, requested bool, cfg *soloDropRun) error {
	used, e := soloFestivalUsed(tx, id, key)
	if e != nil {
		return e
	}
	if !(created && requested) && !used {
		return nil
	}
	if created && !used {
		// A legacy or restarted client might have obtained a decision for
		// this same account/run before registering seeded loot. Do not
		// charge a paid boost that cannot change an already frozen roll.
		var resolved bool
		e = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM op_rare_rolls WHERE account_id=? AND run_key=? AND rare IS NOT NULL)", id, key).Scan(&resolved)
		if e != nil || resolved {
			return e
		}
	}
	var raw []byte
	err := tx.QueryRowContext(ctx, selectSave+" FOR UPDATE", id).Scan(&cfg.IncenseRev, &raw)
	if err != nil {
		return err
	}
	save, err := parseTradeSave(raw)
	if err != nil {
		return err
	}
	items, err := economyCounts(save.stash, "materials")
	if err != nil {
		return err
	}
	if created && !used && items[soloFestivalIncenseItem] > 0 {
		if err = economyConsume(items, soloFestivalIncenseItem, 1); err != nil {
			return err
		}
		if err = economyStoreJSON(save.stash, "materials", items); err != nil {
			return err
		}
		if raw, err = updateTradeSave(tx, id, save); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO op_solo_festival_incense(account_id,run_key) VALUES(?,?)", id, key); err != nil {
			return err
		}
		cfg.IncenseRev++
		used = true
	}
	if used {
		cfg.IncenseUsed = true
		cfg.IncenseLeft = items[soloFestivalIncenseItem]
		cfg.IncenseDoc = json.RawMessage(raw)
	}
	return nil
}
