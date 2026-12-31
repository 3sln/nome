# C# quickstart

.NET 8 SDK or newer compatible SDK.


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

Run `bb package --host csharp`. Create a console app, add `dist/csharp` as a local NuGet source, and add `Nome` version `<version>`. Replace `Program.cs` below and run `dotnet run -c Release`. The package embeds bundled fonts.

```csharp snippet=Program.cs
using System.IO;
using Nome;

var engine = new Engine(Engine.NewConfig());
var medium = new Medium(794 * 64, 1123 * 64, 1123 * 64, 0, 0);
var pdf = engine.Render(File.ReadAllText("invoice.html"), medium);
File.WriteAllBytes("out.pdf", pdf);
```

Medium dimensions are **LayoutUnits (1/64 CSS pixel)**. This example supplies
794×1123 CSS pixels, horizontal writing mode and LTR direction as the fallback.
Author `@page` rules can replace that geometry.

The staged API leaves `Resolve` to you: it is what prepares a document's
pictures, so `Emit` refuses a never-resolved document that has an `img`, an
inline `svg`, or an `object`, `embed`, `video` poster or image `input` naming a
picture, with `resolve-required` (D1494, D1565) instead of
leaving them out -- call `Resolve` before `Project` and `Emit`. `Render` always
resolves.

