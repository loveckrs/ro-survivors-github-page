package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestMariaDBEndlessCommittedMailNotice(t *testing.T) {
	db := testDB(t)
	if err := endlessSchema(db); err != nil {
		t.Fatal(err)
	}
	if err := mailSchema(db); err != nil {
		t.Fatal(err)
	}
	a, ta := testAccount(t, db, 4, 0)
	b, tb := testAccount(t, db, 4, 0)
	raw, _ := json.Marshal(map[string]string{
		"characters.v1": `[{"id":"mailtower","name":"Tower Mail","job":"swordsman","promotion":"knight","level":35,"jobLevel":50,"mvpsDefeated":["mastering"],"stats":{"str":25},"talents":{},"look":{"gender":"m"},"equipped":{}}]`,
		"account.v1":    `{"inventory":[],"cards":{},"kafra":0}`,
	})
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id IN (?,?)", raw, a, b)
	mux := http.NewServeMux()
	multiplayerRoutes(mux, db, newRunHub(db))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	open := func(token string) *websocket.Conn {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws?l=1&endless=1", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		if err = c.WriteJSON(map[string]any{"t": "start", "token": token, "charId": "mailtower", "wave": 1, "engine": endlessEngine, "build": endlessBuild}); err != nil {
			t.Fatal(err)
		}
		_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
		var hello struct{ T string }
		if err = c.ReadJSON(&hello); err != nil || hello.T != "started" {
			t.Fatal("tower did not start", hello, err)
		}
		return c
	}
	socketA, socketB := open(ta), open(tb)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = arenaEnqueuePrize(context.Background(), tx, a); err != nil {
		t.Fatal(err)
	}
	if err = mailCommitDelivered(tx, a); err != nil {
		t.Fatal(err)
	}
	_ = socketA.SetReadDeadline(time.Now().Add(4 * time.Second))
	var event map[string]any
	if err = socketA.ReadJSON(&event); err != nil || len(event) != 1 || event["t"] != "mail" {
		t.Fatalf("unexpected notice: %v %v", event, err)
	}
	_ = socketB.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if err := socketB.ReadJSON(&event); err == nil {
		t.Fatal("unrelated tower account got mail event", event)
	}
	testExec(t, db, "UPDATE endless_local_runs SET started_at=UTC_TIMESTAMP(3)-INTERVAL 20 SECOND WHERE account_id=?", a)
	// A mail frame does not reset movement offsets or end the tower run.
	if err := socketA.WriteJSON(map[string]any{"t": "in", "at": 0, "runs": []int{0, 0, 30}, "from": 0, "checks": []string{"01234567"}}); err != nil {
		t.Fatal(err)
	}
	if err := socketA.WriteJSON(map[string]any{"t": "suspend", "cut": 30}); err != nil {
		t.Fatal(err)
	}
	_ = socketA.SetReadDeadline(time.Now().Add(4 * time.Second))
	event = nil
	if err = socketA.ReadJSON(&event); err != nil || event["t"] != "suspended" {
		t.Fatal("tower game protocol broken by notification", event, err)
	}
}
