package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func callAdmin(h http.Handler, method, path, remote, host, origin, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+host+path, nil)
	r.RemoteAddr = remote
	r.Header.Set("Origin", origin)
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestLocalAdminBoundary(t *testing.T) {
	const host, local = "127.0.0.1:8081", "127.0.0.1:12345"
	secret, err := localSecret()
	if err != nil || len(secret) != 48 {
		t.Fatal("failed to create an ephemeral key")
	}
	h := (&localAdmin{}).handler(host, secret)
	for _, c := range []struct {
		method, path, remote, host, origin, key string
		status                                  int
	}{
		{"GET", "/", local, host, "", "", 404},
		{"GET", "/admin.js", local, host, "", secret, 404},
		{"GET", "/admin.css", local, host, "", secret, 404},
		{"GET", "/", "192.0.2.20:9110", host, "", "", 404},
		{"GET", "/", local, "not-local.test:8081", "", "", 404},
		{"GET", "/console/status", local, host, "", "", 401},
		{"GET", "/console/status", local, host, "", "incorrect", 401},
		{"GET", "/console/status", local, host, "http://different.test", secret, 403},
		{"POST", "/console/reports/1/reviewed", local, host, "", secret, 403},
		{"POST", "/console/reports/1/reviewed", local, host, "http://different.test", secret, 403},
		{"POST", "/console/reports/0/reviewed", local, host, "http://" + host, secret, 400},
		{"GET", "/api/admin/endless-run/1", local, host, "", secret, 404},
	} {
		w := callAdmin(h, c.method, c.path, c.remote, c.host, c.origin, c.key)
		if w.Code != c.status || strings.Contains(w.Body.String(), secret) || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: got %d want %d", c.method, c.path, w.Code, c.status)
		}
	}
}

