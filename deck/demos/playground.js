// THE PLAYGROUND (D1597's demo/app.js as a deck demo, D2002): an editor, the settings, and the PDF nome made of them. The render runs in the deck's
// nome Worker (../worker/nome-worker.js); the PDF is shown by the browser's own viewer from a blob URL.
//
// `window.__demo` is the demo's own door, the one the buttons use, so `bb deck --smoke` (tools/demo-check.mjs) drives it the way a person does.
import { h, mount } from './lib/dom.js';
import { start, render, example, pdfUrls, describe, supported, unsupportedText } from './lib/nome-client.js';

// The gallery: `file` is under runtime/examples/ (`bb demo` stages deck/examples/ and the repository's examples/invoice and examples/report there);
// `preset` is the settings it loads with.
const EXAMPLES = [
  { id: 'showcase', file: 'showcase.html', label: 'Paged media showcase', note: 'margin boxes, running headers, page X of Y, a contents list with leaders, footnotes, columns, a table that breaks, CMYK ink' },
  { id: 'invoice', file: 'invoice.html', label: 'Invoice', note: "the repository's example invoice" },
  { id: 'report', file: 'report.html', label: 'Report', note: "the repository's example report" },
  { id: 'book', file: 'book.html', label: 'Book', note: 'a title page, chapters on right-hand pages, facing-page margins and running heads, a drop cap' },
  { id: 'floats', file: 'floats.html', label: 'Page floats', note: 'figures floated to the top and bottom of the page, a running element in the header, a footnote' },
  { id: 'svg-math', file: 'svg-math.html', label: 'SVG and MathML', note: 'an inline SVG chart, an SVG sprite, MathML set in STIX Two Math' },
  { id: 'hyphenation', file: 'hyphenation.html', label: 'Hyphenation', note: 'hyphens: auto in German, French and Dutch columns: the dictionaries load when the document needs them' },
  { id: 'scripts', file: 'scripts.html', label: 'Scripts', note: 'Arabic, Hebrew, Devanagari, Bengali and Thai, each set in its script pack, fetched only when the text reaches it' },
  { id: 'accessible', file: 'accessible.html', label: 'Accessible (PDF/UA)', note: 'tagged structure: headings, lists, a table with headers, a figure with alternative text', preset: { pdfua: true } },
  { id: 'refused', file: 'refused.html', label: 'A refusal', note: 'PDF/UA on a document with no title: see the error kind and code', preset: { pdfua: true } },
];

const SIZES = { A3: [297, 420], A4: [210, 297], A5: [148, 210], letter: [215.9, 279.4], legal: [215.9, 355.6] }; // mm, portrait
const PX_PER_MM = 96 / 25.4;
const opt = (v, label = v) => h('option', { value: v }, label);

