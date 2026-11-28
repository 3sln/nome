// svgout's independent renderer (P5.15): Chrome draws each SVG page nome
// wrote, at 96 dpi and its own pixel size, onto white, after its embedded
// fonts have loaded. One shared browser over CDP; pages come from the gate's
// loopback server, and every other request is refused.
//
//   node svgout-chrome.mjs ENDPOINT JOBS.json
//
// JOBS.json is a list of {url, width, height, output}; each PNG is written
// to its output path.
import {readFileSync, writeFileSync} from 'node:fs';
const [endpoint, jobsPath] = process.argv.slice(2);
const jobs = JSON.parse(readFileSync(jobsPath, 'utf8'));
const timer = setTimeout(() => { console.error('Chrome SVG timeout'); process.exit(1); }, 600000);
const info = await (await fetch(`${endpoint}/json/new?about:blank`, {method: 'PUT'})).json();
const ws = new WebSocket(info.webSocketDebuggerUrl);
await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject; });
let next = 0;
const pending = new Map();
let origin = '';
ws.addEventListener('message', event => {
  const message = JSON.parse(event.data), p = pending.get(message.id);
  if (p) { pending.delete(message.id); message.error ? p.reject(new Error(JSON.stringify(message.error))) : p.resolve(message.result); }
  if (message.method === 'Fetch.requestPaused') {
    const request = message.params, parsed = new URL(request.request.url);
    const allowed = parsed.origin === origin || parsed.protocol === 'data:';
    call(allowed ? 'Fetch.continueRequest' : 'Fetch.failRequest',
         allowed ? {requestId: request.requestId} : {requestId: request.requestId, errorReason: 'BlockedByClient'})
      .catch(error => { console.error(error); process.exit(1); });
  }
});
function call(method, params = {}) {
  return new Promise((resolve, reject) => { const id = ++next; pending.set(id, {resolve, reject}); ws.send(JSON.stringify({id, method, params})); });
}
try {
  await call('Page.enable');
  await call('Fetch.enable', {patterns: [{urlPattern: '*'}]});
  for (const job of jobs) {
    origin = new URL(job.url).origin;
    if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)) throw new Error('Expected loopback origin');
    await call('Emulation.setDeviceMetricsOverride', {width: job.width, height: job.height, deviceScaleFactor: 1, mobile: false});
    await call('Emulation.setDefaultBackgroundColorOverride', {color: {r: 255, g: 255, b: 255, a: 1}});
    const loaded = new Promise(resolve => {
      const listener = event => { if (JSON.parse(event.data).method === 'Page.loadEventFired') { ws.removeEventListener('message', listener); resolve(); } };
      ws.addEventListener('message', listener);
    });
    const nav = await call('Page.navigate', {url: job.url});
    if (nav.errorText) throw new Error(nav.errorText);
    await loaded;
    const ready = await call('Runtime.evaluate', {awaitPromise: true, returnByValue: true, expression: `(async()=>{
      await Promise.all([...document.fonts].map(face=>face.load()));
      await document.fonts.ready;
      return [...document.fonts].every(face=>face.status==='loaded');
    })()`});
    if (ready.exceptionDetails || ready.result.value !== true) throw new Error('Font load failed: ' + job.url);
    const shot = await call('Page.captureScreenshot', {format: 'png', clip: {x: 0, y: 0, width: job.width, height: job.height, scale: 1}});
    writeFileSync(job.output, Buffer.from(shot.data, 'base64'));
  }
} finally {
  try { await fetch(`${endpoint}/json/close/${encodeURIComponent(info.id)}`); } catch {}
  clearTimeout(timer);
  ws.close();
}
