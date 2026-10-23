// smalldocscdp.mjs <devtools-base> <browser-pid> <dir> <n> -- Chrome's side of
// the "many small documents" workload: N DISTINCT file:// URLs
// (`<dir>/doc0.html`..`doc{n-1}.html`, `smalldoc.py`'s invoices/letters),
// each navigated and printed ONCE over one already-warm Chrome -- the
// per-document job a production PDF service actually pays for (D1081's
// interleaved method, reused here one document at a time instead of one
// book repeated).
//
// FULL-JOB CPU (path-to-10x.md's correction to `chromebench`'s own CDP
// window, fixed at its source in `kin/scripts/chromebench` and mirrored
// here): the whole process tree's CPU from just before `Page.navigate` to
// just after `Page.printToPDF` returns, by `ps` TIME delta -- parse, style,
// layout, paint AND print, not print alone.
import { execSync } from 'node:child_process';
const [,, base, rootPidArg, dir, nArg, startArg] = process.argv;
const rootPid = parseInt(rootPidArg, 10), n = parseInt(nArg, 10);
const start = parseInt(startArg || '0', 10);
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
for (let i = start; i < start + n; i++) {
  const url = `file://${dir}/doc${i}.html`;
  const info = await (await fetch(`${base}/json/new?about:blank`, { method: 'PUT' })).json();
  const ws = new WebSocket(info.webSocketDebuggerUrl);
  await new Promise((res, rej) => { ws.onopen = res; ws.onerror = rej; });
  await call(ws, 'Page.enable', {});
  const loaded = new Promise((res) => { const h = (ev) => { const m = JSON.parse(ev.data); if (m.method === 'Page.loadEventFired') { ws.removeEventListener('message', h); res(); } }; ws.addEventListener('message', h); });
  const c0 = cpuTree(rootPid), t0 = performance.now();
  await call(ws, 'Page.navigate', { url }); await loaded;
  const t1 = performance.now();
  const out = await call(ws, 'Page.printToPDF', { preferCSSPageSize: true, printBackground: true });
  const t2 = performance.now(), c2 = cpuTree(rootPid);
  // Closing a target may close its own WebSocket before the reply arrives.
  // Use the browser's HTTP endpoint after the measured window instead.
  ws.close();
  await fetch(`${base}/json/close/${info.id}`).catch(() => {});
  const pdf = Buffer.from(out.data, 'base64');
  const bytes = pdf.length;
  const pages = [...pdf.toString('latin1').matchAll(/\/Type\s*\/Page\b/g)].length;
  console.log(JSON.stringify({ doc: i, full_cpu: +(c2 - c0).toFixed(3), wall_ms: t2 - t0, bytes, pages }));
}
process.exit(0);
