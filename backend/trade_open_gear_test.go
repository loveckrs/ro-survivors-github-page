package main

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
)

func TestMariaDBOpenStockRecoveryAndReplayProtection(t *testing.T) {
	db := testDB(t)
	if err := tradeModeSchema(db); err != nil {
		t.Fatal(err)
	}
	if err := mailSchema(db); err != nil {
		t.Fatal(err)
	}
	testExec(t, db, "DELETE FROM trade_open_cards_bootstrap WHERE id=2")
	testExec(t, db, "UPDATE trade_mode SET mode='original' WHERE id=1")
	t.Cleanup(func() { db.Exec("UPDATE trade_mode SET mode='original',generation=0 WHERE id=1") })
	a, _ := testAccount(t, db, 10, 0)
	b, _ := testAccount(t, db, 10, 0)
	testExec(t, db, "INSERT INTO friends(user_id,friend_id,user_name,friend_name,affinity) VALUES(?,?, 'a','b',30)", a, b)
	legacy, duplicate := "legacy-"+testKey(t), "dup-"+testKey(t)
	upgraded, fallback, protected := testGrant(t, db, a, true, nil), testGrant(t, db, a, true, nil), testGrant(t, db, a, true, nil)
	testExec(t, db, "UPDATE trade_gear SET state=3 WHERE uid=?", fallback)
	testExec(t, db, "UPDATE trade_gear SET state=4 WHERE uid=?", protected)
	_, save, _ := testGet(t, db, a)
	for i, raw := range save.Gear {
		p, _ := pieceOf(raw)
		if p.UID == upgraded {
			p.Refine = 6
			save.Gear[i], _ = json.Marshal(p)
		}
	}
	leg, _ := json.Marshal(tradePiece{UID: legacy, Item: 2302, Refine: 6})
	dup, _ := json.Marshal(tradePiece{UID: duplicate, Item: 2302})
	save.Gear = append(save.Gear, leg, dup)
	save.Cards[4001] = 3
	save.Cards[4123] = 1
	save.Cards[arenaPrizeCard] = 1
	testExec(t, db, "INSERT INTO trade_open_cards(account_id,cards) VALUES(?,?)", a, `{"4001":1}`)
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", mustLegacyCardSave(t, save), a)
	bound, _ := json.Marshal(mailAttachment{Cards: map[int]int64{4123: 1}, Bound: true})
	testExec(t, db, "INSERT INTO game_mail(account_id,kind,title,body,attachment,claimed_at) VALUES(?,'gift','{}','{}',?,UTC_TIMESTAMP())", a, bound)
	_, s2, _ := testGet(t, db, b)
	s2.Gear = append(s2.Gear, dup)
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", mustLegacyCardSave(t, s2), b)
	if err := seedOpenTradeRecovery(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	_, _, original := testGet(t, db, a)
	if len(original["uids"].([]string)) != 0 || len(original["cards"].(map[int]int64)) != 0 {
		t.Fatal(original)
	}
	testExec(t, db, "UPDATE trade_mode SET mode='open' WHERE id=1")
	_, _, open := testGet(t, db, a)
	items := open["uids"].([]string)
	for _, id := range []string{legacy, upgraded, fallback} {
		if !slices.Contains(items, id) {
			t.Fatalf("%s missing: %v", id, open)
		}
	}
	for _, id := range []string{duplicate, protected} {
		if slices.Contains(items, id) {
			t.Fatalf("%s was unlocked: %v", id, open)
		}
	}
	if cards := open["cards"].(map[int]int64); cards[4001] != 3 || cards[4123] != 0 || cards[arenaPrizeCard] != 0 {
		t.Fatal(cards)
	}
	offer := emptyTradeOffer()
	offer.Gear = []map[string]any{{"uid": legacy}}
	offer.Cards = [][]int{{4001, 2}}
	pair := [2]tradeOfferData{offer, emptyTradeOffer()}
	q, _, _, err := tradePreview(db, a, b, pair, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = commitTrade(db, testKey(t), a, b, pair, [2]int64{q[0].Value, q[1].Value}); err != nil {
		t.Fatal(err)
	}
	_, after, _ := testGet(t, db, a)
	next := after
	next.Gear = append(append([]json.RawMessage{}, after.Gear...), leg)
	next.Cards = map[int]int64{4001: 100}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	filtered, err := tradeReconcileSave(tx, a, after, &next, nil)
	if err != nil || !filtered || len(next.Gear) != len(after.Gear) {
		t.Fatalf("replay accepted: %v %v", filtered, err)
	}
	if _, err = updateTradeSave(tx, a, next); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = seedOpenTradeRecovery(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	_, _, viewB := testGet(t, db, b)
	_, _, viewA := testGet(t, db, a)
	if !slices.Contains(viewB["uids"].([]string), legacy) || viewB["cards"].(map[int]int64)[4001] != 2 ||
		viewA["cards"].(map[int]int64)[4001] != 1 {
		t.Fatalf("stocks after recovery/replay: %v %v", viewA, viewB)
	}
	testExec(t, db, "UPDATE trade_mode SET mode='original' WHERE id=1")
	_, _, viewB = testGet(t, db, b)
	if slices.Contains(viewB["uids"].([]string), legacy) || viewB["cards"].(map[int]int64)[4001] != 0 {
		t.Fatal(viewB)
	}
}
