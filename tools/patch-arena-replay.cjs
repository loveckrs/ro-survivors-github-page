// Apply the Arena adapters to the vendored bundle at c419114.
// node tools/patch-arena-replay.cjs
const fs=require('node:fs');
const path=require('node:path');
const root=path.resolve(__dirname,'..','ro-survivors-frontend-2026-12-02');
const bundle=path.join(root,'build/main-B5fPZH1M.js');
let js=fs.readFileSync(bundle,'utf8');
function edit(old,next) {
  if(js.split(old).length!==2)throw Error("Unexpected bundle anchor: "+old.slice(0,130));
  js=js.replace(old,()=>next);
}
edit('const ec=Number(new URLSearchParams(location.search).get("demo"))||(rankVerifierKey?-1:0);',
     fs.readFileSync(path.join(__dirname,'arena-replay-client.js'),'utf8')+
     'const ec=Number(new URLSearchParams(location.search).get("demo"))||(rankVerifierKey||roArenaVerifierKey?-1:0);');
edit('rankVerifierKey?roTowerRankReplay(rankVerifierKey):sW(ec)',
     'roArenaVerifierKey?roArenaVerify(roArenaVerifierKey):rankVerifierKey?roTowerRankReplay(rankVerifierKey):sW(ec)');
edit('if(rankVerifierKey)void roTowerReplayError(rankVerifierKey,u);',
     'if(rankVerifierKey)void roTowerReplayError(rankVerifierKey,u);if(roArenaVerifierKey)void roArenaReplayError(roArenaVerifierKey,u);');
edit('rankVerifierKey&&void roTowerReplayError(rankVerifierKey,a),Gt==null',
     'rankVerifierKey&&void roTowerReplayError(rankVerifierKey,a),roArenaVerifierKey&&void roArenaReplayError(roArenaVerifierKey,a),Gt==null');
edit('const c=s==="endless";\n  const standalone=isStandaloneGame();',
     'const c=s==="endless";\n  const standalone=isStandaloneGame();\n  let arenaSpec=i?.arena??null;');
edit('const y=!!m.story||!!m.arena,p=!standalone&&!a.dev&&a.id!=="dev"&&!c?await Z4(',
     'const y=!!m.story||!!m.arena,p=!standalone&&!a.dev&&a.id!=="dev"&&!c&&!arenaSpec?await Z4(');
edit('const b=p.sl;!a.dev&&a.id!=="dev"&&PD(),W||(re.releaseScene([m.map,Hf]),re.parkMap(Hf));const v=Zn(a),x=c?gA([0]):ZV(s);',
     `const b=p.sl;
  if(!arenaSpec&&s===roArenaID&&!e&&!n&&!i&&Uc()){
    const key=Kt(se.id).runKey;
    try{
      await nT();
      const order=await et("POST","arena/start",{key,char:a.id,bank:t.bank===1?1:0});
      if(order.char?.id===a.id&&Number.isInteger(order.seed)&&order.seed>0){
        arenaSpec={...order,key};a=order.char;t={...An,bank:order.bank};
      }
    }catch{}
  }
  !a.dev&&a.id!=="dev"&&PD(),W||(re.releaseScene([m.map,Hf]),re.parkMap(Hf));const v=arenaSpec?Zn(a,roArenaPets(arenaSpec)):Zn(a),x=c?gA([0]):ZV(s);`);
edit('re.loadSheets([...x,...k,...v?[Wo(oo(v))]:[]])',
     're.loadSheets([...x,...k,...v?[Wo(oo(v,arenaSpec?roArenaPets(arenaSpec):void 0))]:[]])');
edit('else{sw(Gk()),W=new Is(Es,Oc(a),M,yg(a),E,s),W.localStageLoot=standalone',
     'else{arenaSpec&&hm(lq()),sw(arenaSpec?.seed??Gk()),W=new Is(Es,Oc(a),M,yg(a,arenaSpec?roArenaPets(arenaSpec):void 0),E,s),W.localStageLoot=standalone');
