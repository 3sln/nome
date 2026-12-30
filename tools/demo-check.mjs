// THE PLAYGROUND, DRIVEN (D1597; the deck's playground card since D2002): `bb deck --smoke`, `bb demo --check`, and `bb wasm` on the module it built.
//
//     node tools/demo-check.mjs CDP-ENDPOINT CARD-URL RUNTIME-DIR
//
// Headless Chrome loads the built deck at the playground card and the check uses the demo's own door (`window.__demo`, the calls its buttons make),
// so every render goes through the deck's real Worker, the SDK as staged, the module as staged and the bundled faces fetched from the site. The expected answers are not written
// here: the same documents are rendered in Node with the same staged SDK and module, and the browser's PDF must be those bytes (nome's determinism
// promise); a refusal must reach the page with the kind and code Node's SDK gives it; the page-size and title controls are checked against ISO 216's
// millimetres and the title text. Every request the page makes must stay on the site's origin. The optional hyphenation dictionaries and script packs
// (D1601) must stay unfetched until a document needs them, and then reach a render that Node's, with the same staged SDK, reproduces and that differs
// from the same document without them.
import { readFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';

const [endpoint, siteURL, siteDir] = process.argv.slice(2);
// NOME_DEMO_REDIRECTS: [[old path, what the landing URL must contain], ...], the old site's URLs checked after the playground
const redirects = JSON.parse(process.env.NOME_DEMO_REDIRECTS || '[]');
const origin = new URL(siteURL).origin;
let failed = 0;
// A STALL BOUND, NOT A TOTAL (D1718): the timer is re-armed by every answer the page gives and every line printed, so a hang still fails in
// 240 s while a check that is only slow -- every render on a loaded machine -- is not cut off part way (a `bb settings` run under heavy load
// failed on demo.py's 300 s total with every step answering).
let timer;
const arm = () => { clearTimeout(timer); timer = setTimeout(() => { console.log('  FAIL the playground check stalled: no answer in 240 s'); process.exit(1); }, 240000); };
arm();
const ok = (m) => { arm(); console.log('  ok   ' + m); };
const fail = (m) => { arm(); failed++; console.log('  FAIL ' + m); };

// --- the reference: the staged SDK and module, in Node -----------------------------------------------------
const sdk = await import(pathToFileURL(siteDir + '/sdk/js/nome.mjs').href);
const wasm = await readFile(siteDir + '/nome.wasm');
const staged = JSON.parse(await readFile(siteDir + '/build.json', 'utf8'));
// the Worker registers every staged script pack on each config; `packs` says which of them the reference registers, `css` is added to the document's style
async function node(file, settings = {}, { packs = staged.packs, css = '' } = {}) {
  arm();
  const n = await sdk.loadFrom(wasm);
  const config = n.config();
  for (const p of packs) config.fontPack(p);
  for (const [k, v] of Object.entries(settings)) config.setting(k, v);
  try {
    const source = (await readFile(siteDir + '/examples/' + file, 'utf8')).replace('</style>', css + '</style>');
    return { ok: true, pdf: await config.build().render(source, new sdk.Medium(794 * 64, 1123 * 64, 1123 * 64)) };
  } catch (e) {
    return { ok: false, kind: e.kind, code: e.code };
  }
}
const same = (a, b) => a.length === b.length && a.every((x, i) => x === b[i]);
const pages = (pdf) => (Buffer.from(pdf).toString('latin1').match(/\/Type\s*\/Page(?![a-zA-Z])/g) || []).length;

// --- the browser -----------------------------------------------------------------------------------------
const info = await (await fetch(`${endpoint}/json/new?about:blank`, { method: 'PUT' })).json();
const ws = new WebSocket(info.webSocketDebuggerUrl);
await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject; });
let next = 0;
const pending = new Map();
const offsite = [];
const seen = [];
const errors = [];
ws.addEventListener('message', (event) => {
  const m = JSON.parse(event.data);
  const p = pending.get(m.id);
  if (p) { pending.delete(m.id); m.error ? p.reject(new Error(JSON.stringify(m.error))) : p.resolve(m.result); }
  if (m.method === 'Fetch.requestPaused') {
    const u = m.params.request.url;
    const allowed = u.startsWith(origin + '/') || u.startsWith('data:') || u.startsWith('blob:');
    seen.push(u);
    if (!allowed) offsite.push(u);
    call(allowed ? 'Fetch.continueRequest' : 'Fetch.failRequest', allowed ? { requestId: m.params.requestId } : { requestId: m.params.requestId, errorReason: 'BlockedByClient' }).catch(() => {});
  }
  if (m.method === 'Runtime.exceptionThrown') errors.push(m.params.exceptionDetails?.exception?.description || m.params.exceptionDetails?.text);
});
function call(method, params = {}) {
  return new Promise((resolve, reject) => { const id = ++next; pending.set(id, { resolve, reject }); ws.send(JSON.stringify({ id, method, params })); });
}
async function page(expression) {
  const r = await call('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
  arm();
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text);
  return r.result.value;
}

