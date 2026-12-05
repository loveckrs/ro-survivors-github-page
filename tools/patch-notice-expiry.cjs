// Prevent an expired warning from flashing or staying at 0:00 until the next poll.
function apply(source) {
  function edit(old, replacement) {
    if (source.split(old).length !== 2) throw Error("Unexpected notice anchor: " + old);
    source = source.replace(old, () => replacement);
  }
  edit('function ol(a){const e=$a.state;',
       'const roNoticeExpired=a=>a.state==="warn"&&(!Number.isFinite(a.at)||a.at<=Date.now());function ol(a){if(roNoticeExpired(a))a={state:"ok"};const e=$a.state;');
  edit('function Hx(a){const e=$a.state==="info";',
       'function Hx(a){if(roNoticeExpired($a)){ol({state:"ok"});return}const e=$a.state==="info";');
  return source;
}
module.exports = apply;
if (require.main === module) {
  const fs = require("node:fs");
  const path = require("node:path");
  const root = path.resolve(__dirname, "../ro-survivors-frontend-2026-12-02");
  const main = path.join(root, "build/main-B5fPZH1M.js");
  const swPath = path.join(root, "sw.js");
  const next = apply(fs.readFileSync(main, "utf8"));
  const sw = fs.readFileSync(swPath, "utf8");
  const precache = sw.match(/const PRECACHE = JSON.parse\(atob\('([^']+)'\)\);/);
  const shell = sw.match(/const SHELL = '([^']+)';/);
  if (!precache || !shell || shell[1].endsWith("-notice-expiry01")) throw Error("Unexpected SW layout");
  const entries = JSON.parse(Buffer.from(precache[1], "base64").toString("utf8"));
  const asset = entries.find(e => e[0] === "build/main-B5fPZH1M.js");
  if (!asset) throw Error("Missing main bundle");
  asset[1] = Buffer.byteLength(next);
  fs.writeFileSync(main, next);
  fs.writeFileSync(swPath, sw.replace(precache[1], Buffer.from(JSON.stringify(entries)).toString("base64"))
    .replace(shell[0], "const SHELL = '" + shell[1] + "-notice-expiry01';"));
}
