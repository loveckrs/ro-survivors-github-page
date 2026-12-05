// Apply after patch-stage-drop-details.cjs. Keep the original item renderers.
function apply(source) {
  function edit(old,next) {
    if(source.split(old).length!==2)throw Error("Unexpected drop preview anchor: "+old.slice(0,110));
    source=source.replace(old,()=>next);
  }
  const popover=`
function roStageLootPopover(stage,detail){
  stage.roLootEvents?.close();
  stage.roLootEvents?.controller.abort();
  let tip=stage.querySelector("#stg-loot-preview");
  if(!tip){
    const style=document.createElement("style");
    style.textContent=\`
#stg-loot-preview{position:fixed;zoom:1;z-index:5;box-sizing:border-box;width:max-content;max-width:min(300px,calc(100vw - 16px));padding:6px 8px;background:linear-gradient(#fff,#f1f4fb);color:var(--ro-text);border:1px solid var(--ro-border);border-radius:10px;box-shadow:0 5px 14px #24304f50;font-size:12px;line-height:1.35;overflow:auto;overflow-wrap:anywhere;pointer-events:none}
#stg-loot-preview[data-pinned]{pointer-events:auto;overscroll-behavior:contain}
#stg-loot-preview .tip-item{gap:9px;margin:0}
#stg-loot-preview .tip-item>div{min-width:0}
#stg-loot-preview .tip-item b{font-size:13px;color:var(--ro-blue-2)}
#stg-loot-preview .tip-card{width:76px;height:auto;aspect-ratio:3/4;object-fit:contain;border-radius:5px}
#stg-loot-preview .bon-list{color:var(--ro-blue-2)}
#stg-loot-preview .muted{font-size:11px}
.stg-loot[aria-describedby="stg-loot-preview"]{outline:2px solid var(--ro-blue-2);outline-offset:-2px}
\`;
    tip=document.createElement("div");
    tip.id="stg-loot-preview";
    tip.className="item-tip hidden";
    tip.setAttribute("role","tooltip");
    document.head.append(style);
    stage.append(tip);
  }
  let anchor=null;
  const close=()=>{
    anchor?.removeAttribute("aria-describedby");
    anchor=null;
    tip.classList.add("hidden");
    tip.removeAttribute("data-pinned");
    tip.textContent="";
  };
  const position=()=>{
    if(!anchor)return;
    const box=anchor.getBoundingClientRect(),edge=8,gap=8;
    const width=document.documentElement.clientWidth,height=document.documentElement.clientHeight;
    const above=box.top-edge-gap,below=height-box.bottom-edge-gap;
    tip.style.maxHeight="none";
    const up=above>=tip.offsetHeight||above>=below;
    tip.style.maxHeight=Math.max(0,up?above:below)+"px";
    const size=tip.getBoundingClientRect();
    tip.style.left=Math.max(edge,Math.min(width-size.width-edge,box.left+(box.width-size.width)/2))+"px";
    tip.style.top=(up?Math.max(edge,box.top-gap-size.height):box.bottom+gap)+"px";
  };
  const open=(button,pinned)=>{
    if(!pinned&&tip.hasAttribute("data-pinned"))return;
    if(button===anchor){
      if(!pinned)return;
      if(tip.hasAttribute("data-pinned"))return close();
      tip.setAttribute("data-pinned","");
      return;
    }
    const html=roStageDropPreview(button);
    close();
    if(!html)return;
    anchor=button;
    anchor.setAttribute("aria-describedby",tip.id);
    tip.innerHTML=html;
    tip.toggleAttribute("data-pinned",pinned);
    tip.classList.remove("hidden");
    position();
  };
  detail.onpointerover=event=>{
    const button=event.target.closest("[data-stg-loot]");
    if(button&&event.pointerType==="mouse")open(button,false);
  };
  detail.onpointerout=event=>{
    if(anchor&&!tip.hasAttribute("data-pinned")&&anchor.contains(event.target)&&!anchor.contains(event.relatedTarget))close();
  };
  // Stage owns the popover; no overlay and no persistent listeners per stage open.
  stage.onpointerdown=event=>{
    if(anchor&&!tip.contains(event.target)&&!event.target.closest("[data-stg-loot]"))close();
  };
  const events=new AbortController();
  stage.roLootEvents={controller:events,close};
  const signal=events.signal;
  detail.addEventListener("scroll",close,{capture:true,signal});
  window.addEventListener("resize",close,{signal});
  window.addEventListener("keydown",event=>{
    if(event.key==="Escape"&&anchor&&!stage.classList.contains("hidden")){
      event.stopImmediatePropagation();
      event.preventDefault();
      close();
    }
  },{capture:true,signal});
  return {close,select:button=>open(button,true)};
}
`;
  edit("function EG(a,e,t){",popover+"function EG(a,e,t){");
  edit('u=()=>{ve("skill-tip"),r(),c()},h=va("skill-tip");let m=0;const f=va("stg-detail");',
       'u=()=>{lootPreview.close(),ve("skill-tip"),r(),c()},h=va("skill-tip");let m=0;const f=va("stg-detail"),lootPreview=roStageLootPopover(va("stages"),f);');
  edit('const b=p.target.closest("[data-mob],[data-stg-loot]");if(!b)return h.classList.add("hidden");const loot=b.hasAttribute("data-stg-loot");if(loot&&tt)return;const tip=loot?roStageDropPreview(b):SG(b.dataset.mob);if(!tip)return h.classList.add("hidden");h.innerHTML=loot?`<div class="item-tip" style="padding:8px">${tip}</div>`:tip,h.classList.add("st-short")',
       'const b=p.target.closest("[data-mob]");if(!b)return h.classList.add("hidden");h.innerHTML=SG(b.dataset.mob),h.classList.add("st-short")');
  edit('if(b){clearTimeout(m);ve("skill-tip");const tip=roStageDropPreview(b);if(tip)qe(b.getAttribute("aria-label")??"",`<div class="item-tip">${tip}</div>`,[{label:d("Cerrar"),primary:!0}]);return}',
       'if(b){clearTimeout(m);ve("skill-tip");lootPreview.select(b);return}');
  edit('va("stg-close").onclick=()=>{clearTimeout(m),ve("skill-tip"),ve("stages")}',
       'va("stg-close").onclick=()=>{lootPreview.close(),clearTimeout(m),ve("skill-tip"),ve("stages")}');
  return source;
}
module.exports=apply;
if(require.main===module){
  const fs=require("node:fs"),path=require("node:path");
  const root=path.resolve(__dirname,"../ro-survivors-frontend-2026-12-02");
  const main=path.join(root,"build/main-B5fPZH1M.js"),sw=path.join(root,"sw.js");
  const next=apply(fs.readFileSync(main,"utf8"));
  const source=fs.readFileSync(sw,"utf8");
  const list=source.match(/const PRECACHE = JSON.parse\(atob\('([^']+)'\)\);/);
  if(!list||!source.includes("-drop-preview01';"))throw Error("Unexpected SW layout");
  const entries=JSON.parse(Buffer.from(list[1],"base64").toString("utf8"));
  const asset=entries.find(e=>e[0]==="build/main-B5fPZH1M.js");
  if(!asset)throw Error("Missing bundle");
  asset[1]=Buffer.byteLength(next);
  fs.writeFileSync(main,next);
  fs.writeFileSync(sw,source.replace(list[1],Buffer.from(JSON.stringify(entries)).toString("base64"))
       .replace("-drop-preview01';","-drop-preview02';"));
}
