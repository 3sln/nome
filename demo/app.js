// THE PLAYGROUND'S PAGE (D1597): an editor, the settings, and the PDF nome made of them. The render runs in `worker.js`; the PDF is shown by the
// browser's own viewer from a blob URL. No framework and no bundler: GitHub Pages serves these files as they are (`bb demo` stages them).
//
// `window.__demo` is the page's own door, the one the UI uses, so `bb demo --check` drives the page the way a person does.

const $ = (id) => document.getElementById(id);
const el = {
  examples: $('examples'), open: $('open'), source: $('source'), auto: $('auto'), render: $('render'), status: $('status'), pdf: $('pdf'),
  error: $('error'), download: $('download'), notice: $('notice'), version: $('version'), tagged: $('tagged'),
  size: $('size'), orientation: $('orientation'), conformance: $('conformance'), pdfua: $('pdfua'), title: $('title'),
  pdfx: $('pdfx'), cmyk: $('cmyk'), icc: $('icc'),
};

// The gallery: `file` is under examples/ (`bb demo` copies the repository's examples/ and demo/examples/ there); `preset` is the settings it loads with.
const EXAMPLES = [
  { id: 'showcase', file: 'showcase.html', label: 'Paged media showcase', note: 'margin boxes, running headers, page X of Y, a contents list with leaders, footnotes, columns, a table that breaks, CMYK ink' },
  { id: 'invoice', file: 'invoice.html', label: 'Invoice', note: "the repository's example invoice" },
  { id: 'report', file: 'report.html', label: 'Report', note: "the repository's example report" },
  { id: 'book', file: 'book.html', label: 'Book', note: 'a title page, chapters on right-hand pages, facing-page margins and running heads, a drop cap' },
  { id: 'svg-math', file: 'svg-math.html', label: 'SVG and MathML', note: 'an inline SVG chart, an SVG sprite, MathML set in STIX Two Math' },
  { id: 'hyphenation', file: 'hyphenation.html', label: 'Hyphenation', note: 'hyphens: auto in German, French and Dutch columns: the dictionaries load when the document needs them' },
  { id: 'scripts', file: 'scripts.html', label: 'Scripts', note: 'Arabic, Hebrew, Devanagari, Bengali and Thai, each set in its script pack, fetched only when the text reaches it' },
  { id: 'accessible', file: 'accessible.html', label: 'Accessible (PDF/UA)', note: 'tagged structure: headings, lists, a table with headers, a figure with alternative text', preset: { pdfua: true } },
  { id: 'refused', file: 'refused.html', label: 'A refusal', note: 'PDF/UA on a document with no title: see the error kind and code', preset: { pdfua: true } },
];

const SIZES = { A3: [297, 420], A4: [210, 297], A5: [148, 210], letter: [215.9, 279.4], legal: [215.9, 355.6] }; // mm, portrait
const PX_PER_MM = 96 / 25.4;

// ---------------------------------------------------------------------------------------------------------------- the worker
let worker = null;
let ready = null;
let nextId = 1;
const jobs = new Map();

function start() {
  if (ready) return ready;
  ready = new Promise((resolve, reject) => {
    worker = new Worker(new URL('./worker.js', import.meta.url), { type: 'module' });
    worker.onerror = (e) => {
      const err = Object.assign(new Error(e.message || 'the worker failed to start'), { kind: 'internal', code: 'worker' });
      reject(err);
      for (const j of jobs.values()) j.reject(err);
      jobs.clear();
    };
    worker.onmessage = (ev) => {
      const m = ev.data;
      if (m.type === 'ready') {
        el.version.textContent = 'nome ' + m.version;
        resolve(m.version);
      } else if (m.type === 'done' || m.type === 'error') {
        if (m.id === 0) return reject(Object.assign(new Error(m.message), m));
        const j = jobs.get(m.id);
        jobs.delete(m.id);
        if (j) j.resolve(m);
      }
    };
  });
  return ready;
}

