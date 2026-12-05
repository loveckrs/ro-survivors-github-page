package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestLobbyCountsAndProtocol(t *testing.T) {
	if n, ok := parseLobbyWorld(""); n != 1 || !ok {
		t.Fatalf("default world = %d, %v", n, ok)
	}
	for _, v := range []string{"0", "10", "../../other", "1.5"} {
		if _, ok := parseLobbyWorld(v); ok {
			t.Fatalf("bad world accepted: %q", v)
		}
	}
	for _, v := range []any{float64(0), float64(81), float64(2.5), "2"} {
		if _, ok := readLobbyChannel(v); ok {
			t.Fatalf("bad channel accepted: %v", v)
		}
	}
	if got := lobbyChannelCapacity(12); got != 100 {
		t.Fatalf("expanded channel capacity = %d", got)
	}
	p := &lobbyPeer{id: 1}
	rooms := map[lobbyRoom]map[*lobbyPeer]bool{{1, 4}: {p: true}, {2, 1}: {p: true}}
	a := lobbyChannelRoster(rooms, 1)
	if len(a) != 4 || a[0] != [2]int{1, 0} || a[3] != [2]int{4, 1} {
		t.Fatalf("world leakage or wrong count: %v", a)
	}
	b := lobbyList(rooms)
	if b[0]["players"] != 1 || b[1]["players"] != 1 || b[2]["players"] != 0 || b[0]["state"] != "normal" {
		t.Fatalf("bad lobby list: %v", b)
	}
}

func TestMariaDBLobbyProtocol(t *testing.T) {
	db := testDB(t)
	idA, tokA := testAccount(t, db, 4, 0)
	idB, tokB := testAccount(t, db, 4, 0)
	_, tokC := testAccount(t, db, 4, 0)
	accountName := func(id uint64) string {
		t.Helper()
		var name string
		if e := db.QueryRow("SELECT name FROM accounts WHERE id=?", id).Scan(&name); e != nil {
			t.Fatal(e)
		}
		return name
	}
	nameA, nameB := accountName(idA), accountName(idB)
	testExec(t, db, "INSERT INTO friends(user_id,friend_id,user_name,friend_name) VALUES(?,?,?,?)", idA, idB, nameA, nameB)
	mux := http.NewServeMux()
	multiplayerRoutes(mux, db, newRunHub(db))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	connect := func(tok, world, key string) *websocket.Conn {
		t.Helper()
		u := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?l=" + world
		c, _, e := websocket.DefaultDialer.Dial(u, nil)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { c.Close() })
		if e = c.WriteJSON(map[string]any{"t": "hello", "token": tok, "key": key, "look": map[string]any{"job": "mage"}}); e != nil {
			t.Fatal(e)
		}
		return c
	}
	read := func(c *websocket.Conn, want string) map[string]any {
		t.Helper()
		c.SetReadDeadline(time.Now().Add(4 * time.Second))
		for {
			var m map[string]any
			if e := c.ReadJSON(&m); e != nil {
				t.Fatalf("read %s: %v", want, e)
			}
			if m["t"] == want {
				return m
			}
		}
	}
	send := func(c *websocket.Conn, m map[string]any) {
		t.Helper()
		if e := c.WriteJSON(m); e != nil {
			t.Fatal(e)
		}
	}
	ca := connect(tokA, "1", "a")
	if v := read(ca, "welcome")["channel"]; v != float64(1) {
		t.Fatalf("wrong numeric channel: %v", v)
	}
	cb := connect(tokB, "2", "b")
	if got := len(read(cb, "welcome")["players"].([]any)); got != 0 {
		t.Fatal("other world leaked")
	}
	cc := connect(tokC, "1", "c")
	read(cc, "welcome")
	resp, e := http.Get(srv.URL + "/api/lobbies")
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	var list struct {
		Lobbies []struct {
			ID      int
			Up      bool
			Players int
			State   string
		}
	}
	if e = json.NewDecoder(resp.Body).Decode(&list); e != nil {
		t.Fatal(e)
	}
	if len(list.Lobbies) != 9 || list.Lobbies[0].Players != 2 || list.Lobbies[1].Players != 1 || !list.Lobbies[0].Up {
		t.Fatalf("wrong lobby totals: %#v", list)
	}
	send(ca, map[string]any{"t": "channels"})
	if roster := read(ca, "channels"); roster["me"] != float64(1) || roster["c"].([]any)[0].([]any)[1] != float64(2) {
		t.Fatalf("wrong roster: %v", roster)
	}
	send(ca, map[string]any{"t": "hop", "n": 2})
	if read(ca, "welcome")["channel"] != float64(2) {
		t.Fatal("did not change channel")
	}
	read(cc, "leave")
	send(ca, map[string]any{"t": "hop", "n": 3})
	if read(ca, "hopErr")["e"] != "fast" {
		t.Fatal("hop cooldown not applied")
	}
	send(ca, map[string]any{"t": "whisper", "to": nameB, "text": "private"})
	if read(cb, "whisper")["text"] != "private" {
		t.Fatal("cross-world whisper did not arrive")
	}
	send(ca, map[string]any{"t": "partyInviteFar", "name": nameB})
	if msg := read(cb, "partyAskFar"); msg["lb"] != float64(1) || msg["name"] != nameA {
		t.Fatalf("bad invite: %v", msg)
	}
	send(cb, map[string]any{"t": "partyReplyFar", "name": nameA, "ok": false})
	if read(ca, "partyErr")["why"] != "declined" {
		t.Fatal("decline not delivered")
	}
	send(ca, map[string]any{"t": "partyInviteFar", "name": nameB})
	read(cb, "partyAskFar")
	// The browser replaces its WebSocket when it accepts a cross-world invite.
	cn := connect(tokB, "1", "b")
	read(cn, "welcome")
	send(cn, map[string]any{"t": "partyJoinFar", "name": nameA})
	if a := read(ca, "party")["p"].(map[string]any); len(a["members"].([]any)) != 2 {
		t.Fatalf("missing cross-channel members: %v", a)
	}
	if b := read(cn, "party")["p"].(map[string]any); b["leader"] != float64(idA) {
		t.Fatalf("wrong leader: %v", b)
	}
	send(cn, map[string]any{"t": "chatLang", "ch": "cn", "on": true})
	send(cn, map[string]any{"t": "channels"})
	read(cn, "channels") // Wait for the preference update to finish.
	send(ca, map[string]any{"t": "chat", "ch": "cn", "text": "聊天頻道"})
	if m := read(cn, "chat"); m["ch"] != "cn" || m["text"] != "聊天頻道" {
		t.Fatalf("wrong language channel message: %v", m)
	}
	send(cn, map[string]any{"t": "chatLang", "ch": "cn", "on": false})
	send(cn, map[string]any{"t": "channels"})
	read(cn, "channels")
	send(ca, map[string]any{"t": "chat", "ch": "cn", "text": "not subscribed"})
	send(ca, map[string]any{"t": "chat", "ch": "party", "text": "party across channels"})
	if m := read(cn, "chat"); m["ch"] != "party" || m["text"] != "party across channels" {
		t.Fatalf("wrong delivery after unsubscribe: %v", m)
	}
	// Let WebSocket cleanup remove in-memory state before deleting DB test rows.
	ca.Close()
	cb.Close()
	cc.Close()
	cn.Close()
}
