package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestTradeRules(t *testing.T) {
	for q, need := range []int{2, 4, 8, 15, 25} {
		if tradeAffinityExempt(need-1, "gear", q, "") || !tradeAffinityExempt(need, "gear", q, "") {
			t.Fatalf("gear %d needs %d", q, need)
		}
	}
	for kind, need := range map[string]int{"normal": 12, "miniboss": 18, "mvp": 30} {
		if tradeAffinityExempt(need-1, "card", 0, kind) || !tradeAffinityExempt(need, "card", 0, kind) {
			t.Fatalf("%s needs %d", kind, need)
		}
	}
	if tradeAffinityExempt(30, "kafra", 0, "") || tradeAffinityExempt(30, "gear", 5, "") || tradeAffinityExempt(30, "card", 0, "unknown") {
		t.Fatal("unsupported exemptions")
	}
	for _, b := range []struct {
		a, b int64
		ok   bool
	}{{0, 0, true}, {1000, 900, true}, {899, 1000, false}, {0, 1, false}, {1100, 1000, true}} {
		if tradeBalanced(b.a, b.b) != b.ok {
			t.Fatal(b)
		}
	}
	if cardSale(4001) != 150 || cardSale(4266) != 3400 || cardSale(4128) != 9000 || cardSale(4010) != 203 {
		t.Fatal("card pricing drift")
	}
	if g := gearSale(tradePiece{Item: 2302, Quality: 2, Tier: 2, Refine: 8, Cards: []int{0, 0}, Affixes: []json.RawMessage{json.RawMessage("0")}}); g != 437 {
		t.Fatalf("gear price %d", g)
	}
	if gearSale(tradePiece{Item: 1101}) != 0 {
		t.Fatal("starter item has value")
	}
	if _, ok := parseTradeOffer(map[string]any{"kafra": -1}); ok {
		t.Fatal("negative amount accepted")
	}
	if _, ok := parseTradeOffer(map[string]any{"cards": [][]int{{4001, 1}, {4001, 2}}}); ok {
		t.Fatal("duplicate stack accepted")
	}
	if _, ok := parseTradeOffer(map[string]any{"ores": [][]int{{984, 1}}}); ok {
		t.Fatal("ore allowed")
	}
}

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("RO_TRADE_TEST_DSN")
	if dsn == "" {
		t.Skip("set RO_TRADE_TEST_DSN to a disposable MariaDB schema initialized with schema.sql and friends migrations")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err = db.Ping(); err != nil {
		t.Fatal(err)
	}
	if err = opSchema(db); err != nil {
		t.Fatal(err)
	}
	if err = tradeSchema(db); err != nil {
		t.Fatal(err)
	}
	return db
}
func testExec(t *testing.T, db *sql.DB, q string, args ...any) sql.Result {
	t.Helper()
	r, e := db.Exec(q, args...)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func testAccount(t *testing.T, db *sql.DB, days int, legacy int64) (uint64, string) {
	t.Helper()
	tok, e := opRandomUID()
	if e != nil {
		t.Fatal(e)
	}
	result := testExec(t, db, "INSERT INTO accounts(name,password_hash,created_at) VALUES(?, 'test', CURRENT_TIMESTAMP - INTERVAL ? DAY)", "trade-"+tok, days)
	id, _ := result.LastInsertId()
	t.Cleanup(func() { db.Exec("DELETE FROM accounts WHERE id=?", id) })
	total, _ := json.Marshal(map[string]any{"account.v1": fmt.Sprintf("{\"inventory\":[],\"cards\":{},\"kafra\":%d}", legacy)})
	testExec(t, db, "INSERT INTO account_saves(account_id,doc) VALUES(?,?)", id, total)
	h := sha256.Sum256([]byte(tok))
	testExec(t, db, "INSERT INTO sessions(token_hash,account_id,expires_at) VALUES(?,?,UTC_TIMESTAMP()+INTERVAL 1 DAY)", h[:], id)
	return uint64(id), tok
}
func testGrant(t *testing.T, db *sql.DB, id uint64, gear bool, cards []int) string {
	t.Helper()
	g := emptyGrant()
	uid := ""
	if gear {
		key, e := opRandomUID()
		if e != nil {
			t.Fatal(e)
		}
		uid = tradePrefix + key
		g.Gear = append(g.Gear, map[string]any{"uid": uid, "itemId": 2302, "quality": 0, "cards": []int{}})
	}
	g.Cards = append(g.Cards, cards...)
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, _, e = opApplyGrant(tx, id, g); e != nil {
		t.Fatal(e)
	}
	if e = recordTradeGrant(tx, id, g, nil); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	return uid
}
func testKey(t *testing.T) string {
	t.Helper()
	k, e := opRandomUID()
	if e != nil {
		t.Fatal(e)
	}
	return k
}
func testGet(t *testing.T, db *sql.DB, id uint64) (uint64, tradeSave, map[string]any) {
	t.Helper()
	rev, raw, view, e := tradeReadSave(context.Background(), db, id)
	if e != nil {
		t.Fatal(e)
	}
	save, e := parseTradeSave(raw)
	if e != nil {
		t.Fatal(e)
	}
	return rev, save, view
}
func TestMariaDBTradeAtomic(t *testing.T) {
	db := testDB(t)
	a, _ := testAccount(t, db, 4, 100)
	b, _ := testAccount(t, db, 4, 100)
	y, _ := testAccount(t, db, 2, 0)
	if e := tradeAccountChecks(context.Background(), db, a, y); tradeWhy(e, a) != "youngThem" {
		t.Fatal(e)
	}
	uid := testGrant(t, db, a, true, []int{4001, 4266})
	sell := testGrant(t, db, b, true, []int{4001})
	out, e := tradeSell(context.Background(), db, b, []string{sell}, nil)
	if e != nil || out["gained"] != int64(20) {
		t.Fatalf("sell %v %v", out, e)
	}
	if _, e = tradeSell(context.Background(), db, b, []string{sell}, nil); !errors.Is(e, errTradeMissing) {
		t.Fatalf("sell twice: %v", e)
	}
	testExec(t, db, "INSERT INTO friends(user_id,friend_id,user_name,friend_name,affinity) VALUES(?,?, 'a','b',30)", a, b)
	x, z := emptyTradeOffer(), emptyTradeOffer()
	x.Gear = append(x.Gear, map[string]any{"uid": uid, "itemId": -1})
	x.Cards = [][]int{{4001, 1}, {4266, 1}}
	z.Kafra = 20
	if _, e = commitTrade(db, testKey(t), a, b, [2]tradeOfferData{x, z}, [2]int64{0, 200}); tradeWhy(e, a) != "balance" {
		t.Fatalf("expected rollback for unfair offer: %v", e)
	}
	z.Kafra = 0
	key := testKey(t)
	q, e := commitTrade(db, key, a, b, [2]tradeOfferData{x, z}, [2]int64{0, 0})
	if e != nil || q[0].Offer.Gear[0]["itemId"] != float64(2302) {
		t.Fatalf("did not use authoritative gear: %v %v", q, e)
	}
	r, sa, va := testGet(t, db, a)
	_, sb, vb := testGet(t, db, b)
	if len(sa.Gear) != 0 || len(sb.Gear) != 1 || sb.Cards[4001] != 2 || sb.Cards[4266] != 1 || len(vb["uids"].([]string)) != 0 || vb["cards"].(map[int]int64)[4001] != 2 || vb["cards"].(map[int]int64)[4266] != 1 || r != 2 {
		t.Fatalf("settlement state: %d %v %v %v %v", r, sa, va, sb, vb)
	}
	if _, e = commitTrade(db, key, a, b, [2]tradeOfferData{x, z}, [2]int64{0, 0}); e == nil {
		t.Fatal("repeated settlement succeeded")
	}
	if _, e = commitTrade(db, testKey(t), a, b, [2]tradeOfferData{z, x}, [2]int64{0, 0}); !errors.Is(e, errTradeMissing) {
		t.Fatalf("bound item offered again: %v", e)
	}
	x.Kafra = 101
	x.Gear = nil
	x.Cards = nil
	if _, _, _, e = tradePreview(db, a, b, [2]tradeOfferData{x, z}, false); !errors.Is(e, errTradeMissing) {
		t.Fatalf("legacy points offered: %v", e)
	}
	for i := 0; i < 4; i++ {
		testExec(t, db, "INSERT INTO trade_history(trade_id,account_lo,account_hi,trade_day) VALUES(?,?,?,UTC_DATE())", testKey(t), a, b)
	}
	if e = tradeAccountChecks(context.Background(), db, a, b); tradeWhy(e, a) != "limit" {
		t.Fatalf("quota: %v", e)
	}
}
func TestMariaDBTradeWebSocket(t *testing.T) {
	db := testDB(t)
	if err := tradeModeSchema(db); err != nil {
		t.Fatal(err)
	}
	testExec(t, db, "UPDATE trade_mode SET mode='original',generation=0 WHERE id=1")
	t.Cleanup(func() { db.Exec("UPDATE trade_mode SET mode='original',generation=0 WHERE id=1") })
	a, ta := testAccount(t, db, 4, 0)
	b, tb := testAccount(t, db, 4, 0)
	au := testGrant(t, db, a, true, nil)
	bu := testGrant(t, db, b, true, nil)
	mux := http.NewServeMux()
	multiplayerRoutes(mux, db, newRunHub(db))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	connect := func(token string) *websocket.Conn {
		c, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { c.Close() })
		if e = c.WriteJSON(map[string]string{"t": "hello", "token": token, "name": "tester"}); e != nil {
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
				t.Fatalf("%s: %v", want, e)
			}
			if m["t"] == want {
				return m
			}
			if m["t"] == "tradeEnd" {
				t.Fatalf("expected %s, got %v", want, m)
			}
		}
	}
	send := func(c *websocket.Conn, m map[string]any) {
		t.Helper()
		if e := c.WriteJSON(m); e != nil {
			t.Fatal(e)
		}
	}
	ca := connect(ta)
	read(ca, "welcome")
	cb := connect(tb)
	read(cb, "welcome")
	open := func() (string, float64) {
		send(ca, map[string]any{"t": "tradeReq", "id": b})
		read(cb, "tradeAsk")
		send(cb, map[string]any{"t": "tradeReply", "id": a, "ok": true})
		x, y := read(ca, "tradeOpen"), read(cb, "tradeOpen")
		tid := x["tid"].(string)
		if y["tid"] != tid {
			t.Fatal("trade IDs differ")
		}
		return tid, x["v"].(float64)
	}
	tid, _ := open()
	send(ca, map[string]any{"t": "tradeCancel", "tid": tid})
	read(ca, "tradeEnd")
	read(cb, "tradeEnd")
	open()
	switchMode := func(payload string) {
		w := httptest.NewRecorder()
		(&localAdmin{db: db}).setTradeMode(w, httptest.NewRequest(http.MethodPost, "/console/trade-mode", strings.NewReader(payload)))
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	switchMode(`{"mode":"open","generation":0}`)
	for _, c := range []*websocket.Conn{ca, cb} {
		c.SetReadDeadline(time.Now().Add(4 * time.Second))
		seen := map[string]bool{}
		for !seen["tradeEnd"] || !seen["tradeMode"] {
			var m map[string]any
			if err := c.ReadJSON(&m); err != nil {
				t.Fatal(err)
			}
			if m["t"] == "tradeEnd" && m["why"] != "rulesChanged" {
				t.Fatal(m)
			}
			if m["t"] == "tradeMode" && m["generation"] != float64(1) {
				t.Fatal(m)
			}
			name, _ := m["t"].(string)
			seen[name] = true
		}
	}
	switchMode(`{"mode":"original","generation":1}`)
	tid, version := open()
	for i, current := range []*websocket.Conn{ca, cb} {
		other := []*websocket.Conn{cb, ca}[i]
		uid := []string{au, bu}[i]
		send(current, map[string]any{"t": "tradeOffer", "tid": tid, "o": map[string]any{"gear": []any{map[string]any{"uid": uid}}}})
		read(other, "tradeOffer")
		sy := read(other, "tradeState")
		sx := read(current, "tradeState")
		version = sx["v"].(float64)
		if sy["v"] != version || sx["mv"] != float64(34) {
			t.Fatalf("price/version: %v %v", sx, sy)
		}
	}
	for _, c := range []*websocket.Conn{ca, cb} {
		send(c, map[string]any{"t": "tradeLock", "tid": tid, "v": version})
		read(ca, "tradeState")
		read(cb, "tradeState")
	}
	send(ca, map[string]any{"t": "tradeConfirm", "tid": tid, "v": version - 1})
	if read(ca, "tradeState")["me"].(map[string]any)["ok"] != false {
		t.Fatal("accepted stale confirmation")
	}
	send(ca, map[string]any{"t": "tradeConfirm", "tid": tid, "v": version})
	read(ca, "tradeState")
	read(cb, "tradeState")
	send(cb, map[string]any{"t": "tradeConfirm", "tid": tid, "v": version})
	read(ca, "tradeDone")
	read(cb, "tradeDone")
	_, sa, _ := testGet(t, db, a)
	p, e := pieceOf(sa.Gear[0])
	if e != nil || p.UID != bu {
		t.Fatalf("wrong recipient gear %v %v", p, e)
	}
}

