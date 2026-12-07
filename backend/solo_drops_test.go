package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestSoloBundleRolls(t *testing.T) {
	tests := []struct {
		seed       uint32
		id         string
		kill, kind int
		want       uint32
	}{
		{7, "poring", 1, 0, 3285843713},
		{853, "mastering", 2, 1, 2200224052},
		{2147483647, "eclipse", 1, 3, 3433293184},
	}
	for _, v := range tests {
		if got := uint32(soloRoll(v.seed, v.id, v.kill, v.kind) * 4294967296); got != v.want {
			t.Fatalf("%+v got %d", v, got)
		}
	}
	cap := soloMakeCap(soloDropData.Stages["prontera"])
	if cap.Boss["eclipse"] != 1 || cap.Boss["mastering"] < 1 {
		t.Fatal(cap)
	}
	if soloBossKillsByTime(soloDropData.Stages["prontera"], "eclipse", 149) != 0 || soloMobsByTime(soloDropData.Stages["prontera"], "spore", 600) != 0 {
		t.Fatal("invalid stage candidates")
	}
}
func soloWinningSeed(t *testing.T) uint32 {
	t.Helper()
	e := soloDropData.Enemies["eclipse"]
	for s := uint32(1); s < 1000000; s++ {
		if _, ok := soloEquipmentRoll(soloDropRun{Seed: s, Mult: 1, Speed: 1}, "eclipse", e, 1); ok && soloRoll(s, "eclipse", 1, 1) < .001 {
			return s
		}
	}
	t.Fatal("fixture seed not found")
	return 0
}
func TestSoloDropsCheckStageTimeAndDuplicateIndices(t *testing.T) {
	cfg := soloDropRun{Seed: soloWinningSeed(t), Mult: 1, Speed: 1}
	stage := soloDropData.Stages["prontera"]
	raw := opRequest{Secs: 160, Kills: json.RawMessage(`{"eclipse":2,"ghostring":1}`), DR: json.RawMessage(`{"eclipse":[[1,1,2],[1,1,2],[0,0,0]],"ghostring":[[1],[1],[0]]}`)}
	if _, e := soloDropGrant(stage, cfg, 100, raw); e == nil {
		t.Fatal("unelapsed run accepted")
	}
	g, e := soloDropGrant(stage, cfg, 160, raw)
	if e != nil || g.Bound || len(g.Cards) != 1 || g.Cards[0] != 4266 || len(g.Gear) != 1 {
		t.Fatalf("%+v %v", g, e)
	}
	cfg.Easy = true
	g, e = soloDropGrant(stage, cfg, 160, raw)
	if e != nil || len(g.Cards) != 0 {
		t.Fatal("easy-mode boss dropped cards")
	}
}
func TestMariaDBSoloDropRegistrationAndSettlement(t *testing.T) {
	db := testDB(t)
	account, token := testAccount(t, db, 4, 0)
	runs := newRunHub(db)
	mux := http.NewServeMux()
	gameRoutes(mux, db, runs)
	opRoutes(mux, db, runs)
	const key = "solo-seeded-fixture"
	call := func(path, body string, want int) map[string]json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("x-session", token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", path, body, w.Code, w.Body.String())
		}
		out := map[string]json.RawMessage{}
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	body := fmt.Sprintf(`{"key":%q,"stage":"prontera","sl":true,"mult":1}`, key)
	a := call("/api/run", body, 200)
	b := call("/api/run", body, 200)
	if len(a["seed"]) == 0 || len(a["cap"]) == 0 || string(a["seed"]) != string(b["seed"]) {
		t.Fatal("missing or unstable seed")
	}
	testExec(t, db, "UPDATE op_solo_drop_runs SET seed=? WHERE account_id=? AND run_key=?", soloWinningSeed(t), account, key)
	testExec(t, db, "UPDATE op_runs SET started_at=CURRENT_TIMESTAMP()-INTERVAL 160 SECOND WHERE account_id=? AND run_key=?", account, key)
	loot := fmt.Sprintf(`{"op":"loot","key":%q,"secs":160,"kills":{"eclipse":1},"dr":{"eclipse":[[1],[1],[0]]}}`, key)
	ret := call("/api/op", loot, 200)
	same := call("/api/op", loot, 200)
	if string(same["again"]) != "true" || string(ret["rev"]) != string(same["rev"]) {
		t.Fatal("duplicate claim wrote another save")
	}
	var got opGrant
	var prior opGrant
	if json.Unmarshal(ret["granted"], &got) != nil || json.Unmarshal(same["granted"], &prior) != nil || len(got.Gear) != 1 || len(prior.Gear) != 1 || got.Gear[0]["uid"] != prior.Gear[0]["uid"] {
		t.Fatal("duplicate claim changed gear")
	}
	quality := int(got.Gear[0]["quality"].(float64))
	affixes := got.Gear[0]["affixes"].([]any)
	wantAffixes := len(rewardRules.Affix.Recipes[quality])
	if quality >= rewardRules.Affix.SkillQuality {
		wantAffixes++
	}
	if len(affixes) != wantAffixes || !reflect.DeepEqual(affixes, prior.Gear[0]["affixes"]) {
		t.Fatalf("affixes differ from original formula or rerolled on retry: %v %v", affixes, prior)
	}

	_, save, view := testGet(t, db, account)
	if save.Cards[4266] != 1 || len(view["uids"].([]string)) != 1 || view["cards"].(map[int]int64)[4266] != 1 {
		t.Fatalf("new solo drops missing from trade list: %v", view)
	}
	uid := got.Gear[0]["uid"].(string)
	cash := call("/api/op", fmt.Sprintf(`{"op":"sell","uids":[%q]}`, uid), 200)
	if string(cash["gained"]) == "0" {
		t.Fatal("gear sale did not credit the local balance")
	}
	_, save, view = testGet(t, db, account)
	if save.Kafra == 0 || view["kafra"] != save.Kafra || len(save.Gear) != 0 {
		t.Fatal("eligible loot sale failed to credit tradeable currency or remove gear")
	}
}

