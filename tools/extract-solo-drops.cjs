// Extract literal records from the bundled RO Survivors client data, not from
// a running browser. The input is the repository's trusted build snapshot.
const { readFileSync, writeFileSync } = require('node:fs');
const { runInNewContext } = require('node:vm');
const [source, target] = process.argv.slice(2);
const s = readFileSync(source, 'utf8');
const read = str => runInNewContext('(' + str + ')', Object.create(null), { timeout: 100 });
const must = (pattern, input = s) => {
  const m = pattern.exec(input);
  if (!m) throw new Error('Bundle layout changed: ' + pattern);
  return m[1];
};
const stageList = {
  prontera: ['rO', 1, 8],
  sewer: ['hO', 1, 12],
  sunken: ['lw', 1, 15],
  byalan: ['pO', 2, 20],
  payon: ['fO', 2, 25],
  payon_cave: ['gO', 2, 30],
};
const stages = {}, enemyNames = new Set();
for (const [name, [waveSymbol, tier, itemLevel]] of Object.entries(stageList)) {
  const pattern = new RegExp('(?:\\bconst |,)'+waveSymbol+'=(\\[\\{.+?\\}\\])(?=,|;)','s');
  const waves = read(must(pattern)).map(({from, to, pool, perSecond})=>({from,to,pool,perSecond}));
  const bossPattern = new RegExp('(?:u1=\\{|,)'+name+':\\{[^}]*?bosses:(\\[\\{.*?\\}\\])','s');
  const bosses = read(name === 'prontera' ? must(/\biO=(\[\{.+?\}\]),lO=/s) : must(bossPattern));
  const runLength = name === 'prontera' ? Number(must(/\bdO=(\d+),/)) : Number(must(new RegExp('(?:u1=\\{|,)'+name+':\\{[\\s\\S]{0,700}?runLength:(\\d+)')));
  stages[name] = { waves, bosses, tier, itemLevel, runLength };
  for (const wave of waves) for (const mob of wave.pool) enemyNames.add(mob);
  for (const boss of bosses) enemyNames.add(boss.id);
}
// Static card refs and the plain drop table from the original bundle.
const equipment = read(must(/const Ff=(\{poring:\[.*?\});for\(const\{id:t\}of Object\.values\(Ff\)/s));
const cards = new Map([...s.matchAll(/\bde\((\d+),"([^"]+)",/g)].map(m=>[m[2], Number(m[1])]));
const excluded = new Set([...s.matchAll(/\bdc\((\d+),/g)].map(m=>Number(m[1])));
const physical = new Set([...s.matchAll(/\b(?:te|Fo|dc)\((\d+),"weapon",(?:\d+,)?\{atk:([\d.]+),matk:([\d.]+)/g)].filter(m=>+m[2]||+m[3]).map(m=>+m[1]));
const enemies = {};
const signed = readFileSync('backend/trade_catalog.json','utf8');
const catalog = JSON.parse(signed);
for (const id of [...enemyNames].sort()) {
  const q = must(new RegExp('Q\\(\\{id:"'+id+'",([^;]*?)\\}\\);'));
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
