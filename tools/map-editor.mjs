import {createServer} from 'node:http';
import {readFile,writeFile,rename,mkdir,unlink} from 'node:fs/promises';
import {createHash,randomUUID} from 'node:crypto';
import {spawn} from 'node:child_process';
import {fileURLToPath,pathToFileURL} from 'node:url';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {PLAZA,readLayout,gridWalkable} from '../ro-survivors-frontend-2026-12-02/build/plaza-layout.mjs';

const repo=fileURLToPath(new URL('../',import.meta.url));
const webName='ro-survivors-frontend-2026-12-02';
const maxBody=128*1024;
const hash=b=>createHash('sha256').update(b).digest('hex');
function send(res,status,body,type='application/json') {
 res.writeHead(status,{'Content-Type':type,'Cache-Control':'no-store','X-Content-Type-Options':'nosniff',
  'Content-Security-Policy':"default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; object-src 'none'; frame-ancestors 'none'"});
 res.end(type==='application/json'?JSON.stringify(body):body);
}
export async function startEditor(root=repo,port=48735,backupRoot=join(tmpdir(),'ROSurvivors-MapEditor')) {
 const web=join(root,webName), config=join(web,'plaza-npcs.json');
 const get=async p=>JSON.parse(await readFile(p,'utf8'));
 const manifest=await get(join(web,'assets','manifest.json'));
 const maps=Object.keys(manifest.maps).filter(id=>/^[a-z0-9_]+$/.test(id));
 const sprites=Object.keys(manifest.sprites).filter(id=>/^npc_[a-z0-9_]+$/.test(id)).sort();
 const plaza=join(web,'assets','maps',PLAZA);
 const grid=await get(join(plaza,'map.json')),mask=await readFile(join(plaza,'walk.bin'));
 if (mask.length!==grid.collision.w*grid.collision.h) throw Error('主城碰撞資料長度不符。');
 const valid=row=>readLayout(row,new Set(sprites),(x,y)=>gridWalkable(grid,mask,x,y));
 let saving=false;
 const server=createServer(async(req,res)=>{
  const host='127.0.0.1:'+server.address().port, origin='http://'+host;
  if(req.headers.host!==host) return send(res,403,{error:'只允許本機編輯器。'});
  try {
   const {pathname}=new URL(req.url,origin);
   if(req.method==='GET'&&pathname==='/api/index'){
    return send(res,200,{maps,sprites,monsters:await get(join(root,'backend','solo_drop_catalog.json'))});
   }
   if(pathname==='/api/plaza') {
    if(req.method==='GET'){const raw=await readFile(config);return send(res,200,{data:valid(JSON.parse(raw)),revision:hash(raw)});}
    if(req.method!=='PUT')return send(res,405,{error:'不支援的方法。'});
    if(req.headers.origin!==origin||!/^application\/json(?:;|$)/i.test(req.headers['content-type']??''))
      return send(res,403,{error:'只能從本機編輯器存檔。'});
    if(saving) return send(res,409,{error:'已有存檔進行中，請重試。'});
    saving=true;
    try{
     let bytes=0;const chunks=[];for await(const chunk of req){bytes+=chunk.length;if(bytes>maxBody)return send(res,413,{error:'配置檔過大。'});chunks.push(chunk);}
     let request;
     try{request=JSON.parse(Buffer.concat(chunks));}
     catch{return send(res,400,{error:'JSON 格式不正確。'});}
     const old=await readFile(config);
     if(request?.revision!==hash(old))return send(res,409,{error:'另一個視窗已修改檔案，請重新讀取後再存。'});
     let data;try{data=valid(request.data);}catch(e){return send(res,400,{error:e.message});}
     const payload=JSON.stringify(data,null,2)+'\n';
     if(hash(payload)!==hash(old)){
      await mkdir(backupRoot,{recursive:true});
      await writeFile(join(backupRoot,'plaza-npcs-'+Date.now()+'-'+randomUUID()+'.json'),old,{flag:'wx'});
      const pending=config+'.'+randomUUID()+'.tmp';
      try{await writeFile(pending,payload,{flag:'wx'});await rename(pending,config);}finally{await unlink(pending).catch(()=>{});}
     }
     return send(res,200,{data,revision:hash(payload)});
    }finally{saving=false;}
   }
   if(req.method!=='GET')return send(res,405,{error:'不支援的方法。'});
   const fixed={
    '/':[join(root,'tools','map-editor.html'),'text/html; charset=utf-8'],
    '/editor.mjs':[join(root,'tools','map-editor-ui.mjs'),'text/javascript; charset=utf-8'],
    '/monster-names.mjs':[join(root,'tools','map-editor-monster-names.mjs'),'text/javascript; charset=utf-8'],
    '/plaza-layout.mjs':[join(web,'build','plaza-layout.mjs'),'text/javascript; charset=utf-8']
   };
   if(Object.hasOwn(fixed,pathname)){const [file,type]=fixed[pathname];return send(res,200,await readFile(file),type);}
   const match=/^\/map\/([a-z0-9_]+)\/(map\.json|minimap\.png|walk\.bin)$/.exec(pathname);
   if(match&&maps.includes(match[1])){
    const file=join(web,'assets','maps',match[1],match[2]);
    return send(res,200,await readFile(file),match[2].endsWith('.png')?'image/png':match[2].endsWith('.json')?'application/json; charset=utf-8':'application/octet-stream');
   }
   return send(res,404,{error:'找不到檔案。'});
  }catch(e){send(res,e.code==='ENOENT'?404:500,{error:e.code==='ENOENT'?'找不到需要的地圖檔案。':e.message});}
 });
 await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(port,'127.0.0.1',resolve);});
 return server;
}
if(process.argv[1]&&pathToFileURL(process.argv[1]).href===import.meta.url){
 try{
  const server=await startEditor(),url='http://127.0.0.1:'+server.address().port;
  console.log('RO Survivors 地圖編輯器：'+url+'\n關閉這個視窗即可停止編輯器。');
  if(process.platform==='win32')spawn('explorer.exe',[url],{stdio:'ignore',detached:true}).on('error',()=>{}).unref();
 }catch(e){console.error('無法啟動地圖編輯器：'+e.message);process.exitCode=1;}
}
