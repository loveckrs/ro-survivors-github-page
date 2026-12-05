// Uses the original trusted soul_linker build to evaluate its pure affix helpers
// once. The generated catalog is embedded by Go; no JS/browser is needed at runtime.
// Usage: node tools/extract-reward-rules.cjs <chromium executable> [playwright module]
const fs=require('node:fs'), os=require('node:os'), path=require('node:path');
const {pathToFileURL}=require('node:url');
const executablePath=process.argv[2];
if(!executablePath) throw Error('Pass a local Chromium executable as the first argument');
const {chromium}=require(process.argv[3]??'playwright-core');
const root=path.resolve(__dirname,'..');
const build=path.join(root,'ro-survivors-frontend-2026-12-02/build');
const bundle='soul_linker-JI7_ZzFw.js';
const main=fs.readFileSync(path.join(build,'main-B5fPZH1M.js'),'utf8');
const scratch=fs.mkdtempSync(path.join(os.tmpdir(),'ro-affixes-'));
const probe=`
export const roAffixRules=()=>{
  const abilities=Object.fromEntries(Object.entries(k1).map(([key,spec])=>[key,spec.base]));
  const jobs=["",...[...tm,...sc].map(x=>x.id)];
  const pools=[], poolIds=new Map();
  const intern=list=>{
    const key=JSON.stringify(list);
    if(!poolIds.has(key)) {poolIds.set(key,pools.length);pools.push(list)}
    return poolIds.get(key)
  };
  const items={};
  for(const id of Object.keys(Lo)){
    const choices=jobs.map(j=>intern(ty(Number(id),j||void 0,1)));
    // All currently playable dungeon item tiers must share the same pool.
    for(const tier of [2,3]) for(let i=0;i<jobs.length;i++){
      if(intern(ty(Number(id),jobs[i]||void 0,tier))!==choices[i])
        throw Error("tier-dependent affixes in "+id)
    }
    items[id]={offense:intern(w8(Number(id))), skills:choices};
  }
  const cases=[
    [0,1,2102,"swordsman",[.1,.2,.3,.4,.5,.6]],
    [1,2,2102,"swordsman",[.1,.2,.3,.4,.5,.6]],
    [2,2,1702,"archer",[.99,.99,.3,.4,.5,.6]],
    [3,3,2302,"knight",[.99,.99,.5,.8,.5,.6]],
    [4,2,2102,"swordsman",[.01,.02,.8,.6,0,.95]],
    [5,3,2302,"mage",[.4,.1,.5,.02,.999,.5]],
    [5,3,1218,"thief",[.4,.1,.5,.02,0,.5]],
    [5,3,2102,"",[.4,.1,.5,.02,.4,.5]]
  ];
  const original=Math.random;
  let examples;
  try{
    examples=cases.map(([quality,tier,item,job,draws])=>{
      let i=0;Math.random=()=>draws[i++];
      const affixes=WJ(quality,tier,item,job||void 0);
      return {quality,tier,item,job,draws,affixes};
    });
  }finally{Math.random=original}
  return {primary:Object.keys(Nu),primaryValue:S8,utility:M8,abilities,recipes:ey,skillQuality:ml,
    fallback:Gu,basicBonus:A8,skillBonus:z0,tierMult:Wb.map(x=>x.mult),jobs,pools,items,examples};
};
`;
const petBlock=main.match(/const bw="ro-survivors\.pets\.v1",Fo=\[\];.*?(Ft\("poring",9001,.*?);const \$n=/s)?.[1];
if(!petBlock) throw Error('Original pet egg declarations not found');
const eggs={};
const entries=[...petBlock.matchAll(/(?:^|;)Ft\("([^"]+)",(\d+),[^,]+,\[[^\]]*\]([^;]*)\)/g)];
for(const [,mob,item,tail] of entries) {
  if(/^,"/.test(tail)||/secret:!0/.test(tail)) continue;
  if(tail) throw Error('Unexpected pet condition on '+mob);
  eggs[mob]=Number(item);
}
const chances=main.match(/function un\(a\)\{return a\?([.\d]+):([.\d]+)\}/);
const intimacy=main.match(/\bD5=(\d+),O_=5,/);
const partyScales=main.match(/\bx\$=(\[\{count:1,hp:1,boss:1\}.*?\]),S\$=/s);
if(Object.keys(eggs).length<10||eggs.poring!==9001||eggs.dark_snake_lord||!chances||!intimacy||!partyScales) throw Error('Unexpected original pet rule layout');
const groupDivisors=[...partyScales[1].matchAll(/count:([\d.]+)/g)].map(m=>Number(m[1]));
(async()=>{
  let browser;
  try {
    for(const name of fs.readdirSync(build).filter(x=>x.endsWith('.js'))) fs.copyFileSync(path.join(build,name),path.join(scratch,name));
    fs.appendFileSync(path.join(scratch,bundle),'\n'+probe);
    fs.writeFileSync(path.join(scratch,'index.html'),'<!doctype html><html><body></body></html>');
    browser=await chromium.launch({executablePath,args:['--allow-file-access-from-files','--disable-dev-shm-usage']});
    const page=await browser.newPage();
    await page.route('**/*',r=>r.request().url().startsWith('file:')?r.continue():r.abort());
    await page.goto(pathToFileURL(path.join(scratch,'index.html')).href);
    const affix=await page.evaluate(async name=>(await import('./'+name)).roAffixRules(),bundle);
    const data={affix,eggs,eggBoss:Number(chances[1]),eggMob:Number(chances[2]),eggIntimacy:Number(intimacy[1]),groupDivisors};
    fs.writeFileSync(path.join(root,'backend/reward_rules.json'),JSON.stringify(data)+'\n');
    console.log('reward rules:',Object.keys(affix.items).length,'equipment',affix.pools.length,'pools',Object.keys(eggs).length,'ordinary eggs');
  } finally {
    if(browser) await browser.close();
    fs.rmSync(scratch,{recursive:true,force:true});
  }
})().catch(e=>{console.error(e);process.exitCode=1});
