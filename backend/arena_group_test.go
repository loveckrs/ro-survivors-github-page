package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func groupArenaFixturePackets(t *testing.T) ([]byte, []byte) {
	t.Helper()
	var spawn [][]any
	var dead []uint64
	for i, boss := range arenaBosses {
		id := uint64(100 + i)
		spawn = append(spawn, []any{id, boss, 0, 500000, 40, 50, 500000})
		dead = append(dead, id)
	}
	n, _ := json.Marshal(map[string]any{"k": "mobs", "n": spawn, "d": []int{}, "g": []int{}})
	d, _ := json.Marshal(map[string]any{"k": "mobs", "n": [][]any{}, "d": dead, "g": []int{}})
	return n, d
}

func TestGroupArenaWitnessNeedsFullDeckAndRealRoom(t *testing.T) {
	spawn, dead := groupArenaFixturePackets(t)
	start := time.Now()
	players := map[uint64]*runPeer{1: {}, 2: {}, 3: {}}
	tracker := func() arenaGroupWitness {
		r := arenaGroupWitness{registered: map[uint64]string{1: "host", 2: "peer", 3: "idle"}}
		zero := 0.0
		r.goSince(start, &zero)
		r.playedAt(1, start.Add(2*time.Second))
		r.playedAt(2, start.Add(2*time.Second))
		return r
	}
	b := tracker()
	b.observe(start.Add(time.Second), spawn)
	b.observe(start.Add(65*time.Second), dead)
	if b.finish("room", 1, start.Add(66*time.Second), players, true).cleared {
		t.Fatal("accepted early or unobserved boss spawn")
	}
	b = tracker()
	b.observe(start.Add(60*time.Second), spawn)
	// Taking over preserves real kills, never accepts the previous host's IDs as new proof.
	b.hostChanged()
	b.observe(start.Add(65*time.Second), dead)
	if b.finish("room", 1, start.Add(66*time.Second), players, true).cleared {
		t.Fatal("stale host entity ids counted")
	}
	b = tracker()
	b.observe(start.Add(60*time.Second), spawn)
	b.observe(start.Add(65*time.Second), dead)
	if result := b.finish("room", 1, start.Add(66*time.Second), players, false); result.cleared {
		t.Fatal("a defeated team was treated as a win")
	}
	b = tracker()
	b.observe(start.Add(60*time.Second), spawn)
	b.observe(start.Add(65*time.Second), dead)
	if result := b.finish("room", 1, start.Add(66*time.Second), players, true); !result.cleared || len(result.members) != 2 {
		t.Fatalf("expected all bosses defeated and idle account excluded: %+v", result)
	}
	if again := b.finish("room", 1, start.Add(67*time.Second), players, true); again != nil {
		t.Fatal("terminal event was not immutable")
	}
}

