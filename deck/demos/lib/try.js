// An inline "try it" demo: a document in an editor beside the PDF nome makes of it, in this page (the deck's nome Worker). A card's demo module is
//   import { tryIt } from './lib/try.js';
//   export default tryIt({ source: '<!doctype html>…' });     // or { example: 'floats.html' }, a document runtime/examples/ holds
import { h, mount } from './dom.js';
import { render, example, pdfUrls, describe, supported, unsupportedText } from './nome-client.js';

export const tryIt = ({ source = null, example: file = null, settings = {} }) => (driver) => {
  driver.panel('Try it', (root, signal) => {
    const editor = h('textarea', { spellcheck: 'false', autocapitalize: 'off', autocomplete: 'off', 'aria-label': 'HTML and CSS' });
    const frame = h('iframe', { title: 'The PDF nome made' });
    const status = h('span', { class: 'status', role: 'status', 'aria-live': 'polite' });
    const error = h('pre', { class: 'error', hidden: true });
    const button = h('button', { class: 'primary' }, 'Render');
    const toUrl = pdfUrls(signal);
    mount(root, CSS, h('div', { class: 'wrap' },
      h('div', { class: 'row' }, button, status, h('span', { class: 'muted small push' }, 'Edit the source and render again; nothing leaves this page.')),
      h('div', { class: 'work' }, editor, h('div', {}, frame, error))));
    let generation = 0;
    const go = async () => {
      const mine = ++generation;
      status.className = 'status';
      status.textContent = 'Rendering…';
      try {
        const r = await render(editor.value, { settings });
        if (mine !== generation || signal.aborted) return;
        status.textContent = describe(r);
        if (r.type === 'done') { frame.src = toUrl(r.pdf); frame.hidden = false; error.hidden = true; }
        else { status.className = 'status error'; error.textContent = `kind: ${r.kind}\ncode: ${r.code || '(none)'}\n\n${r.message}`; error.hidden = false; frame.hidden = true; }
      } catch (e) {
        status.className = 'status error';
        status.textContent = 'Error: ' + (e.message || e);
      }
    };
    button.addEventListener('click', go);
    editor.addEventListener('keydown', (e) => { if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); go(); } });
    if (!supported) { status.className = 'status error'; status.textContent = unsupportedText; return; }
    (source !== null ? Promise.resolve(source) : example(file)).then((text) => { editor.value = text; return go(); }, (e) => { status.textContent = 'Error: ' + e.message; });
  });
};

const CSS = `
.work { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
textarea, iframe { width: 100%; height: 460px; border: 1px solid #8884; border-radius: 8px; }
textarea { font: 12px/1.45 ui-monospace, Menlo, Consolas, monospace; padding: 8px; resize: vertical; white-space: pre; background: transparent; color: inherit; }
iframe { background: #888; }
.primary { background: #2f55b5; color: #fff; border-color: #2f55b5; }
.push { margin-left: auto; }
@media (max-width: 760px) { .work { grid-template-columns: 1fr; } }
`;
