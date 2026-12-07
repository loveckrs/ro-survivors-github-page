package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func storyPromotionFixture(t *testing.T, text string) map[string]json.RawMessage {
	t.Helper()
	doc := make(map[string]json.RawMessage)
	if e := economyStoreJSON(doc, "characters.v1", text); e != nil {
		t.Fatal(e)
	}
	return doc
}
func TestStoryPromotesAllLegacyJobsWithoutLosingTalents(t *testing.T) {
	if len(economyJobBases) != 14 {
		t.Fatal("second-job catalog changed")
	}
	for second, base := range economyJobBases {
		t.Run(second, func(t *testing.T) {
			doc := storyPromotionFixture(t, fmt.Sprintf(`[{"id":"hero","job":%q,"promotion":%q,"level":46,"jobLevel":50,"jobExp":19,"levelRules":5,"talents":{"old":13},"equipped":{"weapon":"same"},"spec":1}]`, base, second))
			changed, err := storyMigrateLegacy(doc)
			_, raw, c, e := progressionFindCharacter(doc, "hero")
			if !changed || err != nil || e != nil || c.Job != second || c.JobLevel != 1 || c.JobExp != 0 || c.BaseJobLevel != 50 || c.Level != 46 ||
				len(raw["promotion"]) != 0 || len(raw["spec"]) != 0 || string(raw["talents"]) != `{"old":13}` || string(raw["equipped"]) != `{"weapon":"same"}` {
				t.Fatalf("migration %+v %s %v %v %v", c, raw, changed, err, e)
			}
			if c, e := storyMigrateLegacy(doc); c || e != nil {
				t.Fatal("migration not idempotent", c, e)
			}
		})
	}
}
func TestStoryPromotionTransition(t *testing.T) {
	for _, test := range []struct {
		label, from, to, run, priorMVPs, clears string
		lv                                      int
		authorize, want                         bool
	}{
		{"normal", "archer", "hunter", "castle-key", `["moonlight"]`, `["prt_castle"]`, 50, true, true},
		{"skip", "archer", "bard", "skip-key", `[]`, `["prt_castle"]`, 12, true, true},
		{"wrong-base", "swordsman", "hunter", "castle-key", `["moonlight"]`, `["prt_castle"]`, 50, true, false},
		{"no-stage-clear", "archer", "hunter", "castle-key", `["moonlight"]`, `[]`, 50, true, false},
		{"low-job", "archer", "hunter", "castle-key", `["moonlight"]`, `["prt_castle"]`, 49, true, false},
		{"no-moonlight", "archer", "hunter", "castle-key", `[]`, `["prt_castle"]`, 50, true, false},
		{"wrong-proof", "archer", "hunter", "castle-key", `["moonlight"]`, `["prt_castle"]`, 50, false, false},
		{"no-proof", "archer", "hunter", "", `["moonlight"]`, `["prt_castle"]`, 50, true, false},
	} {
		t.Run(test.label, func(t *testing.T) {
			old := storyPromotionFixture(t, fmt.Sprintf(`[{"id":"hero","job":%q,"jobLevel":%d,"mvpsDefeated":%s}]`, test.from, test.lv, test.priorMVPs))
			next := storyPromotionFixture(t, fmt.Sprintf(`[{"id":"hero","job":%q,"jobLevel":50,"jobExp":120,"baseJobLevel":50,"stagesCleared":%s,"talents":{"archer.0.legacy":10}}]`, test.to, test.clears))
			changed, e := storyValidateTransitions(old, next, test.run, func(id string, skip bool) (bool, error) { return id == "hero" && test.authorize, nil })
			if !test.want {
				if changed || !errors.Is(e, errTradeMissing) {
					t.Fatalf("unexpected acceptance: %v %v", changed, e)
				}
				return
			}
			_, raw, c, e2 := progressionFindCharacter(next, "hero")
			if !changed || e != nil || e2 != nil || c.Job != test.to || c.JobLevel != 1 || c.JobExp != 0 || c.BaseJobLevel != test.lv || string(raw["talents"]) != `{"archer.0.legacy":10}` {
				t.Fatalf("canonical new promotion %+v %s %v %v", c, raw, e, e2)
			}
		})
	}
}
func TestStoryOldTabCannotUndoPromotion(t *testing.T) {
	old := storyPromotionFixture(t, `[{"id":"hero","job":"hunter","jobLevel":17,"jobExp":23,"baseJobLevel":36,"spec":2,"talents":{"old":14,"new":5}}]`)
	next := storyPromotionFixture(t, `[{"id":"hero","job":"archer","jobLevel":50,"talents":{"old":3}}]`)
	if changed, e := storyValidateTransitions(old, next, "", nil); !changed || e != nil {
		t.Fatal(changed, e)
	}
	_, raw, c, e := progressionFindCharacter(next, "hero")
	if e != nil || c.Job != "hunter" || c.BaseJobLevel != 36 || c.JobLevel != 17 || c.JobExp != 23 || string(raw["spec"]) != "2" || string(raw["talents"]) != `{"old":14,"new":5}` {
		t.Fatalf("stale overwrite %v %+v %s", e, c, raw)
	}
	forged := storyPromotionFixture(t, `[{"id":"hero","job":"bard","jobLevel":1}]`)
	if _, e = storyValidateTransitions(old, forged, "skip-run", nil); !errors.Is(e, errTradeMissing) {
		t.Fatal(e)
	}
	forged = storyPromotionFixture(t, `[{"id":"new","job":"hunter","jobLevel":50}]`)
	if _, e = storyValidateTransitions(old, forged, "skip-run", nil); !errors.Is(e, errTradeMissing) {
		t.Fatal(e)
	}
}
func TestStorySecondJobEarnsVerifiedXPAndLegacyReplaySurvives(t *testing.T) {
	doc := storyPromotionFixture(t, `[{"id":"hero","job":"archer","promotion":"hunter","level":1,"levelRules":5,"jobLevel":50}]`)
	p := progressionEvidence{BaseXP: 169.49, JobXP: 22.51, Seconds: 58, RunLevel: 9, TotalKills: 38, Kills: map[string]int{"poring": 37, "mastering": 1}, MVPs: []string{"mastering"}, Won: true}
	old, e := progressionSnapshot(doc, "hero")
	if e != nil {
		t.Fatal(e)
	}
	if c, e := storyMigrateLegacy(doc); !c || e != nil {
		t.Fatal(c, e)
	}
	if out, e := progressionApplyVerified(doc, "hero", "prontera", old, p); e != nil || out["newJobLevel"] != 1 || out["jobExp"] != 0 {
		t.Fatal(out, e)
	}
	now, e := progressionSnapshot(doc, "hero")
	if e != nil {
		t.Fatal(e)
	}
	if out, e := progressionApplyVerified(doc, "hero", "prontera", now, p); e != nil || out["newJobLevel"] != 3 || out["jobExp"] != 23 {
		t.Fatal(out, e)
	}
}

