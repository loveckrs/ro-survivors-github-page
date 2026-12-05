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

func TestLobbyChatLinkWire(t *testing.T) {
	if got := lobbyChatRefs("一般文字", []any{"unknown"}); got != nil {
		t.Fatal("plain chat should not look up items")
	}
	if got := lobbyChatRefs("[#1]", []any{"a", "b", "c", "d"}); got != nil {
		t.Fatal("accepted more than three links")
	}
	refs := lobbyChatRefs("看 [#2] [#3]", []any{"unused", float64(4001), map[string]any{"card": 4001}})
	if len(refs) != 3 || refs[0].uid != "" || refs[1].card != 4001 || refs[2].uid != "" || refs[2].card != 0 {
		t.Fatalf("reference list must preserve placeholder positions: %+v", refs)
	}
	save := tradeSave{Gear: []json.RawMessage{
		[]byte(`{"uid":"first","itemId":1104,"refine":3,"tier":2,"ilvl":25,"quality":2,"cards":[4001,null],"affixes":[{"stat":"str","value":2},{"stat":"invalid","value":1}],"jewels":["g.str.0",null,"invalid"],"owner":"private-owner"}`),
	}}
	gear := lobbyGearForChat(save, "first")
	if gear == nil || gear.Item != 1104 || gear.Quality != 2 || gear.Refine != 3 || gear.Level != 25 || len(gear.Cards) != 2 || gear.Cards[1] != 0 || len(gear.Affixes) != 1 || gear.Affixes[0].Stat != "str" {
		t.Fatalf("wrong tooltip data: %+v", gear)
	}
	if len(gear.Jewels) != 3 || gear.Jewels[0] != "g.str.0" || gear.Jewels[1] != "" || gear.Jewels[2] != "" {
		t.Fatalf("wrong validated jewels: %+v", gear.Jewels)
	}
	x, _ := json.Marshal(lobbyChatLink{Gear: gear})
	if bytes.Contains(x, []byte("private-owner")) || bytes.Contains(x, []byte("first")) || !bytes.Contains(x, []byte(`"g":{"itemId":1104`)) {
		t.Fatalf("wrong public wire data: %s", x)
	}
}

func TestMariaDBLobbyChatInventoryLinks(t *testing.T) {
	db := testDB(t)
	a, at := testAccount(t, db, 4, 0)
	b, bt := testAccount(t, db, 4, 0)
	seed := func(id uint64, uid string, cards string) {
		t.Helper()
		stash := `{"inventory":[{"uid":"` + uid + `","itemId":1104,"refine":3,"tier":2,"quality":2,"cards":[4002]}],"cards":` + cards + `,"kafra":0}`
		raw, _ := json.Marshal(map[string]string{"account.v1": stash})
		testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", raw, id)
	}
	seed(a, "original-gear-a", `{"4001":1}`)
	seed(b, "original-gear-b", `{"4002":1}`)
	var nameB string
	if err := db.QueryRow("SELECT name FROM accounts WHERE id=?", b).Scan(&nameB); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	multiplayerRoutes(mux, db, newRunHub(db))
	server := httptest.NewServer(mux)
	defer server.Close()
	type message struct {
		T     string
		Text  string
		Out   bool
		Links []*lobbyChatLink
	}
	read := func(c *websocket.Conn, want string) message {
		t.Helper()
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		for {
			var m message
			if e := c.ReadJSON(&m); e != nil {
				t.Fatal(e)
			}
			if m.T == want {
				return m
			}
		}
	}
	send := func(c *websocket.Conn, v any) {
		t.Helper()
		if e := c.WriteJSON(v); e != nil {
			t.Fatal(e)
		}
	}
	open := func(token string) *websocket.Conn {
		t.Helper()
		c, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws?l=1", nil)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { c.Close() })
		send(c, map[string]any{"t": "hello", "token": token, "look": map[string]string{"job": "swordsman"}})
		read(c, "welcome")
		return c
	}
	clientA, clientB := open(at), open(bt)
	verify := func(m message, wantOut bool) {
		t.Helper()
		if m.Out != wantOut || m.Text != "出售 [#1] 和 [#2]，另外 [#3]" || len(m.Links) != 3 ||
			m.Links[0] == nil || m.Links[0].Gear == nil || m.Links[0].Gear.Refine != 3 || m.Links[0].Gear.Cards[0] != 4002 ||
			m.Links[1] == nil || m.Links[1].Card != 4001 || m.Links[2] != nil {
			t.Fatalf("unexpected broadcast: %+v", m)
		}
	}
	msg := map[string]any{"t": "chat", "ch": "local", "text": "出售 [#1] 和 [#2]，另外 [#3]", "links": []any{"original-gear-a", 4001, "original-gear-b"}}
	send(clientA, msg)
	verify(read(clientA, "chat"), false)
	verify(read(clientB, "chat"), false)
	msg["t"], msg["to"] = "whisper", nameB
	send(clientA, msg)
	verify(read(clientA, "whisper"), true)
	verify(read(clientB, "whisper"), false)
	send(clientA, map[string]any{"t": "chat", "ch": "local", "text": "文字 [#1]"})
	if m := read(clientB, "chat"); m.Text != "文字 [#1]" || m.Links != nil {
		t.Fatalf("plain placeholder changed: %+v", m)
	}
}
