const fs = require("node:fs");
const path = require("node:path");
const root = process.argv[2] || path.join(__dirname, "..", "ro-survivors-frontend-2026-12-02");
const main = path.join(root, "build/main-B5fPZH1M.js");
const sw = path.join(root, "sw.js");
function replaceOnce(source, a, b) {
  if (source.split(a).length !== 2) throw new Error("Unexpected source for: " + a);
  return source.replace(a, () => b);
}
const original = fs.readFileSync(main, "utf8");
const marker = "function roCharPhonePanel(a,e)";
const start = original.indexOf(marker);
if (start < 0) throw new Error("Missing mobile character panel");
let mobile = original.slice(start);
mobile = replaceOnce(mobile,
  'J=()=>{roBagBalance();const I=Se("cp-inventory"),P=t.inventory.filter(xe=>Lo(t,xe)&&Ae[xe.itemId]),X=',
  'J=()=>{roBagBalance();const I=Se("cp-inventory"),Ce=nu(t),P=t.inventory.filter(xe=>Lo(t,xe)&&Ae[xe.itemId]&&(!roBagMode||!Ce.has(xe.uid))),X=');
mobile = replaceOnce(mobile, 'const Ce=nu(t),wt=Pt().materials', 'const wt=Pt().materials');
mobile = replaceOnce(mobile,
  'P=h(_??void 0),X=P&&Ae[P.itemId];if(!P||!X||!Lo(t,P)){',
  'P=h(_??void 0),X=P&&Ae[P.itemId],Z=P&&nu(t).get(P.uid);if(!P||!X||!Lo(t,P)||roBagMode&&Z){if(roBagMode&&Z){roBagCompare=false;roBagTarget="";roCharView.closeBag()}');
mobile = replaceOnce(mobile, 'const Z=nu(t).get(P.uid),ae=', 'const ae=');
const output = original.slice(0,start) + mobile;
let worker = fs.readFileSync(sw, "utf8");
worker = replaceOnce(worker, "-unified-phone-gear';", "-unified-phone-gear-visible-bag';");
const match = worker.match(/atob\('([A-Za-z0-9+/=]+)'\)/);
if (!match) throw new Error("Missing precache");
const cache = JSON.parse(Buffer.from(match[1], "base64").toString("utf8"));
const item = cache.find(([name]) => name === "build/main-B5fPZH1M.js");
if (!item || item[1] !== Buffer.byteLength(original)) throw new Error("Stale precache manifest");
item[1] = Buffer.byteLength(output);
worker = replaceOnce(worker, match[1], Buffer.from(JSON.stringify(cache)).toString("base64"));
fs.writeFileSync(main, output);
fs.writeFileSync(sw, worker);
