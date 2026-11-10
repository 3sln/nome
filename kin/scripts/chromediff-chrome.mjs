// chromediff's Chrome arm: acceptance-chrome.mjs minus its metric probes, plus
// loading every declared face. CDP controls one shared browser; fixture
// requests are restricted to one origin.
import {writeFileSync} from 'node:fs';
const [endpoint, url, output] = process.argv.slice(2);
const origin=new URL(url).origin;
if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)) throw new Error('Expected isolated fixture origin');
const timer = setTimeout(() => { console.error('Chrome document timeout'); process.exit(1); }, 60000);
const info = await (await fetch(`${endpoint}/json/new?about:blank`, {method:'PUT'})).json();
const ws = new WebSocket(info.webSocketDebuggerUrl);
await new Promise((resolve, reject) => { ws.onopen=resolve; ws.onerror=reject; });
let next=0;
const pending=new Map();
ws.addEventListener('message', event => {
  const message=JSON.parse(event.data), p=pending.get(message.id);
  if (p) { pending.delete(message.id); message.error ? p.reject(new Error(JSON.stringify(message.error))) : p.resolve(message.result); }
  if(message.method==='Fetch.requestPaused') {
    const request=message.params;
    const parsed=new URL(request.request.url);
    const allowed=parsed.origin===origin || parsed.protocol==='data:';
    call(allowed?'Fetch.continueRequest':'Fetch.failRequest',allowed?{requestId:request.requestId}:{requestId:request.requestId,errorReason:'BlockedByClient'})
      .catch(error=>{console.error(error);process.exit(1);});
  }
});
function call(method, params={}) {
  return new Promise((resolve,reject) => { const id=++next; pending.set(id,{resolve,reject}); ws.send(JSON.stringify({id,method,params})); });
}
try {
  await call('Page.enable');
  await call('Network.enable');
  await call('Network.setBlockedURLs',{urls:['ws://*','wss://*','ftp://*','file://*']});
  await call('Fetch.enable',{patterns:[{urlPattern:'*'}]});
  await call('Emulation.setEmulatedMedia',{media:'print'});
  await call('Emulation.setTimezoneOverride',{timezoneId:'UTC'});
  await call('Emulation.setLocaleOverride',{locale:'en-US'});
  const loaded=new Promise(resolve => {
    const listener=event => { if(JSON.parse(event.data).method==='Page.loadEventFired') {ws.removeEventListener('message',listener);resolve();} };
    ws.addEventListener('message',listener);
  });
  const nav=await call('Page.navigate',{url});
  if(nav.errorText) throw new Error(nav.errorText);
  await loaded;
  // Load every declared face (fonts.css declares families a document may not
  // use, which would otherwise stay "unloaded"), then decode every image.
  const ready=await call('Runtime.evaluate',{awaitPromise:true,returnByValue:true,expression:`(async()=>{
    await Promise.all([...document.fonts].map(face=>face.load()));
    await document.fonts.ready;
    await Promise.all([...document.images].map(image=>image.decode()));
    return document.URL===${JSON.stringify(url)} && document.readyState==='complete' &&
      [...document.fonts].every(face=>face.status==='loaded');
  })()`});
  if(ready.exceptionDetails || ready.result.value!==true) throw new Error('Font/image load failed');
  const pdf=await call('Page.printToPDF',{preferCSSPageSize:true,printBackground:true,displayHeaderFooter:false,
    scale:1,marginTop:0,marginBottom:0,marginLeft:0,marginRight:0});
  writeFileSync(output,Buffer.from(pdf.data,'base64'));
} finally {
  // Closing this target through its own socket can destroy the response before
  // delivery. The independent browser HTTP control channel survives tab close.
  try {
    const closed=await fetch(`${endpoint}/json/close/${encodeURIComponent(info.id)}`);
    await closed.text();
    if(!closed.ok && closed.status!==404) throw new Error('Chrome target close failed');
  } finally { ws.close(); clearTimeout(timer); }
}
