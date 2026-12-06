const fs=require("node:fs");
const [main,css,worker]=process.argv.slice(2);
if(!worker)throw Error("usage: node patch-trade-name-sockets.cjs <main JS> <main CSS> <sw.js>");
let js=fs.readFileSync(main,"utf8"),style=fs.readFileSync(css,"utf8"),sw=fs.readFileSync(worker,"utf8");
const edits=[
  [
    "  const sockets=gear.cards.length?`<div class=\"card-slots\">${gear.cards.map(id=>id?`<div class=\"card-slot filled\" title=\"${Tc(jt(id))}\"><img src=\"${Ca(id)}\" alt=\"\"></div>`:`<div class=\"card-slot\" title=\"${d(\"Hueco libre\")}\">◇</div>`).join(\"\")}</div>`:\"\";",
    "  const slots=gear.cards.length?`<span class=\"ro-trade-name-slots\" aria-label=\"${S(\"Ranuras\",\"Slots\",\"卡片插槽\",\"Encaixes\",\"カードスロット\")}: ${gear.cards.length}\"><span aria-hidden=\"true\">${\"◇\".repeat(gear.cards.length)}</span></span>`:\"\";"
  ],
  [
    "${Tc(ea(gear))}</b><span class=\"gs\">",
    "${Tc(ea(gear))}</b>${slots}<span class=\"gs\">"
  ],
  [
    "${Am(gear)}${sockets}",
    "${Am(gear)}"
  ],
  [
    "  for(const li of [...list.querySelectorAll(\".bon-card:not(.bon-jewel)\")]){\n    const effects=li.textContent.trim().split(\" · \").filter(Boolean);\n    if(effects.length<2)continue;\n    const icon=li.querySelector(\"img\");\n    const rows=effects.map(text=>{\n      const row=li.cloneNode(false);\n      if(icon)row.append(icon.cloneNode(true));\n      row.append(text);return row;\n    });\n    li.replaceWith(...rows);\n  }",
    ""
  ],
  [
    "cell.classList.toggle(\"ro-trade-wide-effect\",space>width-5);",
    "cell.classList.toggle(\"ro-trade-wide-effect\",cell.matches(\".bon-card:not(.bon-jewel)\")||space>width-5);"
  ]
];
for(const [from,to] of edits){
 if(js.split(from).length!==2)throw Error("Unexpected trade socket anchor: "+from);
 js=js.replace(from,()=>to);
}
style+="\n/* Trade detail shows socket capacity by the name; installed cards keep their original effect line. */\ndialog#ro-trade-full-quick.ro-trade-quick .ro-trade-name-slots{display:inline-block;flex:none;color:var(--ro-blue-3);font-size:11px;line-height:1.28;font-weight:800;white-space:nowrap;letter-spacing:1px}\ndialog#ro-trade-full-quick.ro-trade-quick .ro-bag-detail-stats .bon-list>li.bon-card:not(.bon-jewel){grid-column:1 / -1;border:0;background:none;padding:0 3px;color:#79439b;gap:4px;align-items:center}\n";
const cache=sw.match(/const PRECACHE = JSON\.parse\(atob\('([^']+)'\)\);/);
const entries=JSON.parse(Buffer.from(cache[1],"base64").toString("utf8"));
for (const [name,data] of [["build/main-B5fPZH1M.js",js],["build/main-hOcO6pzu.css",style]]) {
 const entry=entries.find(x=>x[0]===name);
 if(!entry)throw Error("Missing precache "+name);
 entry[1]=Buffer.byteLength(data);
}
sw=sw.replace(/(const SHELL = '[^']+)';/,"$1-trade-name-sockets';").replace(cache[1],Buffer.from(JSON.stringify(entries)).toString("base64"));
for(const [file,data] of [[main,js],[css,style],[worker,sw]])fs.writeFileSync(file,data);
