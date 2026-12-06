// Keep the original character controller intact on desktop. A narrow PC window
// or touchscreen PC must not be enough to enable the phone layout.
const revisedStart='function LG(a,e){roCharMount();';
const originalStart='function LG(a,e){Se("cp-back")';
const nextController='const T1=a=>';

function originalController(source) {
  const from=source.indexOf(originalStart),to=source.indexOf(nextController,from);
  if(from<0||to<0)throw Error("Original desktop character panel not found");
  return source.slice(from,to);
}

function restrictToPhone(source,desktop) {
  if(!desktop.startsWith(originalStart)||!desktop.endsWith('gt("charpanel")}'))
    throw Error("Unexpected desktop character controller");
  const from=source.indexOf(revisedStart),to=source.indexOf(nextController,from);
  if(from<0||to<0||source.indexOf(revisedStart,from+1)!==-1)
    throw Error("Updated character panel anchor not unique");
  const mobile=source.slice(from,to).replace("function LG(","function roCharPhonePanel(");
  const stock=desktop.replace("function LG(","function roCharDesktopPanel(");
  const route=[
    'const roCharHandset=navigator.userAgentData?.mobile===true||/iPhone|iPod|Android.*Mobile/i.test(navigator.userAgent);',
    'function LG(a,e){return (roCharHandset?roCharPhonePanel:roCharDesktopPanel)(a,e)}'
  ].join("\n");
  return source.slice(0,from)+stock+"\n"+mobile+"\n"+route+"\n"+source.slice(to);
}
module.exports={originalController,restrictToPhone};
