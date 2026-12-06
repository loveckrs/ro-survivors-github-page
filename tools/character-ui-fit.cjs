// Phone-only density and layout refinements. The desktop controller is left intact.
const css=`
#charpanel.ro-char-sheet .cp-header{gap:6px;padding:4px 5px}
#charpanel.ro-char-sheet .ro-cp-level{grid-template-columns:auto minmax(0,1fr);grid-template-rows:minmax(16px,auto) 15px;column-gap:3px;row-gap:2px;align-items:center}
#charpanel.ro-char-sheet .ro-cp-level .cp-lv{grid-column:1;grid-row:1;font-size:clamp(10px,3.15vw,12px)}
#charpanel.ro-char-sheet .ro-cp-level :is(#cp-points,#cp-stat-points){grid-column:2;grid-row:1;justify-self:start;box-sizing:border-box;width:max-content;max-width:100%;font-size:clamp(7px,2.3vw,10px);padding:0 3px}
#charpanel.ro-char-sheet .ro-cp-level .cp-exp{grid-column:1 / -1;grid-row:2;height:15px}
#charpanel.ro-char-sheet .ro-cp-basic{grid-template-columns:minmax(0,1fr) minmax(144px,1.12fr);gap:4px}
#charpanel.ro-char-sheet .ro-cp-basic>div:first-child{display:flex;align-items:stretch;padding:2px}
#charpanel.ro-char-sheet #cp-radar{width:100%;min-width:0;display:flex;flex-direction:column;justify-content:center;padding:0 1px;border:0}
#charpanel.ro-char-sheet #cp-radar svg{width:100%;max-height:188px;overflow:visible}
#charpanel.ro-char-sheet #cp-radar svg text{font-size:14px}
#charpanel.ro-char-sheet #cp-radar .ro-cp-radar-scale{width:100%;text-align:right;color:var(--ro-muted);font-size:9px;line-height:11px;padding:0 3px;white-space:nowrap}
#charpanel.ro-char-sheet #cp-prim .prim-row{grid-template-columns:minmax(23px,29px) minmax(23px,33px) 22px 22px minmax(27px,auto);justify-content:center;column-gap:2px;min-height:24px}
#charpanel.ro-char-sheet #cp-prim .prim-val{text-align:right}
#charpanel.ro-char-sheet #cp-prim .prim-btn{width:22px;height:22px}
#charpanel.ro-char-sheet #cp-ro-pet-entry{bottom:31px}
#charpanel.ro-char-sheet #cp-tab-talents{box-sizing:border-box;max-width:100%;min-width:0;overflow-x:hidden;overflow-y:auto;touch-action:pan-y}
#charpanel.ro-char-sheet #cp-trees,
#charpanel.ro-char-sheet #cp-trees :is(.tree-col,.tree-wrap,.tree-board){box-sizing:border-box;width:100%;max-width:100%;min-width:0}
#charpanel.ro-char-sheet #cp-trees .tree-col{padding-inline:7px}
#charpanel.ro-char-sheet #cp-trees .tree-board{margin-inline:0}
#charpanel.ro-char-sheet #cp-trees .tree-board>.tier{left:0;right:0}
#charpanel.ro-char-sheet #cp-trees .tree-board>.tier>span{left:3px}
#charpanel.ro-char-sheet #cp-trees .tree-board .talent{width:clamp(30px,10vw,42px);height:clamp(30px,10vw,42px)}
#charpanel.ro-char-sheet #cp-trees .tree-board .talent img{max-width:74%;max-height:74%}
#charpanel.ro-char-sheet #cp-trees .ro-cp-tree-branch{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:3px;margin:0 -7px 5px;padding:4px;background:#dce6fb;border-bottom:1px solid var(--ro-line);border-radius:0}
#charpanel.ro-char-sheet #cp-trees .ro-cp-tree-branch .tree-tab{display:flex;gap:3px;min-height:36px;min-width:0;padding:3px 2px}
#charpanel.ro-char-sheet #cp-trees .ro-cp-tree-branch .tree-tab img{width:16px;height:16px}
#charpanel.ro-char-sheet #cp-trees .ro-cp-tree-branch .tree-tab b{min-width:13px;padding:0 2px}
#charpanel.ro-char-sheet #cp-trees .ro-cp-tree-branch .tree-tab .spec-tag{font-size:8px;overflow:hidden;text-overflow:ellipsis}
#charpanel.ro-char-sheet #cp-tab-talents .cp-reset-row{box-sizing:border-box;max-width:100%;margin-inline:0;flex-wrap:wrap}
/* Keep the sheet and all primary controls fixed; only secondary lists can scroll. */
#charpanel.ro-char-sheet>.panel-window{height:min(94dvh,max(82dvh,485px));max-height:min(94dvh,max(82dvh,485px))}
#charpanel.ro-char-sheet #cp-tab-equip:not(.hidden){display:grid;grid-template-rows:auto auto minmax(0,1fr) auto auto 19px auto;overflow:hidden;min-height:0}
#charpanel.ro-char-sheet .cp-header{margin-bottom:4px}
#charpanel.ro-char-sheet #cp-gs{margin-bottom:4px}
#charpanel.ro-char-sheet #cp-tab-equip>.equip-layout{min-height:0;overflow:visible}
#charpanel.ro-char-sheet .equip-col{min-height:0;grid-template-rows:repeat(5,minmax(0,1fr))}
#charpanel.ro-char-sheet .equip-slot{height:100%;max-height:35px}
#charpanel.ro-char-sheet .equip-slot .ico img{max-height:95%;max-width:95%;width:auto;height:auto}
#charpanel.ro-char-sheet .equip-center{overflow:visible}
#charpanel.ro-char-sheet #cp-ro-pet-entry{bottom:15%;width:clamp(29px,9vw,36px);height:clamp(29px,5dvh,37px)}
#charpanel.ro-char-sheet #cp-prim .prim-row{--ro-prim-size:clamp(19px,3.2dvh,23px);min-height:calc(var(--ro-prim-size) + 2px);grid-template-columns:minmax(23px,29px) minmax(23px,33px) var(--ro-prim-size) var(--ro-prim-size) minmax(27px,auto)}
#charpanel.ro-char-sheet #cp-prim .prim-btn{width:var(--ro-prim-size);height:var(--ro-prim-size)}
#charpanel.ro-char-sheet #cp-radar svg{max-height:min(21dvh,150px)}
#charpanel.ro-char-sheet #cp-ro-delta{height:19px;margin:0}
#charpanel.ro-char-sheet .ro-cp-tools .ro-btn{min-height:20px}
#charpanel.ro-char-sheet #cp-tab-talents:not(.hidden){display:flex;flex-direction:column;overflow:hidden}
#charpanel.ro-char-sheet #cp-trees{flex:1 1 0;min-height:0;overflow:hidden}
#charpanel.ro-char-sheet #cp-trees>.tree-col.active{display:flex;flex:1 1 0;min-height:0;flex-direction:column;padding-bottom:0}
#charpanel.ro-char-sheet #cp-trees .tree-col.active>:is(.ro-cp-tree-branch,.tree-desc){flex:none}
#charpanel.ro-char-sheet #cp-trees .tree-col.active>.tree-wrap{flex:1 1 0;min-height:0;overflow-x:hidden;overflow-y:auto;overscroll-behavior:contain;scrollbar-gutter:stable}
#charpanel.ro-char-sheet #cp-trees .ro-cp-fit-board{height:max(100%,var(--ro-tree-min-height,0px))!important}
#charpanel.ro-char-sheet #cp-trees .tree-board .talent{width:clamp(26px,5.3dvh,37px);height:clamp(26px,5.3dvh,37px)}
#charpanel.ro-char-sheet #cp-tab-talents>.cp-reset-row{position:static;flex:0 0 auto;margin:4px 0 0;padding:2px 0;justify-content:flex-end}
#charpanel.ro-char-sheet #cp-tab-talents>.cp-reset-row>.muted{display:none}
#charpanel.ro-char-sheet #cp-tab-talents>.cp-reset-row>.muted.touch-only{display:block!important;flex:1 1 92px;min-width:0;white-space:normal;text-align:left;font-size:10px;line-height:1.25}
#charpanel.ro-char-sheet #cp-tab-talents>.cp-reset-row>.spacer{display:none}
#charpanel.ro-char-sheet #cp-tab-talents>.cp-reset-row>.ro-btn{min-height:26px;font-size:11px;padding:3px 7px}
@media(max-height:620px){
#charpanel.ro-char-sheet .ro-cp-head{min-height:35px;padding-block:3px}
#charpanel.ro-char-sheet .cp-tabrow{padding-block:3px}
#charpanel.ro-char-sheet .cp-tabrow .tab-btn{min-height:30px;padding-block:3px}
#charpanel.ro-char-sheet .ro-cp-stat-title{margin-block:2px}
}
@media(max-height:455px){
#charpanel.ro-char-sheet #cp-tab-equip:not(.hidden){grid-template-rows:auto auto minmax(52px,1fr) auto minmax(46px,auto) 19px auto}
#charpanel.ro-char-sheet .ro-cp-basic{max-height:33dvh;overflow-y:auto;overscroll-behavior:contain}
}

`;
function roCharFitRadar(base,total){
  const box=Se("cp-radar");
  box.innerHTML=AG(base,total);
  const svg=box.querySelector("svg"),scale=svg.querySelector(".scale");
  // Leave room for all six axis labels but trim the wide original viewBox.
  svg.setAttribute("viewBox","-111 -115 222 240");
  if(scale){
    const label=document.createElement("small");
    label.className="scale ro-cp-radar-scale";label.textContent=scale.textContent;
    scale.remove();box.append(label);
  }
}
function roCharFitBranches(tree,scrollTop){
  const hint=tree.parentElement?.querySelector(".cp-reset-row>.muted.touch-only");
  if(hint)hint.textContent=S("Toca un talento para ver su ficha y subirlo o bajarlo","Tap a skill to see details and change its level","點擊技能查看詳情，並可升級或降級","Toque numa habilidade para ver detalhes e ajustar o nível","スキルをタップして詳細の確認やレベル調整");
  const branches=tree.querySelector(":scope > .tree-tabs");
  const head=tree.querySelector(":scope > .tree-col.active > .tree-head");
  if(!branches||!head)return;
  // The branch controls replace their duplicated heading, not the job/advance tabs.
  const badge=head.querySelector(".spec-tag");
  if(badge)branches.querySelector(".tree-tab.active")?.append(badge);
  branches.classList.add("ro-cp-tree-branch");
  head.replaceWith(branches);
  const col=branches.parentElement,board=col.querySelector(".tree-board");
  if(!board)return;
  let pane=board.parentElement;
  if(!pane.classList.contains("tree-wrap")){
    pane=document.createElement("div");pane.className="tree-wrap";
    board.before(pane);pane.append(board);
  }
  const rows=Math.max(1,Math.round(parseFloat(board.style.height)/58));
  board.classList.add("ro-cp-fit-board");
  board.style.setProperty("--ro-tree-min-height","calc("+rows+" * clamp(34px,6.2dvh,45px))");
  pane.scrollTop=scrollTop;
}
module.exports=function fit(source){
  const begin='function roCharPhonePanel(a,e){',end='const roCharHandset=';
  const from=source.indexOf(begin),to=source.indexOf(end,from);
  if(from<0||to<0)throw Error("Missing phone-only character renderer");
  let body=source.slice(from,to);
  const edit=(s,a,b)=>{if(s.split(a).length!==2)throw Error("Unexpected character fit anchor: "+a);return s.replace(a,()=>b);};
  body=edit(body,'Se("cp-radar").innerHTML=AG(t.stats,P);','roCharFitRadar(t.stats,P);');
  body=edit(body,'o===Iu&&ao(t.job).length<2;I.innerHTML', 'o===Iu&&ao(t.job).length<2,roTreeKey=o+":"+Hh,roTreeTop=I.dataset.roTreeKey===roTreeKey?I.querySelector(".tree-col.active .tree-wrap")?.scrollTop??0:0;I.dataset.roTreeKey=roTreeKey;I.innerHTML');
  body=edit(body,'+(P?_G(t,Hh):FA(t,Hh,!1,i()))+IG(t),Se("cp-reset")','+(P?_G(t,Hh):FA(t,Hh,!1,i()))+IG(t),roCharFitBranches(I,roTreeTop),Se("cp-reset")');
  source=source.slice(0,from)+body+source.slice(to);
  source=edit(source,'function roCharMount() {','const roCharFitCSS='+JSON.stringify(css)+';\n'+roCharFitRadar.toString()+'\n'+roCharFitBranches.toString()+'\nfunction roCharMount() {');
  return edit(source,'style.textContent=roCharCSS;','style.textContent=roCharCSS+roCharFitCSS;');
};
