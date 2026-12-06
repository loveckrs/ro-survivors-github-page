package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCustomTradeSettingsValidation(t *testing.T) {
	d := defaultTradeRules()
	if !d.balanced(1000, 900) || d.balanced(1000, 899) {
		t.Fatal(d)
	}
	c := d
	c.Preset = "custom"
	c.BalancePercent = 25
	c.MinAgeDays = 0
	c.DailyLimit = 2
	c.Cards[0] = 1
	c.Gear[0] = 0
	b, _ := json.Marshal(c)
	r, ok := parseTradeRules(b)
	if !ok || r != c || !r.balanced(1000, 750) || r.balanced(1000, 749) || !r.affinityExempt(0, "gear", 0, "") || !r.affinityExempt(1, "card", 0, "normal") {
		t.Fatal(r)
	}
	r.BalanceEnabled = false
	if !r.balanced(1000, 0) || r.balanced(-1, 1000) {
		t.Fatal(r)
	}
	for _, bad := range []string{`{}`, strings.ReplaceAll(string(b), `"balanceEnabled":true`, `"balanceEnabled":null`), strings.ReplaceAll(string(b), `[0,4,8,15,25]`, `[null,4,8,15,25]`)} {
		if _, ok := parseTradeRules([]byte(bad)); ok {
			t.Fatalf("invalid accepted: %s", bad)
		}
	}
	r.Preset = "factory"
	if (tradeMode{Rules: r}).requirements() != d {
		t.Fatal("factory does not override custom fields")
	}
}
func TestMariaDBCustomTradeSettings(t *testing.T) {
	db := testDB(t)
	if err := tradeModeSchema(db); err != nil {
		t.Fatal(err)
	}
	testExec(t, db, "DELETE FROM trade_rule_settings")
	testExec(t, db, "UPDATE trade_mode SET mode='original',generation=0 WHERE id=1")
	t.Cleanup(func() {
		db.Exec("DELETE FROM trade_rule_settings")
		db.Exec("UPDATE trade_mode SET mode='original',generation=0 WHERE id=1")
	})
	a, _ := testAccount(t, db, 0, 300)
	b, _ := testAccount(t, db, 0, 300)
	if e := tradeAccountChecks(context.Background(), db, a, b); tradeWhy(e, a) != "young" {
		t.Fatalf("default allowed: %v", e)
	}
	set := func(gen int, r tradeRules, want int) {
		body, _ := json.Marshal(map[string]any{"mode": "original", "generation": gen, "rules": r})
		w := httptest.NewRecorder()
		(&localAdmin{db: db}).setTradeMode(w, httptest.NewRequest("POST", "/console/trade-mode", strings.NewReader(string(body))))
		if w.Code != want {
			t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
		}
	}
	r := defaultTradeRules()
	r.Preset = "custom"
	r.MinAgeDays = 0
	r.DailyLimit = 1
	r.BalanceEnabled = false
	r.Gear[0] = 0
	r.Cards[0] = 0
	set(0, r, 200)
	set(0, r, 409)
	m, e := readTradeMode(context.Background(), db, false)
	if e != nil || m.Rules != r || m.Generation != 1 {
		t.Fatal(m, e)
	}
	if e = tradeAccountChecks(context.Background(), db, a, b); e != nil {
		t.Fatal(e)
	}
	// Verified Kafra can be gifted only because the custom balance gate is off.
	testExec(t, db, "INSERT INTO trade_wallets(account_id,cards,kafra) VALUES(?,'{}',100) ON DUPLICATE KEY UPDATE kafra=100", a)
	give := emptyTradeOffer()
	give.Kafra = 20
	offers := [2]tradeOfferData{give, emptyTradeOffer()}
	if _, e = commitTrade(db, testKey(t), a, b, offers, [2]int64{200, 0}, 0); tradeWhy(e, a) != "rulesChanged" {
		t.Fatal(e)
	}
	if _, e = commitTrade(db, testKey(t), a, b, offers, [2]int64{200, 0}, 1); e != nil {
		t.Fatal(e)
	}
	if e = tradeAccountChecks(context.Background(), db, a, b); tradeWhy(e, a) != "limit" {
		t.Fatal(e)
	}
	r.Preset = "factory"
	set(1, r, 200)
	if e = tradeAccountChecks(context.Background(), db, a, b); tradeWhy(e, a) != "young" {
		t.Fatal(e)
	}
	m, e = readTradeMode(context.Background(), db, false)
	if e != nil || m.Generation != 2 || m.Rules.BalanceEnabled || m.requirements().BalancePercent != 10 {
		t.Fatal(m, e)
	}
}
