package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTowerRankBrowserReplay(t *testing.T) {
	browser := os.Getenv("RO_TOWER_TEST_BROWSER")
	if browser == "" {
		t.Skip("set RO_TOWER_TEST_BROWSER to a Chromium executable and use full frontend assets")
	}
	root, e := filepath.Abs("../ro-survivors-frontend-2026-12-02")
	if e != nil {
		t.Fatal(e)
	}
	const ticks = 2750
	char := json.RawMessage(`{"id":"replayfixture","name":"Replay Fixture","job":"swordsman","promotion":"knight","level":99,"jobLevel":50,"mvpsDefeated":["mastering"],"look":{"job":"swordsman","gender":"m","hair":1,"hairColor":0,"cloth":0},"stats":{"str":3000,"agi":200,"vit":200,"int":100,"dex":300,"luk":150},"talents":{},"inventory":[{"uid":"fixtureweapon","itemId":1101,"cards":[],"quality":0}],"equipped":{"weapon":"fixtureweapon"},"cards":{},"endless":{"reached":1,"best":0,"earned":0,"spent":0,"ups":{},"skills":[]}}`)
	input := rankEnvelope{Wave: 1, Seed: 31, Char: char, Stream: towerStream{Ticks: ticks, Runs: []int{0, 0, ticks}, Picks: []int{0, 0}, Checks: []string{}}}
	run := browserReplayRunner(browser, root)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	got, e := run(ctx, input)
	if e != nil {
		t.Fatal(e)
	}
	if got.Error != "" || got.Ticks != ticks || len(got.Checks) != ticks/30 || got.Claim.Score <= 0 {
		t.Fatalf("original engine replay failed: ticks=%d checks=%d claim=%+v error=%s", got.Ticks, len(got.Checks), got.Claim, got.Error)
	}
	input.Stream.Checks, input.Stream.Claim = got.Checks, &got.Claim
	second, e := run(ctx, input)
	if e != nil {
		t.Fatal(e)
	}
	if !rankMatches(rankJob{Replay: input}, second) {
		t.Fatalf("deterministic replay differs: ticks=%d claim=%+v error=%s", second.Ticks, second.Claim, second.Error)
	}
	altered := input
	claimed := got.Claim
	claimed.Score++
	altered.Stream.Claim = &claimed
	if rankMatches(rankJob{Replay: altered}, second) {
		t.Fatal("accepted altered score")
	}
	t.Logf("replayed %d ticks, %d checkpoints, score %d", ticks, len(second.Checks), second.Claim.Score)
	if os.Getenv("RO_TRADE_TEST_DSN") == "" {
		return
	}
	db := testDB(t)
	if e := endlessSchema(db); e != nil {
		t.Fatal(e)
	}
	owner, _ := testAccount(t, db, 4, 0)
	account := `{"inventory":[{"uid":"fixtureweapon","itemId":1101,"cards":[],"quality":0}],"cards":{},"kafra":0}`
	doc, _ := json.Marshal(map[string]string{"characters.v1": "[" + string(char) + "]", "account.v1": account})
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", doc, owner)
	start, e := towerStart(context.Background(), db, owner, towerMessage{CharID: "replayfixture", Engine: endlessEngine, Build: endlessBuild, Wave: 1})
	if e != nil {
		t.Fatal(e)
	}
	testExec(t, db, "UPDATE endless_local_runs SET seed=?,started_at=UTC_TIMESTAMP(3)-INTERVAL 60 SECOND WHERE id=?", input.Seed, start.ID)
	msg := towerMessage{Runs: input.Stream.Runs, Checks: input.Stream.Checks, Picks: &input.Stream.Picks, Claim: input.Stream.Claim}
	if e = towerUpdateStream(context.Background(), db, owner, start.ID, start.Lease, msg); e != nil {
		t.Fatal(e)
	}
	if status, e := towerFinish(context.Background(), db, owner, start.ID, start.Lease, towerMessage{Claim: msg.Claim}); e != nil || status != "pending" {
		t.Fatal(status, e)
	}
	job, e := nextRankJob(context.Background(), db)
	if e != nil || job.RunID != start.ID {
		t.Fatal(job.RunID, e)
	}
	var original, replayed map[string]any
	if json.Unmarshal(input.Char, &original) != nil || json.Unmarshal(job.Replay.Char, &replayed) != nil {
		t.Fatal("invalid stored character")
	}
	// Match the simulation inputs relevant to this fixture. The original JSON
	// may contain different ordering or empty collections after snapshotting.
	for _, k := range []string{"stats", "job", "promotion", "equipped", "inventory", "endless"} {
		a, _ := json.Marshal(original[k])
		b, _ := json.Marshal(replayed[k])
		if string(a) != string(b) {
			t.Fatalf("snapshot %s differs: %s vs %s", k, a, b)
		}
	}
	if e = finishRankJob(context.Background(), db, job, second, nil); e != nil {
		t.Fatal(e)
	}
	w := httptest.NewRecorder()
	endlessLadder(w, httptest.NewRequest("GET", "/api/ladder?season=all&job=all", nil), db, owner)
	var response struct {
		Me []endlessLadderRow `json:"me"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil || len(response.Me) != 1 || response.Me[0].Score != second.Claim.Score {
		t.Fatalf("verified score not found on original ladder API: %d %s", w.Code, w.Body.String())
	}
	t.Logf("real verified score %d published to the original ladder API", response.Me[0].Score)
}
