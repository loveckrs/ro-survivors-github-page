// Adapt the checked-in client without replacing its save, equipment, talent or stat rules.
const css = `
#charpanel.ro-char-sheet{justify-content:flex-end;padding:0;background:rgba(15,26,50,.35)}
#charpanel.ro-char-sheet>.panel-window{zoom:1;width:100%;max-width:none;height:82dvh;max-height:82dvh;min-height:0;border-radius:16px 16px 0 0;overflow:hidden;animation:ro-char-slide .2s ease-out}
@keyframes ro-char-slide{from{transform:translateY(100%)}to{transform:translateY(0)}}
@media(prefers-reduced-motion:reduce){#charpanel.ro-char-sheet>.panel-window{animation:none}}
#charpanel.ro-char-sheet .ro-cp-head{display:flex;align-items:center;justify-content:space-between;gap:8px;min-height:40px}
#charpanel.ro-char-sheet .ro-cp-head #cp-title{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;margin-right:auto}
.ro-cp-x{background:none;border:0;color:inherit;font:inherit;font-size:25px;line-height:1;flex:0 0 36px;min-height:36px;cursor:pointer}
#charpanel.ro-char-sheet .cp-tabrow{display:block;margin:0;padding:5px 8px;background:var(--ro-panel);border-bottom:1px solid var(--ro-line)}
#charpanel.ro-char-sheet .cp-tabrow .tabs{box-sizing:border-box;display:grid;grid-template-columns:repeat(3,minmax(0,1fr));width:100%;gap:4px;margin:0;padding:0;overflow:visible;background:none;box-shadow:none}
#charpanel.ro-char-sheet .cp-tabrow .tab-btn{padding:5px 3px;min-height:34px;border:1px solid var(--ro-line);background:var(--ro-panel-2)}
#charpanel.ro-char-sheet .cp-tabrow .tab-btn.active{color:#fff;background:var(--ro-title);border-color:var(--ro-blue-2)}
#charpanel.ro-char-sheet .cp-tabrow .tab-btn[data-tab]:not([data-tab=equip]):not([data-tab=cos]):not([data-tab=talents]){display:none}
#charpanel.ro-char-sheet .panel-body{display:flex;flex-direction:column;min-height:0;flex:1;overflow:hidden;padding:0;scrollbar-gutter:auto}
#charpanel.ro-char-sheet .panel-body>.tab{flex:1 1 0;min-height:0;overflow:auto;padding:6px 8px max(6px,env(safe-area-inset-bottom));overscroll-behavior:contain}
#charpanel.ro-char-sheet #cp-tab-equip{display:block}
#charpanel.ro-char-sheet #cp-tab-equip.hidden,#charpanel.ro-char-sheet .ro-cp-shade.hidden,#charpanel.ro-char-sheet .cp-foot{display:none}
#charpanel.ro-char-sheet .cp-header{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;padding:5px 6px;margin-bottom:5px}
#charpanel.ro-char-sheet .ro-cp-level{display:grid;gap:3px;grid-template-rows:auto 16px 16px;min-width:0}
#charpanel.ro-char-sheet .ro-cp-level .cp-lv{font-size:12px}
#charpanel.ro-char-sheet .ro-cp-level .cp-exp{position:relative;height:16px}
#charpanel.ro-char-sheet .ro-cp-level .ro-cp-exp-label{position:absolute;inset:0;text-align:center;line-height:15px;background:none!important;width:auto!important;height:auto!important;color:#fff;text-shadow:0 1px 2px #000;font-size:10px;white-space:nowrap;pointer-events:none}
#charpanel.ro-char-sheet .ro-cp-level :is(#cp-points,#cp-stat-points){justify-self:center;font-size:10px;line-height:13px;margin:0;padding:0 5px;background:#ffedb5;color:#65420d;border-color:#ebd183;white-space:nowrap;max-width:100%;overflow:hidden;text-overflow:ellipsis}
#charpanel.ro-char-sheet .ro-cp-level .none{visibility:hidden}
#charpanel.ro-char-sheet #cp-gs{justify-content:center;font-size:13px;text-align:center;padding:4px 6px;margin:0 0 5px;background:var(--ro-panel-2)}
#charpanel.ro-char-sheet .equip-layout{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));align-items:stretch;min-height:0;gap:0;padding:4px;background:radial-gradient(ellipse,#e8f0ff,#a7bde6);border:1px solid var(--ro-line);border-radius:12px}
#charpanel.ro-char-sheet #cp-slots-left{grid-column:1;grid-row:1}
#charpanel.ro-char-sheet #cp-slots-right{grid-column:3;grid-row:1}
#charpanel.ro-char-sheet .equip-col{display:grid;grid-template-rows:repeat(5,1fr);align-items:center;justify-items:center;gap:2px;z-index:1}
#charpanel.ro-char-sheet .equip-slot{position:relative;display:grid;place-items:center;box-sizing:border-box;width:clamp(32px,10vw,43px);height:clamp(30px,4.8dvh,38px);min-height:0;min-width:0;padding:2px;background:#f2f6ff}
#charpanel.ro-char-sheet .equip-slot .ico{display:grid;place-items:center;width:100%;height:100%;background:none;border:0}
#charpanel.ro-char-sheet .equip-slot .ico img{max-width:23px;max-height:23px}
#charpanel.ro-char-sheet .equip-slot .ico:empty{border:1px dashed #8fa1c4;border-radius:5px}
#charpanel.ro-char-sheet .equip-slot>:not(.ico){display:none}
#charpanel.ro-char-sheet .equip-center{position:relative;grid-column:2;grid-row:1;order:0;height:auto;display:flex;align-items:flex-end;min-height:0;background:none}
#charpanel.ro-char-sheet #cp-avatar{height:100%;object-fit:contain;background:none;border:0;box-shadow:none}
#charpanel.ro-char-sheet #cp-strip-all{position:relative;white-space:nowrap;font-size:10px;line-height:1.25;padding:2px 4px;z-index:2}
#charpanel.ro-char-sheet #cp-ro-pet-entry{position:absolute;z-index:3;left:calc(72% + 4px);right:auto;bottom:19px;transform:none}
#charpanel.ro-char-sheet .ro-cp-stat-title{margin:4px 0;text-align:center;font-size:13px;font-weight:900;color:var(--ro-blue-2);background:var(--ro-panel-2);border-radius:9px}
#charpanel.ro-char-sheet .ro-cp-basic{display:grid;grid-template-columns:minmax(0,.77fr) minmax(0,1.23fr);gap:5px}
#charpanel.ro-char-sheet .ro-cp-basic>div{min-width:0;border:1px solid var(--ro-line);border-radius:9px;background:var(--ro-panel);padding:3px}
#charpanel.ro-char-sheet #cp-radar{display:grid;place-items:center;min-width:0;margin:0}
#charpanel.ro-char-sheet #cp-radar svg{width:100%;max-height:170px;display:block;overflow:visible}
#charpanel.ro-char-sheet #cp-prim .prim-row{grid-template-columns:minmax(23px,1fr) auto 23px 23px auto;min-height:25px;gap:2px;white-space:nowrap;padding:1px 0;font-size:clamp(9px,2.7vw,13px)}
#charpanel.ro-char-sheet #cp-prim .prim-btn{width:23px;height:23px;min-width:0;padding:0;line-height:1}
#charpanel.ro-char-sheet #cp-prim .prim-cost{font-size:clamp(8px,2.25vw,11px);white-space:nowrap}
#charpanel.ro-char-sheet .ro-cp-point-row{display:flex;align-items:center;justify-content:space-between;gap:3px;padding-top:2px;white-space:nowrap;font-size:clamp(9px,2.5vw,12px)}
#charpanel.ro-char-sheet .ro-cp-point-row .status-left{font-size:inherit;margin:0;padding:0}
#charpanel.ro-char-sheet .ro-cp-point-row .ro-btn{font-size:inherit;padding:2px 4px;min-height:25px;white-space:nowrap}
#charpanel.ro-char-sheet #cp-ro-delta{display:flex;gap:5px;align-items:center;height:22px;white-space:nowrap;overflow:hidden;font-size:11px;margin-top:3px;padding:0 5px}
#charpanel.ro-char-sheet #cp-ro-delta:not(:empty){background:var(--ro-panel-2);border-radius:7px;color:var(--ro-blue-2)}
#charpanel.ro-char-sheet #cp-ro-delta>span{overflow:hidden;text-overflow:ellipsis} 
#charpanel.ro-char-sheet .ro-cp-shade{position:absolute;inset:0;z-index:11;background:#18294780;display:grid;place-items:center}
#charpanel.ro-char-sheet .ro-cp-sub{position:relative;width:min(95vw,620px);height:min(65dvh,555px);display:flex;flex-direction:column;overflow:hidden}
#charpanel.ro-char-sheet .ro-cp-sub-body{flex:1;min-height:0;overflow:auto;overscroll-behavior:contain}
#charpanel.ro-char-sheet .ro-cp-sub-foot{position:relative;flex:none;padding:5px 8px;background:var(--ro-panel);display:flex;justify-content:flex-end;gap:5px}
#charpanel.ro-char-sheet .ro-cp-sub-foot:empty{display:none}
#charpanel.ro-char-sheet .ro-cp-sub .eq-work{display:grid;grid-template-columns:minmax(0,1fr);height:auto;margin:0;gap:5px}
#charpanel.ro-char-sheet .ro-cp-sub .eq-work>.inv-box{overflow:visible}
#charpanel.ro-char-sheet .ro-cp-sub .ro-cp-all-changes:empty{display:none}
#charpanel.ro-char-sheet .ro-cp-sub .ro-cp-all-changes{padding:5px 7px;margin-bottom:6px;border-radius:8px;background:var(--ro-panel-2);font-size:13px}
#charpanel.ro-char-sheet .ro-cp-tools{display:flex;justify-content:flex-end;gap:4px;padding-top:2px}
#charpanel.ro-char-sheet .ro-cp-tools .ro-btn{font-size:10px;padding:1px 5px;min-height:20px}
#charpanel.ro-char-sheet .ro-cp-secondary-return{margin-bottom:5px}
#charpanel.ro-char-sheet #cp-trees{display:flex;flex-direction:column;gap:5px}
#charpanel.ro-char-sheet #cp-trees .tree-tabs{display:flex}
#charpanel.ro-char-sheet #cp-trees .tree-col:not(.active){display:none}
@media(min-width:620px){
#charpanel.ro-char-sheet .panel-body>.tab{padding-left:max(12px,calc((100vw - 840px)/2));padding-right:max(12px,calc((100vw - 840px)/2))}
#charpanel.ro-char-sheet #cp-prim .prim-row{grid-template-columns:1fr minmax(42px,auto) 28px 28px minmax(62px,auto);gap:5px}
#charpanel.ro-char-sheet #cp-prim .prim-btn{width:28px}
#charpanel.ro-char-sheet .equip-layout{min-height:174px}
}
`;
function roCharMount() {
  const cp=Se("charpanel"),win=cp.querySelector(".panel-window"),body=win.querySelector(".panel-body");
  if(cp.classList.contains("ro-char-sheet"))return;
  cp.classList.add("ro-char-sheet");
  const node=(tag,cls,id)=>{
    const e=document.createElement(tag);if(cls)e.className=cls;if(id)e.id=id;return e;
  };
  const style=node("style");style.textContent=roCharCSS;document.head.append(style);
  const header=Se("cp-title");
  header.removeAttribute("class");
  const title=node("div","ro-title ro-cp-head");
  header.before(title);
  const x=node("button","ro-cp-x","cp-ro-close");
  x.type="button";x.textContent="×";title.append(header,x);
  const tabs=body.querySelector(".cp-tabrow");
  body.before(tabs);
  const equip=Se("cp-tab-equip"),xp=body.querySelector(".cp-header"),gs=Se("cp-gs");
  equip.prepend(xp,gs);
  for(const ids of [["cp-level","cp-exp-fill","cp-exp-text","cp-stat-points"],["cp-job-level","cp-job-exp-fill","cp-job-exp-text","cp-points"]]){
    const group=node("div","ro-cp-level"),bar=Se(ids[1]).parentElement,label=Se(ids[2]),points=Se(ids[3]);
    label.className="ro-cp-exp-label";label.style.pointerEvents="none";bar.append(label);
    group.append(Se(ids[0]),bar,points);xp.append(group);
  }
  const sec=node("div","ro-cp-stat-title","cp-ro-stat-title"),basic=node("div","ro-cp-basic"),chart=node("div"),stats=node("div");
  chart.append(Se("cp-radar"));
  const row=node("div","ro-cp-point-row"),details=node("button","ro-btn small","cp-ro-details");
  details.type="button";
  row.append(Se("cp-prim-left").parentElement,details);
  stats.append(Se("cp-prim"),row);basic.append(chart,stats);
  const delta=node("div","","cp-ro-delta");delta.setAttribute("aria-live","polite");
  const tools=node("div","ro-cp-tools");
  for(const [tab,id] of [["inv","cp-ro-inv"],["cards","cp-ro-cards"]]){
    const button=node("button","ro-btn small",id);button.type="button";button.dataset.roCpOpen=tab;tools.append(button);
    const back=node("button","ro-btn small ro-cp-secondary-return");back.type="button";back.dataset.roCpOpen="equip";Se("cp-tab-"+tab).prepend(back);
  }
  equip.append(sec,basic,delta,tools);
  const create=(key)=>{
    const shade=node("div","ro-cp-shade hidden","cp-ro-"+key+"-shade");
    const win=node("div","ro-window ro-cp-sub"),head=node("div","ro-title ro-cp-head"),label=node("span","","cp-ro-"+key+"-label");
    const close=node("button","ro-cp-x","cp-ro-"+key+"-close");
    close.type="button";close.textContent="×";head.append(label,close);
    const body=node("div","ro-body ro-cp-sub-body","cp-ro-"+key+"-body"),foot=node("div","ro-cp-sub-foot","cp-ro-"+key+"-foot");
    win.setAttribute("role","dialog");win.setAttribute("aria-modal","true");win.setAttribute("aria-labelledby",label.id);
    win.append(head,body,foot);shade.append(win);cp.append(shade);
    return body;
  };
  const work=equip.querySelector(".eq-work");create("equip").append(work);
  const combat=create("stats"),changes=node("div","ro-cp-all-changes","cp-ro-all-changes");
  combat.append(changes,Se("cp-derived").parentElement,Se("cp-stats"));
  Se("cp-ro-stats-foot").append(Se("cp-stat-reset"));
}
function roCharBind(close,switchTab) {
  const cp=Se("charpanel"),win=cp.querySelector(".panel-window");
  const tr=(es,en,zh,pt,ja)=>S(es,en,zh,pt,ja);
  const details=tr("Estadísticas detalladas","Detailed stats","詳細屬性","Atributos detalhados","詳細ステータス");
  const hidden=e=>e.classList.contains("hidden");
  let returnFocus=null;
  const dismiss=key=>{
    Se("cp-ro-"+key+"-shade").classList.add("hidden");
    win.inert=false;
    if(returnFocus?.isConnected)returnFocus.focus();
    else if(key==="equip")cp.querySelector(".equip-slot.sel")?.focus();
    returnFocus=null;
  };
  const hideAll=()=>{for(const key of ["equip","stats"])Se("cp-ro-"+key+"-shade").classList.add("hidden");win.inert=false;returnFocus=null;};
  const open=(key,label,focus)=>{
    returnFocus=focus;
    const shade=Se("cp-ro-"+key+"-shade");
    Se("cp-ro-"+key+"-label").textContent=label;
    Se("cp-ro-"+key+"-body").scrollTop=0;
    win.inert=true;
    shade.classList.remove("hidden");
    Se("cp-ro-"+key+"-close").focus();
  };
  cp.roCharCloseSub=()=>{
    for(const key of ["stats","equip"])if(!hidden(Se("cp-ro-"+key+"-shade"))){dismiss(key);return true;}
    return false;
  };
  Se("cp-ro-close").onclick=close;
  Se("cp-ro-close").setAttribute("aria-label",d("Cerrar"));
  for(const key of ["equip","stats"]){
    const shade=Se("cp-ro-"+key+"-shade"),button=Se("cp-ro-"+key+"-close");
    shade.onclick=event=>{if(event.target===shade)dismiss(key);};
    button.onclick=()=>dismiss(key);
    button.setAttribute("aria-label",d("Cerrar"));
  }
  Se("cp-ro-details").textContent=details;
  Se("cp-ro-details").onclick=event=>open("stats",details,event.currentTarget);
  Se("cp-ro-stat-title").textContent=tr("Estadísticas básicas","Basic stats","基本屬性","Atributos básicos","基本ステータス");
  for(const btn of cp.querySelectorAll(".ro-cp-secondary-return"))btn.textContent=d("Volver");
  for(const [id,tab,caption] of [["cp-ro-inv","inv",d("Inventario")],["cp-ro-cards","cards",d("Cartas")]]){
    Se(id).textContent=caption;
  }
  for(const btn of cp.querySelectorAll("[data-ro-cp-open]"))btn.onclick=()=>switchTab(btn.dataset.roCpOpen);
  const captions={equip:d("Equipo"),cos:tr("Cosméticos","Appearance","外觀","Aparência","外観"),talents:tr("Job","Job","職業","Classe","職業")};
  for(const tab of cp.querySelectorAll(".tab-btn"))if(captions[tab.dataset.tab])tab.textContent=captions[tab.dataset.tab];
  const pointsLabel=tr("Puntos restantes","Points remaining","剩餘點數","Pontos restantes","残りポイント");
  const points=Se("cp-prim-left");points.parentElement.firstChild.textContent=pointsLabel+": ";
  return {open,hideAll,openSlot:(slot,focus)=>open("equip",slot,focus)};
}
function roCharDelta(before,after,delta) {
  const line=Se("cp-ro-delta"),full=Se("cp-ro-all-changes");
  line.replaceChildren();full.replaceChildren();
  if(!delta)return;
  const rows=after.filter(([key,value])=>before.has(key)&&before.get(key)!==value);
  if(!rows.length)return;
  const caption=S("Cambios","Changes","本次變化","Mudanças","変化");
  const row=([key,value])=>d(key)+" "+before.get(key)+" → "+value;
  const summary=document.createElement("span");
  summary.textContent=caption+"　"+row(rows[0]);
  line.append(summary);
  if(rows.length>1){
    const other=document.createElement("b");
    const count=rows.length-1;
    other.textContent=S("+"+count,"+"+count,"另 "+count+" 項","+"+count,"ほか "+count+" 件");
    line.append(other);
  }
  const heading=document.createElement("b");heading.textContent=caption;full.append(heading);
  for(const values of rows){const div=document.createElement("div");div.textContent=row(values);full.append(div);}
}
const petCSS=`
#cp-ro-pet-entry{display:grid;justify-items:center;align-content:center;gap:0;width:36px;height:37px;border:1px solid #7b9acf;border-radius:7px;background:#fff5d9;color:#263959;font-size:9px;font-weight:800;padding:1px;cursor:pointer}
#cp-ro-pet-entry img{width:20px;height:20px;object-fit:contain;image-rendering:pixelated}
#cp-ro-pet-entry.ro-cp-pet-empty{background:#f2f6ff;border-style:dashed}
.ro-cp-pet-dialog{margin:auto;width:min(90vw,520px);max-height:70dvh;padding:0;border:1px solid var(--ro-border);border-radius:13px;background:var(--ro-panel);color:var(--ro-text);box-shadow:0 12px 40px #0008}
.ro-cp-pet-dialog::backdrop{background:#18294775}
.ro-cp-pet-title{position:sticky;z-index:1;top:0;display:flex;justify-content:space-between;align-items:center;color:white;background:var(--ro-title);padding:4px 9px}
.ro-cp-pet-title h3{margin:0;font-size:15px}
.ro-cp-pet-body{padding:8px;overscroll-behavior:contain}
.ro-cp-pet-body #cp-pets{display:grid;grid-template-columns:repeat(6,minmax(0,1fr));gap:4px}
.ro-cp-pet-body #cp-pets .pet-cell{width:auto;min-width:0;max-width:100%}
.ro-cp-pet-body #cp-pet-detail{max-height:none;overflow:visible}
`;
module.exports=function applyShell(source){
  const edit=(a,b)=>{
    if(source.split(a).length!==2)throw Error("Unexpected character UI shell anchor: "+a.slice(0,100));
    source=source.replace(a,()=>b);
  };
  edit('function LG(a,e){Se("cp-back")',[
    'const roCharCSS='+JSON.stringify(css+petCSS)+';',roCharMount.toString(),roCharBind.toString(),roCharDelta.toString(),
    'function LG(a,e){roCharMount();Se("cp-back")'
  ].join('\n'));
  edit('const pe=UP(t.job,t.jobLevel,t.talents,i());Se("cp-points").textContent=d(pe===1?"{n} punto de talento":"{n} puntos de talento",{n:pe})',
       'const pe=UP(t.job,t.jobLevel,t.talents,t.job);Se("cp-points").textContent=Be.lang==="zh-TW"?pe+" 技能點未分配":d(pe===1?"{n} punto de talento":"{n} puntos de talento",{n:pe})');
  edit('Se("cp-stat-points").textContent=d(de===1?"{n} punto de estado":"{n} puntos de estado",{n:de})',
       'Se("cp-stat-points").textContent=Be.lang==="zh-TW"?de+" 素質點未分配":d(de===1?"{n} punto de estado":"{n} puntos de estado",{n:de})');
  edit('Se("cp-points").style.visibility=I==="talents"?"":"hidden",Se("cp-stat-points").style.visibility=I==="stats"?"":"hidden",po(),ve("cp-sock")',
       'roCharView.hideAll(),po(),ve("cp-sock")');
  edit('if(gi("charpanel"))return document.getElementById("cp-back").click();',
       'if(gi("charpanel")){if(document.getElementById("charpanel").roCharCloseSub?.())return;return document.getElementById("cp-back").click()}');
  edit('s(),po(),ll(),ve("cp-sock"),ve("charpanel")};Se("cp-back").onclick=()=>{K3(),e.onBack()},',
       's(),po(),ll(),roCharView.hideAll(),Se("charpanel").roPetStop?.(),ve("cp-sock"),ve("charpanel")};Se("cp-back").onclick=()=>{K3(),e.onBack()};const roCharView=roCharBind(Se("cp-back").onclick,sk);');
  edit('Se("cp-eq-current").innerHTML=pe,Se("cp-eq-cmp").innerHTML',
       'Se("cp-ro-equip-foot").replaceChildren(),Se("cp-eq-current").innerHTML=pe,Se("cp-eq-cmp").innerHTML');
  edit('n(),Ja()})},R=()=>{const I=h(t.equipped[Da])',
       'n(),Ja()});for(const action of [le,Ge,Je])if(action)Se("cp-ro-equip-foot").append(action)},R=()=>{const I=h(t.equipped[Da])');
  edit('Ce.onclick=()=>{Da=Ce.dataset.slot,q=j=null,z()}',
       'Ce.tabIndex=0;Ce.setAttribute("role","button");Ce.setAttribute("aria-label",u(Ce.dataset.slot).name);Ce.onclick=()=>{Da=Ce.dataset.slot,q=j=null,z(),roCharView.openSlot(u(Da).name,Ce)};Ce.onkeydown=event=>{if(event.key==="Enter"||event.key===" "){event.preventDefault();Ce.click()}}');
  edit('if(I.kind==="A")return Kh(P),Ct(Ya("#cp-eq-list .cand")[0]??ld()),!0;',
       'if(I.kind==="A")return P.click(),!0;');
  edit('X==="equip"?O3(I,P):X==="stats"?F3(I,P)',
       'X==="equip"?(P?.closest("#cp-prim")?F3(I,P):O3(I,P)):X==="stats"?F3(I,P)');
  edit('const ae=zA(P),pe=I>0?"up":"down";Se("cp-derived")',
       'const ae=zA(P),pe=I>0?"up":"down";roCharDelta(Ug,ae,I);Se("cp-derived")');
  return source;
};
