package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestGroupWitnessDeduplicatesAndIgnoresVanishedMobs(t *testing.T) {
	var w groupDropWitness
	now := time.Now()
	countdown := 3.0
	w.goSince(now, &countdown)
	w.observe(now, json.RawMessage(`{"n":[[1,"eclipse"]],"d":[1]}`))
	if len(w.kills) != 0 {
		t.Fatal("pre-start kills counted")
	}
	now = now.Add(4 * time.Second)
	w.observe(now, json.RawMessage(`{"n":[[1,"poring"],[2,"lunatic"],[3,"imaginary"]],"g":[2],"d":[1,999]}`))
	w.observe(now, json.RawMessage(`{"n":[[1,"eclipse"]],"d":[1,2,3]}`))
	if w.kills["poring"] != 1 || len(w.kills) != 1 {
		t.Fatalf("bad dedupe or nondeath accepted: %v", w.kills)
	}
	w.newHost()
	w.observe(now, json.RawMessage(`{"n":[[1,"lunatic"]],"d":[1]}`))
	if w.kills["lunatic"] != 1 || w.kills["poring"] != 1 {
		t.Fatalf("host migration lost or rewrote observed kills: %v", w.kills)
	}
}
func TestGroupDifficultyMatchesOriginalPartyRanges(t *testing.T) {
	p := makeGroupDropPlan(map[string]any{"stage": "prontera", "diff": map[string]any{"count": 4.0, "damage": 1.5, "hp": 2.0, "speed": 1.5, "events": 2.0, "easy": 1.0, "pace": 3.0}})
	if p.stage != "prontera" || p.cfg.Mult < 1.99999 || p.cfg.Mult > 2.00001 || p.cfg.Speed != 1 || !p.cfg.Easy {
		t.Fatalf("wrong party difficulty: %#v", p)
	}
}

type testedGroupView struct {
	Ready  bool
	Drops  []opDrop
	Result []*opRoll
}