export default (driver) => {
  driver.panel('Playground', (root, signal) => {
    const el = {
      examples: h('div', { class: 'examples' }),
      open: h('input', { type: 'file', accept: '.html,.htm,.xhtml,text/html' }),
      size: h('select', {}, opt('', 'From the document'), ...Object.keys(SIZES).map((s) => opt(s))),
      orientation: h('select', {}, opt('portrait', 'Portrait'), opt('landscape', 'Landscape')),
      conformance: h('select', {}, opt('none', 'None'), ...['PDF/A-1b', 'PDF/A-1a', 'PDF/A-2b', 'PDF/A-2u', 'PDF/A-2a', 'PDF/A-3b', 'PDF/A-3u', 'PDF/A-3a'].map((s) => opt(s))),
      pdfua: h('input', { type: 'checkbox' }),
      title: h('input', { type: 'text', placeholder: "the document's <title>" }),
      tagged: h('p', { class: 'muted small' }),
      pdfx: h('select', {}, opt('none', 'None'), opt('PDF/X-1a'), opt('PDF/X-3'), opt('PDF/X-4')),
      cmyk: h('input', { type: 'checkbox' }),
      icc: h('input', { type: 'file', accept: '.icc,.icm' }),
      auto: h('input', { type: 'checkbox', checked: true }),
      render: h('button', { class: 'primary' }, 'Render'),
      download: h('a', { class: 'button primary', download: 'nome.pdf', 'aria-disabled': 'true' }, 'Download PDF'),
      status: h('span', { class: 'status', role: 'status', 'aria-live': 'polite' }),
      version: h('span', { class: 'muted small' }),
      notice: h('p', { class: 'error', role: 'alert', hidden: true }),
      source: h('textarea', { spellcheck: 'false', autocapitalize: 'off', autocomplete: 'off', 'aria-label': 'HTML and CSS' }),
      pdf: h('iframe', { title: 'The rendered PDF' }),
      error: h('pre', { class: 'error box', hidden: true }),
    };
    const label = (text, control, cls) => h('label', { class: cls }, text, ' ', control);
    mount(root, CSS, h('div', { class: 'wrap' },
      el.notice,
      h('div', { class: 'row' }, h('strong', {}, 'Examples'), el.examples, h('label', { class: 'file' }, 'Open an HTML file… ', el.open)),
      h('details', { class: 'settings' }, h('summary', {}, 'Settings'),
        h('div', { class: 'grid' },
          label('Page size', el.size), label('Orientation', el.orientation), label('PDF/A', el.conformance),
          h('label', { class: 'check' }, el.pdfua, ' PDF/UA (accessible, tagged)'),
          label('Title (metadata; written with PDF/A or PDF/UA)', el.title)),
        el.tagged,
        h('div', { class: 'grid' }, label('PDF/X', el.pdfx), h('label', { class: 'check' }, el.cmyk, ' Convert RGB to CMYK'), label('Output intent (an ICC profile from your disk)', el.icc)),
        h('p', { class: 'muted small' }, 'nome ships no press profile (they are their owners\' to license): CMYK conversion and PDF/X need your printer\'s ICC profile. ',
          h('code', {}, 'device-cmyk()'), ' colours need none.')),
      h('div', { class: 'work' },
        h('section', {}, h('div', { class: 'row' }, h('strong', {}, 'HTML and CSS'), h('label', { class: 'check push' }, el.auto, ' Render as I type'), el.render), el.source),
        h('section', {}, h('div', { class: 'row' }, h('strong', {}, 'PDF'), el.status, h('span', { class: 'push' }), el.download), el.pdf, el.error)),
      h('p', { class: 'muted small' }, el.version, ' The serial module runs here: GitHub Pages cannot send the cross-origin isolation headers the threaded module\'s ',
        h('code', {}, 'SharedArrayBuffer'), ' needs. Threads change the speed, never the bytes. Hyphenation dictionaries and the Arabic, Hebrew, Devanagari, Bengali and Thai faces load when a document needs them; the CJK packs are not staged here. ',
        h('a', { href: 'runtime/notices.html' }, 'Licences'), '.')));

    // ------------------------------------------------------------------------------------------------ the settings
    let icc = null;
    const request = () => {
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
        const [w, hh] = land ? [mm[1], mm[0]] : mm;
        medium = [w * PX_PER_MM, hh * PX_PER_MM];
      }
      return { settings, title: el.title.value.trim(), sheet, medium, icc };
    };
    const describeTagging = () => {
      const level = /^PDF\/A-\da$/.test(el.conformance.value);
      el.tagged.textContent = el.pdfua.checked || level
        ? 'Tagged output: yes (' + [el.pdfua.checked && 'PDF/UA', level && el.conformance.value].filter(Boolean).join(' and ') + ')'
        : 'Tagged output: no (choose PDF/UA or a level-a PDF/A)';
      el.orientation.disabled = !el.size.value;
    };

    // ------------------------------------------------------------------------------------------------ rendering
    const toUrl = pdfUrls(signal);
    let url = null;
    let generation = 0;
    const draw = async () => {
      const mine = ++generation;
      el.status.className = 'status';
      el.status.textContent = 'Rendering…';
      const r = await render(el.source.value, request());
      if (mine !== generation || signal.aborted) return r; // a newer render is on its way; this one is not shown
      el.status.textContent = describe(r);
      if (r.type === 'done') {
        url = toUrl(r.pdf);
        el.pdf.src = url;
        el.pdf.hidden = false;
        el.error.hidden = true;
        el.download.href = url;
        el.download.setAttribute('aria-disabled', 'false');
      } else {
        el.status.className = 'status error';
        el.error.textContent = `kind: ${r.kind}\ncode: ${r.code || '(none)'}\n\n${r.message}` +
          (r.fatal ? '\n\nThe module stopped at this error (fatal); the next render loads a fresh one.' : '');
        el.error.hidden = false;
        el.pdf.hidden = true;
      }
      return r;
    };
    const failed = (e) => {
      el.status.className = 'status error';
      el.status.textContent = 'Error: ' + (e.kind ? e.kind + (e.code ? ' / ' + e.code : '') + ': ' : '') + (e.message || e);
    };
    let timer = null;
    const later = () => { clearTimeout(timer); timer = setTimeout(() => draw().catch(failed), 500); };
    signal.addEventListener('abort', () => clearTimeout(timer));

    // ------------------------------------------------------------------------------------------------ the gallery
    const applyPreset = (p = {}) => {
      el.pdfua.checked = !!p.pdfua;
      el.conformance.value = p.conformance || 'none';
      el.size.value = '';
      el.title.value = '';
      el.pdfx.value = 'none';
      el.cmyk.checked = false;
      describeTagging();
    };
    const load = async (id) => {
      const ex = EXAMPLES.find((e) => e.id === id);
      if (!ex) throw new Error('no example ' + id);
      el.source.value = await example(ex.file);
      applyPreset(ex.preset);
      for (const b of el.examples.children) b.setAttribute('aria-pressed', String(b.dataset.id === id));
      el.download.download = ex.id + '.pdf';
      return draw();
    };
    for (const ex of EXAMPLES) {
      const b = h('button', { title: ex.note, 'data-id': ex.id, 'aria-pressed': 'false', onclick: () => load(ex.id).catch(failed) }, ex.label);
      el.examples.append(b);
    }
    el.open.addEventListener('change', async () => {
      const f = el.open.files[0];
      if (!f) return;
      el.source.value = await f.text();
      for (const b of el.examples.children) b.setAttribute('aria-pressed', 'false');
      el.download.download = f.name.replace(/\.[^.]+$/, '') + '.pdf';
      draw().catch(failed);
    });
    el.icc.addEventListener('change', async () => {
      const f = el.icc.files[0];
      icc = f ? new Uint8Array(await f.arrayBuffer()) : null;
      draw().catch(failed);
    });
    el.source.addEventListener('input', () => { if (el.auto.checked) later(); });
    el.source.addEventListener('keydown', (e) => {
      if (e.key === 'Tab' && !e.shiftKey && !e.altKey && !e.ctrlKey && !e.metaKey) {
        e.preventDefault();
        el.source.setRangeText('  ', el.source.selectionStart, el.source.selectionEnd, 'end');
        if (el.auto.checked) later();
      } else if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
        e.preventDefault();
        draw().catch(failed);
      }
    });
    el.render.addEventListener('click', () => draw().catch(failed));
    for (const c of [el.size, el.orientation, el.conformance, el.pdfua, el.pdfx, el.cmyk]) c.addEventListener('change', () => { describeTagging(); draw().catch(failed); });
    el.title.addEventListener('input', later);
    describeTagging();

    // The check's door (and a console user's): the same calls the buttons make.
    const pdfBase64 = (bytes) => {
      let s = '';
      for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
      return btoa(s);
    };
    const report = (r) => r.type === 'done'
      ? { ok: true, pages: r.pages, bytes: r.pdf.length, ms: r.ms, pdf: pdfBase64(r.pdf), shown: el.pdf.src === url && !el.pdf.hidden, status: el.status.textContent }
      : { ok: false, kind: r.kind, code: r.code, message: r.message, ms: r.ms, shown: !el.error.hidden, status: el.status.textContent, error: el.error.textContent };
    const door = {
      examples: EXAMPLES.map((e) => e.id),
      ready: () => start(),
      /** Load a gallery example (with its preset) and render it: -> { ok, pages, bytes, ms, pdf (base64) } or { ok: false, kind, code, message }. */
      load: async (id) => report(await load(id)),
      /** Set controls by name ({size: 'A5', orientation: 'landscape', pdfua: true, title: 'T'}), as a person would, without rendering. */
      set: (values) => {
        for (const [k, v] of Object.entries(values)) {
          if (typeof v === 'boolean') el[k].checked = v;
          else el[k].value = v;
        }
        describeTagging();
      },
      /** Render the editor's source with the current settings. */
      render: async () => report(await draw()),
    };
    window.__demo = door;
    signal.addEventListener('abort', () => { if (window.__demo === door) delete window.__demo; });

    if (!supported) {
      el.notice.hidden = false;
      el.notice.textContent = unsupportedText;
      return;
    }
    start().then((v) => { el.version.textContent = 'nome ' + v + '.'; }, (e) => {
      el.notice.hidden = false;
      el.notice.textContent = 'nome did not load: ' + (e.message || e);
    });
    const wanted = new URLSearchParams(location.search).get('example');
    load(EXAMPLES.some((e) => e.id === wanted) ? wanted : 'showcase').catch(failed);
  });
};

