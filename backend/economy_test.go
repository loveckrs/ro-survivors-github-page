package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func economyFixture(t *testing.T) tradePlayer {
	t.Helper()
	s, e := parseTradeSave([]byte(`{"account.v1":"{\"inventory\":[{\"uid\":\"ring\",\"itemId\":2603,\"tier\":3,\"cards\":[null]}],\"materials\":{\"25761\":2,\"22682\":19},\"jewels\":{\"g.str.0\":2},\"dust\":100,\"kafra\":3000}","characters.v1":"[{\"id\":\"alice\",\"job\":\"swordsman\"}]" }`))
	if e != nil {
		t.Fatal(e)
	}
	return tradePlayer{ID: 1, Save: s, Ledger: tradeLedger{Kafra: 2100}}
}
func TestEconomyBuySpendsNonTradeableKafraFirst(t *testing.T) {
	p := economyFixture(t)
	count := int64(10)
	if _, e := economyApply(nil, &p, "buy", economyRequest{Ore: 1011, Count: &count}, nil); e != nil {
		t.Fatal(e)
	}
	if p.Save.Kafra != 2600 || p.Ledger.Kafra != 2100 {
		t.Fatal(p.Save.Kafra, p.Ledger.Kafra)
	}
	_, e := economyApply(nil, &p, "buyWeapon", economyRequest{ID: 1101, Char: "alice"}, nil)
	if e != nil {
		t.Fatal(e)
	}
	var item economyItem
	if e = json.Unmarshal(p.Save.Gear[len(p.Save.Gear)-1], &item); e != nil || item.Owner != "alice" || item.Item != 1101 || item.UID == "" {
		t.Fatal(item, e)
	}
	if _, e = economyApply(nil, &p, "buyWeapon", economyRequest{ID: 13101, Char: "alice"}, nil); !errors.Is(e, errEconomyBad) {
		t.Fatal(e)
	}
	if e = economySpendKafra(&p, 600); e != nil || p.Save.Kafra != 1940 || p.Ledger.Kafra != 1940 {
		t.Fatal(p.Save.Kafra, p.Ledger.Kafra, e)
	}
}
func TestEconomyJewelRoundTripAndDestruction(t *testing.T) {
	p := economyFixture(t)
	rng := func(n int) (int, error) {
		if n != 1000 {
			t.Fatal(n)
		}
		return 965, nil
	}
	out, e := economyApply(nil, &p, "jcraft", economyRequest{Spec: "r.basic-swordsman"}, rng)
	if e != nil || out["key"] != "r.basic-swordsman.4" || p.Save.Kafra != 2000 || p.Ledger.Kafra != 2000 {
		t.Fatal(out, p.Save.Kafra, p.Ledger.Kafra, e)
	}
	i := 0
	if _, e = economyApply(nil, &p, "jset", economyRequest{UID: "ring", Hole: &i, Key: "r.basic-swordsman.4"}, nil); !errors.Is(e, errEconomyBad) {
		t.Fatal(e)
	}
	if _, e = economyApply(nil, &p, "jset", economyRequest{UID: "ring", Hole: &i, Key: "g.str.0"}, nil); e != nil {
		t.Fatal(e)
	}
	if _, e = economyApply(nil, &p, "junset", economyRequest{UID: "ring", Hole: &i}, nil); e != nil {
		t.Fatal(e)
	}
	_, item, _, e := economyFindGear(p.Save, "ring")
	if e != nil || len(item.Jewels) != 1 || item.Jewels[0] != nil {
		t.Fatal(item, e)
	}
	counts, e := economyCounts(p.Save.stash, "jewels")
	if e != nil || counts["g.str.0"] != 1 {
		t.Fatal(counts, e)
	}
	out, e = economyApply(nil, &p, "jbreak", economyRequest{Jewels: [][]json.RawMessage{{json.RawMessage(`"r.basic-swordsman.4"`), json.RawMessage("1")}}}, nil)
	if e != nil || out["dust"] != int64(160) {
		t.Fatal(out, e)
	}
}
func TestEconomyFestivalRewardsAndIncense(t *testing.T) {
	p := economyFixture(t)
	zeros := func(int) (int, error) { return 0, nil }
	last := func(n int) (int, error) { return n - 1, nil }
	i := 0
	req := economyRequest{Ball: &i, Char: "alice"}
	out, e := economyApply(nil, &p, "gacha", req, zeros)
	if e != nil || p.Save.Cards[4210] != 1 || p.Ledger.Cards[4210] != 0 {
		t.Fatal(out, e)
	}
	if !reflect.DeepEqual(out["balls"], []int64{1, 0, 0}) {
		t.Fatal(out)
	}
	owned := `{"owned":[31798],"worn":{}}`
	if e = economyStoreJSON(p.Save.doc, "cosmetics.v1", owned); e != nil {
		t.Fatal(e)
	}
	out, e = economyApply(nil, &p, "gacha", req, last)
	if e != nil || !reflect.DeepEqual(out["frags"], []int64{20, 0, 0}) {
		t.Fatal(out, e)
	}
	out, e = economyApply(nil, &p, "incense", economyRequest{Ball: &i}, nil)
	if e != nil || out["incense"] != int64(1) || !reflect.DeepEqual(out["frags"], []int64{0, 0, 0}) {
		t.Fatal(out, e)
	}
	if _, e = economyApply(nil, &p, "gacha", req, last); !errors.Is(e, errTradeMissing) {
		t.Fatal(e)
	}
}
func TestEconomyRefineUsesCorrectOreAndDestroysGear(t *testing.T) {
	p := economyFixture(t)
	p.Save.Gear = []json.RawMessage{json.RawMessage(`{"uid":"test","itemId":2302,"refine":7,"cards":[4001]}`)}
	p.Save.doc["characters.v1"], _ = json.Marshal(`[{"id":"alice","job":"swordsman","equipped":{"armor":"test"}}]`)
	p.Save.Worn["test"] = true
	p.Save.stash["materials"] = json.RawMessage(`{"985":2,"984":1}`)
	last := func(n int) (int, error) { return n - 1, nil }
	out, e := economyApply(nil, &p, "refine", economyRequest{UID: "test"}, last)
	if e != nil || out["ok"] != false || len(p.Save.Gear) != 0 || p.Save.Cards[4001] != 0 || p.Save.Worn["test"] {
		t.Fatal(out, p, e)
	}
	counts, e := economyCounts(p.Save.stash, "materials")
	if e != nil || counts["985"] != 1 || counts["984"] != 1 {
		t.Fatal(counts, e)
	}
}
