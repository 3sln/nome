# Rust quickstart

Rust 2021 toolchain; Cargo.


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

Run `bb package --host rust`. Unpack `dist/rust/nome-<version>.crate` and add a Cargo path dependency on its `nome-<version>` directory. Save the program as `src/main.rs`, then run `cargo run --release`.

```rust snippet=rust.rs
use nome::{Config, Engine, Medium};

fn main() -> std::io::Result<()> {
    let source = std::fs::read_to_string("invoice.html")?;
    let config = Config::new();
    let engine = Engine::new(&config);
    let medium = Medium {
        inline: 794 * 64, first_room: 1123 * 64, next_room: 1123 * 64,
        mode: 0, dir: 0,
    };
    let pdf = engine.render(&source, medium).map_err(std::io::Error::other)?;
    std::fs::write("out.pdf", pdf)
}
```

Medium dimensions are **LayoutUnits (1/64 CSS pixel)**. This example supplies
794×1123 CSS pixels, horizontal writing mode and LTR direction as the fallback.
Author `@page` rules can replace that geometry.

The staged API leaves `resolve` to you: it is what prepares a document's
pictures, so `emit` refuses a never-resolved document that has an `img`, an
inline `svg`, or an `object`, `embed`, `video` poster or image `input` naming a
picture, with `resolve-required` (D1494, D1565) instead of
leaving them out -- call `resolve` before `project` and `emit`. `render` always
resolves.

