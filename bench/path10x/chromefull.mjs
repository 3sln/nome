// chromefull.mjs <devtools-base> <file-url> <browser-pid> <reps>
// Like chromebench's interleave arm, but it reports Chrome's whole-tree CPU for
// BOTH windows: print only (what chromebench reports) and navigate + load +
// print (the full job nome is timed on: parse, style, layout, paint, PDF).
// Prints one JSON line per rep. Research harness (docs/research/path-to-10x.md).
import { execSync } from 'node:child_process';
const [,, base, url, rootPidArg, repsArg] = process.argv;
const rootPid = parseInt(rootPidArg, 10), reps = parseInt(repsArg || '5', 10);
function parseTime(t) { let s = 0; for (const p of t.split(':').map(Number)) s = s * 60 + p; return s; }
function cpuTree(root) {
  const lines = execSync('ps -axo pid=,ppid=,time=').toString().trim().split('\n');
  const kids = new Map(), time = new Map();
  for (const l of lines) { const m = l.trim().match(/^(\d+)\s+(\d+)\s+(\S+)$/); if (!m) continue;
    const pid = +m[1], pp = +m[2]; time.set(pid, parseTime(m[3])); if (!kids.has(pp)) kids.set(pp, []); kids.get(pp).push(pid); }
  let tot = 0; const st = [root], seen = new Set();
  while (st.length) { const p = st.pop(); if (seen.has(p)) continue; seen.add(p); tot += time.get(p) || 0; for (const c of kids.get(p) || []) st.push(c); }
  return tot;
}
let id = 0;
function call(ws, method, params) { return new Promise((res, rej) => { const my = ++id;
  const h = (ev) => { const m = JSON.parse(ev.data); if (m.id === my) { ws.removeEventListener('message', h); m.error ? rej(new Error(JSON.stringify(m.error))) : res(m.result); } };
  ws.addEventListener('message', h); ws.send(JSON.stringify({ id: my, method, params })); }); }
for (let r = 0; r < reps; r++) {
  const info = await (await fetch(`${base}/json/new?about:blank`, { method: 'PUT' })).json();
  const ws = new WebSocket(info.webSocketDebuggerUrl);
  await new Promise((res, rej) => { ws.onopen = res; ws.onerror = rej; });
  await call(ws, 'Page.enable', {});
  const loaded = new Promise((res) => { const h = (ev) => { const m = JSON.parse(ev.data); if (m.method === 'Page.loadEventFired') { ws.removeEventListener('message', h); res(); } }; ws.addEventListener('message', h); });
  const c0 = cpuTree(rootPid), t0 = performance.now();
  await call(ws, 'Page.navigate', { url }); await loaded;
  const c1 = cpuTree(rootPid), t1 = performance.now();
  const out = await call(ws, 'Page.printToPDF', { preferCSSPageSize: true, printBackground: true });
  const c2 = cpuTree(rootPid), t2 = performance.now();
  await call(ws, 'Target.closeTarget', { targetId: info.id }).catch(() => {});
  ws.close();
  const bytes = Buffer.from(out.data, 'base64').length;
  console.log(JSON.stringify({ rep: r, nav_cpu: +(c1 - c0).toFixed(2), print_cpu: +(c2 - c1).toFixed(2), full_cpu: +(c2 - c0).toFixed(2), nav_ms: Math.round(t1 - t0), print_ms: Math.round(t2 - t1), bytes }));
}
process.exit(0);
