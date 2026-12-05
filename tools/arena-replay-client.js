// Embedded in the shipped bundle by tools/patch-arena-replay.cjs.
// This records original game inputs, not battle outcomes.
const roArenaVerifierKey=location.hostname==="127.0.0.1"?(new URLSearchParams(location.search).get("arenaVerifier")??""):"";
const roArenaID="mvp_arena";
function roServerLootJewels(jewels){
  return Object.entries(jewels??{}).map(([key,count])=>{
    const j=na(key);
    return j?`<img class="q${j.quality}" src="${pu(j.color)}" title="${Yt(Yn(j))}">`.repeat(Math.max(0,Math.min(64,Number(count)||0))):"";
  }).join("");
}
const roArenaPerks=spec=>{
  const ach=spec.ach??{};
  return Object.fromEntries(Bi.map(p=>[p.id,Array.isArray(ach.perksOff)&&ach.perksOff.includes(p.id)?
    0:Math.max(0,Math.min(p.cost.length,Math.trunc(Number(ach.perks?.[p.id])||0)))]));
};
const roArenaPets=spec=>spec.pets&&typeof spec.pets.pets==="object"&&spec.pets.pets!==null?spec.pets:{pets:{}};
const roArenaMoves=moves=>{
  const out=[];
  for(let i=0;i<moves.length;i+=2){
    const n=out.length, x=moves[i], y=moves[i+1];
    if(n>0&&out[n-3]===x&&out[n-2]===y&&out[n-1]<65535)out[n-1]++;
    else out.push(x,y,1);
  }
  return out;
};
function roArenaOffer(game, type, choices) {
  if(game.roArena)game.roArena.offer={type,choices};
}
function roArenaAttach(game,spec,replay) {
  const info=game.roArena={spec,offer:null,actions:[],won:false,invalid:false};
  game.deterministic=true;
  game.seed=spec.seed;
  const capture=(name,kind,offer,index,valid=()=>true)=>{
    const original=game[name];
    game[name]=function(...args){
      if(valid(args)){
        const current=info.offer;
        const slot=index(args,current);
        if((!offer||current?.type===offer)&&Number.isInteger(slot)&&slot>=-1&&slot<=32){
          if(info.actions.length<5000) info.actions.push([game.ticks,kind,slot]);
          else info.invalid=true;
        }else info.invalid=true;
      }
      return original.apply(this,args);
    };
  };
  if(replay){
    game.events.onLevelUp=choices=>{roArenaOffer(game,"level",choices);game.hand={level:choices};};
    game.events.onChest=(choices,cost)=>{roArenaOffer(game,"chest",choices);game.hand={chest:choices,cost};};
    game.events.onSkillDeity=choices=>roArenaOffer(game,"deity",choices);
    game.events.onGameOver=win=>{info.won=win===true;game.state="over";};
    game.events.onDrop=()=>{if(game.state==="reveal")game.state="playing";};
    return;
  }
  const first=(args,offer)=>offer?.choices.indexOf(args[0])??-2;
  const card=(args,offer)=>{const index=first(args,offer);return index===-1?-2:index;};
  const zero=()=>0;
  for(const [name, type] of [["onLevelUp","level"],["onChest","chest"],["onSkillDeity","deity"]]){
    const original=game.events[name];
    game.events[name]=function(...args){roArenaOffer(game,type,args[0]);return original.apply(this,args);};
  }
  capture("choose",0,"level",card);
  capture("chooseChest",1,"chest",(args,o)=>args[0]==null?-1:card(args,o));
  capture("chooseSkillDeity",2,"deity",card);
  capture("pressBank",3,null,zero,()=>game.banking&&game.state==="playing"&&game.bankCount>0);
  capture("rerollDeck",4,"level",zero);
  capture("rerollCard",5,"level",card);
  capture("banishCard",6,"level",card);
  capture("banishUpgrade",7,"level",card);
  capture("focusCard",8,"level",card);
  capture("rerollChest",9,"chest",zero);
  capture("rerollChestCard",10,"chest",card);
  capture("banishChestCard",11,"chest",card);
  capture("focusChestCard",12,"chest",card);
  capture("pickShield",13,null,zero,args=>game.state==="levelup"&&args[0]===cE);
  capture("openSkillDeity",14,null,zero,()=>game.state==="playing"&&!game.player.dead&&game.needsSkillDeity());
}
function roArenaApply(game,kind,index) {
  const info=game.roArena,offer=info.offer;
  if(kind===3){if(index!==0||!game.banking||game.state!=="playing"||game.bankCount===0)return false;game.pressBank();return true;}
  if(kind===14){if(index!==0||game.state!=="playing"||game.player.dead||!game.needsSkillDeity())return false;game.openSkillDeity();return true;}
  if(game.state!=="levelup"||!offer)return false;
  if(kind===13){
    if(index!==0||offer.type==="deity")return false;
    game.pickShield(cE);return true;
  }
  const expected=kind===2?"deity":kind===1||kind>=9?"chest":"level";
  if(offer.type!==expected)return false;
  const choices=offer.choices,choice=choices[index];
  if(kind===4||kind===9){
    if(index!==0||game.perksLeft.reroll<=0)return false;
    const next=kind===4?game.rerollDeck(choices):game.rerollChest(choices);
    if(next?.length) {offer.choices=next;game.hand=kind===4?{level:next}:{...game.hand,chest:next};}
    return true;
  }
  if(kind===1&&index===-1){
    // The original chest picker cancels only after its last card is banished.
    if(choices.length!==0)return false;
    info.offer=null;game.chooseChest(null);return true;
  }
  if(choice===undefined)return false;
  switch(kind){
    case 0: info.offer=null;game.choose(choice);return true;
    case 1: info.offer=null;game.chooseChest(choice);return true;
    case 2: if(!game.needsSkillDeity())return false;info.offer=null;game.chooseSkillDeity(choice);return true;
    case 5: if(game.perksLeft.reroll_card<=0||!game.canRerollCard(choice))return false;choices[index]=game.rerollCard(choice)??choice;return true;
    case 6: {
      if(game.perksLeft.banish<=0||choice.id==="potion")return false;
      const replacement=game.banishCard(choice,choices);
      if(replacement)choices[index]=replacement;else choices.splice(index,1);
      if(!choices.length)choices.push({id:"potion",rank:0,isNew:false,rarity:0});
      return true;
    }
    case 7: if(game.perksLeft.banish_up<=0||!game.canBanishUpgrade(choice)||choice.noBanUp)return false;choices[index]=game.banishUpgrade(choice)??choice;return true;
    case 8: return game.focusCard(choice);
    case 10: if(game.perksLeft.reroll_card<=0||!game.canRerollChestCard(choice))return false;choices[index]=game.rerollChestCard(choice)??choice;return true;
    case 11: {
      if(game.perksLeft.banish<=0)return false;
      const replacement=game.banishChestCard(choice,choices);
      if(replacement)choices[index]=replacement;else choices.splice(index,1);
      return true;
    }
    case 12:return game.focusChestCard(choice);
    default:return false;
  }
}
async function roArenaPrize(game,gameKey){
  const info=game.roArena, groupKey=game.roArenaGroup;
  if(!Uc()||(!groupKey&&(!info||info.invalid||!gameKey)))return null;
  const proof=groupKey?{kills:Object.fromEntries(game.killsBy)}:
    {replay:{ticks:game.ticks,moves:roArenaMoves(game.moves),checks:game.checks,actions:info.actions}};
  const key=groupKey||gameKey;
  let upload=true;
  for(let i=0;i<60&&Uc();i++)try{
    const response=await et("POST","arena-prize",{key,...upload?proof:{}});
    if(response.got===1)return "sent";
    if(response.got===0)return "had";
    if(!response.queued)return null;
    upload=false;
    await new Promise(resolve=>setTimeout(resolve,2000));
  }catch(error){
    if(error instanceof Rt&&error.status<500)return null;
    await new Promise(resolve=>setTimeout(resolve,2000));
  }
  return null;
}
async function roArenaReplayError(key,error){
  if(!/^[0-9a-f]{48}$/.test(key))return;
  try{await fetch("/_arena_replay/"+key,{method:"POST",headers:{"content-type":"application/json"},body:JSON.stringify({error:String(error).slice(0,140)}),credentials:"omit"});}catch{}
}
async function roArenaVerify(key) {
  if(!/^[0-9a-f]{48}$/.test(key))return;
  try{
    const path="/_arena_replay/"+key;
    const response=await fetch(path,{cache:"no-store",credentials:"omit"});
    if(!response.ok)throw Error("arena payload "+response.status);
    const spec=await response.json(), trace=spec.replay;
    if(!Number.isInteger(trace.ticks)||trace.ticks<1||trace.ticks>450000)throw Error("arena ticks");
    Gt.hide();er=true;H.hush=true;
    await Zi(spec.char,void 0,{...An,bank:spec.bank},roArenaID,null,1,{arena:spec});
    const game=W;
    if(!game?.roArena)throw Error("arena initialization");
    await game.world3d.whenReady();Es.ticker.stop();
    game.replayMoves=q1(trace.moves);
    const moves=game.replayMoves;
    let ai=0;
    while(game.ticks<=trace.ticks){
      while(ai<trace.actions.length&&trace.actions[ai][0]===game.ticks){
        const [,kind,index]=trace.actions[ai++];
        hm(game.runCtx);
        if(!roArenaApply(game,kind,index))throw Error("arena action "+kind+" at "+game.ticks);
      }
      if(game.ticks===trace.ticks||game.state==="over")break;
      const old=game.ticks;
      game.tick(Is.STEP);
      if(game.ticks===old)throw Error("arena stalled at "+old);
      if(game.ticks%300===0)await new Promise(resolve=>setTimeout(resolve,0));
    }
    if(ai!==trace.actions.length||game.moveTicks*2!==moves.length)throw Error("arena unused input");
    const out={ticks:game.ticks,checks:game.checks,won:game.roArena.won,kills:Object.fromEntries(game.killsBy)};
    await fetch(path,{method:"POST",headers:{"content-type":"application/json"},body:JSON.stringify(out),credentials:"omit"});
  }catch(error){await roArenaReplayError(key,error);}
}
