// Polish the existing handset appearance pane without touching desktop or wear rules.
const css=`
#charpanel.ro-char-sheet #cp-tab-cos .ro-appearance-categories{display:grid;grid-template-columns:minmax(0,1fr);gap:5px;padding:6px}
#charpanel.ro-char-sheet #cp-cos-filters{display:grid;grid-template-columns:repeat(3,minmax(0,1.16fr)) repeat(2,minmax(0,.76fr));gap:3px;width:100%;min-width:0}
#charpanel.ro-char-sheet #cp-cos-filters .inv-chip{box-sizing:border-box;min-width:0;min-height:30px;padding:3px 2px;font-size:clamp(9px,2.85vw,12px);line-height:1.2;white-space:nowrap;text-overflow:ellipsis;overflow:hidden}
#charpanel.ro-char-sheet #cp-tab-cos .ro-appearance-preview{grid-template-columns:clamp(92px,31vw,144px) minmax(0,1fr);column-gap:6px;row-gap:0;padding:6px}
#charpanel.ro-char-sheet #cp-tab-cos .ro-appearance-preview #cp-cos-avatar{height:clamp(105px,17.5dvh,145px);max-width:100%;background:none}
#charpanel.ro-char-sheet #cp-cos-detail{font-size:clamp(10px,2.9vw,12px);line-height:1.3;min-width:0;padding-block:0}
#charpanel.ro-char-sheet #cp-cos-detail .eq-name{margin:0 0 2px;font-size:clamp(12px,3.2vw,14px);line-height:1.2}
#charpanel.ro-char-sheet #cp-cos-detail .muted{font-size:inherit;line-height:1.3}
#charpanel.ro-char-sheet #cp-cos-detail .btn-row{margin:3px 0;gap:4px}
#charpanel.ro-char-sheet #cp-cos-detail .ro-btn{font-size:inherit;min-height:28px;padding:3px 8px}
`;
module.exports=function appearanceFit(source){
  const begin=source.indexOf('function roCharPhonePanel(a,e){'),end=source.indexOf('const roCharHandset=',begin);
  if(begin<0||end<0)throw Error("Missing handset character renderer");
  let body=source.slice(begin,end);
  function edit(a,b){if(body.split(a).length!==2)throw Error("Appearance fit anchor: "+a);body=body.replace(a,()=>b);}
  edit('document.head.append(style);\n    }\n    const categories=document.createElement("div");','style.textContent+='+JSON.stringify(css)+';document.head.append(style);\n    }\n    const categories=document.createElement("div");');
  edit('He.map(mt=>{const Pn=[...I].filter(vl=>_a[vl].slot===mt).length;return`<button class="inv-chip${mt===he?" active":""}" data-s="${mt}">${Q1(mt)} <small>${Pn}</small></button>`}).join("")',
       'He.map(mt=>`<button class="inv-chip${mt===he?" active":""}" data-s="${mt}">${Q1(mt)}</button>`).join("")');
  edit('pe.width/2,pe.height*.76,1.5)','pe.width/2,pe.height*.76,pe.id==="cp-cos-avatar"?1.85:1.5)');
  return source.slice(0,begin)+body+source.slice(end);
};
