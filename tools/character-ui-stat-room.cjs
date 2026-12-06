// The allocation preview is a phone-only overlay anchored to the stage bottom.
const css=`
#charpanel.ro-char-sheet>.panel-window{height:min(552px,94dvh,max(82dvh,485px));max-height:min(552px,94dvh,max(82dvh,485px))}
#charpanel.ro-char-sheet>#cp-ro-stat-preview{inset:auto;z-index:9;max-height:var(--ro-cp-preview-room,none)}
#charpanel.ro-char-sheet>#cp-ro-stat-preview .ro-cp-preview-body{flex:0 1 auto;overflow:auto}
#charpanel.ro-char-sheet>#cp-ro-stat-preview .ro-cp-preview-battle{row-gap:2px}
#charpanel.ro-char-sheet>#cp-ro-stat-preview.ro-cp-stat-tight .ro-cp-preview-body{font-size:10px;line-height:1.13}
#charpanel.ro-char-sheet>#cp-ro-stat-preview.ro-cp-stat-tight .ro-cp-preview-battle{grid-template-columns:minmax(0,1fr) auto minmax(0,1fr) auto;column-gap:4px;row-gap:1px}
`;
function roCharPositionStatPreview(){
  const pop=Se("cp-ro-stat-preview");
  if(!pop||pop.classList.contains("hidden"))return;
  const cp=Se("charpanel"),stage=cp.querySelector("#cp-tab-equip .equip-layout");
  const area=stage.getBoundingClientRect(),root=cp.getBoundingClientRect(),pad=3;
  if(!area.width||!area.height)return;
  const edge=area.bottom-pad, room=Math.floor(edge-root.top-6);
  pop.style.left=(area.left-root.left+pad)+"px";
  pop.style.width=(area.width-pad*2)+"px";
  pop.style.bottom=(root.bottom-edge)+"px";
  pop.style.setProperty("--ro-cp-preview-room",Math.max(40,room)+"px");
  const body=Se("cp-ro-stat-preview-body");
  pop.classList.remove("ro-cp-stat-tight");
  if(body.scrollHeight>body.clientHeight+1)pop.classList.add("ro-cp-stat-tight");
}
module.exports=function statRoom(source){
  const edit=(a,b)=>{
    if(source.split(a).length!==2)throw Error("Stat preview room anchor: "+a);
    source=source.replace(a,()=>b);
  };
  edit('let roCharStatDismissTimer=0;','const roCharStatRoomCSS='+JSON.stringify(css)+';\n'+roCharPositionStatPreview.toString()+'\nlet roCharStatDismissTimer=0;');
  edit('function roCharMakeStatPreview(cp,node){\n  const stage=cp.querySelector(".equip-layout");','function roCharMakeStatPreview(cp,node){');
  edit('body.append(changes,battleTitle,battle);pop.append(top,body);stage.append(pop);',
       'body.append(changes,battleTitle,battle);pop.append(top,body);cp.append(pop);\n  window.addEventListener("resize",roCharPositionStatPreview,{passive:true});');
  edit('pop.setAttribute("aria-labelledby",title.id);','pop.setAttribute("aria-labelledby",title.id);\n  const style=node("style");style.textContent=roCharStatRoomCSS;document.head.append(style);');
  edit('Se("cp-ro-stat-preview").classList.remove("hidden");\n  Se("cp-ro-stat-preview-body").scrollTop=0;',
       'Se("cp-ro-stat-preview").classList.remove("hidden");\n  roCharPositionStatPreview();\n  Se("cp-ro-stat-preview-body").scrollTop=0;');
  return source;
};
