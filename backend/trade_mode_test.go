package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMariaDBTradeModesRoundTrip(t *testing.T) {
	db := testDB(t)
	if err := tradeModeSchema(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec("UPDATE trade_mode SET mode='original',generation=0 WHERE id=1") })
	testExec(t, db, "UPDATE trade_mode SET mode='original',generation=0 WHERE id=1")
	a, _ := testAccount(t, db, 10, 1000)
	b, _ := testAccount(t, db, 10, 1000)
	gear := testGrant(t, db, a, true, nil) // will be bound by an ordinary equip save
	clean := testGrant(t, db, a, true, nil)
	reserved := testGrant(t, db, a, true, nil)
	testExec(t, db, "UPDATE trade_gear SET state=4 WHERE uid=?", reserved)
	testExec(t, db, "INSERT INTO trade_wallets(account_id,cards,kafra) VALUES(?,'{}',25) ON DUPLICATE KEY UPDATE kafra=25", a)
	testExec(t, db, "INSERT INTO trade_open_wallets(account_id,unverified) VALUES(?,100)", a)
	_, previous, view := testGet(t, db, a)
	if view["mode"] != "original" || view["kafra"] != int64(25) {
		t.Fatal(view)
	}
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	s := previous
	s.Worn = map[string]bool{gear: true}
	s.Kafra += 100000
	if filtered, e := tradeReconcileSave(tx, a, previous, &s, []string{gear}); e != nil || !filtered || s.Kafra != previous.Kafra {
		t.Fatalf("mint accepted: %v, %v, %d", filtered, e, s.Kafra)
	}
	// Keep the authentic equipment state unchanged while exercising the shadow bind.
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	var state int
	if e = db.QueryRow("SELECT state FROM trade_gear WHERE uid=?", gear).Scan(&state); e != nil || state != 1 {
		t.Fatalf("binding state %d %v", state, e)
	}
	set := func(payload string, expected int) {
		r := httptest.NewRequest(http.MethodPost, "http://localhost/console/trade-mode", strings.NewReader(payload))
		w := httptest.NewRecorder()
		(&localAdmin{db: db}).setTradeMode(w, r)
		if w.Code != expected {
			t.Fatalf("%d: %s", w.Code, w.Body.String())
		}
	}
	set(`{"mode":"open","generation":0}`, 200)
	_, _, view = testGet(t, db, a)
	if view["mode"] != "open" || view["generation"] != uint64(1) || view["kafra"] != int64(900) {
		t.Fatal(view)
	}
	allowed := func(view map[string]any, uid string) bool {
		for _, v := range view["uids"].([]string) {
			if v == uid {
				return true
			}
		}
		return false
	}
	if !allowed(view, gear) || !allowed(view, clean) || allowed(view, reserved) {
		t.Fatal(view)
	}
	// A paired exchange preserves the original provenance of each unit.
	// A gives 80 personal points for an equal offer from B, so neither gains original-mode points.
	give := emptyTradeOffer()
	give.Kafra = 80
	offers := [2]tradeOfferData{give, give}
	if _, e = commitTrade(db, testKey(t), a, b, offers, [2]int64{800, 800}, 0); tradeWhy(e, a) != "rulesChanged" {
		t.Fatal(e)
	}
	if _, e = commitTrade(db, testKey(t), a, b, offers, [2]int64{800, 800}, 1); e != nil {
		t.Fatal(e)
	}
	// Exercise a real exchange of previously bound equipment without changing its UID.
	giveGear := emptyTradeOffer()
	giveGear.Gear = []map[string]any{{"uid": gear}}
	z := testGrant(t, db, b, true, nil)
	getGear := emptyTradeOffer()
	getGear.Gear = []map[string]any{{"uid": z}}
	pair := [2]tradeOfferData{giveGear, getGear}
	quote, _, _, e := tradePreview(db, a, b, pair, false, 1)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = commitTrade(db, testKey(t), a, b, pair, [2]int64{quote[0].Value, quote[1].Value}, 1); e != nil {
		t.Fatal(e)
	}
	_, _, after := testGet(t, db, b)
	if !allowed(after, gear) {
		t.Fatal(after)
	}
	set(`{"mode":"original","generation":0}`, 409)
	set(`{"mode":"original","generation":1}`, 200)
	_, _, after = testGet(t, db, b)
	if allowed(after, gear) || after["kafra"] != int64(0) {
		t.Fatal(after)
	}
	_, _, after = testGet(t, db, a)
	if !allowed(after, clean) || after["kafra"] != int64(25) || allowed(after, reserved) {
		t.Fatal(after)
	}
	report, e := readTradeMode(context.Background(), db, false)
	if e != nil || report.Generation != 2 || report.Mode != "original" {
		t.Fatal(report, e)
	}
}

func TestOpenTradeRejectsUnverifiedGearChanges(t *testing.T) {
	raw := json.RawMessage(`{"uid":"srv-original","itemId":2302,"cards":[]}`)
	changed := json.RawMessage(`{"uid":"srv-original","itemId":2302,"refine":9,"cards":[]}`)
	l := tradeLedger{Mode: tradeMode{Mode: "open"}, Gear: map[string]ownedTradeGear{"srv-original": {Raw: raw, Status: 1}}}
	s := tradeSave{Gear: []json.RawMessage{changed}}
	if len(l.available(s).Gear) != 0 {
		t.Fatal("client-only weapon change admitted")
	}
	l.Gear["srv-original"] = ownedTradeGear{Raw: raw, OpenRaw: changed, Status: 1}
	if len(l.available(s).Gear) != 1 {
		t.Fatal("verified change rejected")
	}
	l.Mode.Mode = "original"
	if len(l.available(s).Gear) != 0 {
		t.Fatal("original state overwritten")
	}
}

func TestTradeModeSwitchIsLocalAndAuthenticated(t *testing.T) {
	handler := (&localAdmin{}).handler("127.0.0.1:12345", "console-session")
	for _, tc := range []struct {
		remote, key string
		want        int
	}{
		{"198.51.100.10:1234", "console-session", 404},
		{"127.0.0.1:64322", "wrong", 401},
	} {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:12345/console/trade-mode", strings.NewReader(`{"mode":"open","generation":0}`))
		r.RemoteAddr = tc.remote
		r.Header.Set("Origin", "http://127.0.0.1:12345")
		r.Header.Set("Authorization", "Bearer "+tc.key)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("got %d want %d", w.Code, tc.want)
		}
	}
}
