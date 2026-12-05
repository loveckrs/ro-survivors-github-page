const fs = require("node:fs");
const path = require("node:path");
const frontend = path.resolve(__dirname, "../ro-survivors-frontend-2026-12-02");
const file = path.join(frontend, "build/main-B5fPZH1M.js");
const helper = path.resolve(__dirname, "arena-replay-client.js");
let source = fs.readFileSync(file, "utf8");
let recorder = fs.readFileSync(helper, "utf8");
function patch(input, before, after) {
  const i = input.indexOf(before);
  if (i < 0 || i !== input.lastIndexOf(before)) throw Error("unexpected Arena wire anchor: " + before);
  return input.slice(0, i) + after + input.slice(i + before.length);
}
// Group Arena does not enable ordinary loot. Send its existing party key
// independently of the ordinary server-loot flag used by other stages.
source = patch(source, '...o&&i?{party:i}:{}', '...i&&(o||a===roArenaID)?{party:i}:{}');
source = patch(source, 'W.localStageLoot=standalone&&!n&&!i,W.serverLoot', 'W.roArenaGroup=!standalone&&s===roArenaID&&n&&g&&Uc()?Kt(se.id).runKey:null,W.localStageLoot=standalone&&!n&&!i,W.serverLoot');
// Do not let a fast kill precede the first regular network snapshot. Reuse
// the original host's normal mob packet; gameplay and RNG are unchanged.
source = patch(source, 'this.events.onAnnounce(d("¡{name} ha aparecido!",{name:d(m.name)})))}if(this.closeAt>=0)return;', 'this.events.onAnnounce(d("¡{name} ha aparecido!",{name:d(m.name)})));if(p&&y&&this.coop?.isHost)this.coop.sendMobs()}if(this.closeAt>=0)return;');
const before = `  const info=game.roArena;
  if(!info||info.invalid||!gameKey||!Uc())return null;
  const replay={ticks:game.ticks,moves:roArenaMoves(game.moves),checks:game.checks,actions:info.actions};
  let upload=true;
  for(let i=0;i<60&&Uc();i++)try{
    const response=await et("POST","arena-prize",{key:gameKey,...upload?{replay}:{}});
`;
const after = `  const info=game.roArena, groupKey=game.roArenaGroup;
  if(!Uc()||(!groupKey&&(!info||info.invalid||!gameKey)))return null;
  const proof=groupKey?{kills:Object.fromEntries(game.killsBy)}:
    {replay:{ticks:game.ticks,moves:roArenaMoves(game.moves),checks:game.checks,actions:info.actions}};
  const key=groupKey||gameKey;
  let upload=true;
  for(let i=0;i<60&&Uc();i++)try{
    const response=await et("POST","arena-prize",{key,...upload?proof:{}});
`;
source = patch(source, before, after);
recorder = patch(recorder, before, after);
const swPath = path.join(frontend, "sw.js");
let sw = fs.readFileSync(swPath, "utf8");
const manifest = sw.match(/atob\('([^']+)'\)/), shell = sw.match(/const SHELL = '([^']+)';/);
if (!manifest || !shell || shell[1].endsWith("-arena-team01")) throw Error("unexpected service worker layout");
const urls = JSON.parse(Buffer.from(manifest[1], "base64").toString("utf8"));
const rows = urls.filter(row => row[0] === "build/main-B5fPZH1M.js");
if (rows.length !== 1) throw Error("expected one bundle cache entry");
rows[0][1] = Buffer.byteLength(source);
sw = patch(sw, manifest[1], Buffer.from(JSON.stringify(urls)).toString("base64"));
sw = patch(sw, shell[0], "const SHELL = '" + shell[1] + "-arena-team01';");
fs.writeFileSync(file, source);
fs.writeFileSync(helper, recorder);
fs.writeFileSync(swPath, sw);
