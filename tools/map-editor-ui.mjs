import {monsterNameZh} from '/monster-names.mjs';
import {PLAZA,BUILT_INS,emptyLayout,gridWalkable,mapFrame,readLayout,CELL} from '/plaza-layout.mjs';
const $=id=>document.getElementById(id);
const original=new Map(BUILT_INS.map(([id,label,x,y,dir])=>[id,{id,label,x,y,dir}]));
const canvas=$('map'), ctx=canvas.getContext('2d');
let index,layout=emptyLayout(),revision='',dirty=false,saving=false,selected='vendor',map,frame,mask,img,seq=0,busy=false;
const mapNames={
 prontera_plaza:'普羅德拉・噴泉廣場',prontera:'普羅德拉・全城',
 prt_fild08:'普羅德拉原野',prontera_field:'普羅德拉原野（預備地圖）',
 pay_fild08:'斐揚森林',payon_field:'斐揚森林（預備地圖）',payon_cave:'斐揚洞窟',
 sunken_deck:'沉船甲板',sunken:'沉船內部（劇情）',
 prt_throne:'普羅德拉城・王座廳',prt_sewer:'普羅德拉地下水道',endless:'無盡塔',
 festival:'洛陽・燈籠節',byalan_field:'柏伊亞嵐神殿',
 gef_fild08:'吉芬原野',geffen_field:'吉芬原野（預備地圖）',
 gef_fild09_sur:'哥布靈營地',goblin_camp:'哥布靈營地（預備地圖）',goblin_pit:'哥布靈王座'
};
const stageNames={
 prontera:'普羅德拉原野',sewer:'普羅德拉地下水道',sunken:'沉船甲板',
 byalan:'柏伊亞嵐神殿',payon:'斐揚森林',payon_cave:'斐揚洞窟',
 geffen:'吉芬原野',goblin_camp:'哥布靈營地',goblin_throne:'哥布靈王座',louyang:'洛陽'
};
const mapLabel=id=>Object.hasOwn(mapNames,id)?mapNames[id]:'未命名地圖（'+id+'）';
const stageLabel=id=>Object.hasOwn(stageNames,id)?stageNames[id]:'未命名副本（'+id+'）';
const status=(v,error=false)=>{$('status').textContent=v;$('status').classList.toggle('error',error)};
function pending(v) {dirty=v;for(const id of ['save']) $(id).disabled=!v||saving; }
function options(el,values){el.replaceChildren(...values.map(([id,name])=>new Option(name,id)));}
async function get(path){const r=await fetch(path);if(!r.ok)throw Error((await r.json().catch(()=>({}))).error??'讀取檔案失敗');return r.json();}
function current(){return original.has(selected)?{...original.get(selected),...layout.overrides[selected]}:layout.npcs.find(x=>x.id===selected);}
function list(){options($('npc'),[...original.values()].map(x=>[x.id,layout.overrides[x.id]?.name??x.label]).concat(layout.npcs.map(x=>[x.id,x.name||x.id])));$('npc').value=selected;}
function fields(){
 const row=current(), built=original.has(selected);
 if(!row)return;
 for(const k of ['x','y','dir','name','prompt','sprite']) $(k).value=row[k]??'';
 $('dialogue').value=built?row.intro??'':row.dialogue??'';
 $('sprite-row').hidden=built;
 $('dialogue-label').textContent=built?'開場對話（留空沿用原本內容）':'對話內容';
 $('undo-npc').textContent=built?'還原此 NPC':'刪除自訂 NPC';
 drawDialogue();
}
function drawDialogue(){
 const row=current(),text=$('dialogue').value;
 $('dialog-preview').hidden=!text;
 $('dialog-preview').firstElementChild.textContent=$('name').value||row?.label||'NPC';
 $('dialog-preview').lastElementChild.textContent=text;
}
function sync(updateFields=false){
 const built=original.has(selected);
 const row={x:$('x').valueAsNumber,y:$('y').valueAsNumber,dir:Number($('dir').value),name:$('name').value,prompt:$('prompt').value};
 if(built)layout.overrides[selected]={...row,intro:$('dialogue').value};
 else Object.assign(current(),row,{dialogue:$('dialogue').value,sprite:$('sprite').value});
 pending(true);list();render();if(updateFields)fields();else drawDialogue();
}
function render(){
 if(!frame||!img)return;
 const w=canvas.width,h=canvas.height;
 const f=Math.min(img.naturalWidth/frame.w,img.naturalHeight/frame.h);
 const mx=(img.naturalWidth-frame.w*f)/2,my=(img.naturalHeight-frame.h*f)/2;
 ctx.clearRect(0,0,w,h);ctx.drawImage(img,mx,my,frame.w*f,frame.h*f,0,0,w,h);
 if(mask&&$('collision').checked){
  const {w:cw,h:ch}=map.collision;ctx.fillStyle='rgba(36,231,161,.26)';
  for(let y=0;y<ch;y++)for(let x=0;x<cw;x++)if(mask[y*cw+x]===1)ctx.fillRect(x*CELL/frame.w*w,y*CELL/frame.h*h,CELL/frame.w*w+.2,CELL/frame.h*h+.2);
 }
 if($('maps').value!==PLAZA)return;
 const all=[...BUILT_INS.map(([id,label,x,y,dir])=>({id,label,x,y,dir,...layout.overrides[id]})),...layout.npcs];
 for(const npc of all){
  if(!Number.isFinite(npc.x)||!Number.isFinite(npc.y))continue;
  const x=(frame.cx+npc.x)/frame.w*w,y=(frame.cy+npc.y)/frame.h*h;
  ctx.beginPath();ctx.arc(x,y,npc.id===selected?7:5,0,Math.PI*2);ctx.fillStyle=npc.id===selected?'#ffe58a':npc.sprite?'#adf5c6':'#92c8ff';ctx.fill();ctx.strokeStyle='#071321';ctx.lineWidth=2;ctx.stroke();
  if(npc.id===selected){ctx.font='bold 15px system-ui';const text=npc.name||npc.label||npc.id;ctx.lineWidth=4;ctx.strokeText(text,x+10,y+4);ctx.fillStyle='#fff';ctx.fillText(text,x+10,y+4);}
 }
}
async function loadMap(){
 const id=$('maps').value, my=++seq;busy=true;map=frame=mask=img=undefined;
 ctx.clearRect(0,0,canvas.width,canvas.height);$('coords').textContent='';status('讀取地圖中…');
 $('edit-pane').hidden=id!==PLAZA;$('inspect-pane').hidden=id===PLAZA;
 try{
  const picture=new Image();picture.src='/map/'+id+'/minimap.png';
  const [def,bin]=await Promise.all([get('/map/'+id+'/map.json'),fetch('/map/'+id+'/walk.bin').then(r=>r.ok?r.arrayBuffer():null),picture.decode()]);
  if(seq!==my)return;
  map=def;mask=bin&&def.collision&&bin.byteLength===def.collision.w*def.collision.h?new Uint8Array(bin):null;
  frame=mapFrame(def);img=picture;
  const scale=648/Math.max(frame.w,frame.h);canvas.width=Math.round(frame.w*scale);canvas.height=Math.round(frame.h*scale);
  render();status(id===PLAZA?'原生 NPC 可調位置，也可添加只說話的 NPC。':'唯讀地圖預覽。');$('coords').textContent='地圖代號：'+id;showWaves();
 }catch(e){if(seq===my)status('讀取失敗：'+e.message,true);}
 finally{if(seq===my)busy=false;}
}
function at(e){
 const box=canvas.getBoundingClientRect();
 return {x:Math.round((e.clientX-box.left)/box.width*frame.w-frame.cx),y:Math.round((e.clientY-box.top)/box.height*frame.h-frame.cy)};
}
function showWaves(){
 const stage=index.monsters.stages[$('stages').value];
 const waves=$('waves');waves.replaceChildren();
 if(!stage?.waves?.length){waves.textContent='此副本沒有登錄普通波次。';return;}
 for(const [i,w] of stage.waves.entries()){
  if(i)waves.append('\n\n');
  waves.append(w.from+'～'+w.to+' 秒｜每秒 '+w.perSecond+' 隻\n');
  for(const [j,id] of w.pool.entries()){
   if(j)waves.append('、');
   const name=document.createElement('span');
   name.textContent=monsterNameZh[id]??'未命名魔物（'+id+'）';name.title=String(id);
   waves.append(name);
  }
 }
}
canvas.onpointermove=e=>{if(!frame)return;const {x,y}=at(e);$('coords').textContent='地圖代號：'+$('maps').value+' ｜ X '+x+'，Y '+y+(mask?(gridWalkable(map,mask,x,y)?' · 可走':' · 不可走'):'');};
canvas.onclick=e=>{
 if(busy||saving||!frame||$('maps').value!==PLAZA||!current())return;
 const p=at(e);
 if(!mask||!gridWalkable(map,mask,p.x,p.y)){status('這裡不是可走區，請選標綠的位置。',true);return;}
 $('x').value=p.x;$('y').value=p.y;sync(true);status('已移動。按「存到遊戲」才生效。');
};
$('maps').onchange=loadMap;$('collision').onchange=render;$('stages').onchange=showWaves;
$('npc').onchange=()=>{selected=$('npc').value;fields();render();};
for(const id of ['x','y','dir','name','prompt','sprite','dialogue'])$(id).oninput=()=>{if(!saving&&current())sync();};
$('add').onclick=()=>{
 if(!index||busy||!mask||!frame||saving||layout.npcs.length>=32)return;
 const id='custom_'+crypto.randomUUID().replaceAll('-','').slice(0,10), currentRow=current();
 let x=currentRow?.x??0,y=currentRow?.y??0;
 if(mask&&!gridWalkable(map,mask,x,y)){
  const k=mask.indexOf(1);
  if(k<0){status('這張圖找不到可走區。',true);return;}
  x=(k%map.collision.w+.5)*CELL-frame.cx;y=(Math.floor(k/map.collision.w)+.5)*CELL-frame.cy;
 }
 layout.npcs.push({id,sprite:index.sprites.includes('npc_guard')?'npc_guard':index.sprites[0],name:'新 NPC',prompt:'交談',dialogue:'你好，冒險者！',x,y,dir:0});selected=id;
 list();fields();render();pending(true);
};
$('undo-npc').onclick=()=>{
 if(saving)return;
 if(original.has(selected))delete layout.overrides[selected];
 else{layout.npcs=layout.npcs.filter(r=>r.id!==selected);selected='vendor';}
 list();fields();render();pending(true);
};
async function reload(){const r=await get('/api/plaza');layout=r.data;revision=r.revision;if(!current())selected='vendor';list();fields();render();pending(false);}
$('reload').onclick=async()=>{if(saving||dirty&&!confirm('放棄未存檔的修改？'))return;try{await reload();status('已重新讀取。');}catch(e){status(e.message,true);}};
$('save').onclick=async()=>{
 if(saving||!dirty)return;
 try{
  if(busy||!mask)throw Error('請等地圖載入。');
  const data=readLayout(layout,new Set(index.sprites),(x,y)=>gridWalkable(map,mask,x,y));
  saving=true;pending(true);$('edit-pane').inert=true;$('maps').disabled=true;
  const r=await fetch('/api/plaza',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({data,revision})});
  const body=await r.json();if(!r.ok)throw Error(body.error);
  layout=body.data;revision=body.revision;list();fields();render();pending(false);status('已存檔。遊戲重新整理或重新進主城後可看到。');
 }catch(e){status(e.message,true);}
 finally{saving=false;$('edit-pane').inert=false;$('maps').disabled=false;pending(dirty);}
};
window.addEventListener('beforeunload',e=>{if(dirty){e.preventDefault();e.returnValue='';}});
try{
 index=await get('/api/index');
 options($('maps'),index.maps.map(id=>[id,mapLabel(id)]));$('maps').value=PLAZA;
 options($('sprite'),index.sprites.map(x=>[x,x]));options($('dir'),['南','西南','西','西北','北','東北','東','東南'].map((x,i)=>[i,x]));
 options($('stages'),Object.keys(index.monsters.stages).map(x=>[x,stageLabel(x)]));
 await reload();await loadMap();
}catch(e){status('初始化失敗：'+e.message,true);}