func TestSoloLateStageCatalogAndRelic(t *testing.T) {
	for id, want := range map[string][3]int{
		"geffen":        {3, 34, 540},
		"goblin_camp":   {3, 37, 540},
		"goblin_throne": {3, 40, 540},
		"louyang":       {2, 30, 1020},
	} {
		s := soloDropData.Stages[id]
		if [3]int{s.Tier, s.ItemLevel, s.RunLength} != want || len(s.Waves) == 0 || len(s.Bosses) == 0 {
			t.Fatalf("%s mismatched: %+v", id, s)
		}
	}
	stage := soloDropData.Stages["goblin_throne"]
	mob := soloDropData.Enemies["goblin_king_t"]
	if mob.Card != 300297 || mob.Rolls != 3 || soloMakeCap(stage).Boss["goblin_king_t"] != 3 {
		t.Fatalf("wrong Goblin Throne boss metadata: %+v", mob)
	}
	for _, id := range []string{"goblin_4_t", "goblin_5_t", "goblin_archer_t"} {
		if soloDropData.Enemies[id].Card == 0 {
			t.Fatalf("missing inherited card for %s", id)
		}
	}
	cfg := soloDropRun{Seed: 1, Mult: 1, Speed: 1}
	var expected soloGear
	for ; cfg.Seed < 10000; cfg.Seed++ {
		item, ok := soloEquipmentRoll(cfg, "goblin_king_t", mob, 1)
		if ok {
			expected = item
			break
		}
	}
	if expected.ID == 0 {
		t.Fatal("no seeded Tier 3 fixture")
	}
	a := opRequest{Secs: 35, Kills: json.RawMessage(`{"goblin_king_t":1}`), DR: json.RawMessage(`{"goblin_king_t":[[1,9],[],[0,0]]}`)}
	g, err := soloDropGrant(stage, cfg, 35, a)
	if err != nil || len(g.Gear) != 1 || g.Gear[0]["quality"] == 5 || g.Gear[0]["tier"] != 3 || g.Gear[0]["ilvl"] != 40 || g.Gear[0]["itemId"] != expected.ID {
		t.Fatalf("invalid throne reward: %+v, %v", g, err)
	}
}

