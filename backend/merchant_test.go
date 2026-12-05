package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMariaDBMerchantOriginalBatch(t *testing.T) {
	db := testDB(t)
	account, token := testAccount(t, db, 4, 0)
	mux := http.NewServeMux()
	opRoutes(mux, db, newRunHub(db))
	sell := func(uids []string, cards [][]int, code int) map[string]any {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"op": "sell", "uids": uids, "cards": cards})
		r := httptest.NewRequest(http.MethodPost, "/api/op", bytes.NewReader(body))
		r.Header.Set("X-Session", token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var out map[string]any
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatalf("POST /api/op sell = %d, want %d: %s", w.Code, code, w.Body.String())
		}
		return out
	}

	inventory := []map[string]any{
		{"uid": "starter", "itemId": 2301, "owner": "char-1", "cards": []int{}},
		{"uid": "old1", "itemId": 1104},
		{"uid": "old2", "itemId": 1104},
		{"uid": "old3", "itemId": 1104},
		{"uid": "old4", "itemId": 1104},
		{"uid": "old5", "itemId": 1104},
		{"uid": "safe", "itemId": 1104, "safe": true},
		{"uid": "worn", "itemId": 1104},
		{"uid": "bound", "itemId": 1104, "owner": "char-1", "cards": []int{4001}, "affixes": []map[string]any{{"stat": "str", "value": 1}}},
		{"uid": "another-starter", "itemId": 2301, "owner": "char-1"},
	}
	stash, _ := json.Marshal(map[string]any{"inventory": inventory, "cards": map[int]int{4002: 1}, "kafra": 0})
	doc, _ := json.Marshal(map[string]string{"account.v1": string(stash), "characters.v1": `[{"id":"char-1","equipped":{"weapon":"worn"}}]`})
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", doc, account)
	batch := []string{"starter", "old1", "old2", "old3", "old4", "old5"}
	for _, refused := range []string{"safe", "worn", "missing", "old1"} {
		got := sell(append(append([]string{}, batch...), refused), nil, 400)
		if got["error"] != "missing" {
			t.Fatal(got)
		}
	}
	rev, state, _ := testGet(t, db, account)
	if len(state.Gear) != len(inventory) || state.Kafra != 0 || rev != 0 {
		t.Fatal("invalid batch partially applied")
	}
	first := sell(batch, nil, 200)
	if first["gained"] != float64(100) || first["rev"] != float64(1) {
		t.Fatal(first)
	}
	sell(batch, nil, 400)
	if out := sell([]string{"bound"}, [][]int{{4002, 1}}, 200); out["gained"] != float64(195) {
		t.Fatal(out)
	}
	if out := sell([]string{"another-starter"}, nil, 200); out["gained"] != float64(0) {
		t.Fatal(out)
	}
	rev, state, view := testGet(t, db, account)
	if rev != 3 || state.Kafra != 295 || len(state.Gear) != 2 || state.Cards[4001] != 1 || state.Cards[4002] != 0 {
		t.Fatalf("wrong persisted sale: rev=%d save=%+v", rev, state)
	}
	if view["kafra"] != int64(0) || len(view["cards"].(map[int]int64)) != 0 {
		t.Fatal("legacy proceeds or socketed card became player-tradable:", view)
	}
}
