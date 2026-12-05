package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func setupMailPushTest(t *testing.T) *sql.DB {
	t.Helper()
	db := testDB(t)
	for _, setup := range []func(*sql.DB) error{arenaSchema, arenaGroupSchema, mailSchema, adminModerationSchema} {
		if err := setup(db); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func requireMailPush(t *testing.T, inbox <-chan struct{}) {
	t.Helper()
	select {
	case <-inbox:
	default:
		t.Fatal("missing signal for newly committed mail")
	}
}

func rejectMailPush(t *testing.T, inbox <-chan struct{}) {
	t.Helper()
	select {
	case <-inbox:
		t.Fatal("unexpected mailbox signal")
	default:
	}
}

func TestMariaDBMailPushIgnoresRolledBackDelivery(t *testing.T) {
	db := setupMailPushTest(t)
	a, _ := testAccount(t, db, 4, 0)
	inbox, stop := mailPushSubscribe(a)
	defer stop()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = arenaEnqueuePrize(ctx, tx, a); err != nil {
		t.Fatal(err)
	}
	rejectMailPush(t, inbox)
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err = mailCommitDelivered(tx, a); !errors.Is(err, sql.ErrTxDone) {
		t.Fatalf("expected failed commit: %v", err)
	}
	rejectMailPush(t, inbox)
	view, err := readMail(ctx, db, a)
	if err != nil || len(view.Mail) != 0 {
		t.Fatalf("rolled back message became readable: %+v %v", view, err)
	}

	// Cancellation is idempotent and a later delivery must not signal the
	// disconnected channel even when the account's next connection exists.
	stop()
	stop()
	next, end := mailPushSubscribe(a)
	defer end()
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = arenaEnqueuePrize(ctx, tx, a); err != nil {
		t.Fatal(err)
	}
	if err = mailCommitDelivered(tx, a); err != nil {
		t.Fatal(err)
	}
	requireMailPush(t, next)
	rejectMailPush(t, inbox)
}

func TestMariaDBSoloMailPushOnlyForNewAward(t *testing.T) {
	db := setupMailPushTest(t)
	a, _ := testAccount(t, db, 4, 0)
	b, _ := testAccount(t, db, 4, 0)
	inbox, stop := mailPushSubscribe(a)
	defer stop()
	other, stopOther := mailPushSubscribe(b)
	defer stopOther()

	key := testKey(t)
	testExec(t, db, `INSERT INTO arena_runs(account_id,run_key,char_id,seed,bank,snapshot,contexts,state,lease)
	 VALUES(?,?,'fixture',1,0,'{}','{}','working',1)`, a, key)
	replay := arenaTestReplay()
	job := arenaJob{Owner: a, Key: key, Lease: 1, Data: arenaEnvelope{Replay: replay}}
	proof := arenaPlayback{Won: true, Ticks: replay.Ticks, Checks: replay.Checks, Kills: map[string]int{}}
	for _, boss := range arenaBosses {
		proof.Kills[boss] = 1
	}
	ctx := context.Background()
	if err := arenaFinishJob(ctx, db, job, proof, nil); err != nil {
		t.Fatal(err)
	}
	requireMailPush(t, inbox)
	rejectMailPush(t, other)
	if view, err := readMail(ctx, db, a); err != nil || view.Unread != 1 || view.Pending != 1 {
		t.Fatalf("mail not readable after notification: %+v %v", view, err)
	}
	if err := arenaFinishJob(ctx, db, job, proof, nil); err != nil {
		t.Fatal(err)
	}
	rejectMailPush(t, inbox)
	rejectMailPush(t, other)
}

func TestMariaDBGroupMailPushAuthenticatedLobby(t *testing.T) {
	db := setupMailPushTest(t)
	a, at := testAccount(t, db, 4, 0)
	b, bt := testAccount(t, db, 4, 0)
	_, ct := testAccount(t, db, 4, 0)
	group, ka, kb := testKey(t), testKey(t), testKey(t)
	t.Cleanup(func() { _, _ = db.Exec("DELETE FROM arena_group_finishes WHERE group_key=?", group) })
	persistGroupArena(db, &arenaGroupFinish{key: group, host: a, members: map[uint64]string{a: ka, b: kb}, cleared: true})

	mux := http.NewServeMux()
	runs := newRunHub(db)
	gameRoutes(mux, db, runs)
	multiplayerRoutes(mux, db, runs)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	read := func(c *websocket.Conn, until time.Time, kind string) (map[string]json.RawMessage, error) {
		if err := c.SetReadDeadline(until); err != nil {
			return nil, err
		}
		for {
			var m map[string]json.RawMessage
			if err := c.ReadJSON(&m); err != nil {
				return nil, err
			}
			if string(m["t"]) == `"`+kind+`"` {
				return m, nil
			}
		}
	}
	connect := func(token string) *websocket.Conn {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		if err = c.WriteJSON(map[string]string{"t": "hello", "token": token}); err != nil {
			t.Fatal(err)
		}
		if _, err = read(c, time.Now().Add(3*time.Second), "welcome"); err != nil {
			t.Fatal(err)
		}
		return c
	}
	as, bs, cs := connect(at), connect(bt), connect(ct)
	unauth, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer unauth.Close()
	if err = unauth.WriteJSON(map[string]any{"t": "hello", "token": "invalid", "id": a}); err != nil {
		t.Fatal(err)
	}
	if err = unauth.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err = unauth.ReadMessage(); !websocket.IsUnexpectedCloseError(err) {
		t.Fatalf("unauthenticated socket was not closed: %v", err)
	}
	// Clients cannot request a fanout themselves.
	if err := cs.WriteJSON(map[string]any{"t": "mail", "id": a}); err != nil {
		t.Fatal(err)
	}
	kills := map[string]int{}
	for _, boss := range arenaBosses {
		kills[boss] = 1
	}
	ctx := context.Background()
	if v, err := arenaGroupPrize(ctx, db, group, a, arenaRequest{Key: ka, Kills: kills}); err != nil || !v.Queued {
		t.Fatalf("single confirmation: %+v %v", v, err)
	}
	if v, err := arenaGroupPrize(ctx, db, group, b, arenaRequest{Key: kb, Kills: kills}); err != nil || v.Got == nil || *v.Got != 1 {
		t.Fatalf("group award: %+v %v", v, err)
	}
	for _, player := range []struct {
		conn  *websocket.Conn
		token string
	}{{as, at}, {bs, bt}} {
		m, err := read(player.conn, time.Now().Add(3*time.Second), "mail")
		if err != nil || len(m) != 1 {
			t.Fatalf("expected only t:mail in the signal: %+v %v", m, err)
		}
		r := httptest.NewRequest(http.MethodGet, "/api/mail", nil)
		r.Header.Set("X-Session", player.token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var view mailView
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.Unread != 1 || view.Pending != 1 {
			t.Fatalf("expected already-committed recipient mailbox: %d %s", w.Code, w.Body.String())
		}
	}
	if _, err := arenaGroupPrize(ctx, db, group, a, arenaRequest{Key: ka, Kills: kills}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*websocket.Conn{as, bs, cs} {
		m, err := read(c, time.Now().Add(150*time.Millisecond), "mail")
		var timed net.Error
		if !errors.As(err, &timed) || !timed.Timeout() {
			t.Fatalf("expected neither duplicate nor cross-account notification: %+v %v", m, err)
		}
	}
}