func TestSoloFestivalBossMaterialsAndRareGate(t *testing.T) {
	stage := soloDropData.Stages["louyang"]
	if stage.Rare == nil || stage.Rare.ID != "dark_snake_lord" || stage.Rare.T != 846 || soloMakeCap(stage).Boss[stage.Rare.ID] != 1 {
		t.Fatal("missing source rare encounter")
	}
	cfg := soloDropRun{Seed: 1, Mult: 1, Speed: 1}
	a := opRequest{Secs: 900, Kills: json.RawMessage(`{"dancing_dragon":6,"live_peach_tree":1,"wanderer":1,"wooden_golem":1,"rice_cake_boy":1,"spring_rabbit":1,"bacsojin":1,"dark_snake_lord":1}`)}
	g, err := soloDropGrant(stage, cfg, 900, a)
	if err != nil || g.Materials[25761] != 5 || g.Materials[25764] != 1 || g.Materials[25759] != 0 {
		t.Fatalf("festival rewards without rare grant: %+v, %v", g, err)
	}
	g, err = soloDropGrantWithRare(stage, cfg, 900, a, true)
	if err != nil || g.Materials[25761] != 5 || g.Materials[25764] != 1 || g.Materials[25759] != 1 {
		t.Fatalf("festival rewards with rare grant: %+v, %v", g, err)
	}
	a.Kills = json.RawMessage(`{"dancing_dragon":1,"rice_cake_boy":1,"dark_snake_lord":1}`)
	g, err = soloDropGrantWithRare(stage, cfg, 900, a, true)
	if err != nil || g.Materials[25761] != 1 || g.Materials[25764] != 0 || g.Materials[25759] != 0 {
		t.Fatalf("granted incomplete festival group or rare: %+v, %v", g, err)
	}
	a = opRequest{Secs: 845, Kills: json.RawMessage(`{"bacsojin":1,"dark_snake_lord":1}`)}
	g, err = soloDropGrantWithRare(stage, cfg, 845, a, true)
	if err != nil || g.Materials[25764] != 1 || g.Materials[25759] != 0 {
		t.Fatalf("before rare spawn: %+v, %v", g, err)
	}
	a = opRequest{Secs: 900, Kills: json.RawMessage(`{"bacsojin":1}`), DR: json.RawMessage(`{"bacsojin":[[],[1],[]]}`)}
	for ; cfg.Seed < 10000 && soloRoll(cfg.Seed, "bacsojin", 1, 1) >= .01; cfg.Seed++ {
	}
	g, err = soloDropGrant(stage, cfg, 900, a)
	if cfg.Seed >= 10000 || err != nil || len(g.Cards) != 0 {
		t.Fatalf("festival boss bypassed gacha card rule: %+v, %v", g, err)
	}
}

