# JavaScript / TypeScript quickstart

Node with ES modules, import.meta.resolve and WebAssembly support (Node 20+); npm.


Packages are **not published yet**. The instructions here consume local `bb package`
artifacts at the version `version.edn` names (`<version>` below); no registry install is implied.
See [the install table](../../README.md#install) for planned registry coordinates.
Package assembly requires the corresponding toolchain; [releasing](../releasing.md)
lists the complete maintainer setup.

Copy [the invoice HTML](../../examples/invoice/index.html) into your working
directory as `invoice.html`. The program renders it using bundled fonts and writes
`out.pdf` (C++ uses `out-cpp.pdf`). Try [the report](../../examples/report/index.html)
by copying it to the same input name. No file or HTTP resolver is needed because
both documents contain their styles and use bundled fonts.

Run `bb package --host js --host fonts`. In a fresh ESM application, install both local tarballs from `dist/js` and `dist/fonts` with `npm install --offline --ignore-scripts /path/to/3sln-nome-<version>.tgz /path/to/3sln-nome-fonts-<version>.tgz`. Save `consumer.mjs` and run `node consumer.mjs`. TypeScript declarations ship alongside the module.

```js snippet=js.mjs
import {readFile, writeFile} from 'node:fs/promises';
import {loadFrom, Medium} from '@3sln/nome';

const wasm = await readFile(new URL(import.meta.resolve('@3sln/nome/nome.wasm')));
const nome = await loadFrom(wasm);
const source = await readFile('invoice.html', 'utf8');
const pdf = await nome.engine().render(source, new Medium(794 * 64, 1123 * 64, 1123 * 64));
await writeFile('out.pdf', pdf);
```

Medium dimensions are **LayoutUnits (1/64 CSS pixel)**. This example supplies
794×1123 CSS pixels, horizontal writing mode and LTR direction as the fallback.
Author `@page` rules can replace that geometry.

Await render: the SDK resolves resources and bundled fonts asynchronously and returns owned Uint8Array bytes. Browser use needs a served wasm URL, an import map for the fonts package, and permission to fetch its exported font URLs; loading the module alone fetches no fonts. Browser setup is unverified by the Node snippet. System fonts are unavailable. A fatal wasm trap invalidates that module instance; create a new one before rendering again.

Use this binding’s Config setting/limit methods before constructing the engine.
`forms` set to `interactive` makes HTML controls fillable PDF fields.
`config.attach(name, bytes, {mime, relationship})` embeds a file (Factur-X with
`factur-x` and `PDF/A-3b`); `object-streams` `on` packs the PDF. `encryption`
`aes-256` takes its keys from `crypto.getRandomValues`, which the SDK hands the
module before every render and every config of that module reads; `load(path,
{fixedEntropy})` fixes the seed for tests only. A raw wasm embedder calls `nome_entropy` with random bytes first,
or encryption refuses `entropy-unavailable`.
See [settings](../settings.md), the [generated limits](../limits.md),
[fonts](../fonts.md) and [resolver security](../security.md). External resource
schemes are opt-in. Pin resource bytes and keep bundled fonts for the
[determinism promise](../determinism.md).

`bb docs --check` compiles and executes the exact displayed source against
the local packaged artifact and compares its PDF with the checked-in invoice.
Platform-specific install commands above are instructions, not a claim of
executed Windows/Linux validation.

## Threads

A long document's independent units run on the config's executor (PP0, D1472):

```js unverified: a fragment of a config; bb driver's --stage=stress and bb capi drive the executor in every binding
const nome = await load("nome.wasm", { threads: 8 }); // accepted; serial today
```

The module is `wasm32-unknown-unknown`, which has no threads, so `threads` is accepted and every unit runs on the calling thread; a threaded module (docs/research/parallel-pages.md §3.3) will honour it.

The default is serial and is the byte reference; **any thread count gives the same bytes**. nome wraps each unit: it runs under the engine's settings on whatever thread runs it, its failure is caught, the lowest-index one is re-raised after the join, and an executor that skips, repeats or abandons a unit is refused with `executor-contract`. Today the units are a resolve's image decodes and, 64 pages at a time, the pages' display lists and their deflated streams (PP1, PP2), each embedded face's subset and streams, the paint inputs' box rows, 2,048 boxes at a time (PP3), and, when an executor is configured, the text pass's leaf paragraphs, 32 at a time (PP4); B21's later jobs join as they land ([threads](../settings.md#threads-the-executor)).

## Pack requests

A render whose warnings name a missing hyphenation dictionary, word list or
font can ask for it from nome's pinned catalogue (D1462; emon's pack SDK in
nome's names). The default asks nothing; give the config a `Packs` to answer:
the hook fetches, provides bytes, declines or defers each request; every byte
is checked against the request's size and SHA-256; what is obtained is
cached (the `nome` command's cache) and the document rendered again, and what
is not falls back with a note. A request whose `redistributable` is false is
copyleft-only and the end user's choice: show its licence and URL. See
[settings](../settings.md#pack-requests).

To fail instead of falling back (D1473), make the handler required with
`.required(true)`: a render with a request that ended without its bytes rejects with
`pack-required: NOTE | NOTE`. A character's font request follows its
element's `lang` as the fallback does (`zh-Hant` Han asks for cjk-tc).

```js unverified: a sketch of the calls; bb packs drives them in every binding
import {Packs, httpPackFetcher, detectPackCache} from "@3sln/nome";
const packs = Packs.defaults() // auto, fetch(), Cache Storage / IndexedDB / the node cache
  .onPackNeeded(async (r) => r.redistributable ? {action: "fetch"}
                                               : (await askUser(r.licence, r.urls[0])) ? {action: "fetch"} : {action: "decline"});
packs.onPackStatus((s) => console.log(s.pack, Packs.stateName(s.state), s.source));
const pdf = await nome.config().packs(packs).build().render(source, medium);
console.log(packs.takeNotes());
```
The document input is a built DOM; `Expand(html)` is the HTML compiler and `ExpandTree`. To feed a DOM from a parser you bring, see [Bring your own parser](dom-input.md).
