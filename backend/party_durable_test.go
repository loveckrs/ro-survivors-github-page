package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestDurablePartyCheckpointShape(t *testing.T) {
	raw := json.RawMessage(`{"rk":"abc","v":1,"stage":"prontera","time":39,"player":{"x":1,"y":2}}`)
	if !validPartySnapshot(raw, "prontera", "abc") || validPartySnapshot(raw, arenaStage, "abc") || validPartySnapshot(raw, "prontera", "wrong") || validPartySnapshot(make([]byte, durableSnapshotLimit+1), "prontera", "abc") {
		t.Fatal("invalid snapshot validation")
	}
}

func TestMariaDBDurablePartyRestart(t *testing.T) {
	for _, stage := range []string{"prontera", arenaStage} {
		t.Run(stage, func(t *testing.T) { testDurablePartyRestart(t, stage) })
	}
}

func testDurablePartyRestart(t *testing.T, stage string) {
	db := testDB(t)
	for _, ddl := range []func(*sql.DB) error{partyDurableSchema, adminModerationSchema, arenaGroupSchema} {
		if e := ddl(db); e != nil {
			t.Fatal(e)
		}
	}
	aid, at := testAccount(t, db, 4, 0)
	bid, bt := testAccount(t, db, 4, 0)
	_, outsider := testAccount(t, db, 4, 0)
	for id, char := range map[uint64]string{aid: "char-a", bid: "char-b"} {
		chars, _ := json.Marshal([]map[string]string{{"id": char}})
		doc, _ := json.Marshal(map[string]string{"characters.v1": string(chars)})
		if _, err := db.Exec("UPDATE account_saves SET doc=? WHERE account_id=?", doc, id); err != nil {
			t.Fatal(err)
		}
	}
	start := func() (*httptest.Server, *http.ServeMux) {
		mux := http.NewServeMux()
		hub := newRunHub(db)
		partyDurableRoutes(mux, db, hub)
		multiplayerRoutes(mux, db, hub)
		gameRoutes(mux, db, hub)
		opRoutes(mux, db, hub)
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)
		return srv, mux
	}
	call := func(mux *http.ServeMux, token, path string, body any, want int) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(body)
		q := httptest.NewRequest("POST", path, bytes.NewReader(raw))
		q.Header.Set("x-session", token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, q)
		if w.Code != want {
			t.Fatalf("%s got %d not %d: %s", path, w.Code, want, w.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	send := func(c *websocket.Conn, m map[string]any) {
		t.Helper()
		if e := c.WriteJSON(m); e != nil {
			t.Fatal(e)
		}
	}
	dial := func(srv *httptest.Server, token, tab, char, group, key, ticket string) *websocket.Conn {
		t.Helper()
		path := "/ws?l=1"
		if group != "" {
			path = "/ws-run"
		}
		c, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+path, nil)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { c.Close() })
		send(c, map[string]any{"t": "hello", "token": token, "key": tab, "char": char, "run": group != "", "party": group, "runKey": key, "resume": ticket, "look": map[string]any{"job": "mage"}})
		return c
	}
	read := func(c *websocket.Conn, typ string, cond func(map[string]any) bool) map[string]any {
		t.Helper()
		c.SetReadDeadline(time.Now().Add(4 * time.Second))
		for {
			var m map[string]any
			if e := c.ReadJSON(&m); e != nil {
				t.Fatalf("waiting %s: %v", typ, e)
			}
			if m["t"] == typ && (cond == nil || cond(m)) {
				return m
			}
		}
	}
	first, mux := start()
	a := dial(first, at, "a-first", "char-a", "", "", "")
	b := dial(first, bt, "b-first", "char-b", "", "", "")
	read(a, "welcome", nil)
	read(b, "welcome", nil)
	send(a, map[string]any{"t": "partyInvite", "id": bid})
	read(b, "partyAsk", nil)
	send(b, map[string]any{"t": "partyReply", "ok": true})
	read(a, "party", nil)
	send(a, map[string]any{"t": "partyGo", "trip": map[string]any{"stage": stage}})
	read(b, "partyCheck", nil)
	send(b, map[string]any{"t": "partyReady", "ok": true})
	read(b, "partyStart", nil)
	group := read(a, "partyStart", nil)["trip"].(map[string]any)["gk"].(string)
	t.Cleanup(func() {
		db.Exec("DELETE FROM party_durable_rooms WHERE group_key=?", group)
		db.Exec("DELETE FROM op_group_drop_runs WHERE group_key=?", group)
	})
	a.Close()
	b.Close()
	for token, key := range map[string]string{at: "a", bt: "b"} {
		call(mux, token, "/api/run", map[string]any{"stage": stage, "party": group, "sl": stage != arenaStage, "char": "char-" + key, "key": "run-" + key}, 200)
	}
	a = dial(first, at, "a-first", "char-a", group, "run-a", "")
	read(a, "runWelcome", nil)
	b = dial(first, bt, "b-first", "char-b", group, "run-b", "")
	read(b, "runWelcome", nil)
	observe := func(mux *http.ServeMux) map[string]any {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			raw := bytes.NewBufferString(`{"char":"char-b"}`)
			q := httptest.NewRequest("POST", "/api/party/resume", raw)
			q.Header.Set("x-session", bt)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, q)
			if w.Code == 200 {
				var out map[string]any
				json.Unmarshal(w.Body.Bytes(), &out)
				return out
			}
			if w.Code != 404 {
				t.Fatalf("checkpoint lookup: %d %s", w.Code, w.Body.String())
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatal("checkpoint not persisted")
		return nil
	}
	send(b, map[string]any{"t": "checkpoint", "d": map[string]any{"rk": "run-b", "v": 1, "stage": stage, "player": map[string]int{"x": 23, "y": 45}, "time": 75}})
	observe(mux)
	call(mux, outsider, "/api/party/resume", map[string]any{"char": "char-b"}, 404)
	call(mux, bt, "/api/party/resume", map[string]any{"char": "char-a", "group": group, "claim": true}, 404)
	claim := func(mux *http.ServeMux) string {
		return call(mux, bt, "/api/party/resume", map[string]any{"char": "char-b", "group": group, "claim": true}, 200)["ticket"].(string)
	}
	handoff := dial(first, bt, "b-second", "char-b", group, "run-b", claim(mux))
	read(handoff, "runWelcome", nil)
	b.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		var m any
		e := b.ReadJSON(&m)
		if e != nil {
			if !websocket.IsCloseError(e, 4409) {
				t.Fatalf("old writer close: %v", e)
			}
			break
		}
	}
	old := dial(first, bt, "b-first", "char-b", group, "run-b", "")
	var junk any
	old.SetReadDeadline(time.Now().Add(3 * time.Second))
	if e := old.ReadJSON(&junk); !websocket.IsCloseError(e, 4409) {
		t.Fatalf("old device re-acquired ownership: %v", e)
	}
	a.Close()
	handoff.Close()
	first.Close()
	// A new hub represents server restart: no original peers, host, lobby, or witness.
	second, mux := start()
	saved := observe(mux)
	if saved["snap"].(map[string]any)["time"] != float64(75) {
		t.Fatalf("wrong checkpoint: %v", saved)
	}
	proof := saved["proof"].(map[string]any)
	if proof["sl"] != (stage != arenaStage) || stage == arenaStage && (proof["seed"] != nil || proof["cap"] != nil) {
		t.Fatalf("bad mode: %v", proof)
	}
	lobby := dial(second, bt, "b-third", "char-b", "", "", "")
	read(lobby, "welcome", nil)
	p := read(lobby, "party", func(m map[string]any) bool { return m["p"] != nil })["p"].(map[string]any)
	if len(p["members"].([]any)) != 2 || p["gk"] != group || p["leader"] != float64(aid) {
		t.Fatalf("roster after restart: %v", p)
	}
	lobby.Close()
	restored := dial(second, bt, "b-third", "char-b", group, "run-b", claim(mux))
	welcome := read(restored, "runWelcome", nil)
	if welcome["recoverWorld"] != true || welcome["host"] != float64(bid) || len(welcome["mates"].([]any)) != 0 {
		t.Fatalf("only former replica must bootstrap: %v", welcome)
	}
	send(restored, map[string]any{"t": "run", "d": map[string]any{"k": "over", "win": false}})
	for until := time.Now().Add(3 * time.Second); ; {
		var ended bool
		if err := db.QueryRow("SELECT ended_at IS NOT NULL FROM party_durable_rooms WHERE group_key=?", group).Scan(&ended); err != nil {
			t.Fatal(err)
		}
		if ended {
			break
		}
		if time.Now().After(until) {
			t.Fatal("terminal not persisted")
		}
		time.Sleep(10 * time.Millisecond)
	}
	call(mux, bt, "/api/party/resume", map[string]any{"char": "char-b"}, 404)
}
