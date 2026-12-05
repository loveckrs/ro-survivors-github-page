const fs=require("node:fs"),path=require("node:path");
module.exports=function apply(source) {
  let js=source;
  function edit(old,next) {
    if(js.split(old).length!==2)throw Error("Unexpected normal proof anchor: "+old.slice(0,120));
    js=js.replace(old,()=>next);
  }
  edit("const roArenaID=",fs.readFileSync(path.join(__dirname,"normal-replay-client.js"),"utf8")+"\nconst roArenaID=");
  edit("||(rankVerifierKey||roArenaVerifierKey?-1:0);","||(rankVerifierKey||roArenaVerifierKey||roNormalVerifierKey?-1:0);");
  edit("roArenaVerifierKey?roArenaVerify(roArenaVerifierKey):rankVerifierKey?","roNormalVerifierKey?roNormalVerify(roNormalVerifierKey):roArenaVerifierKey?roArenaVerify(roArenaVerifierKey):rankVerifierKey?");
  edit("const b=p.sl;\n  if(!arenaSpec","const b=!!arenaSpec?.stage||p.sl;\n  if(!arenaSpec&&roNormalOptIn&&s===roNormalStage&&!e&&!n&&!i&&b&&Uc()){\n    try { arenaSpec=await roNormalOrder(a,t,Kt(se.id).runKey);a=arenaSpec.char;t=arenaSpec.diff; }\n    catch(error){ve(\"loading\");qe(\"重播驗證\",\"<p>目前無法啟動一般副本重播驗證。</p>\",[{label:d(\"Vale\"),primary:!0}]);return void os(a.id)}\n  }\n  if(!arenaSpec");
  edit("W.dropCap=b?p.cap??null:null,W.dropSeed=W.dropCap&&p.seed?p.seed:null","W.dropCap=arenaSpec?.stage?arenaSpec.cap:b?p.cap??null:null,W.dropSeed=arenaSpec?.stage?arenaSpec.dropSeed:W.dropCap&&p.seed?p.seed:null");
  edit("s=Rw(Ht,{time:W.time","s=W.roArena?.spec.stage===roNormalStage?null:Rw(Ht,{time:W.time");
  edit("const b=ID();n&&b&&(n.pt=b)}","if(n&&W.roArena?.spec.stage===roNormalStage)n.normalProof={trace:roNormalTrace(W),invalid:W.roArena.invalid};const b=ID();n&&b&&(n.pt=b)}");
  edit('try{await Ys();const s=await et("POST","op",{op:"loot",key:a.key,','try{await Ys();await roNormalProofUpload(a);const s=await et("POST","op",{op:"loot",key:a.key,');
  return js;
};
if(require.main===module){
  const file=process.argv[2];
  if(!file)throw Error("Pass a disposable bundle path. This tool does not modify the SW.");
  fs.writeFileSync(file,module.exports(fs.readFileSync(file,"utf8")));
}
