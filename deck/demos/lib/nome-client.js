// The page side of the deck's nome worker (../../worker/nome-worker.js): one Worker for every demo on the page. Ported from the old playground page
// (demo/app.js, D1597). Nothing is uploaded: the document, the fonts and the PDF stay in the browser.
//
//   import { render, example } from './lib/nome-client.js';
//   const r = await render(html, { settings: { 'pdf-ua': 'yes' } });   // { type: 'done', pdf, pages, ms } or { type: 'error', kind, code, message, fatal, ms }

/** Where `bb demo` (or `bb deck`) staged nome.wasm, the SDK, the faces and the examples, relative to the deck's page. */
export const runtimeUrl = (path = '') => new URL(`runtime/${path}`, document.baseURI).href;

export const supported = typeof WebAssembly === 'object' && typeof Worker === 'function';
export const unsupportedText = 'This browser cannot run nome: it needs WebAssembly and module Workers.';

let worker = null;
let ready = null;
let nextId = 1;
const jobs = new Map();

/** Start the Worker (once per page). Resolves with nome's version when its module is loaded. */
export function start() {
  if (ready) return ready;
  ready = new Promise((resolve, reject) => {
    worker = new Worker(new URL('worker/nome-worker.js', document.baseURI).href, { type: 'module' });
    worker.onerror = (e) => {
      const err = Object.assign(new Error(e.message || 'the nome worker failed to start'), { kind: 'internal', code: 'worker' });
      reject(err);
      for (const j of jobs.values()) j.reject(err);
      jobs.clear();
      ready = null;
    };
    worker.onmessage = (ev) => {
      const m = ev.data;
      if (m.type === 'ready') resolve(m.version);
      else if (m.type === 'done' || m.type === 'error') {
        if (m.id === 0) return reject(Object.assign(new Error(m.message), m));
        const j = jobs.get(m.id);
        jobs.delete(m.id);
        if (j) j.resolve(m);
      }
    };
  });
  return ready;
}

/**
 * Render HTML to PDF in the Worker. `settings` are nome setting names and values, `sheet` a user-origin style sheet, `medium` the fallback page in
 * CSS px, `title` the PDF's title, `icc` an output intent's bytes. Never throws for a refusal: it answers { type: 'error', kind, code, message }.
 */
export async function render(source, { settings = {}, title = '', sheet = '', medium = [794, 1123], icc = null } = {}) {
  if (!supported) throw Object.assign(new Error(unsupportedText), { kind: 'internal', code: 'unsupported-browser' });
  await start();
  const id = nextId++;
  return new Promise((resolve, reject) => {
    jobs.set(id, { resolve, reject });
    worker.postMessage({ type: 'render', id, source, settings, title, sheet, medium, icc });
  });
}

/** An example document the runtime staged (runtime/examples/NAME). */
export async function example(name) {
  const r = await fetch(runtimeUrl(`examples/${name}`));
  if (!r.ok) throw new Error(`could not fetch the example ${name} (${r.status})`);
  return r.text();
}

/** A PDF's blob URL, revoked when the signal aborts or the next one replaces it. */
export function pdfUrls(signal) {
  let url = null;
  signal?.addEventListener('abort', () => url && URL.revokeObjectURL(url));
  return (pdf) => {
    if (url) URL.revokeObjectURL(url);
    url = URL.createObjectURL(new Blob([pdf], { type: 'application/pdf' }));
    return url;
  };
}

export const describe = (r) => r.type === 'done'
  ? `${r.pages} ${r.pages === 1 ? 'page' : 'pages'}, ${(r.pdf.length / 1024).toFixed(1)} KiB, ${(r.ms / 1000).toFixed(2)} s, in this page`
  : `Error: ${r.kind}${r.code ? ' / ' + r.code : ''} (${(r.ms / 1000).toFixed(2)} s)`;
