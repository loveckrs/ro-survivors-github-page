package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestModerationAdminBoundary(t *testing.T) {
	const host, local, key = "127.0.0.1:8081", "127.0.0.1:1234", "fixture"
	h := (&localAdmin{}).handler(host, key)
	for _, path := range []string{"/console/accounts", "/console/notice", "/console/audit", "/console/arena?mode=solo"} {
		if r := callAdmin(h, "GET", path, local, host, "", ""); r.Code != 401 {
			t.Fatalf("%s without secret: %d", path, r.Code)
		}
		if r := callAdmin(h, "GET", path, "192.0.2.1:1", host, "", key); r.Code != 404 {
			t.Fatalf("%s non-loopback: %d", path, r.Code)
		}
	}
	for _, path := range []string{"/console/accounts/1/ban", "/console/notice"} {
		if r := callAdmin(h, "POST", path, local, host, "http://wrong.local", key); r.Code != 403 {
			t.Fatalf("%s with foreign origin: %d", path, r.Code)
		}
		if r := callAdmin(h, "POST", path, local, host, "http://"+host, ""); r.Code != 401 {
			t.Fatalf("%s without secret: %d", path, r.Code)
		}
	}
}

func adminHistoryTestRequest(t *testing.T, h http.Handler, method, path, body string, want int) []byte {
	t.Helper()
	const host = "127.0.0.1:8081"
	r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Origin", "http://"+host)
	r.Header.Set("Authorization", "Bearer fixture-key")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s returned %d want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	return w.Body.Bytes()
}

