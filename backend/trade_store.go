package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

var errTradeMissing = errors.New("missing")
var errTradeBusy = errors.New("unavailable")

const tradePrefix = "srv-"
const tradeMaxSave = 4 << 20
const selectSave = "SELECT rev,doc FROM account_saves WHERE account_id=?"

type tradePiece struct {
	UID     string            `json:"uid"`
	Item    int               `json:"itemId"`
	Quality int               `json:"quality"`
	Tier    int               `json:"tier"`
	Refine  int               `json:"refine"`
	Cards   []int             `json:"cards"`
	Affixes []json.RawMessage `json:"affixes"`
	Jewels  []string          `json:"jewels"`
	Owner   string            `json:"owner"`
	Safe    bool              `json:"safe"`
}
type tradeSave struct {
	doc   map[string]json.RawMessage
	stash map[string]json.RawMessage
	Gear  []json.RawMessage
	Cards map[int]int64
	Kafra int64
	Worn  map[string]bool
}

func parseTradeSave(raw []byte) (tradeSave, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
		return tradeSave{}, errTradeMissing
	}
	return decodeTradeSave(doc)
}
func decodeTradeSave(doc map[string]json.RawMessage) (tradeSave, error) {
	s := tradeSave{doc: doc, stash: map[string]json.RawMessage{}, Gear: []json.RawMessage{}, Cards: map[int]int64{}, Worn: map[string]bool{}}
	if src, ok := doc["account.v1"]; ok {
		var raw string
		if json.Unmarshal(src, &raw) != nil || json.Unmarshal([]byte(raw), &s.stash) != nil || s.stash == nil {
			return s, errTradeMissing
		}
		for k, v := range map[string]any{"inventory": &s.Gear, "cards": &s.Cards, "kafra": &s.Kafra} {
			if x := s.stash[k]; x != nil && json.Unmarshal(x, v) != nil {
				return s, errTradeMissing
			}
		}
	}
	if s.Gear == nil {
		s.Gear = []json.RawMessage{}
	}
	if s.Cards == nil {
		s.Cards = map[int]int64{}
	}
	if !validTradeAmount(s.Kafra) {
		return s, errTradeMissing
	}
	for id, n := range s.Cards {
		if id <= 0 || !validTradeAmount(n) {
			return s, errTradeMissing
		}
	}
	if src, ok := doc["characters.v1"]; ok {
		var raw string
		var chars []struct {
			Equipped map[string]string `json:"equipped"`
		}
		if json.Unmarshal(src, &raw) != nil || json.Unmarshal([]byte(raw), &chars) != nil {
			return s, errTradeMissing
		}
		for _, ch := range chars {
			for _, uid := range ch.Equipped {
				if uid != "" {
					s.Worn[uid] = true
				}
			}
		}
	}
	return s, nil
}
func (s tradeSave) encode() ([]byte, error) {
	for k, v := range map[string]any{"inventory": s.Gear, "cards": s.Cards, "kafra": s.Kafra} {
		b, e := json.Marshal(v)
		if e != nil {
			return nil, e
		}
		s.stash[k] = b
	}
	b, e := json.Marshal(s.stash)
	if e != nil {
		return nil, e
	}
	s.doc["account.v1"], e = json.Marshal(string(b))
	if e != nil {
		return nil, e
	}
	b, e = json.Marshal(s.doc)
	if len(b) > tradeMaxSave {
		return nil, errTradeMissing
	}
	return b, e
}
func pieceOf(raw json.RawMessage) (tradePiece, error) {
	var p tradePiece
	if json.Unmarshal(raw, &p) != nil || p.UID == "" || len(p.UID) > 128 {
		return p, errTradeMissing
	}
	return p, nil
}
func sameTradePiece(a, b tradePiece) bool {
	a.Safe = false
	b.Safe = false
	if len(a.Affixes) == 0 {
		a.Affixes = nil
	}
	if len(b.Affixes) == 0 {
		b.Affixes = nil
	}
	if len(a.Cards) == 0 {
		a.Cards = nil
	}
	if len(b.Cards) == 0 {
		b.Cards = nil
	}
	if len(a.Jewels) == 0 {
		a.Jewels = nil
	}
	if len(b.Jewels) == 0 {
		b.Jewels = nil
	}
	// Affix objects may have a different serialization order in the browser.
	for i := range a.Affixes {
		a.Affixes[i] = canonicalTradeJSON(a.Affixes[i])
	}
	for i := range b.Affixes {
		b.Affixes[i] = canonicalTradeJSON(b.Affixes[i])
	}
	return reflect.DeepEqual(a, b)
}
func canonicalTradeJSON(raw json.RawMessage) json.RawMessage {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return raw
	}
	x, _ := json.Marshal(v)
	return x
}

