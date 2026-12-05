package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func progressionFixture() map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	_ = economyStoreJSON(out, "characters.v1", `[{"id":"xp-char","job":"swordsman","level":1,"levelRules":5,"jobLevel":1,"exp":0,"jobExp":0,"pet":"poring","record":{"runs":1,"totalKills":18}}]`)
	_ = economyStoreJSON(out, "pets.v1", `{"pets":{"poring":{"intimacy":990,"at":100},"lunatic":{"intimacy":250}}}`)
	_ = economyStoreJSON(out, "account.v1", `{"kafra":0,"cards":{},"inventory":[]}`)
	return out
}

func TestProgressionOriginalCurves(t *testing.T) {
	for _, v := range []struct {
		level     int
		base, job float64
	}{{1, 32, 10}, {2, 137, 10}, {3, 331, 23}, {10, 5901, 321}, {25, 101764, 3233}, {49, 1982981, 26643}, {50, 2209277, 28637}, {98, 218365296, 506227}} {
		if progressionBaseNeed(v.level) != v.base || progressionJobNeed(v.level) != v.job {
			t.Fatalf("level %d: got %.0f / %.0f; want %.0f / %.0f", v.level, progressionBaseNeed(v.level), progressionJobNeed(v.level), v.base, v.job)
		}
	}
	if l, e := progressionLevelXP(98, progressionBaseNeed(98)-1, 300, progressionBaseNeed, 99); l != 99 || e != 0 {
		t.Fatal(l, e)
	}
	if j, e := progressionLevelXP(49, 0, 1_000_000, progressionJobNeed, progressionJobMax("ninja")); j != 50 || e != 0 {
		t.Fatal(j, e)
	}
	if !progressionValidStats(json.RawMessage(`{"str":20}`), 1) || progressionValidStats(json.RawMessage(`{"str":21}`), 1) {
		t.Fatalf("level-one stat point limit: %d", progressionStatBudget(1))
	}
}

func TestProgressionSettlementAndFrozenPet(t *testing.T) {
	doc := progressionFixture()
	start, e := progressionSnapshot(doc, "xp-char")
	if e != nil {
		t.Fatal(e)
	}
	_, raw, _, e := progressionFindCharacter(doc, "xp-char")
	if e != nil {
		t.Fatal(e)
	}
	// The replay result still credits the pet that actually joined the run.
	_ = economyStoreJSON(raw, "pet", "lunatic")
	_ = progressionStoreCloudObject(doc, "characters.v1", []map[string]json.RawMessage{raw})
	p := progressionEvidence{BaseXP: 169.49, JobXP: 22.51, Seconds: 58, RunLevel: 9, TotalKills: 38, Kills: map[string]int{"poring": 37, "mastering": 1}, MVPs: []string{"mastering"}, Won: true}
	out, e := progressionApplyVerified(doc, "xp-char", "prontera", start, p)
	if e != nil || out["newLevel"] != 3 || out["exp"] != 169 || out["newJobLevel"] != 3 || out["jobExp"] != 23 || out["statPoints"] != 6 {
		t.Fatalf("settlement %+v, %v", out, e)
	}
	_, after, c, e := progressionFindCharacter(doc, "xp-char")
	if e != nil || c.Exp != 0 || c.JobExp != 3 || c.Pet != "lunatic" || string(after["stagesCleared"]) != `["prontera"]` {
		t.Fatalf("character %+v, %v", c, e)
	}
	bag, _ := progressionDecodeCloudObject(doc, "pets.v1")
	pets, _ := progressionNestedMap(bag, "pets")
	poring, _ := progressionNestedMap(pets, "poring")
	if string(poring["intimacy"]) != "1000" {
		t.Fatalf("pet %s", pets)
	}
	if _, e = progressionApplyVerified(doc, "xp-char", "prontera", start, p); !errors.Is(e, errProgressionStale) {
		t.Fatalf("stale replay %v", e)
	}
}

func TestProgressionCloudGuardLeavesUnmanagedImportsAlone(t *testing.T) {
	old := progressionFixture()
	submitted := progressionFixture()
	_ = economyStoreJSON(submitted, "characters.v1", `[{"id":"xp-char","job":"ninja","level":99,"jobLevel":50,"exp":900000,"stats":{"str":99},"name":"Renamed","pet":"lunatic"}]`)
	_ = economyStoreJSON(submitted, "pets.v1", `{"pets":{"poring":{"intimacy":1000},"dark_snake_lord":{"intimacy":1000}}}`)
	if changed, e := progressionProtectCloud(old, submitted, nil, false); e != nil || changed {
		t.Fatalf("unmanaged scope %v %v", changed, e)
	}
	changed, e := progressionProtectCloud(old, submitted, map[string]bool{"xp-char": true}, true)
	_, raw, c, e2 := progressionFindCharacter(submitted, "xp-char")
	if !changed || e != nil || e2 != nil || c.Level != 1 || c.JobLevel != 1 || c.Exp != 0 || c.Job != "swordsman" || string(raw["name"]) != `"Renamed"` || c.Pet != "lunatic" || len(raw["stats"]) != 0 || string(submitted["pets.v1"]) != string(old["pets.v1"]) {
		t.Fatalf("guard %+v %+v %v %v", raw, c, e, e2)
	}
}

func TestMariaDBProgressionKeepsOtherAccountAndRollsBack(t *testing.T) {
	db := testDB(t)
	a, _ := testAccount(t, db, 4, 0)
	b, _ := testAccount(t, db, 4, 0)
	doc := progressionFixture()
	initial, _ := json.Marshal(doc)
	for _, id := range []uint64{a, b} {
		testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", initial, id)
	}
	start, e := progressionSnapshot(doc, "xp-char")
	if e != nil {
		t.Fatal(e)
	}
	finish := func(commit bool) {
		t.Helper()
		tx, e := db.BeginTx(context.Background(), nil)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback()
		p, e := tradeLoadPlayer(tx, a, true)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = progressionApplyVerified(p.Save.doc, "xp-char", "prontera", start, progressionEvidence{BaseXP: 40, Seconds: 5, RunLevel: 3, TotalKills: 1, Kills: map[string]int{"poring": 1}}); e != nil {
			t.Fatal(e)
		}
		if _, e = updateTradeSave(tx, a, p.Save); e != nil {
			t.Fatal(e)
		}
		if commit {
			if e = tx.Commit(); e != nil {
				t.Fatal(e)
			}
		}
	}
	finish(false)
	for _, id := range []uint64{a, b} {
		var raw []byte
		var rev int
		if e = db.QueryRow(selectSave, id).Scan(&rev, &raw); e != nil || rev != 0 || string(raw) != string(initial) {
			t.Fatalf("rollback %d: %d %v", id, rev, e)
		}
	}
	finish(true)
	for _, id := range []uint64{a, b} {
		var raw []byte
		var rev int
		if e = db.QueryRow(selectSave, id).Scan(&rev, &raw); e != nil {
			t.Fatal(e)
		}
		var data map[string]json.RawMessage
		_ = json.Unmarshal(raw, &data)
		_, _, actual, e := progressionFindCharacter(data, "xp-char")
		if e != nil {
			t.Fatal(e)
		}
		want := 1
		if id == a {
			want = 2
		}
		if actual.Level != want || rev != want-1 {
			t.Fatalf("account %d: level %d rev %d", id, actual.Level, rev)
		}
	}
}