func TestMariaDBDesktopModeration(t *testing.T) {
	db := testDB(t)
	if e := adminModerationSchema(db); e != nil {
		t.Fatal(e)
	}
	if e := adminModerationSchema(db); e != nil {
		t.Fatal(e)
	}
	user, _ := testAccount(t, db, 4, 0)
	h := (&localAdmin{db: db}).handler("127.0.0.1:8081", "fixture-key")
	ctx := context.Background()
	t.Cleanup(func() {
		db.Exec("DELETE FROM moderation_audit WHERE account_id=? OR reason='desktop moderation fixture'", user)
		db.Exec("DELETE FROM moderation_notices WHERE id=1")
	})
	testExec(t, db, "DELETE FROM moderation_notices WHERE id=1")
	now, e := gameplayPolicy(ctx, db, user)
	if e != nil || now != (gameplayState{}) {
		t.Fatalf("unset state: %#v %v", now, e)
	}
	target := fmt.Sprintf("/console/accounts/%d/", user)
	call := func(method, path, body string, want int) []byte {
		return adminHistoryTestRequest(t, h, method, path, body, want)
	}
	call("POST", target+"ban", `{"minutes":0,"reason":"  "}`, 400)
	call("POST", target+"ban", `{"minutes":-1,"reason":"must not mutate"}`, 400)
	call("POST", target+"ban", `{"minutes":0,"reason":"permanent restriction"}`, 200)
	call("POST", target+"mute", `{"minutes":60,"reason":"temporary restriction"}`, 200)
	state, e := gameplayPolicy(ctx, db, user)
	if e != nil || !state.Banned || state.BanUntil != 0 || !state.Muted || state.MuteUntil <= time.Now().UnixMilli() {
		t.Fatalf("persisted restrictions: %#v %v", state, e)
	}
	var matches []adminAccount
	raw := call("GET", fmt.Sprintf("/console/accounts?q=%d", user), "", 200)
	if json.Unmarshal(raw, &matches) != nil || len(matches) == 0 || matches[0].ID != user || matches[0].BanReason != "permanent restriction" {
		t.Fatal(string(raw))
	}
	call("POST", target+"unban", `{"minutes":0,"reason":"review completed"}`, 200)
	call("POST", target+"unban", `{"reason":"already cleared"}`, 409)
	testExec(t, db, "UPDATE moderation_accounts SET expires_at=UTC_TIMESTAMP()-INTERVAL 1 SECOND WHERE account_id=? AND kind='mute'", user)
	state, e = gameplayPolicy(ctx, db, user)
	if e != nil || state.Banned || state.Muted {
		t.Fatalf("expired or removed restrictions still active: %#v %v", state, e)
	}
	call("POST", target+"mute", `{"minutes":0,"reason":"permanent mute"}`, 200)
	call("POST", target+"unmute", `{"minutes":0,"reason":"review completed"}`, 200)

	call("POST", "/console/notice", `{"state":"info","message":"測試公告","reason":"desktop moderation fixture"}`, 200)
	state, e = gameplayPolicy(ctx, db, 0)
	if e != nil || state.Maintenance {
		t.Fatalf("announcement blocks gameplay: %#v %v", state, e)
	}
	var notice maintenanceNotice
	raw = call("GET", "/console/notice", "", 200)
	if json.Unmarshal(raw, &notice) != nil || notice.State != "info" || notice.Message != "測試公告" {
		t.Fatal(string(raw))
	}
	call("POST", "/console/notice", `{"state":"warn","message":"沒有倒數","reason":"desktop moderation fixture"}`, 400)
	call("POST", "/console/notice", `{"state":"warn","message":"已過期","at":100,"reason":"desktop moderation fixture"}`, 400)
	future := time.Now().Add(time.Hour).UnixMilli()
	call("POST", "/console/notice", fmt.Sprintf(`{"state":"warn","message":"維護預告","at":%d,"reason":"desktop moderation fixture"}`, future), 200)
	raw = call("GET", "/console/notice", "", 200)
	if json.Unmarshal(raw, &notice) != nil || notice.State != "warn" || notice.At != future {
		t.Fatal(string(raw))
	}
	// Represent a previously published warning, e.g. one left in MariaDB
	// while the backend was stopped. Neither HTTP surface may revive it.
	testExec(t, db, "UPDATE moderation_notices SET announced_at=UTC_TIMESTAMP(3)-INTERVAL 1 SECOND WHERE id=1")
	raw = call("GET", "/console/notice", "", 200)
	notice = maintenanceNotice{}
	if json.Unmarshal(raw, &notice) != nil || notice != (maintenanceNotice{State: "ok"}) {
		t.Fatal(string(raw))
	}
	w := httptest.NewRecorder()
	publicNotice(db).ServeHTTP(w, httptest.NewRequest("GET", "/status.json", nil))
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &notice) != nil || notice != (maintenanceNotice{State: "ok"}) {
		t.Fatalf("expired warning in public response: %d %s", w.Code, w.Body.String())
	}
	var expiredAudit int
	if e = db.QueryRow("SELECT COUNT(*) FROM moderation_audit WHERE action='notice_warn' AND reason='desktop moderation fixture' AND message='維護預告'").Scan(&expiredAudit); e != nil || expiredAudit != 1 {
		t.Fatalf("expiry erased audit history: %d %v", expiredAudit, e)
	}
	call("POST", "/console/notice", `{"state":"maintenance","message":"維護中","reason":"desktop moderation fixture"}`, 200)
	state, e = gameplayPolicy(ctx, db, user)
	if e != nil || !state.Maintenance {
		t.Fatalf("maintenance false: %#v %v", state, e)
	}
	call("POST", "/console/notice", `{"state":"ok","message":"","reason":"desktop moderation fixture"}`, 200)
	state, e = gameplayPolicy(ctx, db, 0)
	if e != nil || state.Maintenance {
		t.Fatalf("normal state: %#v %v", state, e)
	}
	var audit int
	if e = db.QueryRow("SELECT COUNT(*) FROM moderation_audit WHERE account_id=?", user).Scan(&audit); e != nil || audit != 5 {
		t.Fatalf("audit entries %d: %v", audit, e)
	}
	raw = call("GET", "/console/audit", "", 200)
	if !strings.Contains(string(raw), "review completed") || !strings.Contains(string(raw), "notice_maintenance") {
		t.Fatal(string(raw))
	}
}

