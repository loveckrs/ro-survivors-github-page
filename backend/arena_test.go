package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func arenaTestReplay() *arenaReplay {
	return &arenaReplay{Ticks: 3600, Moves: []int{0, 0, 3600}, Checks: strings.Fields(strings.Repeat("01234567 ", 120)), Actions: [][]int{{0, 3, 0}, {3600, 1, -1}}}
}
func TestArenaOriginalProof(t *testing.T) {
	r := arenaTestReplay()
	if len(arenaBosses) != 40 || !arenaReplayValid(r, 60000) {
		t.Fatalf("fixture rejected; bosses=%d", len(arenaBosses))
	}
	r.Moves[0], r.Moves[1] = 1024, 1024
	if arenaReplayValid(r, 60000) {
		t.Fatal("movement norm overflow accepted")
	}
	r.Moves[0], r.Moves[1] = 0, 0
	if arenaReplayValid(r, 1000) {
		t.Fatal("fast-forward accepted")
	}
	r.Checks[0] = "evil"
	if arenaReplayValid(r, 60000) {
		t.Fatal("bad hash accepted")
	}
	r = arenaTestReplay()
	r.Actions[1][1] = 4
	if arenaReplayValid(r, 60000) {
		t.Fatal("non-chest cancel accepted")
	}
	r = arenaTestReplay()
	spec := arenaEnvelope{Replay: r}
	got := arenaPlayback{Won: true, Ticks: r.Ticks, Checks: append([]string(nil), r.Checks...), Kills: map[string]int{}}
	for _, id := range arenaBosses {
		got.Kills[id] = 1
	}
	if !arenaMatches(spec, got) {
		t.Fatal("exact simulated victory not recognized")
	}
	delete(got.Kills, "dark_snake_lord")
	if arenaMatches(spec, got) {
		t.Fatal("missing boss counted as win")
	}
	got.Kills["dark_snake_lord"] = 1
	got.Checks[0] = "01234568"
	if arenaMatches(spec, got) {
		t.Fatal("different replay hash counted as win")
	}
}

func TestArenaStatsBound(t *testing.T) {
	for _, c := range []struct {
		level, str int
		want       bool
	}{{1, 23, false}, {1, 21, false}, {1, 20, true}, {99, 99, true}, {99, 100, false}, {100, 1, false}} {
		raw := json.RawMessage(fmt.Sprintf(`{"level":%d,"stats":{"str":%d,"agi":1,"vit":1,"int":1,"dex":1,"luk":1}}`, c.level, c.str))
		if arenaStatsValid(raw) != c.want {
			t.Fatalf("base level %d strength %d expected %t", c.level, c.str, c.want)
		}
	}
}