func TestMariaDBLocalAdmin(t *testing.T) {
	db := testDB(t)
	if e := endlessSchema(db); e != nil {
		t.Fatal(e)
	}
	if e := adminReportsSchema(db); e != nil {
		t.Fatal(e)
	}
	if e := adminReportsSchema(db); e != nil {
		t.Fatal("second startup", e)
	}
	reporter, _ := testAccount(t, db, 4, 0)
	target, _ := testAccount(t, db, 4, 0)
	t.Cleanup(func() {
		db.Exec("DELETE FROM player_reports WHERE reporter_id=?", reporter)
		db.Exec("DELETE FROM player_report_limits WHERE reporter_id=?", reporter)
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const reason = "重複洗頻 <測試>"
	var count int
	result := make(chan bool, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, e := storePlayerReport(ctx, db, reporter, target, "報告者", "目標", reason)
			if e != nil {
				t.Error(e)
			}
			result <- ok
		}()
	}
	wg.Wait()
	close(result)
	for ok := range result {
		if ok {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("accepted %d duplicate results", count)
	}
	if ok, e := storePlayerReport(ctx, db, reporter, reporter, "我", "我", reason); ok || e != nil {
		t.Fatal("self-report accepted")
	}
	var report uint64
	if e := db.QueryRow("SELECT id FROM player_reports WHERE reporter_id=?", reporter).Scan(&report); e != nil {
		t.Fatal(e)
	}
	const host, local, key = "127.0.0.1:8081", "127.0.0.1:12345", "fixture-key"
	a := &localAdmin{db: db, root: "../ro-survivors-frontend-2026-12-02", ctx: ctx, viewers: make(chan struct{}, 2), started: time.Now()}
	h := a.handler(host, key)
	c := func(method, path string, status int) string {
		t.Helper()
		w := callAdmin(h, method, path, local, host, "http://"+host, key)
		if w.Code != status {
			t.Fatalf("%s %s: %d, want %d (%s)", method, path, w.Code, status, w.Body)
		}
		return w.Body.String()
	}
	if b := c("GET", "/console/reports?state=open", 200); !strings.Contains(b, "重複洗頻") || strings.Contains(b, "<測試>") {
		t.Fatal("missing report or not JSON escaped", b)
	}
	c("POST", fmt.Sprintf("/console/reports/%d/reviewed", report), 200)
	c("POST", fmt.Sprintf("/console/reports/%d/reviewed", report), 409)
	c("GET", "/console/reports?state=reviewed", 200)
	c("POST", fmt.Sprintf("/console/reports/%d/open", report), 200)
	c("GET", "/console/status", 200)
	row := testExec(t, db, "INSERT INTO endless_local_runs(account_id,char_id,mode,wave,last_wave,best_at_start,seed,state,snapshot,stream,result) VALUES(?,?,'tower',1,100,0,31,'saved','{}','{}','pending')", reporter, "fixture")
	id, _ := row.LastInsertId()
	payload := `{"wave":1,"seed":31,"char":{"id":"fixture"},"stream":{"runs":[0,0,30],"ticks":30,"picks":[],"checks":[]}}`
	testExec(t, db, "INSERT INTO endless_rank_jobs(run_id,account_id,char_id,state,verdict,attempts,payload) VALUES(?,?,?,'working','',3,?)", id, reporter, "fixture", payload)
	if err := finishRankJob(ctx, db, rankJob{RunID: uint64(id), Owner: reporter, CharID: "fixture", Attempts: 3}, rankPlayback{}, errors.New("fixture browser unavailable")); err != nil {
		t.Fatal("terminal browser failure must persist:", err)
	}
	path := "/console/tower/" + strconv.FormatInt(id, 10)
	if b := c("GET", "/console/tower", 200); !strings.Contains(b, "\"CanRetry\":true") {
		t.Fatal(b)
	}
	c("POST", path+"/view", 200)
	c("POST", path+"/retry", 200)
	c("POST", path+"/retry", 409)
	var state, status string
	var attempts int
	if e := db.QueryRow("SELECT j.state,j.attempts,r.result FROM endless_rank_jobs j JOIN endless_local_runs r ON r.id=j.run_id WHERE run_id=?", id).Scan(&state, &attempts, &status); e != nil || state != "queued" || attempts != 0 || status != "pending" {
		t.Fatal(state, attempts, status, e)
	}
	testExec(t, db, "UPDATE endless_rank_jobs SET state='verified',created_at=UTC_TIMESTAMP()-INTERVAL 8 DAY WHERE run_id=?", id)
	// The retention function purges immediately before sleeping.
	purge, stopPurge := context.WithTimeout(ctx, 300*time.Millisecond)
	defer stopPurge()
	maintainAdminReplayRetention(purge, db)
	var removed bool
	if e := db.QueryRow("SELECT payload IS NULL FROM endless_rank_jobs WHERE run_id=?", id).Scan(&removed); e != nil || !removed {
		t.Fatal("expired payload not removed", e)
	}
	c("POST", path+"/view", 404)
}

func TestAdminTowerViewerIsolation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	link, e := startAdminTowerViewer(ctx, "../ro-survivors-frontend-2026-12-02", 4, time.Now(), rankEnvelope{
		Wave: 1, Seed: 31, Char: []byte(`{"id":"fixture"}`),
		Stream: towerStream{Ticks: 30, Runs: []int{0, 0, 30}, Checks: []string{}, Picks: []int{}},
	}, func() { close(done) })
	if e != nil {
		t.Fatal(e)
	}
	u, _ := url.Parse(link)
	client := &http.Client{Timeout: 3 * time.Second}
	for _, tc := range []struct {
		method, path, host string
		code               int
	}{
		{"GET", "/", "", 200},
		{"GET", "/_tower_demo/" + u.Query().Get("roAdminDemo"), "", 200},
		{"POST", "/_tower_demo/" + u.Query().Get("roAdminDemo"), "", 404},
		{"GET", "/_tower_demo/wrong", "", 404},
		{"GET", "/api/admin/endless-run/4", "", 404},
		{"GET", "/sw.js", "", 404},
		{"GET", "/", "outside.test", 404},
	} {
		req, _ := http.NewRequest(tc.method, u.Scheme+"://"+u.Host+tc.path, nil)
		if tc.host != "" {
			req.Host = tc.host
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != tc.code {
			t.Fatalf("%s %s: got %d want %d", tc.method, tc.path, res.StatusCode, tc.code)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("viewer survived server shutdown")
	}
}

func TestMariaDBReportFromGameSocket(t *testing.T) {
	db := testDB(t)
	if err := adminReportsSchema(db); err != nil {
		t.Fatal(err)
	}
	reporter, reporterToken := testAccount(t, db, 4, 0)
	target, targetToken := testAccount(t, db, 4, 0)
	t.Cleanup(func() {
		db.Exec("DELETE FROM player_reports WHERE reporter_id=?", reporter)
		db.Exec("DELETE FROM player_report_limits WHERE reporter_id=?", reporter)
	})
	mux := http.NewServeMux()
	multiplayerRoutes(mux, db, newRunHub(db))
	server := httptest.NewServer(mux)
	defer server.Close()
	read := func(c *websocket.Conn, want string) map[string]any {
		t.Helper()
		_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
		for {
			var m map[string]any
			if err := c.ReadJSON(&m); err != nil {
				t.Fatal(err)
			}
			if m["t"] == want {
				return m
			}
		}
	}
	connect := func(token string) *websocket.Conn {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws?l=1", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		if err := c.WriteJSON(map[string]any{"t": "hello", "token": token, "look": map[string]any{"job": "mage"}}); err != nil {
			t.Fatal(err)
		}
		read(c, "welcome")
		return c
	}
	c := connect(reporterToken)
	connect(targetToken)
	for _, want := range []bool{true, false} {
		if err := c.WriteJSON(map[string]any{"t": "report", "id": target, "why": "遊戲內檢舉"}); err != nil {
			t.Fatal(err)
		}
		if m := read(c, "reported"); m["ok"] != want {
			t.Fatalf("wrong original report response: %v", m)
		}
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM player_reports WHERE reporter_id=? AND target_id=? AND reason=?", reporter, target, "遊戲內檢舉").Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestAdminDesktopServerHasNoWebUI(t *testing.T) {
	t.Setenv("RO_ADMIN_NO_OPEN", "1")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err := adminServer(nil, "", "", ctx, cancel)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !strings.HasPrefix(s.Addr, "127.0.0.1:") {
		t.Fatalf("admin API not loopback: %q", s.Addr)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	for path, status := range map[string]int{"/": 404, "/admin.js": 404, "/console/status": 401} {
		resp, err := client.Get("http://" + s.Addr + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != status {
			t.Errorf("%s: got %d want %d", path, resp.StatusCode, status)
		}
	}
}
