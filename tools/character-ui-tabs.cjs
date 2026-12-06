// Reflow only the original Cosmetics tab. All IDs, renderer, picker, unlock,
// compatibility checks and VP wear/save stay on their existing code paths.
const css = String.raw`
#cp-tab-cos.ro-appearance-fixed:not(.hidden){
  display:flex; flex:1 1 0; min-width:0; min-height:0; overflow:hidden;
}
#cp-tab-cos .ro-appearance-layout{
  flex:1 1 auto; min-width:0; min-height:0; width:100%;
  display:grid; grid-template-columns:minmax(0,1fr);
  grid-template-rows:auto auto minmax(0,1fr);
  align-items:stretch; align-content:stretch; gap:8px; overflow:hidden;
}
#cp-tab-cos .ro-appearance-layout > *{grid-column:1; min-width:0; margin:0}
#cp-tab-cos .ro-appearance-categories{
  grid-row:1; display:flex; flex-wrap:wrap; gap:4px 12px; align-items:center;
}
#cp-tab-cos .ro-appearance-categories .box-title,
#cp-tab-cos .ro-appearance-categories .inv-filters{margin:0}
#cp-tab-cos .ro-appearance-preview{
  grid-row:2; display:grid; grid-template-columns:minmax(75px,130px) minmax(0,1fr);
  grid-template-rows:auto auto; align-items:center; column-gap:12px; row-gap:3px;
  position:static;
}
#cp-tab-cos .ro-appearance-preview .box-title{grid-column:1 / -1; margin:0}
#cp-tab-cos .ro-appearance-preview #cp-cos-avatar{
  box-sizing:border-box; grid-column:1; grid-row:2; display:block;
  justify-self:center; width:auto; height:clamp(66px,14vh,108px);
  max-width:100%; object-fit:contain; image-rendering:pixelated; margin:0;
}
#cp-tab-cos .ro-appearance-preview #cp-cos-detail{
  grid-column:2; grid-row:2; min-width:0; overflow-wrap:anywhere; padding:2px 0;
}
#cp-tab-cos .ro-appearance-preview #cp-cos-detail .btn-row{margin-block:5px}
#cp-tab-cos .ro-appearance-items{
  grid-row:3; display:flex; flex-direction:column; min-height:0; overflow:hidden;
}
#cp-tab-cos .ro-appearance-items #cp-cos{
  flex:1 1 auto; min-height:0; overflow-y:auto; overflow-x:hidden;
  overscroll-behavior:contain; scrollbar-gutter:stable; align-content:start;
  display:grid; grid-template-columns:repeat(auto-fill,minmax(40px,1fr)); gap:4px;
  padding:2px 3px 5px 2px;
}
#cp-tab-cos .ro-appearance-items #cp-cos .item-cell{
  width:auto; height:auto; aspect-ratio:1; min-width:0;
}
@media(max-height:610px), (max-width:520px){
  #cp-tab-cos .ro-appearance-layout{gap:5px}
  #cp-tab-cos .ro-appearance-preview{grid-template-columns:minmax(60px,86px) minmax(0,1fr);column-gap:7px}
  #cp-tab-cos .ro-appearance-preview #cp-cos-avatar{height:clamp(58px,12vh,84px)}
  #cp-tab-cos .ro-appearance-items #cp-cos{grid-template-columns:repeat(auto-fill,minmax(35px,1fr))}
}
`;

function apply(source) {
  function once(a,b) {
    const at=source.indexOf(a);
    if(at<0||at!==source.lastIndexOf(a))throw Error("appearance adapter anchor: "+a);
    source=source.slice(0,at)+b+source.slice(at+a.length);
  }
  const helper=`function roCharAppearanceLayout(){
    const pane=document.getElementById("cp-tab-cos");
    if(!pane||pane.classList.contains("ro-appearance-fixed"))return;
    const grid=document.getElementById("cp-cos"),filters=document.getElementById("cp-cos-filters"),
      detail=document.getElementById("cp-cos-detail"),avatar=document.getElementById("cp-cos-avatar"),
      count=document.getElementById("cp-cos-count"),items=grid?.parentElement,
      preview=detail?.parentElement,title=count?.parentElement,layout=items?.parentElement;
    if(!layout||!preview||!avatar||!filters||!title||!pane.contains(layout)||
      avatar.parentElement!==preview||preview.parentElement!==layout)return;
    if(!document.getElementById("ro-appearance-style")){
      const style=document.createElement("style");style.id="ro-appearance-style";
      style.textContent=${JSON.stringify(css)};document.head.append(style);
    }
    const categories=document.createElement("div");categories.className="inv-box ro-appearance-categories";
    categories.append(title,filters);
    pane.classList.add("ro-appearance-fixed");layout.classList.add("ro-appearance-layout");
    preview.classList.add("ro-appearance-preview");items.classList.add("ro-appearance-items");
    layout.prepend(categories);layout.append(items);
  }`;
  once('yl=rt("cos",()=>{var bl;oC(),KP(t.inventory);',
       'yl=rt("cos",()=>{var bl;('+helper+')(),oC(),KP(t.inventory);');
  once('Se("cp-cos").innerHTML=de.join(""),Se("cp-cos").querySelectorAll(".cos-cell")',
       '(()=>{const grid=Se("cp-cos"),scroll=grid.dataset.roAppearanceCategory===he?grid.scrollTop:0;grid.innerHTML=de.join("");grid.dataset.roAppearanceCategory=he;grid.scrollTop=scroll})(),Se("cp-cos").querySelectorAll(".cos-cell")');
  return source;
}
module.exports=apply;
