// Update the shipped play client and its precache after backend trade-mode changes.
const fs=require("node:fs"),path=require("node:path");
module.exports=function builder(s){
 const edit=(a,b,count=1)=>{if(s.split(a).length!==count+1)throw Error("trade mode frontend anchor: "+a.slice(0,100));s=s.replaceAll(a,()=>b);};
 edit('(X=_h())!=null&&X.uids.includes(I)','(X=_h())!=null&&X.mode!=="open"&&X.uids.includes(I)',2);
 edit('function _h(){return se&&!se.guest?ni:null}','function _h(){return se&&!se.guest?ni:null}\nasync function roRefreshTradeMode(generation){const owner=se;if(!owner||owner.guest)return;try{const view=await et("GET","trade-view");if(se!==owner||view.generation<generation||view.generation<(ni?.generation??0))return;ni=view;const k=Se("cp-kafra");if(k&&k.closest("#charpanel.ro-cp-mode-bag")&&!Se("charpanel").classList.contains("hidden"))roBagBalance();}catch{}}\nwindow.addEventListener("focus",()=>void roRefreshTradeMode(0));');
 edit('case"mail":this.on.mail();break;','case"mail":this.on.mail();break;case"tradeMode":void roRefreshTradeMode(s.generation??0);break;');
 edit('const m={cancel:d("Se ha cancelado el comercio.")','const m={rulesChanged:S("Cambió el modo de comercio. Abre un nuevo intercambio.","The trading mode changed. Start a new trade.","交易模式已切換，請重新發起交易。","O modo de troca mudou. Inicie uma nova troca.","取引モードが変更されました。取引をやり直してください。"),cancel:d("Se ha cancelado el comercio.")');
 edit('const CM=()=>d("Los Puntos Kafra comerciables','const CM=()=>_h()?.mode==="open"?S("Saldo disponible bajo el modo abierto.","Balance eligible in open trading mode.","開放模式下可用於交易的點數。","Saldo disponível no modo aberto.","開放モードで取引可能な残高。"):d("Los Puntos Kafra comerciables');
 return s;
};
if(require.main===module){
 const root=path.join(__dirname,"../ro-survivors-frontend-2026-12-02"),file=path.join(root,"build/main-B5fPZH1M.js"),sw=path.join(root,"sw.js");
 const original=fs.readFileSync(sw,"utf8"),m=original.match(/const PRECACHE = JSON.parse\\(atob\\('([^']+)'\\)\\);/);
 if(!m||!original.includes("-char-ui11-fixed-equip-details';"))throw Error("unexpected shell");
 const code=module.exports(fs.readFileSync(file,"utf8")),e=JSON.parse(Buffer.from(m[1],"base64"));e.find(x=>x[0]==="build/main-B5fPZH1M.js")[1]=Buffer.byteLength(code);
 fs.writeFileSync(file,code);fs.writeFileSync(sw,original.replace(m[1],Buffer.from(JSON.stringify(e)).toString("base64")).replace("-char-ui11-fixed-equip-details","-char-ui11-fixed-equip-details-trade-modes-talent-labels-card-preview-gs-below-gear-popovers"));
}