func TestMariaDBSharedGroupRealDrops(t *testing.T) {
	db := testDB(t)
	a, ta := testAccount(t, db, 4, 0)
	b, tb := testAccount(t, db, 4, 0)
	_, tc := testAccount(t, db, 4, 0)
	runs := newRunHub(db)
	key, err := opRandomUID()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM op_groups WHERE group_key=?", key)
		db.Exec("DELETE FROM op_group_drop_runs WHERE group_key=?", key)
	})
	if !runs.create(key, a, map[uint64]bool{a: true, b: true}, map[string]any{"stage": "prontera"}) {
		t.Fatal("create lobby group failed")
	}
	mux := http.NewServeMux()
	multiplayerRoutes(mux, db, runs)
	gameRoutes(mux, db, runs)
	opRoutes(mux, db, runs)
	call := func(token, path string, body any, expect int, into any) {
		t.Helper()
		raw, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("x-session", token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != expect {
			t.Fatalf("%s returned %d want %d: %s", path, rec.Code, expect, rec.Body.String())
		}
		if into != nil && json.Unmarshal(rec.Body.Bytes(), into) != nil {
			t.Fatalf("invalid response: %s", rec.Body.String())
		}
	}
	for _, token := range []string{ta, tb} {
		call(token, "/api/run", map[string]any{"key": token + "bad", "stage": "sewer", "party": key, "sl": true}, 409, nil)
	}
	// Registration is authenticated, game stages cannot cross a ready check,
	// and every accepted player sees the same positive seed.
	call(tc, "/api/run", map[string]any{"key": "outsider", "stage": "prontera", "party": key, "sl": true}, 403, nil)
	var reg, regB struct {
		Seed uint32
		Cap  soloDropCap
	}
	call(ta, "/api/run", map[string]any{"key": "auth-a", "stage": "prontera", "party": key, "sl": true}, 200, &reg)
	call(tb, "/api/run", map[string]any{"key": "auth-b", "stage": "prontera", "party": key, "sl": true}, 200, &regB)
	if reg.Seed == 0 || regB.Seed != reg.Seed || len(reg.Cap.Boss) == 0 {
		t.Fatalf("not a shared seed: %+v %+v", reg, regB)
	}
	// Select a deterministic catalogue fixture that yields both verified rows.
	// The HTTP report also claims valid-range kills for Toad, unobserved in WS.
	cfg := soloDropRun{Speed: 1, Mult: 1}
	ecl := soloDropData.Enemies["eclipse"]
	for i := uint32(1); i < 1_000_000; i++ {
		cfg.Seed = i
		_, hit := soloEquipmentRoll(cfg, "eclipse", ecl, 1)
		if hit && soloRoll(cfg.Seed, "eclipse", 1, 1) < .001 {
			break
		}
	}
	gear, hit := soloEquipmentRoll(cfg, "eclipse", ecl, 1)
	if !hit || soloRoll(cfg.Seed, "eclipse", 1, 1) >= .001 {
		t.Fatalf("no deterministic fixture")
	}
	if _, e := db.Exec("UPDATE op_group_drop_runs SET seed=? WHERE group_key=?", cfg.Seed, key); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(mux)
	defer server.Close()
	connect := func(token string) *websocket.Conn {
		t.Helper()
		s, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws-run", nil)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { s.Close() })
		if e = s.WriteJSON(map[string]any{"t": "hello", "token": token, "run": true, "look": map[string]any{"job": "mage"}}); e != nil {
			t.Fatal(e)
		}
		return s
	}
	read := func(s *websocket.Conn, want string) {
		t.Helper()
		s.SetReadDeadline(time.Now().Add(4 * time.Second))
		for {
			var m struct {
				T string
				D map[string]any
			}
			if e := s.ReadJSON(&m); e != nil {
				t.Fatal(e)
			}
			if m.T == want || m.T == "run" && m.D["k"] == want {
				return
			}
		}
	}
	send := func(s *websocket.Conn, d map[string]any) {
		t.Helper()
		if e := s.WriteJSON(map[string]any{"t": "run", "d": d}); e != nil {
			t.Fatal(e)
		}
	}
	ca := connect(ta)
	read(ca, "runWelcome")
	cb := connect(tb)
	read(cb, "runWelcome")
	send(ca, map[string]any{"k": "go", "secs": 0})
	read(cb, "go")
	// Clock injection avoids waiting for the original 150/300 second spawns.
	runs.mu.Lock()
	runs.rooms[key].dropProof.started = time.Now().Add(-310 * time.Second)
	runs.mu.Unlock()
	send(ca, map[string]any{"k": "mobs", "n": [][]any{{1, "eclipse"}}})
	read(cb, "mobs")
	send(ca, map[string]any{"k": "mobs", "d": []uint64{1}})
	read(cb, "mobs")
	send(cb, map[string]any{"k": "over", "win": true}) // Replica cannot close the ballot.
	send(cb, map[string]any{"k": "me"})
	read(ca, "me")
	var p struct{ View testedGroupView }
	report := map[string]any{"op": "gloot", "key": "auth-a", "secs": 310,
		"kills": map[string]int{"eclipse": 1, "toad": 1},
		"dr":    map[string][][]int{"eclipse": {{1}, {1}, {0}}, "toad": {{1}, {1}, {0}}},
	}
	call(ta, "/api/op", report, 200, &p)
	report["key"] = "auth-b"
	report["kills"] = map[string]int{"toad": 1}
	delete(report, "dr")
	call(tb, "/api/op", report, 200, &p)
	if p.View.Ready {
		t.Fatal("HTTP reports or replica closed ballot before host")
	}
	send(ca, map[string]any{"k": "over", "win": false})
	read(cb, "over")
	call(ta, "/api/op", map[string]any{"op": "gview", "gk": key}, 200, &p)
	if !p.View.Ready || len(p.View.Drops) != 2 || p.View.Drops[0].Ref != gear.ID || p.View.Drops[1].Ref != ecl.Card {
		t.Fatalf("wanted observed boss gear and card only: %+v", p.View)
	}
	send(ca, map[string]any{"k": "over", "win": true})
	read(cb, "over") // First terminal stays pinned.
	call(ta, "/api/op", map[string]any{"op": "gpick", "gk": key, "picks": map[string]string{"0": "need"}}, 200, &p)
	call(tb, "/api/op", map[string]any{"op": "gpick", "gk": key, "picks": map[string]string{"0": "pass", "1": "need"}}, 200, &p)
	if len(p.View.Result) != 0 {
		t.Fatal("partial choice finalized ballot")
	}
	call(ta, "/api/op", map[string]any{"op": "gpick", "gk": key, "picks": map[string]string{"1": "greed"}}, 200, &p)
	if len(p.View.Result) != 2 {
		t.Fatal("complete ballot did not settle")
	}
	var got struct {
		Granted opGrant
		Again   bool
	}
	call(ta, "/api/op", map[string]any{"op": "gclaim", "gk": key}, 200, &got)
	if len(got.Granted.Gear) != 1 || got.Again {
		t.Fatalf("first player did not get gear: %+v", got)
	}
	uid := got.Granted.Gear[0]["uid"]
	call(ta, "/api/op", map[string]any{"op": "gclaim", "gk": key}, 200, &got)
	if len(got.Granted.Gear) != 1 || got.Granted.Gear[0]["uid"] != uid || !got.Again {
		t.Fatalf("duplicate claim not same receipt: %+v", got)
	}
	call(tb, "/api/op", map[string]any{"op": "gclaim", "gk": key}, 200, &got)
	if len(got.Granted.Cards) != 1 || got.Granted.Cards[0] != ecl.Card {
		t.Fatalf("second player did not get card: %+v", got)
	}
	// A real ledger and save update, not only an HTTP response.
	_, _, va, e := tradeReadSave(context.Background(), db, a)
	if e != nil {
		t.Fatal(e)
	}
	if len(va["uids"].([]string)) != 1 {
		t.Fatalf("trade-granted piece missing: %+v", va)
	}
	_, _, vb, e := tradeReadSave(context.Background(), db, b)
	if e != nil {
		t.Fatal(e)
	}
	if vb["cards"].(map[int]int64)[ecl.Card] != 1 {
		t.Fatalf("trade-granted card missing: %+v", vb)
	}
}

