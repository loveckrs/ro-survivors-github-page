package main

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func fixtureRewardRNG(draws ...float64) rewardRNG {
	at := 0
	return func() (float64, error) {
		if at >= len(draws) {
			return 0, errTradeMissing
		}
		x := draws[at]
		at++
		return x, nil
	}
}

func TestRewardAffixesMatchOriginalBrowser(t *testing.T) {
	var fixtures struct {
		Affix struct {
			Examples []struct {
				Quality, Tier, Item int
				Job                 string
				Draws               []float64
				Affixes             []rewardAffix
			}
		}
	}
	if err := json.Unmarshal(rewardRulesJSON, &fixtures); err != nil {
		t.Fatal(err)
	}
	if len(fixtures.Affix.Examples) < 8 {
		t.Fatal("no captured WJ fixtures")
	}
	for i, v := range fixtures.Affix.Examples {
		got, err := rewardAffixes(v.Quality, v.Tier, v.Item, v.Job, fixtureRewardRNG(v.Draws...))
		if err != nil || !reflect.DeepEqual(got, v.Affixes) {
			t.Fatalf("WJ fixture %d: got %+v %v want %+v", i, got, err, v.Affixes)
		}
	}
}

func TestRewardEggEligibilityAndPartyScale(t *testing.T) {
	prontera := soloDropData.Stages["prontera"]
	cfg := soloDropRun{Speed: 1, Mult: 1}
	kills := map[string]int{"poring": 1, "mastering": 1}
	for _, tt := range []struct {
		cfg  soloDropRun
		draw float64
		want []int
	}{
		{cfg, .000999, []int{9001}}, {cfg, .001001, []int{}},
		{soloDropRun{Speed: 2, Mult: 1}, .00075, []int{}},
		{soloDropRun{Speed: 1, Mult: 1, Party: true}, 0, []int{}},
		{soloDropRun{Speed: 1, Mult: 1, Party: true, EggObservations: map[string]map[int]int{"poring": {2: 1}}}, .00075, []int{}},
		{soloDropRun{Speed: 1, Mult: 1, Party: true, EggObservations: map[string]map[int]int{"poring": {1: 1}}}, .00075, []int{9001}},
	} {
		got, err := rewardEggs(prontera, tt.cfg, 720, kills, fixtureRewardRNG(tt.draw))
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Fatalf("%+v -> %v %v", tt, got, err)
		}
	}
	for _, tt := range []struct {
		stage        string
		secs, expect int
	}{
		{"goblin_camp", 181, 9046}, {"goblin_camp", 179, 0}, {"payon_cave", 840, 9112}, {"louyang", 1000, 0},
	} {
		k := map[string]int{"goblin_leader": 1, "moonlight": 1, "hyegun": 1, "dark_snake_lord": 1}
		got, err := rewardEggs(soloDropData.Stages[tt.stage], cfg, float64(tt.secs), k, fixtureRewardRNG(.009))
		if err != nil || tt.expect != 0 && (len(got) != 1 || got[0] != tt.expect) || tt.expect == 0 && len(got) != 0 {
			t.Fatalf("%+v -> %v %v", tt, got, err)
		}
	}
}

func TestRewardGroupEggWitness(t *testing.T) {
	now := time.Now()
	proof := groupDropWitness{started: now.Add(-time.Second)}
	proof.observe(now, json.RawMessage(`{"n":[[1,"poring",0],[2,"poring",1],[3,"poring"]],"d":[1,2,3,1]}`), 3)
	if proof.kills["poring"] != 3 || proof.eggCounts["poring"][3] != 1 || proof.eggCounts["poring"][1] != 1 {
		t.Fatalf("wrong proof: %+v %+v", proof.kills, proof.eggCounts)
	}
	raw, _ := json.Marshal(groupRewardObservation{Kills: proof.kills, EggCounts: proof.eggCounts})
	next, err := readGroupRewardObservation(raw)
	if err != nil || next.EggCounts["poring"][1] != 1 || next.Kills["poring"] != 3 {
		t.Fatal(next, err)
	}
	old, err := readGroupRewardObservation([]byte(`{"poring":7}`))
	if err != nil || old.Kills["poring"] != 7 || old.EggCounts != nil {
		t.Fatal(old, err)
	}
}

func TestMariaDBRewardReceiptPersistsEggOnce(t *testing.T) {
	db := testDB(t)
	id, _ := testAccount(t, db, 4, 0)
	award := func(g opGrant) (uint64, opGrant) {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		r, _, out, err := opClaim(tx, id, "egg-fixture", g, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return r, out
	}
	g := emptyGrant()
	g.Eggs = []int{9001, 9001}
	rev, a := award(g)
	rev2, b := award(emptyGrant())
	if rev != rev2 || len(a.Eggs) != 2 || !reflect.DeepEqual(a.Eggs, b.Eggs) {
		t.Fatal(rev, rev2, a, b)
	}
	_, save, _ := testGet(t, db, id)
	var doc struct {
		Pets map[string]struct {
			Intimacy int
			At       int64
		}
	}
	var encoded string
	if json.Unmarshal(save.doc["pets.v1"], &encoded) != nil || json.Unmarshal([]byte(encoded), &doc) != nil || len(doc.Pets) != 1 || doc.Pets["poring"].Intimacy != 250 || doc.Pets["poring"].At == 0 {
		t.Fatal("no pet stored", encoded)
	}
	current := save.doc["pets.v1"]
	if err := rewardApplyEggs(save.doc, []int{9001}, time.Now().Add(time.Hour)); err != nil || !reflect.DeepEqual(current, save.doc["pets.v1"]) {
		t.Fatalf("duplicate egg changed existing pet %s %v", save.doc["pets.v1"], err)
	}
}
