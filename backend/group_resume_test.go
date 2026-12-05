package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestPartyProfileNumbersUseOriginalValues(t *testing.T) {
	for _, v := range []any{nil, "60", float64(-1), float64(1_000_001), float64(1.5)} {
		if partyProfileNumber(v, 0, 0, 1_000_000) != 0 {
			t.Fatalf("accepted invalid party profile value %v", v)
		}
	}
	if partyProfileNumber(float64(227), 0, 0, 1_000_000) != 227 {
		t.Fatal("ignored original gearscore")
	}
}

func TestMariaDBGroupLobbyResumeOriginalEntry(t *testing.T) {
	for _, stage := range []string{"prontera", arenaStage} {
		t.Run(stage, func(t *testing.T) { testMariaDBGroupLobbyResume(t, stage) })
	}
}

func testMariaDBGroupLobbyResume(t *testing.T, stage string) {
	db := testDB(t)
	if e := adminModerationSchema(db); e != nil {
		t.Fatal(e)
	}
	if e := arenaGroupSchema(db); e != nil {
		t.Fatal(e)
	}
	a, ta := testAccount(t, db, 4, 0)
	b, tb := testAccount(t, db, 4, 0)
	_, tc := testAccount(t, db, 4, 0)
	runs := newRunHub(db)
	mux := http.NewServeMux()
	multiplayerRoutes(mux, db, runs)
	gameRoutes(mux, db, runs)
	opRoutes(mux, db, runs)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	send := func(c *websocket.Conn, m map[string]any) {
		t.Helper()
		if e := c.WriteJSON(m); e != nil {
			t.Fatal(e)
		}
	}
	read := func(c *websocket.Conn, want string, match func(map[string]any) bool) map[string]any {
		t.Helper()
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		for {
			var m map[string]any
			if e := c.ReadJSON(&m); e != nil {
				t.Fatalf("await %s: %v", want, e)
			}
			if m["t"] == want && (match == nil || match(m)) {
				return m
			}
		}
	}
	dial := func(token, tab, party string) *websocket.Conn {
		t.Helper()
		endpoint := "/ws?l=1"
		if party != "" {
			endpoint = "/ws-run"
		}
		c, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+endpoint, nil)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { c.Close() })
		send(c, map[string]any{"t": "hello", "token": token, "key": tab, "run": party != "", "party": party, "look": map[string]any{"job": "mage"}})
		return c
	}
	call := func(token, path string, body any, want int) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(body)
		q := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		q.Header.Set("x-session", token)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, q)
		if res.Code != want {
			t.Fatalf("%s HTTP %d not %d: %s", path, res.Code, want, res.Body.String())
		}
		var data map[string]any
		json.Unmarshal(res.Body.Bytes(), &data)
		return data
	}
	la, lb := dial(ta, "tab-a", ""), dial(tb, "tab-b", "")
	read(la, "welcome", nil)
	read(lb, "welcome", nil)
	send(la, map[string]any{"t": "profile", "p": map[string]any{"level": 44, "jobLevel": 36, "gs": 228}})
	send(lb, map[string]any{"t": "profile", "p": map[string]any{"level": 25, "jobLevel": 21, "gs": 125}})
	send(la, map[string]any{"t": "partyInvite", "id": b})
	read(lb, "partyAsk", nil)
	send(lb, map[string]any{"t": "partyReply", "ok": true})
	party := read(la, "party", nil)["p"].(map[string]any)
	members := party["members"].([]any)
	first := members[0].(map[string]any)
	if first["level"] != float64(44) || first["jobLevel"] != float64(36) || first["gs"] != float64(228) {
		t.Fatalf("group lost original WA profile: %v", members)
	}
	send(la, map[string]any{"t": "partyGo", "trip": map[string]any{"stage": stage}})
	read(lb, "partyCheck", nil)
	send(lb, map[string]any{"t": "partyReady", "ok": true})
	trip := read(la, "partyStart", nil)["trip"].(map[string]any)
	read(lb, "partyStart", nil)
	group := trip["gk"].(string)
	t.Cleanup(func() { db.Exec("DELETE FROM op_group_drop_runs WHERE group_key=?", group) })
	la.Close()
	lb.Close() // The original browser closes lobby when entering a run.
	sl := stage != arenaStage
	original := call(ta, "/api/run", map[string]any{"party": group, "key": "run-a", "stage": stage, "char": "char-a", "sl": sl}, 200)
	bound := call(tb, "/api/run", map[string]any{"party": group, "key": "run-b", "stage": stage, "char": "char-b", "sl": sl}, 200)
	ra, rb := dial(ta, "tab-a", group), dial(tb, "tab-b", group)
	read(ra, "runWelcome", nil)
	read(rb, "runWelcome", nil)
	rb.Close()
	read(ra, "runLeave", func(m map[string]any) bool { return m["mid"] == float64(b) })
	lb = dial(tb, "tab-b", "")
	read(lb, "welcome", nil)
	p := read(lb, "party", func(m map[string]any) bool { return m["p"] != nil })["p"].(map[string]any)
	m := p["members"].([]any)
	if len(m) != 2 || p["leader"] != float64(a) || m[0].(map[string]any)["inRun"] != true || m[1].(map[string]any)["inRun"] != false {
		t.Fatalf("expected dropped player lobby to see original teammate running: %v", p)
	}
	resume := func(token, char, key string, want int) map[string]any {
		return call(token, "/api/op", map[string]any{"op": "runstate", "gk": group, "char": char, "key": key}, want)
	}
	resume(tc, "char-b", "run-b", 409)
	resume(tb, "wrong-char", "run-b", 409)
	resume(tb, "char-b", "run-a", 409)
	verified := resume(tb, "char-b", "run-b", 200)
	if verified["s"] != "open" || verified["runKey"] != "run-b" || verified["sl"] != sl || verified["gk"] != group {
		t.Fatalf("bad authoritative resume response %v", verified)
	}
	if sl {
		if original["seed"] == nil || verified["seed"] != bound["seed"] || verified["cap"] == nil {
			t.Fatalf("normal resume lost seed/cap: original=%v resume=%v", bound, verified)
		}
	} else if verified["seed"] != nil || verified["cap"] != nil {
		t.Fatalf("arena resume must not become ordinary loot: %v", verified)
	}
	// A second authorized but wrong room must not capture this browser.
	if !runs.create("other-"+group, b, map[uint64]bool{b: true}, map[string]any{"stage": stage}) {
		t.Fatal("decoy room")
	}
	lb.Close()
	rb = dial(tb, "tab-b", group)
	hello := read(rb, "runWelcome", nil)
	if hello["host"] != float64(a) || len(hello["mates"].([]any)) != 1 {
		t.Fatalf("replica rejoined wrong group: %v", hello)
	}
	send(ra, map[string]any{"t": "run", "d": map[string]any{"k": "over", "win": false}})
	read(rb, "run", func(m map[string]any) bool { d, _ := m["d"].(map[string]any); return d["k"] == "over" })
	resume(tb, "char-b", "run-b", 409)
	ra.Close()
	rb.Close()
}
