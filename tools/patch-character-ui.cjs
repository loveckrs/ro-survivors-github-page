// Regenerate the playable client and invalidate its service worker shell cache.
const fs=require("node:fs"),path=require("node:path");
const root=path.resolve(__dirname,"../ro-survivors-frontend-2026-12-02");
const main=path.join(root,"build/main-B5fPZH1M.js"),sw=path.join(root,"sw.js");
function apply(s) {
  const {originalController,restrictToPhone}=require("./character-ui-phone.cjs");
  const desktop=originalController(s);
  for(const name of ["pets","shell","tabs"])s=require("./character-ui-"+name+".cjs")(s);
  s=require("./character-ui-fit.cjs")(restrictToPhone(s,desktop));
  s=require("./character-ui-appearance-fit.cjs")(s);
  s=require("./character-ui-stat-pop.cjs")(s);
  s=require("./character-ui-stat-room.cjs")(s);
  s=require("./character-ui-backpack.cjs")(s);
  s=require("./character-ui-polish.cjs")(s);
  s=require("./character-ui-bag-sheet.cjs")(s);
  return require("./character-ui-bag-equip.cjs")(s);
}
module.exports=apply;
if(require.main===module){
  const next=apply(fs.readFileSync(main,"utf8"));
  const source=fs.readFileSync(sw,"utf8");
  const list=source.match(/const PRECACHE = JSON.parse\(atob\('([^']+)'\)\);/);
  if(!list||!source.includes("-drop-preview02';"))throw Error("Unexpected service worker layout");
  const entries=JSON.parse(Buffer.from(list[1],"base64").toString("utf8"));
  const asset=entries.find(e=>e[0]==="build/main-B5fPZH1M.js");
  if(!asset)throw Error("Missing character bundle");
  asset[1]=Buffer.byteLength(next);
  fs.writeFileSync(main,next);
  fs.writeFileSync(sw,source.replace(list[1],Buffer.from(JSON.stringify(entries)).toString("base64"))
    .replace("-drop-preview02';","-drop-preview02-char-ui11-fixed-equip-details';"));
}
