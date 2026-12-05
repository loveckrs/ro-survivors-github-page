package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRareTiming(t *testing.T) {
	for pace, want := range map[float64]int{0: 840, 1: 840, 1.5: 840, 2: 420, 3: 280, 999: 840} {
		if got := rareWaitSeconds(pace); got != want {
			t.Fatalf("pace %.1f wait %d, want %d", pace, got, want)
		}
	}
}

func TestMariaDBRareRouteAndReplay(t *testing.T) {
	db := testDB(t)
	id, token := testAccount(t, db, 5, 0)
	other, otherToken := testAccount(t, db, 5, 0)
	ctx := context.Background()
	if err := registerOpRun(ctx, db, id, "festival", rareStage, "", 2); err != nil {
		t.Fatal(err)
	}
	if err := registerOpRun(ctx, db, id, "ordinary", "prontera", ""); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	opRoutes(mux, db, newRunHub(db))
	post := func(token, key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/rare", strings.NewReader(`{"run":"`+key+`"}`))
		r.Header.Set("x-session", token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	if got := post("", "festival"); got.Code != 401 {
		t.Fatalf("no session: %d", got.Code)
	}
	if got := post(otherToken, "festival"); got.Code != 404 {
		t.Fatalf("other account accessed run %d: %d", other, got.Code)
	}
	if got := post(token, "ordinary"); got.Code != 200 || !strings.Contains(got.Body.String(), `"rare":false`) {
		t.Fatalf("ordinary stage: %d %s", got.Code, got.Body)
	}
	if got := post(token, "festival"); got.Code != 425 {
		t.Fatalf("early stage request: %d %s", got.Code, got.Body)
	}
	testExec(t, db, "UPDATE op_runs SET started_at=CURRENT_TIMESTAMP()-INTERVAL 421 SECOND WHERE account_id=? AND run_key='festival'", id)
	var count atomic.Int32
	roll := func() (bool, error) {
		count.Add(1)
		return true, nil
	}
	type result struct {
		rare   bool
		status int
		err    error
	}
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() {
			rare, status, err := rareRollDecision(ctx, db, id, "festival", roll)
			results <- result{rare, status, err}
		}()
	}
	for i := 0; i < 2; i++ {
		got := <-results
		if !got.rare || got.status != 200 || got.err != nil {
			t.Fatalf("decision %+v", got)
		}
	}
	if count.Load() != 1 {
		t.Fatalf("rolled %d times", count.Load())
	}
	if got := post(token, "festival"); got.Code != 200 || !strings.Contains(got.Body.String(), `"rare":true`) {
		t.Fatalf("persisted decision: %d %s", got.Code, got.Body)
	}
}

func TestMariaDBGroupLootReceiptAndIncompleteMember(t *testing.T) {
	db := testDB(t)
	a, ta := testAccount(t, db, 5, 0)
	b, _ := testAccount(t, db, 5, 0)
	ctx := context.Background()
	key := testKey(t)
	runs := newRunHub(db)
	if !runs.create(key, a, map[uint64]bool{a: true, b: true}) {
		t.Fatal("could not register party")
	}
	if err := registerOpRun(ctx, db, a, "eligible", "prontera", key); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	opRoutes(mux, db, runs)
	post := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/op", strings.NewReader(body))
		r.Header.Set("x-session", ta)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	testExec(t, db, "UPDATE op_runs SET started_at=CURRENT_TIMESTAMP()-INTERVAL 12 SECOND WHERE account_id=? AND run_key='eligible'", a)
	if w := post(`{"op":"gloot","key":"eligible","secs":12}`); w.Code != 200 {
		t.Fatalf("complete party member: %d %s", w.Code, w.Body)
	}
	testExec(t, db, "UPDATE op_groups SET deadline=UTC_TIMESTAMP()-INTERVAL 1 SECOND WHERE group_key=?", key)
	if w := post(`{"op":"gview","gk":"` + key + `"}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"ready":true`) || strings.Contains(w.Body.String(), `"left":0`) {
		t.Fatalf("need/greed should open after collection timeout: %d %s", w.Code, w.Body)
	}
	if w := post(`{"op":"gpick","gk":"` + key + `","picks":{"1":"need"}}`); w.Code != 400 {
		t.Fatalf("pick hidden index: %d %s", w.Code, w.Body)
	}
	if w := post(`{"op":"gpick","gk":"` + key + `","picks":{"0":"need"}}`); w.Code != 200 {
		t.Fatalf("pick: %d %s", w.Code, w.Body)
	}
	claim := `{"op":"gclaim","gk":"` + key + `"}`
	type receipt struct {
		Granted opGrant
		Again   bool
		Rev     uint64
	}
	w := post(claim)
	var first receipt
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &first) != nil || first.Again || len(first.Granted.Gear) != 1 {
		t.Fatalf("initial claim: %d %s", w.Code, w.Body)
	}
	if err := registerOpRun(ctx, db, a, "another-run", "prontera", key); err != nil {
		t.Fatal(err)
	}
	w = post(claim)
	var again receipt
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &again) != nil || !again.Again || len(again.Granted.Gear) != 1 || first.Granted.Gear[0]["uid"] != again.Granted.Gear[0]["uid"] || first.Rev != again.Rev {
		t.Fatalf("duplicate claim: %d %s", w.Code, w.Body)
	}
}