func TestSoloGroupedBossRequiresCompleteEncounter(t *testing.T) {
	stage := soloDropData.Stages["geffen"]
	cfg := soloDropRun{Seed: 1, Mult: 1, Speed: 1}
	mob := soloDropData.Enemies["kobold_mace"]
	if mob.Group != "kobold" || mob.Card != 95092 {
		t.Fatalf("missing metadata %+v", mob)
	}
	for ; cfg.Seed < 10000; cfg.Seed++ {
		if _, ok := soloEquipmentRoll(cfg, "kobold_mace", mob, 1); ok {
			break
		}
	}
	if cfg.Seed >= 10000 {
		t.Fatal("no seeded Kobold fixture")
	}
	a := opRequest{Secs: 400, Kills: json.RawMessage(`{"kobold_mace":1}`), DR: json.RawMessage(`{"kobold_mace":[[1],[],[0]]}`)}
	g, err := soloDropGrant(stage, cfg, 400, a)
	if err != nil || len(g.Gear) != 0 {
		t.Fatalf("incomplete group %+v, %v", g, err)
	}
	a.Kills = json.RawMessage(`{"kobold_mace":1,"kobold_axe":1,"kobold_hammer":1}`)
	g, err = soloDropGrant(stage, cfg, 400, a)
	if err != nil || len(g.Gear) != 1 {
		t.Fatalf("completed group %+v, %v", g, err)
	}
	a.DR = json.RawMessage(`{"kobold_mace":[[1],[],[0]],"kobold_axe":[[1],[],[0]]}`)
	if _, err = soloDropGrant(stage, cfg, 400, a); err == nil {
		t.Fatal("two clients' claims cannot both be the last mob")
	}
}

func TestMariaDBSoloFestivalMaterialsAreAtomic(t *testing.T) {
	db := testDB(t)
	id, token := testAccount(t, db, 4, 0)
	runs := newRunHub(db)
	mux := http.NewServeMux()
	gameRoutes(mux, db, runs)
	opRoutes(mux, db, runs)
	const key = "festival-seeded-fixture"
	call := func(path, body string) map[string]json.RawMessage {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Header.Set("x-session", token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var out map[string]json.RawMessage
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatalf("%s failed: %d %s", path, w.Code, w.Body)
		}
		return out
	}
	call("/api/run", `{"key":"festival-seeded-fixture","stage":"louyang","sl":true,"mult":1}`)
	testExec(t, db, "UPDATE op_runs SET started_at=CURRENT_TIMESTAMP()-INTERVAL 930 SECOND WHERE account_id=? AND run_key=?", id, key)
	testExec(t, db, "UPDATE op_rare_rolls SET rare=1 WHERE account_id=? AND run_key=?", id, key)
	body := `{"op":"loot","key":"festival-seeded-fixture","secs":900,"kills":{"dancing_dragon":1,"rice_cake_boy":1,"spring_rabbit":1,"bacsojin":1,"dark_snake_lord":1}}`
	first, again := call("/api/op", body), call("/api/op", body)
	if string(first["rev"]) != string(again["rev"]) || string(again["again"]) != "true" {
		t.Fatal("repeat credited rewards")
	}
	_, save, _ := testGet(t, db, id)
	var mats map[string]int
	if json.Unmarshal(save.stash["materials"], &mats) != nil || mats["25761"] != 2 || mats["25764"] != 1 || mats["25759"] != 1 {
		t.Fatalf("invalid festival balance %v", mats)
	}
	view := call("/api/op", `{"op":"gacha"}`)
	var g struct{ Balls []int }
	if json.Unmarshal(view["gacha"], &g) != nil || len(g.Balls) != 3 || g.Balls[0] != 2 || g.Balls[1] != 1 || g.Balls[2] != 1 {
		t.Fatalf("gacha cannot read balance: %s", view["gacha"])
	}
}

