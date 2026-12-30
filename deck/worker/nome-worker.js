// THE DECK'S NOME WORKER (D1597's playground worker, moved under the deck by D2002): nome's serial WebAssembly module, off the page's thread, so the
// demos stay responsive while a document lays out. One Worker serves every demo on the page (../demos/lib/nome-client.js is the page side).
// A module Worker imports the SDK by relative path (an import map does not reach a Worker): `../runtime/sdk/js/nome.mjs` is sdk/js, staged by
// `bb demo --out deck/runtime`, and the SDK finds the bundled fonts at `../runtime/sdk/fonts/` (its fallback beside `@3sln/nome-fonts`), the
// hyphenation dictionaries at `../runtime/sdk/hyphenation/` and a script pack's face at `../runtime/sdk/fonts-<pack>/` (D1601). None is fetched
// until a document needs it: `config.fontPack(name)` only registers the family.
//
//   page -> worker   { type: 'render', id, source, settings: {name: value}, title, sheet, medium: [w, h] (CSS px), icc: Uint8Array | null }
//   worker -> page   { type: 'ready', version }
//                    { type: 'done', id, pdf: Uint8Array, ms, pages }
//                    { type: 'error', id, kind, code, message, fatal, ms }
//
// THREADS. The threaded module needs SharedArrayBuffer, which a browser grants only to a cross-origin isolated page (COOP/COEP headers). GitHub Pages
// cannot send them, so the deck loads the serial module: same bytes, one thread.
import { loadFrom, Medium, version } from '../runtime/sdk/js/nome.mjs';

const here = (p) => new URL('../runtime/' + p.replace(/^\.\//, ''), import.meta.url).href;

// What this Worker has fetched stays in memory: the SDK fetches a bundled face each time a render wants it, and this keeps the second render (and one
// after the network went away) off the network. Only this site's own files are fetched.
const realFetch = self.fetch.bind(self);
const memo = new Map();
self.fetch = (input, init) => {
  const url = new URL(typeof input === 'string' || input instanceof URL ? input : input.url, self.location.href);
  if (url.origin !== self.location.origin) return Promise.reject(new TypeError('the demos fetch nothing from other sites: ' + url.href));
  const key = url.href;
  if (!key.startsWith(here('./sdk/'))) return realFetch(input, init); // the module and build.json: read once anyway
  if (!memo.has(key)) {
    memo.set(key, realFetch(key, init).then(async (r) => {
      if (!r.ok) { memo.delete(key); return r; }
      return { ok: true, status: r.status, bytes: new Uint8Array(await r.arrayBuffer()) };
    }).catch((e) => { memo.delete(key); throw e; }));
  }
  return memo.get(key).then((r) => (r instanceof Response ? r : new Response(r.bytes.slice(), { status: r.status })));
};

let wasm = null;   // the module's bytes, fetched once
let packs = null;  // the script packs the site stages (build.json says which), registered on every config
let nome = null;   // the instance; a fatal error (a trap) kills it, and the next render loads another
async function instance() {
  wasm ??= new Uint8Array(await (await fetch(here('./nome.wasm'))).arrayBuffer());
  if (!nome || nome.dead) nome = await loadFrom(wasm);
  return nome;
}

// `<title>` is the PDF's title (its Info and XMP metadata, and what PDF/UA displays): a title from the settings replaces the document's or adds one.
const esc = (s) => s.replaceAll('&', '&amp;').replaceAll('<', '&lt;');
export function withTitle(source, title) {
  if (!title) return source;
  const tag = `<title>${esc(title)}</title>`;
  if (/<title[\s>][\s\S]*?<\/title>/i.test(source)) return source.replace(/<title[\s>][\s\S]*?<\/title>/i, tag);
  if (/<head[^>]*>/i.test(source)) return source.replace(/<head[^>]*>/i, (h) => h + tag);
  return tag + source;
}

const pageCount = (pdf) => {
  // Every page object says `/Type /Page`; the page tree's nodes say `/Pages`. The playground does not offer object streams, which would hide them.
  const text = new TextDecoder('latin1').decode(pdf);
  return (text.match(/\/Type\s*\/Page(?![a-zA-Z])/g) || []).length;
};

async function render({ id, source, settings, title, sheet, medium, icc }) {
  const t0 = performance.now();
  try {
    const n = await instance();
    const config = n.config();
    packs ??= (await (await fetch(here('./build.json'))).json()).packs || [];
    for (const pack of packs) config.fontPack(pack);
    for (const [name, value] of Object.entries(settings || {})) config.setting(name, value);
    if (sheet) config.sheet(sheet, 1); // the user origin: its !important declarations outrank the document's
    if (icc) config.outputIntent(icc);
    const [w, h] = medium || [794, 1123];
    const pdf = await config.build().render(withTitle(source, title), new Medium(Math.round(w * 64), Math.round(h * 64), Math.round(h * 64)));
    postMessage({ type: 'done', id, pdf, ms: performance.now() - t0, pages: pageCount(pdf) }, [pdf.buffer]);
  } catch (e) {
    postMessage({ type: 'error', id, kind: e?.kind || 'internal', code: e?.code || '', message: String(e?.message || e), fatal: !!e?.fatal, ms: performance.now() - t0 });
  }
}

// After the first render, the rest of the bundled faces load in the background, so a later document in another family renders offline too.
let warmed = false;
async function warm() {
  if (warmed) return;
  warmed = true;
  try {
    const build = await (await fetch(here('./build.json'))).json();
    for (const path of Object.keys(build.files || {})) if (path.startsWith('sdk/fonts/fonts/')) await fetch(here('./' + path)).catch(() => {});
  } catch { /* a convenience: the faces load when a render wants them anyway */ }
}

let queue = Promise.resolve();
self.onmessage = (event) => {
  const m = event.data;
  if (m.type === 'render') {
    queue = queue.then(() => render(m)).then(() => { setTimeout(warm, 500); });
  }
};

instance().then(() => postMessage({ type: 'ready', version }), (e) => postMessage({ type: 'error', id: 0, kind: 'internal', code: 'load', message: String(e?.message || e), fatal: true }));
