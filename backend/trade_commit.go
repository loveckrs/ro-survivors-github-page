package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
)

type tradePlayer struct {
	ID     uint64
	Save   tradeSave
	Ledger tradeLedger
}
type tradeQuote struct {
	Offer tradeOfferData
	Free  []string
	Value int64
}
type tradeDenial struct {
	reason  string
	account uint64
}

func (d tradeDenial) Error() string { return d.reason }
func tradeWhy(err error, id uint64) string {
	var d tradeDenial
	if errors.As(err, &d) {
		if d.account != 0 && d.account != id && (d.reason == "young" || d.reason == "limit") {
			return d.reason + "Them"
		}
		return d.reason
	}
	if errors.Is(err, errTradeMissing) {
		return "missing"
	}
	return "unavailable"
}

const tradeDailyLimit = 5
const tradeAgeSeconds = 3 * 24 * 60 * 60

func tradeCheckAccount(tx *sql.Tx, id uint64, lock bool) error {
	q := "SELECT TIMESTAMPDIFF(SECOND,created_at,CURRENT_TIMESTAMP) FROM accounts WHERE id=?"
	if lock {
		q += " FOR UPDATE"
	}
	var age int64
	if err := tx.QueryRow(q, id).Scan(&age); err != nil {
		return err
	}
	if age < tradeAgeSeconds {
		return tradeDenial{"young", id}
	}
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM trade_history WHERE trade_day=UTC_DATE() AND (account_lo=? OR account_hi=?)", id, id).Scan(&count); err != nil {
		return err
	}
	if count >= tradeDailyLimit {
		return tradeDenial{"limit", id}
	}
	return nil
}
func tradeAccountChecks(ctx context.Context, db *sql.DB, a, b uint64) error {
	if a == b {
		return tradeDenial{"same", a}
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = tradeCheckAccount(tx, a, false); err != nil {
		return err
	}
	if err = tradeCheckAccount(tx, b, false); err != nil {
		return err
	}
	return tx.Commit()
}
func tradeAffinityInTx(tx *sql.Tx, lo, hi uint64) (int, error) {
	if _, err := tx.Exec(affinityDecaySQL+" AND user_id=? AND friend_id=?", lo, hi); err != nil {
		return 0, err
	}
	var a int
	err := tx.QueryRow("SELECT affinity FROM friends WHERE user_id=? AND friend_id=? FOR UPDATE", lo, hi).Scan(&a)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return max(0, min(30, a)), err
}
func tradeLoadPlayer(tx *sql.Tx, id uint64, lock bool) (tradePlayer, error) {
	p := tradePlayer{ID: id}
	q := selectSave
	if lock {
		q += " FOR UPDATE"
	}
	var rev uint64
	var raw []byte
	if err := tx.QueryRow(q, id).Scan(&rev, &raw); err != nil {
		return p, err
	}
	var err error
	if p.Save, err = parseTradeSave(raw); err != nil {
		return p, err
	}
	p.Ledger, err = loadTradeLedger(tx, id)
	return p, err
}
func tradeGroupFree(tx *sql.Tx, g ownedTradeGear, other uint64) (bool, error) {
	if g.Group == "" || !g.InHour {
		return false, nil
	}
	var found int
	err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM op_group_members WHERE group_key=? AND account_id=? AND done=1)", g.Group, other).Scan(&found)
	return found != 0, err
}
func tradeFreeGear(tx *sql.Tx, p tradePiece, record ownedTradeGear, aff int, other uint64) (bool, error) {
	if tradeAffinityExempt(aff, "gear", p.Quality, "") {
		return true, nil
	}
	return tradeGroupFree(tx, record, other)
}
func tradeAllow(tx *sql.Tx, p tradePlayer, other uint64, aff int) (map[string]any, error) {
	avail := p.Ledger.available(p.Save)
	ids, free := []string{}, []string{}
	for uid, o := range avail.Gear {
		ids = append(ids, uid)
		g, e := pieceOf(o.Raw)
		if e != nil {
			return nil, e
		}
		yes, e := tradeFreeGear(tx, g, o, aff, other)
		if e != nil {
			return nil, e
		}
		if yes {
			free = append(free, uid)
		}
	}
	sort.Strings(ids)
	sort.Strings(free)
	// The original UI reserves attached card copies from this array before
	// presenting the loose cards. Include attached copies from eligible gear.
	for _, o := range avail.Gear {
		g, _ := pieceOf(o.Raw)
		for _, cid := range g.Cards {
			if cid > 0 && cardSale(cid) > 0 {
				avail.Cards[cid]++
			}
		}
	}
	return map[string]any{"uids": ids, "free": free, "cards": cardStacks(avail), "kafra": avail.Kafra}, nil
}
func quoteTrade(tx *sql.Tx, p tradePlayer, other uint64, aff int, requested tradeOfferData, sale bool) (tradeQuote, error) {
	o := tradeQuote{Offer: emptyTradeOffer(), Free: []string{}}
	avail := p.Ledger.available(p.Save)
	if requested.Kafra < 0 || (!sale && requested.Kafra > avail.Kafra) {
		return o, errTradeMissing
	}
	o.Offer.Kafra = requested.Kafra
	o.Value = 10 * requested.Kafra
	for _, g := range requested.Gear {
		uid, _ := g["uid"].(string)
		record, ok := avail.Gear[uid]
		if sale && !ok {
			record, ok = p.Ledger.Gear[uid]
			found := false
			if ok {
				for _, rr := range p.Save.Gear {
					live, e := pieceOf(rr)
					if e == nil && live.UID == uid && live.Owner == "" && !p.Save.Worn[uid] {
						found = true
						break
					}
				}
			}
			ok = ok && found
		}
		if !ok {
			return o, errTradeMissing
		}
		var clean map[string]any
		if err := json.Unmarshal(record.Raw, &clean); err != nil {
			return o, err
		}
		piece, err := pieceOf(record.Raw)
		if err != nil {
			return o, err
		}
		if sale {
			for _, rr := range p.Save.Gear {
				live, e := pieceOf(rr)
				if e == nil && live.UID == uid && live.Safe {
					return o, errTradeMissing
				}
			}
		}
		o.Offer.Gear = append(o.Offer.Gear, clean)
		cash := gearSale(piece)
		if sale {
			o.Value += cash
			continue
		}
		free, err := tradeFreeGear(tx, piece, record, aff, other)
		if err != nil {
			return o, err
		}
		if free {
			o.Free = append(o.Free, uid)
			continue
		}
		for _, cid := range piece.Cards {
			if cid != 0 {
				n := cardSale(cid)
				if n == 0 {
					return o, errTradeMissing
				}
				cash += n
			}
		}
		o.Value += 17 * cash
	}
	for _, stack := range requested.Cards {
		id, n := stack[0], int64(stack[1])
		if n <= 0 || !validTradeAmount(n) || avail.Cards[id] < n {
			return o, errTradeMissing
		}
		price := cardSale(id)
		if price <= 0 {
			return o, errTradeMissing
		}
		o.Offer.Cards = append(o.Offer.Cards, stack)
		if sale {
			o.Value += n * price
			continue
		}
		if !tradeAffinityExempt(aff, "card", 0, tradeCatalog.Cards[id].Kind) {
			o.Value += 17 * n * price
		}
	}
	// Also bounds the exact integer ratio calculation and JS JSON numbers.
	if !validTradeAmount(o.Value) {
		return o, errTradeMissing
	}
	return o, nil
}
func tradePreview(db *sql.DB, a, b uint64, offers [2]tradeOfferData, opening bool) (quotes [2]tradeQuote, allow [2]map[string]any, aff int, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	if aff, err = tradeAffinityInTx(tx, min(a, b), max(a, b)); err != nil {
		return
	}
	for i, id := range []uint64{a, b} {
		other := b
		if i == 1 {
			other = a
		}
		p, e := tradeLoadPlayer(tx, id, false)
		if e != nil {
			err = e
			return
		}
		if opening {
			allow[i], err = tradeAllow(tx, p, other, aff)
		} else {
			quotes[i], err = quoteTrade(tx, p, other, aff, offers[i], false)
		}
		if err != nil {
			return
		}
	}
	err = tx.Commit()
	return
}
func takeTradeOffer(p *tradePlayer, o tradeOfferData) error {
	take := map[string]bool{}
	for _, g := range o.Gear {
		take[g["uid"].(string)] = true
	}
	left := make([]json.RawMessage, 0, len(p.Save.Gear))
	for _, raw := range p.Save.Gear {
		x, e := pieceOf(raw)
		if e != nil {
			return e
		}
		if !take[x.UID] {
			left = append(left, raw)
		}
	}
	p.Save.Gear = left
	for _, stack := range o.Cards {
		id, n := stack[0], int64(stack[1])
		if p.Save.Cards[id] < n || p.Ledger.Cards[id] < n {
			return errTradeMissing
		}
		p.Save.Cards[id] -= n
		p.Ledger.Cards[id] -= n
		if p.Save.Cards[id] == 0 {
			delete(p.Save.Cards, id)
		}
		if p.Ledger.Cards[id] == 0 {
			delete(p.Ledger.Cards, id)
		}
	}
	if p.Save.Kafra < o.Kafra || p.Ledger.Kafra < o.Kafra {
		return errTradeMissing
	}
	p.Save.Kafra -= o.Kafra
	p.Ledger.Kafra -= o.Kafra
	return nil
}
func receiveTradeOffer(tx *sql.Tx, to *tradePlayer, from uint64, o tradeOfferData) error {
	for _, g := range o.Gear {
		uid := g["uid"].(string)
		for _, rr := range to.Save.Gear {
			p, e := pieceOf(rr)
			if e != nil || p.UID == uid {
				return errTradeMissing
			}
		}
		// Keep the same UID, but the recipient cannot offer it again.
		r, err := tx.Exec("UPDATE trade_gear SET account_id=?,state=1,group_key=NULL WHERE uid=? AND account_id=? AND state=0", to.ID, uid, from)
		if err != nil {
			return err
		}
		if n, e := r.RowsAffected(); e != nil || n != 1 {
			return errTradeMissing
		}
		raw, err := json.Marshal(g)
		if err != nil {
			return err
		}
		to.Save.Gear = append(to.Save.Gear, raw)
	}
	for _, stack := range o.Cards {
		id, n := stack[0], int64(stack[1])
		to.Save.Cards[id] += n
		if !validTradeAmount(to.Save.Cards[id]) {
			return errTradeMissing
		}
	}
	// Received cards/gear are not tradable again; Kafra remains tradable.
	to.Save.Kafra += o.Kafra
	to.Ledger.Kafra += o.Kafra
	if !validTradeAmount(to.Save.Kafra) || !validTradeAmount(to.Ledger.Kafra) {
		return errTradeMissing
	}
	return nil
}
func commitTrade(db *sql.DB, key string, a, b uint64, offers [2]tradeOfferData, lockedValue [2]int64) (quotes [2]tradeQuote, err error) {
	if a == b || key == "" {
		return quotes, tradeDenial{"same", a}
	}
	if tradeEmpty(offers[0]) && tradeEmpty(offers[1]) {
		return quotes, errTradeMissing
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// READ COMMITTED: after the ordered account locks, quota reads see the
	// previous trade committed by a concurrent lobby or server process.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return
	}
	defer tx.Rollback()
	lo, hi := min(a, b), max(a, b)
	for _, id := range []uint64{lo, hi} {
		if err = tradeCheckAccount(tx, id, true); err != nil {
			return
		}
	}
	var players [2]tradePlayer
	for _, id := range []uint64{lo, hi} {
		i := 0
		if id == b {
			i = 1
		}
		if players[i], err = tradeLoadPlayer(tx, id, true); err != nil {
			return
		}
	}
	aff, err := tradeAffinityInTx(tx, lo, hi)
	if err != nil {
		return
	}
	for i := range players {
		quotes[i], err = quoteTrade(tx, players[i], players[1-i].ID, aff, offers[i], false)
		if err != nil {
			return
		}
	}
	if !tradeBalanced(quotes[0].Value, quotes[1].Value) || quotes[0].Value != lockedValue[0] || quotes[1].Value != lockedValue[1] {
		return quotes, tradeDenial{"balance", 0}
	}
	if _, err = tx.Exec("INSERT INTO trade_history(trade_id,account_lo,account_hi,trade_day) VALUES(?,?,?,UTC_DATE())", key, lo, hi); err != nil {
		return
	}
	for i := range players {
		if err = takeTradeOffer(&players[i], quotes[i].Offer); err != nil {
			return
		}
	}
	for i := range players {
		if err = receiveTradeOffer(tx, &players[i], players[1-i].ID, quotes[1-i].Offer); err != nil {
			return
		}
	}
	for _, p := range players {
		if _, err = updateTradeSave(tx, p.ID, p.Save); err != nil {
			return
		}
		if err = writeTradeWallet(tx, p.ID, p.Ledger); err != nil {
			return
		}
	}
	err = tx.Commit()
	return
}

