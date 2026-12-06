'use strict';

// Applies after the existing character panel/RO adapters, before the SW is rebuilt.
module.exports = function applyPets(source) {
  function edit(from, to) {
    if (source.split(from).length !== 2) throw Error('Pet UI anchor not unique: '+from.slice(0,95));
    source=source.replace(from,()=>to);
  }
  edit('function LG(a,e){Se("cp-back")', `function roCharacterPetUI(activePet, openPicker, selectPet){
    const panel=Se("charpanel"), avatar=Se("cp-avatar");
    const list=Se("cp-pets"), detail=Se("cp-pet-detail"), count=Se("cp-pet-count");
    panel.roPetStop?.();
    const lifecycle=new AbortController(), on={signal:lifecycle.signal};
    const label=(es,en,zh,pt,ja)=>S(es,en,zh,pt,ja);
    let entry=Se("cp-ro-pet-entry");
    if(!entry){
      entry=document.createElement("button");
      entry.type="button";entry.id="cp-ro-pet-entry";entry.className="ro-cp-pet-entry";
      entry.setAttribute("aria-haspopup","dialog");
      avatar.insertAdjacentElement("afterend",entry);
    }
    function dialog(id, titleText){
      let modal=Se(id);
      if(!modal){
        modal=document.createElement("dialog");
        modal.id=id;modal.className="ro-cp-pet-dialog";
        modal.innerHTML='<header class="ro-cp-pet-title"><h3></h3><button type="button" class="ro-btn small ro-cp-pet-close">×</button></header><div class="ro-cp-pet-body"></div>';
        const title=modal.querySelector("h3");title.id=id+"-title";
        modal.setAttribute("aria-labelledby",title.id);
        panel.append(modal);
      }
      const title=modal.querySelector("h3"), x=modal.querySelector("button");
      title.textContent=titleText;
      x.setAttribute("aria-label",label("Cerrar","Close","關閉","Fechar","閉じる"));
      x.onclick=()=>modal.close();
      return modal;
    }
    const picker=dialog("cp-ro-pet-picker",label("Mascotas","Pets","寵物","Mascotes","ペット"));
    const details=dialog("cp-ro-pet-details",label("Detalle de mascota","Pet details","寵物詳細","Detalhes do mascote","ペット詳細"));
    picker.querySelector("h3").append(" ",count);
    picker.querySelector(".ro-cp-pet-body").append(list);
    details.querySelector(".ro-cp-pet-body").append(detail);
    let selected=null;
    const closeAll=()=>{if(details.open)details.close();if(picker.open)picker.close();};
    picker.addEventListener("close",()=>{
      if(details.open)details.close();
      if(!panel.classList.contains("hidden")&&entry.offsetParent)entry.focus();
    },on);
    details.addEventListener("close",()=>{
      if(picker.open){
        ([...list.querySelectorAll("[data-pet]")].find(node=>node.dataset.pet===selected)??picker.querySelector("button"))?.focus();
      }
    },on);
    function onEscape(event){
      if(event.key!=="Escape"||!picker.open)return;
      event.preventDefault();event.stopImmediatePropagation();
      (details.open?details:picker).close();
    }
    window.addEventListener("keydown",onEscape,{capture:true,...on});
    const observer=new MutationObserver(()=>{if(panel.classList.contains("hidden"))closeAll();});
    observer.observe(panel,{attributes:true,attributeFilter:["class"]});
    panel.roPetStop=()=>{lifecycle.abort();observer.disconnect();closeAll();};
    entry.onclick=()=>{if(!picker.open){openPicker();picker.showModal();}};
    entry.setAttribute("aria-controls",picker.id);
    function refresh(){
      const pet=activePet(), book=Bc(), def=pet?$n[pet]:null;
      const petName=pet?d(Aa(pet)):label("Sin mascota","No pet","未攜帶寵物","Sem mascote","ペットなし");
      const text=label("Mascota","Pet","寵物","Mascote","ペット");
      const image=document.createElement("img"); image.alt="";
      image.src=pet?(Tt(Wo(oo(pet,book)))||Ee(def?.egg??9001)):Ee(9001);
      const name=document.createElement("span");name.textContent=pet?petName:text;
      entry.replaceChildren(image,name);
      entry.classList.toggle("ro-cp-pet-empty",!pet);
      entry.title=text+" · "+petName;
      entry.setAttribute("aria-label",entry.title);
    }
    function showDetails(id){
      selected=id;selectPet(id);
      if(!details.open)details.showModal();
    }
    return {refresh,showDetails,open:()=>entry.click(),visible:()=>picker.open};
  }
  function LG(a,e){Se("cp-back")`);
  edit('let Me=null;const fe=I=>We.filter(P=>','let Me=null;const roPetUI=roCharacterPetUI(()=>Zn(t),()=>{Me=Zn(t);roPetRender()},id=>{Me=id;roPetRender()});const fe=I=>We.filter(P=>');
  edit('De=rt("pets",()=>{var Je;const I=Bc()', 'De=()=>{roPetUI.refresh();if(roPetUI.visible())roPetRender()},roPetRender=()=>{var Je;const I=Bc()');
  edit('<div class="item-cell pet-cell${$t?"":" locked"}${Me===Ye.id?" sel":""}${t.pet===Ye.id&&$t?" equipped":""}" data-pet="${Ye.id}" title="${ot(Aa(Ye.id))}">${wt}</div>', '<button type="button" class="item-cell pet-cell${$t?"":" locked"}${Me===Ye.id?" sel":""}${t.pet===Ye.id&&$t?" equipped":""}" data-pet="${Ye.id}" title="${ot(d(Aa(Ye.id)))}" aria-label="${ot(d(Aa(Ye.id)))}">${wt}</button>');
  edit('Ye.onclick=()=>{Me=Ye.dataset.pet,De()}', 'Ye.onclick=()=>roPetUI.showDetails(Ye.dataset.pet)');
  edit('H.ui("ef_blessing",.3),n(),De(),zh()})});let he="head_top";','H.ui("ef_blessing",.3),n(),De(),zh()})};let he="head_top";');
  edit('sk=I=>{document.querySelectorAll("#charpanel .tab-btn")', 'sk=I=>{if(I==="pets"){roPetUI.open();return}document.querySelectorAll("#charpanel .tab-btn")');
  return source;
};
