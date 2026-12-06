package main

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
)

type tradeSocketEdit struct {
	UID      string
	Proof    json.RawMessage
	Original bool
}

func tradeSocketCompound(slot string) string {
	if strings.HasPrefix(slot, "head") {
		return "headgear"
	}
	if slot == "acc" {
		return "accessory"
	}
	return slot
}

func tradeSocketOnly(before, after tradePiece) bool {
	m, ok := tradeCatalog.Gear[before.Item]
	if !ok || m.Starter || before.Owner != "" || after.Owner != "" || before.Quality < 0 || before.Quality > 5 ||
		tradeProtectedGear[before.Item] || len(before.Cards) != len(after.Cards) || slices.Equal(before.Cards, after.Cards) {
		return false
	}
	// Mirror the original non-starter slot counts in WX in the bundled client.
	slots := [6]int{0, 0, 1, 1, 2, 2}
	if m.Slot == "weapon" {
		slots = [6]int{0, 1, 2, 3, 4, 4}
	}
	if len(after.Cards) != slots[before.Quality] {
		return false
	}
	compound := tradeSocketCompound(m.Slot)
	for _, id := range after.Cards {
		if id == 0 {
			continue
		}
		c, ok := tradeCatalog.Cards[id]
		if !ok || c.Compound != compound || cardSale(id) == 0 {
			return false
		}
	}
	before.Cards = nil
	after.Cards = nil
	return sameTradePiece(before, after)
}

func tradeSocketTotal(s tradeSave, tracked map[int]int64) map[int]int64 {
	counts := map[int]int64{}
	for id := range tracked {
		counts[id] = s.Cards[id]
	}
	for _, raw := range s.Gear {
		gear, e := pieceOf(raw)
		if e != nil {
			continue
		}
		for _, id := range gear.Cards {
			if _, ok := tracked[id]; ok {
				counts[id]++
			}
		}
	}
	return counts
}

// Cloud saves may move verified cards between loose stock and verified gear,
// but can never create provenance from client-only cards or bound equipment.
func planTradeSocketEdits(l tradeLedger, prev, next tradeSave) ([]tradeSocketEdit, map[int]int64, error) {
	before := map[string]tradePiece{}
	for _, raw := range prev.Gear {
		p, e := pieceOf(raw)
		if e == nil {
			before[p.UID] = p
		}
	}
	var edits []tradeSocketEdit
	added, removed, recoverable, touched := map[int]int64{}, map[int]int64{}, map[int]int64{}, map[int]int64{}
	for _, raw := range next.Gear {
		after, e := pieceOf(raw)
		if e != nil {
			continue
		}
		old, exists := before[after.UID]
		rec, owned := l.Gear[after.UID]
		if !exists || !owned || (rec.Status != 0 && (rec.Status != 1 || !l.Mode.Ready)) || !tradeSocketOnly(old, after) {
			continue
		}
		proofRaw := tradeOpenPiece(rec)
		proof, e := pieceOf(proofRaw)
		if e != nil || !sameTradePiece(proof, old) {
			continue
		}
		original, e := pieceOf(rec.Raw)
		sameOriginal := e == nil && rec.Status == 0 && sameTradePiece(original, old)
		if !sameOriginal && !l.Mode.Ready {
			continue
		}
		// Keep the trusted metadata. The new proof copies only the validated slots.
		var response map[string]json.RawMessage
		if e = json.Unmarshal(proofRaw, &response); e != nil {
			return nil, nil, e
		}
		response["cards"], e = json.Marshal(after.Cards)
		if e != nil {
			return nil, nil, e
		}
		record, e := json.Marshal(response)
		if e != nil {
			return nil, nil, e
		}
		edits = append(edits, tradeSocketEdit{UID: after.UID, Proof: record, Original: sameOriginal})
		delta := map[int]int64{}
		for _, id := range old.Cards {
			if id > 0 {
				delta[id]--
				touched[id] = 1
			}
		}
		for _, id := range after.Cards {
			if id > 0 {
				delta[id]++
				touched[id] = 1
			}
		}
		for id, d := range delta {
			if d > 0 {
				added[id] += d
			}
			if d < 0 {
				removed[id] -= d
				// State 1 includes previously transferred gear. A detached card from
				// it is not interchangeable with a proven loose copy.
				if sameOriginal && cardSale(id) > 0 {
					recoverable[id] -= d
				}
			}
		}
	}
	if len(edits) == 0 {
		return nil, nil, nil
	}
	oldTotals, newTotals := tradeSocketTotal(prev, touched), tradeSocketTotal(next, touched)
	stock := map[int]int64{}
	for id := range touched {
		loose := prev.Cards[id]
		credit, demand := recoverable[id], added[id]
		if next.Cards[id] != loose+removed[id]-demand || newTotals[id] > oldTotals[id] {
			return nil, nil, nil
		}
		verified := min(l.Cards[id], loose) + credit
		if demand > verified || (demand > 0 && cardSale(id) == 0) {
			return nil, nil, nil
		}
		stock[id] = min(verified-demand, next.Cards[id])
	}
	return edits, stock, nil
}

func reconcileTradeSockets(tx *sql.Tx, id uint64, l *tradeLedger, prev, next tradeSave) error {
	edits, stock, e := planTradeSocketEdits(*l, prev, next)
	if e != nil {
		return e
	}
	for _, edit := range edits {
		rec := l.Gear[edit.UID]
		if edit.Original {
			if _, e = tx.Exec("UPDATE trade_gear SET piece=? WHERE uid=? AND account_id=? AND state=0", edit.Proof, edit.UID, id); e != nil {
				return e
			}
			rec.Raw = edit.Proof
		}
		if l.Mode.Ready && (!edit.Original || len(rec.OpenRaw) > 0) {
			if _, e = tx.Exec("INSERT INTO trade_open_gear(uid,piece) VALUES(?,?) ON DUPLICATE KEY UPDATE piece=VALUES(piece)", edit.UID, edit.Proof); e != nil {
				return e
			}
			rec.OpenRaw = edit.Proof
		}
		l.Gear[edit.UID] = rec
	}
	for card, n := range stock {
		if n > 0 {
			l.Cards[card] = n
		} else {
			delete(l.Cards, card)
		}
	}
	return nil
}
