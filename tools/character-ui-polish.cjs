// Phone-only: safe edges, appearance hints and compact pet shortcut.
const css=`
#charpanel.ro-char-sheet.ro-cp-bag-nav{--ro-cp-left:max(9px,env(safe-area-inset-left,0px));--ro-cp-right:max(9px,env(safe-area-inset-right,0px));--ro-cp-bottom:max(8px,env(safe-area-inset-bottom,0px));--ro-bag-row:clamp(21px,min((100vw - 56px) / 7,(94dvh - 250px) / 6),51px);--ro-bag-gap:3px;--ro-bag-icon-size:24px;--ro-bag-icon-max-w:82%;--ro-bag-icon-max-h:85%;--ro-bag-tile-width:calc((100vw - max(var(--ro-cp-left), (100vw - 840px) / 2) - max(var(--ro-cp-right), (100vw - 840px) / 2) - 14px - var(--ro-bag-gap)*6)/7)}
#charpanel.ro-char-sheet.ro-cp-bag-nav>.panel-window{height:min(calc(530px + var(--ro-cp-bottom) - 6px),94dvh,max(calc(82dvh - 22px + var(--ro-cp-bottom) - 6px),calc(463px + var(--ro-cp-bottom) - 6px)));max-height:none}
#charpanel.ro-char-sheet.ro-cp-bag-nav .panel-window>.ro-cp-head{padding-left:max(12px,var(--ro-cp-left));padding-right:max(12px,var(--ro-cp-right))}
#charpanel.ro-char-sheet.ro-cp-bag-nav .cp-tabrow{padding-left:var(--ro-cp-left);padding-right:var(--ro-cp-right)}
#charpanel.ro-char-sheet.ro-cp-bag-nav .panel-body>.tab{padding-left:max(var(--ro-cp-left),calc((100vw - 840px) / 2));padding-right:max(var(--ro-cp-right),calc((100vw - 840px) / 2));padding-bottom:var(--ro-cp-bottom)}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-ro-pet-entry{width:27px;height:27px;min-width:0;min-height:0;padding:2px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-ro-pet-entry img{width:20px;height:20px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-ro-pet-entry::after{content:"";position:absolute;inset:-4px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos .ro-appearance-preview{grid-template-rows:auto minmax(0,1fr) auto;row-gap:1px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos .ro-appearance-preview #cp-cos-detail{grid-row:2}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos .ro-appearance-rotate{grid-column:1;grid-row:3;justify-self:center;align-self:center;text-align:center;white-space:nowrap;pointer-events:none;font-size:clamp(8px,2.65vw,10px);line-height:1.18;color:var(--ro-muted);margin:0}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos .ro-appearance-preview>.box-title{grid-column:1;grid-row:1;justify-self:start}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos .ro-appearance-count{grid-column:2;grid-row:1;justify-self:end;align-self:center;text-align:right;color:var(--ro-muted);font-size:10px;line-height:13px;white-space:nowrap}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos .ro-appearance-categories{min-height:0;padding-block:1px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos .ro-appearance-count #cp-cos-count{font-size:inherit;margin-left:3px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos .ro-appearance-preview{grid-template-columns:clamp(128px,42vw,182px) minmax(0,1fr);column-gap:clamp(10px,3.2vw,15px)}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos #cp-cos-detail>.eq-name,
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos #cp-cos-detail>.ro-appearance-source{display:block;min-width:0;max-width:100%;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos #cp-cos-detail>.ro-appearance-help{white-space:normal;overflow-wrap:anywhere;word-break:normal}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos .ro-appearance-preview #cp-cos-avatar{align-self:safe end;width:min(100%,calc(clamp(105px,17.5dvh,145px) * 284 / 220));height:auto}
@media(max-height:455px){
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos .ro-appearance-layout{gap:5px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos .ro-appearance-preview #cp-cos-avatar{width:min(100%,min(116px,31dvh))}
}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos #cp-cos-detail>.eq-name{transform:translateY(-3px)}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos #cp-cos-detail>.ro-appearance-source{white-space:normal;overflow-wrap:anywhere;text-overflow:clip}
@media(max-height:455px){
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos .ro-appearance-layout{gap:3px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos #cp-cos-detail .btn-row{margin-block:1px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos #cp-cos-detail .ro-btn{min-height:22px;padding-block:1px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-cos #cp-cos-detail>.muted{line-height:1.18}
}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag #cp-inventory>.item-cell>.ro-eq-slot-badge,
#charpanel.ro-char-sheet.ro-cp-bag-nav .equip-slot>.ro-eq-slot-badge{position:absolute;z-index:2;display:flex;align-items:center;pointer-events:none;font-variant-numeric:tabular-nums;font-size:clamp(7px,2.4vw,10px);line-height:1;font-weight:900;white-space:nowrap}
#charpanel.ro-char-sheet.ro-cp-bag-nav .ro-eq-slot-refine{top:2px;right:3px;padding:0;background:none;color:#f47f20;text-shadow:0 1px #fff9}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag #cp-inventory>.item-cell,
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot{isolation:isolate;--ro-socket-height:4px;--ro-socket-bottom:2px}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag #cp-inventory>.item-cell>.ro-eq-slot-cards,
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot>.ro-eq-slot-cards{z-index:4;right:5px;bottom:var(--ro-socket-bottom);gap:.75px;max-width:calc(100% - 10px)}
#charpanel.ro-char-sheet.ro-cp-bag-nav .ro-eq-slot-hole{display:block;flex:0 1 auto;width:clamp(4px,1.5vw,6px);min-width:2px;height:var(--ro-socket-height);box-sizing:border-box;border:1px solid #566479;border-radius:1px;background:#252832;transform:skew(-23deg)}
#charpanel.ro-char-sheet.ro-cp-bag-nav .ro-eq-slot-hole.t1{background:#fff}
#charpanel.ro-char-sheet.ro-cp-bag-nav .ro-eq-slot-hole.t2{background:#83c96a}
#charpanel.ro-char-sheet.ro-cp-bag-nav .ro-eq-slot-hole.t3{background:#56a9ed}
#charpanel.ro-char-sheet.ro-cp-bag-nav .ro-eq-slot-hole.mini{background:#ae74d9}
#charpanel.ro-char-sheet.ro-cp-bag-nav .ro-eq-slot-hole.mvp{background:#f4bc4c}
@media(min-height:500px){
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot:has(>.ico>img){background:#f2f6ff}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot:is(.q1,.q2,.q3,.q4,.q5):has(>.ico>img){background:linear-gradient(#fff,color-mix(in srgb,var(--qc) 18%,#f2f6ff))}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot>.ico:has(>img){position:absolute;z-index:0;inset:0;width:auto;height:auto;display:flex;align-items:center;justify-content:center;background:none;border:0;box-shadow:none}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot>.ico:has(>img)::before{content:none}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot .ico>img{display:block;flex:none;width:var(--ro-bag-icon-size);height:var(--ro-bag-icon-size);max-width:var(--ro-bag-icon-max-w);max-height:var(--ro-bag-icon-max-h);object-fit:contain;object-position:center;image-rendering:pixelated}
#charpanel.ro-char-sheet.ro-cp-bag-nav:has(#cp-tab-equip:not(.hidden))>.panel-window{height:min(calc(570px + var(--ro-cp-bottom) - 6px),94dvh,max(calc(82dvh + 34px + var(--ro-cp-bottom) - 6px),calc(526px + var(--ro-cp-bottom) - 6px)))}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip:not(.hidden){grid-template-rows:auto minmax(0,1fr) auto auto}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .cp-header{margin-bottom:1px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot{width:clamp(40px,12vw,49px);max-height:43px}
}
@media(min-height:540px){
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag #cp-inventory>.item-cell,
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot{--ro-socket-height:5px;--ro-socket-bottom:3px}
}

@media(orientation:portrait){
#charpanel.ro-char-sheet.ro-cp-bag-nav:not(.ro-cp-mode-bag):has(#cp-tab-equip)>.panel-window{height:auto;max-height:98dvh}
#charpanel.ro-char-sheet.ro-cp-bag-nav:not(.ro-cp-mode-bag) .panel-window>.panel-body{position:relative;flex:1 1 auto}
#charpanel.ro-char-sheet.ro-cp-bag-nav:not(.ro-cp-mode-bag) #cp-tab-equip{flex:1 1 auto}
#charpanel.ro-char-sheet.ro-cp-bag-nav:not(.ro-cp-mode-bag) #cp-tab-equip.hidden{display:grid!important;visibility:hidden;pointer-events:none;overflow:hidden}
#charpanel.ro-char-sheet.ro-cp-bag-nav:not(.ro-cp-mode-bag) .panel-body>:is(#cp-tab-cos,#cp-tab-talents):not(.hidden){position:absolute;inset:0;box-sizing:border-box;width:100%;height:100%}
#charpanel.ro-char-sheet.ro-cp-bag-nav:not(.ro-cp-mode-bag) #cp-tab-equip{grid-template-rows:auto minmax(0,calc(10px + 5 * var(--ro-bag-row) + 4 * var(--ro-bag-gap))) auto auto}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-col{gap:var(--ro-bag-gap)}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot{width:var(--ro-bag-tile-width);height:min(100%,var(--ro-bag-row));max-height:none;border-radius:6px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-center{display:grid;grid-template-rows:auto minmax(0,1fr) var(--ro-bag-row);justify-items:center;align-items:center;box-sizing:border-box;padding-top:18px;row-gap:3px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-center #cp-avatar{grid-row:2;position:static;width:100%;height:100%;min-height:0;max-height:none;object-position:center bottom}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-center #cp-ro-pet-entry{grid-row:3;position:relative;inset:auto;transform:none;box-sizing:border-box;width:var(--ro-bag-tile-width);height:var(--ro-bag-row);padding:0;border-radius:6px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-center #cp-ro-pet-entry img{width:var(--ro-bag-icon-size);height:var(--ro-bag-icon-size);max-width:var(--ro-bag-icon-max-w);max-height:var(--ro-bag-icon-max-h)}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-center #cp-strip-all{grid-row:1;position:relative;inset:auto;transform:none}
}
@media(orientation:portrait) and (max-height:535px){
#charpanel.ro-char-sheet.ro-cp-bag-nav:not(.ro-cp-mode-bag) .ro-cp-head{min-height:28px;padding-block:1px}
#charpanel.ro-char-sheet.ro-cp-bag-nav:not(.ro-cp-mode-bag) .cp-tabrow .tab-btn{min-height:27px;padding-block:2px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip #cp-prim .prim-row{--ro-prim-size:16px;min-height:18px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip #cp-radar svg{max-height:18dvh}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .cp-header{padding-block:2px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-layout{padding-block:1px}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-col{gap:2px}
#charpanel.ro-char-sheet.ro-cp-bag-nav:not(.ro-cp-mode-bag) #cp-tab-equip{grid-template-rows:auto minmax(0,calc(12px + 5 * var(--ro-bag-row))) auto auto}
}

/* Match the backpack's item border without resizing the equipment slots. */
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot{border-color:var(--ro-line);box-shadow:none}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot:where(:has(>.ico>img[data-ro-eq-rare])){border-color:var(--ro-blue-2)}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot.q1{--ro-eq-frame:#3cc25c}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot.q2{--ro-eq-frame:#4a82e6}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot.q3{--ro-eq-frame:#a050e0}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot.q4{--ro-eq-frame:#f08a20}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot.q5{--ro-eq-frame:#e0394f}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip .equip-slot:is(.q1,.q2,.q3,.q4,.q5){border-color:var(--ro-eq-frame);box-shadow:inset 0 0 0 1px var(--ro-eq-frame),inset 0 0 8px var(--qg)}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag #cp-inventory>.item-cell:has(>.ro-eq-slot-refine)>.new-tag{inset:auto auto 9px 1px}
`;
module.exports=function polish(source){
  const edit=(a,b)=>{if(source.split(a).length!==2)throw Error("Handset polish anchor: "+a);source=source.replace(a,()=>b);};
  edit('style.id="ro-mobile-bag-style";style.textContent=roMobileBagCSS;',
       'style.id="ro-mobile-bag-style";style.textContent=roMobileBagCSS+'+JSON.stringify(css)+';');
  edit('const name=document.createElement("span");name.textContent=pet?petName:text;\n      entry.replaceChildren(image,name);','entry.replaceChildren(image);');
  edit('categories.append(title,filters);','categories.append(filters);\n    const collected=document.createElement("div");collected.className="ro-appearance-count";collected.textContent=S("Colección","Collected","已收集","Coleção","収集");collected.append(count);title.remove();preview.append(collected);\n    const rotate=document.createElement("div");rotate.className="ro-appearance-rotate";rotate.textContent=S("Toca para girar","Tap to rotate","點擊角色可轉向","Toque para girar","タップで回転");preview.append(rotate);');
  // Keep calculation targets in the hidden legacy stat tab; show only the
  // overview chips in the handset detailed stats modal.
  edit('combat.append(changes,Se("cp-derived").parentElement,Se("cp-stats"));',
       'Se("cp-tab-stats").append(changes);combat.append(Se("cp-stats"));');
  // Give taller headgear more clearance without moving the equipment preview.
  const start=source.indexOf("function roCharPhonePanel("),end=source.indexOf("const roCharHandset=",start);
  if(start<0||end<0)throw Error("Missing phone controller");
  const panel=source.slice(start,end),anchor="pe.width/2,pe.height*.76,pe.id===\"cp-cos-avatar\"?1.85:1.5)";
  if(panel.split(anchor).length!==2)throw Error("Missing appearance avatar anchor");
  source=source.slice(0,start)+panel.replace(anchor,"pe.width/2,(pe.id===\"cp-cos-avatar\"?pe.height-34:pe.height*.76),pe.id===\"cp-cos-avatar\"?1.85:1.5)")+source.slice(end);
  const adjustPreview=(a,b)=>{const from=source.indexOf("function roCharPhonePanel("),to=source.indexOf("const roCharHandset=",from);if(from<0||to<0)throw Error("No phone preview");const p=source.slice(from,to);if(p.split(a).length!==2)throw Error("Appearance anchor "+a);source=source.slice(0,from)+p.replace(a,()=>b)+source.slice(to);};
  adjustPreview("pe.width/2,(pe.id===\"cp-cos-avatar\"?pe.height-34:pe.height*.76),pe.id===\"cp-cos-avatar\"?1.85:1.5)","pe.id===\"cp-cos-avatar\"?143:pe.width/2,(pe.id===\"cp-cos-avatar\"?pe.height-34:pe.height*.76),pe.id===\"cp-cos-avatar\"?1.85:1.5)");
  adjustPreview("${Ce?`<div class=\"muted\">${Ce}</div>`:\"\"}\n      <div class=\"btn-row\"><button class=\"ro-btn small${ha?\" primary\":\"\"}\" data-cos-use","${Ce?`<div class=\"muted ro-appearance-source\">${Ce}</div>`:\"\"}\n      <div class=\"btn-row\"><button class=\"ro-btn small${ha?\" primary\":\"\"}\" data-cos-use");
  adjustPreview("<div class=\"muted\">${d(\"Los cosméticos solo cambian cómo se ve:","<div class=\"muted ro-appearance-help\">${d(\"Los cosméticos solo cambian cómo se ve:");
  adjustPreview(",Se(\"cp-cos-detail\").querySelector(\"[data-cos-use]\").onclick=",",Se(\"cp-cos-detail\").querySelectorAll(\".eq-name,.ro-appearance-source\").forEach(line=>line.title=line.textContent.trim()),Se(\"cp-cos-detail\").querySelector(\"[data-cos-use]\").onclick=");
  adjustPreview("      avatar.parentElement!==preview||preview.parentElement!==layout)return;","      avatar.parentElement!==preview||preview.parentElement!==layout)return;\n    avatar.width=284;avatar.height=284;avatar.getContext(\"2d\").imageSmoothingEnabled=false;");
  adjustPreview("<div class=\"muted ro-appearance-help\">${d(\"Los cosméticos solo cambian cómo se ve: las estadísticas son las de tu equipo. Son de la cuenta y no se comercian.\")}</div>","<div class=\"muted ro-appearance-help\">${Be.lang===\"zh-TW\"?\"外觀道具只會改變外表<br>屬性仍以目前裝備為準。屬於帳號，無法交易。\":d(\"Los cosméticos solo cambian cómo se ve: las estadísticas son las de tu equipo. Son de la cuenta y no se comercian.\")}</div>");
  adjustPreview("Se(\"cp-cos-detail\").querySelectorAll(\".eq-name,.ro-appearance-source\").forEach(line=>line.title=line.textContent.trim()),Se(\"cp-cos-detail\").querySelector(\"[data-cos-use]\").onclick=","Se(\"cp-cos-detail\").querySelectorAll(\".eq-name,.ro-appearance-source\").forEach(line=>{\n        const text=line.textContent.trim();line.title=text;\n        if(!line.classList.contains(\"ro-appearance-source\"))return;\n        const parts=text.split(/[：:]\\s*/u).map(part=>part.trim()).filter(Boolean);\n        if(parts.length<2)return;\n        line.replaceChildren(...parts.flatMap((part,index)=>index?[document.createElement(\"br\"),document.createTextNode(part)]:[document.createTextNode(part)]));\n      }),Se(\"cp-cos-detail\").querySelector(\"[data-cos-use]\").onclick=");
  adjustPreview("return d(\"Logro del Cronista: mata {n} veces a {m} (llevas {k}).\",{n:Fu,m:d(ae),k:Math.min(Z,Fu)})","const goal=d(\"Logro del Cronista: mata {n} veces a {m} (llevas {k}).\",{n:Fu,m:d(ae),k:Math.min(Z,Fu)});return Be.lang===\"zh-TW\"?`${goal.split(/[：:]/u,1)[0]}：擊敗 ${d(ae)} ${Math.min(Z,Fu)}/${Fu}次`:goal");
  adjustPreview("[$t.length?d(\"Tapa también: {s}.\",{s:$t.join(\", \")}):\"\",Ye??\"\"].filter(Boolean).join(\" \")","(Ye??\"\")");
  adjustPreview("</b></div>${Ce?`<div class=\"muted ro-appearance-source\">${Ce}</div>`:\"\"}","</b></div>${Ge!==null&&Ge!==rm&&$t.length?`<div class=\"muted ro-appearance-cover\">${Be.lang===\"zh-TW\"?\"同時遮住 \"+$t.join(\"、\").replace(/（/g,\"(\").replace(/）/g,\")\"):d(\"Tapa también: {s}.\",{s:$t.join(\", \")})}</div>`:\"\"}${Ce?`<div class=\"muted ro-appearance-source\">${Ce}</div>`:\"\"}");
  adjustPreview("      <div class=\"ico\">${P?`<img src=\"${Ee(P.itemId)}\">`:\"\"}</div>\n      <div><span class=\"lbl\">${I.name}${k(I.gear)?E:\"\"}</span><span class=\"nm\">${P?ot(l(P)):\"—\"}</span></div>","      <div class=\"ico\">${P?`<img src=\"${Ee(P.itemId)}\"${Ae[P.itemId]?.rare?` data-ro-eq-rare`:\"\"}>`:\"\"}</div>\n      ${roEquipSlotBadges(P)}\n      <div><span class=\"lbl\">${I.name}${k(I.gear)?E:\"\"}</span><span class=\"nm\">${P?ot(l(P)):\"—\"}</span></div>");
  edit("const captions={inv:roMobileBagLabel(),cards:d(\"Cartas\"),","const captions={inv:roMobileBagLabel(),cards:tr(\"Cartas\",\"Cards\",\"卡冊\",\"Cartas\",\"カード\"),");
  edit("function roCharBind(close,switchTab) {","function roEquipCardTone(id){\n  if(!id)return \"empty\";\n  const kind=zU(id);\n  if(kind===\"mvp\")return \"mvp\";\n  if(kind===\"mini\"||kind===\"miniboss\")return \"mini\";\n  return \"t\"+Math.max(1,Math.min(3,HU(id)));\n}\nfunction roEquipSlotBadges(item){\n  return `${item?.refine>0?`<span class=\"ro-eq-slot-badge ro-eq-slot-refine\">+${item.refine}</span>`:\"\"}${item?.cards.length?`<span class=\"ro-eq-slot-badge ro-eq-slot-cards\" aria-hidden=\"true\">${Array.from(item.cards,card=>`<i class=\"ro-eq-slot-hole ${roEquipCardTone(card)}\"></i>`).join(\"\")}</span>`:\"\"}`;\n}\nfunction roCharBind(close,switchTab) {");
  return source;
};
