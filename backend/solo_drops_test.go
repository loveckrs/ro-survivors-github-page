package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
	for s := uint32(1); s < 100000; s++ {
		if _, ok := soloEquipmentRoll(soloDropRun{Seed: s, Mult: 1, Speed: 1}, "eclipse", e, 1); ok && soloRoll(s, "eclipse", 1, 1) < .01 {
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