func TestMariaDBSoloFestivalIncenseActivation(t *testing.T) {
	db := testDB(t)
	id, _ := testAccount(t, db, 4, 0)
	ctx := context.Background()
	const key = "festival-incense-fixture"
	_, save, _ := testGet(t, db, id)
	save.stash["materials"] = json.RawMessage(`{"7555":2}`)
	encoded, err := save.encode()
	if err != nil {
		t.Fatal(err)
	}
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", encoded, id)
	if err = registerOpRun(ctx, db, id, key, rareStage, ""); err != nil {
		t.Fatal(err)
	}
	type answer struct {
		cfg soloDropRun
		err error
	}
	out := make(chan answer, 2)
	start := make(chan struct{})
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			cfg, e := soloRegister(ctx, db, id, key, rareStage, soloSettings(1, 1, false, true))
			out <- answer{cfg, e}
		}()
	}
	close(start)
	a, b := <-out, <-out
	if a.err != nil || b.err != nil || !a.cfg.IncenseUsed || !b.cfg.IncenseUsed || a.cfg.IncenseLeft != 1 || b.cfg.IncenseLeft != 1 || a.cfg.Seed != b.cfg.Seed || a.cfg.IncenseRev != 1 || b.cfg.IncenseRev != 1 {
		t.Fatalf("duplicate activation: %+v %+v", a, b)
	}
	testExec(t, db, "UPDATE account_saves SET rev=rev+1 WHERE account_id=?", id)
	replayed, e := soloRegister(ctx, db, id, key, rareStage, soloSettings(1, 1, false))
	if e != nil || !replayed.IncenseUsed || replayed.IncenseRev != 2 || replayed.IncenseLeft != 1 {
		t.Fatalf("retry did not read latest save: %+v %v", replayed, e)
	}
	testExec(t, db, "UPDATE op_runs SET started_at=CURRENT_TIMESTAMP()-INTERVAL 850 SECOND WHERE account_id=? AND run_key=?", id, key)
	got, status, e := rareRollDecision(ctx, db, id, key, func() (bool, error) { return false, fmt.Errorf("incense should bypass random roll") })
	if e != nil || status != 200 || !got {
		t.Fatalf("paid incense did not force rare: %t %d %v", got, status, e)
	}
	got, status, e = rareRollDecision(ctx, db, id, key, func() (bool, error) { return false, fmt.Errorf("persisted decision rerolled") })
	if e != nil || status != 200 || !got {
		t.Fatalf("decision not replayed: %t %d %v", got, status, e)
	}
	const another = "no-retroactive-incense-fixture"
	if e = registerOpRun(ctx, db, id, another, rareStage, ""); e != nil {
		t.Fatal(e)
	}
	first, e := soloRegister(ctx, db, id, another, rareStage, soloSettings(1, 1, false))
	if e != nil || first.IncenseUsed {
		t.Fatalf("first activation unexpectedly spent an item: %+v %v", first, e)
	}
	late, e := soloRegister(ctx, db, id, another, rareStage, soloSettings(1, 1, false, true))
	if e != nil || late.IncenseUsed || late.Seed != first.Seed {
		t.Fatalf("existing run retroactively activated incense: %+v %v", late, e)
	}
}

func TestSoloTierThreeBossJewels(t *testing.T) {
	stage := soloDropData.Stages["goblin_throne"]
	boss := soloDropData.Enemies["goblin_king_t"]
	cfg := soloDropRun{Seed: 1, Mult: 1, Speed: 1}
	for ; cfg.Seed < 10000 && soloRoll(cfg.Seed, "goblin_king_t", 1, 4) < .33; cfg.Seed++ {
	}
	if cfg.Seed >= 10000 {
		t.Fatal("no deterministic easy mismatch")
	}
	a := opRequest{Secs: 30, Kills: json.RawMessage(`{"goblin_king_t":1}`), DR: json.RawMessage(`{"goblin_king_t":[[],[],[],[1,1,2,3,4],[0,0,150,300,300]]}`)}
	g, err := soloDropGrant(stage, cfg, 30, a)
	if err != nil {
		t.Fatal(err)
	}
	total := int64(0)
	for key, n := range g.Jewels {
		if !strings.HasPrefix(key, "g.") || key[len(key)-1] < '2' || key[len(key)-1] > '4' {
			t.Fatalf("unexpected MVP jewel %q", key)
		}
		total += n
	}
	if total != int64(boss.Rolls) {
		t.Fatalf("duplicate/out-of-range returned %v", g.Jewels)
	}
	cfg.Easy = true
	g, err = soloDropGrant(stage, cfg, 30, a)
	if err != nil {
		t.Fatal(err)
	}
	total = 0
	for _, n := range g.Jewels {
		total += n
	}
	if total >= int64(boss.Rolls) {
		t.Fatalf("easy mode did not use 33%% drop: %v", g.Jewels)
	}
	a = opRequest{Secs: 900, Kills: json.RawMessage(`{"bacsojin":1}`), DR: json.RawMessage(`{"bacsojin":[[],[],[],[1],[0]]}`)}
	g, err = soloDropGrant(soloDropData.Stages["louyang"], cfg, 900, a)
	if err != nil || len(g.Jewels) != 0 {
		t.Fatalf("festival bypassed jewel restrictions %+v %v", g, err)
	}
}

