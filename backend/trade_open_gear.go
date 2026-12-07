package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

type openGearSnapshot struct {
	owner uint64
	raw   json.RawMessage
}

func collectOpenGear(out map[string]openGearSnapshot, account uint64, save tradeSave) {
	for _, raw := range save.Gear {
		p, err := pieceOf(raw)
		if err != nil {
			continue
		}
		if _, seen := out[p.UID]; seen {
			// Never admit a UID that appears twice, even across older saves.
			out[p.UID] = openGearSnapshot{}
		} else {
			out[p.UID] = openGearSnapshot{owner: account, raw: raw}
		}
	}
}

func eligibleOpenSnapshot(p tradePiece) bool {
	if p.Owner != "" || tradeProtectedGear[p.Item] || gearSale(p) == 0 {
		return false
	}
	for _, ch := range p.UID {
		if ch <= 32 || ch >= 127 {
			return false
		}
	}
	meta := tradeCatalog.Gear[p.Item]
	slots := [6]int{0, 0, 1, 1, 2, 2}
	if meta.Slot == "weapon" {
		slots = [6]int{0, 1, 2, 3, 4, 4}
	}
	if len(p.Cards) > slots[p.Quality] {
		return false
	}
	for _, id := range p.Cards {
		if id != 0 && (id == arenaPrizeCard || cardSale(id) == 0 || tradeCatalog.Cards[id].Compound != tradeSocketCompound(meta.Slot)) {
			return false
		}
	}
	return true
}

func sameOpenGearIdentity(a, b tradePiece) bool {
	// Only recover known upgrades on an existing UID, not a changed item,
	// tier, quality, owner or forged reroll.
	a.Refine, b.Refine, a.Cards, b.Cards, a.Jewels, b.Jewels = 0, 0, nil, nil, nil, nil
	return sameTradePiece(a, b)
}

func recoverOpenGear(ctx context.Context, tx *sql.Tx, gear map[string]openGearSnapshot) error {
	boundCards := map[uint64]map[int]int64{}
	for uid, claim := range gear {
		if claim.owner == 0 {
			continue
		}
		current, pe := pieceOf(claim.raw)
		if pe != nil || !eligibleOpenSnapshot(current) {
			continue
		}
		blocked := false
		for _, card := range current.Cards {
			if card == 0 {
				continue
			}
			bound, ok := boundCards[claim.owner]
			if !ok {
				var err error
				bound, err = readSnapshotBoundCards(ctx, tx, claim.owner)
				if err != nil {
					return err
				}
				boundCards[claim.owner] = bound
			}
			if bound[card] > 0 {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}
		var owner uint64
		var state int
		var original, open []byte
		err := tx.QueryRowContext(ctx, "SELECT g.account_id,g.state,g.piece,o.piece FROM trade_gear g LEFT JOIN trade_open_gear o ON o.uid=g.uid WHERE g.uid=?", uid).Scan(&owner, &state, &original, &open)
		if errors.Is(err, sql.ErrNoRows) {
			// A missing server-issued UID is not ordinary legacy gear.
			if strings.HasPrefix(uid, tradePrefix) {
				continue
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO trade_gear(uid,account_id,piece,state) VALUES(?,?,?,1)", uid, claim.owner, claim.raw); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		// 2 = consumed, 4 = explicitly bound reward. Do not reopen them.
		// 3 = pre-upgrade ordinary fallback loot, restored in open mode only.
		if owner != claim.owner || (state != 0 && state != 1 && state != 3) {
			continue
		}
		before, err := pieceOf(original)
		if err != nil || !sameOpenGearIdentity(before, current) {
			continue
		}
		proof := before
		if len(open) > 0 {
			if proof, err = pieceOf(open); err != nil {
				continue
			}
		}
		if !sameTradePiece(current, proof) {
			if _, err = tx.ExecContext(ctx, "INSERT INTO trade_open_gear(uid,piece) VALUES(?,?) ON DUPLICATE KEY UPDATE piece=VALUES(piece)", uid, claim.raw); err != nil {
				return err
			}
		}
		if state == 3 || state == 0 && !sameTradePiece(current, before) {
			if _, err = tx.ExecContext(ctx, "UPDATE trade_gear SET state=1 WHERE uid=? AND account_id=?", uid, claim.owner); err != nil {
				return err
			}
		}
	}
	return nil
}
