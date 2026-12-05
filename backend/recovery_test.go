package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestRecoveryQuestionKeysAndSource(t *testing.T) {
	valid := []string{"prontera", "poring", "drake", "knight", "lunatic"}
	if _, ok := recoveryDigest(valid); !ok {
		t.Fatal("valid original answer keys rejected")
	}
	invalid := append([]string(nil), valid...)
	invalid[0] = "Prontera"
	if _, ok := recoveryDigest(invalid); ok {
		t.Fatal("display label accepted instead of original select key")
	}
	if _, _, err := configuredRecovery(valid, true); err == nil {
		t.Fatal("simultaneous questions and decline accepted")
	}
	if cost, err := bcrypt.Cost([]byte(recoveryDummy)); cost != bcrypt.DefaultCost || err != nil {
		t.Fatalf("invalid dummy bcrypt %v %d", err, cost)
	}
	a := httptest.NewRequest("POST", "/api/recover/check", nil)
	a.RemoteAddr = "[2001:db8::1]:1234"
	b := httptest.NewRequest("POST", "/api/recover/check", nil)
	b.RemoteAddr = "[2001:db8::2]:4567"
	b.Header.Set("X-Forwarded-For", "203.0.113.12")
	if recoverySource(a) != recoverySource(b) {
		t.Fatal("IPv6 rotation or untrusted proxy header evades source bucket")
	}
}

func TestMariaDBRecoveryProtocol(t *testing.T) {
	db := testDB(t)
	if err := recoverySchema(db); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	accountRoutes(mux, db)
	send := func(method, path, token string, data any, want int) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(data)
		r := httptest.NewRequest(method, "/api/"+path, bytes.NewReader(raw))
		r.RemoteAddr = "192.0.2.37:5000"
		r.Header.Set("x-session", token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s returned HTTP %d want %d: %s", path, w.Code, want, w.Body.String())
		}
		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return result
	}
	post := func(path, token string, data any, want int) map[string]any {
		t.Helper()
		return send("POST", path, token, data, want)
	}
	const initial = "old-password-42"
	const replacement = "new-password-51"
	answers := []string{"prontera", "poring", "drake", "knight", "lunatic"}
	wrong := []string{"geffen", "poring", "drake", "knight", "lunatic"}
	name := "rq_" + testKey(t)[:10]
	t.Cleanup(func() {
		db.Exec("DELETE FROM accounts WHERE name=? OR name=?", name, name+"_d")
		req := httptest.NewRequest("POST", "/api/recover/check", nil)
		req.RemoteAddr = "192.0.2.37:5000"
		source := recoverySource(req)
		db.Exec("DELETE FROM account_recovery_sources WHERE source_hash=?", source[:])
	})
	first := post("register", "", map[string]any{"name": name, "password": initial, "answers": answers}, 200)
	if first["recovery"] != "set" {
		t.Fatalf("registered state: %v", first)
	}
	original := first["token"].(string)
	state := send("GET", "save", original, nil, 200)["recovery"]
	if state != "set" {
		t.Fatalf("recovery state on save: %v", state)
	}
	var hash string
	if err := db.QueryRow("SELECT r.answer_hash FROM account_recovery r JOIN accounts a ON a.id=r.account_id WHERE a.name=?", name).Scan(&hash); err != nil || strings.Contains(hash, answers[0]) || len(hash) != 60 {
		t.Fatalf("answer storage is not a bcrypt hash: %v", err)
	}
	for n := 2; n >= 0; n-- {
		out := post("recover/check", "", map[string]any{"name": name, "answers": wrong}, 401)
		if out["error"] != "wrongAnswers" || out["left"] != float64(n) {
			t.Fatalf("wrong answers left: %v", out)
		}
	}
	blocked := post("recover/check", "", map[string]any{"name": name, "answers": answers}, 429)
	if blocked["error"] != "recoverLimit" || blocked["until"].(float64) <= float64(time.Now().UnixMilli()) {
		t.Fatalf("attempt lockout: %v", blocked)
	}
	if _, err := db.Exec("UPDATE account_recovery r JOIN accounts a ON a.id=r.account_id SET r.started_at=UTC_TIMESTAMP()-INTERVAL 8 DAY WHERE a.name=?", name); err != nil {
		t.Fatal(err)
	}
	ticket := post("recover/check", "", map[string]any{"name": name, "answers": answers}, 200)["ticket"].(string)
	ticket2 := post("recover/check", "", map[string]any{"name": name, "answers": answers}, 200)["ticket"].(string)
	if ticket == ticket2 {
		t.Fatal("recovery ticket reused")
	}
	post("recover", "", map[string]any{"ticket": ticket, "password": replacement}, 400)
	recovered := post("recover", "", map[string]any{"ticket": ticket2, "password": replacement}, 200)
	if recovered["recovery"] != "set" || recovered["name"] != name {
		t.Fatalf("recovery reply: %v", recovered)
	}
	send("GET", "save", original, nil, 401)
	send("GET", "save", recovered["token"].(string), nil, 200)
	post("recover", "", map[string]any{"ticket": ticket2, "password": initial}, 400)
	post("login", "", map[string]any{"name": name, "password": initial}, 401)
	post("login", "", map[string]any{"name": name, "password": replacement}, 200)

	pending := post("register", "", map[string]any{"name": name + "_d", "password": initial}, 200)
	if pending["recovery"] != nil {
		t.Fatal("legacy account should be offered one recovery choice")
	}
	tok := pending["token"].(string)
	post("questions/decline", tok, map[string]any{}, 200)
	post("questions/decline", tok, map[string]any{}, 200)
	declined := post("questions", tok, map[string]any{"answers": answers}, 409)
	if declined["error"] != "declined" {
		t.Fatalf("declined != permanent: %v", declined)
	}
}
