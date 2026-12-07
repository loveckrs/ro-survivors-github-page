package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestMariaDBLegacyCardSnapshotStaysOpenOnly(t *testing.T) {
	db := testDB(t)
	if err := tradeModeSchema(db); err != nil {
		t.Fatal(err)
	}
	if err := mailSchema(db); err != nil {
		t.Fatal(err)
	}
	testExec(t, db, "UPDATE trade_open_cards_bootstrap SET done=0 WHERE id=1")
	testExec(t, db, "UPDATE trade_mode SET mode='original',generation=0 WHERE id=1")
	t.Cleanup(func() { db.Exec("UPDATE trade_mode SET mode='original',generation=0 WHERE id=1") })
	a, _ := testAccount(t, db, 4, 0)
	b, _ := testAccount(t, db, 4, 0)
	testExec(t, db, "INSERT INTO friends(user_id,friend_id,user_name,friend_name,affinity) VALUES(?,?, 'a','b',30)", a, b)

	// Old mixed stock: verified drop, two legacy copies of that same card,
	// a bound only card, and the permanent arena prize.
	testGrant(t, db, a, false, []int{4001})
	_, save, _ := testGet(t, db, a)
	save.Cards[4001] = 3
	save.Cards[4123] = 1
	save.Cards[arenaPrizeCard] = 1
	raw, err := save.encode()
	if err != nil {
		t.Fatal(err)
	}
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", raw, a)
	bound, _ := json.Marshal(mailAttachment{Cards: map[int]int64{4123: 1}, Bound: true})
	testExec(t, db, "INSERT INTO game_mail(account_id,kind,title,body,attachment,claimed_at) VALUES(?,'gift','{}','{}',?,UTC_TIMESTAMP())", a, bound)

	if err = seedLegacyOpenCards(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	cardCount := func(id uint64, cid int) int64 { _, _, v := testGet(t, db, id); return v["cards"].(map[int]int64)[cid] }
	if got := cardCount(a, 4001); got != 1 {
		t.Fatalf("original: %d", got)
	}
	testExec(t, db, "UPDATE trade_mode SET mode='open',generation=generation+1 WHERE id=1")
	if got := cardCount(a, 4001); got != 3 || cardCount(a, 4123) != 0 || cardCount(a, arenaPrizeCard) != 0 {
		t.Fatalf("legacy/blocked: %d", got)
	}
	offer := emptyTradeOffer()
	offer.Cards = [][]int{{4001, 2}}
	if _, err = commitTrade(db, testKey(t), a, b, [2]tradeOfferData{offer, emptyTradeOffer()}, [2]int64{}); err != nil {
		t.Fatal(err)
	}
	if cardCount(a, 4001) != 1 || cardCount(b, 4001) != 2 {
		t.Fatal("account balances duplicated or lost")
	}
	testExec(t, db, "UPDATE trade_mode SET mode='original',generation=generation+1 WHERE id=1")
	if cardCount(a, 4001) != 0 || cardCount(b, 4001) != 1 {
		t.Fatal("open-only provenance was lost")
	}
	if _, _, _, err = tradePreview(db, b, a, [2]tradeOfferData{offer, emptyTradeOffer()}, false); !errors.Is(err, errTradeMissing) {
		t.Fatalf("original mode can spend open-only stock: %v", err)
	}

	// A later cloud save and a repeated bootstrap must not create new credits.
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	p, err := tradeLoadPlayer(tx, a, true)
	if err != nil {
		t.Fatal(err)
	}
	next, err := parseTradeSave(mustLegacyCardSave(t, p.Save))
	if err != nil {
		t.Fatal(err)
	}
	next.Cards[4001] = 999
	if _, err = tradeReconcileSave(tx, a, p.Save, &next, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = updateTradeSave(tx, a, next); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = seedLegacyOpenCards(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	testExec(t, db, "UPDATE trade_mode SET mode='open',generation=generation+1 WHERE id=1")
	if cardCount(a, 4001) != 1 || cardCount(b, 4001) != 2 {
		t.Fatal("save or mode toggle created stock")
	}
}

func mustLegacyCardSave(t *testing.T, s tradeSave) []byte {
	t.Helper()
	raw, err := s.encode()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