try {
  await call('Page.enable');
  await call('Runtime.enable');
  // the Worker's requests too: auto-attach reaches dedicated Workers, and Fetch interception on the page target covers their fetches
  await call('Fetch.enable', { patterns: [{ urlPattern: '*' }] });
  const loaded = new Promise((resolve) => ws.addEventListener('message', function l(e) { if (JSON.parse(e.data).method === 'Page.loadEventFired') { ws.removeEventListener('message', l); resolve(); } }));
  const nav = await call('Page.navigate', { url: siteURL });
  if (nav.errorText) throw new Error(nav.errorText);
  await loaded;
  const version = await page(`(async () => { for (let i = 0; i < 2400 && !window.__demo; i++) await new Promise(r => setTimeout(r, 50)); return window.__demo.ready(); })()`);
  const stamped = staged.nome.version;
  version === stamped ? ok(`the page loads nome ${version} in its Worker`) : fail(`the Worker says nome ${version}, the build stamped ${stamped}`);

  // 1. the default example, through the Worker: a PDF, shown, and Node's bytes
  const show = await page(`__demo.load('showcase')`);
  const ref = await node('showcase.html');
  if (!show.ok) fail(`the showcase did not render in the browser: ${show.kind}/${show.code}: ${show.message}`);
  else {
    const pdf = Buffer.from(show.pdf, 'base64');
    pdf.subarray(0, 5).toString() === '%PDF-' && show.pages >= 1 && show.pages === pages(pdf) && show.shown
      ? ok(`the showcase renders in the Worker and is shown: ${show.pages} pages, ${show.bytes} bytes, ${Math.round(show.ms)} ms (status "${show.status}")`)
      : fail(`the showcase's PDF: header ${JSON.stringify(pdf.subarray(0, 5).toString())}, ${show.pages} pages reported, ${pages(pdf)} counted, shown ${show.shown}`);
    ref.ok && same(pdf, ref.pdf) ? ok('the browser\'s showcase PDF is byte-identical to the same render in Node') : fail(`the browser's showcase PDF (${pdf.length} bytes) is not Node's (${ref.pdf?.length} bytes)`);
  }

  // 2. a refusal reaches the page with the kind and code the SDK gives it
  const refused = await page(`__demo.load('refused')`);
  const refRefused = await node('refused.html', { 'pdf-ua': 'yes' });
  !refRefused.ok && !refused.ok && refused.kind === refRefused.kind && refused.code === refRefused.code && refused.shown && refused.status.includes(refused.code) && refused.error.includes('kind: ' + refused.kind)
    ? ok(`a refusal reaches the page: kind ${refused.kind}, code ${refused.code}, shown as "${refused.status}"`)
    : fail(`the refusal: the page said ${JSON.stringify({ ok: refused.ok, kind: refused.kind, code: refused.code, status: refused.status })}, Node's SDK ${JSON.stringify(refRefused)}`);

  // 3. after that fatal error, the next render loads a fresh module; the preset (PDF/UA) reaches the config
  const tagged = await page(`__demo.load('accessible')`);
  const refTagged = await node('accessible.html', { 'pdf-ua': 'yes' });
  const refPlain = await node('accessible.html');
  if (!tagged.ok) fail(`the accessible example did not render after the refusal: ${tagged.kind}/${tagged.code}: ${tagged.message}`);
  else {
    const pdf = Buffer.from(tagged.pdf, 'base64');
    same(pdf, refTagged.pdf) && !same(pdf, refPlain.pdf)
      ? ok('after the refusal a fresh module renders the PDF/UA example, byte-identical to Node\'s PDF/UA render (and not its untagged one)')
      : fail(`the PDF/UA example: equal to Node's PDF/UA render ${same(pdf, refTagged.pdf)}, equal to its untagged render ${same(pdf, refPlain.pdf)}`);
  }

  // 4. the page-size, orientation and title controls (nome writes a document title into the metadata of a PDF/A or PDF/UA file; a plain PDF has none)
  const title = 'Playground check ' + Date.now();
  await page(`__demo.load('invoice')`);
  await page(`__demo.set({size: 'A5', orientation: 'landscape', pdfua: true, title: ${JSON.stringify(title)}})`);
  const sized = await page(`__demo.render()`);
  if (!sized.ok) fail(`the invoice in A5 landscape did not render: ${sized.kind}/${sized.code}`);
  else {
    const text = Buffer.from(sized.pdf, 'base64').toString('latin1');
    const boxes = [...text.matchAll(/\/MediaBox\s*\[\s*([\d.]+)\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)\s*\]/g)].map((m) => [m[3] - m[1], m[4] - m[2]]);
    const pt = (mm) => (mm * 72) / 25.4; // ISO 216 A5 is 148 x 210 mm; landscape puts 210 across
    const a5 = boxes.length > 0 && boxes.every(([w, h]) => Math.abs(w - pt(210)) < 0.5 && Math.abs(h - pt(148)) < 0.5);
    const utf16 = Buffer.from('﻿' + title, 'utf16le').swap16().toString('hex').toUpperCase();
    const titled = text.includes(`/Title (${title})`) || text.toUpperCase().includes(utf16) || text.includes(`>${title}<`);
    a5 ? ok(`the size control: every page is A5 landscape (${boxes[0].map((x) => x.toFixed(2)).join(' x ')} pt)`) : fail(`the size control: MediaBoxes ${JSON.stringify(boxes)}, not A5 landscape`);
    titled ? ok('the title control: the PDF carries the title typed in the settings') : fail(`the title control: the PDF does not carry the title typed in the settings (its titles: ${JSON.stringify(text.match(/\/Title\s*[^/]{0,90}/g))})`);
  }

  // 5. the optional packs load lazily: nothing of them was fetched by the documents above, and a document that needs hyphenation fetches the dictionaries
  const packUrls = () => seen.filter((u) => u.includes('/sdk/hyphenation/') || u.includes('/sdk/fonts-'));
  const lazy = packUrls();
  staged.packs.length > 0 && lazy.length === 0
    ? ok(`no hyphenation dictionary and no script pack was fetched by the documents that do not need them (${seen.length} requests so far)`)
    : fail(`the optional packs were fetched before a document needed them: ${JSON.stringify(lazy)} (staged packs ${JSON.stringify(staged.packs)})`);
  const hy = await page(`__demo.load('hyphenation')`);
  const hyRef = await node('hyphenation.html');
  const hyOff = await node('hyphenation.html', {}, { css: '.col { hyphens: manual }' });
  if (!hy.ok) fail(`the hyphenation example did not render in the browser: ${hy.kind}/${hy.code}: ${hy.message}`);
  else {
    const pdf = Buffer.from(hy.pdf, 'base64');
    hyRef.ok && same(pdf, hyRef.pdf) ? ok('hyphens: auto with lang="de", "fr" and "nl": the browser\'s PDF is byte-identical to Node\'s with the same staged SDK') : fail(`the hyphenation PDF (${pdf.length} bytes) is not Node's (${hyRef.pdf?.length} bytes)`);
    hyOff.ok && !same(hyRef.pdf, hyOff.pdf) ? ok('and the dictionaries reached the layout: the same document with hyphens: manual is a different PDF') : fail('hyphens: auto and hyphens: manual render the same bytes, so no dictionary was applied');
    packUrls().some((u) => u.endsWith('/sdk/hyphenation/patterns.bin')) && !packUrls().some((u) => u.includes('/sdk/fonts-'))
      ? ok('the dictionaries (sdk/hyphenation/patterns.bin) were fetched by that render, and no script pack with them') : fail(`the hyphenation render fetched ${JSON.stringify(packUrls())}`);
  }
  // 6. the script packs: the Arabic, Hebrew, Devanagari, Bengali and Thai text of one example reaches the packs, whose faces are fetched then
  const sc = await page(`__demo.load('scripts')`);
  const scRef = await node('scripts.html');
  const scOff = await node('scripts.html', {}, { packs: [] });
  if (!sc.ok) fail(`the scripts example did not render in the browser: ${sc.kind}/${sc.code}: ${sc.message}`);
  else {
    const pdf = Buffer.from(sc.pdf, 'base64');
    scRef.ok && same(pdf, scRef.pdf) ? ok('the script packs: the browser\'s PDF is byte-identical to Node\'s with the same staged SDK') : fail(`the scripts PDF (${pdf.length} bytes) is not Node's (${scRef.pdf?.length} bytes)`);
    scOff.ok && !same(scRef.pdf, scOff.pdf) ? ok('and the packs reached the text: the same document with no pack registered is a different PDF') : fail('the document renders the same bytes with and without the packs');
    const fetched = packUrls().filter((u) => u.includes('/sdk/fonts-') && u.includes('/fonts/'));
    const wanted = staged.packs.map((p) => `/sdk/fonts-${p}/fonts/`);
    wanted.every((w) => fetched.some((u) => u.includes(w))) ? ok(`each pack's face was fetched, by the render that reached its script (${staged.packs.join(', ')})`) : fail(`faces fetched: ${JSON.stringify(fetched)}, expected one under each of ${JSON.stringify(wanted)}`);
  }

  // 7. the old site's URLs land on the cards that replaced them (stub pages, and the 404 handler for the paths no stub names)
  for (const [old, want] of redirects) {
    const landed = new Promise((resolve) => ws.addEventListener('message', function l(e) { if (JSON.parse(e.data).method === 'Page.loadEventFired') { ws.removeEventListener('message', l); resolve(); } }));
    await call('Page.navigate', { url: origin + '/' + old });
    await landed;
    let href = '';
    for (let i = 0; i < 100 && !(href = await page('location.href')).includes(want); i++) await new Promise((r) => setTimeout(r, 100));
    href.includes(want) ? ok(`the old /${old} lands on ${href.slice(origin.length)}`) : fail(`the old /${old} landed on ${href}, not ?${want}`);
  }

  // the interception saw the Worker's own requests (the module and a face only the Worker fetches), so an empty list of strays means something
  const sawWorker = seen.some((u) => u.endsWith('/nome.wasm')) && seen.some((u) => u.includes('/sdk/fonts/fonts/'));
  !sawWorker ? fail('the request interception did not see the Worker\'s fetches of nome.wasm and a face')
    : offsite.length === 0 ? ok(`every request the page and its Worker made (${seen.length}) stayed on the site's origin`) : fail('requests left the site: ' + offsite.join(', '));
  errors.length === 0 ? ok('no uncaught exception on the page') : fail('uncaught exceptions: ' + errors.join(' | '));
} catch (e) {
  fail('the playground check stopped: ' + (e.stack || e));
} finally {
  clearTimeout(timer);
  await fetch(`${endpoint}/json/close/${info.id}`).catch(() => {});
  ws.close();
}
console.log(failed ? `FAIL the playground: ${failed} check(s) failed` : '  ok   the playground works end to end in headless Chrome');
process.exit(failed ? 1 : 0);
