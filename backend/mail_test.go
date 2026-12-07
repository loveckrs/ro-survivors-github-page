package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStorySkipPrerequisites(t *testing.T) {
	chars := []map[string]any{{"id": "new", "stagesCleared": []string{}}, {"id": "old", "stagesCleared": []string{"sunken_story"}, "job": "swordsman", "promotion": "knight"}}
	raw, _ := json.Marshal(chars)
	doc, _ := json.Marshal(map[string]string{"characters.v1": string(raw)})
	if !authorizeStorySkip(doc, "new", "sunken_story") || !authorizeStorySkip(doc, "new", "prt_castle") {
		t.Fatal("same-account eligibility not recognized")
	}
	for _, x := range [][2]string{{"old", "sunken_story"}, {"absent", "sunken_story"}, {"new", "sewer"}} {
		if authorizeStorySkip(doc, x[0], x[1]) {
			t.Fatalf("incorrectly permitted %v", x)
		}
	}
	chars[1]["dev"] = true
	raw, _ = json.Marshal(chars)
	doc, _ = json.Marshal(map[string]string{"characters.v1": string(raw)})
	if authorizeStorySkip(doc, "new", "sunken_story") {
		t.Fatal("developer character unlocked skip")
	}
}
func TestMariaDBMailClaimOnce(t *testing.T) {
	db := testDB(t)
	if e := mailSchema(db); e != nil {
		t.Fatal(e)
	}
	a, _ := testAccount(t, db, 4, 20)
	b, _ := testAccount(t, db, 4, 0)
	title := `{"es":"Correo","en":"Mail","zh":"郵件"}`
	attach := `{"gear":[{"itemId":2302,"quality":0}],"cards":{"4001":1},"kafra":35,"ores":{"1010":2},"pets":[{"item":9001}],"bound":true}`
	mid, _ := testExec(t, db, "INSERT INTO game_mail(account_id,title,body,attachment) VALUES(?,?,?,?)", a, title, title, attach).LastInsertId()
	v, e := readMail(context.Background(), db, a)
	if e != nil || v.Pending != 1 || v.Unread != 1 || v.Mail[0].Title.ZH != "郵件" {
		t.Fatalf("mail listing: %v %v", v, e)
	}
	if _, e = mailDelete(context.Background(), db, a, mid); !errors.Is(e, errTradeMissing) {
		t.Fatalf("deleted unclaimed attachment: %v", e)
	}
	if _, e = applyMailClaim(context.Background(), db, b, mid); !errors.Is(e, errTradeMissing) {
		t.Fatalf("foreign claim: %v", e)
	}
	if e = mailReadAll(context.Background(), db, a); e != nil {
		t.Fatal(e)
	}
	v, e = readMail(context.Background(), db, a)
	if e != nil || v.Unread != 0 || v.Pending != 1 {
		t.Fatal("read changed attachment status")
	}
	result, e := applyMailClaim(context.Background(), db, a, mid)
	if e != nil {
		t.Fatal(e)
	}
	s, e := parseTradeSave(result["doc"].(json.RawMessage))
	if e != nil || s.Kafra != 55 || s.Cards[4001] != 1 || len(s.Gear) != 1 || len(s.doc["pets.v1"]) == 0 {
		t.Fatalf("wrong attachment state: %v, %v", s, e)
	}
	view := result["trade"].(map[string]any)
	if view["kafra"] != int64(0) || len(view["uids"].([]string)) != 0 || len(view["cards"].(map[int]int64)) != 0 {
		t.Fatal("bound attachment became tradeable")
	}
	if _, e = applyMailClaim(context.Background(), db, a, mid); !errors.Is(e, errTradeMissing) {
		t.Fatalf("duplicate claim: %v", e)
	}
	if v, e = mailDelete(context.Background(), db, a, mid); e != nil || len(v.Mail) != 0 {
		t.Fatalf("delete: %v %v", v, e)
	}
}

func TestMariaDBCombinedRoutes(t *testing.T) {
	db := testDB(t)
	for _, schema := range []func(*sql.DB) error{mailSchema, recoverySchema, endlessSchema, localMetricsSchema} {
		if e := schema(db); e != nil {
			t.Fatal(e)
		}
	}
	account, token := testAccount(t, db, 4, 100)
	title := `{"es":"Correo","en":"Mail","zh":"郵件"}`
	msg, _ := testExec(t, db, "INSERT INTO game_mail(account_id,title,body,attachment) VALUES(?,?,?,?)", account, title, title, `{"kafra":5}`).LastInsertId()
	mux := http.NewServeMux()
	runs := newRunHub(db)
	accountRoutes(mux, db)
	gameRoutes(mux, db, runs)
	endlessRoutes(mux, db)
	opRoutes(mux, db, runs)
	multiplayerRoutes(mux, db, runs)
	call := func(method, path, body string, want int) map[string]json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("x-session", token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: wanted %d, got %d: %s", method, path, want, rec.Code, rec.Body.String())
		}
		out := map[string]json.RawMessage{}
		if e := json.Unmarshal(rec.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	call("GET", "/api/lobbies", "", 200)
	call("POST", "/api/visit", `{"campaign":"do-not-retain"}`, 200)
	call("POST", "/api/env", `{"device":"do-not-retain"}`, 200)
	v := call("GET", "/api/mail", "", 200)
	if string(v["pending"]) != "1" {
		t.Fatalf("mail pending: %v", v)
	}
	raw, _ := json.Marshal(map[string]any{"op": "mail", "id": msg})
	call("POST", "/api/op", string(raw), 200)
	call("POST", "/api/op", string(raw), 400)
	v = call("POST", "/api/op", `{"op":"buy","ore":1010,"count":1}`, 200)
	ss, e := parseTradeSave(v["doc"])
	if e != nil || ss.Kafra != 90 {
		t.Fatalf("combined save balance: %d %v", ss.Kafra, e)
	}
	call("POST", "/api/arena-prize", `{"key":"fixture","kills":{}}`, 501)
}