func TestMariaDBGroupFestivalSplitReceipts(t *testing.T) {
	t.Run("rare not approved", func(t *testing.T) { testMariaDBGroupFestivalSplitReceipts(t, false) })
	t.Run("host approved rare", func(t *testing.T) { testMariaDBGroupFestivalSplitReceipts(t, true) })
}

func testMariaDBGroupFestivalSplitReceipts(t *testing.T, rareWon bool) {
	db := testDB(t)
	a, ta := testAccount(t, db, 4, 0)
	b, tb := testAccount(t, db, 4, 0)
	runs := newRunHub(db)
	key, err := opRandomUID()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM op_groups WHERE group_key=?", key)
		db.Exec("DELETE FROM op_group_drop_runs WHERE group_key=?", key)
	})
	if !runs.create(key, a, map[uint64]bool{a: true, b: true}, map[string]any{"stage": "louyang"}) {
		t.Fatal("create group")
	}
	mux := http.NewServeMux()
	gameRoutes(mux, db, runs)
	opRoutes(mux, db, runs)
	call := func(token, path string, body any, expect int, target any) {
		t.Helper()
		raw, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("x-session", token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != expect {
			t.Fatalf("%s: got %d want %d: %s", path, rec.Code, expect, rec.Body.String())
		}
		if target != nil && json.Unmarshal(rec.Body.Bytes(), target) != nil {
			t.Fatalf("invalid response: %s", rec.Body.String())
		}
	}
	const stage = "louyang"
	for _, m := range []struct{ token, run string }{{ta, "festival-a"}, {tb, "festival-b"}} {
		call(m.token, "/api/run", map[string]any{"key": m.run, "stage": stage, "party": key, "sl": true}, 200, nil)
	}
	call(ta, "/api/run", map[string]any{"key": "unauthorized-extra-run", "stage": stage, "party": key, "sl": true}, 409, nil)
	// Even a successful outcome on a rejected duplicate enrollment does
	// not qualify. A persisted decision must be bound to the host's run.
	testExec(t, db, "UPDATE op_rare_rolls SET rare=1 WHERE account_id=? AND run_key='unauthorized-extra-run'", a)
	testExec(t, db, "UPDATE op_rare_rolls SET rare=? WHERE account_id=? AND run_key='festival-a'", rareWon, a)
	mob := "dancing_dragon"
	// Ensure a catalogue candidate for the same boss can also be voted via
	// qM(gview); event receipts and the ballot receipt must not collide.
	cfg := soloDropRun{Speed: 1, Mult: 1}
	enemy := soloDropData.Enemies[mob]
	var knownGear soloGear
	var found bool
	for i := uint32(1); i < 1_000_000; i++ {
		cfg.Seed = i
		if knownGear, found = soloEquipmentRoll(cfg, mob, enemy, 1); found {
			break
		}
	}
	if !found {
		t.Fatal("missing festival gear fixture")
	}
	if _, e := db.Exec("UPDATE op_group_drop_runs SET seed=? WHERE group_key=?", cfg.Seed, key); e != nil {
		t.Fatal(e)
	}

	loot := func(run string) map[string]any {
		return map[string]any{"op": "loot", "gs": 1, "key": run, "secs": 860,
			"kills": map[string]int{mob: 1, "live_peach_tree": 5, "bacsojin": 1, "dark_snake_lord": 1},
			"dr":    map[string][][]int{mob: {{1}, {}, {0}}},
		}
	}
	call(ta, "/api/op", loot("festival-a"), 503, nil)
	call(tb, "/api/op", loot("festival-b"), 503, nil)
	var p struct{ View testedGroupView }
	call(ta, "/api/op", map[string]any{"op": "gview", "gk": key}, 200, &p)
	if p.View.Ready {
		t.Fatal("festival group should wait for witness")
	}
	plan, _ := runs.groupDropPlan(key, a)
	now := time.Now()
	proof := groupDropWitness{started: now.Add(-860 * time.Second)}
	proof.observe(now, json.RawMessage(`{"n":[[1,"dancing_dragon"],[2,"bacsojin"],[3,"dark_snake_lord"]],"d":[1,2,3]}`))
	if e := proof.finish(db, plan, key, a, now); e != nil {
		t.Fatal(e)
	}
	var individual struct {
		Granted opGrant
		Again   bool
		Rev     uint64
	}
	for _, m := range []struct{ token, run string }{{ta, "festival-a"}, {tb, "festival-b"}} {
		call(m.token, "/api/op", loot(m.run), 200, &individual)
		rareQty := int64(0)
		if rareWon {
			rareQty = 1
		}
		if individual.Again || individual.Granted.Materials[25761] != 1 || individual.Granted.Materials[25764] != 1 || individual.Granted.Materials[25759] != rareQty ||
			len(individual.Granted.Materials) != 2+int(rareQty) || len(individual.Granted.Balls) != 2+int(rareQty) || len(individual.Granted.Gear) != 0 {
			t.Fatalf("material-only receipt should match only the witnessed boss: %+v", individual)
		}
		rev := individual.Rev
		call(m.token, "/api/op", loot(m.run), 200, &individual)
		if !individual.Again || individual.Rev != rev {
			t.Fatalf("repeat minted or updated save: %+v", individual)
		}
	}
	call(ta, "/api/op", map[string]any{"op": "gview", "gk": key}, 200, &p)
	if len(p.View.Drops) != 1 || p.View.Drops[0].Ref != knownGear.ID || p.View.Drops[0].Kind != "gear" {
		t.Fatalf("wrong festival ballot: %+v", p.View)
	}
	call(ta, "/api/op", map[string]any{"op": "gpick", "gk": key, "picks": map[string]string{"0": "need"}}, 200, &p)
	call(tb, "/api/op", map[string]any{"op": "gpick", "gk": key, "picks": map[string]string{"0": "pass"}}, 200, &p)
	individual.Granted = emptyGrant()
	call(ta, "/api/op", map[string]any{"op": "gclaim", "gk": key}, 200, &individual)
	if individual.Again || len(individual.Granted.Gear) != 1 || int(individual.Granted.Gear[0]["itemId"].(float64)) != knownGear.ID || len(individual.Granted.Materials) != 0 {
		t.Fatalf("expected separate voted gear receipt: %+v", individual)
	}
	var sum int
	if e := db.QueryRow(`SELECT CAST(JSON_VALUE(JSON_UNQUOTE(JSON_EXTRACT(doc,'$."account.v1"')),'$.materials."25761"') AS UNSIGNED) FROM account_saves WHERE account_id=?`, a).Scan(&sum); e != nil || sum != 1 {
		t.Fatalf("materials not credited once: %d %v", sum, e)
	}
}

