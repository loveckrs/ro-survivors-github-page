package main

import (
	"encoding/json"
	"slices"
	"testing"
)

func socketTestPiece(uid string, item, q int, cards ...int) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"uid": uid, "itemId": item, "quality": q, "cards": cards})
	return raw
}

func TestTradeSocketProofConservation(t *testing.T) {
	const armorCard, weaponCard = 4001, 4017
	const uid = "srv-socket-proof"
	pristine := socketTestPiece(uid, 2302, 2, 0)
	fitted := socketTestPiece(uid, 2302, 2, armorCard)
	loose := tradeSave{Cards: map[int]int64{armorCard: 1}, Gear: []json.RawMessage{pristine}}
	slotted := tradeSave{Cards: map[int]int64{}, Gear: []json.RawMessage{fitted}}
	l := tradeLedger{Mode: tradeMode{Mode: "original"}, Cards: map[int]int64{armorCard: 1}, Gear: map[string]ownedTradeGear{uid: {Raw: pristine}}}
	check := func(name string, ledger tradeLedger, a, b tradeSave, want bool, remaining int64) {
		t.Helper()
		edits, stock, _, e := planTradeSocketEdits(ledger, a, b)
		if e != nil || (len(edits) > 0) != want {
			t.Fatalf("%s: edits=%v err=%v", name, edits, e)
		}
		if want && stock[armorCard] != remaining {
			t.Fatalf("%s: wrong verified wallet %v", name, stock)
		}
	}
	check("verified loose card moves onto gear", l, loose, slotted, true, 0)
	check("card must leave loose stock", l, loose, tradeSave{Cards: loose.Cards, Gear: slotted.Gear}, false, 0)
	check("no extra card on another item", l, loose, tradeSave{Cards: slotted.Cards, Gear: append(slices.Clone(slotted.Gear), socketTestPiece("legacy", 2302, 2, armorCard))}, false, 0)
	l.Cards = map[int]int64{}
	check("unverified loose card", l, loose, slotted, false, 0)
	l.Cards = map[int]int64{weaponCard: 1}
	check("wrong compound type", l, tradeSave{Cards: map[int]int64{weaponCard: 1}, Gear: loose.Gear}, tradeSave{Gear: []json.RawMessage{socketTestPiece(uid, 2302, 2, weaponCard)}}, false, 0)
	l.Cards = map[int]int64{armorCard: 1}
	check("cannot add an extra socket", l, loose, tradeSave{Gear: []json.RawMessage{socketTestPiece(uid, 2302, 2, armorCard, 0)}}, false, 0)
	check("cannot raise quality while inserting", l, loose, tradeSave{Gear: []json.RawMessage{socketTestPiece(uid, 2302, 3, armorCard)}}, false, 0)
	l.Gear[uid] = ownedTradeGear{Raw: fitted}
	l.Cards = map[int]int64{}
	check("removal from original verified gear", l, slotted, loose, true, 1)
	l.Mode = tradeMode{Mode: "open", Ready: true}
	l.Gear[uid] = ownedTradeGear{Raw: fitted, Status: 1}
	check("detaching a legacy or transferred card does not verify it", l, slotted, loose, true, 0)
	l.Cards = map[int]int64{armorCard: 1}
	l.Gear[uid] = ownedTradeGear{Raw: pristine, Status: 4}
	check("permanent reward remains protected", l, loose, slotted, false, 0)
}

