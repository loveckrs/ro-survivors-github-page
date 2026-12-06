// Mobile only: a local live preview occupies the equipment stage while allocating.
const css=`
#charpanel.ro-char-sheet #cp-tab-equip:not(.hidden){grid-template-rows:auto minmax(0,min(27dvh,168px)) auto auto auto;align-content:start}
#charpanel.ro-char-sheet .equip-layout{position:relative}
#charpanel.ro-char-sheet .equip-center #cp-gs{position:absolute;z-index:2;top:0;left:50%;transform:translateX(-50%);font-size:10px;line-height:13px;padding:2px 5px;margin:0;white-space:nowrap;background:#eef4ffcc;box-shadow:none}
#charpanel.ro-char-sheet .equip-center #cp-gs b{font-size:inherit}
#charpanel.ro-char-sheet .equip-center #cp-strip-all{position:absolute;left:50%;bottom:0;transform:translateX(-50%);margin:0;max-width:none}
#charpanel.ro-char-sheet .equip-center #cp-ro-pet-entry{bottom:max(17px,15%)}
#charpanel.ro-char-sheet .ro-cp-point-row{display:grid;grid-template-columns:minmax(0,1fr) auto auto;gap:2px}
#charpanel.ro-char-sheet .ro-cp-point-row .status-left{min-width:0}
#charpanel.ro-char-sheet .ro-cp-point-row .ro-btn{font-size:clamp(8px,2.35vw,11px);padding-inline:3px}
#charpanel.ro-char-sheet #cp-ro-stat-preview{position:absolute;inset:3px;z-index:5;display:flex;flex-direction:column;border:1px solid var(--ro-line);border-radius:9px;background:#f8faff;box-shadow:0 2px 7px #2b436237;overflow:hidden}
#charpanel.ro-char-sheet #cp-ro-stat-preview.hidden{display:none}
#charpanel.ro-char-sheet .ro-cp-preview-top{display:flex;justify-content:space-between;align-items:center;gap:5px;padding:2px 6px;background:var(--ro-panel-2);color:var(--ro-blue-2);font-size:11px}
#charpanel.ro-char-sheet .ro-cp-preview-top button{font-size:10px;min-height:25px;padding:1px 7px}
#charpanel.ro-char-sheet .ro-cp-preview-body{padding:4px 6px;flex:1;min-height:0;overflow:auto;overscroll-behavior:contain;touch-action:pan-y;font-size:11px;line-height:1.25}
#charpanel.ro-char-sheet .ro-cp-preview-changes{display:grid;grid-template-columns:auto minmax(0,1fr);gap:2px 6px;background:#e7efff;padding:4px 6px;border-radius:6px;color:var(--ro-text)}
#charpanel.ro-char-sheet .ro-cp-preview-changes b{min-width:0;text-align:right;overflow-wrap:anywhere;color:var(--ro-blue-2)}
#charpanel.ro-char-sheet .ro-cp-preview-battle{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:1px 6px;padding:1px}
#charpanel.ro-char-sheet .ro-cp-preview-battle b{text-align:right}
#charpanel.ro-char-sheet .ro-cp-preview-battle .ro-changed{background:#e7efff;color:var(--ro-blue-2)}
#charpanel.ro-char-sheet .ro-cp-preview-body .box-title{font-size:inherit;margin:4px 0 2px}
@media(max-height:455px){
#charpanel.ro-char-sheet #cp-tab-equip:not(.hidden){grid-template-rows:auto minmax(54px,min(27dvh,168px)) auto minmax(35px,auto) auto}
}
`;
let roCharStatDismissTimer=0;
function roCharHideStatPreview(){
  clearTimeout(roCharStatDismissTimer);
  const pop=Se("cp-ro-stat-preview");
  if(!pop||pop.classList.contains("hidden"))return false;
  pop.classList.add("hidden");
  return true;
}
function roCharMakeStatPreview(cp,node){
  const stage=cp.querySelector(".equip-layout");
  const pop=node("section","hidden","cp-ro-stat-preview");
  const top=node("header","ro-cp-preview-top");
  const title=node("b","","cp-ro-stat-preview-title");
  const done=node("button","ro-btn small","cp-ro-stat-preview-done");
  done.type="button";done.onclick=roCharHideStatPreview;
  top.append(title,done);
  const body=node("div","ro-cp-preview-body","cp-ro-stat-preview-body");
  const changes=node("div","ro-cp-preview-changes","cp-ro-preview-changes");
  const battleTitle=node("b","box-title","cp-ro-preview-battle-title");
  const battle=node("div","ro-cp-preview-battle","cp-ro-preview-battle");
  body.append(changes,battleTitle,battle);pop.append(top,body);stage.append(pop);
  pop.setAttribute("aria-labelledby",title.id);
  changes.setAttribute("aria-live","polite");
  document.addEventListener("pointerdown",event=>{
    const target=event.target;
    if(!(target instanceof Element)||pop.contains(target)||target.closest("#cp-prim .prim-btn"))return;
    roCharHideStatPreview();
  },true);
}
function roCharDelta(before,after,delta,primary) {
  const full=Se("cp-ro-all-changes");
  full.replaceChildren();
  if(!delta){roCharHideStatPreview();return;}
  const changed=after.filter(([key,value])=>before.has(key)&&before.get(key)!==value);
  const rows=changed.map(([key,value])=>[d(key),before.get(key),value]);
  if(!rows.length&&primary)rows.push(primary);
  if(!rows.length){roCharHideStatPreview();return;}
  const caption=S("Cambios","Changes","本次變化","Mudanças","変化"),head=document.createElement("b");
  head.textContent=caption;full.append(head);
  const changes=Se("cp-ro-preview-changes"),battle=Se("cp-ro-preview-battle");
  changes.replaceChildren();battle.replaceChildren();
  const cell=(tag,value,marked=false)=>{
    const el=document.createElement(tag);el.textContent=value;if(marked)el.className="ro-changed";return el;
  };
  for(const [label,from,to] of rows){
    changes.append(cell("span",label),cell("b",from+" → "+to));
    full.append(cell("div",label+" "+from+" → "+to));
  }
  const hit=new Set(changed.map(([key])=>key));
  for(const [key,value] of after)battle.append(cell("span",d(key),hit.has(key)),cell("b",value,hit.has(key)));
  Se("cp-ro-stat-preview-title").textContent=caption;
  Se("cp-ro-preview-battle-title").textContent=d("En partida");
  Se("cp-ro-stat-preview-done").textContent=S("Listo","Done","完成","Pronto","完了");
  Se("cp-ro-stat-preview").classList.remove("hidden");
  Se("cp-ro-stat-preview-body").scrollTop=0;
  clearTimeout(roCharStatDismissTimer);
  if(!Se("cp-prim").querySelector('.prim-btn[data-d="1"]:not(:disabled)'))
    roCharStatDismissTimer=setTimeout(roCharHideStatPreview,2300);
}
module.exports=function statPop(source){
  let from=source.indexOf('function roCharPhonePanel(a,e){'),to=source.indexOf('const roCharHandset=',from);
  if(from<0||to<0)throw Error("Missing phone character controller");
  let body=source.slice(from,to);
  function edit(s,a,b){if(s.split(a).length!==2)throw Error("Stat preview anchor: "+a);return s.replace(a,()=>b);}
  body=edit(body,'Fh=(I,P)=>{let X=!1;','Fh=(I,P)=>{const roStatBefore=t.stats[I];let X=!1;');
  body=edit(body,'n(),r(),zh(Math.sign(P)),z())};let Ug=new Map;const zh=(I=0)=>','n(),r(),zh(Math.sign(P),[da.find(s=>s.id===I)?.name??I,roStatBefore,t.stats[I]]),z())};let Ug=new Map;const zh=(I=0,roPrimary)=>');
  body=edit(body,'roCharDelta(Ug,ae,I);','roCharDelta(Ug,ae,I,roPrimary);');
  source=source.slice(0,from)+body+source.slice(to);
  source=edit(source,'style.textContent=roCharCSS+roCharFitCSS;','style.textContent=roCharCSS+roCharFitCSS+'+JSON.stringify(css)+';');
  source=edit(source,'equip.prepend(xp,gs);','equip.prepend(xp);equip.querySelector(".equip-center").prepend(gs);');
  source=edit(source,'row.append(Se("cp-prim-left").parentElement,details);','row.append(Se("cp-prim-left").parentElement,Se("cp-stat-reset"),details);');
  source=edit(source,'  const delta=node("div","","cp-ro-delta");delta.setAttribute("aria-live","polite");\n','');
  source=edit(source,'equip.append(sec,basic,delta,tools);','equip.append(sec,basic,tools);roCharMakeStatPreview(cp,node);');
  source=edit(source,'  Se("cp-ro-stats-foot").append(Se("cp-stat-reset"));\n','');
  source=edit(source,'const hideAll=()=>{for(const key','const hideAll=()=>{roCharHideStatPreview();for(const key');
  source=edit(source,'{dismiss(key);return true;}\n    return false;','{dismiss(key);return true;}\n    return roCharHideStatPreview();');
  source=edit(source,'  Se("cp-ro-details").textContent=details;','  Se("cp-stat-reset").textContent=tr("Reiniciar estadísticas","Reset stats","重置素質","Reiniciar atributos","ステータスリセット");\n  Se("cp-ro-details").textContent=details;');
  from=source.indexOf('function roCharDelta(');to=source.indexOf('function roCharDesktopPanel(',from);
  if(from<0||to<0)throw Error("Missing previous stat delta helper");
  return source.slice(0,from)+['let roCharStatDismissTimer=0;',roCharHideStatPreview,roCharMakeStatPreview,roCharDelta].join('\n')+'\n'+source.slice(to);
};