func TestMariaDBTierThreeChallengeRegistration(t *testing.T) {
	db := testDB(t)
	a, tokenA := testAccount(t, db, 4, 0)
	b, tokenB := testAccount(t, db, 4, 0)
	runs := newRunHub(db)
	room, err := opRandomUID()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DELETE FROM op_group_drop_runs WHERE group_key=?", room) })
	diff := map[string]any{"bossUp": float64(1), "revenge": float64(1), "totem": float64(1), "caster": float64(1)}
	if !runs.create(room, a, map[uint64]bool{a: true, b: true}, map[string]any{"stage": "geffen", "diff": diff}) {
		t.Fatal("could not create room")
	}
	mux := http.NewServeMux()
	gameRoutes(mux, db, runs)
	reg := func(token, key, party string, mask int, easy bool) uint32 {
		t.Helper()
		raw, e := json.Marshal(map[string]any{"key": key, "stage": "geffen", "sl": true, "mult": 1, "party": party, "t3": mask, "easy": easy})
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(raw))
		req.Header.Set("x-session", token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		var out struct{ Seed uint32 }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Seed == 0 {
			t.Fatal(w.Code, w.Body.String())
		}
		return out.Seed
	}
	solo := reg(tokenA, "tier3-solo", "", 13, false)
	if soloSeedChallengeMask(solo) != 13 || reg(tokenA, "tier3-solo", "", 15, false) != solo {
		t.Fatal("solo difficulty changed after registering")
	}
	if soloSeedChallengeMask(reg(tokenA, "tier3-easy", "", 15, true)) != 0 {
		t.Fatal("easy accepted challenge bonus")
	}
	shared := reg(tokenA, "tier3-a", room, 0, false)
	if soloSeedChallengeMask(shared) != 15 || reg(tokenB, "tier3-b", room, 1, false) != shared {
		t.Fatal("party did not share ready-check difficulty")
	}
	var stored uint32
	if e := db.QueryRow("SELECT seed FROM op_group_drop_runs WHERE group_key=?", room).Scan(&stored); e != nil || stored != shared {
		t.Fatal("stored party seed differs", stored, e)
	}
}
