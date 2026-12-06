// Fixed default lobby for the deployed Prontera client.
const fs=require("node:fs"),path=require("node:path");
module.exports=function plaza(s){
 const edit=(a,b)=>{if(s.split(a).length!==2)throw Error("Fixed plaza anchor: "+a.slice(0,110));s=s.replace(a,()=>b);};
 edit('const HA="ro-survivors.lobby";','const roFixedPlazaLobby=1; // Asgard; 0 restores manual lobby selection.\nconst HA="ro-survivors.lobby";');
 edit('this.onlineEl.onclick=()=>this.status==="online"?this.toggleChannels():this.status!=="connecting"?void this.pickLobby():void 0','this.onlineEl.hidden=!!roFixedPlazaLobby;this.onlineEl.style.display=roFixedPlazaLobby?"none":"";this.onlineEl.onclick=roFixedPlazaLobby?null:()=>this.status==="online"?this.toggleChannels():this.status!=="connecting"?void this.pickLobby():void 0');
 edit('},$0()?0:hu()),$0()?this.showStatus("offline"):hu()||this.pickLobby(),this.party=', '},roFixedPlazaLobby?(Uc()?roFixedPlazaLobby:0):($0()?0:hu())),roFixedPlazaLobby?(Uc()||this.showStatus("offline")):($0()?this.showStatus("offline"):hu()||this.pickLobby()),this.party=');
 edit('async pickLobby(){if(this.picking||!this.net)return;','async pickLobby(){if(roFixedPlazaLobby){if(Uc())this.net?.switchLobby(roFixedPlazaLobby);return}if(this.picking||!this.net)return;');
 edit('toggleChannels(){var t;if(this.channelList)','toggleChannels(){var t;if(roFixedPlazaLobby)return this.closeChannels();if(this.channelList)');
 edit('(i=this.chat)==null||i.system(d("{l} está lleno: elige otro lobby.",{l:ko(o)})),this.pickLobby()', 'if(roFixedPlazaLobby)return this.allFull();(i=this.chat)==null||i.system(d("{l} está lleno: elige otro lobby.",{l:ko(o)})),this.pickLobby()');
 edit('d("Todos los lobbies están llenos: juegas sin conexión y se volverá a probar cada minuto.")','(roFixedPlazaLobby?S("La plaza está llena. Reintentaremos en un minuto.","The plaza is full. Retrying in a minute.","廣場已滿，一分鐘後會自動重試。","A praça está cheia. Tentando novamente em um minuto.","広場が満員です。1分後に再試行します。"):d("Todos los lobbies están llenos: juegas sin conexión y se volverá a probar cada minuto."))');
 return s;
};
if(require.main===module){
 const root=path.join(__dirname,"../ro-survivors-frontend-2026-12-02"),file=path.join(root,"build/main-B5fPZH1M.js"),sw=path.join(root,"sw.js");
 const original=fs.readFileSync(sw,"utf8"),m=original.match(/const PRECACHE = JSON.parse\\(atob\\('([^']+)'\\)\\);/);
 if(!m||!original.includes("-card-preview-gs-below-gear-popovers';"))throw Error("unexpected shell");
 const code=module.exports(fs.readFileSync(file,"utf8")),e=JSON.parse(Buffer.from(m[1],"base64"));e.find(x=>x[0]==="build/main-B5fPZH1M.js")[1]=Buffer.byteLength(code);
 fs.writeFileSync(file,code);fs.writeFileSync(sw,original.replace(m[1],Buffer.from(JSON.stringify(e)).toString("base64")).replace("-card-preview-gs-below-gear-popovers","-card-preview-gs-below-gear-popovers-asgard-default"));
}