func TestMariaDBArenaAwardOnce(t *testing.T) {
	db := testDB(t)
	for _, setup := range []func() error{func() error { return endlessSchema(db) }, func() error { return mailSchema(db) }, func() error { return arenaSchema(db) }} {
		if e := setup(); e != nil {
			t.Fatal(e)
		}
	}
	a, _ := testAccount(t, db, 4, 0)
	b, _ := testAccount(t, db, 4, 0)
	const char = "arena-char"
	save, _ := json.Marshal(map[string]string{
		"account.v1":      `{"inventory":[],"cards":{},"kafra":0}`,
		"characters.v1":   `[{"id":"arena-char","name":"Arena","job":"swordsman","level":20,"equipped":{},"look":{"gender":"m"}}]`,
		"achievements.v1": `{"kills":{}}`,
		"pets.v1":         `{"pets":{}}`,
	})
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", save, a)
	ctx := context.Background()
	newRun := func(key string, group any) {
		t.Helper()
		testExec(t, db, "INSERT INTO game_runs(account_id,run_key,stage,char_id) VALUES(?,?,?,?)", a, key, arenaStage, char)
		testExec(t, db, "INSERT INTO op_runs(account_id,run_key,stage,group_key) VALUES(?,?,?,?)", a, key, arenaStage, group)
	}
	newRun("group", "group-test")
	if _, e := arenaStart(ctx, db, a, arenaRequest{Key: "group", Char: char}); endlessWhy(e) != "bad" {
		t.Fatalf("group accepted: %v", e)
	}
	// A stale Endless profile must not replace current Arena level.
	testExec(t, db, "INSERT INTO endless_progress(account_id,char_id,upgrades,skills,verified) VALUES(?,?,'{}','[]',?)", a, char,
		`{"level":1,"jobLevel":1,"mvps":[],"promotion":null}`)
	for i := 0; i < 5; i++ {
		key := fmt.Sprintf("abandoned-%d", i)
		newRun(key, nil)
		if _, e := arenaStart(ctx, db, a, arenaRequest{Key: key, Char: char}); e != nil {
			t.Fatalf("unawarded Arena attempt limited: %v", e)
		}
	}
	newRun("win-1", nil)
	p, e := arenaStart(ctx, db, a, arenaRequest{Key: "win-1", Char: char, Bank: 1})
	if e != nil || p.Bank != 1 || p.Seed == 0 || len(p.Char) == 0 || len(p.Ach) == 0 || len(p.Pets) == 0 {
		t.Fatalf("arena start: %+v %v", p, e)
	}
	var fresh struct {
		Level int `json:"level"`
	}
	if json.Unmarshal(p.Char, &fresh) != nil || fresh.Level != 20 {
		t.Fatal("Arena did not snapshot the current saved level")
	}
	repeat, e := arenaStart(ctx, db, a, arenaRequest{Key: "win-1", Char: char, Bank: 1})
	if e != nil || repeat.Seed != p.Seed {
		t.Fatalf("arena retry changed original seed: %+v %v", repeat, e)
	}
	if _, e = arenaPrize(ctx, db, b, arenaRequest{Key: "win-1", Replay: arenaTestReplay()}); endlessWhy(e) != "verificationUnavailable" {
		t.Fatalf("other account submitted run: %v", e)
	}
	testExec(t, db, "UPDATE arena_runs SET created_at=UTC_TIMESTAMP()-INTERVAL 3 MINUTE WHERE account_id=? AND run_key='win-1'", a)
	if v, e := arenaPrize(ctx, db, a, arenaRequest{Key: "win-1", Replay: arenaTestReplay()}); e != nil || !v.Queued {
		t.Fatalf("enqueue: %+v %v", v, e)
	}
	job, e := arenaNextJob(ctx, db)
	if e != nil || job.Owner != a || job.Key != "win-1" {
		t.Fatalf("queue fetch %+v %v", job, e)
	}
	proof := arenaPlayback{Won: true, Ticks: job.Data.Replay.Ticks, Checks: job.Data.Replay.Checks, Kills: map[string]int{}}
	for _, k := range arenaBosses {
		proof.Kills[k] = 1
	}
	if e = arenaFinishJob(ctx, db, job, proof, nil); e != nil {
		t.Fatal(e)
	}
	if v, e := arenaPrize(ctx, db, a, arenaRequest{Key: "win-1"}); e != nil || v.Got == nil || *v.Got != 1 {
		t.Fatalf("confirmed: %+v %v", v, e)
	}
	view, e := readMail(ctx, db, a)
	if e != nil || view.Pending != 1 || len(view.Mail) != 1 {
		t.Fatalf("single prize mail: %+v %v", view, e)
	}
	mid := view.Mail[0].ID
	if _, e = applyMailClaim(ctx, db, a, mid); e != nil {
		t.Fatal(e)
	}
	if _, e = applyMailClaim(ctx, db, a, mid); !errors.Is(e, errTradeMissing) {
		t.Fatalf("duplicate attachment claim: %v", e)
	}
	_, saved, pub := testGet(t, db, a)
	if saved.Cards[arenaPrizeCard] != 1 || strings.Contains(fmt.Sprint(pub), fmt.Sprint(arenaPrizeCard)) {
		t.Fatalf("arena card not bound: save=%+v trade=%+v", saved.Cards, pub)
	}
	if _, e = mailDelete(ctx, db, a, mid); e != nil {
		t.Fatal(e)
	}
	if e = arenaFinishJob(ctx, db, job, proof, nil); e != nil {
		t.Fatal(e)
	}
	if v, e := arenaPrize(ctx, db, a, arenaRequest{Key: "win-2"}); e != nil || v.Got == nil || *v.Got != 0 {
		t.Fatalf("second prize: %+v %v", v, e)
	}
	view, e = readMail(ctx, db, a)
	if e != nil || len(view.Mail) != 0 {
		t.Fatalf("a deleted prize was recreated: %+v %v", view, e)
	}
}