func TestStoryCanonicalTowerAndStorySkip(t *testing.T) {
	if n := towerUnlocked(towerCharacter{Job: "hunter", MVPs: []string{"mastering"}}); n != 10 {
		t.Fatal(n)
	}
	d := storyPromotionFixture(t, `[{"id":"new","job":"archer"},{"id":"promoted","job":"hunter","jobLevel":19,"baseJobLevel":50,"level":40,"mvpsDefeated":["mastering"],"equipped":{}}]`)
	raw, _ := json.Marshal(d)
	if !authorizeStorySkip(raw, "new", storyPromotionStage) || authorizeStorySkip(raw, "promoted", storyPromotionStage) {
		t.Fatal("canonical skip gate")
	}
	rec := emptyEndlessRecord()
	legacyPromotion := "hunter"
	rec.VerifiedSet = true
	rec.Verified = endlessVerified{Level: 40, JobLevel: 50, MVPs: []string{"mastering"}, Promotion: &legacyPromotion}
	save, e := decodeTradeSave(d)
	if e != nil {
		t.Fatal(e)
	}
	snap, c, e := towerSnapshot(d, save, "promoted", rec)
	var check struct {
		Job, Promotion string
		JobLevel       int
	}
	if e != nil || towerUnlocked(c) != 10 || json.Unmarshal(snap, &check) != nil || check.Job != "hunter" || check.Promotion != "" || check.JobLevel != 19 {
		t.Fatalf("canonical tower snapshot %s %v", snap, e)
	}
}

func TestMariaDBStoryPromotionUsesExistingRunAndSave(t *testing.T) {
	db := testDB(t)
	owner, _ := testAccount(t, db, 0, 0)
	doc := storyPromotionFixture(t, `[{"id":"hero","job":"archer","promotion":"hunter","level":30,"jobLevel":50},{"id":"alt","job":"archer","jobLevel":20}]`)
	raw, _ := json.Marshal(doc)
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", raw, owner)
	rev, got, _, e := tradeReadSave(context.Background(), db, owner, true)
	if e != nil || rev < 1 || json.Unmarshal(got, &doc) != nil {
		t.Fatal(rev, e)
	}
	_, _, hero, e := progressionFindCharacter(doc, "hero")
	if e != nil || hero.Job != "hunter" || hero.JobLevel != 1 || hero.BaseJobLevel != 50 {
		t.Fatal(hero, e)
	}
	key := storySkipRunKey("alt", storyPromotionStage)
	testExec(t, db, "INSERT INTO game_runs(account_id,run_key,stage,char_id) VALUES(?,?,?,?)", owner, key, storyPromotionStage, "alt")
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	out := storyPromotionFixture(t, `[{"id":"alt","job":"bard","jobLevel":1,"stagesCleared":["prt_castle"]}]`)
	if change, e := storyValidateTransitions(doc, out, key, storyAuthorizePromotion(context.Background(), tx, owner, key)); !change || e != nil {
		t.Fatal(change, e)
	}
	_, _, alt, e := progressionFindCharacter(out, "alt")
	if e != nil || alt.Job != "bard" || alt.BaseJobLevel != 20 {
		t.Fatal(alt, e)
	}
	if yes, e := storyAuthorizePromotion(context.Background(), tx, owner, key)("hero", true); yes || e != nil {
		t.Fatal(yes, e)
	}
}

func TestStoryTalentBudgets(t *testing.T) {
	for _, test := range []struct {
		talents string
		spec    int
		want    bool
	}{
		{`{"archer.0.arrow":12,"hunter.1.trap":4}`, 1, true},
		{`{"archer.0.arrow":13,"hunter.1.trap":4}`, 1, false},
		{`{"archer.0.arrow":12,"hunter.1.trap":5}`, 1, false},
		{`{"hunter.1.trap":1,"hunter.2.arrow":1}`, 1, false},
		{`{"hunter.1.trap":1}`, 0, false},
		{`{"bard.1.song":1}`, 1, false},
	} {
		raw := map[string]json.RawMessage{"talents": json.RawMessage(test.talents)}
		_ = economyStoreJSON(raw, "spec", test.spec)
		if got := storyTalentsValid(raw, "hunter", 4, 12); got != test.want {
			t.Fatalf("talents %v got %v", test, got)
		}
	}
}
