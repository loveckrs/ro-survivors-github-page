const fs = require("node:fs");
const path = require("node:path");
const frontend = path.resolve(__dirname, "../ro-survivors-frontend-2026-12-02");
const bundle = path.join(frontend, "build/main-B5fPZH1M.js");
const helper = fs.readFileSync(path.join(__dirname, "arena-replay-client.js"), "utf8");
let source = fs.readFileSync(bundle, "utf8");
function replaceArenaRecorder(source, helper) {
  const marker="// Embedded in the shipped bundle by tools/patch-arena-replay.cjs.";
  const end='const ec=Number(new URLSearchParams(location.search).get("demo"))';
  const i=source.indexOf(marker), j=source.indexOf(end,i);
  if(!helper.startsWith(marker)||i<0||j<=i||i!==source.lastIndexOf(marker))throw Error("unexpected Arena bundle anchors");
  return source.slice(0,i)+helper.trimEnd()+"\n"+source.slice(j);
}
source=replaceArenaRecorder(source,helper);
const swFile=path.join(frontend,"sw.js");
let sw=fs.readFileSync(swFile,"utf8");
const m=sw.match(/atob\('([^']+)'\)/),v=sw.match(/const SHELL = '([^']+)';/);
if(!m||!v)throw Error("unexpected Arena service worker layout");
const manifest=JSON.parse(Buffer.from(m[1],"base64").toString("utf8"));
const rows=manifest.filter(row=>row[0]==="build/main-B5fPZH1M.js");
if(rows.length!==1)throw Error("expected one manifest row for main");
rows[0][1]=Buffer.byteLength(source);
const suffix="-arena-long01";
sw=sw.replace(m[1],Buffer.from(JSON.stringify(manifest)).toString("base64"));
if(!v[1].endsWith(suffix))sw=sw.replace(v[0],"const SHELL = '"+v[1]+suffix+"';");
fs.writeFileSync(bundle,source);
fs.writeFileSync(swFile,sw);