**nome never panics at its caller** (D1484): `render`, the stages (`expand`,
`expand_tree`, `parse`, `parse_tree`, `settle`, `step`, `resolve`, `project`,
`emit`), the compilers, `Packs::answer` and the validating `Config` setters
(`setting`, `limit`, `font_pack`, `attach`, `output_intent`, `hyphenation`,
`segmentation`, `pack`) return `Result<_, nome::Error>`. `Error::kind()` is a
`nome::ErrorKind` (its word is `as_str()`, and `Display`) -- `Limit` (a
[generated limit](../limits.md) reached; the error's `name()` is the limit,
`pixels-total`), `Refused` (a named refusal such as
`pdf-ua-figure-alt` or `pack-required`), `Tree` (a document that is not a tree;
a `TreeBuilder`'s `TreeError` converts with `?`), `Config`, `Executor`
(`executor-contract`) or `Internal` (a bug in nome, or a panic in your own
callback: the kind says so and `backtrace()` says where) -- and `message()` is the sentence every host prints
for that diagnostic. Inside, the engine still unwinds to its boundary, where
`catch_unwind` turns it into the `Err` and every thread-local the stage
installed (executor, settings, limits, dictionaries) is restored, so the
engine renders again; while it runs, nome's panic hook keeps a caught panic off
stderr and chains to yours otherwise. **A `panic = "abort"` build cannot
unwind**, so there a refusal still aborts the process: keep the default
`panic = "unwind"` to get the errors. File I/O errors in this example
propagate through Result. Engine owns a cloned configuration; configure
it before construction. Native settings/limits installation still follows the
execution-thread lifetime described in [settings](../settings.md).

Use this binding’s Config setting/limit methods before constructing the engine.
`forms` set to `interactive` makes HTML controls fillable PDF fields.
`Config::attach` embeds a file (Factur-X with `factur-x` and `PDF/A-3b`), and
`encryption` set to `aes-256` with `user-password`, `owner-password` and
`permissions` encrypts the PDF (AES-256, R6); `object-streams` `on` packs it.
Its keys come from the config's entropy source, the platform's CSPRNG unless
`cfg.entropy(|buf| ...)` replaces it; `cfg.fixed_entropy(seed)` fixes it for tests
only ([encryption](../settings.md#encryption)).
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

```rust unverified: a fragment of a config; bb driver's --stage=stress and bb capi drive the executor in every binding
cfg.threads(8); // ThreadsExecutor on std::thread::scope, no crate
// or cfg.executor(Some(Arc::new(MyPool))) with `impl nome::Executor for MyPool`,
// e.g. rayon: pool.install(|| (0..n).into_par_iter().for_each(|i| job(i)))
```

The default is serial and is the byte reference; **any thread count gives the same bytes**. nome wraps each unit: it runs under the engine's settings on whatever thread runs it, its failure is caught, the lowest-index one is re-raised after the join, and an executor that skips, repeats or abandons a unit is refused with `executor-contract`. Today the units are a resolve's image decodes and, 64 pages at a time, the pages' display lists and their deflated streams (PP1, PP2), each embedded face's subset and streams, the paint inputs' box rows, 2,048 boxes at a time (PP3), and, when an executor is configured, the text pass's leaf paragraphs, 32 at a time (PP4), and the layout facts' box rows, 2,048 boxes at a time (PP5); B21's later jobs join as they land ([threads](../settings.md#threads-the-executor)).

## Raster backends

```rust unverified: a fragment of a config; bb limits' raster scenario runs these calls in every host
struct Mine;
impl nome::RasterBackend for Mine {
    fn name(&self) -> &str { "mine" }
    fn capabilities(&self) -> Vec<String> { vec!["fill".into(), "clip".into(), "image".into(), "glyph-outline".into()] }
    fn concurrency(&self) -> nome::RasterConcurrency { nome::RasterConcurrency::Concurrent } // the default; Serial for one thread
    fn open(&self) -> Result<Box<dyn nome::RasterSession>, String> { Ok(Box::new(MySession::default())) }
}
#[derive(Default)]
struct MySession { /* the resources defined on it, by id */ }
impl nome::RasterSession for MySession {
    fn define(&self, r: &nome::RasterResource) -> Result<(), String> { todo!() } // once per id
    fn render(&self, u: &nome::RasterUnit, dst: &mut [u8]) -> Result<(), String> { todo!() }
    fn notice(&self, note: &str) { eprintln!("{note}") } // optional
    fn close(&self) {}                                     // optional
}
cfg.raster_backend(Some(std::sync::Arc::new(Mine))); // nome::TapeBackend is the built-in behind the port
```

A backend makes a **session** per render: `open` is called at the render's first raster unit and `close` when the render ends. A unit the backend declares every capability and frame-format word for -- a PNG page, a raster island of a PDF or SVG page, or a filter primitive -- at a fast `quality` preset (`thumbnail`, `draft`, `preview`, the default) is lowered to a raster tape v3 stream and drawn by it; any other, and every unit at `review` and `master`, is drawn by the built-in rasteriser, and the session hears one sentence a unit saying which and why. Before a unit, nome `define`s each resource it names (`nome::RasterResource`: a 64-bit content `id`, `kind` `font`, `image`, `picture`, `gradient` or `empty`, `width`, `height`, `flags`, `data`) that the session does not hold yet; the stream's references are indices into its resource table of those ids. `render` gets a `nome::RasterUnit` (`kind`, `index`, `width`, `height`, `dpi`, `format: nome::RasterFrameFormat`, `surface`, `frame`, `damage: Option<nome::RasterDamage>`, `tape`) and fills `dst` with `width * height * 4` samples in the unit's format, premultiplied RGBA8 for the display format; with a damage hint `dst` holds the previous frame's pixels and only the regions need drawing. A `Concurrent` session's `render` and `notice` may run on several threads at once; a `Serial` one is called once at a time. A session call that errs or panics, or an `open` that errs, fails the render with the named error `raster-backend-failed`, with no retry on the built-in. Output identity is per backend: the built-in's bytes are the reference, and the built-in behind the port (`nome::TapeBackend`, `builtin-tape`) gives exactly them; `nome::raster_capabilities()` lists every word ([raster backends](../raster-backend.md)). The CLI's Vello backends are a complete example (`host/raster-vello`, crate `nome-raster-vello`: one tape walker, a CPU and a GPU engine).

## Writing to a stream

`render_to` writes the PDF to any `std::io::Write` as it is made (BG1a, D1623):
the same bytes as `render`, without the whole file in memory. Pages reach the
writer as their 64-page window is deflated; fonts and the page tree come last
(D1630). An imposed job's page streams wait in a `Spill` (the default
`MemorySpill`); the library never writes to disk itself.

```rust unverified: bb limits' sink scenario runs these calls in every host
let mut w = std::io::BufWriter::new(std::fs::File::create("out.pdf")?);
engine.render_to(&mut w, &source, medium)?; // or emit_to(&mut w, &mut projection, &mut doc)
cfg.spill(|| Ok(Box::new(nome::MemorySpill::default()) as Box<dyn nome::Spill>)); // or an embedder's own store
```

A writer that fails is the error `sink-failed` (kind `refused`), a spill that
fails `spill-failed`; the writer may then hold a prefix of the file.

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
`.required(true)`: a render with a request that ended without its bytes returns the `Err` (kind `Refused`)
`pack-required: NOTE | NOTE`. A character's font request follows its
element's `lang` as the fallback does (`zh-Hant` Han asks for cjk-tc).

```rust unverified: a sketch of the calls; bb packs drives them in every binding
use nome::packs::{Packs, PackDecision};
let pk = std::rc::Rc::new(Packs::defaults()
    .on_pack_needed(|r| if r.redistributable { PackDecision::Fetch } else { PackDecision::Decline })
    .on_pack_status(|s| eprintln!("{} {}", s.pack, s.state.name())));
let mut cfg = nome::Config::new();
cfg.packs(Some(pk.clone()));
let pdf = nome::Engine::new(&cfg).render(&source, medium)?; // pack-required is an Err
for n in pk.take_notes() { eprintln!("{n}"); }
```
The document input is a built DOM; `Expand(html)` is the HTML compiler and `ExpandTree`. To feed a DOM from a parser you bring, see [Bring your own parser](dom-input.md).

The library's version is `nome::version()` (version.edn's, as the crate was packaged; D1536).

## Generators

A **generator** is a data-driven expander for a custom element (BG3a, D1698;
[SPEC 2.0.5](../../SPEC.md#205-generators-data-driven-expanders-bg3a-d1698)):
`cfg.generator(tag, open, nome::GenOptions { token, replayable })` with `open: Fn(&mut nome::Context) -> Result<(nome::Frame, Box<dyn nome::Generator>), nome::GenError>` and the `nome::Generator` trait `next(&mut self, want) -> Result<Option<String>, GenError>` / `close(&mut self) -> Result<(), GenError>` (`GenError` is `Box<dyn std::error::Error + Send + Sync>`). Its open function is called with the element's context and answers a
frame -- the `head` and `tail` of the element's shadow root, e.g.
`<style>…</style><table><thead>…</thead><tbody>` and `</tbody></table>` -- and
a row source, whose `next` is pulled for chunks of rows until it says they have
ended. `want` is a hint, about one and a half pages of rows. The rows go into
the shadow root only, between the head and the tail, so the generator ships its
own sheet in `head`; the PDF is byte for byte the same document with the rows
written as a declarative shadow root.

- `close` (default: nothing to close) runs exactly once for every row source open answered: after the
  last chunk, after an error and after a refusal alike.
- An `Err` from `open`, `next` or `close` is the `nome::Error` `generator-failed` (`refused`), naming the tag and the place
  (`failed at chunk 3`, `failed opening`, `failed closing`); the embedder's error is its `std::error::Error::source()`.
- Each chunk is read once a render (memoised: the render a `Packs` answer runs again replays the chunks; with `replayable: true` nome keeps nothing and opens the generator again for each pass).
- Every byte of the frames and chunks counts against the
  [`generated-bytes` limit](../limits.md) (default 1 GiB) and every chunk
  against the `work` gas, so a source that never ends is refused by name.

The financial report from a row source, an in-memory list standing in for a
database cursor (2,000 rows, 37 pages):

```rust unverified: compiled and run in D1698; bb limits' generators scenario drives this API in every host
use nome::{Config, Engine, Frame, GenError, GenOptions, Generator, Medium};

/// A ledger row, as a database cursor scans it (amounts in cents).
struct Row { code: String, name: String, q: [i64; 4] }

/// Stands in for a database cursor: an in-memory vector read in order.
struct Cursor { rows: Vec<Row>, at: usize }

fn query(_year: &str) -> Cursor {
    let rows = (0..2000).map(|i: i64| Row { code: format!("{:04}", 1000 + i), name: format!("Account {}", i),
                                     q: [i * 1234, -i * 77, i * 501, i * 9] }).collect();
    Cursor { rows, at: 0 }
}

fn money(c: i64) -> String {
    let s = format!("{}.{:02}", c.abs() / 100, c.abs() % 100);
    if c < 0 { format!("({})", s) } else { s }
}

fn escape(s: &str) -> String { s.replace('&', "&amp;").replace('<', "&lt;").replace('>', "&gt;") }

const HEAD: &str = "<style>table { border-collapse: collapse; width: 100% } th, td { padding: 1px 4px }\
 td.n { text-align: right } tr:nth-child(even) td { background: #f4f4f4 }</style>\
<table><thead><tr><th>Code</th><th>Account</th><th>Q1</th><th>Q2</th><th>Q3</th><th>Q4</th><th>FY</th></tr></thead><tbody>";
const TAIL: &str = "</tbody></table>";

/// The generator: `want` rows a chunk from the cursor.
struct Ledger { cur: Cursor }

impl Generator for Ledger {
    fn next(&mut self, want: usize) -> Result<Option<String>, GenError> {
        if self.cur.at >= self.cur.rows.len() { return Ok(None); }
        let mut b = String::new();
        for r in self.cur.rows.iter().skip(self.cur.at).take(want) {
            let fy: i64 = r.q.iter().sum();
            b.push_str(&format!("<tr><td>{}</td><td>{}</td><td class=\"n\">{}</td><td class=\"n\">{}</td>\
<td class=\"n\">{}</td><td class=\"n\">{}</td><td class=\"n\">{}</td></tr>",
                escape(&r.code), escape(&r.name), money(r.q[0]), money(r.q[1]), money(r.q[2]), money(r.q[3]), money(fy)));
        }
        self.cur.at = (self.cur.at + want).min(self.cur.rows.len());
        Ok(Some(b))
    }
    fn close(&mut self) -> Result<(), GenError> { Ok(()) } // release the cursor
}

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let mut cfg = Config::new();
    cfg.generator("x-ledger", |ctx: &mut nome::Context| {
        let cur = query(&ctx.attr("year")); // the database query
        Ok((Frame { head: HEAD.to_string(), tail: TAIL.to_string(), state: String::new() },
            Box::new(Ledger { cur }) as Box<dyn Generator>))
    }, GenOptions { token: Some("ledger@1".to_string()), replayable: false });
    let engine = Engine::new(&cfg);
    let source = "<!doctype html><html lang=\"en\"><head><title>Annual report</title></head>\
<body><h1>Annual report 2026</h1><x-ledger year=\"2026\"></x-ledger></body></html>";
    let medium = Medium { inline: 794 * 64, first_room: 1123 * 64, next_room: 1123 * 64, mode: 0, dir: 0 };
    let pdf = engine.render(source, medium)?; // Err: generator-failed, generated-bytes, work ...
    std::fs::write("report.pdf", pdf)?;
    Ok(())
}
```

## Lazy expansion

After the resolve phase, `doc.lazy_eligibility(&engine)` (a `String`) says which shadow hosts this engine expanded could be laid out lazily, as layout reaches them (BG2, ROADMAP): a line per host in the order it was expanded, its tag name, its node number and `lazy`, or `eager` and the first reason it is not (`x-ledger 12 eager intrinsic-ancestor`), and "" when the engine expanded none. The rule and the eight reasons are [SPEC 2.0.4](../../SPEC.md#204-lazy-expansion-which-hosts-may-be-laid-out-as-they-are-reached-bg2a-d1642). Every render is still eager; the report says what a later release will do.

## Supported API

Only what this guide names is the supported API (D1571); anything else may change in any 0.x release. The crate also exports nome's own plumbing, because its CLI and its C, pod and Wasm facades are built from the same sources: `nome::port`, `nome::nome` (the generated modules) and `nome::nome_api`, and the layout-inspection methods its gates read (`Document::box_tree`, `box_at`, `display`, `layout_facts`, `text_pass`, `paint_boxes`, `marshal`, `unmarshal`, `Projection::display_list`, `rounds`, `uni_pairs`, `Config::setting_of` and the arena fields), and the eager-window oracle's (`Engine::ew_prepare`, `ew_render`, `Document::ew_groups`, `ew_window`, `ew_restore`, `ew_diff`, `ew_diff_tree`, D1890; the window loop's `Engine::ew_loop_render`, `ew_loop_render_to`, `Document::ew_features`, `ew_doc_flags`, D1897). They are `#[doc(hidden)]`, so they are not in the crate's documentation, and they are not part of the no-panic promise.
