package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestArenaBrowserReplay(t *testing.T) {
	browser := os.Getenv("RO_ARENA_TEST_BROWSER")
	if browser == "" {
		t.Skip("set RO_ARENA_TEST_BROWSER to a Chromium executable and use full frontend assets")
	}
	original, e := filepath.Abs("../ro-survivors-frontend-2026-12-02")
	if e != nil {
		t.Fatal(e)
	}
	char := json.RawMessage(`{"id":"arenafixture","name":"Arena Fixture","job":"swordsman","promotion":"knight","level":99,"jobLevel":50,"mvpsDefeated":[],"look":{"job":"swordsman","gender":"m","hair":1,"hairColor":0,"cloth":0},"stats":{"str":1500,"agi":200,"vit":200,"int":100,"dex":300,"luk":150},"talents":{},"inventory":[{"uid":"fixtureweapon","itemId":1101,"cards":[],"quality":0}],"equipped":{"weapon":"fixtureweapon"},"cards":{}}`)
	type fixtureSpec struct {
		arenaEnvelope
		Capture     bool `json:"testCapture"`
		ChaseBosses bool `json:"testChaseBosses,omitempty"`
	}
	type fixtureOut struct {
		arenaPlayback
		Recorded  arenaReplay `json:"recorded"`
		GroupWire []struct {
			At     int64           `json:"at"`
			Packet json.RawMessage `json:"packet"`
		} `json:"groupWire"`
	}
	full := os.Getenv("RO_ARENA_TEST_VICTORY") == "1"
	ticks := 3900
	if full {
		// Stress-test fixture only: use a high-stat Archer, but original engine
		// logic, damage, movement, enemy states and victory condition.
		ticks = 30000
		char = json.RawMessage(`{"id":"arenafixture","name":"Arena Fixture","job":"archer","promotion":"hunter","level":99,"jobLevel":50,"mvpsDefeated":[],"look":{"job":"archer","gender":"m","hair":1,"hairColor":0,"cloth":0},"stats":{"str":12000000,"agi":10000,"vit":10000000,"int":10000000,"dex":20000000,"luk":1000000},"talents":{},"inventory":[{"uid":"fixtureweapon","itemId":1701,"cards":[],"quality":0}],"equipped":{"weapon":"fixtureweapon"},"cards":{}}`)
	}
	fixture := fixtureSpec{arenaEnvelope: arenaEnvelope{Seed: 31, Char: char, Bank: 0, Replay: arenaLongTestReplay(ticks)}, Capture: true, ChaseBosses: full}
	temp := arenaFixtureFrontend(t, original)
	recorder := localReplayBrowser[fixtureSpec, fixtureOut](browser, temp, "/_arena_replay/", "arenaVerifier")
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
	defer cancel()
	capture, e := recorder(ctx, fixture)
	if e != nil {
		t.Fatal(e)
	}
	if capture.Error != "" || capture.Ticks < 3600 || len(capture.Recorded.Actions) == 0 || len(capture.Checks) != capture.Ticks/30 {
		t.Fatalf("capture ticks=%d actions=%d checks=%d error=%s", capture.Ticks, len(capture.Recorded.Actions), len(capture.Checks), capture.Error)
	}
	fixture.Replay = &capture.Recorded
	if !arenaReplayValid(fixture.Replay, int64(fixture.Replay.Ticks)*1000/60+6000) {
		t.Fatal("real input trace failed validation")
	}
	verify := arenaBrowserRunner(browser, original)
	result, e := verify(ctx, fixture.arenaEnvelope)
	if e != nil {
		t.Fatal(e)
	}
	if result.Error != "" || result.Ticks != capture.Ticks || strings.Join(result.Checks, ",") != strings.Join(capture.Checks, ",") {
		t.Fatalf("deterministic Arena replay mismatch at %d: %s", result.Ticks, result.Error)
	}
	if full {
		// Test the original FU.sendMobs packet stream as emitted by the
		// game engine, not just hand-written packet fixtures.
		witness := arenaGroupWitness{started: time.Unix(1, 0)}
		for _, event := range capture.GroupWire {
			witness.observe(witness.started.Add(time.Duration(event.At)*time.Millisecond), event.Packet)
		}
		if len(witness.dead) != len(arenaBosses) {
			var missing []string
			for _, id := range arenaBosses {
				if !witness.dead[id] {
					missing = append(missing, id)
				}
			}
			t.Fatalf("original host packets didn't cover the full arena deck: %v", missing)
		}
		t.Logf("original group mob packets: observed all %d arena bosses", len(witness.dead))
		if !result.Won || !arenaMatches(fixture.arenaEnvelope, result) {
			missing := []string{}
			for _, id := range arenaBosses {
				if result.Kills[id] < 1 {
					missing = append(missing, id)
				}
			}
			t.Fatalf("real arena victory fixture did not clear all bosses: won=%t missing=%v", result.Won, missing)
		}
	} else if result.Won || arenaMatches(fixture.arenaEnvelope, result) {
		t.Fatal("partial test battle could award a prize")
	}
	t.Logf("original Arena: replayed %d ticks, %d checkpoints, %d input actions (won=%t, accepts prize=%t)", result.Ticks, len(result.Checks), len(fixture.Replay.Actions), result.Won, arenaMatches(fixture.arenaEnvelope, result))
}

