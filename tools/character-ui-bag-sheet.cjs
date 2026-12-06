// Handset-only backpack and album layout; keep the native filters and item actions.
const css=`
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag{
  --ro-bag-row:clamp(22px,min((100vw - 56px) / 7,(92dvh - 188px) / 6),51px);
  --ro-bag-gap:3px;
}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag>.panel-window{height:auto;max-height:96dvh}
#charpanel.ro-char-sheet.ro-cp-mode-bag .panel-window>.panel-body{flex:0 1 auto}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag .panel-body>:is(#cp-tab-inv,#cp-tab-cards):not(.hidden){display:flex;flex-direction:column;flex:0 1 auto;overflow:hidden}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-tab-inv,#cp-tab-cards)>.browse-layout{display:flex;flex-direction:column;min-height:0;gap:0}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout>.inv-box{display:flex;flex-direction:column;min-height:0;min-width:0;padding:4px;overflow:hidden}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout>.inv-box>.box-title{margin:0 0 3px;font-size:11px}
#charpanel.ro-char-sheet.ro-cp-mode-bag #cp-tab-cards .browse-layout>.inv-box>.box-title{display:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout :is(.inv-filters,.inv-sort){flex:none;margin:0 0 4px;gap:3px}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout :is(.inv-chip,.inv-mine,.inv-sort-label){font-size:clamp(9px,2.65vw,11px);line-height:1.2}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout .inv-chip{padding:3px 5px;min-height:22px}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards){
  display:grid;grid-template-columns:repeat(7,minmax(0,1fr));grid-auto-rows:var(--ro-bag-row);
  flex:0 1 auto;min-height:0;height:calc(var(--ro-bag-row)*6 + var(--ro-bag-gap)*5);gap:var(--ro-bag-gap);
  align-content:start;overflow:hidden auto;overscroll-behavior:contain;touch-action:pan-y;
}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards)>.item-cell{
  box-sizing:border-box;min-width:0;width:100%;height:100%;aspect-ratio:auto;padding:0;border-radius:6px;overflow:hidden;
}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards)>.item-cell img{max-width:82%;max-height:85%;object-fit:contain}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards) .new-tag{right:0;top:0}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-cp-sub{height:auto;max-height:min(78dvh,570px)}
#charpanel.ro-char-sheet #cp-ro-bag-shade .browse-detail{min-height:0;margin:0}
#charpanel.ro-char-sheet #cp-ro-bag-shade .browse-detail>.box-title{display:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-empty-slot{box-sizing:border-box;min-width:0;min-height:0;border:1px solid var(--ro-line);border-radius:6px;background:var(--ro-panel-2);pointer-events:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-empty-note{flex:none;margin:0 0 4px;font-size:10px;line-height:1.25;color:var(--ro-muted)}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag{--ro-bag-row:clamp(21px,min((100vw - 56px) / 7,(94dvh - 232px) / 6),51px)}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag>.panel-window{height:min(96dvh,calc(var(--ro-bag-row)*6 + var(--ro-bag-gap)*5 + 193px + var(--ro-cp-bottom,8px)))}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag .panel-window>.panel-body,
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag .panel-body>:is(#cp-tab-inv,#cp-tab-cards):not(.hidden),
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-tab-inv,#cp-tab-cards)>.browse-layout,
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout>.inv-box{flex:1 1 auto}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards){margin-top:auto}
#charpanel.ro-char-sheet #cp-kafra{display:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag:has(#cp-tab-inv:not(.hidden)) #cp-kafra{display:block;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:10px}
#charpanel.ro-char-sheet.ro-cp-mode-bag #cp-tab-inv .browse-layout>.inv-box>.box-title{display:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-options{display:flex;align-items:center;flex-wrap:wrap;gap:3px;margin-bottom:4px}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-options .inv-sort{margin:0;min-height:0}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-options label{white-space:nowrap}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-select{max-width:130px;height:24px;border:1px solid var(--ro-line);border-radius:6px;background:var(--ro-panel);color:var(--ro-text);font:inherit;padding:1px 3px}
`;
function roBagFillSlots(grid){
  const notice=grid.querySelector(":scope > .empty-note");
  let status=grid.previousElementSibling;
  if(!status?.classList.contains("ro-bag-empty-note")){
    status=document.createElement("div");
    status.className="ro-bag-empty-note";
    status.setAttribute("role","status");
    grid.before(status);
  }
  status.textContent=notice?.textContent??"";
  status.hidden=!notice;
  notice?.remove();
  const itemCount=grid.childElementCount;
  const total=Math.max(42,Math.ceil(itemCount/7)*7);
  const slots=document.createDocumentFragment();
  for(let i=itemCount;i<total;i++){
    const slot=document.createElement("span");
    slot.className="ro-bag-empty-slot";
    slot.setAttribute("aria-hidden","true");
    slots.append(slot);
  }
  grid.append(slots);
}
module.exports=function bagSheet(source){
  function edit(s,a,b){if(s.split(a).length!==2)throw Error("Handset bag sheet anchor: "+a);return s.replace(a,()=>b);}
  const start=source.indexOf("function roCharPhonePanel("),end=source.indexOf("const roCharHandset=",start);
  if(start<0||end<0)throw Error("Handset character controller missing");
  let b=source.slice(start,end);
  b=edit(b,'let _=null,F=null;','let _=null,F=null;const roBagOpen=id=>{if(!roBagMode)return;po();const detail=Se(id);for(const pane of Se("cp-ro-bag-body").children)pane.hidden=pane!==detail;roCharView.open("bag",S("Detalle","Item details","詳細資訊","Detalhes","詳細"),Se(id==="cp-card-detail"?"cp-cards":"cp-inventory").querySelector(".item-cell.sel"));};');
  b=edit(b,'F=Number(xe.dataset.ore),J()','F=Number(xe.dataset.ore),J(),roBagOpen("cp-inv-detail")');
  b=edit(b,'_=xe.dataset.uid,M(_)&&z(),J()','_=xe.dataset.uid,M(_)&&z(),J(),roBagOpen("cp-inv-detail")');
  b=edit(b,'oe=Number(Pe.dataset.card),ht()','oe=Number(Pe.dataset.card),ht(),roBagOpen("cp-card-detail")');
  for(const [marker,endMarker,expr] of [['data-ore="${xe}"','</div>','kt(xe)'],['data-uid="${xe.uid}"','</div>','l(xe)'],['data-card="${Pe}"','</div>','jt(Pe)']]){
    const i=b.indexOf(marker),begin=b.lastIndexOf('<div class=',i),end=b.indexOf(endMarker,i);
    if(i<0||begin<0||end<0)throw Error("Missing item cell "+marker);
    b=b.slice(0,begin)+'<button type="button" title="${ot('+expr+').replace(/"/g,\"&quot;\")}" '+b.slice(begin+5,end)+'</button>'+b.slice(end+6);
  }
  b=edit(b,'J5(t,P.uid),F4(P.uid),_=null,n(),Ja()','J5(t,P.uid),F4(P.uid),_=null,roCharView.closeBag(),n(),Ja()');
  b=edit(b,'}),V();return','}),V();if(roBagMode)roBagFillSlots(I);return');
  b=edit(b,'</div>\x60,ne()},ne=', '</div>\x60,ne();if(roBagMode)roBagFillSlots(I)},ne=');
  b=edit(b,';const pe=Se("cp-card-detail")',';if(roBagMode)roBagFillSlots(ae);const pe=Se("cp-card-detail")');
  for(const suffix of [' <small>${At}</small>',' <small>${ha.length}</small>',' <small>${Je}</small>'])b=edit(b,suffix,'');
  const sortStart=b.indexOf('const mt=Se("cp-inv-sort");'),sortEnd=b.indexOf('if(jn){I.innerHTML=',sortStart);
  if(sortStart<0||sortEnd<0)throw Error("Missing sort or tier controls");
  b=b.slice(0,sortStart)+"const mt=Se(\"cp-inv-sort\");mt.classList.toggle(\"hidden\",jn);\nif(!jn){\n  const sortLabel=d(\"Ordenar\"),tierLabel=S(\"Tier\",\"Tier\",\"\u968e\u7d1a\",\"Tier\",\"\u30c6\u30a3\u30a2\");\n  mt.innerHTML=`<label class=\"inv-sort-label\">${sortLabel} <select class=\"ro-bag-select\" id=\"cp-sort-select\">${TG.map(xe=>`<option value=\"${xe.id}\"${xe.id===zd?\" selected\":\"\"}>${d(xe.name)}</option>`).join(\"\")}</select></label><label class=\"inv-mine${Z?\"\":\" off\"}\"><input type=\"checkbox\" id=\"cp-only-new\"${ae?\" checked\":\"\"}${Z?\"\":\" disabled\"}> ${d(\"Solo lo nuevo\")}</label>`;\n  Se(\"cp-sort-select\").onchange=event=>{zd=event.currentTarget.value,J()};\n  Se(\"cp-only-new\").onchange=event=>{t$=event.currentTarget.checked,J()};\n  const Pn=Se(\"cp-inv-tier\");Pn.classList.toggle(\"hidden\",le.length<2);\n  if(le.length>1){\n    const opts=le.map(At=>`<option value=\"${At}\"${pi===At?\" selected\":\"\"}${Ge.some(ri=>pe.get(ri.uid)===At)?\"\":\" disabled\"}>T${At}</option>`).join(\"\");\n    Pn.innerHTML=`<label class=\"inv-sort-label\">${tierLabel} <select class=\"ro-bag-select\" id=\"cp-tier-select\"><option value=\"0\"${pi?\"\":\" selected\"}>${d(\"Todo\")}</option>${opts}</select></label>`;\n    Se(\"cp-tier-select\").onchange=event=>{pi=Number(event.currentTarget.value),J()};\n  }\n}else Se(\"cp-inv-tier\").classList.add(\"hidden\");\n"+b.slice(sortEnd);
  source=source.slice(0,start)+b+source.slice(end);
  source=edit(source,'  const work=equip.querySelector(".eq-work");create("equip").append(work);',
    '  const work=equip.querySelector(".eq-work");create("equip").append(work);\n  const bag=create("bag");bag.append(Se("cp-inv-detail"),Se("cp-card-detail"));\n  const bagOptions=node("div","ro-bag-options");Se("cp-inv-sort").before(bagOptions);bagOptions.append(Se("cp-inv-sort"),Se("cp-inv-tier"));\n  Se("cp-ro-close").before(Se("cp-kafra"));\n  const bagStyle=node("style");bagStyle.textContent='+JSON.stringify(css)+';document.head.append(bagStyle);');
  source=edit(source,'function roCharMount() {',roBagFillSlots.toString()+'\nfunction roCharMount() {');
  source=edit(source,'for(const key of ["equip","stats"])Se','for(const key of ["equip","stats","bag"])Se');
  source=edit(source,'for(const key of ["stats","equip"])if','for(const key of ["bag","stats","equip"])if');
  source=edit(source,'for(const key of ["equip","stats"]){','for(const key of ["equip","stats","bag"]){');
  source=edit(source,'    else if(key==="equip")cp.querySelector(".equip-slot.sel")?.focus();','    else if(key==="equip")cp.querySelector(".equip-slot.sel")?.focus();\n    else if(key==="bag")cp.querySelector(".tab:not(.hidden) .item-cell.sel")?.focus();');
  source=edit(source,'return {open,hideAll,openSlot:', 'return {open,hideAll,closeBag:()=>{if(!hidden(Se("cp-ro-bag-shade")))dismiss("bag");},openSlot:');
  return source;
};