func TestMariaDBTradeSaveReconcile(t *testing.T) {
	db := testDB(t)
	a, _ := testAccount(t, db, 4, 100)
	b, _ := testAccount(t, db, 4, 0)
	uid := testGrant(t, db, a, true, nil)
	buid := testGrant(t, db, b, true, nil)
	// Client equips and then unequips before the next debounced save: the
	// irreversible bind still accompanies that save.
	_, sa, _ := testGet(t, db, a)
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tradeReconcileSave(tx, a, sa, &sa, []string{uid}); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	_, _, view := testGet(t, db, a)
	if len(view["uids"].([]string)) != 0 {
		t.Fatal("unequipped gear was made tradable again")
	}
	// A save cannot register the other player's UID or mint tradable balances.
	_, sa, _ = testGet(t, db, a)
	next := sa
	next.Gear = append(append([]json.RawMessage{}, next.Gear...), json.RawMessage(fmt.Sprintf("{\"uid\":%q,\"itemId\":2302}", buid)))
	next.Kafra = 500
	next.Cards = map[int]int64{4001: 10}
	tx, e = db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	removed, e := tradeReconcileSave(tx, a, sa, &next, nil)
	if e != nil || !removed || len(next.Gear) != 1 {
		t.Fatalf("foreign UID remained: %v %v", removed, e)
	}
	l, e := loadTradeLedger(tx, a)
	if e != nil {
		t.Fatal(e)
	}
	if l.Kafra != 0 || len(l.Cards) != 0 {
		t.Fatal("unverified changes reached tradable balances")
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
}

func TestMariaDBTradeConcurrentDailyLimit(t *testing.T) {
	db := testDB(t)
	a, _ := testAccount(t, db, 4, 0)
	b, _ := testAccount(t, db, 4, 0)
	c, _ := testAccount(t, db, 4, 0)
	for i := 0; i < 4; i++ {
		testExec(t, db, "INSERT INTO trade_history(trade_id,account_lo,account_hi,trade_day) VALUES(?,?,?,UTC_DATE())", testKey(t), a, b)
	}
	// Four prior transactions and two races for the fifth slot.
	testGrant(t, db, b, false, []int{4001})
	testGrant(t, db, c, false, []int{4001})
	for _, p := range []uint64{b, c} {
		testExec(t, db, "INSERT INTO friends(user_id,friend_id,user_name,friend_name,affinity) VALUES(?,?, 'a','p',12)", a, p)
	}
	give := emptyTradeOffer()
	give.Cards = [][]int{{4001, 1}}
	results := make(chan error, 2)
	goGate := make(chan struct{})
	for _, p := range []uint64{b, c} {
		key := testKey(t)
		go func(p uint64) {
			<-goGate
			_, e := commitTrade(db, key, a, p, [2]tradeOfferData{emptyTradeOffer(), give}, [2]int64{0, 0})
			results <- e
		}(p)
	}
	close(goGate)
	wins, limited := 0, 0
	for i := 0; i < 2; i++ {
		e := <-results
		if e == nil {
			wins++
		} else if tradeWhy(e, a) == "limit" {
			limited++
		} else {
			t.Fatal(e)
		}
	}
	if wins != 1 || limited != 1 {
		t.Fatalf("committed=%d, blocked=%d", wins, limited)
	}
	_, save, view := testGet(t, db, a)
	if save.Cards[4001] != 1 || view["cards"].(map[int]int64)[4001] != 1 {
		t.Fatal("unexpected received card totals")
	}
}

func TestMariaDBTradeRecheckAfterQuote(t *testing.T) {
	db := testDB(t)
	a, _ := testAccount(t, db, 4, 0)
	b, _ := testAccount(t, db, 4, 0)
	au := testGrant(t, db, a, true, nil)
	bu := testGrant(t, db, b, true, nil)
	x, z := emptyTradeOffer(), emptyTradeOffer()
	x.Gear = append(x.Gear, map[string]any{"uid": au})
	z.Gear = append(z.Gear, map[string]any{"uid": bu})
	offers := [2]tradeOfferData{x, z}
	q, _, _, e := tradePreview(db, a, b, offers, false)
	if e != nil || q[0].Value != 340 || q[1].Value != 340 {
		t.Fatalf("invalid quotes: %v %v", q, e)
	}
	if _, e = tradeSell(context.Background(), db, b, []string{bu}, nil); e != nil {
		t.Fatal(e)
	}
	if _, e = commitTrade(db, testKey(t), a, b, offers, [2]int64{q[0].Value, q[1].Value}); !errors.Is(e, errTradeMissing) {
		t.Fatalf("consumed item was accepted: %v", e)
	}
	_, sa, _ := testGet(t, db, a)
	if len(sa.Gear) != 1 {
		t.Fatal("other player's asset was lost")
	}
	if p, e := pieceOf(sa.Gear[0]); e != nil || p.UID != au {
		t.Fatal("other player's asset was mutated")
	}
	var n int
	if e = db.QueryRow("SELECT COUNT(*) FROM trade_history WHERE account_lo=? OR account_hi=?", a, a).Scan(&n); e != nil || n != 0 {
		t.Fatalf("failed trade was counted: %d %v", n, e)
	}
}

func TestMariaDBTradeAllUnboundCardsCanBeRetraded(t *testing.T) {
	db := testDB(t)
	a, _ := testAccount(t, db, 4, 0)
	b, _ := testAccount(t, db, 4, 0)
	c, _ := testAccount(t, db, 4, 0)
	const normal, mini, mvp = 4001, 4266, 4123
	testGrant(t, db, a, false, []int{normal, mini, mvp})
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	player, err := tradeLoadPlayer(tx, a, true)
	if err != nil {
		t.Fatal(err)
	}
	// A bound copy of the same catalog ID stays separate from the verified
	// loose copy. A unique arena prize must not gain any wallet balance.
	if err = applyMailAttachment(tx, &player, mailAttachment{Cards: map[int]int64{normal: 1, arenaPrizeCard: 1}, Bound: true}); err != nil {
		t.Fatal(err)
	}
	if _, err = updateTradeSave(tx, a, player.Save); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]uint64{{a, b}, {b, c}} {
		testExec(t, db, "INSERT INTO friends(user_id,friend_id,user_name,friend_name,affinity) VALUES(?,?, 'giver','receiver',30)", pair[0], pair[1])
	}
	offer := emptyTradeOffer()
	offer.Cards = [][]int{{normal, 1}, {mini, 1}, {mvp, 1}}
	for _, stack := range [][]int{{normal, 2}, {arenaPrizeCard, 1}} {
		bound := emptyTradeOffer()
		bound.Cards = [][]int{stack}
		if _, _, _, err := tradePreview(db, a, b, [2]tradeOfferData{bound, emptyTradeOffer()}, false); !errors.Is(err, errTradeMissing) {
			t.Fatalf("bound or prize card became offerable: %v", err)
		}
	}
	for _, pair := range [][2]uint64{{a, b}, {b, c}} {
		if _, err := commitTrade(db, testKey(t), pair[0], pair[1], [2]tradeOfferData{offer, emptyTradeOffer()}, [2]int64{}); err != nil {
			t.Fatal(err)
		}
		_, before, ledgerBefore := testGet(t, db, pair[0])
		_, after, ledgerAfter := testGet(t, db, pair[1])
		for _, id := range []int{normal, mini, mvp} {
			wantLeft := int64(0)
			if pair[0] == a && id == normal {
				wantLeft = 1 // bound copy is still in the album
			}
			if before.Cards[id] != wantLeft || ledgerBefore["cards"].(map[int]int64)[id] != 0 ||
				after.Cards[id] != 1 || ledgerAfter["cards"].(map[int]int64)[id] != 1 {
				t.Fatalf("card %d or its proof duplicated or lost: %v %v", id, ledgerBefore, ledgerAfter)
			}
		}
	}
	if _, err := commitTrade(db, testKey(t), b, c, [2]tradeOfferData{offer, emptyTradeOffer()}, [2]int64{}); !errors.Is(err, errTradeMissing) {
		t.Fatalf("an already transferred copy was still offerable: %v", err)
	}
}
