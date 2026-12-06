const fs=require("node:fs");
const [main,css,worker]=process.argv.slice(2);
if(!worker)throw Error("usage: node patch-phone-trade-window.cjs <main JS> <main CSS> <sw.js>");
let js=fs.readFileSync(main,"utf8"),style=fs.readFileSync(css,"utf8"),sw=fs.readFileSync(worker,"utf8");
const edits=[
  [
    "class aU{constructor(e,t,s,n)",
    "\nfunction roTradePhoneSetup(name){\n  const root=Et(\"trade\");\n  if(!roCharHandset)return false;\n  root.classList.add(\"ro-trade-phone\");\n  const leftTitle=Et(\"tr-my-state\").parentElement;\n  let mine=Et(\"tr-ro-my-title\");\n  if(!mine){mine=document.createElement(\"span\");mine.id=\"tr-ro-my-title\";leftTitle.firstChild.replaceWith(mine)}\n  mine.textContent=S(\"Tus objetos\",\"Your items\",\"你的物品\",\"Seus itens\",\"あなたのアイテム\");\n  Et(\"tr-their-title\").textContent=S(\"Objetos de {name}\",\"{name}'s items\",\"{name} 的物品\",\"Itens de {name}\",\"{name} のアイテム\").replace(\"{name}\",()=>name);\n  const input=Et(\"tr-kafra\"),label=input.parentElement;\n  let caption=Et(\"tr-ro-kafra-label\");\n  if(!caption){caption=document.createElement(\"span\");caption.id=\"tr-ro-kafra-label\";label.firstChild.replaceWith(caption)}\n  caption.textContent=d(\"Puntos Kafra\");\n  let logTitle=Et(\"tr-ro-log-title\");\n  if(!logTitle){logTitle=document.createElement(\"div\");logTitle.id=\"tr-ro-log-title\";logTitle.className=\"box-title\";Et(\"tr-log\").before(logTitle)}\n  logTitle.textContent=S(\"Chat del comercio\",\"Trade chat\",\"交易留言\",\"Chat da troca\",\"取引チャット\");\n  input.type=\"text\";\n  return true;\n}\nconst roTradePhoneDigits=value=>Number(value).toLocaleString(\"en-US\",{maximumFractionDigits:0});\nfunction roTradePhoneFill(id,count){\n  const grid=Et(id);\n  for(const tile of grid.querySelectorAll(\"[data-card]\"))tile.dataset.roTradeTone=roEquipCardTone(Number(tile.dataset.card));\n  for(let n=grid.childElementCount;n<count;n++){\n    const tile=document.createElement(\"span\");\n    tile.className=\"ro-trade-slot-empty\";tile.setAttribute(\"aria-hidden\",\"true\");grid.append(tile);\n  }\n}\nclass aU{constructor(e,t,s,n)"
  ],
  [
    "Et(\"tr-their-title\").textContent=d(\"{name} ofrece\",{name:e}),Et(\"tr-log\").innerHTML=\"\"",
    "Et(\"tr-their-title\").textContent=d(\"{name} ofrece\",{name:e}),this.roPhone=roTradePhoneSetup(e),Et(\"tr-log\").innerHTML=\"\""
  ],
  [
    "i.value=\"0\",i.onchange=()=>{const r=Math.max(0,Math.min(this.ledger.account().kafra,Math.floor(Number(i.value)||0)));i.value=String(r),r!==this.mine.kafra&&this.change(()=>this.mine.kafra=r)},",
    "i.value=\"0\",i.onfocus=this.roPhone?()=>{i.value=String(this.mine.kafra)}:null,i.onblur=this.roPhone?()=>{i.value=roTradePhoneDigits(this.mine.kafra)}:null,i.onchange=()=>{const v=this.roPhone?i.value.replace(/,/g,\"\"):i.value,r=Math.max(0,Math.min(this.ledger.account().kafra,Math.floor(Number(v)||0)));i.value=this.roPhone?roTradePhoneDigits(r):String(r),r!==this.mine.kafra&&this.change(()=>this.mine.kafra=r)},"
  ],
  [
    ".join(\"\")||`<div class=\"empty-note\">${d(\"Nada todavía.\")}</div>`;Et(\"tr-mine-items\")",
    ".join(\"\")|| (this.roPhone?\"\":`<div class=\"empty-note\">${d(\"Nada todavía.\")}</div>`);Et(\"tr-mine-items\")"
  ],
  [
    "Et(\"tr-mine-items\").innerHTML=l(this.mine,!0),Et(\"tr-theirs-items\").innerHTML=l(this.theirs,!1),Et(\"tr-their-kafra\").innerHTML=",
    "Et(\"tr-mine-items\").innerHTML=l(this.mine,!0),Et(\"tr-theirs-items\").innerHTML=l(this.theirs,!1),this.roPhone&&(roTradePhoneFill(\"tr-mine-items\",6),roTradePhoneFill(\"tr-theirs-items\",6)),Et(\"tr-their-kafra\").innerHTML=this.roPhone?`<span>${d(\"Puntos Kafra\")}</span><b>${roTradePhoneDigits(this.theirs.kafra)}</b>`:"
  ],
  [
    "u.disabled=s,u.max=String(e.kafra),Et(\"tr-kafra-have\").textContent=`/ ${Zl(e.kafra)}`;",
    "u.disabled=s,u.max=String(e.kafra),Et(\"tr-kafra-have\").textContent=this.roPhone?S(\"Disponible {n}\",\"Available {n}\",\"可用 {n}\",\"Disponível {n}\",\"利用可能 {n}\").replace(\"{n}\",roTradePhoneDigits(e.kafra)):`/ ${Zl(e.kafra)}`;if(this.roPhone){const hide=Cs?.rules?.balanceEnabled===false;Et(\"tr-my-value\").hidden=hide;Et(\"tr-their-value\").hidden=hide;}"
  ],
  [
    "[\"cards\",d(\"Cartas\"),y.length]",
    "[\"cards\",this.roPhone?S(\"Cartas\",\"Cards\",\"卡冊\",\"Cartas\",\"カード\"):d(\"Cartas\"),y.length]"
  ],
  [
    ">${C} <small>${L}</small></button>`).join(\"\"),Et(\"tr-filters\")",
    ">${C}${this.roPhone?\"\":` <small>${L}</small>`}</button>`).join(\"\"),Et(\"tr-filters\")"
  ],
  [
    "Et(\"tr-inv\").innerHTML=v.join(\"\")||`<div class=\"empty-note\">",
    "Et(\"tr-inv\").innerHTML=this.roPhone?v.join(\"\"):v.join(\"\")||`<div class=\"empty-note\">"
  ],
  [
    "</div>`,Et(\"tr-lock\").disabled=s||this.them.lock&&!c",
    "</div>`,this.roPhone&&roTradePhoneFill(\"tr-inv\",14),Et(\"tr-lock\").disabled=s||this.them.lock&&!c"
  ]
];
for(const [from,to] of edits){
 if(js.split(from).length!==2)throw Error("Unexpected phone trade anchor: "+from);
 js=js.replace(from,()=>to);
}
style+="\n/* Phone trade: presentation only. Offers, lock, confirmation and chat use the original handlers. */\n#trade.ro-trade-phone .trade-window{zoom:1;box-sizing:border-box;width:min(470px,calc(100vw - max(8px,env(safe-area-inset-left,0px)) - max(8px,env(safe-area-inset-right,0px))));max-height:calc(100dvh - max(8px,env(safe-area-inset-top,0px)) - max(8px,env(safe-area-inset-bottom,0px)));border-radius:15px}\n#trade.ro-trade-phone #tr-title{flex:none;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}\n#trade.ro-trade-phone .panel-body{min-height:0;padding:7px;scrollbar-gutter:auto;overscroll-behavior:contain}\n#trade.ro-trade-phone .tr-sides{gap:6px}\n#trade.ro-trade-phone .tr-side{padding:6px;background:var(--ro-panel);border-radius:10px}\n#trade.ro-trade-phone .tr-side .box-title{min-height:18px;font-weight:900}\n#trade.ro-trade-phone .tr-side .box-title>:first-child{min-width:0;overflow:hidden;text-overflow:ellipsis}\n#trade.ro-trade-phone .tr-side .box-title>:last-child{margin-left:auto;flex:none;font-size:var(--fs-xs)}\n#trade.ro-trade-phone :is(.tr-items,.tr-inv){display:grid;gap:4px;min-width:0;min-height:0;align-content:start;overflow:auto;overscroll-behavior:contain;scrollbar-width:none}\n#trade.ro-trade-phone .tr-items{--ro-tr-row:clamp(28px,9.15vw,44px);grid-template-columns:repeat(3,minmax(0,1fr));grid-auto-rows:var(--ro-tr-row);height:calc(2 * var(--ro-tr-row) + 4px);justify-items:stretch}\n#trade.ro-trade-phone .tr-inv{--ro-tr-row:clamp(29px,10vw,45px);grid-template-columns:repeat(7,minmax(0,1fr));grid-auto-rows:var(--ro-tr-row);max-height:calc(2 * var(--ro-tr-row) + 4px);height:calc(2 * var(--ro-tr-row) + 4px)}\n#trade.ro-trade-phone :is(.item-cell,.ro-trade-slot-empty){box-sizing:border-box;width:100%;min-width:0;height:100%;border-radius:7px}\n#trade.ro-trade-phone .item-cell img{width:min(24px,85%);height:min(24px,85%);object-fit:contain}\n#trade.ro-trade-phone .ro-trade-slot-empty{background:var(--ro-panel-2);border:1px solid var(--ro-line)}\n#trade.ro-trade-phone [data-ro-trade-tone]:not([data-ro-trade-tone=t1]){background:color-mix(in srgb,var(--ro-tr-card-tone) 14%,white);border-color:var(--ro-tr-card-tone);border-width:2px}\n#trade.ro-trade-phone [data-ro-trade-tone=t2]{--ro-tr-card-tone:#3cc25c}\n#trade.ro-trade-phone [data-ro-trade-tone=t3]{--ro-tr-card-tone:#4a82e6}\n#trade.ro-trade-phone [data-ro-trade-tone=mini]{--ro-tr-card-tone:#a050e0}\n#trade.ro-trade-phone [data-ro-trade-tone=mvp]{--ro-tr-card-tone:#ce971e}\n#trade.ro-trade-phone .tr-kafra{display:grid;grid-template-columns:minmax(0,1fr);gap:2px;margin-top:6px;white-space:normal;font-variant-numeric:tabular-nums}\n#trade.ro-trade-phone .tr-kafra>span:first-child{font-weight:800;color:var(--ro-blue-3)}\n#trade.ro-trade-phone #tr-kafra,#trade.ro-trade-phone #tr-their-kafra>b{box-sizing:border-box;width:100%;min-width:0;min-height:25px;padding:3px 5px;text-align:right;border-radius:6px;font-size:clamp(12px,3.4vw,15px);font-weight:900}\n#trade.ro-trade-phone #tr-kafra{background:#e9f1ff}\n#trade.ro-trade-phone #tr-their-kafra>b{background:var(--ro-panel-2);overflow-wrap:anywhere;border:1px solid var(--ro-line)}\n#trade.ro-trade-phone #tr-kafra-have{min-width:0;overflow-wrap:anywhere;font-size:clamp(10px,2.95vw,12px)}\n#trade.ro-trade-phone .tr-value{overflow:visible;white-space:normal;overflow-wrap:anywhere}\n#trade.ro-trade-phone .tr-value[hidden]{display:none}\n#trade.ro-trade-phone .tr-note{min-height:0;margin:5px 1px;line-height:1.25}\n#trade.ro-trade-phone .tr-inv-box{padding:5px 6px;border-radius:10px}\n#trade.ro-trade-phone #tr-filters .inv-chip{min-height:23px;padding:1px 9px}\n#trade.ro-trade-phone .tr-chat{margin-top:6px}\n#trade.ro-trade-phone #tr-ro-log-title{margin:0 0 3px 2px}\n#trade.ro-trade-phone .tr-log{height:clamp(30px,7dvh,57px);background:var(--ro-panel-2)}\n#trade.ro-trade-phone #tr-input{height:29px}\n#trade.ro-trade-phone .btn-row.pad{flex:none;margin:0;padding:5px 8px;background:var(--ro-panel-2);border-top:1px solid var(--ro-line)}\n#trade.ro-trade-phone .btn-row.pad .ro-btn{min-height:31px}\n";
const precache=sw.match(/const PRECACHE = JSON\.parse\(atob\('([^']+)'\)\);/);
const entries=JSON.parse(Buffer.from(precache[1],"base64").toString("utf8"));
for (const [path,data] of [["build/main-B5fPZH1M.js",js],["build/main-hOcO6pzu.css",style]]) {
 const entry=entries.find(x=>x[0]===path);
 if(!entry)throw Error("Missing precache "+path);
 entry[1]=Buffer.byteLength(data);
}
sw=sw.replace(/(const SHELL = '[^']+)';/,"$1-phone-trade-window';").replace(precache[1],Buffer.from(JSON.stringify(entries)).toString("base64"));
for(const [file,data] of [[main,js],[css,style],[worker,sw]])fs.writeFileSync(file,data);