// ---------------------------------------------------------------------------------------------------------------- the settings
let icc = null;

function request() {
  const settings = {};
  if (el.conformance.value !== 'none') settings.conformance = el.conformance.value;
  if (el.pdfua.checked) settings['pdf-ua'] = 'yes';
  if (el.pdfx.value !== 'none') settings['pdf-x'] = el.pdfx.value;
  if (el.cmyk.checked) settings['color-conversion'] = 'cmyk';
  // A size chosen here is a user-origin `!important` @page size: it outranks the document's own @page size (css-cascade's origins). The medium is
  // the fallback geometry for a document that names none.
  let sheet = '';
  let medium = [794, 1123];
  const mm = SIZES[el.size.value];
  if (mm) {
    const land = el.orientation.value === 'landscape';
    sheet = `@page { size: ${el.size.value} ${land ? 'landscape' : 'portrait'} !important }`;
    const [w, h] = land ? [mm[1], mm[0]] : mm;
    medium = [w * PX_PER_MM, h * PX_PER_MM];
  }
  return { settings, title: el.title.value.trim(), sheet, medium, icc };
}

function describeTagging() {
  const level = /^PDF\/A-\da$/.test(el.conformance.value);
  el.tagged.textContent = el.pdfua.checked || level
    ? 'Tagged output: yes (' + [el.pdfua.checked && 'PDF/UA', level && el.conformance.value].filter(Boolean).join(' and ') + ')'
    : 'Tagged output: no (choose PDF/UA or a level-a PDF/A)';
  el.orientation.disabled = !el.size.value;
}

// ---------------------------------------------------------------------------------------------------------------- rendering
let url = null;
let generation = 0;
let last = null;

async function render() {
  await start();
  const mine = ++generation;
  const id = nextId++;
  el.status.className = '';
  el.status.textContent = 'Rendering…';
  const r = await new Promise((resolve, reject) => {
    jobs.set(id, { resolve, reject });
    const q = request();
    worker.postMessage({ type: 'render', id, source: el.source.value, ...q });
  });
  if (mine !== generation) return r; // a newer render is on its way; this one is not shown
  last = r;
  const secs = (r.ms / 1000).toFixed(2);
  if (r.type === 'done') {
    if (url) URL.revokeObjectURL(url);
    url = URL.createObjectURL(new Blob([r.pdf], { type: 'application/pdf' }));
    el.pdf.src = url;
    el.pdf.hidden = false;
    el.error.hidden = true;
    el.download.href = url;
    el.download.setAttribute('aria-disabled', 'false');
    el.status.textContent = `${r.pages} ${r.pages === 1 ? 'page' : 'pages'}, ${(r.pdf.length / 1024).toFixed(1)} KiB, ${secs} s`;
  } else {
    el.status.className = 'error';
    el.status.textContent = `Error: ${r.kind}${r.code ? ' / ' + r.code : ''} (${secs} s)`;
    el.error.textContent = `kind: ${r.kind}\ncode: ${r.code || '(none)'}\n\n${r.message}` +
      (r.fatal ? '\n\nThe module stopped at this error (fatal); the next render loads a fresh one.' : '');
    el.error.hidden = false;
    el.pdf.hidden = true;
  }
  return r;
}

let timer = null;
const later = () => {
  clearTimeout(timer);
  timer = setTimeout(() => render().catch(failed), 500);
};
function failed(e) {
  el.status.className = 'error';
  el.status.textContent = 'Error: ' + (e.kind ? e.kind + (e.code ? ' / ' + e.code : '') + ': ' : '') + (e.message || e);
}

// ---------------------------------------------------------------------------------------------------------------- the gallery
function applyPreset(p = {}) {
  el.pdfua.checked = !!p.pdfua;
  el.conformance.value = p.conformance || 'none';
  el.size.value = '';
  el.title.value = '';
  el.pdfx.value = 'none';
  el.cmyk.checked = false;
  describeTagging();
}

