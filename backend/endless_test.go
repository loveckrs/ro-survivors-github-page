package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEndlessOriginalUpgradeRules(t *testing.T) {
	for _, tc := range []struct {
		id    string
		level int
		want  int64
		ok    bool
	}{
		{"damage", 0, 1, true}, {"damage", 1, 3, true}, {"targets", 0, 15, true}, {"targets", 2, 53, true},
		{"targets", 3, 0, false}, {"proj", 4, 69, true}, {"speed", 11, 84, true}, {"speed", 12, 0, false},
		{"guard", 40, 0, false}, {"bogus", 0, 0, false}, {"hp", 998, 0, false},
	} {
		p, ok := endlessUpgradeCost(tc.id, tc.level)
		if p != tc.want || ok != tc.ok {
			t.Errorf("%s[%d]: got (%d,%t), want (%d,%t)", tc.id, tc.level, p, ok, tc.want, tc.ok)
		}
	}
}
func TestEndlessUTCSeason(t *testing.T) {
	timeZone := time.FixedZone("UTC+8", 8*3600)
	now := time.Date(2026, 12, 1, 1, 0, 0, 0, timeZone)
	season, s, e, ok := endlessSeason("current", now)
	if !ok || season != "2026-11" || s.Format(time.DateOnly) != "2026-11-01" || e.Format(time.DateOnly) != "2026-12-01" {
		t.Fatal(season, s, e, ok)
	}
	if _, _, _, ok = endlessSeason("2026-13", now); ok {
		t.Fatal("invalid season")
	}
}
func TestEndlessOwnership(t *testing.T) {
	chars, _ := json.Marshal(`[{"id":"chosen"},{"id":"dev-2","dev":true}]`)
	doc := map[string]json.RawMessage{"characters.v1": chars}
	for _, tc := range []struct {
		id   string
		want bool
	}{{"chosen", true}, {"else", false}, {"dev-2", false}, {"dev", false}} {
		owned, err := endlessCharacterOwned(doc, tc.id)
		if err != nil || owned != tc.want {
			t.Fatalf("%s ownership: %t %v", tc.id, owned, err)
		}
	}
	if endlessSkillsValid(nil) || endlessSkillsValid([]string{"bash", "bash"}) || endlessSkillsValid([]string{"<>"}) || !endlessSkillsValid([]string{"bash", "holy_light"}) {
		t.Fatal("skill preference validation")
	}
}
func TestMariaDBEndlessHTTP(t *testing.T) {
	db := testDB(t)
	if err := endlessSchema(db); err != nil {
		t.Fatal(err)
	}
	a, token := testAccount(t, db, 4, 700)
	b, _ := testAccount(t, db, 4, 0)
	chars := `[{"id":"testchar","endless":{"earned":9999999,"best":100}}]`
	account, _ := json.Marshal(map[string]string{"characters.v1": chars, "account.v1": `{"inventory":[],"cards":{},"kafra":700}`})
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", account, a)
	mux := http.NewServeMux()
	endlessRoutes(mux, db)
	call := func(method, path, body string, want int) (out map[string]any) {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		r.Header.Set("x-session", token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d, want %d: %s", method, path, w.Code, want, w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return
	}
	rec := call("GET", "/api/endless?char=testchar", "", 200)
	if p := rec["progress"].(map[string]any); p["earned"] != float64(0) || p["best"] != float64(0) {
		t.Fatal("client progress was trusted")
	}
	call("GET", "/api/endless?char=not-mine", "", 404)
	call("POST", "/api/endless/upgrade", `{"char":"testchar","id":"damage"}`, 409)
	call("POST", "/api/endless/skills", `{"char":"testchar","skills":["bash","magnum"]}`, 200)
	call("POST", "/api/endless/skills", `{"char":"testchar","skills":["bash","bash"]}`, 400)
	testExec(t, db, "UPDATE endless_progress SET earned=3,best=12,floor_next=4,floor_cards=3 WHERE account_id=? AND char_id='testchar'", a)
	call("POST", "/api/endless/upgrade", `{"char":"testchar","id":"damage"}`, 200)
	call("POST", "/api/endless/upgrade", `{"char":"testchar","id":"damage"}`, 409)
	call("POST", "/api/endless/floors/reset", `{"char":"testchar"}`, 200)
	rec = call("GET", "/api/endless?char=testchar", "", 200)
	if rec["progress"].(map[string]any)["best"] != float64(12) || rec["floors"].(map[string]any)["next"] != float64(1) {
		t.Fatal("floor reset changed best or failed to reset")
	}
	testExec(t, db, "INSERT INTO trade_wallets(account_id,cards,kafra) VALUES(?,?,?)", a, "{}", 300)
	reset := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/op", strings.NewReader(`{"op":"towerReset","char":"testchar"}`))
	endlessResetUpgrades(reset, r, db, a, "testchar")
	if reset.Code != 200 {
		t.Fatalf("towerReset: %d %s", reset.Code, reset.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(reset.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["progress"].(map[string]any)["spent"] != float64(0) || got["trade"].(map[string]any)["kafra"] != float64(200) {
		t.Fatal(got)
	}
	for _, res := range []struct {
		id              uint64
		char, name, job string
		score, wave     int
		date            string
	}{
		{a, "testchar", "A", "knight", 500, 7, "2026-12-04"}, {a, "testchar", "A", "knight", 500, 8, "2026-12-04"},
		{b, "foechar", "B", "wizard", 500, 9, "2026-12-04"}, {b, "past", "Past", "wizard", 1000, 20, "2026-11-30"},
	} {
		testExec(t, db, "INSERT INTO endless_verified_results(account_id,char_id,char_name,job,score,wave,verified_at) VALUES(?,?,?,?,?,?,?)", res.id, res.char, res.name, res.job, res.score, res.wave, res.date)
	}
	ladder := call("GET", "/api/ladder?season=2026-12&job=all", "", 200)
	rows := ladder["rows"].([]any)
	mine := ladder["me"].([]any)
	if len(rows) != 2 || rows[0].(map[string]any)["name"] != "B" || len(mine) != 1 || mine[0].(map[string]any)["wave"] != float64(8) {
		t.Fatal(ladder)
	}
	ladder = call("GET", "/api/ladder?season=2026-12&job=knight", "", 200)
	if len(ladder["rows"].([]any)) != 1 {
		t.Fatal(ladder)
	}
	call("POST", "/api/arena-prize", fmt.Sprintf(`{"key":%q,"kills":{"baphomet":1000000}}`, "unverified"), 501)
	call("POST", "/api/arena-prize", `{"key":"unverified","kills":1000000}`, 400)
	call("GET", "/api/admin/endless-run/123", "", 403)
}