func TestMariaDBSoloJewelSettlement(t *testing.T) {
	db := testDB(t)
	id, token := testAccount(t, db, 4, 0)
	runs := newRunHub(db)
	mux := http.NewServeMux()
	gameRoutes(mux, db, runs)
	opRoutes(mux, db, runs)
	const key = "throne-jewel-fixture"
	call := func(path, body string) map[string]json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("x-session", token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		var out map[string]json.RawMessage
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatalf("%s failed: %d %s", path, w.Code, w.Body)
		}
		return out
	}
	call("/api/run", `{"key":"throne-jewel-fixture","stage":"goblin_throne","sl":true}`)
	testExec(t, db, "UPDATE op_runs SET started_at=CURRENT_TIMESTAMP()-INTERVAL 50 SECOND WHERE account_id=? AND run_key=?", id, key)
	body := `{"op":"loot","key":"throne-jewel-fixture","secs":35,"kills":{"goblin_king_t":1},"dr":{"goblin_king_t":[[],[],[],[1,2,3],[0,0,0]]}}`
	first, again := call("/api/op", body), call("/api/op", body)
	if string(first["rev"]) != string(again["rev"]) || string(again["again"]) != "true" {
		t.Fatal("repeated jewel receipt")
	}
	_, save, _ := testGet(t, db, id)
	var jewels map[string]int
	if json.Unmarshal(save.stash["jewels"], &jewels) != nil {
		t.Fatalf("no jewel stash %s", save.stash["jewels"])
	}
	total := 0
	for _, n := range jewels {
		total += n
	}
	if total != 3 {
		t.Fatalf("want exactly three jewels: %v", jewels)
	}
}

// The final quality bin may be reached only in a Tier 3 run with all four
// checks. Its lower boundary varies by boss and the existing discovery curve.
func TestNormalLootRatesAndChallenges(t *testing.T) {
	for m := uint8(0); m < 16; m++ {
		seed := soloChallengeSeed(173, m)
		if soloSeedChallengeMask(seed) != m {
			t.Fatal(m, seed)
		}
		if got := soloGearQuality(.9999, "", 0, false, true, m); (got == 5) != (m == 15) {
			t.Fatal(m, got)
		}
	}
	if soloSeedChallengeMask(0x7fffffff) != 0 || soloGearQuality(.9999, "", 0, false, false, 15) == 5 {
		t.Fatal("legacy seed or earlier tier qualifies for relic")
	}
	if a, b := soloGearQuality(.9899, "", 0, false, true, 15), soloGearQuality(.9901, "", 0, false, true, 15); a == 5 || b != 5 {
		t.Fatal("expected 1% base relic bin", a, b)
	}
	if soloRate(soloGear{Physical: true}, true) != .05 || soloRate(soloGear{Rate: 2}, true) != .1 || soloRate(soloGear{Rate: 2}, false) != .00015 {
		t.Fatal("farewell equipment multiplier still applied")
	}
	for _, tc := range []struct {
		stage string
		easy  float64
		want  uint8
	}{{"geffen", 0, 15}, {"geffen", 1, 0}, {"prontera", 0, 0}} {
		p := makeGroupDropPlan(map[string]any{"stage": tc.stage, "diff": map[string]any{"bossUp": float64(1), "revenge": float64(1), "totem": float64(1), "caster": float64(1), "easy": tc.easy}})
		if p.cfg.ChallengeMask != tc.want {
			t.Fatal(tc, p)
		}
	}
}