const CSS = `
.wrap { max-height: none; }
.examples { display: flex; flex-wrap: wrap; gap: 6px; }
.button { display: inline-block; padding: 4px 10px; border-radius: 6px; border: 1px solid #8886; text-decoration: none; color: inherit; }
.primary { background: #2f55b5; color: #fff; border-color: #2f55b5; }
.button[aria-disabled=true] { opacity: .5; pointer-events: none; }
.file { color: #2f55b5; cursor: pointer; }
.file input { width: 0; height: 0; opacity: 0; position: absolute; }
.settings { border: 1px solid #8884; border-radius: 8px; padding: 4px 10px; margin: 6px 0; }
summary { cursor: pointer; font-weight: 600; }
.grid { display: flex; flex-wrap: wrap; gap: 8px 16px; align-items: end; margin: 8px 0 4px; }
.grid label { display: flex; flex-direction: column; gap: 2px; font-size: 13px; }
.grid label.check, label.check { flex-direction: row; align-items: center; gap: 5px; display: flex; }
.push { margin-left: auto; }
.work { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; margin-top: 8px; }
textarea, iframe { width: 100%; height: 640px; border: 1px solid #8884; border-radius: 8px; }
textarea { font: 12.5px/1.45 ui-monospace, Menlo, Consolas, monospace; padding: 8px; resize: vertical; tab-size: 2; white-space: pre; background: transparent; color: inherit; }
iframe { background: #888; }
pre.box { border: 1px solid #c92a2a; border-radius: 8px; padding: 8px; }
@media (max-width: 860px) { .work { grid-template-columns: 1fr; } textarea, iframe { height: 60vh; } }
`;
