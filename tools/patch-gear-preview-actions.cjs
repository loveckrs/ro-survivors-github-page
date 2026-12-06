// Equipment tile previews and the backpack gear action rail (handset only).
"use strict";
const fs=require("node:fs"),path=require("node:path");
const css="\n#charpanel.ro-char-sheet #cp-ro-bag-shade.ro-gear-popover .ro-cp-sub:has(#cp-ro-bag-foot:not(:empty)){display:grid;grid-template-columns:minmax(0,1fr) clamp(72px,23vw,84px);grid-template-rows:minmax(0,1fr);width:min(346px,calc(100vw - 16px))}\n#charpanel.ro-char-sheet #cp-ro-bag-shade.ro-gear-popover .ro-cp-sub:has(#cp-ro-bag-foot:not(:empty)) #cp-ro-bag-body{min-width:0;padding-right:7px}\n#charpanel.ro-char-sheet #cp-ro-bag-shade.ro-gear-popover .ro-cp-sub:has(#cp-ro-bag-foot:not(:empty)) .ro-bag-detail-copy{padding-right:0}\n#charpanel.ro-char-sheet #cp-ro-bag-shade.ro-gear-popover #cp-ro-bag-foot:not(:empty){min-width:0;padding:32px 5px 5px;border:0;border-left:1px solid #d0dbed;background:#eaf0fa;overflow:auto}\n#charpanel.ro-char-sheet #cp-ro-bag-shade.ro-gear-popover #cp-ro-bag-foot .btn-row{display:grid;grid-template-columns:minmax(0,1fr);align-content:start;gap:5px}\n#charpanel.ro-char-sheet #cp-ro-bag-shade.ro-gear-popover #cp-ro-bag-foot .ro-btn{width:100%;min-height:29px;margin:0;padding:2px 3px;font-size:10.5px;white-space:normal;overflow-wrap:anywhere}\n#charpanel.ro-char-sheet #cp-ro-bag-shade.ro-gear-popover .ro-bag-compare-piece .bon-list,#charpanel.ro-char-sheet .ro-gear-popover .ro-bag-detail-stats :is(.base-stats,.bon-list,.bon-list li,.bon-list li span,.bon-list li b,.bon-list li small){font-size:11px;line-height:1.28}\n#charpanel.ro-char-sheet #cp-tab-equip .equip-slot[aria-disabled=\"true\"]{cursor:default}\n",edits=[["\n        <div class=\"btn-row\"><button type=\"button\" class=\"ro-btn small\" id=\"cp-unequip\">${roBagUnequipLabel()}</button></div>",""],["const Je=document.getElementById(\"cp-unequip\");if(Je){const slot=Da;Je.onclick=()=>roBagUnequip(slot,P.uid);Se(\"cp-ro-equip-foot\").append(Je.parentElement);}",""],["Ce.setAttribute(\"aria-label\",u(Ce.dataset.slot).name);Ce.onclick=()=>{Da=Ce.dataset.slot,q=j=null,z(),roCharView.openSlot(u(Da).name,Ce)};","Ce.setAttribute(\"aria-label\",u(Ce.dataset.slot).name);const filled=!!h(t.equipped[Ce.dataset.slot]);Ce.setAttribute(\"aria-disabled\",String(!filled));Ce.onclick=()=>{if(!h(t.equipped[Ce.dataset.slot]))return;Da=Ce.dataset.slot,q=j=null,z(),roCharView.openSlot(u(Da).name,Ce)};"],["if(I.kind===\"A\")return P.click(),!0;if(I.kind===\"X\")return(X=document.getElementById(\"cp-unequip\"))==null||X.click(),Ct(ld()),!0;","if(I.kind===\"A\"&&P.getAttribute(\"aria-disabled\")!==\"true\")return P.click(),!0;"],["const Z=h(t.equipped[Da]);return[[\"A\",\"Detalle\"],...Z?[[\"X\",\"Quitar\"]]:[],...X]","return h(t.equipped[Da])?[[\"A\",\"Detalle\"],...X]:X"]];
module.exports=function patch(s){
 const start=s.indexOf("function roCharPhonePanel("),end=s.indexOf("const roCharHandset=",start);
 if(start<0||end<0)throw Error("mobile gear controller missing");
 const edit=(body,a,b)=>{if(body.split(a).length!==2)throw Error("gear preview anchor: "+a.slice(0,90));return body.replace(a,()=>b)};
 let body=s.slice(start,end);
 for(const [a,b] of edits)body=edit(body,a,b);
 return edit(s.slice(0,start)+body+s.slice(end),"document.head.append(bagStyle);","bagStyle.textContent+="+JSON.stringify(css)+";document.head.append(bagStyle);");
};
if(require.main===module){
 const dir=path.join(__dirname,"../ro-survivors-frontend-2026-12-02"),file=path.join(dir,"build/main-B5fPZH1M.js"),worker=path.join(dir,"sw.js");
 const sw=fs.readFileSync(worker,"utf8"),key="-phone-chat-fixed-preview';";
 const m=sw.match(/const PRECACHE = JSON.parse\(atob\('([^']+)'\)\);/);
 if(!m||!sw.includes(key))throw Error("gear preview cache anchor");
 const code=module.exports(fs.readFileSync(file,"utf8")),list=JSON.parse(Buffer.from(m[1],"base64"));
 list.find(x=>x[0]==="build/main-B5fPZH1M.js")[1]=Buffer.byteLength(code);
 fs.writeFileSync(file,code);fs.writeFileSync(worker,sw.replace(m[1],Buffer.from(JSON.stringify(list)).toString("base64")).replace(key,"-phone-chat-fixed-preview-gear-action-rail';"));
}
