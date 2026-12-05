package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/bcrypt"
)

func TestMariaDBModerationEnforcedAndNoticeVisible(t *testing.T) {
	db := testDB(t)
	if err := adminModerationSchema(db); err != nil {
		t.Fatal(err)
	}
	a, at := testAccount(t, db, 4, 0)
	b, bt := testAccount(t, db, 4, 0)
	t.Cleanup(func() { db.Exec("DELETE FROM moderation_notices WHERE id=1") })
	hash, err := bcrypt.GenerateFromPassword([]byte("fixture-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	testExec(t, db, "UPDATE accounts SET password_hash=? WHERE id=?", hash, a)
	var name string
	if err = db.QueryRow("SELECT name FROM accounts WHERE id=?", a).Scan(&name); err != nil {
		t.Fatal(err)
	}
	const adminHost = "127.0.0.1:50112"
	const adminSecret = "private-test-secret"
	service := (&localAdmin{db: db}).handler(adminHost, adminSecret)
	admin := func(path, body string) {
		t.Helper()
		req := httptest.NewRequest("POST", "http://"+adminHost+"/console/"+path, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:32301"
		req.Header.Set("Origin", "http://"+adminHost)
		req.Header.Set("Authorization", "Bearer "+adminSecret)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		service.ServeHTTP(w, req)
		if w.Code != 200 && w.Code != 204 {
			t.Fatalf("admin %s %d: %s", path, w.Code, w.Body)
		}
	}
	aid := strconv.FormatUint(a, 10)
	setRule := func(kind, body string) { admin("accounts/"+aid+"/"+kind, body) }
	mux := http.NewServeMux()
	g := newRunHub(db)
	accountRoutes(mux, db)
	multiplayerRoutes(mux, db, g)
	mux.HandleFunc("GET /status.json", publicNotice(db))
	mux.HandleFunc("POST /api/run", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, map[string]bool{"ok": true}) })
	mux.HandleFunc("POST /api/arena-prize", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, map[string]bool{"ok": true}) })
	h := publicGameGate(db, mux)
	request := func(method, path, token, raw string, status int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(raw))
		r.Header.Set("X-Session", token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, status, w.Body)
		}
		return w.Body.Bytes()
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	send := func(c *websocket.Conn, msg map[string]any) {
		t.Helper()
		if err := c.WriteJSON(msg); err != nil {
			t.Fatal(err)
		}
	}
	read := func(c *websocket.Conn, want string, limit time.Duration) map[string]any {
		t.Helper()
		_ = c.SetReadDeadline(time.Now().Add(limit))
		for {
			var m map[string]any
			if err := c.ReadJSON(&m); err != nil {
				t.Fatalf("wanted %s: %v", want, err)
			}
			if m["t"] == want {
				return m
			}
		}
	}
	connect := func(token, path string) *websocket.Conn {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		send(c, map[string]any{"t": "hello", "token": token, "run": path == "/ws-run", "look": map[string]any{"job": "mage"}})
		return c
	}
	warn, _ := json.Marshal(map[string]any{"state": "warn", "message": "十分鐘後例行維護", "reason": "測試", "at": time.Now().Add(10 * time.Minute).UnixMilli()})
	admin("notice", string(warn))
	if status := request("GET", "/status.json", "", "", 200); !bytes.Contains(status, []byte("十分鐘後例行維護")) {
		t.Fatal(string(status))
	}
	request("POST", "/api/run", bt, "{}", 200)
	admin("notice", `{"state":"maintenance","message":"維護中","reason":"測試"}`)
	request("POST", "/api/run", bt, "{}", 503)
	request("POST", "/api/arena-prize", bt, "{}", 200)
	request("GET", "/api/save", bt, "", 200)
	admin("notice", `{"state":"ok","message":"","reason":"測試完成"}`)

	setRule("mute", `{"reason":"驗證聊天規則","minutes":20}`)
	ca := connect(at, "/ws?l=1")
	cb := connect(bt, "/ws?l=1")
	read(ca, "welcome", 4*time.Second)
	read(cb, "welcome", 4*time.Second)
	for _, m := range []map[string]any{{"t": "chat", "ch": "local", "text": "測試"}, {"t": "whisper", "to": "target", "text": "測試"}, {"t": "tradeChat", "text": "測試"}} {
		send(ca, m)
		got := read(ca, "chatErr", 4*time.Second)
		if got["e"] != "muted" || got["until"].(float64) <= float64(time.Now().UnixMilli()) {
			t.Fatal(got)
		}
	}
	group := testKey(t)
	if !g.create(group, b, map[uint64]bool{a: true, b: true}) {
		t.Fatal("test room")
	}
	ra := connect(at, "/ws-run")
	rb := connect(bt, "/ws-run")
	read(ra, "runWelcome", 4*time.Second)
	read(rb, "runWelcome", 4*time.Second)
	send(ra, map[string]any{"t": "chat", "text": "隊伍測試"})
	if got := read(ra, "chatErr", 4*time.Second); got["e"] != "muted" {
		t.Fatal(got)
	}
	setRule("unmute", `{"reason":"解除測試","minutes":0}`)
	time.Sleep(3100 * time.Millisecond) // writer/policy caches hold for at most three seconds.
	send(ca, map[string]any{"t": "chat", "ch": "local", "text": "已恢復"})
	if got := read(cb, "chat", 4*time.Second); got["text"] != "已恢復" {
		t.Fatal(got)
	}

	setRule("ban", `{"reason":"驗證封鎖規則","minutes":0}`)
	request("GET", "/api/save", at, "", 403)
	login, _ := json.Marshal(map[string]string{"name": name, "password": "fixture-password"})
	if body := request("POST", "/api/login", "", string(login), 403); !bytes.Contains(body, []byte(`"banned"`)) {
		t.Fatal(string(body))
	}
	_ = ca.SetReadDeadline(time.Now().Add(7 * time.Second))
	for {
		_, _, err := ca.ReadMessage()
		if err == nil {
			continue
		}
		if !websocket.IsCloseError(err, publicBannedClose) {
			t.Fatal("expected original banned close:", err)
		}
		break
	}
	setRule("unban", `{"reason":"解除測試","minutes":0}`)
	request("GET", "/api/save", at, "", 200)
	request("POST", "/api/login", "", string(login), 200)
}