// A brand-new browser runs the pinned original game code. This test-only copy
// replaces the user with an actor picking the first offered choice. The
// production verifier runs untouched in a second browser.
func arenaFixtureFrontend(t *testing.T, original string) string {
	t.Helper()
	temp := t.TempDir()
	for _, entry := range []string{"index.html", "assets", "status.json", "splash", "app-icons", "app-manifest.json", "favicon.ico"} {
		path := filepath.Join(original, entry)
		if _, e := os.Stat(path); e == nil {
			if e = os.Symlink(path, filepath.Join(temp, entry)); e != nil {
				t.Fatal(e)
			}
		}
	}
	origBuild := filepath.Join(original, "build")
	build := filepath.Join(temp, "build")
	if e := os.Mkdir(build, 0755); e != nil {
		t.Fatal(e)
	}
	entries, e := os.ReadDir(origBuild)
	if e != nil {
		t.Fatal(e)
	}
	for _, entry := range entries {
		p := filepath.Join(origBuild, entry.Name())
		dest := filepath.Join(build, entry.Name())
		if entry.Name() != "main-B5fPZH1M.js" {
			if e = os.Symlink(p, dest); e != nil {
				t.Fatal(e)
			}
			continue
		}
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		source := string(b)
		// Match Arena initialization, not the move reader shared with normal proof.
		anchor := "    if(!game?.roArena)throw Error(\"arena initialization\");\n    await game.world3d.whenReady();Es.ticker.stop();\n"
		if strings.Count(source, anchor) != 1 {
			t.Fatal("Arena replay driver anchor not found")
		}
		source = strings.Replace(source, anchor, anchor+`    if(spec.testCapture){
      const actions=[], groupWire=[];
      roArenaRecordMoves(game,game.roArena.moves);
      const bossIDs=new Set(pt[roArenaID].bosses.map(e=>e.id)), knownIDs=new Set;
      const hostWire={game,me:1,nextNid:1,resyncAt:0,prevPos:new Map,known:new Map,
        knownPk:new Set,dropPk:new Set,link:{send(packet){
          const n=packet.n.filter(e=>bossIDs.has(e[1]));
          for(const e of n)knownIDs.add(e[0]);
          const d=packet.d.filter(id=>knownIDs.has(id)),g=packet.g.filter(id=>knownIDs.has(id));
          if(n.length||d.length||g.length)groupWire.push({at:Math.round(game.time*1000),packet:{n,d,g}});
        }}};
      const emit=()=>FU.prototype.sendMobs.call(hostWire);
      if(spec.testChaseBosses){
        const spawn=game.spawn;
        game.spawn=function(...args){
          const previous=game.nextBoss,result=spawn.apply(game,args);
          if(game.nextBoss!==previous)emit();
          return result;
        };
      }
      for(let n=0;game.ticks<trace.ticks&&n<trace.ticks*3;n++){
        if(game.state==="over")break;
        if(game.state==="levelup"){
          const offer=game.roArena.offer;
          if(!offer||!offer.choices.length)throw Error("fixture missing choice at "+game.ticks);
          const kind={level:0,chest:1,deity:2}[offer.type];
          actions.push([game.ticks,kind,0]);
          hm(game.runCtx);
          if(!roArenaApply(game,kind,0))throw Error("fixture invalid choice at "+game.ticks);
        }else{
          const old=game.ticks;
          if(spec.testChaseBosses && game.ticks>3700 && game.ticks%15===0){
            const here=game.player, best=game.bosses.filter(e=>!e.dead).sort((a,b)=>{
              const d=e=>(e.x-here.x)**2+(e.y-here.y)**2;
              return d(a)-d(b);
            })[0];
            if(best && Math.hypot(best.x-here.x,best.y-here.y)>110)game.movePath=[[best.x,best.y]].map(([x,y])=>({x,y}));
            else game.movePath=null;
          }
          game.tick(Is.STEP);
          if(old===game.ticks)throw Error("fixture stalled at "+old);
          if(spec.testChaseBosses&&game.ticks%6===0)emit();
        }
        if(n%300===0)await new Promise(resolve=>setTimeout(resolve,0));
      }
      if(spec.testChaseBosses)emit();
      const p={ticks:game.ticks,moves:game.roArena.moves,checks:game.checks,actions};
      const out={ticks:game.ticks,checks:game.checks,won:game.roArena.won,kills:Object.fromEntries(game.killsBy),recorded:p,groupWire};
      await fetch(path,{method:"POST",headers:{"content-type":"application/json"},body:JSON.stringify(out),credentials:"omit"});
      return;
    }
`, 1)
		if e = os.WriteFile(dest, []byte(source), 0600); e != nil {
			t.Fatal(e)
		}
	}
	return temp
}
