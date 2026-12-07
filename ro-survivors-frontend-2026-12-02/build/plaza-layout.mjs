export const PLAZA = 'prontera_plaza';
export const TILE = 64;
export const CELL = TILE / 2;
export const BUILT_INS = [
 ['vendor','礦石商人',475,584,3], ['armory','武器商人',362,720,3],
 ['smith','鐵匠',652,408,3], ['jeweler','珠寶商',560,496,3],
 ['captain','遠征隊長',141,378,0], ['chronicle','事蹟記錄員',-153,384,6],
 ['petkeeper','寵物管理員',-250,352,6], ['festival','節慶主辦人',377,135,0],
 ['presets','配置管理卡普拉',-362,720,5], ['stylist','造型師',-475,584,5],
 ['librarian','圖書管理員',-211,910,0], ['postman','郵差',211,910,0],
 ['tower','無盡塔守衛',-652,408,7], ['event','競技場 NPC',-6,470,0],
];
const builtIn = new Set(BUILT_INS.map(row=>row[0]));
export const emptyLayout = () => ({version:1,map:PLAZA,overrides:{},npcs:[]});
const plain = x => x !== null && typeof x === 'object' && !Array.isArray(x);
const str = (x,max) => typeof x === 'string' && x.length <= max && !x.includes('\0');
function position(x) {
 if (!Number.isInteger(x.x)||!Number.isInteger(x.y)||Math.abs(x.x)>2048||Math.abs(x.y)>2048||
     !Number.isInteger(x.dir)||x.dir<0||x.dir>7) throw Error('座標必須為整數，朝向須為 0～7。');
 return {x:x.x,y:x.y,dir:x.dir};
}
export function readLayout(data, sprites, walkable) {
 if (!plain(data)||data.version!==1||data.map!==PLAZA||!plain(data.overrides)||
     !Array.isArray(data.npcs)||data.npcs.length>32) throw Error('主城配置格式不符，自訂 NPC 上限 32 個。');
 const out=emptyLayout(), used=new Set(builtIn);
 for (const [id,row] of Object.entries(data.overrides)) {
  if (!builtIn.has(id)||!plain(row)) throw Error('找不到可覆寫的原生 NPC：'+id);
  const original=BUILT_INS.find(r=>r[0]===id);
  const pos=position(row);
  if ((pos.x!==original[2]||pos.y!==original[3])&&walkable&&!walkable(pos.x,pos.y))
    throw Error(id+'：請把 NPC 放在可走區。');
  for (const [key,max] of [['name',50],['prompt',80],['intro',1500]]) {
   if (row[key]===undefined) continue;
   if (!str(row[key],max)) throw Error(id+'：文字太長或格式不正確。');
   if (row[key].trim()) pos[key]=row[key].trim();
  }
  out.overrides[id]=pos;
 }
 for (const row of data.npcs) {
  if (!plain(row)||typeof row.id!=='string'||!/^custom_[a-z0-9_]{1,30}$/.test(row.id)||used.has(row.id))
    throw Error('自訂 NPC 的 ID 不合法或重複。');
  if (typeof row.sprite!=='string'||!/^npc_[a-z0-9_]+$/.test(row.sprite)||(sprites&&!sprites.has(row.sprite)))
    throw Error(row.id+'：找不到 NPC 圖像。');
  if (!str(row.name,50)||!row.name.trim()||!str(row.prompt,80)||!str(row.dialogue,1500)||!row.dialogue.trim())
    throw Error(row.id+'：請填寫名稱及對話，並確認文字長度。');
  const pos=position(row);
  if (walkable&&!walkable(pos.x,pos.y)) throw Error(row.id+'：請把 NPC 放在可走區。');
  used.add(row.id);out.npcs.push({id:row.id,sprite:row.sprite,...pos,name:row.name.trim(),prompt:row.prompt.trim(),dialogue:row.dialogue.trim()});
 }
 return out;
}
export function mapFrame(map) {
 const [x,z]=map.center??[0,40], scale=TILE/map.zoom;
 return {w:map.width*TILE,h:map.height*TILE,cx:map.width*TILE/2+x*scale,cy:map.height*TILE/2-z*scale};
}
export function gridWalkable(map, mask, x, y) {
 const f=mapFrame(map),cw=map.collision.w,ch=map.collision.h;
 const a=Math.floor((f.cx+x)/CELL),b=Math.floor((f.cy+y)/CELL);
 return a>=0&&a<cw&&b>=0&&b<ch&&mask[b*cw+a]===1;
}
