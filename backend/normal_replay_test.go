package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type normalBrowserFixture struct {
	normalReplaySpec
	TestCapture bool `json:"testNormalCapture"`
	TestVictory bool `json:"testNormalVictory,omitempty"`
}

type normalBrowserResult struct {
	normalPlayback
	Recorded arenaReplay `json:"recorded"`
}

func TestNormalOriginalBrowserReplay(t *testing.T) {
	browser := os.Getenv("RO_NORMAL_TEST_BROWSER")
	if browser == "" {
		t.Skip("RO_NORMAL_TEST_BROWSER needed")
	}
	root, e := filepath.Abs("../ro-survivors-frontend-2026-12-02")
	if e != nil {
		t.Fatal(e)
	}
	player := json.RawMessage(`{"id":"normalfixture","name":"Normal Fixture","job":"swordsman","level":12,"jobLevel":10,"mvpsDefeated":[],"look":{"job":"swordsman","gender":"m","hair":1,"hairColor":0,"cloth":0},"stats":{"str":20,"agi":10,"vit":10,"int":1,"dex":20,"luk":1},"talents":{},"inventory":[{"uid":"normalweapon","itemId":1101,"cards":[],"quality":0}],"equipped":{"weapon":"normalweapon"},"cards":{}}`)
	a, _ := normalDifficulty(nil)
	partial := 3500
	victory := os.Getenv("RO_NORMAL_TEST_TICKS") == "victory"
	if victory {
		partial = 46000
		player = json.RawMessage(`{"id":"normalfixture","name":"Normal Fixture","job":"archer","promotion":"hunter","level":99,"jobLevel":50,"mvpsDefeated":[],"look":{"job":"archer","gender":"m","hair":1,"hairColor":0,"cloth":0},"stats":{"str":12000000,"agi":10000,"vit":10000000,"int":10000000,"dex":20000000,"luk":1000000},"talents":{},"inventory":[{"uid":"fixtureweapon","itemId":1701,"cards":[],"quality":0}],"equipped":{"weapon":"fixtureweapon"},"cards":{}}`)
	}
	if os.Getenv("RO_NORMAL_TEST_TICKS") == "large" {
		partial = 10000
		player = json.RawMessage(`{"id":"normalfixture","name":"Normal Fixture","job":"swordsman","level":1,"jobLevel":1,"mvpsDefeated":[],"look":{"job":"swordsman","gender":"m","hair":1,"hairColor":0,"cloth":0},"stats":{"str":1,"agi":1,"vit":1,"int":1,"dex":1,"luk":1},"talents":{},"inventory":[],"equipped":{},"cards":{}}`)
	}
	spec := normalReplaySpec{arenaEnvelope: arenaEnvelope{Seed: 97, Char: player, Replay: &arenaReplay{Ticks: partial, Moves: []int{}, Checks: make([]string, partial/30)}}, Key: "normalfixture", Stage: "prontera", DropSeed: 341, Cap: soloMakeCap(soloDropData.Stages["prontera"]), Diff: a}
	recorder := localReplayBrowser[normalBrowserFixture, normalBrowserResult](browser, normalTestFrontend(t, root, true), "/_normal_replay/", "normalVerifier")
	verifier := localReplayBrowser[normalReplaySpec, normalPlayback](browser, normalTestFrontend(t, root, false), "/_normal_replay/", "normalVerifier")
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	capture, e := recorder(ctx, normalBrowserFixture{normalReplaySpec: spec, TestCapture: true, TestVictory: victory})
	if e != nil || capture.Error != "" || capture.Ticks < 60 || (partial == 3500 && len(capture.Kills) == 0) || !normalReplayValid(&capture.Recorded, 999999, 1) {
		t.Fatalf("failed capture: ticks=%d kills=%v error=%q err=%v", capture.Ticks, capture.Kills, capture.Error, e)
	}
	spec.Replay = &capture.Recorded
	actual, e := verifier(ctx, spec)
	if e != nil || !reflect.DeepEqual(capture.normalPlayback, actual) {
		for i, hash := range actual.Checks {
			if i >= len(capture.Checks) || hash != capture.Checks[i] {
				t.Logf("first differing checkpoint %d", i)
				break
			}
		}
		t.Fatalf("replay outcomes mismatch: captured %d ticks %v kills, actual %d ticks %v kills; %q %v", capture.Ticks, capture.Kills, actual.Ticks, actual.Kills, actual.Error, e)
	}
	if victory && (!actual.Ended || !actual.Won || actual.Kills["mastering"] != 1) {
		t.Fatal("expected original full boss victory")
	}
	if partial != 3500 && !victory && (!actual.Ended || actual.Won) {
		t.Fatal("expected natural engine death")
	}
	t.Logf("original normal stage replay: %d ticks %d kills %v actions %d", actual.Ticks, actual.TotalKills, actual.Kills, len(spec.Replay.Actions))
}

