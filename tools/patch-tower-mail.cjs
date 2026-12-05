const fs = require("node:fs");
const path = require("node:path");
const frontend = path.resolve(__dirname, "../ro-survivors-frontend-2026-12-02");
const bundle = path.join(frontend, "build/main-B5fPZH1M.js");
let source = fs.readFileSync(bundle, "utf8");
function once(a,b){
  const p=source.indexOf(a);
  if(p<0||p!==source.lastIndexOf(a))throw Error("tower mail anchor: "+a);
  source=source.slice(0,p)+b+source.slice(p+a.length);
}
// Common handler for start, resume and auto reconnect. Use the same local
// notice as solo/party combat; the event contains no mail contents.
once('message(e){var t,s,n;e.t==="resumed"?','message(e){if(e.t==="mail"){roRunMailNotice();return}var t,s,n;e.t==="resumed"?');
const swFile=path.join(frontend,"sw.js");
let sw=fs.readFileSync(swFile,"utf8");
const m=sw.match(/atob\('([^']+)'\)/), v=sw.match(/const SHELL = '([^']+)';/);
if(!m||!v||v[1].includes("-towermail01"))throw Error("unexpected tower mail service worker layout");
const manifest=JSON.parse(Buffer.from(m[1],"base64").toString("utf8"));
const rows=manifest.filter(row=>row[0]==="build/main-B5fPZH1M.js");
if(rows.length!==1)throw Error("expected one manifest row for main");
rows[0][1]=Buffer.byteLength(source);
sw=sw.replace(m[1],Buffer.from(JSON.stringify(manifest)).toString("base64"))
     .replace(v[0],"const SHELL = '"+v[1]+"-towermail01';");
fs.writeFileSync(bundle,source);
fs.writeFileSync(swFile,sw);