func TestMariaDBGroupArenaReceiptsMailOnce(t *testing.T) {
	db := testDB(t)
	for _, schema := range []func(*sql.DB) error{arenaSchema, arenaGroupSchema, mailSchema} {
		if err := schema(db); err != nil {
			t.Fatal(err)
		}
	}
	a, at := testAccount(t, db, 4, 0)
	b, bt := testAccount(t, db, 4, 0)
	_, ct := testAccount(t, db, 4, 0)
	group := testKey(t)
	t.Cleanup(func() { db.Exec("DELETE FROM arena_group_finishes WHERE group_key=?", group) })
	g := newRunHub(db)
	if !g.create(group, a, map[uint64]bool{a: true, b: true}, map[string]any{"stage": arenaStage}) {
		t.Fatal("room creation failed")
	}
	mux := http.NewServeMux()
	gameRoutes(mux, db, g)
	endlessRoutes(mux, db)
	multiplayerRoutes(mux, db, g)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	call := func(token, path string, payload any, status int, target any) {
		t.Helper()
		raw, _ := json.Marshal(payload)
		r := httptest.NewRequest("POST", path, bytes.NewReader(raw))
		r.Header.Set("X-Session", token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s => %d want %d: %s", path, w.Code, status, w.Body)
		}
		if target != nil {
			if e := json.Unmarshal(w.Body.Bytes(), target); e != nil {
				t.Fatal(e)
			}
		}
	}
	keyA, keyB := testKey(t), testKey(t)
	register := func(token, key string, status int) {
		t.Helper()
		call(token, "/api/run", map[string]any{"key": key, "char": "fixture", "stage": arenaStage, "party": group}, status, nil)
	}
	register(at, keyA, 200)
	register(bt, keyB, 200)
	register(ct, "nonmember", 403)
	register(at, "replaced-run", 409)

	read := func(w *websocket.Conn, want string) {
		t.Helper()
		_ = w.SetReadDeadline(time.Now().Add(4 * time.Second))
		for {
			var m struct{ T string }
			if e := w.ReadJSON(&m); e != nil {
				t.Fatalf("read %s: %v", want, e)
			}
			if m.T == want {
				return
			}
		}
	}
	connect := func(token string) *websocket.Conn {
		t.Helper()
		w, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws-run", nil)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { w.Close() })
		if e = w.WriteJSON(map[string]any{"t": "hello", "run": true, "token": token, "look": map[string]any{"job": "mage"}}); e != nil {
			t.Fatal(e)
		}
		read(w, "runWelcome")
		return w
	}
	send := func(w *websocket.Conn, data any) {
		t.Helper()
		if err := w.WriteJSON(map[string]any{"t": "run", "d": data}); err != nil {
			t.Fatal(err)
		}
	}
	host, peer := connect(at), connect(bt)
	send(host, map[string]any{"k": "go", "secs": 5})
	read(peer, "run")
	// Advance only the test clock so the encounter still crosses the original
	// first-minute gate. All Arena packets go through the production websocket.
	g.mu.Lock()
	g.rooms[group].arena.started = time.Now().Add(-61 * time.Second)
	g.mu.Unlock()
	send(host, map[string]any{"k": "me", "hp": 100, "mhp": 100})
	read(peer, "run")
	send(peer, map[string]any{"k": "me", "hp": 100, "mhp": 100})
	read(host, "run")
	// Do not trust a non-host packet to drive the encounter.
	spawn, dead := groupArenaFixturePackets(t)
	send(peer, json.RawMessage(dead))
	send(host, json.RawMessage(spawn))
	read(peer, "run")
	send(host, json.RawMessage(dead))
	read(peer, "run")

	kills := map[string]int{}
	for _, boss := range arenaBosses {
		kills[boss] = 1
	}
	claim := func(token, key string, ks map[string]int, code int) arenaReply {
		t.Helper()
		p := map[string]any{"key": key}
		if ks != nil {
			p["kills"] = ks
		}
		var out arenaReply
		call(token, "/api/arena-prize", p, code, &out)
		return out
	}
	if got := claim(at, keyA, kills, 200); got.Got != nil || !got.Queued {
		t.Fatalf("unsealed room awarded: %+v", got)
	}
	send(host, map[string]any{"k": "over", "win": true})
	read(peer, "run")
	deadline := time.Now().Add(4 * time.Second)
	for {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM arena_group_finishes WHERE group_key=? AND cleared=1", group).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("game relay did not seal a valid finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	claim(ct, keyA, kills, 501)
	if got := claim(at, keyA, kills, 200); got.Got != nil || !got.Queued {
		t.Fatalf("single-account confirmation paid: %+v", got)
	}
	delete(kills, "high_orc")
	claim(bt, keyB, kills, 400)
	kills["high_orc"] = 1
	if got := claim(bt, keyB, kills, 200); got.Got == nil || *got.Got != 1 {
		t.Fatalf("peer not awarded: %+v", got)
	}
	if got := claim(at, keyA, nil, 200); got.Got == nil || *got.Got != 1 {
		t.Fatalf("host not awarded: %+v", got)
	}
	wg := sync.WaitGroup{}
	for _, test := range []struct {
		id  uint64
		key string
	}{{a, keyA}, {b, keyB}, {a, keyA}, {b, keyB}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := arenaPrize(context.Background(), db, test.id, arenaRequest{Key: test.key})
			if err != nil || got.Got == nil || *got.Got != 1 {
				t.Errorf("repeated claim: %+v %v", got, err)
			}
		}()
	}
	wg.Wait()
	for _, id := range []uint64{a, b} {
		var count int
		var raw []byte
		if err := db.QueryRow("SELECT COUNT(*),MAX(attachment) FROM game_mail WHERE account_id=?", id).Scan(&count, &raw); err != nil || count != 1 {
			t.Fatal("wrong number of mails", count, err)
		}
		var packet mailAttachment
		if err := json.Unmarshal(raw, &packet); err != nil || packet.Cards[arenaPrizeCard] != 1 || !packet.Bound {
			t.Fatal("invalid Arena prize mail", string(raw), err)
		}
	}
}

func TestMariaDBGroupArenaSharesSoloPrizeLedger(t *testing.T) {
	db := testDB(t)
	if err := arenaSchema(db); err != nil {
		t.Fatal(err)
	}
	if err := arenaGroupSchema(db); err != nil {
		t.Fatal(err)
	}
	if err := mailSchema(db); err != nil {
		t.Fatal(err)
	}
	a, _ := testAccount(t, db, 4, 0)
	b, _ := testAccount(t, db, 4, 0)
	g, ka, kb, solo := testKey(t), testKey(t), testKey(t), testKey(t)
	t.Cleanup(func() { db.Exec("DELETE FROM arena_group_finishes WHERE group_key=?", g) })
	eligible := map[uint64]string{a: ka, b: kb}
	persistGroupArena(db, &arenaGroupFinish{key: g, host: a, members: eligible, cleared: true})
	testExec(t, db, "INSERT INTO arena_prizes(account_id,run_key,mail_id) VALUES(?,?,?)", a, solo, 0)
	kills := map[string]int{}
	for _, boss := range arenaBosses {
		kills[boss] = 1
	}
	ctx := context.Background()
	if r, e := arenaGroupPrize(ctx, db, g, a, arenaRequest{Key: ka, Kills: kills}); e != nil || !r.Queued {
		t.Fatal(r, e)
	}
	if r, e := arenaGroupPrize(ctx, db, g, b, arenaRequest{Key: kb, Kills: kills}); e != nil || r.Got == nil || *r.Got != 1 {
		t.Fatal(r, e)
	}
	if r, e := arenaGroupPrize(ctx, db, g, a, arenaRequest{Key: ka}); e != nil || r.Got == nil || *r.Got != 0 {
		t.Fatal(r, e)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM game_mail WHERE account_id=?", a).Scan(&count); err != nil || count != 0 {
		t.Fatal("second prize allowed", count, err)
	}
}