func normalTestFrontend(t *testing.T, root string, capture bool) string {
	t.Helper()
	dest := t.TempDir()
	entries, e := os.ReadDir(root)
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range entries {
		if p.Name() == "build" || p.Name() == "sw.js" {
			continue
		}
		if e = os.Symlink(filepath.Join(root, p.Name()), filepath.Join(dest, p.Name())); e != nil {
			t.Fatal(e)
		}
	}
	build := filepath.Join(dest, "build")
	if e = os.Mkdir(build, 0700); e != nil {
		t.Fatal(e)
	}
	entries, e = os.ReadDir(filepath.Join(root, "build"))
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range entries {
		src, dst := filepath.Join(root, "build", p.Name()), filepath.Join(build, p.Name())
		if p.Name() != "main-B5fPZH1M.js" {
			if e = os.Symlink(src, dst); e != nil {
				t.Fatal(e)
			}
			continue
		}
		b, e := os.ReadFile(src)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(dst, b, 0600); e != nil {
			t.Fatal(e)
		}
		if !strings.Contains(string(b), "roNormalVerifierKey") {
			if out, e := exec.Command("node", "../tools/patch-normal-proof.cjs", dst).CombinedOutput(); e != nil {
				t.Fatalf("%v: %s", e, out)
			}
		}
		if !capture {
			continue
		}
		b, e = os.ReadFile(dst)
		if e != nil {
			t.Fatal(e)
		}
		anchor := "    const moves=game.replayMoves;\n    let ai=0;\n    while(game.ticks<=trace.ticks)"
		idx := strings.Index(string(b), "async function roNormalVerify(")
		if idx < 0 || !strings.Contains(string(b[idx:]), anchor) {
			t.Fatal("capture anchor missing")
		}
		source := string(b[:idx]) + strings.Replace(string(b[idx:]), anchor, `    if(spec.testNormalCapture){
      game.replayMoves=null;
      roArenaRecordMoves(game,game.roArena.moves);
      const actions=[];
      for(let n=0;game.ticks<trace.ticks&&n<trace.ticks*3;n++){
        if(game.state==="over")break;
        if(game.state==="levelup"){
          const current=game.roArena.offer;
          if(!current||!current.choices.length)throw Error("fixture missing choice at "+game.ticks);
          const kind={level:0,chest:1,deity:2}[current.type];
          actions.push([game.ticks,kind,0]);
          hm(game.runCtx);
          if(!roArenaApply(game,kind,0))throw Error("fixture invalid choice at "+game.ticks);
        }else{
          const old=game.ticks;
          if(spec.testNormalVictory&&old%15===0){
            const here=game.player, best=game.bosses.filter(e=>!e.dead).sort((a,b)=>{
              const d=e=>(e.x-here.x)**2+(e.y-here.y)**2;
              return d(a)-d(b);
            })[0];
            game.movePath=best&&Math.hypot(best.x-here.x,best.y-here.y)>110?[{x:best.x,y:best.y}]:null;
          }
          game.tick(Is.STEP);
          if(old===game.ticks)throw Error("fixture stalled at "+old);
        }
        if(n%300===0)await new Promise(resolve=>setTimeout(resolve,0));
      }
      await roNormalReplayReport(key,{ticks:game.ticks,checks:game.checks,won:game.roArena.won,ended:game.state==="over",kills:Object.fromEntries(game.killsBy),
        secs:game.time,disc:game.lootDisc(),dr:game.dropsOut(),sk:C3(game),baseExp:game.charExp.base,jobExp:game.charExp.job,level:game.level,totalKills:game.kills,mvps:game.mvpsKilled,
        recorded:{ticks:game.ticks,moves:game.roArena.moves,checks:game.checks,actions}});
      return;
    }
`+anchor, 1)
		if e = os.WriteFile(dst, []byte(source), 0600); e != nil {
			t.Fatal(e)
		}
	}
	return dest
}

