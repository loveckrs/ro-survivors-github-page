// Wire expedition drop icons to the existing equipment and card renderers.
function apply(source) {
  function edit(old, next) {
    if (source.split(old).length !== 2) throw Error("Unexpected expedition anchor: " + old.slice(0, 120));
    source = source.replace(old, () => next);
  }

  const preview = `
function roStageDropPreview(button){
  const id=Number(button.dataset.stgLoot);
  if(!Number.isSafeInteger(id)||id<=0)return "";
  if(button.dataset.kind==="card")return Zt[id]?rd(id):"";
  if(button.dataset.kind!=="gear"||!Ae[id])return "";
  const tier=Number(button.dataset.tier);
  const base={uid:"",itemId:id,quality:0,cards:[],...Number.isInteger(tier)&&tier>0?{tier}:{}};
  const note=S("Vista previa base. La calidad, los afijos, las ranuras y los valores pueden variar al caer.",
    "Base preview. Quality, affixes, slots and stats may vary on drop.",
    "基礎預覽。品質、詞綴、卡槽與數值以實際掉落為準。",
    "Prévia base. A qualidade, os afixos, os encaixes e os atributos podem variar.",
    "基本性能のプレビューです。品質、効果、スロット、数値は実際のドロップで変わります。");
  return gl(base,'<div class="muted">'+jo(note)+'</div>');
}
`;
  edit("function EG(a,e,t){", preview+"function EG(a,e,t){");
  edit('<span class="stg-loot" title="${jo(to(j,""))}"><img src="${Ee(j)}" alt=""></span>',
       '<button type="button" class="stg-loot" data-stg-loot="${j}" data-kind="gear" data-tier="${p.tier}" aria-label="${jo(to(j,""))}"><img src="${Ee(j)}" alt=""></button>');
  edit('<span class="stg-loot card" title="${jo(jt(j))}"><img src="${Ca(j)}" alt=""></span>',
       '<button type="button" class="stg-loot card" data-stg-loot="${j}" data-kind="card" aria-label="${jo(jt(j))}"><img src="${Ca(j)}" alt=""></button>');
  edit('f.onmouseover=p=>{const b=p.target.closest("[data-mob]");if(!b)return h.classList.add("hidden");h.innerHTML=SG(b.dataset.mob),h.classList.add("st-short")',
       'f.onmouseover=p=>{const b=p.target.closest("[data-mob],[data-stg-loot]");if(!b)return h.classList.add("hidden");const loot=b.hasAttribute("data-stg-loot");if(loot&&tt)return;const tip=loot?roStageDropPreview(b):SG(b.dataset.mob);if(!tip)return h.classList.add("hidden");h.innerHTML=loot?\x60<div class="item-tip" style="padding:8px">\x24{tip}</div>\x60:tip,h.classList.add("st-short")');
  edit('f.onclick=p=>{tt&&(f.onmouseover(p),clearTimeout(m),m=window.setTimeout(()=>h.classList.add("hidden"),3e3))}',
       'f.onclick=p=>{const b=p.target.closest("[data-stg-loot]");if(b){clearTimeout(m);ve("skill-tip");const tip=roStageDropPreview(b);if(tip)qe(b.getAttribute("aria-label")??"",\x60<div class="item-tip">\x24{tip}</div>\x60,[{label:d("Cerrar"),primary:!0}]);return}tt&&(f.onmouseover(p),clearTimeout(m),m=window.setTimeout(()=>h.classList.add("hidden"),3e3))}');
  edit('va("stg-close").onclick=()=>ve("stages"),va("stg-go")',
       'va("stg-close").onclick=()=>{clearTimeout(m),ve("skill-tip"),ve("stages")},va("stg-go")');
  return source;
}
module.exports=apply;
if(require.main===module){
  const fs=require("node:fs"),path=require("node:path");
  const root=path.resolve(__dirname,"../ro-survivors-frontend-2026-12-02");
  const main=path.join(root,"build/main-B5fPZH1M.js"), sw=path.join(root,"sw.js");
  const next=apply(fs.readFileSync(main,"utf8"));
  let source=fs.readFileSync(sw,"utf8");
  const list=source.match(/const PRECACHE = JSON.parse\(atob\('([^']+)'\)\);/);
  const shell=source.match(/const SHELL = '([^']+)';/);
  if(!list||!shell||shell[1].endsWith("-drop-preview01"))throw Error("Unexpected SW layout");
  const entries=JSON.parse(Buffer.from(list[1],"base64").toString("utf8"));
  const asset=entries.find(e=>e[0]==="build/main-B5fPZH1M.js");
  if(!asset)throw Error("Missing bundle");
  asset[1]=Buffer.byteLength(next);
  fs.writeFileSync(main,next);
  fs.writeFileSync(sw,source.replace(list[1],Buffer.from(JSON.stringify(entries)).toString("base64"))
       .replace(shell[0],"const SHELL = '"+shell[1]+"-drop-preview01';"));
}
