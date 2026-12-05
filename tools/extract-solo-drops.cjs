// Extract literal records from the bundled RO Survivors client data, not from
// a running browser. The input is the repository's trusted build snapshot.
const { readFileSync, writeFileSync } = require('node:fs');
const { dirname, join } = require('node:path');
const { runInNewContext } = require('node:vm');
const [source, target, main = join(dirname(source), 'main-B5fPZH1M.js')] = process.argv.slice(2);
const s = readFileSync(source, 'utf8');
const m = readFileSync(main, 'utf8');
const read = str => runInNewContext('(' + str + ')', Object.create(null), { timeout: 100 });
const must = (pattern, input = s) => {
  const m = pattern.exec(input);
  if (!m) throw new Error('Bundle layout changed: ' + pattern);
  return m[1];
};
const stageList = {
  prontera: 'rO', sewer: 'hO', sunken: 'lw', byalan: 'pO', payon: 'fO', payon_cave: 'gO',
  geffen: 'yO', goblin_camp: '_O', goblin_throne: 'xO', louyang: 'vO',
};
const stages = {}, enemyNames = new Set();
for (const [name, waveSymbol] of Object.entries(stageList)) {
  const pattern = new RegExp('(?:\\bconst |,)'+waveSymbol+'=(\\[\\{.+?\\}\\])(?=,|;)','s');
  const waves = read(must(pattern)).map(({from, to, pool, perSecond})=>({from,to,pool,perSecond}));
  const bossPattern = new RegExp('(?:u1=\\{|,)'+name+':\\{[^}]*?bosses:(\\[\\{.*?\\}\\])','s');
  const bosses = read(name === 'prontera' ? must(/\biO=(\[\{.+?\}\]),lO=/s) : must(bossPattern));
  const runLength = name === 'prontera' ? Number(must(/\bdO=(\d+),/)) : Number(must(new RegExp('(?:u1=\\{|,)'+name+':\\{[\\s\\S]{0,700}?runLength:(\\d+)')));
  const stageInfo = must(new RegExp('(\\{id:"'+name+'",[^{;]*?\\.\\.\\.sn\\("'+name+'"\\)\\})'), m);
  const tier = Number(must(/tier:(\d+)/, stageInfo));
  const itemLevel = Number(must(/levels:"[0-9]+[–-](\d+)"/, stageInfo));
  stages[name] = { waves, bosses, tier, itemLevel, runLength };
  for (const wave of waves) for (const mob of wave.pool) enemyNames.add(mob);
  for (const boss of bosses) enemyNames.add(boss.id);
}
const festivalRare = read(must(/louyang:\{.*?rare:(\{[^}]+\})/s));
stages.louyang.rare = {id: festivalRare.id, t: festivalRare.t};
enemyNames.add(festivalRare.id);
const festivalMobs = read(must(/,sR=(\{[^}]+\}),nR=/, m));
const festivalBalls = read(must(/\bFc=(\[[^\]]+\]),oR=/, m));
stages.louyang.festival = Object.fromEntries(Object.entries(festivalMobs).map(([id, i]) => {
  if (!enemyNames.has(id) || !festivalBalls[i]) throw new Error('Unknown festival reward for '+id);
  return [id, festivalBalls[i]];
}));
// Static card refs and the plain drop table from the original bundle.
const equipment = read(must(/const Ff=(\{poring:\[.*?\});for\(const\{id:t\}of Object\.values\(Ff\)/s));
Object.assign(equipment, read(must(/Object\.assign\(Ff,(\{leaf_cat:\[.*?\})\)/s)));
const cards = new Map([...s.matchAll(/\bde\((\d+),"([^"]+)",/g)].map(m=>[m[2], Number(m[1])]));
const cardBlock = must(/const Dr=(Object\.fromEntries\(Object\.values\(Df\).*?);const Ff=/s);
for (const [_, id, card] of cardBlock.matchAll(/;Dr\.([a-z0-9_]+)=(\d+)/g)) cards.set(id, Number(card));
const throneAliases = read(must(/const vP=(\["goblin_1".*?\]);for\(const t of vP\)Q/s));
for (const id of throneAliases) if (cards.has(id)) cards.set(id+'_t', cards.get(id));
const excluded = new Set([...s.matchAll(/\bdc\((\d+),/g)].map(m=>Number(m[1])));
const physical = new Set([...s.matchAll(/\b(?:te|Fo|dc)\((\d+),"weapon",(?:\d+,)?\{atk:([\d.]+),matk:([\d.]+)/g)].filter(m=>+m[2]||+m[3]).map(m=>+m[1]));
const aliases = read(must(/Lo\[e\]=\{\.\.\.Lo\[t\],id:e,look:t,season:y1\};for\(const\[t,e\]of(\[\[1117,1118\].*?\]\])\)UO/s));
for (const [base, alias] of aliases) if (physical.has(base)) physical.add(alias);
const enemies = {};
const signed = readFileSync('backend/trade_catalog.json','utf8');
const catalog = JSON.parse(signed);
for (const id of [...enemyNames].sort()) {
  const mobId = throneAliases.some(base=>base+'_t'===id) ? id.slice(0,-2) : id;
  const q = must(new RegExp('Q\\(\\{id:"'+mobId+'",([^;]*?)\\}\\);'));
  const card = cards.get(id) || 0;
  if (card && !catalog.cards[card]) throw new Error('Unknown card '+card);
  const boss = /boss:"(mini|mvp)"/.exec(q)?.[1] || '';
  const group = /group:"([^"]+)"/.exec(q)?.[1] || '';
  const rolls = Number(/lootRolls:(\d+)/.exec(q)?.[1] || 1);
  const gear = (equipment[id] || []).map(({id,rate}) => {
    const meta = catalog.gear[id];
    if (!meta && !excluded.has(id)) throw new Error('Unknown gear '+id);
    return {id,rate,weapon:meta?.slot === 'weapon',physical:physical.has(id),unique:excluded.has(id)};
  });
  enemies[id] = {card,boss,group,rolls,gear};
}
writeFileSync(target, JSON.stringify({stages,enemies}, null, 2)+'\n');