async function load(id) {
  const ex = EXAMPLES.find((e) => e.id === id);
  if (!ex) throw new Error('no example ' + id);
  const text = await (await fetch(new URL('./examples/' + ex.file, import.meta.url))).text();
  el.source.value = text;
  applyPreset(ex.preset);
  for (const b of el.examples.children) b.setAttribute('aria-pressed', String(b.dataset.id === id));
  el.download.download = ex.id + '.pdf';
  return render();
}

for (const ex of EXAMPLES) {
  const b = document.createElement('button');
  b.type = 'button';
  b.textContent = ex.label;
  b.title = ex.note;
  b.dataset.id = ex.id;
  b.setAttribute('aria-pressed', 'false');
  b.addEventListener('click', () => load(ex.id).catch(failed));
  el.examples.append(b);
}

el.open.addEventListener('change', async () => {
  const f = el.open.files[0];
  if (!f) return;
  el.source.value = await f.text();
  for (const b of el.examples.children) b.setAttribute('aria-pressed', 'false');
  el.download.download = f.name.replace(/\.[^.]+$/, '') + '.pdf';
  render().catch(failed);
});
el.icc.addEventListener('change', async () => {
  const f = el.icc.files[0];
  icc = f ? new Uint8Array(await f.arrayBuffer()) : null;
  render().catch(failed);
});
el.source.addEventListener('input', () => { if (el.auto.checked) later(); });
el.source.addEventListener('keydown', (e) => {
  if (e.key === 'Tab' && !e.shiftKey && !e.altKey && !e.ctrlKey && !e.metaKey) {
    e.preventDefault();
    el.source.setRangeText('  ', el.source.selectionStart, el.source.selectionEnd, 'end');
    if (el.auto.checked) later();
  } else if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
    e.preventDefault();
    render().catch(failed);
  }
});
el.render.addEventListener('click', () => render().catch(failed));
for (const c of [el.size, el.orientation, el.conformance, el.pdfua, el.pdfx, el.cmyk]) c.addEventListener('change', () => { describeTagging(); render().catch(failed); });
el.title.addEventListener('input', later);
describeTagging();

if (typeof WebAssembly !== 'object' || typeof Worker !== 'function') {
  el.notice.hidden = false;
  el.notice.textContent = 'This browser cannot run nome: it needs WebAssembly and module Workers.';
} else {
  start().catch((e) => {
    el.notice.hidden = false;
    el.notice.textContent = 'nome did not load: ' + (e.message || e);
  });
  load('showcase').catch(failed);
}

// The check's door (and a console user's): the same calls the buttons make.
const pdfBase64 = (bytes) => {
  let s = '';
  for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(s);
};
const report = (r) => r.type === 'done'
  ? { ok: true, pages: r.pages, bytes: r.pdf.length, ms: r.ms, pdf: pdfBase64(r.pdf), shown: el.pdf.src === url && !el.pdf.hidden, status: el.status.textContent }
  : { ok: false, kind: r.kind, code: r.code, message: r.message, ms: r.ms, shown: !el.error.hidden, status: el.status.textContent, error: el.error.textContent };
window.__demo = {
  examples: EXAMPLES.map((e) => e.id),
  ready: () => start(),
  /** Load a gallery example (with its preset) and render it: -> { ok, pages, bytes, ms, pdf (base64) } or { ok: false, kind, code, message }. */
  load: async (id) => report(await load(id)),
  /** Set controls by their element ids ({size: 'A5', orientation: 'landscape', title: 'T'}), as a person would, without rendering. */
  set: (values) => {
    for (const [k, v] of Object.entries(values)) {
      if (typeof v === 'boolean') el[k].checked = v;
      else el[k].value = v;
    }
    describeTagging();
  },
  /** Render the editor's source with the current settings. */
  render: async () => report(await render()),
};
