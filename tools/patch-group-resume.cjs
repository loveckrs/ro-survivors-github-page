const fs = require("node:fs");
const path = require("node:path");
const frontend = path.resolve(__dirname, "../ro-survivors-frontend-2026-12-02");
const bundle = path.join(frontend, "build/main-B5fPZH1M.js");
let source = fs.readFileSync(bundle, "utf8");
function once(a,b){
  const p=source.indexOf(a);
  if(p<0||p!==source.lastIndexOf(a))throw Error("party reconnect anchor: "+a);
  source=source.slice(0,p)+b+source.slice(p+a.length);
}
once('runKey:f,sl:o,gk:o&&i?i:void 0,cap:', 'runKey:f,sl:o,gk:i&&(o||a===roArenaID)?i:void 0,cap:');
once('return a.sl&&a.runKey?{rk:a.runKey,','return (a.sl||a.gk&&a.runStage===roArenaID)&&a.runKey?{rk:a.runKey,');
once('if(!e.members.some(n=>n.mid!==e.me&&n.inRun))return Wf();','if(!e.members.some(n=>n.mid!==e.me&&n.inRun)||e.gk&&e.gk!==t.trip.gk)return;');
const i=source.indexOf('function VV(a,e){'),j=source.indexOf('function K1(a,e)',i);
if(i<0||j<=i||i!==source.lastIndexOf('function VV(a,e){'))throw Error("unexpected party restore block");
source=source.slice(0,i)+`async function VV(a,e){
  const t=st(a),s=e.snap,g=e.trip?.gk,owner=se;
  if(!t)return Wf();
  const expired=()=>{Wf(),Fv=!1,qe(d("Partida del grupo"),d("Ha pasado demasiado tiempo: ya no puedes volver a esa partida."),[{label:d("Vale"),primary:!0}])};
  if(!x3(a)||!s?.rk||!g||!owner)return expired();
  let proof;
  try{proof=await et("POST","op",{op:"runstate",key:s.rk,gk:g,char:a})}
  catch(err){
    if(se!==owner)return;
    if(err instanceof Rt&&err.status===409)return expired();
    Fv=!1;
    return qe(d("Sin conexión"),d("No se pudo conectar con el servidor."),[{label:d("Vale"),primary:!0}]);
  }
  if(se!==owner||!ce)return;
  if(!x3(a)||proof.s!=="open"||proof.gk!==g||proof.runKey!==s.rk||proof.stage!==e.trip.stage)return expired();
  Ua(owner.id,{...Kt(owner.id),run:proof.run,runKey:proof.runKey,runStage:proof.stage,gk:g,sl:proof.sl===!0,cap:proof.sl?R4(proof.cap)??void 0:void 0,seed:proof.sl?proof.seed:void 0});
  ve("stages"),ve("npc-dialog"),Xf=g,Ws(),Zi(t,s,Sn(s.difficulty??e.trip.diff),proof.stage,[]);
}`+source.slice(j);
once('class FU{constructor(e,t,s,n=[])','class FU{constructor(e,t,s,n=[],roGroup)');
once('new GG(DG(),()=>({name:o,look:s})','new GG(DG(),()=>({name:o,look:s,...roGroup?{party:roGroup}:{}})');
once('new FU(W,a.name,Yf(a),n)','new FU(W,a.name,Yf(a),n,g)');
once('!this.opened&&this.url!==Ac()&&(this.url=Ac())','!this.opened&&!this.hello().party&&this.url!==Ac()&&(this.url=Ac())');
once('if(new URLSearchParams(location.search),W.world3d.loading){','if(n&&g&&!e&&Ts(),new URLSearchParams(location.search),W.world3d.loading){');
const swFile=path.join(frontend,"sw.js");
let sw=fs.readFileSync(swFile,"utf8");
const m=sw.match(/atob\('([^']+)'\)/), v=sw.match(/const SHELL = '([^']+)';/);
if(!m||!v||v[1].includes("-groupresume01"))throw Error("unexpected party service worker layout");
const manifest=JSON.parse(Buffer.from(m[1],"base64").toString("utf8"));
const rows=manifest.filter(row=>row[0]==="build/main-B5fPZH1M.js");
if(rows.length!==1)throw Error("expected one manifest row for main");
rows[0][1]=Buffer.byteLength(source);
sw=sw.replace(m[1],Buffer.from(JSON.stringify(manifest)).toString("base64"))
     .replace(v[0],"const SHELL = '"+v[1]+"-groupresume01';");
fs.writeFileSync(bundle,source);
fs.writeFileSync(swFile,sw);
