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

Await render: the SDK resolves resources and bundled fonts asynchronously and returns owned Uint8Array bytes. Browser use needs a served wasm URL, an import map for the fonts package, and permission to fetch its exported font URLs; loading the module alone fetches no fonts. Browser setup is unverified by the Node snippet. System fonts are unavailable. A fatal wasm trap invalidates that module instance; create a new one before rendering again. A failure the module raises is an `Error` with `fatal: true`, nome's own sentence as its `message`, `kind` one of the six words every SDK uses (D1484, D1533: `limit`, `refused`, `tree`, `config`, `executor` or `internal`) and `code` the diagnostic's name (`pixels-total`, `pdf-ua-title`; JavaScript's own `name` stays the constructor's). Every other error the SDK throws carries the same two fields (D1535): a refusal the module answers without trapping (a registration kin refuses, kind `config`; a tree, kind `tree`) and the SDK's own checks of an argument or a handle, kind `config`; those are not `fatal`.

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

A long document's independent units run on the engine's executor (PP0, D1472). In JavaScript that is the **threaded module** (D1498): `nome-threads.wasm`, shipped beside `nome.wasm`, built for `wasm32-wasip1-threads` -- one shared memory, a pool Worker a thread, started once by `load` and parked between renders:

```js unverified: needs a cross-origin isolated page or Node; bb wasm's threaded arm runs it
const nome = await load("nome.wasm", { threads: 8 }); // reads nome-threads.wasm beside it
console.log(nome.threads, nome.threadsFallback);      // 8 null -- or 1 and the reason
```

`threads` counts the calling thread, so 8 starts seven Workers; 0 and 1 load the serial module. `loadFrom(bytes, { threads, threadsModule })` takes the threaded module's bytes (or a compiled `WebAssembly.Module`) itself, since a browser fetches its own. `nome.terminate()` ends a threaded instance's Workers (a Node process exits without it).

**Where threads run.** The module needs `SharedArrayBuffer` and a thread that may block:

- **Node**: nothing to configure (`worker_threads`).
- **Browsers**: the page must be cross-origin isolated (`crossOriginIsolated === true`) -- served with the headers `Cross-Origin-Opener-Policy: same-origin` and `Cross-Origin-Embedder-Policy: require-corp` (or `credentialless`) -- and nome must be loaded **in a Worker**: the main thread may not block, and a render waits for its units.

Anywhere else `load` falls back to the serial module and says why in `nome.threadsFallback` (no `SharedArrayBuffer`, a page that is not isolated, the main thread, no threaded module beside `nome.wasm`). **The fallback changes the speed, never the bytes.** The threaded module's WASI imports are answered by the SDK's own shim -- random bytes, an empty environment, the clocks, stderr -- and every file and directory call is refused, so it has no filesystem and no network. A unit's failure is fatal to the instance as on the serial module, with the same error: the lowest-index unit's.

The default is serial and is the byte reference; **any thread count gives the same bytes**. nome wraps each unit: it runs under the engine's settings on whatever thread runs it, its failure is caught, the lowest-index one is re-raised after the join, and an executor that skips, repeats or abandons a unit is refused with `executor-contract`. A pool Worker that traps outside a unit (out of memory, out of stack) finishes the instance with `threads-stopped` (kind `refused`, fatal), its own trap in the error's `workerTrap` (D1773). Today the units are a resolve's image decodes and, 64 pages at a time, the pages' display lists and their deflated streams (PP1, PP2), each embedded face's subset and streams, the paint inputs' box rows, 2,048 boxes at a time (PP3), and, when an executor is configured, the text pass's leaf paragraphs, 32 at a time (PP4), and the layout facts' box rows, 2,048 boxes at a time (PP5); B21's later jobs join as they land ([threads](../settings.md#threads-the-executor)).

## Raster backends

