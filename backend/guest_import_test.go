package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMariaDBGuestRegistration(t *testing.T) {
	db := testDB(t)
	if err := recoverySchema(db); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	accountRoutes(mux, db)
	send := func(method, path, token string, payload any, want int) map[string]json.RawMessage {
		t.Helper()
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(method, "/api/"+path, bytes.NewReader(raw))
		req.Header.Set("x-session", token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: got HTTP %d, want %d: %s", path, w.Code, want, w.Body.String())
		}
		var out map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	key := testKey(t) + testKey(t)[:8]
	charName := "Guest " + key[:10]
	charID := "C-" + key
	account := "guest_" + key[:9]
	t.Cleanup(func() {
		db.Exec("DELETE FROM character_names WHERE name=?", charName)
		db.Exec("DELETE FROM accounts WHERE name IN (?,?)", account, account+"_bad")
	})
	send("GET", "save", "", nil, 401)
	send("POST", "guest-name", "", map[string]string{"guest": key, "char": charID, "name": charName}, 200)
	characters := fmt.Sprintf(`[{"id":%q,"name":%q,"level":11}]`, charID, charName)
	doc := map[string]string{
		"characters.v1": characters,
		"account.v1":    `{"inventory":[{"uid":"guest-gear","itemId":1101}],"cards":{"4001":2},"kafra":87,"materials":{"1":4},"unlocks":["hunter"]}`,
	}
	register := map[string]any{"name": account + "_bad", "password": "guest-test-password", "doc": doc, "guest": testKey(t) + testKey(t)[:8], "declined": true}
	conflict := send("POST", "register", "", register, 409)
	if string(conflict["error"]) != `"nameTaken"` {
		t.Fatalf("character conflict: %s", conflict["error"])
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM accounts WHERE name=?", account+"_bad").Scan(&count); err != nil || count != 0 {
		t.Fatalf("conflicting registration was not rolled back: %d, %v", count, err)
	}
	register["guest"], register["name"] = key, account
	out := send("POST", "register", "", register, 200)
	var token string
	if err := json.Unmarshal(out["token"], &token); err != nil || token == "" {
		t.Fatal("missing account session", err)
	}
	var owner, id string
	if err := db.QueryRow("SELECT owner_key,char_id FROM character_names WHERE name=?", charName).Scan(&owner, &id); err != nil || owner != "a:"+string(out["id"]) || id != charID {
		t.Fatalf("reservation did not transfer: %q %q %v", owner, id, err)
	}
	later := send("GET", "save", token, nil, 200)
	var save map[string]string
	if err := json.Unmarshal(later["doc"], &save); err != nil || save["characters.v1"] != characters {
		t.Fatalf("characters not preserved: %v", err)
	}
	var stash struct {
		Inventory []tradePiece
		Cards     map[int]int64
		Kafra     int64
		Materials map[int]int64
		Unlocks   []string
	}
	if err := json.Unmarshal([]byte(save["account.v1"]), &stash); err != nil || len(stash.Inventory) != 1 || stash.Inventory[0].UID != "guest-gear" || stash.Cards[4001] != 2 || stash.Kafra != 0 || len(stash.Materials) != 0 || len(stash.Unlocks) != 1 {
		t.Fatalf("unexpected imported stash: %+v %v", stash, err)
	}
	var eligibility struct {
		UIDs, Bound []string
		Cards       map[int]int64
		Kafra       int64
	}
	if err := json.Unmarshal(later["trade"], &eligibility); err != nil || len(eligibility.UIDs) != 0 || len(eligibility.Bound) != 1 || eligibility.Bound[0] != "guest-gear" || len(eligibility.Cards) != 0 || eligibility.Kafra != 0 {
		t.Fatalf("imported rewards gained trade provenance: %+v %v", eligibility, err)
	}
}