func TestMariaDBTradeSocketProof(t *testing.T) {
	db := testDB(t)
	if e := tradeModeSchema(db); e != nil {
		t.Fatal(e)
	}
	oldMode, oldGen := "", uint64(0)
	if e := db.QueryRow("SELECT mode,generation FROM trade_mode WHERE id=1").Scan(&oldMode, &oldGen); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Exec("UPDATE trade_mode SET mode=?,generation=? WHERE id=1", oldMode, oldGen) })
	testExec(t, db, "UPDATE trade_mode SET mode='original' WHERE id=1")
	a, _ := testAccount(t, db, 10, 0)
	b, _ := testAccount(t, db, 10, 0)
	uid := "srv-" + testKey(t)
	empty, fitted := socketTestPiece(uid, 2302, 2, 0), socketTestPiece(uid, 2302, 2, 4001)
	testGrant(t, db, a, false, []int{4001})
	_, save, _ := testGet(t, db, a)
	save.Gear = append(save.Gear, empty)
	raw, e := save.encode()
	if e != nil {
		t.Fatal(e)
	}
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", raw, a)
	testExec(t, db, "INSERT INTO trade_gear(uid,account_id,piece,state) VALUES(?,?,?,0)", uid, a, empty)
	change := func(gear json.RawMessage, cards map[int]int64, bound []string) {
		_, before, _ := testGet(t, db, a)
		after := before
		after.Gear = []json.RawMessage{gear}
		after.Cards = cards
		tx, e := db.Begin()
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback()
		if _, e = tradeReconcileSave(tx, a, before, &after, bound); e != nil {
			t.Fatal(e)
		}
		if _, e = updateTradeSave(tx, a, after); e != nil {
			t.Fatal(e)
		}
		if e = tx.Commit(); e != nil {
			t.Fatal(e)
		}
	}
	allowed := func(account uint64) bool {
		_, _, v := testGet(t, db, account)
		return slices.Contains(v["uids"].([]string), uid)
	}
	wantLoose := func(n int64) {
		_, _, v := testGet(t, db, a)
		if v["cards"].(map[int]int64)[4001] != n {
			t.Fatalf("want %d tradable loose card(s): %v", n, v)
		}
	}
	change(fitted, map[int]int64{}, nil)
	if !allowed(a) {
		t.Fatal("clean item stopped being tradable after insertion")
	}
	wantLoose(0)
	change(empty, map[int]int64{4001: 1}, nil)
	if !allowed(a) {
		t.Fatal("clean item stopped being tradable after removal")
	}
	wantLoose(1)
	// Original-mode wear history still binds the item. Open mode permits it
	// only with the authoritative before-and-after proof.
	change(empty, map[int]int64{4001: 1}, []string{uid})
	change(fitted, map[int]int64{}, nil)
	if allowed(a) {
		t.Fatal("socket change cleared original wear binding")
	}
	testExec(t, db, "UPDATE trade_mode SET mode='open' WHERE id=1")
	if !allowed(a) {
		t.Fatal("verified socketed equipment unavailable in open mode")
	}
	wantLoose(0)
	testExec(t, db, "INSERT INTO friends(user_id,friend_id,user_name,friend_name,affinity) VALUES(?,?, 'a','b',30)", a, b)
	offer := emptyTradeOffer()
	offer.Gear = []map[string]any{{"uid": uid}}
	pair := [2]tradeOfferData{offer, emptyTradeOffer()}
	quote, _, _, e := tradePreview(db, a, b, pair, false)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = commitTrade(db, testKey(t), a, b, pair, [2]int64{quote[0].Value, quote[1].Value}); e != nil {
		t.Fatal(e)
	}
	_, got, _ := testGet(t, db, b)
	if len(got.Gear) != 1 || got.Cards[4001] != 0 {
		t.Fatal("transfer did not contain exactly the slotted item")
	}
	piece, e := pieceOf(got.Gear[0])
	if e != nil || !slices.Equal(piece.Cards, []int{4001}) {
		t.Fatalf("card did not follow the equipment: %v %v", piece, e)
	}
}

func TestOpenOnlyCardSocketRoundTrip(t *testing.T) {
	const card, uid = 4001, "legacy-open-proof"
	raw := socketTestPiece(uid, 2302, 2, 0)
	fitted := socketTestPiece(uid, 2302, 2, card)
	loose := tradeSave{Gear: []json.RawMessage{raw}, Cards: map[int]int64{card: 1}}
	slotted := tradeSave{Gear: []json.RawMessage{fitted}, Cards: map[int]int64{}}
	l := tradeLedger{Mode: tradeMode{Mode: "open", Ready: true}, OpenCards: map[int]int64{card: 1},
		Gear: map[string]ownedTradeGear{uid: {Raw: raw}}}
	edits, standard, open, err := planTradeSocketEdits(l, loose, slotted)
	if err != nil || len(edits) != 1 || edits[0].Original || standard[card] != 0 || open[card] != 0 {
		t.Fatalf("wrong insert proof: %v %v %v %v", edits, standard, open, err)
	}
	l.Mode.Mode = "original"
	if edits, _, _, err = planTradeSocketEdits(l, loose, slotted); err != nil || len(edits) != 0 {
		t.Fatalf("original mode accepted open-only copy: %v %v", edits, err)
	}
	l.Mode.Mode = "open"
	l.OpenCards = nil
	l.Gear[uid] = ownedTradeGear{Raw: raw, OpenRaw: fitted, Status: 1}
	edits, standard, open, err = planTradeSocketEdits(l, slotted, loose)
	if err != nil || len(edits) != 1 || edits[0].Original || standard[card] != 0 || open[card] != 1 {
		t.Fatalf("wrong detach credit: %v %v %v %v", edits, standard, open, err)
	}
	fake := loose
	fake.Cards = map[int]int64{card: 2}
	if edits, _, _, err = planTradeSocketEdits(l, slotted, fake); err != nil || len(edits) != 0 {
		t.Fatalf("duplicated loose copy accepted: %v %v", edits, err)
	}
}
