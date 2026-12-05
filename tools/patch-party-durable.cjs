// Keep original menus and Is.snapshot/restore; only bridge their durable transport.
function apply(source){
 const once=(a,b)=>{
  const p=source.indexOf(a);
  if(p<0||p!==source.lastIndexOf(a))throw Error("durable party anchor: "+a);
  source=source.slice(0,p)+b+source.slice(p+a.length);
 };
 once('goOnline(e,t,s){this.look=t,this.profile=s;const n=()=>this.player;this.net=new NG(()=>({name:e,look:this.look',
      'goOnline(e,t,s,roChar){this.look=t,this.profile=s;const n=()=>this.player;this.net=new NG(()=>({name:e,char:roChar,look:this.look');
 once('i.goOnline(e.name,Yf(e),WA(e))','i.goOnline(e.name,Yf(e),WA(e),roOnlinePartyPilot?a:void 0)');
 once('pc=a,document.body.classList.add("in-lobby")','pc=a,roFindDurableParty(a,i),document.body.classList.add("in-lobby")');
 once('let Fv=!1;function KV(a,e){', `let Fv=!1,roPartyResumeTicket=null,roPartyLookup=null;
 const roOnlinePartyPilot=location.port==="8081"&&["localhost","127.0.0.1","[::1]"].includes(location.hostname);
 async function roFindDurableParty(char,lobby){
   if(!roOnlinePartyPilot||!Uc()||Mt()||lobby===roPartyLookup)return;
   roPartyLookup=lobby;
   const owner=se;
   let entry;
   try{entry=await et("POST","party/resume",{char})}catch{return}
   if(se!==owner||ce!==lobby||Fv||!entry?.trip?.gk||!entry?.snap?.rk)return;
   Fv=!0;
   qe("繼續組隊副本","你的隊伍進度仍保留在 <b>"+Th(entry.trip.stage)+"</b>。要從最近的存檔繼續嗎？",[
     {label:"留在廣場",run:()=>Wf()},
     {label:"繼續副本",primary:!0,run:()=>roEnterDurableParty(char,entry,lobby,owner)}
   ]);
 }
 async function roEnterDurableParty(char,entry,lobby,owner){
   let claim;
   try{claim=await et("POST","party/resume",{char,group:entry.trip.gk,claim:!0})}
   catch{if(se===owner&&ce===lobby)qe("組隊副本","無法繼續這場副本。進度可能已關閉，請重新進入廣場再試。",[{label:"確定",primary:!0}]);return}
   if(se!==owner||ce!==lobby)return;
   const a=st(char),s=claim.snap,p=claim.proof,g=claim.trip?.gk;
   if(!a||!s||!p||p.s!=="open"||!g||g!==entry.trip.gk||g!==p.gk||s.stage!==p.stage||s.rk!==p.runKey||!claim.ticket)return;
   s.runLoot=[],s.runCards=[],s.runEggs=[],s.runJewels=[],s.runBalls=[];
   Ua(owner.id,{...Kt(owner.id),run:p.run,runKey:p.runKey,runStage:p.stage,gk:g,sl:p.sl===!0,cap:p.sl?R4(p.cap)??void 0:void 0,seed:p.sl?p.seed:void 0});
   roPartyResumeTicket={party:g,token:claim.ticket};
   MV(char,claim.trip),$V(char,s),ve("stages"),ve("npc-dialog"),Xf=g,Ws();
   await Zi(a,s,Sn(s.difficulty??claim.trip.diff),p.stage,[]);
   if(roPartyResumeTicket?.party===g)roPartyResumeTicket=null;
 }
 function KV(a,e){`);
 once('class FU{constructor(e,t,s,n=[],roGroup)', 'class FU{constructor(e,t,s,n=[],roGroup,roChar,roRun,roSnap)');
 once('this.game=e,this.myName=t,this.expected=n;const o=t;', 'this.game=e,this.myName=t,this.expected=n,this.roCheckpointAt=-Infinity;let roTicket=roPartyResumeTicket?.party===roGroup?roPartyResumeTicket.token:"";const o=t;');
 once('new GG(DG(),()=>({name:o,look:s,...roGroup?{party:roGroup}:{}})','new GG(DG(),()=>({name:o,look:s,...roGroup?{party:roGroup,...roOnlinePartyPilot?{char:roChar,runKey:roRun,resume:roTicket}:{}}:{}})');
 once('welcome:(i,r,l)=>{const c=this.me?this.host:0,u=this.isHost;this.me=i,this.host=r,this.clear();',
      'replaced:()=>{if(W!==e)return;Js=!0,Wf(),cl(),jc(),qe("組隊副本","這場副本已在另一個分頁或裝置開啟。",[{label:"確定",primary:!0}])},welcome:(i,r,l,flags)=>{const c=this.me?this.host:0,u=this.isHost;this.me=i,this.host=r,this.roDurable=flags?.durable===!0;roTicket="";if(!c&&roSnap){if(flags?.recoverWorld&&this.isHost){this.begin();this.link.send({k:"go",secs:0})}else e.dropHostedWorld()}this.clear();');
 once('this.on.welcome(s.me,s.host,s.mates)','this.on.welcome(s.me,s.host,s.mates,s)');
 once('t.code===hw?Zw():t.code!==dw&&this.retry())}}retry(){this.closed||(clearTimeout(this.timer),this.timer=window.setTimeout(()=>this.connect(),Ii(this.retryMs)),this.retryMs=Math.min(1e4,this.retryMs*2))}',
      't.code===hw?Zw():t.code===4409?this.on.replaced?.():t.code!==dw&&this.retry())}}retry(){this.closed||(clearTimeout(this.timer),this.timer=window.setTimeout(()=>this.connect(),Ii(this.retryMs)),this.retryMs=Math.min(1e4,this.retryMs*2))}');
 once('new FU(W,a.name,Yf(a),n,g)','new FU(W,a.name,Yf(a),n,g,roOnlinePartyPilot?a.id:void 0,roOnlinePartyPilot&&g&&se?Kt(se.id).runKey:void 0,roOnlinePartyPilot?e:void 0)');
 once('e&&Ot&&W.dropHostedWorld(),','e&&Ot&&!roOnlinePartyPilot&&W.dropHostedWorld(),');
 once('if(!this.me&&!this.alone&&(this.waited+=e)>PU','if((!roOnlinePartyPilot||!this.link.hello().party)&&!this.me&&!this.alone&&(this.waited+=e)>PU');
 once('update(e){const t=this.game;if((!roOnlinePartyPilot||!this.link.hello().party)', `update(e){const t=this.game;
   if(this.roDurable&&this.link.online&&W===t&&Ht&&!Js&&!t.player.dead&&t.state!=="over"&&performance.now()-this.roCheckpointAt>=5000){
     this.roCheckpointAt=performance.now();
     const d={...t.snapshot(),...Jx()};
     try{const packet=JSON.stringify({t:"checkpoint",d});if(d.rk&&packet.length<=131072)this.link.ws.send(packet)}catch{}
   }
   if((!roOnlinePartyPilot||!this.link.hello().party)`);
 return source;
}
module.exports=apply;
if(require.main===module){
 const fs=require("node:fs");
 const file=process.argv[2];
 if(!file)throw Error("provide scratch bundle path");
 fs.writeFileSync(file,apply(fs.readFileSync(file,"utf8")));
}
