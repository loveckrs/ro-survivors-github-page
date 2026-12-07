package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// The NPC buys items from the account's persisted inventory, not the
// list of items eligible for player-to-player trades.
func tradeSell(ctx context.Context, db *sql.DB, id uint64, uids []string, cards [][]int) (map[string]any, error) {
	if len(uids) > 512 || len(cards) > 512 || len(uids)+len(cards) == 0 {
		return nil, errTradeMissing
	}
	requested := make(map[string]bool, len(uids))
	stacks := make(map[int]int64, len(cards))
	for _, uid := range uids {
		if uid == "" || len(uid) > 128 || requested[uid] {
			return nil, errTradeMissing
		}
		requested[uid] = true
	}
	for _, s := range cards {
		if len(s) != 2 || s[0] <= 0 || s[1] <= 0 || !validTradeAmount(int64(s[1])) || stacks[s[0]] != 0 {
			return nil, errTradeMissing
		}
		stacks[s[0]] = int64(s[1])
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	p, err := tradeLoadPlayer(tx, id, true)
	if err != nil {
		return nil, err
	}
	gained, err := merchantApplySale(tx, &p, requested, stacks)
	if err != nil {
		return nil, err
	}
	p.Ledger.capOpenCards(p.Save)
	raw, err := updateTradeSave(tx, id, p.Save)
	if err != nil {
		return nil, err
	}
	if err = writeTradeWallet(tx, id, p.Ledger); err != nil {
		return nil, err
	}
	var rev uint64
	if err = tx.QueryRow("SELECT rev FROM account_saves WHERE account_id=?", id).Scan(&rev); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("merchant sale commit: %w", err)
	}
	return map[string]any{"gained": gained, "rev": rev, "doc": json.RawMessage(raw), "trade": tradePublic(p.Save, p.Ledger)}, nil
}

func merchantApplySale(tx *sql.Tx, p *tradePlayer, requested map[string]bool, stacks map[int]int64) (int64, error) {
	// Validate cards against the pre-sale album. Cards returned by selling gear
	// are not silently used to satisfy an unrelated selected card stack.
	var gained, tradable, verifiedOpen int64
	for card, count := range stacks {
		price := cardSale(card)
		owned := p.Save.Cards[card]
		if price <= 0 || owned < count || count > 1_000_000_000_000/price {
			return 0, errTradeMissing
		}
		verified := min(owned, p.Ledger.Cards[card])
		soldVerified := max(int64(0), count-(owned-verified))
		p.Save.Cards[card] = owned - count
		p.Ledger.Cards[card] = verified - soldVerified
		if p.Save.Cards[card] == 0 {
			delete(p.Save.Cards, card)
		}
		if p.Ledger.Cards[card] == 0 {
			delete(p.Ledger.Cards, card)
		}
		gained += count * price
		tradable += soldVerified * price
		if !validTradeAmount(gained) {
			return 0, errTradeMissing
		}
	}

	left := make([]json.RawMessage, 0, len(p.Save.Gear))
	sold := make(map[string]bool, len(requested))
	for _, raw := range p.Save.Gear {
		piece, err := pieceOf(raw)
		if err != nil {
			return 0, err
		}
		if !requested[piece.UID] {
			left = append(left, raw)
			continue
		}
		meta, known := tradeCatalog.Gear[piece.Item]
		rec, tracked := p.Ledger.Gear[piece.UID]
		if !known || piece.Safe || p.Save.Worn[piece.UID] || sold[piece.UID] ||
			(!tracked && strings.HasPrefix(piece.UID, tradePrefix)) {
			return 0, errTradeMissing
		}
		price := gearSale(piece)
		if !meta.Starter && price <= 0 {
			return 0, errTradeMissing
		}
		sold[piece.UID] = true
		gained += price
		if !validTradeAmount(gained) {
			return 0, errTradeMissing
		}
		if tracked {
			original, e := pieceOf(rec.Raw)
			if e != nil {
				return 0, e
			}
			// Imported and locally simulated items only yield personal points.
			// Also keep any value added by a nonverified loadout change personal.
			if rec.Status == 0 || rec.Status == 1 || rec.Status == 4 {
				canonical := gearSale(original)
				if piece.Item == original.Item {
					tradable += min(price, canonical)
					trusted, e := pieceOf(tradeOpenPiece(rec))
					if e != nil {
						return 0, e
					}
					verifiedOpen += min(price, gearSale(trusted))
				}
			}
			res, err := tx.Exec("UPDATE trade_gear SET state=2 WHERE uid=? AND account_id=? AND state IN (0,1,3,4)", piece.UID, p.ID)
			if err != nil {
				return 0, err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return 0, err
			}
			if n != 1 {
				return 0, errTradeMissing
			}
			delete(p.Ledger.Gear, piece.UID)
		}
		for _, card := range piece.Cards {
			if card == 0 {
				continue
			}
			if cardSale(card) <= 0 || !validTradeAmount(p.Save.Cards[card]+1) {
				return 0, errTradeMissing
			}
			// Returned cards go to the personal album. Selling does not create
			// another proof of origin for a socketed card.
			p.Save.Cards[card]++
		}
	}
	if len(sold) != len(requested) || !validTradeAmount(p.Save.Kafra+gained) || !validTradeAmount(p.Ledger.Kafra+tradable) {
		return 0, errTradeMissing
	}
	p.Save.Gear = left
	p.Save.Kafra += gained
	p.Ledger.UnsafeKafra += gained - verifiedOpen
	p.Ledger.Kafra += tradable
	return gained, nil
}