type ownedTradeGear struct {
	Raw     json.RawMessage
	OpenRaw json.RawMessage
	Status  int // 0 eligible, 1 original-mode bound, 2 consumed, 3 local simulated loot, 4 permanent reward binding
	Group   string
	InHour  bool
}
type tradeLedger struct {
	Mode        tradeMode
	UnsafeKafra int64
	Gear        map[string]ownedTradeGear
	Cards       map[int]int64
	OpenCards   map[int]int64
	Kafra       int64
}

func loadTradeLedger(tx *sql.Tx, id uint64) (tradeLedger, error) {
	l := tradeLedger{Gear: map[string]ownedTradeGear{}, Cards: map[int]int64{}}
	mode, err := readTradeMode(context.Background(), tx, false)
	if err != nil {
		return l, err
	}
	l.Mode = mode
	if mode.Ready {
		err = tx.QueryRow("SELECT unverified FROM trade_open_wallets WHERE account_id=?", id).Scan(&l.UnsafeKafra)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return l, err
		}
	}
	l.OpenCards, err = readLegacyOpenCards(tx, id)
	if err != nil {
		return l, err
	}
	var cards []byte
	err = tx.QueryRow("SELECT cards,kafra FROM trade_wallets WHERE account_id=?", id).Scan(&cards, &l.Kafra)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return l, err
	}
	if err == nil {
		if err = json.Unmarshal(cards, &l.Cards); err != nil {
			return l, err
		}
	}
	if l.Cards == nil {
		l.Cards = map[int]int64{}
	}
	query := "SELECT g.uid,g.piece,g.state,COALESCE(g.group_key,''),g.created_at>=UTC_TIMESTAMP()-INTERVAL 1 HOUR,NULL FROM trade_gear g WHERE g.account_id=? AND g.state IN (0,1,3,4)"
	if l.Mode.Ready {
		query = "SELECT g.uid,g.piece,g.state,COALESCE(g.group_key,''),g.created_at>=UTC_TIMESTAMP()-INTERVAL 1 HOUR,o.piece FROM trade_gear g LEFT JOIN trade_open_gear o ON o.uid=g.uid WHERE g.account_id=? AND g.state IN (0,1,3,4)"
	}
	rows, err := tx.Query(query, id)
	if err != nil {
		return l, err
	}
	defer rows.Close()
	for rows.Next() {
		var uid string
		var g ownedTradeGear
		var open []byte
		if err = rows.Scan(&uid, &g.Raw, &g.Status, &g.Group, &g.InHour, &open); err != nil {
			return l, err
		}
		g.OpenRaw = open
		l.Gear[uid] = g
	}
	return l, rows.Err()
}
func writeTradeWallet(tx *sql.Tx, id uint64, l tradeLedger) error {
	b, e := json.Marshal(l.Cards)
	if e != nil {
		return e
	}
	_, e = tx.Exec("INSERT INTO trade_wallets(account_id,cards,kafra) VALUES(?,?,?) ON DUPLICATE KEY UPDATE cards=VALUES(cards),kafra=VALUES(kafra)", id, b, l.Kafra)
	if e == nil && l.Mode.Ready {
		if l.UnsafeKafra > 0 {
			_, e = tx.Exec("INSERT INTO trade_open_wallets(account_id,unverified) VALUES(?,?) ON DUPLICATE KEY UPDATE unverified=VALUES(unverified)", id, l.UnsafeKafra)
		} else {
			_, e = tx.Exec("DELETE FROM trade_open_wallets WHERE account_id=?", id)
		}
	}
	if e == nil && l.OpenCards != nil {
		e = writeLegacyOpenCards(tx, id, l.OpenCards)
	}
	return e
}
func (l tradeLedger) available(s tradeSave) tradeLedger {
	a := tradeLedger{Gear: map[string]ownedTradeGear{}, Cards: map[int]int64{}, Kafra: max(0, min(s.Kafra, l.Kafra))}
	if l.Mode.Mode == "open" {
		a.Kafra = max(0, s.Kafra-l.UnsafeKafra)
	}
	for id, owned := range s.Cards {
		count := min(owned, l.Cards[id])
		if l.Mode.Mode == "open" {
			count += min(owned-count, l.OpenCards[id])
		}
		if count > 0 && id != arenaPrizeCard && cardSale(id) > 0 {
			a.Cards[id] = count
		}
	}
	seen := map[string]bool{}
	for _, raw := range s.Gear {
		p, e := pieceOf(raw)
		if e != nil {
			continue
		}
		if seen[p.UID] {
			delete(a.Gear, p.UID)
			continue
		}
		seen[p.UID] = true
		g, ok := l.Gear[p.UID]
		if !ok || p.Owner != "" || s.Worn[p.UID] || gearSale(p) == 0 || tradeProtectedGear[p.Item] {
			continue
		}
		rawProof := g.Raw
		if l.Mode.Mode == "open" {
			if g.Status != 0 && g.Status != 1 {
				continue
			}
			rawProof = tradeOpenPiece(g)
		} else if g.Status != 0 {
			continue
		}
		original, err := pieceOf(rawProof)
		if err != nil || !sameTradePiece(p, original) {
			continue
		}
		slotted := false
		for _, j := range p.Jewels {
			if j != "" {
				slotted = true
				break
			}
		}
		if !slotted || l.Mode.Mode == "open" {
			g.Raw = rawProof
			a.Gear[p.UID] = g
		}
	}
	return a
}
func tradePublic(s tradeSave, l tradeLedger) map[string]any {
	a := l.available(s)
	ids, bound := []string{}, []string{}
	for uid := range a.Gear {
		ids = append(ids, uid)
	}
	eligible := a.Gear
	if l.Mode.Mode == "open" && len(s.Worn) > 0 {
		s.Worn = nil
		eligible = l.available(s).Gear
	}
	for _, raw := range s.Gear {
		if p, e := pieceOf(raw); e == nil {
			if _, ok := eligible[p.UID]; !ok {
				bound = append(bound, p.UID)
			}
		}
	}
	sort.Strings(ids)
	return map[string]any{"uids": ids, "bound": bound, "cards": a.Cards, "ores": map[string]int{}, "kafra": a.Kafra, "mode": l.Mode.Mode, "generation": l.Mode.Generation}
}
func tradeReadSave(ctx context.Context, db *sql.DB, id uint64, migrateStory ...bool) (rev uint64, raw json.RawMessage, view map[string]any, err error) {
 migrate:=len(migrateStory)>0 && migrateStory[0]
 tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: !migrate})
	if err != nil {
		return
	}
	defer tx.Rollback()
	query:=selectSave
	if migrate {query+=" FOR UPDATE"}
	err = tx.QueryRowContext(ctx, query, id).Scan(&rev, &raw)
	if err != nil {
		return
	}
	s, e := parseTradeSave(raw)
	if e != nil {
		err = e
		return
	}
	l, e := loadTradeLedger(tx, id)
	if e != nil {
		err = e
		return
	}
	if migrate {
  var migrated json.RawMessage
  if migrated,err=storyMigrateStored(ctx,tx,id,s.doc,&rev);err!=nil{return}
  if migrated!=nil {raw=migrated}
 }
 view = tradePublic(s, l)
 err = tx.Commit()
	return
}