func tradeSell(ctx context.Context, db *sql.DB, id uint64, uids []string, cards [][]int) (data map[string]any, err error) {
	if len(uids) > 512 || len(cards) > 512 || len(uids)+len(cards) == 0 {
		return nil, errTradeMissing
	}
	o := emptyTradeOffer()
	seen := map[string]bool{}
	stackIDs := map[int]bool{}
	for _, uid := range uids {
		if !strings.HasPrefix(uid, tradePrefix) || len(uid) > 128 || seen[uid] {
			return nil, errTradeMissing
		}
		seen[uid] = true
		o.Gear = append(o.Gear, map[string]any{"uid": uid})
	}
	for _, s := range cards {
		if len(s) != 2 || s[0] <= 0 || s[1] <= 0 || stackIDs[s[0]] {
			return nil, errTradeMissing
		}
		stackIDs[s[0]] = true
		o.Cards = append(o.Cards, s)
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
	q, err := quoteTrade(tx, p, 0, 0, o, true)
	if err != nil {
		return nil, err
	}
	if q.Value <= 0 {
		return nil, errTradeMissing
	}
	if err = takeTradeOffer(&p, q.Offer); err != nil {
		return nil, err
	}
	tradableProceeds := q.Value
	for _, g := range q.Offer.Gear {
		uid := g["uid"].(string)
		if rec := p.Ledger.Gear[uid]; rec.Status == 3 {
			piece, e := pieceOf(rec.Raw)
			if e != nil {
				return nil, e
			}
			tradableProceeds -= gearSale(piece)
		}
		if _, err = tx.Exec("UPDATE trade_gear SET state=2 WHERE uid=? AND account_id=?", g["uid"], p.ID); err != nil {
			return nil, err
		}
		delete(p.Ledger.Gear, g["uid"].(string))
	}
	p.Save.Kafra += q.Value
	p.Ledger.Kafra += tradableProceeds
	if !validTradeAmount(p.Save.Kafra) || !validTradeAmount(p.Ledger.Kafra) {
		return nil, errTradeMissing
	}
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
		return nil, fmt.Errorf("merchant trade commit: %w", err)
	}
	return map[string]any{"gained": q.Value, "rev": rev, "doc": json.RawMessage(raw), "trade": tradePublic(p.Save, p.Ledger)}, nil
}

func logTradeFailure(action string, e error) {
	var denial tradeDenial
	if e != nil && !errors.Is(e, errTradeMissing) && !errors.As(e, &denial) {
		log.Printf("trade %s: %v", action, e)
	}
}