func TestMariaDBMailPushLobbyAndRun(t *testing.T) {
	db := testDB(t)
	if err := mailSchema(db); err != nil {
		t.Fatal(err)
	}
	a, at := testAccount(t, db, 4, 0)
	b, bt := testAccount(t, db, 4, 0)
	g := newRunHub(db)
	if !g.create(testKey(t), a, map[uint64]bool{a: true, b: true}) {
		t.Fatal("test room")
	}
	mux := http.NewServeMux()
	multiplayerRoutes(mux, db, g)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	open := func(token, path, want string) *websocket.Conn {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		if err = c.WriteJSON(map[string]any{"t": "hello", "token": token, "run": path == "/ws-run", "look": map[string]any{"job": "mage"}}); err != nil {
			t.Fatal(err)
		}
		until := time.Now().Add(4 * time.Second)
		for {
			_ = c.SetReadDeadline(until)
			var msg struct{ T string }
			if err = c.ReadJSON(&msg); err != nil {
				t.Fatal(err)
			}
			if msg.T == want {
				return c
			}
		}
	}
	l := open(at, "/ws?l=1", "welcome")
	run := open(bt, "/ws-run", "runWelcome")
	post := func(id uint64) {
		t.Helper()
		tx, e := db.Begin()
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback()
		if _, e = arenaEnqueuePrize(context.Background(), tx, id); e != nil {
			t.Fatal(e)
		}
		if e = mailCommitDelivered(tx, id); e != nil {
			t.Fatal(e)
		}
	}
	post(a)
	readMail := func(c *websocket.Conn) {
		t.Helper()
		_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
		for {
			var raw map[string]any
			if err := c.ReadJSON(&raw); err != nil {
				t.Fatal("mail notice absent", err)
			}
			if raw["t"] == "mail" {
				if len(raw) != 1 {
					t.Fatal("notification leaked mailbox contents", raw)
				}
				return
			}
		}
	}
	readMail(l)
	post(b)
	readMail(run)
}
