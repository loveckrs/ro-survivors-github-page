// Handset-only backpack and album layout; keep the native filters and item actions.
const css=`
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag{
  --ro-bag-row:clamp(22px,min((100vw - 56px) / 7,(92dvh - 188px) / 6),51px);
  --ro-bag-gap:3px;
}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag>.panel-window{height:auto;max-height:96dvh}
#charpanel.ro-char-sheet.ro-cp-mode-bag .panel-window>.panel-body{flex:0 1 auto}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag .panel-body>:is(#cp-tab-inv,#cp-tab-cards):not(.hidden){display:flex;flex-direction:column;flex:0 1 auto;overflow:hidden}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-tab-inv,#cp-tab-cards)>.browse-layout{display:flex;flex-direction:column;min-height:0;gap:0}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout>.inv-box{display:flex;flex-direction:column;min-height:0;min-width:0;padding:4px;overflow:hidden}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout>.inv-box>.box-title{margin:0 0 3px;font-size:11px}
#charpanel.ro-char-sheet.ro-cp-mode-bag #cp-tab-cards .browse-layout>.inv-box>.box-title{display:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout :is(.inv-filters,.inv-sort){flex:none;margin:0 0 4px;gap:3px}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout :is(.inv-chip,.inv-mine,.inv-sort-label){font-size:clamp(9px,2.65vw,11px);line-height:1.2}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout .inv-chip{padding:3px 5px;min-height:22px}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards){
  display:grid;grid-template-columns:repeat(7,minmax(0,1fr));grid-auto-rows:var(--ro-bag-row);
  flex:0 1 auto;min-height:0;height:calc(var(--ro-bag-row)*6 + var(--ro-bag-gap)*5);gap:var(--ro-bag-gap);
  align-content:start;overflow:hidden auto;overscroll-behavior:contain;touch-action:pan-y;
}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards)>.item-cell{
  box-sizing:border-box;min-width:0;width:100%;height:100%;aspect-ratio:auto;padding:0;border-radius:6px;overflow:hidden;
}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards)>.item-cell img{max-width:82%;max-height:85%;object-fit:contain}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards) .new-tag{right:0;top:0}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-cp-sub{height:auto;max-height:min(78dvh,570px)}
#charpanel.ro-char-sheet #cp-ro-bag-shade .browse-detail{min-height:0;margin:0}
#charpanel.ro-char-sheet #cp-ro-bag-shade .browse-detail>.box-title{display:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-empty-slot{box-sizing:border-box;min-width:0;min-height:0;border:1px solid var(--ro-line);border-radius:6px;background:var(--ro-panel-2);pointer-events:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-empty-note{position:absolute;width:1px;height:1px;margin:-1px;padding:0;overflow:hidden;clip-path:inset(50%);white-space:nowrap}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag{--ro-bag-row:clamp(21px,min((100vw - 56px) / 7,(94dvh - 250px) / 6),51px)}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag>.panel-window{height:min(96dvh,calc(var(--ro-bag-row)*6 + var(--ro-bag-gap)*5 + 211px + var(--ro-cp-bottom,8px)))}
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag .panel-window>.panel-body,
#charpanel.ro-char-sheet.ro-cp-bag-nav.ro-cp-mode-bag .panel-body>:is(#cp-tab-inv,#cp-tab-cards):not(.hidden),
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-tab-inv,#cp-tab-cards)>.browse-layout,
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout>.inv-box{flex:1 1 auto}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards){margin-top:auto}
#charpanel.ro-char-sheet #cp-kafra{display:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-filter-row{display:flex;align-items:center;flex:none;gap:4px;min-height:25px;padding:0 3px}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-filter-row #cp-kafra{display:block;min-width:0;max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:#294b7b;font-size:clamp(9px,2.65vw,11px);font-weight:700;font-variant-numeric:tabular-nums}
#charpanel.ro-char-sheet.ro-cp-mode-bag #cp-tab-inv .browse-layout>.inv-box>.box-title{display:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-options{display:flex;align-items:center;flex-wrap:wrap;gap:3px;margin-bottom:4px}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-options .inv-sort{margin:0;min-height:0}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-options label{white-space:nowrap}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-select{max-width:130px;height:24px;border:1px solid var(--ro-line);border-radius:6px;background:var(--ro-panel);color:var(--ro-text);font:inherit;padding:1px 3px}

#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-tab-inv,#cp-tab-cards)>.browse-layout{width:100%;align-items:stretch}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout>.inv-box{box-sizing:border-box;width:100%;padding:5px;background:linear-gradient(180deg,#f6f9fe,#e9effa);border-color:#c0cde4;border-radius:10px}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout :is(.inv-chip,.inv-mine){font-size:clamp(9px,2.6vw,11px)}
#charpanel.ro-char-sheet.ro-cp-mode-bag .browse-layout .inv-chip{min-height:24px;border-radius:6px}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-options{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:5px;margin:2px 0 4px}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-options>.inv-sort{display:block;margin:0;min-width:0}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(.ro-bag-options,.ro-bag-options>.inv-sort,.ro-bag-flags)[hidden],
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-options>.inv-sort.hidden{display:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-flags{display:flex;align-items:center;gap:clamp(4px,2vw,12px);min-height:25px;flex:none;padding:0}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-flags label{display:flex;align-items:center;gap:4px;margin:0;white-space:nowrap}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-flags input{width:14px;height:14px;margin:0;accent-color:#4968a5}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-menu{position:relative;min-width:0}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-menu>summary{display:flex;align-items:center;justify-content:space-between;gap:4px;min-height:29px;padding:2px 7px;border:1px solid #bac9e3;border-radius:7px;background:linear-gradient(#fff,#e7eefc);color:#2d4673;box-sizing:border-box;font-size:11px;list-style:none;cursor:pointer}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-menu>summary::-webkit-details-marker{display:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-menu>summary span{white-space:nowrap}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-menu>summary b{margin-left:auto;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-menu>summary::after{content:"";width:5px;height:5px;flex:none;margin:0 2px 3px;transform:rotate(45deg);border:solid #4a6496;border-width:0 1.5px 1.5px 0}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-menu[open]>summary{border-color:#728fc6;background:#dfebff}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-menu[open]>summary::after{transform:rotate(225deg);margin-top:5px}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-menu-list{position:absolute;z-index:8;inset:calc(100% + 3px) 0 auto;max-height:min(180px,38dvh);overflow:auto;overscroll-behavior:contain;padding:3px;border:1px solid #a9bcdf;border-radius:8px;background:#f8fbff;box-shadow:0 6px 18px #263d6538}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-menu-list button{display:flex;justify-content:space-between;align-items:center;width:100%;min-height:28px;padding:2px 7px;border:0;border-radius:4px;background:none;color:#2d4673;font:inherit;font-size:12px;text-align:left;cursor:pointer}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-menu-list button[aria-pressed=true]{background:#dce8ff;font-weight:bold;color:#28497c}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-menu-list button:disabled{opacity:.48;cursor:default}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(.ro-bag-menu summary,.ro-bag-menu-list button):focus-visible{outline:2px solid #4e6da8;outline-offset:-2px}
#charpanel.ro-char-sheet.ro-cp-mode-bag #cp-cards{--ro-bag-card-row:calc(var(--ro-bag-row) + 1px);grid-auto-rows:var(--ro-bag-card-row);height:calc(var(--ro-bag-card-row)*7 + var(--ro-bag-gap)*6)}
#charpanel.ro-char-sheet.ro-cp-mode-bag #cp-cards>.card-cell img{width:calc(100% - 4px);height:calc(100% - 4px);max-width:none;max-height:none;object-fit:contain}
#charpanel.ro-char-sheet.ro-cp-mode-bag #cp-cards>.card-cell .qty{right:1px;bottom:1px;padding:0 2px;border-radius:3px;background:#233c66d9;font-size:9px}
@media(max-height:455px){#charpanel.ro-char-sheet.ro-cp-mode-bag #cp-cards{--ro-bag-card-row:var(--ro-bag-row)}}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards)>.item-cell:is(:hover,.sel){transform:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards)>.item-cell.sel{border-color:#5278be;box-shadow:inset 0 0 0 2px #5278be}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inventory,#cp-cards)>.item-cell:focus-visible{outline:2px solid #38558e;outline-offset:-3px}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra{margin-left:auto;min-width:0;max-width:100%;--ro-kafra-line:17px}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra>summary,
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra[open]>summary{position:relative;min-height:23px;padding:0 3px;gap:3px;border:0;border-radius:0;background:none;color:#294b7b}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra>summary #cp-kafra{padding:0;margin:0;border:0;background:none;box-shadow:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra>summary::after,
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra[open]>summary::after{content:"▼";width:auto;height:auto;margin:0;border:0;transform:none;font-size:8px;line-height:1}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra[open]>summary::after{content:"▲"}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra[open]{z-index:9}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra[open]::before{content:"";position:absolute;inset:0 0 calc(-1 * var(--ro-kafra-line));border-radius:5px;background:#eff4fd;pointer-events:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra>#cp-ro-kafra-more{box-sizing:border-box;inset:100% 0 auto;height:var(--ro-kafra-line);min-height:0;padding:0 3px;border:0;border-radius:0;background:none;box-shadow:none;line-height:15px;white-space:nowrap;text-align:left;overflow:hidden;text-overflow:ellipsis;color:#294b7b;font-size:clamp(9px,2.65vw,11px)}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra>summary #cp-kafra,#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra>#cp-ro-kafra-more{font-family:inherit;font-size:clamp(9px,2.65vw,11px);font-weight:700;line-height:15px;letter-spacing:normal;font-variant-numeric:tabular-nums;white-space:pre}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inv-filters,#cp-card-filters){gap:3px}
#charpanel.ro-char-sheet.ro-cp-mode-bag :is(#cp-inv-filters,#cp-card-filters)>.inv-chip{flex:1 0 auto;min-height:29px;padding:3px clamp(2px,0.85vw,4px);font-size:clamp(10px,2.85vw,12px);line-height:1.15;white-space:nowrap}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-options{display:flex;flex-wrap:wrap;gap:5px}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-options .ro-bag-menu>summary{min-height:23px;padding:1px 5px;gap:5px;font-size:clamp(9px,2.52vw,10px)}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra>summary #cp-kafra.ro-kafra-zh,#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra>#cp-ro-kafra-more.ro-kafra-zh{display:grid;grid-template-columns:5.2em auto minmax(0,1fr);align-items:center}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra:not([open])>#cp-ro-kafra-more{display:none}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra .ro-kafra-zh>span:last-child{overflow:hidden;text-overflow:ellipsis}
#charpanel.ro-char-sheet.ro-cp-mode-bag .ro-bag-kafra .ro-kafra-zh>span:nth-child(2){white-space:pre}

#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-cp-sub{box-sizing:border-box;width:min(calc(100vw - max(28px,env(safe-area-inset-left) + env(safe-area-inset-right) + 12px)),420px);height:min(430px,82dvh);max-height:min(430px,82dvh);border-radius:15px;background:#f1f5fc;box-shadow:0 9px 28px #13264d52}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-cp-head{box-sizing:border-box;min-height:39px;padding:4px 10px;font-size:13px}
#charpanel.ro-char-sheet #cp-ro-bag-shade #cp-ro-bag-label{flex:1;text-align:left}
#charpanel.ro-char-sheet #cp-ro-bag-body{padding:9px 10px 10px;scrollbar-gutter:auto}
#charpanel.ro-char-sheet #cp-ro-bag-shade .browse-detail{box-sizing:border-box;min-width:0;padding:0;border:0;background:none;box-shadow:none}
#charpanel.ro-char-sheet #cp-ro-bag-shade .browse-detail>.eq-item{display:grid;gap:7px;margin:0;padding:0;border:0;background:none}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-hero{display:grid;grid-template-columns:auto minmax(0,1fr);align-items:center;gap:10px;min-width:0;padding:8px;background:linear-gradient(110deg,#e8f0ff,#f9fbff);border:1px solid #cbd8ee;border-radius:11px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-hero .big{box-sizing:border-box;width:49px;height:49px;object-fit:contain;padding:7px;border:1px solid #bac9e5;border-radius:9px;background:#f7faff;image-rendering:pixelated}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-hero .card-art{width:45px;height:58px;object-fit:contain;image-rendering:pixelated}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-copy{min-width:0}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-copy .eq-name{display:flex;align-items:center;flex-wrap:wrap;gap:3px 6px;font-size:clamp(13px,3.75vw,16px);line-height:1.25;margin:0 0 4px;overflow-wrap:anywhere}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-copy>.muted{font-size:11px;line-height:1.3}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-copy .untradable-tag{vertical-align:middle}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content{display:grid;gap:6px;min-width:0;font-size:clamp(11px,3.3vw,13px);line-height:1.4;overflow-wrap:anywhere}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content:empty{display:none}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-block{box-sizing:border-box;min-width:0;padding:6px 8px;border:1px solid #d3dff2;border-radius:8px;background:#fbfcff}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-block>.ro-bag-detail-subtitle{display:block;margin-bottom:3px;font-size:10px;line-height:1.2;font-weight:800;color:#496598}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content .bon-list{margin:0;padding-left:1.2em;line-height:1.4}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content .bon-list li+li{margin-top:1px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content :is(.worn-note,.safe-note,.error){margin:0}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content .card-slots{margin:2px 0;gap:5px}
#charpanel.ro-char-sheet #cp-ro-bag-shade #cp-ro-bag-foot{padding:7px 10px;border-top:1px solid #d0dbed;background:#eaf0fa}
#charpanel.ro-char-sheet #cp-ro-bag-shade:not(:has(#cp-inv-detail:not([hidden]))) #cp-ro-bag-foot{display:none}
#charpanel.ro-char-sheet #cp-ro-bag-shade #cp-ro-bag-foot .btn-row{display:flex;justify-content:flex-end;flex-wrap:wrap;width:100%;gap:5px;margin:0;padding:0}
#charpanel.ro-char-sheet #cp-ro-bag-shade #cp-ro-bag-foot .ro-btn{flex:1 1 auto;min-height:32px;min-width:0;padding:4px 7px;border-radius:7px;font-size:clamp(10px,3vw,12px);white-space:nowrap}
#charpanel.ro-char-sheet #cp-ro-bag-shade #cp-inv-sockets:focus-visible{outline:2px solid #5278be;outline-offset:2px;border-radius:4px}
#charpanel.ro-char-sheet #cp-ro-bag-shade #cp-ro-bag-foot #cp-discard{background:linear-gradient(#fff8f7,#f7e8e7);border-color:#dcc0c0;color:#814648}
#charpanel.ro-char-sheet #cp-ro-bag-body{padding:7px 9px;overflow:hidden;scrollbar-width:none}
#charpanel.ro-char-sheet #cp-ro-bag-body.ro-bag-detail-overflow{overflow-y:auto}
#charpanel.ro-char-sheet #cp-ro-bag-body::-webkit-scrollbar{display:none}
#charpanel.ro-char-sheet #cp-ro-bag-shade .browse-detail>.eq-item{gap:5px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-hero{gap:8px;padding:6px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-hero .big{width:43px;height:43px;padding:6px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content{gap:5px;line-height:1.32}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-block{padding:5px 7px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content .bon-list{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:2px 9px;padding:0;line-height:1.3}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content .bon-list li{min-width:0;margin:0;list-style:none}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content .bon-list li:not(.bon-card)::before{content:"•";margin-right:4px;color:#5675aa}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content .bon-list .bon-card{display:flex;align-items:flex-start;gap:3px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content .bon-list .bon-card img{flex:none;width:12px;height:14px;object-fit:contain;margin:0}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content .base-stats{margin:0 0 3px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-sockets{display:grid;grid-template-columns:auto minmax(0,1fr);align-items:center;gap:2px 7px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-sockets>.ro-bag-detail-subtitle{grid-column:1 / -1;margin-bottom:1px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-sockets .card-slots{display:flex;flex-wrap:wrap;gap:3px;margin:0;max-width:132px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-sockets .card-slot{box-sizing:border-box;width:24px;height:29px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-sockets .card-slot img{width:100%;height:100%;object-fit:contain}
@media (max-height:455px) and (min-width:540px){
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content .bon-list{grid-template-columns:repeat(3,minmax(0,1fr));gap:1px 7px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-hero .big{width:38px;height:38px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-hero .card-art{width:37px;height:46px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content{font-size:11px}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content:has(.ro-bag-detail-stats):has(.ro-bag-detail-sockets){grid-template-columns:minmax(0,1fr) minmax(95px,.33fr);align-items:start}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content:has(.ro-bag-detail-stats):has(.ro-bag-detail-sockets)>:not(.ro-bag-detail-stats):not(.ro-bag-detail-sockets){grid-column:1 / -1}
#charpanel.ro-char-sheet #cp-ro-bag-shade .ro-bag-detail-content:has(.ro-bag-detail-stats) .ro-bag-detail-sockets{display:flex;flex-direction:column;align-items:flex-start}
}
`;
function roBagDetailFit(){
  const body=Se("cp-ro-bag-body"),detail=body?.querySelector(".browse-detail:not([hidden])");
  if(!detail||!body.clientHeight||Se("cp-ro-bag-shade").classList.contains("hidden"))return;
  body.classList.remove("ro-bag-detail-overflow");detail.style.zoom="1";
  const style=getComputedStyle(body),room=body.clientHeight-parseFloat(style.paddingTop)-parseFloat(style.paddingBottom);
  const size=()=>detail.getBoundingClientRect().height;
  if(size()>room){
    detail.style.zoom=String(Math.max(.72,(room-1)/size()));
    if(size()>room+1)body.classList.add("ro-bag-detail-overflow");
  }
}
function roBagDetailLayout(detail){
  const item=detail.querySelector(":scope > .eq-item"),info=item?.querySelector(":scope > .eq-info");
  if(!info||item.querySelector(".ro-bag-detail-hero"))return;
  const make=(tag,cls)=>{const el=document.createElement(tag);el.className=cls;return el;};
  const name=info.querySelector(":scope > .eq-name"),pic=item.querySelector(":scope > img");
  if(!name||!pic)return;
  const hero=make("div","ro-bag-detail-hero"),copy=make("div","ro-bag-detail-copy"),actions=info.querySelector(":scope > .btn-row");
  hero.append(pic,copy);copy.append(name);
  for(const bit of info.querySelectorAll(":scope > span.muted,:scope > .untradable-tag"))copy.append(bit);
  pic.alt="";
  item.prepend(hero);info.classList.add("ro-bag-detail-content");
  const group=(nodes,title,variant="")=>{
    if(!nodes.length)return;
    const block=make("div","ro-bag-detail-block"+(variant?" "+variant:""));
    nodes[0].before(block);
    if(title){const key=make("span","ro-bag-detail-subtitle");key.textContent=title;block.append(key);}
    block.append(...nodes);
  };
  group([...info.querySelectorAll(":scope > .base-stats,:scope > .bon-list")],S("Atributos","Attributes","屬性效果","Atributos","効果"),"ro-bag-detail-stats");
  const slots=info.querySelector(":scope > .card-slots");
  if(slots?.id==="cp-inv-sockets"){
    slots.tabIndex=0;slots.setAttribute("role","button");slots.setAttribute("aria-label",d("Añadir cartas"));
    slots.onkeydown=event=>{if(event.key==="Enter"||event.key===" "){event.preventDefault();slots.click();}};
  }
  if(slots)group([slots,...(slots.nextElementSibling?.classList.contains("muted")?[slots.nextElementSibling]:[])],S("Ranuras","Card slots","卡片插槽","Encaixes","カードスロット"),"ro-bag-detail-sockets");
  const rest=[...info.children].filter(el=>el!==actions&&!el.matches(".ro-bag-detail-block,.safe-note,.worn-note,.error"));
  if(rest.length)group(rest,"");
  for(const node of [...info.childNodes])if(node.nodeType===3&&!node.textContent.trim())node.remove();
}
function roBagDetailActions(row){
  const foot=Se("cp-ro-bag-foot");foot.replaceChildren();if(row)foot.append(row);
}
function roBagMenu(id,label,options,current,choose){
  const picked=options.find(entry=>String(entry[0])===String(current))??options[0];
  const host=Se(id);
  const make=(tag,cls,label)=>{const node=document.createElement(tag);if(cls)node.className=cls;if(label!=null)node.textContent=label;return node;};
  const details=make("details","ro-bag-menu"),summary=make("summary"),list=make("div","ro-bag-menu-list");
  summary.append(make("span","",label),make("b","",picked[1]));
  details.append(summary,list);
  for(const [value,caption,disabled] of options){
    const selected=String(value)===String(current);
    const button=make("button","",caption);button.type="button";button.disabled=!!disabled;button.dataset.value=value;
    button.setAttribute("aria-pressed",String(selected));
    if(selected)button.append(make("span","","✓"));
    button.onclick=()=>{choose(value);Se(id).querySelector("summary")?.focus({preventScroll:true});};
    list.append(button);
  }
  summary.onclick=()=>{for(const el of host.closest("#charpanel").querySelectorAll(".ro-bag-menu[open]"))if(el!==details)el.open=false;};
  host.replaceChildren(details);
}
function roBagBalance(){
  const value=Ho(),k=Se("cp-kafra"),fmt=n=>n.toLocaleString(d("es-ES"));
  const label=S("Puntos Kafra","Kafra Points","卡普拉點數","Pontos Kafra","カプラポイント");
  const tradable=I7(value),separator=S(": ",": ","：",": ","：");
  const line=(el,caption,n)=>{
    el.classList.toggle("ro-kafra-zh",Be.lang==="zh-TW");
    const spans=[caption,separator,fmt(n)].map(text=>{
      const span=document.createElement("span");span.textContent=text;return span;
    });
    el.replaceChildren(...spans);
  };
  line(k,label,value);k.title=k.textContent;
  line(Se("cp-ro-kafra-more"),S("Comerciables","Tradable","可交易點數","Negociáveis","取引可能"),tradable);
}
function roBagFillSlots(grid){
  const notice=grid.querySelector(":scope > .empty-note");
  let status=grid.previousElementSibling;
  if(!status?.classList.contains("ro-bag-empty-note")){
    status=document.createElement("div");
    status.className="ro-bag-empty-note";
    status.setAttribute("role","status");
    grid.before(status);
  }
  status.textContent=notice?.textContent??"";
  status.hidden=!notice;
  notice?.remove();
  const itemCount=grid.childElementCount;
  const total=Math.max(grid.id==="cp-cards"?49:42,Math.ceil(itemCount/7)*7);
  const slots=document.createDocumentFragment();
  for(let i=itemCount;i<total;i++){
    const slot=document.createElement("span");
    slot.className="ro-bag-empty-slot";
    slot.setAttribute("aria-hidden","true");
    slots.append(slot);
  }
  grid.append(slots);
}
module.exports=function bagSheet(source){
  function edit(s,a,b){if(s.split(a).length!==2)throw Error("Handset bag sheet anchor: "+a);return s.replace(a,()=>b);}
  const start=source.indexOf("function roCharPhonePanel("),end=source.indexOf("const roCharHandset=",start);
  if(start<0||end<0)throw Error("Handset character controller missing");
  let b=source.slice(start,end);
  b=edit(b,'let _=null,F=null;','let _=null,F=null;const roBagOpen=id=>{if(!roBagMode)return;po();const detail=Se(id);for(const pane of Se("cp-ro-bag-body").children)pane.hidden=pane!==detail;roCharView.open("bag",S("Detalle","Item details","詳細資訊","Detalhes","詳細"),Se(id==="cp-card-detail"?"cp-cards":"cp-inventory").querySelector(".item-cell.sel"));roBagDetailFit();};');
  b=edit(b,'F=Number(xe.dataset.ore),J()','F=Number(xe.dataset.ore),J(),roBagOpen("cp-inv-detail")');
  b=edit(b,'_=xe.dataset.uid,M(_)&&z(),J()','_=xe.dataset.uid,M(_)&&z(),J(),roBagOpen("cp-inv-detail")');
  b=edit(b,'oe=Number(Pe.dataset.card),ht()','oe=Number(Pe.dataset.card),ht(),roBagOpen("cp-card-detail")');
  for(const [marker,endMarker,expr] of [['data-ore="${xe}"','</div>','kt(xe)'],['data-uid="${xe.uid}"','</div>','l(xe)'],['data-card="${Pe}"','</div>','jt(Pe)']]){
    const i=b.indexOf(marker),begin=b.lastIndexOf('<div class=',i),end=b.indexOf(endMarker,i);
    if(i<0||begin<0||end<0)throw Error("Missing item cell "+marker);
    b=b.slice(0,begin)+'<button type="button" title="${ot('+expr+').replace(/"/g,\"&quot;\")}" '+b.slice(begin+5,end)+'</button>'+b.slice(end+6);
  }
  b=edit(b,'J5(t,P.uid),F4(P.uid),_=null,n(),Ja()','J5(t,P.uid),F4(P.uid),_=null,roCharView.closeBag(),n(),Ja()');
  b=edit(b,'}),V();return','}),V();if(roBagMode)roBagFillSlots(I);return');
  b=edit(b,'</div>\x60,ne()},ne=', '</div>\x60,ne();if(roBagMode)roBagFillSlots(I)},ne=');
  b=edit(b,';const pe=Se("cp-card-detail")',';if(roBagMode)roBagFillSlots(ae);const pe=Se("cp-card-detail")');
  for(const suffix of [' <small>${At}</small>',' <small>${ha.length}</small>',' <small>${Je}</small>'])b=edit(b,suffix,'');
  b=edit(b,'Se("cp-kafra").innerHTML=Xc(Ho(),xe=>xe.toLocaleString(d("es-ES")))','roBagBalance()');
  b=edit(b,'const At=Pe.filter(Ma=>Je(xe,Ma)).length;return`<button','return`<button');
  b=edit(b,'${At||xe.id==="all"?"":" disabled"}','');
  b=edit(b,'const Je=I.filter(Ye=>P(Pe,Ye.id)).length;return`<button','return`<button');
  b=edit(b,'${Je||Pe.id==="all"?"":" disabled"}','');
  const sortStart=b.indexOf('const mt=Se("cp-inv-sort");'),sortEnd=b.indexOf('if(jn){I.innerHTML=',sortStart);
  if(sortStart<0||sortEnd<0)throw Error("Missing sort or tier controls");
  b=b.slice(0,sortStart)+"const mt=Se(\"cp-inv-sort\"),Pn=Se(\"cp-inv-tier\"),flags=Se(\"cp-ro-bag-flags\");\nmt.parentElement.hidden=flags.hidden=jn;\nif(!jn){\n  const sortLabel=d(\"Ordenar\"),tierLabel=S(\"Tier\",\"Tier\",\"階級\",\"Tier\",\"ティア\");\n  roBagMenu(\"cp-inv-sort\",sortLabel,TG.map(xe=>[xe.id,d(xe.name)]),zd,value=>{zd=value;J();});\n  Pn.classList.toggle(\"hidden\",le.length<2);\n  if(le.length>1)roBagMenu(\"cp-inv-tier\",tierLabel,[[0,d(\"Todo\")],...le.map(At=>[At,\"T\"+At,!Ge.some(ri=>pe.get(ri.uid)===At)])],pi,value=>{pi=value;J();});\n  flags.innerHTML=`<label class=\"inv-mine${Z?\"\":\" off\"}\"><input type=\"checkbox\" id=\"cp-only-new\"${ae?\" checked\":\"\"}${Z?\"\":\" disabled\"}> ${d(\"Solo lo nuevo\")}</label>`;\n  if(bl)flags.prepend(bl.closest(\"label\"));\n  Se(\"cp-only-new\").onchange=event=>{t$=event.currentTarget.checked;J();};\n}\n"+b.slice(sortEnd);
  b=edit(b,"const V=()=>{const I=Se(\"cp-inv-detail\")","const V=()=>{roBagDetailActions();const I=Se(\"cp-inv-detail\")");
  b=edit(b,"ne=()=>{var $t;const I=Se(\"cp-inv-detail\")","ne=()=>{var $t;const roActionFocus=Se(\"cp-ro-bag-foot\").contains(document.activeElement)?document.activeElement.id:\"\";roBagDetailActions();const I=Se(\"cp-inv-detail\")");
  b=edit(b,";const Ge=document.getElementById(\"cp-chatlink\")",";roBagDetailLayout(I);const Ge=document.getElementById(\"cp-chatlink\")");
  b=edit(b,"roCharView.closeBag(),n(),Ja()}))};let oe=null","roCharView.closeBag(),n(),Ja()}));roBagDetailActions(I.querySelector(\".btn-row\"));roBagDetailFit();if(roActionFocus)Se(roActionFocus)?.focus({preventScroll:true});};let oe=null");
  b=edit(b,"</div></div>`;return}I.innerHTML=","</div></div>`;roBagDetailLayout(I);return}I.innerHTML=");
  b=edit(b,"</div></div>`},J=()=>{roBagBalance();","</div></div>`;roBagDetailLayout(I)},J=()=>{roBagBalance();");
  b=edit(b,"</div></div>`});let Me=null","</div></div>`;roBagDetailLayout(pe)});let Me=null");
  b=edit(b,"${P.cards.length&&!Z?`<button class=\"ro-btn small\" id=\"cp-inv-cards\">${d(\"Cartas\")}</button>`:\"\"}","");
  b=edit(b,"const Pe=document.getElementById(\"cp-inv-cards\");Pe&&(Pe.onclick=()=>O(P.uid));","");
  source=source.slice(0,start)+b+source.slice(end);
  source=edit(source,'  const work=equip.querySelector(".eq-work");create("equip").append(work);',
    '  const work=equip.querySelector(".eq-work");create("equip").append(work);\n  const bag=create("bag");bag.append(Se("cp-inv-detail"),Se("cp-card-detail"));\n  new ResizeObserver(roBagDetailFit).observe(bag);\n  const bagOptions=node("div","ro-bag-options");Se("cp-inv-sort").before(bagOptions);bagOptions.append(Se("cp-inv-sort"),Se("cp-inv-tier"));\n  const flags=node("div","ro-bag-flags","cp-ro-bag-flags"),filters=node("div","ro-bag-filter-row");bagOptions.after(filters);const kafraMenu=node("details","ro-bag-menu ro-bag-kafra","cp-ro-kafra-menu"),kafraToggle=node("summary"),kafraMore=node("div","ro-bag-menu-list","cp-ro-kafra-more");\n  kafraToggle.append(Se("cp-kafra"));kafraMenu.append(kafraToggle,kafraMore);filters.append(flags,kafraMenu);\n  kafraToggle.onclick=()=>{for(const menu of cp.querySelectorAll(".ro-bag-menu[open]"))if(menu!==kafraMenu)menu.open=false;};\n  cp.addEventListener("pointerdown",event=>{for(const menu of cp.querySelectorAll(".ro-bag-menu[open]"))if(!menu.contains(event.target))menu.open=false;});\n  cp.addEventListener("keydown",event=>{if(event.key!=="Escape")return;const menu=cp.querySelector(".ro-bag-menu[open]");if(!menu)return;menu.open=false;event.preventDefault();event.stopPropagation();menu.querySelector("summary").focus({preventScroll:true});});\n  const bagStyle=node("style");bagStyle.textContent='+JSON.stringify(css)+';document.head.append(bagStyle);');
  source=edit(source,'function roCharMount() {',roBagDetailFit.toString()+'\n'+roBagDetailLayout.toString()+'\n'+roBagDetailActions.toString()+'\n'+roBagMenu.toString()+'\n'+roBagBalance.toString()+'\n'+roBagFillSlots.toString()+'\nfunction roCharMount() {');
  source=edit(source,'for(const key of ["equip","stats"])Se','for(const key of ["equip","stats","bag"])Se');
  source=edit(source,'for(const key of ["stats","equip"])if','for(const key of ["bag","stats","equip"])if');
  source=edit(source,'for(const key of ["equip","stats"]){','for(const key of ["equip","stats","bag"]){');
  source=edit(source,'    else if(key==="equip")cp.querySelector(".equip-slot.sel")?.focus();','    else if(key==="equip")cp.querySelector(".equip-slot.sel")?.focus();\n    else if(key==="bag")cp.querySelector(".tab:not(.hidden) .item-cell.sel")?.focus();');
  source=edit(source,'const hideAll=()=>{roCharHideStatPreview();','const hideAll=()=>{roCharHideStatPreview();Se("cp-ro-kafra-menu").open=false;');
  source=edit(source,'return {open,hideAll,openSlot:', 'return {open,hideAll,closeBag:()=>{if(!hidden(Se("cp-ro-bag-shade")))dismiss("bag");},openSlot:');
  return source;
};