// Cloud saves can consume or bind verified assets, but cannot mint them or
// restore transferred UIDs. Imported legacy assets remain unverified.
func tradeReconcileSave(tx *sql.Tx, id uint64, previous tradeSave, s *tradeSave, bound []string) (bool, error) {
	l, err := loadTradeLedger(tx, id)
	if err != nil {
		return false, err
	}
	filteredPoints := l.Mode.Ready && s.Kafra > previous.Kafra
	if filteredPoints {
		s.Kafra = previous.Kafra
	}
	l.UnsafeKafra = max(0, l.UnsafeKafra-max(0, previous.Kafra-s.Kafra))
	if err = reconcileTradeSockets(tx, id, &l, previous, *s); err != nil {
		return false, err
	}
	previousUIDs := make(map[string]bool, len(previous.Gear))
	for _, raw := range previous.Gear {
		if piece, e := pieceOf(raw); e == nil {
			previousUIDs[piece.UID] = true
		}
	}
	added := map[string]bool{}
	for _, uid := range bound {
		added[uid] = true
	}
	seen := map[string]bool{}
	out := make([]json.RawMessage, 0, len(s.Gear))
	filtered := filteredPoints
	for _, raw := range s.Gear {
		p, err := pieceOf(raw)
		if err != nil {
			return false, err
		}
		if seen[p.UID] {
			return false, errTradeMissing
		}
		seen[p.UID] = true
		rec, ok := l.Gear[p.UID]
		if !ok {
			known := strings.HasPrefix(p.UID, tradePrefix)
			// A snapshot-restored legacy UID must not reappear on the sender
			// after transfer, sale or destruction, even without an srv- prefix.
			if !known && !previousUIDs[p.UID] {
				if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM trade_gear WHERE uid=?)", p.UID).Scan(&known); err != nil {
					return false, err
				}
			}
			if known {
				filtered = true
				continue
			}
		}
		out = append(out, raw)
		if !ok {
			continue
		}
		old, err := pieceOf(rec.Raw)
		if err != nil {
			return false, err
		}
		// Keep the original rules reversible: open mode never consults this wear flag.
		if rec.Status == 0 && (p.Owner != "" || s.Worn[p.UID] || previous.Worn[p.UID] || added[p.UID] || !sameTradePiece(p, old)) {
			if _, err = tx.Exec("UPDATE trade_gear SET state=1 WHERE uid=? AND account_id=?", p.UID, id); err != nil {
				return false, err
			}
		}
	}
	for uid := range l.Gear {
		if !seen[uid] {
			if _, err = tx.Exec("UPDATE trade_gear SET state=2 WHERE uid=? AND account_id=?", uid, id); err != nil {
				return false, err
			}
		}
	}
	s.Gear = out
	for cid, n := range l.Cards {
		l.Cards[cid] = min(n, s.Cards[cid])
		if l.Cards[cid] <= 0 {
			delete(l.Cards, cid)
		}
	}
	l.capOpenCards(*s)
	l.Kafra = min(l.Kafra, s.Kafra)
	return filtered, writeTradeWallet(tx, id, l)
}
func recordTradeGrant(tx *sql.Tx, id uint64, g opGrant, group *string) error {
	for _, piece := range g.Gear {
		raw, err := json.Marshal(piece)
		if err != nil {
			return err
		}
		p, err := pieceOf(raw)
		if err != nil || !strings.HasPrefix(p.UID, tradePrefix) || gearSale(p) == 0 {
			return fmt.Errorf("invalid server-issued gear")
		}
		state := 0
		if g.Bound {
			state = 3
		}
		if _, err = tx.Exec("INSERT INTO trade_gear(uid,account_id,piece,group_key,state) VALUES(?,?,?,?,?)", p.UID, id, raw, group, state); err != nil {
			return err
		}
	}
	if g.Bound || len(g.Cards) == 0 {
		return nil
	}
	l, err := loadTradeLedger(tx, id)
	if err != nil {
		return err
	}
	for _, cid := range g.Cards {
		if cardSale(cid) > 0 {
			l.Cards[cid]++
		}
	}
	return writeTradeWallet(tx, id, l)
}
func updateTradeSave(tx *sql.Tx, id uint64, s tradeSave) ([]byte, error) {
	raw, err := s.encode()
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec("UPDATE account_saves SET rev=rev+1,doc=? WHERE account_id=?", raw, id)
	return raw, err
}
func cardStacks(l tradeLedger) [][]int64 {
	out := [][]int64{}
	for id, n := range l.Cards {
		out = append(out, []int64{int64(id), n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

func tradeViewAfterGrant(ctx context.Context, db *sql.DB, id, rev uint64) map[string]any {
	current, _, view, e := tradeReadSave(ctx, db, id)
	if e != nil {
		logTradeFailure("grant ledger", e)
	}
	if current != rev || e != nil {
		return nil
	}
	return view
}
