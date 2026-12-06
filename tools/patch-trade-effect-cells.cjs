const fs=require("node:fs");
const [main,css,worker]=process.argv.slice(2);
if(!worker)throw Error("usage: node patch-trade-effect-cells.cjs <main JS> <main CSS> <sw.js>");
let js=fs.readFileSync(main,"utf8"),style=fs.readFileSync(css,"utf8"),sw=fs.readFileSync(worker,"utf8");
const edits=[
  [
    "function roTradeQuickOpen(trade,tile,title,markup,action,run){",
    "function roTradeBoxGearStats(content){\n  const stats=content.querySelector(\".ro-bag-detail-stats\");\n  if(!stats)return null;\n  const list=stats.querySelector(\".bon-list\")??document.createElement(\"ul\");\n  if(!list.isConnected&&!stats.contains(list)){list.className=\"bon-list\";stats.append(list);}\n  const base=stats.querySelector(\".base-stats\");\n  if(base){\n    const rows=base.textContent.split(\" · \").filter(Boolean).map(text=>{\n      const li=document.createElement(\"li\");li.className=\"ro-trade-base-effect\";li.textContent=text;return li;\n    });\n    list.prepend(...rows);base.remove();\n  }\n  for(const li of [...list.querySelectorAll(\".bon-card:not(.bon-jewel)\")]){\n    const effects=li.textContent.trim().split(\" · \").filter(Boolean);\n    if(effects.length<2)continue;\n    const icon=li.querySelector(\"img\");\n    const rows=effects.map(text=>{\n      const row=li.cloneNode(false);\n      if(icon)row.append(icon.cloneNode(true));\n      row.append(text);return row;\n    });\n    li.replaceWith(...rows);\n  }\n  return list;\n}\nfunction roTradeFitEffectRows(list){\n  if(!list)return;\n  const width=(list.clientWidth-4)/2;\n  const measure=document.createElement(\"canvas\").getContext(\"2d\");\n  for(const cell of list.children){\n    const icon=cell.querySelector(\"img\");\n    const font=getComputedStyle(cell);\n    if(measure)measure.font=font.fontWeight+\" \"+font.fontSize+\" \"+font.fontFamily;\n    const space=(measure?.measureText(cell.textContent.trim()).width??cell.textContent.length*8)+(icon?16:0)+10;\n    cell.classList.toggle(\"ro-trade-wide-effect\",space>width);\n  }\n}\nfunction roTradeQuickOpen(trade,tile,title,markup,action,run){"
  ],
  [
    "icon.append(artwork,...badges.childNodes);badges.remove();",
    "icon.append(artwork,...[...badges.childNodes].filter(badge=>!badge.classList?.contains(\"ro-eq-slot-cards\")));badges.remove();"
  ],
  [
    "  foot.className=\"ro-trade-quick-actions\";",
    "  const effects=fullGear?roTradeBoxGearStats(content):null;\n  foot.className=\"ro-trade-quick-actions\";"
  ],
  [
    "    const maxHeight=Math.max(1,Math.min(344,h-2*pad));",
    "    const maxHeight=Math.max(1,Math.min(fullGear?294:344,h-2*pad));"
  ],
  [
    "    if(fullGear)dialog.style.height=maxHeight+\"px\";",
    "    if(fullGear){dialog.style.height=maxHeight+\"px\";roTradeFitEffectRows(effects);}"
  ]
];
for(const [from,to] of edits){
 if(js.split(from).length!==2)throw Error("Unexpected trade effect anchor: "+from);
 js=js.replace(from,()=>to);
}
for(const [from,to] of [["Math.min(fullGear?294:344,h-2*pad)","Math.min(fullGear?324:344,h-2*pad)"],["  const effects=fullGear?roTradeBoxGearStats(content):null;","  if(fullGear){\n    const free=content.querySelector(\".ro-trade-free-detail\");\n    const copy=content.querySelector(\".ro-bag-detail-copy\");\n    if(free&&copy)copy.append(free);\n  }\n  const effects=fullGear?roTradeBoxGearStats(content):null;"],["cell.classList.toggle(\"ro-trade-wide-effect\",space>width);","cell.classList.toggle(\"ro-trade-wide-effect\",space>width-5);"]]){if(js.split(from).length!==2)throw Error(from);js=js.replace(from,()=>to);}
style+="\n/* The full trade gear view uses two individually framed effect cells per row. */\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-stats .bon-list{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:3px 4px;padding:0;margin:1px 0 0}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-stats .bon-list>li{box-sizing:border-box;min-width:0;margin:0;padding:1px 3px;border:1px solid var(--ro-line);border-radius:4px;background:#f7faff;color:var(--ro-blue-3);overflow-wrap:anywhere}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-stats .bon-list>li::before{content:none}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-stats .bon-list>li.ro-trade-wide-effect{grid-column:1 / -1}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-stats .bon-list>li.ro-trade-base-effect{font-weight:800}\n";
style+="\n/* Use both visual columns under the name so paired effects have room. */\ndialog#ro-trade-full-quick.ro-trade-quick .ro-gear-quick-visual{grid-row:1}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-content{grid-column:1 / -1}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-stats .bon-list{row-gap:2px}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-stats .bon-list>li{padding-block:0}\n";
style+="\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-stats .bon-list{grid-auto-flow:row dense;row-gap:1px}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-content .ro-bag-detail-sockets{display:flex;flex-direction:row;align-items:center;flex-wrap:wrap;gap:2px 6px}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-sockets>.ro-bag-detail-subtitle{margin:0}\n";
const cache=sw.match(/const PRECACHE = JSON\.parse\(atob\('([^']+)'\)\);/);
const entries=JSON.parse(Buffer.from(cache[1],"base64").toString("utf8"));
for (const [name,data] of [["build/main-B5fPZH1M.js",js],["build/main-hOcO6pzu.css",style]]) {
 const entry=entries.find(x=>x[0]===name);
 if(!entry)throw Error("Missing precache "+name);
 entry[1]=Buffer.byteLength(data);
}
sw=sw.replace(/(const SHELL = '[^']+)';/,"$1-trade-effect-cells';").replace(cache[1],Buffer.from(JSON.stringify(entries)).toString("base64"));
for(const [file,data] of [[main,js],[css,style],[worker,sw]])fs.writeFileSync(file,data);
