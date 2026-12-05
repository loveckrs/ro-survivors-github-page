/* Assemble online code adapters and SW manifest from intact released assets. */
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const [root, baseline, out, ...names] = process.argv.slice(2);
if (!root || !baseline || !out || !names.length) throw Error("expected root, baseline, out, and adapter files");
const mainName = "main-B5fPZH1M.js";
const inMain = fs.readFileSync(path.join(baseline, mainName), "utf8");
const inSW = fs.readFileSync(path.join(baseline, "sw.js"), "utf8");
let source = inMain;
for (const name of names) {
  const adapter = require(path.resolve(root, "tools", name));
  const apply = typeof adapter === "function" ? adapter : adapter.apply;
  if (typeof apply !== "function") throw Error("adapter must export apply(source): " +name);
  const next = apply(source);
  if (typeof next !== "string" || next === source) throw Error("adapter made no bundle changes: "+name);
  source = next;
}
const manifestMatch = /const PRECACHE = JSON.parse\(atob\('([^']+)'\)\);/.exec(inSW);
const versionMatch = /const SHELL = '([^']+)';/.exec(inSW);
if (!manifestMatch || !versionMatch) throw Error("unrecognized service worker");
const manifest = JSON.parse(Buffer.from(manifestMatch[1], "base64").toString("utf8"));
const matching = manifest.filter(item => item[0] === "build/"+mainName);
if (matching.length !== 1 || matching[0][1] !== Buffer.byteLength(inMain)) throw Error("baseline bundle does not match released service worker");
matching[0][1] = Buffer.byteLength(source);
const sw = inSW.replace(manifestMatch[1], Buffer.from(JSON.stringify(manifest)).toString("base64"))
  .replace(versionMatch[0], "const SHELL = '"+versionMatch[1]+"-online-checkpoint01';");
new vm.Script(sw);
fs.mkdirSync(out, {recursive:true});
fs.writeFileSync(path.join(out, mainName), source);
fs.writeFileSync(path.join(out, "sw.js"), sw);
