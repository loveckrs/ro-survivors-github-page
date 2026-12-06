const fs=require("node:fs");
const [main,css,worker]=process.argv.slice(2);
if(!worker)throw Error("usage: node patch-trade-preview-actions.cjs <main JS> <main CSS> <sw.js>");
let js=fs.readFileSync(main,"utf8"),style=fs.readFileSync(css,"utf8"),sw=fs.readFileSync(worker,"utf8");
const edits=[["const fullGear=!tile.hasAttribute(\"data-card\")&&!tile.hasAttribute(\"data-ore\");","const fullGear=!cardBook&&!tile.hasAttribute(\"data-card\")&&!tile.hasAttribute(\"data-ore\");"],["$.onclick=E($,d(\"Retirar\"),()=>this.change","$.onclick=E($,this.roPhone&&Be.lang===\"zh-TW\"?\"取回\":d(\"Retirar\"),()=>this.change"],
  [
    "function Am(a){var t;",
    "function Am(a,roTradeSocketLinks=false){var t;"
  ],
  [
    "e.push(`<li class=\"bon-card\" title=\"${o}\"><img src=\"${Ca(s)}\"",
    "e.push(`<li class=\"bon-card\"${roTradeSocketLinks?` data-ro-trade-card=\"${s}\"`:\"\"} title=\"${o}\"><img src=\"${Ca(s)}\""
  ],
  [
    "${Am(gear)}\n  </div></div><div class=\"ro-trade-gear-markup\"",
    "${Am(gear,true)}\n  </div></div><div class=\"ro-trade-gear-markup\""
  ],
  [
    "function roTradeQuickOpen(trade,tile,title,markup,action,run){",
    "function roTradeCardBookPeek(id,job){\n const card=Zt[id];\n if(!card)return \"\";\n return `<div class=\"ro-card-quick\"><div class=\"ro-card-quick-visual\"><img class=\"ro-card-quick-art\" src=\"${Ca(id)}\" alt=\"\"><span class=\"gs\">GS <b>${Wl(id,job)}</b></span></div><div class=\"ro-card-quick-copy\"><strong class=\"ro-card-quick-name\">${Tc(jt(id))}</strong><span class=\"muted\">${d(\"Se encaja en\")}: ${a$(card.compound)}</span><div class=\"ro-card-quick-effect\">${R7(card.bonuses)}</div></div></div>`;\n}\nfunction roTradeQuickOpen(trade,tile,title,markup,action,run,cardBook=false){"
  ],
  [
    "  if(fullGear)dialog.id=\"ro-trade-full-quick\";",
    "  if(fullGear)dialog.id=\"ro-trade-full-quick\";\n  if(cardBook)dialog.classList.add(\"ro-trade-card-book\");"
  ],
  [
    "  const active=new AbortController();\n  const dismiss=(restore=true)=>{",
    "  const active=new AbortController(),socketLayer={job:trade.job};\n  const dismiss=(restore=true)=>{"
  ],
  [
    "    trade.roTradeDismiss=null;active.abort();\n    tile.classList.remove(\"ro-trade-item-selected\");",
    "    trade.roTradeDismiss=null;active.abort();\n    socketLayer.roTradeDismiss?.(false);\n    tile.classList.remove(\"ro-trade-item-selected\");"
  ],
  [
    "  const close=command(d(\"Cerrar\"),false,()=>dismiss());\n  if(action)command(action,true,()=>{dismiss(false);run()});\n  dialog.append(content,foot);document.body.append(dialog);",
    "  const close=fullGear||cardBook?null:command(d(\"Cerrar\"),false,()=>dismiss());\n  const apply=action?command(action,true,()=>{dismiss(false);run()}):null;\n  content.tabIndex=-1;\n  for(const row of content.querySelectorAll(\"[data-ro-trade-card]\")){\n    const id=Number(row.dataset.roTradeCard),name=jt(id);\n    row.tabIndex=0;row.setAttribute(\"role\",\"button\");row.setAttribute(\"aria-label\",name+\": \"+row.textContent.trim());\n    row.onclick=()=>roTradeQuickOpen(socketLayer,row,name,roTradeCardBookPeek(id,trade.job),null,null,true);\n    row.onkeydown=event=>{if(event.key===\"Enter\"||event.key===\" \"){event.preventDefault();event.stopPropagation();row.click()}};\n  }\n  dialog.append(content);\n  if(foot.childElementCount)dialog.append(foot);\n  document.body.append(dialog);"
  ],
  [
    "    const width=Math.min(fullGear?296:tile.dataset.card?264:286,w-2*pad);",
    "    const width=Math.min(fullGear?256:cardBook?250:tile.dataset.card?264:286,w-2*pad);"
  ],
  [
    "window.addEventListener(\"keydown\",e=>{if(e.key===\"Escape\"){e.preventDefault();e.stopImmediatePropagation();dismiss()}},{capture:true,signal:active.signal});",
    "window.addEventListener(\"keydown\",e=>{if(e.key===\"Escape\"&&[...document.querySelectorAll(\"dialog.ro-trade-quick[open]\")].at(-1)===dialog){e.preventDefault();e.stopImmediatePropagation();dismiss()}},{capture:true,signal:active.signal});"
  ],
  [
    "  dialog.showModal();position();close.focus({preventScroll:true});",
    "  dialog.showModal();position();(close??apply??content).focus({preventScroll:true});"
  ]
];
for(const [from,to] of edits){
 if(js.split(from).length!==2)throw Error("Unexpected trade preview anchor: "+from);
 js=js.replace(from,()=>to);
}
style+="\n/* Trade gear has a full-width detail area and an optional centered footer. */\ndialog#ro-trade-full-quick.ro-trade-quick{grid-template-columns:minmax(0,1fr);grid-template-rows:minmax(0,1fr) auto}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-trade-quick-actions{display:flex;flex-direction:row;justify-content:center;padding:2px 6px 5px}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-trade-quick-actions .ro-btn{min-width:54px;min-height:26px;padding-inline:8px}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-stats .bon-list>li.bon-card:not(.bon-jewel){border:1px solid var(--ro-line);background:#f7faff}\ndialog#ro-trade-full-quick.ro-trade-quick [data-ro-trade-card]{cursor:pointer}\ndialog#ro-trade-full-quick.ro-trade-quick [data-ro-trade-card]:focus-visible{outline:2px solid var(--ro-blue-2);outline-offset:-2px}\ndialog.ro-trade-card-book.ro-trade-quick[open]{grid-template-columns:minmax(0,1fr)}\ndialog.ro-trade-card-book::backdrop{background:transparent}\ndialog.ro-trade-card-book .ro-card-quick{display:grid;grid-template-columns:47px minmax(0,1fr);gap:8px}\ndialog.ro-trade-card-book .ro-card-quick-visual{display:grid;justify-items:center;gap:3px;align-content:start}\ndialog.ro-trade-card-book .ro-card-quick-art{display:block;width:44px;height:58px;object-fit:contain;image-rendering:pixelated}\ndialog.ro-trade-card-book .ro-card-quick-name{display:block;color:#244c8e;font-size:13px;font-weight:900}\ndialog.ro-trade-card-book .ro-card-quick-copy{min-width:0;overflow-wrap:anywhere;font-size:11px;line-height:1.3}\ndialog.ro-trade-card-book .ro-card-quick-copy .muted{display:block;margin:2px 0}\ndialog.ro-trade-card-book .ro-card-quick-effect .bon-list{margin:3px 0 4px;padding-left:1.12em;font-size:12px;line-height:1.28}\n";
const cache=sw.match(/const PRECACHE = JSON\.parse\(atob\('([^']+)'\)\);/);
const entries=JSON.parse(Buffer.from(cache[1],"base64").toString("utf8"));
for(const [name,data] of [["build/main-B5fPZH1M.js",js],["build/main-hOcO6pzu.css",style]]) {
 const entry=entries.find(x=>x[0]===name);
 if(!entry)throw Error("Missing precache "+name);
 entry[1]=Buffer.byteLength(data);
}
sw=sw.replace(/(const SHELL = '[^']+)';/,"$1-trade-preview-actions';").replace(cache[1],Buffer.from(JSON.stringify(entries)).toString("base64"));
for(const [file,data] of [[main,js],[css,style],[worker,sw]])fs.writeFileSync(file,data);
