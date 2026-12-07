import assert from 'node:assert/strict';
import {mkdtemp,mkdir,cp,readFile,writeFile,readdir,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join,dirname} from 'node:path';
import {fileURLToPath} from 'node:url';
import {test} from 'node:test';
import {startEditor} from './map-editor.mjs';
import {gridWalkable,mapFrame} from '../ro-survivors-frontend-2026-12-02/build/plaza-layout.mjs';

test('editor saves valid NPC data, protects invalid or stale changes, and backs up',async()=>{
 const base=fileURLToPath(new URL('../',import.meta.url));
 const root=await mkdtemp(join(tmpdir(),'ro-map-editor-test-'));
 const web='ro-survivors-frontend-2026-12-02';
 let server;
 try{
  const layout=join(root,web,'plaza-npcs.json');
  const files=['tools/map-editor.html','tools/map-editor-ui.mjs',web+'/build/plaza-layout.mjs',web+'/assets/manifest.json',
   web+'/assets/maps/prontera_plaza/map.json',web+'/assets/maps/prontera_plaza/walk.bin',web+'/assets/maps/prontera_plaza/minimap.png','backend/solo_drop_catalog.json'];
  for(const f of files){await mkdir(dirname(join(root,f)),{recursive:true});await cp(join(base,f),join(root,f));}
  const before='{"version":1,"map":"prontera_plaza","overrides":{},"npcs":[]}\n';
  await writeFile(layout,before);
  server=await startEditor(root,0,join(root,'backups'));const origin='http://127.0.0.1:'+server.address().port;
  const read=async p=>await(await fetch(origin+p)).json();
  const data=await read('/api/index');assert(data.maps.includes('prontera_plaza'));assert(Object.keys(data.monsters.stages).length>0);
  const map=await read('/map/prontera_plaza/map.json');
  const mask=new Uint8Array(await(await fetch(origin+'/map/prontera_plaza/walk.bin')).arrayBuffer());
  const i=mask.indexOf(1),frame=mapFrame(map);
  const x=(i%map.collision.w+.5)*32-frame.cx, y=(Math.floor(i/map.collision.w)+.5)*32-frame.cy;
  assert(gridWalkable(map,mask,x,y));assert(!gridWalkable(map,mask,-2048,-2048));
  const initial=await read('/api/plaza');
  const save=(data,revision=initial.revision,source=origin)=>fetch(origin+'/api/plaza',{method:'PUT',headers:{Origin:source,'Content-Type':'application/json'},body:JSON.stringify({data,revision})});
  initial.data.npcs.push({id:'custom_test',sprite:'npc_guard',x,y,dir:3,name:'嚮導',prompt:'交談',dialogue:'<b>只是文字</b>\n第二行'});
  assert.equal((await save(initial.data,initial.revision,'https://example.invalid')).status,403);
  const bad=structuredClone(initial.data);bad.npcs[0].x=-2048;bad.npcs[0].y=-2048;
  assert.equal((await save(bad)).status,400);assert.equal(await readFile(layout,'utf8'),before);
  const saved=await save(initial.data);assert.equal(saved.status,200);
  assert.equal(JSON.parse(await readFile(layout)).npcs[0].dialogue,'<b>只是文字</b>\n第二行');
  assert.equal((await save(initial.data)).status,409);
  const back=await readdir(join(root,'backups'));assert.equal(back.length,1);assert.equal(await readFile(join(root,'backups',back[0]),'utf8'),before);
 }finally{if(server){server.closeAllConnections();await new Promise(r=>server.close(r));}await rm(root,{recursive:true,force:true});}
});
