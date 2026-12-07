package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
		{cfg, .0000999, []int{9001}}, {cfg, .0001001, []int{}},
		{soloDropRun{Speed: 2, Mult: 1}, .000075, []int{}},
		{soloDropRun{Speed: 1, Mult: 1, Party: true}, 0, []int{}},
		{soloDropRun{Speed: 1, Mult: 1, Party: true, EggObservations: map[string]map[int]int{"poring": {2: 1}}}, .000075, []int{}},
		{soloDropRun{Speed: 1, Mult: 1, Party: true, EggObservations: map[string]map[int]int{"poring": {1: 1}}}, .000075, []int{9001}},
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
		got, err := rewardEggs(soloDropData.Stages[tt.stage], cfg, float64(tt.secs), k, fixtureRewardRNG(.0009))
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

func TestRewardEggOwnedNeverDraws(t *testing.T) {
	got, err := rewardEggs(soloDropData.Stages["prontera"], soloDropRun{Mult: 1, Speed: 1, SkipEgg: map[string]bool{"poring": true}}, 120, map[string]int{"poring": 1}, fixtureRewardRNG())
	if err != nil || len(got) != 0 {
		t.Fatalf("owned pet rolled: %v %v", got, err)
	}
	if rewardRules.Eggs["dark_snake_lord"] != 0 || rewardPetForEgg[9148] != "" {
		t.Fatal("hidden pet cannot be rolled or hatched by ordinary egg path")
	}
}

func TestMariaDBRewardEggPartyOwnership(t *testing.T) {
	db := testDB(t)
	owner, ownerSession := testAccount(t, db, 4, 0)
	newcomer, newcomerSession := testAccount(t, db, 4, 0)
	key, err := opRandomUID()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM op_groups WHERE group_key=?", key)
		db.Exec("DELETE FROM op_group_drop_runs WHERE group_key=?", key)
	})
	grant := func(id uint64, token string) opGrant {
		t.Helper()
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		g := emptyGrant()
		g.Eggs = []int{9001}
		_, _, awarded, err := opClaim(tx, id, token, g, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return awarded
	}
	if len(grant(owner, "first-egg").Eggs) != 1 || len(grant(owner, "second-egg").Eggs) != 0 {
		t.Fatal("different receipt re-awarded a pet already owned")
	}
	testExec(t, db, "INSERT INTO op_groups(group_key,deadline) VALUES(?,UTC_TIMESTAMP()+INTERVAL 60 SECOND)", key)
	for i, id := range []uint64{owner, newcomer} {
		testExec(t, db, `INSERT INTO op_group_members(group_key,account_id,member_index,member_name,done,picks) VALUES(?,?,?,'fixture',1,'{}')`, key, id, i)
		testExec(t, db, `INSERT INTO op_runs(account_id,run_key,group_key,stage,finished,progress) VALUES(?, 'pets-run',?,'prontera',1,'{"kills":{"poring":1},"secs":120}')`, id, key)
		testExec(t, db, `INSERT INTO op_group_drop_members(group_key,account_id,run_key) VALUES(?,?,'pets-run')`, key, id)
	}
	// The fixture guarantees a successful 0.1% roll by scaling to 100%.
	// No such multiplier is accepted from players by the production route.
	testExec(t, db, `INSERT INTO op_group_drop_runs(group_key,stage,seed,mult,easy,terminal_account,terminal_elapsed,observed_kills)
        VALUES(?,'prontera',1,1000,0,?,120,'{"kills":{"poring":1},"eggCounts":{"poring":{"1":1}}}')`, key, owner)
	mux := http.NewServeMux()
	opRoutes(mux, db, newRunHub(db))
	post := func(session, op string, payload map[string]any, result any) {
		t.Helper()
		if payload == nil {
			payload = map[string]any{}
		}
		payload["op"], payload["gk"] = op, key
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest("POST", "/api/op", bytes.NewReader(raw))
		req.Header.Set("x-session", session)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", op, w.Code, w.Body.String())
		}
		if result != nil && json.Unmarshal(w.Body.Bytes(), result) != nil {
			t.Fatal(w.Body.String())
		}
	}
	var out struct {
		View    testedGroupView
		Granted opGrant
	}
	post(ownerSession, "gview", nil, &out)
	if len(out.View.Drops) != 1 || out.View.Drops[0].Kind != "egg" {
		t.Fatalf("expected one egg: %+v", out)
	}
	post(ownerSession, "gpick", map[string]any{"picks": map[string]string{"0": "need"}}, nil)
	post(newcomerSession, "gpick", map[string]any{"picks": map[string]string{"0": "greed"}}, &out)
	if len(out.View.Result) != 1 || out.View.Result[0].Win != 1 {
		t.Fatalf("owner took newcomer egg: %+v", out.View)
	}
	post(newcomerSession, "gclaim", nil, &out)
	if len(out.Granted.Eggs) != 1 {
		t.Fatalf("newcomer egg was not granted: %+v", out)
	}
	// Recompute candidates as if a fresh ballot: now all members own it.
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	items, err := groupVerifyReportedDrops(tx, key)
	if err != nil || len(items) != 0 {
		t.Fatalf("everyone owns pet but still rolled: %+v %v", items, err)
	}
}
