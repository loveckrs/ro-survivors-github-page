const roNormalVerifierKey=location.hostname==="127.0.0.1"?(new URLSearchParams(location.search).get("normalVerifier")??""):"";
const roNormalOptIn=location.port==="8081"&&["localhost","127.0.0.1"].includes(location.hostname)&&new URLSearchParams(location.search).get("normalProof")==="1";
const roNormalStage="prontera";
async function roNormalOrder(a,t,key){
  await nT();
  const order=await et("POST","normal-proof/start",{key,diff:Sn(t,true)});
  if(order.stage!==roNormalStage||order.char?.id!==a.id||!Number.isInteger(order.seed)||!order.dropSeed||!order.cap)throw Error("normal proof start");
  return order;
}
const roNormalTrace=game=>({ticks:game.ticks,moves:game.roArena.moves,checks:game.checks,actions:game.roArena.actions});
async function roNormalProofUpload(run){
  if(!run.normalProof)return;
  if(run.normalProof.invalid)throw Error("invalid normal proof");
  // Upload once. Later polls do not resend the input trace; accepted proofs
  // survive timeouts or server restarts in the MariaDB queue.
  const proof=run.normalProof,session=se;
  for(let n=0;n<60&&se===session;n++){
    const reply=await et("POST","normal-proof/finish",{key:run.key,...!proof.uploaded?{replay:proof.trace}:{}});
    proof.uploaded=true;
    if(reply.state==="verified")return;
    if(reply.state==="failed"||reply.state==="rejected")throw new Rt(409,{error:"verificationRejected"});
    await new Promise(resolve=>setTimeout(resolve,2000));
  }
  throw new Rt(429,{error:"verificationBusy"});
}
async function roNormalReplayReport(key,result){
  if(!/^[0-9a-f]{48}$/.test(key))return;
  await fetch("/_normal_replay/"+key,{method:"POST",headers:{"content-type":"application/json"},body:JSON.stringify(result),credentials:"omit"});
}
async function roNormalVerify(key){
  if(!/^[0-9a-f]{48}$/.test(key))return;
  try{
    const response=await fetch("/_normal_replay/"+key,{cache:"no-store",credentials:"omit"});
    if(!response.ok)throw Error("normal replay payload "+response.status);
    const spec=await response.json(),trace=spec.replay;
    if(spec.stage!==roNormalStage||!Number.isSafeInteger(trace.ticks)||trace.ticks<1||trace.checks.length!==Math.floor(trace.ticks/30))throw Error("normal proof shape");
    Gt.hide();er=true;H.hush=true;
    await Zi(spec.char,void 0,spec.diff,spec.stage,null,1,{arena:spec});
    const game=W;
    if(!game?.roArena||game.stageId!==spec.stage||game.dropSeed!==spec.dropSeed)throw Error("normal initialization");
    await game.world3d.whenReady();Es.ticker.stop();
    game.replayMoves=roArenaMoveReader(trace.moves);
    const moves=game.replayMoves;
    let ai=0;
    while(game.ticks<=trace.ticks){
      while(ai<trace.actions.length&&trace.actions[ai][0]===game.ticks){
        const [,kind,index]=trace.actions[ai++];
        hm(game.runCtx);
        if(!roArenaApply(game,kind,index))throw Error("normal action "+kind+" at "+game.ticks);
      }
      if(game.ticks===trace.ticks||game.state==="over")break;
      const old=game.ticks;
      game.tick(Is.STEP);
      if(game.ticks===old)throw Error("normal stalled at "+old);
      if(game.ticks%300===0)await new Promise(resolve=>setTimeout(resolve,0));
    }
    if(ai!==trace.actions.length||game.moveTicks*2!==moves.length)throw Error("normal unused input");
    await roNormalReplayReport(key,{ticks:game.ticks,checks:game.checks,won:game.roArena.won,ended:game.state==="over",kills:Object.fromEntries(game.killsBy),
      secs:game.time,disc:game.lootDisc(),dr:game.dropsOut(),sk:C3(game),baseExp:game.charExp.base,jobExp:game.charExp.job,level:game.level,totalKills:game.kills,mvps:game.mvpsKilled});
  }catch(error){await roNormalReplayReport(key,{error:String(error).slice(0,140)});}
}
