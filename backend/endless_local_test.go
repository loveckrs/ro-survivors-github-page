package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestTowerOriginalUnlockAndPoints(t *testing.T) {
	for _, tc := range []struct {
		c    towerCharacter
		last int
	}{
		{towerCharacter{Promotion: "knight", MVPs: []string{"mastering"}}, 10},
		{towerCharacter{Promotion: "knight", MVPs: []string{"golden_thief_bug", "drake", "moonlight"}}, 40},
		{towerCharacter{MVPs: []string{"mastering"}}, 0},
	} {
		if got := towerUnlocked(tc.c); got != tc.last {
			t.Fatalf("last %d, want %d", got, tc.last)
		}
	}
	if towerPoints(1, 10) != 14 || towerPoints(11, 10) != 24 || towerPoints(50, 1) != 8 {
		t.Fatal("original point formula changed")
	}
	s := towerRun{Wave: 1, Last: 10, AgeMS: 60_000, Stream: emptyTowerStream()}
	if e := towerAppend(&s, towerMessage{At: 0, From: 0, Runs: []int{0, 0, 3600}}); e != nil {
		t.Fatal(e)
	}
	if !towerClaimOK(s, towerClaim{Wave: 2, Cleared: 1, BestWave: 1, Points: 1, Score: 10}) {
		t.Fatal("valid clear rejected")
	}
	if towerClaimOK(s, towerClaim{Wave: 3, Cleared: 2, BestWave: 2, Points: 2, Score: 10}) {
		t.Fatal("accepted an impossible second early clear")
	}
	if e := towerAppend(&s, towerMessage{At: 0, From: 0, Runs: []int{0, 0, 1}}); e == nil {
		t.Fatal("accepted replayed stream offset")
	}
	x := towerTrim(towerStream{Runs: []int{3, 4, 20, 0, 0, 100}, Ticks: 120, Picks: []int{0, 0, 80, 1}, Checks: []string{"01234567", "01234567", "01234567", "01234567"}}, 60)
	if x.Ticks != 60 || x.Runs[5] != 40 || len(x.Checks) != 2 || len(x.Picks) != 2 {
		t.Fatalf("trim: %+v", x)
	}
}

