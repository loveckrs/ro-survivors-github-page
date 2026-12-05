const fs = require("node:fs");
const path = require("node:path");
const frontend = path.resolve(__dirname, "../ro-survivors-frontend-2026-12-02");
const bundle = path.join(frontend, "build/main-B5fPZH1M.js");
let source = fs.readFileSync(bundle, "utf8");
function once(a,b){
  const p=source.indexOf(a);
  if(p<0||p!==source.lastIndexOf(a))throw Error("mail anchor: "+a);
  source=source.slice(0,p)+b+source.slice(p+a.length);
}
once('n.t==="status"&&ol(n.s)}catch{}},t.onclose=s=>', 'n.t==="status"?ol(n.s):n.t==="mail"&&roRunMailNotice()}catch{}},t.onclose=s=>');
once('if(s.t==="status")return ol(s.s);s.t==="runWelcome"?', 'if(s.t==="status")return ol(s.s);if(s.t==="mail")return roRunMailNotice();s.t==="runWelcome"?');
once('function VA(a,e,t){', 'function roRunMailNotice(){if(W&&yt)yt.toast(d("Te ha llegado una carta: pásate por el Cartero de la plaza."))}function VA(a,e,t){');
const swFile=path.join(frontend,"sw.js");
let sw=fs.readFileSync(swFile,"utf8");
const m=sw.match(/atob\('([^']+)'\)/), v=sw.match(/const SHELL = '([^']+)';/);
if(!m||!v||v[1].includes("-mailpush01"))throw Error("unexpected mail service worker layout");
const manifest=JSON.parse(Buffer.from(m[1],"base64").toString("utf8"));
const rows=manifest.filter(row=>row[0]==="build/main-B5fPZH1M.js");
if(rows.length!==1)throw Error("expected one manifest row for main");
rows[0][1]=Buffer.byteLength(source);
sw=sw.replace(m[1],Buffer.from(JSON.stringify(manifest)).toString("base64"))
     .replace(v[0],"const SHELL = '"+v[1]+"-mailpush01';");
fs.writeFileSync(bundle,source);
fs.writeFileSync(swFile,sw);