func TestMariaDBNormalReplaySettlement(t *testing.T) {
	db := testDB(t)
	if err := normalReplaySchema(db); err != nil {
		t.Fatal(err)
	}
	id, session := testAccount(t, db, 4, 0)
	_, outsider := testAccount(t, db, 4, 0)
	save := map[string]string{"account.v1": `{"inventory":[],"cards":{},"kafra":0}`, "characters.v1": `[{"id":"normal-char","name":"Fixture","job":"swordsman","level":20,"levelRules":5,"jobLevel":1,"record":{},"equipped":{},"look":{"gender":"m"},"pet":"poring"}]`,
		"pets.v1": `{"pets":{"poring":{"intimacy":250,"at":1}}}`}
	raw, _ := json.Marshal(save)
	testExec(t, db, "UPDATE account_saves SET doc=? WHERE account_id=?", raw, id)
	key := "normal-proof"
	if err := registerOpRun(context.Background(), db, id, key, "prontera", ""); err != nil {
		t.Fatal(err)
	}
	testExec(t, db, "INSERT INTO game_runs(account_id,run_key,stage,char_id) VALUES(?,?,'prontera','normal-char')", id, key)
	if _, err := soloRegister(context.Background(), db, id, key, "prontera", soloSettings(1, 1, false)); err != nil {
		t.Fatal(err)
	}
	testExec(t, db, "UPDATE op_runs SET started_at=UTC_TIMESTAMP()-INTERVAL 60 SECOND WHERE account_id=? AND run_key=?", id, key)
	normalReplayService.Lock()
	old, ready := normalReplayService.verify, normalReplayService.schemaReady
	normalReplayService.verify = func(context.Context, normalReplaySpec) (normalPlayback, error) {
		return normalPlayback{}, errors.New("fixture worker invoked from HTTP")
	}
	normalReplayService.schemaReady = true
	normalReplayService.Unlock()
	t.Cleanup(func() {
		normalReplayService.Lock()
		normalReplayService.verify, normalReplayService.schemaReady = old, ready
		normalReplayService.Unlock()
	})
	mux := http.NewServeMux()
	normalProofRoutes(mux, db)
	opRoutes(mux, db, newRunHub(db))
	post := func(token, path string, body any, status int) []byte {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", path, bytes.NewReader(raw))
		req.Header.Set("x-session", token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %d want %d: %s", path, w.Code, status, w.Body.String())
		}
		return w.Body.Bytes()
	}
	args := normalReplayRequest{Key: key}
	post(outsider, "/api/normal-proof/start", args, 409)
	var spec normalReplaySpec
	if post(session, "/api/normal-proof/start", args, 200) == nil {
		t.Fatal("missing specification")
	}
	if err := json.Unmarshal(post(session, "/api/normal-proof/start", args, 200), &spec); err != nil || spec.Stage != "prontera" || spec.Seed == 0 || spec.DropSeed == 0 {
		t.Fatalf("bad frozen setup %v %v", spec, err)
	}
	forged := map[string]any{"op": "loot", "key": key, "secs": 57, "kills": map[string]int{"poring": 1000}, "disc": 9000}
	post(session, "/api/op", forged, 429)
	args.Replay = &arenaReplay{Ticks: 6000, Checks: []string{}, Moves: []int{0, 0, 6000}}
	post(session, "/api/normal-proof/finish", args, 409)
	args.Replay = &arenaReplay{Ticks: 29, Checks: []string{}, Moves: []int{0, 0, 29}, Actions: [][]int{}}
	if raw := post(session, "/api/normal-proof/finish", args, 200); !bytes.Contains(raw, []byte("queued")) {
		t.Fatal(string(raw))
	}
	job, err := nextNormalReplay(context.Background(), db)
	if err != nil || job.owner != id || job.spec.Replay.Ticks != 29 {
		t.Fatalf("claim queued proof %v %v", job, err)
	}
	authentic := normalPlayback{arenaPlayback: arenaPlayback{Ticks: 29, Checks: []string{}, Kills: map[string]int{}}, Secs: 25, Level: 1, BaseEXP: 120, JobEXP: 1}
	if err = saveNormalReplay(context.Background(), db, job, authentic, nil); err != nil {
		t.Fatal(err)
	}
	if raw := post(session, "/api/normal-proof/finish", normalReplayRequest{Key: key}, 200); !bytes.Contains(raw, []byte("verified")) {
		t.Fatal(string(raw))
	}
	type result struct {
		Rev     uint64
		Doc     map[string]string
		Granted opGrant
	}
	for i := 0; i < 2; i++ {
		var r result
		if err = json.Unmarshal(post(session, "/api/op", forged, 200), &r); err != nil || r.Rev != 1 || len(r.Granted.Gear)+len(r.Granted.Cards)+len(r.Granted.Eggs) != 0 || !strings.Contains(r.Doc["characters.v1"], `"exp":120`) || !strings.Contains(r.Doc["pets.v1"], `"intimacy":255`) {
			t.Fatalf("verified XP/pet/loot atomicity result %+v %v", r, err)
		}
	}
	var progress []byte
	if err = db.QueryRow("SELECT progress FROM op_runs WHERE account_id=? AND run_key=?", id, key).Scan(&progress); err != nil || bytes.Contains(progress, []byte("poring")) || bytes.Contains(progress, []byte("9000")) {
		t.Fatalf("client score replaced verification %s %v", progress, err)
	}
}
