package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// Take one snapshot of legacy stock already persisted by the server. Do not
// seed on every mode toggle or from a public save/registration request.
func seedLegacyOpenCards(ctx context.Context, db *sql.DB) error {
	return seedOpenTradeStock(ctx, db, 1)
}

// Upgrade existing saves once, before the server accepts connections. Never
// read legacy trade credit from a new save request or a mode toggle.
func seedOpenTradeRecovery(ctx context.Context, db *sql.DB) error {
	return seedOpenTradeStock(ctx, db, 2)
}

func seedOpenTradeStock(ctx context.Context, db *sql.DB, version int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT IGNORE INTO trade_open_cards_bootstrap(id,done) VALUES(?,0)", version); err != nil {
		return err
	}
	var done bool
	if err = tx.QueryRowContext(ctx, "SELECT done FROM trade_open_cards_bootstrap WHERE id=? FOR UPDATE", version).Scan(&done); err != nil {
		return err
	}
	if done {
		return tx.Commit()
	}
	var cursor uint64
	gear := map[string]openGearSnapshot{}
	for {
		rows, err := tx.QueryContext(ctx, "SELECT s.account_id,s.doc,COALESCE(w.cards,'{}'),COALESCE(o.cards,'{}') FROM account_saves s LEFT JOIN trade_wallets w ON w.account_id=s.account_id LEFT JOIN trade_open_cards o ON o.account_id=s.account_id WHERE s.account_id>? ORDER BY s.account_id LIMIT 100", cursor)
		if err != nil {
			return err
		}
		type accountStock struct {
			id    uint64
			cards map[int]int64
			open  map[int]int64
		}
		var batch []accountStock
		for rows.Next() {
			var id uint64
			var doc, wallet, open []byte
			if err = rows.Scan(&id, &doc, &wallet, &open); err != nil {
				rows.Close()
				return err
			}
			cursor = id
			save, e := parseTradeSave(doc)
			if e != nil {
				continue // Invalid saves must not become a trading source.
			}
			if version >= 2 {
				collectOpenGear(gear, id, save)
			}
			verified, existing := map[int]int64{}, map[int]int64{}
			if err = json.Unmarshal(open, &existing); err != nil {
				rows.Close()
				return err
			}
			if existing == nil {
				existing = map[int]int64{}
			}
			if err = json.Unmarshal(wallet, &verified); err != nil {
				rows.Close()
				return err
			}
			extra := map[int]int64{}
			for id, n := range save.Cards {
				if legacy := n - max(0, verified[id]) - max(0, existing[id]); legacy > 0 && id != arenaPrizeCard && cardSale(id) > 0 {
					extra[id] = legacy
				}
			}
			if len(extra) > 0 {
				batch = append(batch, accountStock{id, extra, existing})
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, row := range batch {
			// Preserve any explicitly bound card grants that can be identified
			// from historical claimed mail, even if they share a catalog ID.
			bound, err := readSnapshotBoundCards(ctx, tx, row.id)
			if err != nil {
				return err
			}
			for id, n := range bound {
				row.cards[id] -= min(row.cards[id], n)
				if row.cards[id] <= 0 {
					delete(row.cards, id)
				}
			}
			if len(row.cards) > 0 {
				for id, count := range row.cards {
					row.open[id] += count
				}
				if err = writeLegacyOpenCards(tx, row.id, row.open); err != nil {
					return err
				}
			}
		}
		if cursor == 0 {
			break
		}
		var more bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_saves WHERE account_id>?)", cursor).Scan(&more); err != nil {
			return err
		}
		if !more {
			break
		}
	}
	if version >= 2 {
		if err = recoverOpenGear(ctx, tx, gear); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE trade_open_cards_bootstrap SET done=1 WHERE id IN (1,?)", version); err != nil {
		return err
	}
	return tx.Commit()
}

func readSnapshotBoundCards(ctx context.Context, tx *sql.Tx, account uint64) (map[int]int64, error) {
	rows, err := tx.QueryContext(ctx, "SELECT attachment FROM game_mail WHERE account_id=? AND claimed_at IS NOT NULL AND JSON_EXTRACT(attachment,'$.bound')=true", account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bound := map[int]int64{}
	for rows.Next() {
		var raw []byte
		var gift mailAttachment
		if err = rows.Scan(&raw); err == nil {
			err = json.Unmarshal(raw, &gift)
		}
		if err != nil {
			return nil, err
		}
		for id, n := range gift.Cards {
			if n > 0 {
				bound[id] = min(1_000_000_000_000, bound[id]+min(n, 1_000_000_000_000))
			}
		}
	}
	return bound, rows.Err()
}

func readLegacyOpenCards(tx *sql.Tx, id uint64) (map[int]int64, error) {
	var raw []byte
	err := tx.QueryRow("SELECT cards FROM trade_open_cards WHERE account_id=?", id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || publicMissingMigration(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cards map[int]int64
	err = json.Unmarshal(raw, &cards)
	return cards, err
}

func writeLegacyOpenCards(tx *sql.Tx, id uint64, cards map[int]int64) error {
	if len(cards) == 0 {
		_, err := tx.Exec("DELETE FROM trade_open_cards WHERE account_id=?", id)
		return err
	}
	raw, err := json.Marshal(cards)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO trade_open_cards(account_id,cards) VALUES(?,?) ON DUPLICATE KEY UPDATE cards=VALUES(cards)", id, raw)
	return err
}

func (l *tradeLedger) capOpenCards(s tradeSave) {
	for id, n := range l.OpenCards {
		n = min(n, max(0, s.Cards[id]-l.Cards[id]))
		if n <= 0 {
			delete(l.OpenCards, id)
		} else {
			l.OpenCards[id] = n
		}
	}
}
