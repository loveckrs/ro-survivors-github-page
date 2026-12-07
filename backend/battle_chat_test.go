package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestMariaDBBattleChatUsesPlazaWithoutMapPresence(t *testing.T) {
	db := testDB(t)
	battleID, battleToken := testAccount(t, db, 4, 0)
	townID, townToken := testAccount(t, db, 4, 0)
	_, newcomerToken := testAccount(t, db, 4, 0)
	mux := http.NewServeMux()
	runs := newRunHub(db)
	multiplayerRoutes(mux, db, runs)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	write := func(c *websocket.Conn, m map[string]any) {
		t.Helper()
		if err := c.WriteJSON(m); err != nil {
			t.Fatal(err)
		}
	}
	read := func(c *websocket.Conn, kind string) map[string]any {
		t.Helper()
		_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
		for {
			var m map[string]any
			if err := c.ReadJSON(&m); err != nil {
				t.Fatalf("%s: %v", kind, err)
			}
			if m["t"] == kind {
				return m
			}
		}
	}
	connect := func(token, key string, battle bool) (*websocket.Conn, map[string]any) {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws?l=1", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		write(c, map[string]any{"t": "hello", "token": token, "key": key, "battleChat": battle, "battleChannel": 1})
		return c, read(c, "welcome")
	}

	town, _ := connect(townToken, "town", false)
	_, plaza := connect(battleToken, "same-tab", false)
	read(town, "join")
	battle, welcome := connect(battleToken, "same-tab", true)
	read(town, "leave")
	if welcome["id"] != plaza["id"] || welcome["players"] != nil {
		t.Fatalf("unexpected combat welcome: %v", welcome)
	}
	res, err := http.Get(server.URL + "/api/lobbies")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var list struct{ Lobbies []struct{ Players int } }
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Lobbies) == 0 || list.Lobbies[0].Players != 1 {
		t.Fatalf("combat player occupies plaza: %s", data)
	}

	for _, ch := range []string{"local", "general", "trade"} {
		write(town, map[string]any{"t": "chat", "ch": ch, "text": "outside " + ch})
		if m := read(battle, "chat"); m["ch"] != ch || m["text"] != "outside "+ch {
			t.Fatalf("combat receive: %v", m)
		}
		read(town, "chat")
		write(battle, map[string]any{"t": "chat", "ch": ch, "text": "inside " + ch})
		if m := read(town, "chat"); m["ch"] != ch || m["text"] != "inside "+ch {
			t.Fatalf("plaza receive: %v", m)
		}
		if m := read(battle, "chat"); m["id"] != welcome["id"] {
			t.Fatalf("missing own echo: %v", m)
		}
	}
	write(battle, map[string]any{"t": "move", "x": 300.0})
	_, view := connect(newcomerToken, "new", false)
	if players, ok := view["players"].([]any); !ok || len(players) != 1 {
		t.Fatalf("combat avatar seen in plaza: %v", view)
	}
	_, _ = connect(battleToken, "same-tab", false)
	group := testKey(t)
	if !runs.create(group, battleID, map[uint64]bool{battleID: true, townID: true}) {
		t.Fatal("unable to start test party")
	}
	raw, _ := json.Marshal(map[string]string{"account.v1": `{"inventory":[],"cards":{"4001":1}}`})
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", raw, battleID)
	connectRun := func(token, key string) *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws-run", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		write(c, map[string]any{"t": "hello", "token": token, "key": key, "party": group, "run": true, "look": map[string]string{"job": "archer"}})
		read(c, "runWelcome")
		return c
	}
	a, b := connectRun(battleToken, "same-tab"), connectRun(townToken, "town")
	write(a, map[string]any{"t": "chat", "ch": "party", "text": "卡片 [#1]", "links": []any{4001}})
	for _, c := range []*websocket.Conn{a, b} {
		m := read(c, "chat")
		if m["ch"] != "party" || m["id"] != float64(battleID) || m["text"] != "卡片 [#1]" {
			t.Fatalf("unexpected party message: %v", m)
		}
		links, ok := m["links"].([]any)
		if !ok || len(links) != 1 || links[0] == nil || links[0].(map[string]any)["card"] != float64(4001) {
			t.Fatalf("missing checked card link: %v", m)
		}
	}

}