func TestMariaDBEndlessLocalSocket(t *testing.T) {
	db := testDB(t)
	if e := endlessSchema(db); e != nil {
		t.Fatal(e)
	}
	a, ta := testAccount(t, db, 4, 0)
	_, tb := testAccount(t, db, 4, 0)
	chars := `[{"id":"towerchar","name":"Tower","job":"swordsman","promotion":"knight","level":35,"jobLevel":50,"mvpsDefeated":["mastering"],"stats":{"str":25},"talents":{},"look":{"gender":"m"},"equipped":{},"endless":{"earned":99999}}]`
	data, _ := json.Marshal(map[string]string{"characters.v1": chars, "account.v1": `{"inventory":[],"cards":{},"kafra":0}`})
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", data, a)
	mux := http.NewServeMux()
	endlessRoutes(mux, db)
	multiplayerRoutes(mux, db, newRunHub(db))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	dial := func() *websocket.Conn {
		t.Helper()
		c, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws?l=1&endless=1", nil)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	send := func(c *websocket.Conn, msg map[string]any) {
		t.Helper()
		if e := c.WriteJSON(msg); e != nil {
			t.Fatal(e)
		}
	}
	read := func(c *websocket.Conn, want string) map[string]any {
		t.Helper()
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		var m map[string]any
		if e := c.ReadJSON(&m); e != nil || m["t"] != want {
			t.Fatalf("wanted %s: %+v %v", want, m, e)
		}
		return m
	}
	info := func() map[string]any {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/endless?char=towerchar", nil)
		r.Header.Set("x-session", ta)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var out map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil || w.Code != 200 {
			t.Fatalf("endless info %d: %s", w.Code, w.Body.String())
		}
		return out
	}
	start := func(mode string, rechoose bool) (*websocket.Conn, map[string]any) {
		c := dial()
		send(c, map[string]any{"t": "start", "token": ta, "charId": "towerchar", "wave": 1, "engine": 196, "build": "7e733d390", "mode": mode, "rechoose": rechoose})
		return c, read(c, "started")
	}
	check := func(n int) []string {
		p := make([]string, n)
		for i := range p {
			p[i] = "01234567"
		}
		return p
	}
	normal, status := start("", false)
	id := uint64(status["run"].(float64))
	if status["last"] != float64(10) || status["wave"] != float64(1) || status["char"].(map[string]any)["endless"].(map[string]any)["earned"] != float64(0) {
		t.Fatal(status)
	}
	foreign := dial()
	send(foreign, map[string]any{"t": "resume", "token": tb, "run": id, "restore": true})
	if read(foreign, "error")["why"] != "gone" {
		t.Fatal("foreign party read a replay")
	}
	testExec(t, db, "UPDATE endless_local_runs SET started_at=UTC_TIMESTAMP(3)-INTERVAL 62 SECOND WHERE id=?", id)
	claim := map[string]any{"wave": 2, "cleared": 1, "bestWave": 1, "score": 12345, "points": 1}
	send(normal, map[string]any{"t": "in", "at": 0, "from": 0, "runs": []int{0, 0, 3710}, "checks": check(123), "picks": []int{0, 0, 3610, 0}, "claim": claim})
	send(normal, map[string]any{"t": "suspend", "cut": 3620, "claim": claim})
	read(normal, "suspended")
	if info()["suspended"].(map[string]any)["run"] != float64(id) {
		t.Fatal("save not visible on resume screen")
	}
	resume := dial()
	send(resume, map[string]any{"t": "resume", "token": ta, "run": id, "restore": true})
	rest := read(resume, "resumed")
	if rest["ticks"] != float64(3620) || rest["checks"] != float64(120) || rest["restore"].(map[string]any)["seed"] != status["seed"] {
		t.Fatal(rest)
	}
	// Unexpected disconnection reconnects on the same run using the last offsets.
	resume.Close()
	reconnect := dial()
	send(reconnect, map[string]any{"t": "resume", "token": ta, "run": id})
	if read(reconnect, "resumed")["ticks"] != float64(3620) {
		t.Fatal("reconnect offsets")
	}
	send(reconnect, map[string]any{"t": "end", "claim": claim})
	if read(reconnect, "saved")["status"] != "local" {
		t.Fatal("local personal run not settled")
	}
	repeat := dial()
	send(repeat, map[string]any{"t": "resume", "token": ta, "run": id})
	read(repeat, "saved")
	r := info()
	if r["progress"].(map[string]any)["earned"] != float64(1) || r["bestScore"] != float64(12345) || r["suspended"] != nil || r["verified"] != nil {
		t.Fatal(r)
	}
	var count int
	if e := db.QueryRow("SELECT COUNT(*) FROM endless_verified_results WHERE account_id=?", a).Scan(&count); e != nil || count != 0 {
		t.Fatalf("local result entered leaderboard: %d %v", count, e)
	}
	floors, first := start("floors", false)
	fid := uint64(first["run"].(float64))
	testExec(t, db, "UPDATE endless_local_runs SET started_at=UTC_TIMESTAMP(3)-INTERVAL 61 SECOND WHERE id=?", fid)
	card := map[string]any{"id": "bash", "rank": 2, "rarity": 0, "upgrade": map[string]any{"aspect": "dmg", "amount": 0.2, "rarity": 0, "text": "untrusted label"}}
	claim["floorBuild"] = map[string]any{"deity": "bash", "cards": []any{card}}
	send(floors, map[string]any{"t": "in", "at": 0, "from": 0, "runs": []int{0, 0, 3620}, "checks": check(120), "picks": []int{0, 0}, "claim": claim})
	send(floors, map[string]any{"t": "end", "claim": claim})
	read(floors, "saved")
	if f := info()["floors"].(map[string]any); f["next"] != float64(2) || f["cards"] != float64(1) {
		t.Fatal(f)
	}
	_, second := start("floors", false)
	if second["wave"] != float64(2) || second["seed"] != first["seed"] {
		t.Fatal(second)
	}
	if p := second["preset"].(map[string]any); p["deity"] != "bash" || strings.Contains(fmt.Sprint(p), "untrusted label") {
		t.Fatal(p)
	}
	_, rechoose := start("floors", true)
	if rechoose["preset"].(map[string]any)["rechoose"] != true {
		t.Fatal(rechoose)
	}
}
