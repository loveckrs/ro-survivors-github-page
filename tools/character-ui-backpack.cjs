// Handset lobby entry and fixed-height allocation preview. All item actions still
// use the existing character-controller inventory and card renderers.
const css=`
#lobby-actions.ro-mobile-bag-actions{width:max-content;max-width:calc(100vw - 12px);gap:4px}
#lobby-actions.ro-mobile-bag-actions .ro-btn{flex:0 1 auto;min-width:0;padding:6px clamp(5px,2vw,11px);font-size:clamp(11px,3.55vw,14px);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
#lobby-actions.ro-mobile-bag-actions .desktop-only{display:none!important}
#charpanel.ro-char-sheet.ro-cp-bag-nav>.panel-window{height:min(530px,94dvh,max(calc(82dvh - 22px),463px));max-height:min(530px,94dvh,max(calc(82dvh - 22px),463px))}
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip:not(.hidden){grid-template-rows:auto minmax(0,min(27dvh,168px)) auto auto}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag .cp-tabrow .tabs{grid-template-columns:repeat(2,minmax(0,1fr))}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag .cp-tabrow .tab-btn:is([data-tab=inv],[data-tab=cards]){display:block!important}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag .cp-tabrow .tab-btn:not([data-tab=inv]):not([data-tab=cards]){display:none}
#charpanel.ro-char-sheet.ro-cp-bag-nav>#cp-ro-stat-preview{box-sizing:border-box;height:min(244px,var(--ro-cp-preview-room,244px));max-height:none}
#charpanel.ro-char-sheet.ro-cp-bag-nav>#cp-ro-stat-preview .ro-cp-preview-top{min-height:20px;flex:0 0 auto}
#charpanel.ro-char-sheet.ro-cp-bag-nav>#cp-ro-stat-preview .ro-cp-preview-hint{display:block;flex:0 0 auto;text-align:center;font-size:9px;line-height:12px;padding:1px 5px 2px;color:var(--ro-muted)}
#charpanel.ro-char-sheet.ro-cp-bag-nav>#cp-ro-stat-preview .ro-cp-preview-body{flex:1 1 auto;min-height:0}
@media(max-height:455px){
#charpanel.ro-char-sheet.ro-cp-bag-nav #cp-tab-equip:not(.hidden){grid-template-rows:auto minmax(54px,min(27dvh,168px)) auto minmax(35px,auto)}
}
`;
function roMobileBagStyle(){
  if(Se("ro-mobile-bag-style"))return;
  const style=document.createElement("style");
  style.id="ro-mobile-bag-style";style.textContent=roMobileBagCSS;
  document.head.append(style);
}
function roMobileBagLabel(){return S("Inventario","Backpack","背包","Inventário","バッグ");}
function roPhoneLobbyBag(id){
  if(!roCharHandset)return;
  const actions=Se("lobby-actions"),character=Se("lobby-char");
  if(!actions||!character)return;
  roMobileBagStyle();
  actions.classList.add("ro-mobile-bag-actions");
  let button=Se("lobby-backpack");
  if(!button){
    button=document.createElement("button");
    button.type="button";button.id="lobby-backpack";button.className="ro-btn";
    character.insertAdjacentElement("afterend",button);
  }
  button.textContent=roMobileBagLabel();
  button.onclick=()=>A3(id,true);
}
module.exports=function backpack(source){
  const edit=(s,a,b)=>{if(s.split(a).length!==2)throw Error("Handset backpack anchor: "+a);return s.replace(a,()=>b);};
  source=edit(source,'function A3(a){LG(a,{onBack:()=>void tc(a),backLabel:d("Volver a Prontera")})}',
     'const roMobileBagCSS='+JSON.stringify(css)+';\n'+roMobileBagStyle+'\n'+roMobileBagLabel+'\n'+roPhoneLobbyBag+'\nfunction A3(a,roBackpack=false){LG(a,{onBack:()=>void tc(a),backLabel:d("Volver a Prontera"),roBackpack})}');
  source=edit(source,'document.getElementById("lobby-char").onclick=()=>A3(a),Ah(a)&&j3(e,null)',
       'document.getElementById("lobby-char").onclick=()=>A3(a),roPhoneLobbyBag(a),Ah(a)&&j3(e,null)');
  const from=source.indexOf("function roCharPhonePanel("),to=source.indexOf("const roCharHandset=",from);
  if(from<0||to<0)throw Error("No handset character panel");
  let body=source.slice(from,to);
  body=edit(body,'roCharMount();Se("cp-back")','roCharMount();const roBagMode=e.roBackpack===true;Se("charpanel").classList.toggle("ro-cp-mode-bag",roBagMode);Se("cp-back")');
  body=edit(body,'Se("cp-title").textContent=`${t.name} · ${Ju(t)}`','Se("cp-title").textContent=roBagMode?roMobileBagLabel():`${t.name} · ${Ju(t)}`');
  body=edit(body,'sk("equip"),Ja(),U3(),gt("charpanel")','sk(roBagMode?"inv":"equip"),Ja(),U3(),gt("charpanel")');
  source=source.slice(0,from)+body+source.slice(to);
  source=edit(source,'  cp.classList.add("ro-char-sheet");','  cp.classList.add("ro-char-sheet","ro-cp-bag-nav");roMobileBagStyle();');
  const tools=source.indexOf('  const tools=node("div","ro-cp-tools");');
  if(tools<0)throw Error("Old backpack controls not found");
  const tail=source.indexOf('equip.append(sec,basic,tools);',tools);
  if(tail<0)throw Error("Old backpack append not found");
  source=source.slice(0,tools)+'  equip.append(sec,basic);'+source.slice(tail+'equip.append(sec,basic,tools);'.length);
  const controls=source.indexOf('  for(const btn of cp.querySelectorAll(".ro-cp-secondary-return"))');
  const captions=source.indexOf('  const captions={equip:',controls);
  if(controls<0||captions<0)throw Error("Old backpack event binding not found");
  source=source.slice(0,controls)+source.slice(captions);
  source=edit(source,'  const captions={equip:d("Equipo"),','  const captions={inv:roMobileBagLabel(),cards:d("Cartas"),equip:d("Equipo"),');
  source=edit(source,'  const done=node("button","ro-btn small","cp-ro-stat-preview-done");\n  done.type="button";done.onclick=roCharHideStatPreview;\n  top.append(title,done);',
       '  const hint=node("span","ro-cp-preview-hint","cp-ro-stat-preview-hint");\n  top.append(title);');
  source=edit(source,'body.append(changes,battleTitle,battle);pop.append(top,body);cp.append(pop);',
       'body.append(changes,battleTitle,battle);pop.append(top,body,hint);cp.append(pop);');
  source=edit(source,'Se("cp-ro-stat-preview-done").textContent=S("Listo","Done","完成","Pronto","完了");',
       'Se("cp-ro-stat-preview-hint").textContent=S("Toca fuera para cerrar","Tap outside to close","點擊空白處關閉","Toque fora para fechar","外側をタップして閉じる");');
  return source;
};