Every failure an entry point meets is a `Nome.NomeException` (D1484): `Kind` is `limit` (a [generated limit](../limits.md) reached; ``Name`` is the limit, `pixels-total`), `refused` (a named refusal such as `pdf-ua-figure-alt` or `pack-required`), `tree` (a document that is not a tree), `config` (a setting, limit or pack nome does not have), `executor` (`executor-contract`) or `internal` (a bug in nome, or your own callback's exception: the kind says so and `InnerException` keeps the original exception and its stack), the same words in every SDK, and `Message` is the sentence every host prints. Nothing else escapes `Render`, the stages, the compilers, the `TreeBuilder` or the validating `Config` setters, and the engine renders again after one. An engine's settings and limits are in force for its own calls only and are never left on the thread (D1495).

Use this binding’s Config setting/limit methods before constructing the engine.
`forms` set to `interactive` makes HTML controls fillable PDF fields.
`Config.Attach` embeds a file (Factur-X with `factur-x` and `PDF/A-3b`), and
`encryption` set to `aes-256` with `user-password`, `owner-password` and
`permissions` encrypts the PDF (AES-256, R6); `object-streams` `on` packs it.
Its keys come from the config's entropy source, `RandomNumberGenerator` unless
`cfg.Entropy(bytes => ...)` replaces it; `cfg.FixedEntropy(seed)` fixes it for
tests only ([encryption](../settings.md#encryption)).
See [settings](../settings.md), the [generated limits](../limits.md),
[fonts](../fonts.md) and [resolver security](../security.md). External resource
schemes are opt-in. Pin resource bytes and keep bundled fonts for the
[determinism promise](../determinism.md).

`bb docs --check` compiles and executes the exact displayed source against
the local packaged artifact and compares its PDF with the checked-in invoice.
Platform-specific install commands above are instructions, not a claim of
executed Windows/Linux validation.

## Performance

For large documents, consider setting the .NET GC's conserve-memory level:
`"System.GC.ConserveMemory": 7` in `runtimeconfig.json`, or
`DOTNET_GCConserveMemory=7` in the environment. Without it, D1230 measured the
CLR keeping a 3.4 GB committed heap over 1.4 GB resident on a 192-chapter book,
at the same CPU cost. Output is the same either way.

## Threads

A long document's independent units run on the config's executor (PP0, D1472):

```csharp unverified: a fragment of a config; bb driver's --stage=stress and bb capi drive the executor in every binding
cfg.Executor(Nome.Executors.Workers(8)); // Parallel.For, MaxDegreeOfParallelism 8
```

The default is serial and is the byte reference; **any thread count gives the same bytes**. nome wraps each unit: it runs under the engine's settings on whatever thread runs it, its failure is caught, the lowest-index one is re-raised after the join, and an executor that skips, repeats or abandons a unit is refused with `executor-contract`. Today the units are a resolve's image decodes and, 64 pages at a time, the pages' display lists and their deflated streams (PP1, PP2), each embedded face's subset and streams, the paint inputs' box rows, 2,048 boxes at a time (PP3), and, when an executor is configured, the text pass's leaf paragraphs, 32 at a time (PP4), and the layout facts' box rows, 2,048 boxes at a time (PP5); B21's later jobs join as they land ([threads](../settings.md#threads-the-executor)).

## Raster backends

```csharp unverified: a fragment of a config; bb limits' raster scenario runs these calls in every host
sealed class Mine : Nome.IRasterBackend {
    public string Name => "mine";
    public IReadOnlyList<string> Capabilities => new[] { "fill", "clip", "glyph-outline" };
    // public Nome.RasterConcurrency Concurrency => Nome.RasterConcurrency.Serial; // default Concurrent
    public Nome.IRasterSession Open() => new Session();
    sealed class Session : Nome.IRasterSession {
        public void Define(Nome.RasterResource r) { /* keep r.Id's font, image, picture or gradient */ }
        public void Render(Nome.RasterUnit u, byte[] dst) { /* u.Tape (raster tape v3) -> dst, Width*Height*4 samples */ }
        public void Notice(string note) => Console.Error.WriteLine(note); // optional
        public void Dispose() {}
    }
}
cfg.RasterBackend(new Mine()); // Nome.RasterBackends.BuiltinTape() is the built-in behind the port
```

A unit the backend declares every capability for (and every word of its frame format) -- a PNG page, a raster island of a PDF or SVG page, or a filter primitive -- is lowered to a raster tape v3 stream and drawn by a session of the backend; any other is drawn by the built-in rasteriser, and the session hears one sentence a unit saying which and why. The `quality` setting picks the tier: `thumbnail`, `draft` and `preview` (the default) are fast, `review` and `master` always use the built-in. A session opens at a render's first raster unit and closes when the render ends; each resource a unit names (a font, image, picture or gradient, by content id) is defined on it once. `Render` fills `dst` with width x height x 4 samples in the unit's frame format and, by default (`Concurrency` is `RasterConcurrency.Concurrent`), may run on several threads at once; a `Serial` backend is called one call at a time. A failing backend (an exception, or an `Open` that gives no session) fails the render with the named error `raster-backend-failed` (a `NomeException`), with no retry on the built-in. Output identity is per backend: the built-in's bytes are the reference, and the built-in behind the port (`builtin-tape`) gives exactly them ([raster backends](../raster-backend.md)).

## Writing to a stream

`RenderTo` writes the PDF to a `Stream` as it is made (BG1a, D1623): the same
bytes as `Render`, without the whole file in memory. Pages reach the stream as
their 64-page window is deflated; fonts and the page tree come last (D1630). An
imposed job's page streams wait in an `ISpill` (default `Spill.Memory()`); the
library never writes to disk itself.

```csharp unverified: bb limits' sink scenario runs these calls in every host
using var output = System.IO.File.Create("out.pdf");
engine.RenderTo(source, medium, output); // or EmitTo(projection, doc, output)
```

A stream that throws is the `NomeException` `sink-failed` (kind `refused`, the
exception its inner one), a spill that fails `spill-failed`; the stream is not
closed and may hold a prefix of the file. `Config.Spill(open)` supplies an
embedder's spill, disposed after its emission.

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
`.Required(true)`: a render with a request that ended without its bytes throws a `NomeException` (kind `refused`) with
`pack-required: NOTE | NOTE`. A character's font request follows its
element's `lang` as the fallback does (`zh-Hant` Han asks for cjk-tc).

```csharp unverified: a sketch of the calls; bb packs drives them in every binding
var pk = Nome.Packs.Defaults()
    .OnPackNeeded(r => r.Redistributable ? Nome.Packs.PackDecision.Fetch() : Nome.Packs.PackDecision.Decline())
    .OnPackStatus(s => Console.Error.WriteLine(s.Pack + " " + Nome.Packs.StateName(s.State)));
var cfg = Nome.Engine.NewConfig().Packs(pk);
byte[] pdf = new Nome.Engine(cfg).Render(source, medium);
foreach (var n in pk.TakeNotes()) Console.Error.WriteLine(n);
```
The document input is a built DOM; `Expand(html)` is the HTML compiler and `ExpandTree`. To feed a DOM from a parser you bring, see [Bring your own parser](dom-input.md).

The library's version is `Nome.Engine.Version` (version.edn's, as the package was packed; D1536).

## Generators

A **generator** is a data-driven expander for a custom element (BG3a, D1698;
[SPEC 2.0.5](../../SPEC.md#205-generators-data-driven-expanders-bg3a-d1698)):
`cfg.Generator(tag, open, new GenOptions { Token = t, Replayable = r })` with `GeneratorSource open` (`Frame (Context ctx)`) answering a `Frame(head, tail, rows)`, and `IGenerator : IDisposable`: `string Next(int want)` (null at the end) / `Dispose()`, the close. Its open function is called with the element's context and answers a
frame -- the `head` and `tail` of the element's shadow root, e.g.
`<style>…</style><table><thead>…</thead><tbody>` and `</tbody></table>` -- and
a row source, whose `Next` is pulled for chunks of rows until it says they have
ended. `want` is a hint, about one and a half pages of rows. The rows go into
the shadow root only, between the head and the tail, so the generator ships its
own sheet in `head`; the PDF is byte for byte the same document with the rows
written as a declarative shadow root.

- `Dispose` runs exactly once for every row source open answered: after the
  last chunk, after an error and after a refusal alike.
- An exception from `open`, `Next` or `Dispose` is the `NomeException` `generator-failed` (`refused`), naming the tag and the place
  (`failed at chunk 3`, `failed opening`, `failed closing`); the embedder's exception is its `InnerException`.
- Each chunk is read once a render (memoised: the render a `Packs` answer runs again replays the chunks; with `Replayable = true` nome keeps nothing and opens the generator again for each pass).
- Every byte of the frames and chunks counts against the
  [`generated-bytes` limit](../limits.md) (default 1 GiB) and every chunk
  against the `work` gas, so a source that never ends is refused by name.

The financial report from a row source, an in-memory list standing in for a
database cursor (2,000 rows, 37 pages):

```csharp unverified: compiled and run in D1698; bb limits' generators scenario drives this API in every host
using Nome;

var cfg = Engine.NewConfig().Generator("x-ledger",
    ctx => new Frame(Ledger.Head, Ledger.Tail, new Ledger(Ledger.Query(ctx.Attr("year")))),
    new GenOptions { Token = "ledger@1" });
var engine = new Engine(cfg);
string source = "<!doctype html><html lang=\"en\"><head><title>Annual report</title></head>"
    + "<body><h1>Annual report 2026</h1><x-ledger year=\"2026\"></x-ledger></body></html>";
byte[] pdf = engine.Render(source, new Medium(794 * 64, 1123 * 64, 1123 * 64, 0, 0)); // NomeException: generator-failed, ...
System.IO.File.WriteAllBytes("report.pdf", pdf);

/// A ledger row, as a database reader scans it (amounts in cents).
record Row(string Code, string Name, long[] Q);

/// The generator: `want` rows a chunk from the cursor; Dispose releases it.
sealed class Ledger : IGenerator {
    public const string Head = "<style>table { border-collapse: collapse; width: 100% } th, td { padding: 1px 4px }"
        + " td.n { text-align: right } tr:nth-child(even) td { background: #f4f4f4 }</style>"
        + "<table><thead><tr><th>Code</th><th>Account</th><th>Q1</th><th>Q2</th><th>Q3</th><th>Q4</th><th>FY</th></tr></thead><tbody>";
    public const string Tail = "</tbody></table>";

    /// Stands in for a DbDataReader: an in-memory list read in order.
    public static System.Collections.Generic.List<Row> Query(string year) {
        var rows = new System.Collections.Generic.List<Row>();
        for (int i = 0; i < 2000; i++)
            rows.Add(new Row($"{1000 + i:D4}", "Account " + i, new long[] { i * 1234L, -i * 77L, i * 501L, i * 9L }));
        return rows;
    }

    static string Money(long c) {
        string s = $"{System.Math.Abs(c) / 100}.{System.Math.Abs(c) % 100:D2}";
        return c < 0 ? "(" + s + ")" : s;
    }

    readonly System.Collections.Generic.IEnumerator<Row> cursor;
    bool more;
    public Ledger(System.Collections.Generic.List<Row> rows) { cursor = rows.GetEnumerator(); more = cursor.MoveNext(); }

    public string Next(int want) {
        if (!more) return null;
        var b = new System.Text.StringBuilder();
        for (int i = 0; i < want && more; i++, more = cursor.MoveNext()) {
            var r = cursor.Current;
            b.Append("<tr><td>").Append(System.Net.WebUtility.HtmlEncode(r.Code)).Append("</td><td>")
             .Append(System.Net.WebUtility.HtmlEncode(r.Name)).Append("</td>");
            foreach (long v in r.Q) b.Append("<td class=\"n\">").Append(Money(v)).Append("</td>");
            b.Append("<td class=\"n\">").Append(Money(r.Q[0] + r.Q[1] + r.Q[2] + r.Q[3])).Append("</td></tr>");
        }
        return b.ToString();
    }

    public void Dispose() => cursor.Dispose(); // reader.Dispose()
}
```

## Lazy expansion

After the resolve phase, `doc.LazyEligibility(engine)` (a `string`) says which shadow hosts this engine expanded could be laid out lazily, as layout reaches them (BG2, ROADMAP): a line per host in the order it was expanded, its tag name, its node number and `lazy`, or `eager` and the first reason it is not (`x-ledger 12 eager intrinsic-ancestor`), and "" when the engine expanded none. The rule and the eight reasons are [SPEC 2.0.4](../../SPEC.md#204-lazy-expansion-which-hosts-may-be-laid-out-as-they-are-reached-bg2a-d1642). Every render is still eager; the report says what a later release will do.

## Supported API

Only what this guide names is the supported API (D1571); anything else may change in any 0.x release. The generated classes and the runtime they call (`Port`, with its `Assert*` helpers) are `internal`, and so are the layout-inspection methods the gates read (`Document.BoxTree`, `BoxAt`, `Display`, `LayoutFacts`, `TextPass`, `PaintBoxes`, `Marshal`, `Projection.DisplayList`, `Rounds`, `Engine.SettingOf`, the arena fields) and the `QuirksSheet`/`HintsSheet`/`EncodingSheet` style sheets. The namespace is `Nome`, as the package id is.
