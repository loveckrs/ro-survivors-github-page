const fs=require("node:fs");
const [main,css,worker]=process.argv.slice(2);
if(!worker)throw Error("usage: node patch-trade-compact-cards.cjs <main JS> <main CSS> <sw.js>");
let js=fs.readFileSync(main,"utf8"),style=fs.readFileSync(css,"utf8"),sw=fs.readFileSync(worker,"utf8");
const edits=[
  [
    "  if(cardBook)dialog.classList.add(\"ro-trade-card-book\");",
    "  if(cardBook)dialog.classList.add(\"ro-trade-card-book\");\n  const compactCard=cardBook||tile.hasAttribute(\"data-card\");\n  if(compactCard)dialog.classList.add(\"ro-trade-compact-card\");"
  ],
  [
    "  const close=fullGear||cardBook?null:command(d(\"Cerrar\"),false,()=>dismiss());",
    "  const close=fullGear||compactCard?null:command(d(\"Cerrar\"),false,()=>dismiss());"
  ],
  [
    "    const width=Math.min(fullGear?256:cardBook?250:tile.dataset.card?264:286,w-2*pad);\n    if(width<=0)return;\n    dialog.style.width=width+\"px\";",
    "    const room=w-2*pad;\n    if(room<=0)return;\n    dialog.style.width=compactCard?\"max-content\":Math.min(fullGear?256:286,room)+\"px\";\n    if(compactCard)dialog.style.maxWidth=Math.min(300,room)+\"px\";"
  ],
  [
    "    const r=tile.getBoundingClientRect(),height=dialog.getBoundingClientRect().height;\n    const clamp=",
    "    const r=tile.getBoundingClientRect(),box=dialog.getBoundingClientRect(),width=box.width,height=box.height;\n    const clamp="
  ]
];
for(const [from,to] of edits){
 if(js.split(from).length!==2)throw Error("Unexpected compact card anchor: "+from);
 js=js.replace(from,()=>to);
}
style+="\n/* Fit the card artwork and its longest effect; action buttons no longer reserve a right rail. */\ndialog.ro-trade-quick.ro-trade-compact-card[open]{grid-template-columns:minmax(0,1fr);grid-template-rows:minmax(0,auto) auto;gap:4px;padding:7px}\ndialog.ro-trade-quick.ro-trade-compact-card .ro-trade-quick-actions{flex-direction:row;justify-content:center}\ndialog.ro-trade-quick.ro-trade-compact-card .ro-trade-quick-actions .ro-btn{min-width:54px;min-height:26px}\ndialog.ro-trade-quick.ro-trade-compact-card .ro-bag-detail-copy,\ndialog.ro-trade-quick.ro-trade-compact-card .ro-card-quick-copy>:is(.ro-card-quick-name,.muted){contain:inline-size;overflow-wrap:anywhere}\ndialog.ro-trade-quick.ro-trade-compact-card .ro-bag-detail-content,\ndialog.ro-trade-quick.ro-trade-compact-card .ro-card-quick-effect{min-width:76px;overflow-wrap:anywhere}\n";
const cache=sw.match(/const PRECACHE = JSON\.parse\(atob\('([^']+)'\)\);/);
const entries=JSON.parse(Buffer.from(cache[1],"base64").toString("utf8"));
for(const [name,data] of [["build/main-B5fPZH1M.js",js],["build/main-hOcO6pzu.css",style]]) {
 const entry=entries.find(x=>x[0]===name);
 if(!entry)throw Error("Missing precache "+name);
 entry[1]=Buffer.byteLength(data);
}
sw=sw.replace(/(const SHELL = '[^']+)';/,"$1-trade-compact-cards';").replace(cache[1],Buffer.from(JSON.stringify(entries)).toString("base64"));
for(const [file,data] of [[main,js],[css,style],[worker,sw]])fs.writeFileSync(file,data);