Use `config.rasterBackend({name, capabilities, concurrency?, open})` before
`build()` to register a [raster backend](../raster-backend.md). `open()`
returns the session `{define(resource), render(unit, dst), notice?(sentence), close?()}`,
opened at a render's first raster unit and closed when it ends. `define`
gets each resource a unit names once (`{id: bigint, kind, width, height, flags,
data: Uint8Array}`); `render` draws `unit` (`{kind, index, width, height, dpi,
format, surface, frame, damage, tape: Uint8Array}`; `surface`, `frame` and
`damage.previous` are `bigint`s) into `dst`, a `Uint8Array` of width x height x 4
samples in `unit.format` (zeroed, or holding the previous frame when
`unit.damage` is not null). Every call is synchronous and runs during emission
on the JavaScript thread that instantiated the module, so `concurrency`
(`"concurrent"` or `"serial"`) changes nothing; a returned promise is an
error. A thrown error rejects the render with `code: "raster-backend-failed"`;
the engine remains available for subsequent renders. Pass `null` to restore
the built-in. The wire format of the imports is in
[raster backends](../raster-backend.md#hosts).

## In a browser: the playground

[The playground](https://nome.3sln.com/?c=demos/playground) (D1597, a card of the
project's deck since D2002; source in `deck/`) is the browser setup, working: the
deck's demos load `nome.wasm` in a module Worker (`deck/worker/nome-worker.js`) and
render there with `loadFrom(bytes)`, so the editor stays responsive, and show the
PDF from a blob URL. `bb demo` stages the runtime the Worker loads into
`deck/runtime`; `bb deck --serve` builds the deck around it and serves it at
http://127.0.0.1:8080/.

- **Fonts.** An import map does not reach a Worker, so the bare
  `@3sln/nome-fonts` import fails there; the SDK then imports
  `../fonts/index.mjs` beside `nome.mjs`, which is where the deck's runtime serves
  the package's files (`runtime/sdk/js/nome.mjs`, `runtime/sdk/fonts/`). A face is fetched only
  when a document's `font-family` reaches it.
- **Threads.** The threaded module needs a cross-origin isolated page (the COOP
  and COEP headers above). GitHub Pages cannot send them, so the playground loads
  the serial module: the same bytes, on one thread.
- **Errors.** A refusal is fatal to its instance (`fatal: true`); the Worker
  loads a fresh one for the next render, and the page shows the error's `kind`
  and `code`.
- **Hyphenation and script packs.** The same fallback covers the other optional
  packages (D1601): where the bare `@3sln/nome-hyphenation` or
  `@3sln/nome-fonts-<pack>` import cannot resolve, the SDK imports
  `../hyphenation/index.mjs` or `../fonts-<pack>/index.mjs` beside `nome.mjs`
  (an unresolvable package is an absent one, as before). The playground serves
  `sdk/hyphenation/` (`patterns.bin`, the ten other languages' dictionaries) and
  `sdk/fonts-<pack>/` for Arabic, Hebrew, Devanagari, Bengali and Thai, and its
  Worker registers the five packs with `config.fontPack`. Nothing loads until a
  document needs it: `patterns.bin` when `hyphens: auto` meets a language the module
  lacks (English is inside it), a pack's face when text in its script is laid out.
  The four CJK packs (16 MB each) do not fit the site's 24 MiB budget and are not
  staged; the first load stays at 11.5 MiB.

`bb wasm` drives the playground card in headless Chrome (`bb demo --check`, which
builds the deck around the module and runs `bb deck --smoke`'s check): the
default example rendered through the deck's Worker must be the bytes Node renders,
a refusal must reach the page with its kind and code, the hyphenation and script
pack requests must wait for a document that needs them, a `hyphens: auto` document and
a six-script document must be Node's bytes (and differ from the same documents without
the dictionaries and packs), and no request may leave the site.

## Writing to a stream

`renderTo` hands the PDF to a function or a `WritableStream`, 64 KiB at a
time (BG1a, D1623): the same bytes as `render`. The serial module is audited to
import nothing, so it cannot call out while it emits: it holds the file as bytes
and hands it over once emission ends (the native hosts stream it).

```js unverified: bb wasm's renderTo check runs these calls
await engine.renderTo(source, medium, (chunk) => fs.writeSync(fd, chunk));
await engine.renderTo(source, medium, response.body /* any WritableStream */);
```

A sink that throws or rejects is `sink-failed` (kind `refused`).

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
import {Packs, detectPackCache} from "@3sln/nome";
const packs = Packs.defaults() // auto, fetch(), Cache Storage / IndexedDB / the node cache
  .onPackNeeded(async (r) => r.redistributable ? {action: "fetch"}
                                               : (await askUser(r.licence, r.urls[0])) ? {action: "fetch"} : {action: "decline"});
packs.onPackStatus((s) => console.log(s.pack, Packs.stateName(s.state), s.source));
const pdf = await nome.config().packs(packs).build().render(source, medium);
console.log(packs.takeNotes());
```
The document input is a built DOM; `Expand(html)` is the HTML compiler and `ExpandTree`. To feed a DOM from a parser you bring, see [Bring your own parser](dom-input.md).

The package's version is `version` (`import {version} from "@3sln/nome"`; version.edn's, as the package was packed; D1536).

## Generators

`config.generator(tag, open, { token, replayable })` registers a **generator**
(BG3b, D1706; [SPEC 2.0.5](../../SPEC.md#205-generators-data-driven-expanders-bg3a-d1698)): `open(ctx)`, which may be `async`, answers
`{ head, tail, state, rows }` -- the markup around the rows in the element's
shadow root, and the rows as an **iterator or async iterator** whose
`next(want)` answers `{ value: chunk }` and `{ done: true }` at the end (a
generator function's `yield` receives `want` from the second chunk on).
`rows.close()`, else `rows.return()`, runs exactly once on every path. An error
from `open`, `next` or close rejects the render with `generator-failed` (kind
`refused`, `code` `generator-failed`) naming the tag and the place, the error
as its `cause`. The rows are handed to the module a chunk at a time, which
charges each against `generated-bytes` and `work` (a breach traps the module, as
every limit does); the PDF is the same rows written as a declarative shadow
root, byte for byte (`bb wasm`). Chunks are memoised a render unless
`replayable`.

```js unverified: a sketch; bb wasm runs test/wasm/generators.mjs (sync and async iterators, D1706)
config.generator("x-ledger", async (ctx) => ({
  head: HEAD, tail: "</tbody></table>",
  rows: (async function* () {
    for await (const page of db.query(sql, { year: ctx.attr("year") })) yield page.map(rowHtml).join("");
  })(),
}), { token: "ledger@1" });
```

Today every host drains a generator's rows at expansion. The JS form keeps a
cursor-shaped contract for the lazy, windowed render (BG2b-4): the host will
prefetch a window of rows before a page is laid out and lay the page out again
when a window runs dry (ROADMAP BG3b).

## Lazy expansion

After the resolve phase, `engine.lazyEligibility(doc)` (a string) says which shadow hosts this engine expanded could be laid out lazily, as layout reaches them (BG2, ROADMAP): a line per host in the order it was expanded, its tag name, its node number and `lazy`, or `eager` and the first reason it is not (`x-ledger 12 eager intrinsic-ancestor`), and "" when the engine expanded none. The rule and the eight reasons are [SPEC 2.0.4](../../SPEC.md#204-lazy-expansion-which-hosts-may-be-laid-out-as-they-are-reached-bg2a-d1642). Every render is still eager; the report says what a later release will do.

## Supported API

Only what this guide names is the supported API (D1571); anything else may change in any 0.x release. Members whose names start with `_` are nome's own plumbing and not API; the gate-only pool hooks (`nome_threads_check`, `nome_threads_units`) are not in the published threaded module, so `_threadsCheck` and `_threadsUnits` answer 0 there.
