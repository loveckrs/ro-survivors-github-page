const fs=require("node:fs");
const [file,worker]=process.argv.slice(2);
if(!worker)throw Error("usage: node patch-stat-close-alignment.cjs <main JS> <sw.js>");
let text=fs.readFileSync(file,"utf8"),sw=fs.readFileSync(worker,"utf8");
const edits=[
  [
    "  const hidden=e=>e.classList.contains(\"hidden\");\n  let returnFocus=null;",
    "  const hidden=e=>e.classList.contains(\"hidden\");\n  const statsShade=Se(\"cp-ro-stats-shade\"),statsDialog=statsShade.querySelector(\".ro-cp-sub\"),statsClose=Se(\"cp-ro-stats-close\"),roleClose=Se(\"cp-ro-close\");\n  const alignStatsClose=()=>{\n    if(hidden(statsShade)||hidden(cp))return;\n    statsDialog.style.removeProperty(\"transform\");\n    statsClose.style.removeProperty(\"transform\");\n    const target=roleClose.getBoundingClientRect(),button=statsClose.getBoundingClientRect(),box=statsDialog.getBoundingClientRect(),room=statsShade.getBoundingClientRect();\n    if(!box.width||!target.width)return;\n    const x=target.left-button.left,y=target.top-button.top;\n    const shiftX=Math.min(Math.max(0,target.right+2-box.right),Math.max(0,room.right-box.right));\n    statsDialog.style.transform=\"translate(\"+shiftX+\"px,\"+y+\"px)\";\n    statsClose.style.transform=\"translateX(\"+(x-shiftX)+\"px)\";\n  };\n  if(!cp.roStatsAlignment){\n    const observer=new ResizeObserver(alignStatsClose);\n    for(const el of [win,statsShade,roleClose])observer.observe(el);\n    win.addEventListener(\"animationend\",alignStatsClose);\n    cp.roStatsAlignment=observer;\n  }\n  let returnFocus=null;"
  ],
  [
    "    shade.classList.remove(\"hidden\");\n    if(key===\"equip\")",
    "    shade.classList.remove(\"hidden\");\n    if(key===\"stats\")alignStatsClose();\n    if(key===\"equip\")"
  ]
];
for(const [from,to] of edits){
  if(text.split(from).length!==2)throw Error("Unexpected RO stats alignment patch anchor: "+from);
  text=text.replace(from,()=>to);
}
const precache=sw.match(/const PRECACHE = JSON\.parse\(atob\('([^']+)'\)\);/);
const entries=JSON.parse(Buffer.from(precache[1],"base64").toString("utf8"));
const row=entries.find(x=>x[0]==="build/main-B5fPZH1M.js");
if(!row)throw Error("Missing main JS precache entry");
row[1]=Buffer.byteLength(text);
sw=sw.replace(/(const SHELL = '[^']+)';/,"$1-stat-close-aligned';")
  .replace(precache[1],Buffer.from(JSON.stringify(entries)).toString("base64"));
fs.writeFileSync(file,text);
fs.writeFileSync(worker,sw);