func TestMariaDBDesktopArenaHistory(t *testing.T) {
	db := testDB(t)
	for _, setup := range []func() error{func() error { return arenaSchema(db) }, func() error { return arenaGroupSchema(db) }, func() error { return mailSchema(db) }} {
		if e := setup(); e != nil {
			t.Fatal(e)
		}
	}
	first, _ := testAccount(t, db, 4, 0)
	second, _ := testAccount(t, db, 4, 0)
	group := testKey(t)
	t.Cleanup(func() { db.Exec("DELETE FROM arena_group_finishes WHERE group_key=?", group) })
	run, other := testKey(t), testKey(t)
	eligible, _ := json.Marshal(map[uint64]string{first: run, second: other})
	confirms, _ := json.Marshal(map[uint64]bool{first: true, second: true})
	testExec(t, db, "INSERT INTO arena_group_finishes(group_key,host_account,eligible,confirmations,cleared) VALUES(?,?,?,?,1)", group, first, eligible, confirms)
	const char = "ro_admin_test_character"
	testExec(t, db, `INSERT INTO arena_runs(account_id,run_key,char_id,seed,bank,snapshot,contexts,state)
  VALUES(?,?,?,123,3,'{}','{}','verified')`, first, run, char)
	res := testExec(t, db, `INSERT INTO game_mail(account_id,kind,title,body,read_at,claimed_at) VALUES (?,'gift','{}','{}',UTC_TIMESTAMP(),UTC_TIMESTAMP())`, first)
	mail, e := res.LastInsertId()
	if e != nil {
		t.Fatal(e)
	}
	testExec(t, db, "INSERT INTO arena_prizes(account_id,run_key,mail_id) VALUES(?,?,?)", first, run, mail)
	h := (&localAdmin{db: db}).handler("127.0.0.1:8081", "fixture-key")
	call := func(mode string) []byte {
		return adminHistoryTestRequest(t, h, "GET", "/console/arena?mode="+mode, "", 200)
	}
	var solo []adminArenaSolo
	if raw := call("solo"); json.Unmarshal(raw, &solo) != nil || len(solo) == 0 || solo[0].Character != char || solo[0].State != "verified" {
		t.Fatal(string(raw))
	}
	var groups []adminArenaGroup
	if raw := call("group"); json.Unmarshal(raw, &groups) != nil || len(groups) == 0 || groups[0].ID != group || !groups[0].HostConfirmed || groups[0].Confirmed != 2 {
		t.Fatal(string(raw))
	}
	var mails []adminArenaMail
	if raw := call("mail"); json.Unmarshal(raw, &mails) != nil || len(mails) == 0 || mails[0].State != "claimed" || mails[0].RunKey != run || mails[0].Mode != "solo" {
		t.Fatal(string(raw))
	}
	testExec(t, db, "DELETE FROM game_mail WHERE id=?", mail)
	if raw := call("mail"); json.Unmarshal(raw, &mails) != nil || len(mails) == 0 || mails[0].State != "deleted" {
		t.Fatal(string(raw))
	}
	if e := opSchema(db); e != nil {
		t.Fatal(e)
	}
	testExec(t, db, "INSERT INTO op_runs(account_id,run_key,stage,group_key) VALUES(?,?,?,?)", second, other, arenaStage, group)
	res = testExec(t, db, "INSERT INTO game_mail(account_id,kind,title,body) VALUES (?,'gift','{}','{}')", second)
	mail, e = res.LastInsertId()
	if e != nil {
		t.Fatal(e)
	}
	testExec(t, db, "INSERT INTO arena_prizes(account_id,run_key,mail_id) VALUES(?,?,?)", second, other, mail)
	if raw := call("mail"); json.Unmarshal(raw, &mails) != nil || len(mails) == 0 || mails[0].RunKey != other || mails[0].Mode != "group" || mails[0].State != "unread" {
		t.Fatal(string(raw))
	}
}