edit(':_I(),W.perksMax={...W.perksLeft},W.jobLabel=',
     ':arenaSpec?roArenaPerks(arenaSpec):_I(),W.perksMax={...W.perksLeft},arenaSpec&&roArenaAttach(W,arenaSpec,!!i?.arena),W.jobLabel=');
edit(':!c&&!a.dev&&a.id!=="dev"&&Uc()&&(mu=new HG(',
     ':!c&&!i&&!a.dev&&a.id!=="dev"&&Uc()&&(mu=new HG(');
edit('i&&(W.replayMoves=i.moves??q1(i.runs??[])',
     'i&&!i.arena&&(W.replayMoves=i.moves??q1(i.runs??[])');
edit('function yg(a){var y,p,b;', 'function yg(a,arenaPets){var y,p,b;');
edit('const m=Zn(a);if(m)for(const v of F5(m))','const m=Zn(a,arenaPets);if(m)for(const v of F5(m,arenaPets))');
edit('function Zn(a){return a.pet&&mg(a.pet)?a.pet:null}',
     'function Zn(a,pets){return a.pet&&mg(a.pet,pets)?a.pet:null}');
edit('function Gw(a,e,t,s,n){a.hand={level:e};','function Gw(a,e,t,s,n){roArenaOffer(a,"level",e);a.hand={level:e};');
edit('function _b(a,e,t,s,n,o){a.hand={chest:e,cost:t};',
     'function _b(a,e,t,s,n,o){roArenaOffer(a,"chest",e);a.hand={chest:e,cost:t};');
edit('a&&(y!=null&&y.arena)&&eB(Object.fromEntries(W.killsBy)).then(v=>',
     'a&&(y!=null&&y.arena)&&roArenaPrize(W,W.roArena?.spec.key).then(v=>');
edit('this.over=!0,this.isHost&&this.link.send({k:"over",win:e})',
     'this.over=!0,this.isHost&&(this.sendMobs(),this.link.send({k:"over",win:e}))');
edit('if(!se||Mt())return{ok:!0,sl:!1};const u=Kt(se.id);if(e&&u.run','if(!se||Mt())return{ok:!0,sl:!1};if(!e&&wf&&a==="louyang"){const current=se;try{await Ys()}catch{return{ok:!1,sl:!1}}if(se!==current)return{ok:!1,sl:!1}}const u=Kt(se.id);if(e&&u.run');
edit('if(ka!==g||se!==m)return{ok:!1,sl:!1};ka=null,p.fx','if(ka!==g||se!==m)return{ok:!1,sl:!1};p.doc&&Number.isInteger(p.rev)&&p.rev>=Kt(m.id).rev&&Qo(m.id,p.rev,p.doc);ka=null,p.fx');
edit("title=\"${d(Xs[s]??\"\")}\">`).join(\"\"),t=a.cards.map","title=\"${d(Xs[s]??\"\")}\">`).join(\"\")+roServerLootJewels(a.jewels),t=a.cards.map");
fs.writeFileSync(bundle,js);
const sw=path.join(root,'sw.js');
let code=fs.readFileSync(sw,'utf8');
const match=code.match(/const PRECACHE = JSON.parse\(atob\('([^']+)'\)\);/);
if(!match||!code.includes('towerrank01-guest01'))throw Error("Unexpected service worker version");
const entries=JSON.parse(Buffer.from(match[1],'base64').toString());
const entry=entries.find(x=>x[0]==='build/main-B5fPZH1M.js');
if(!entry)throw Error('Missing precache bundle');
entry[1]=Buffer.byteLength(js);
code=code.replace(match[1],Buffer.from(JSON.stringify(entries)).toString('base64')).replace('towerrank01-guest01','towerrank01-guest01-drops01-arena01');
fs.writeFileSync(sw,code);
