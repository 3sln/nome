# Java quickstart

JDK 21 or newer; Maven for package assembly.

On Linux, opening a non-ASCII input path needs a UTF-8 locale on the JVM process
(`LC_ALL`/`LANG`, e.g. `C.UTF-8`): the JVM's `sun.jnu.encoding`/`file.encoding`
follow the locale's codeset there, unlike macOS, which decodes paths as UTF-8
regardless of locale.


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

Run `bb package --host java`. Use `dist/java/maven/com/3sln/nome/<version>/nome-<version>.jar`: compile with `javac -cp /path/to/nome-<version>.jar Consumer.java`, then run `java -cp .:/path/to/nome-<version>.jar Consumer` (use `;` for the Windows classpath separator). The jar carries all bundled fonts.

```java snippet=Consumer.java
import com._3sln.nome.Engine;
import com._3sln.nome.Medium;
import java.nio.file.Files;
import java.nio.file.Path;

class Consumer {
    public static void main(String[] args) throws Exception {
        var engine = new Engine(Engine.newConfig());
        var medium = new Medium(794 * 64, 1123 * 64, 1123 * 64, 0, 0);
        var pdf = engine.render(Files.readString(Path.of("invoice.html")), medium);
        Files.write(Path.of("out.pdf"), pdf);
    }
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

Every failure an entry point meets is a `com._3sln.nome.NomeException` (unchecked; D1484): `kind()` is `limit` (a [generated limit](../limits.md) reached; `name()` is the limit, `pixels-total`), `refused` (a named refusal such as `pdf-ua-figure-alt` or `pack-required`), `tree` (a document that is not a tree), `config` (a setting, limit or pack nome does not have), `executor` (`executor-contract`) or `internal` (a bug in nome, or your own callback's exception: the kind says so and `getCause()` keeps the original exception and its stack), the same words in every SDK, and `getMessage()` is the sentence every host prints. Nothing else escapes `render`, the stages, the compilers, the `TreeBuilder` or the validating `Config` setters, and the engine renders again after one. Java settings/limits are installed on the current execution thread; the last installation lasts until replaced. The classes are in the package `com._3sln.nome` (the Maven group `com.3sln` in its legal Java spelling; D1571), and the jar declares Automatic-Module-Name `com._3sln.nome`.

Use this binding’s Config setting/limit methods before constructing the engine.
`forms` set to `interactive` makes HTML controls fillable PDF fields.
`Config.attach` embeds a file (Factur-X with `factur-x` and `PDF/A-3b`), and
`encryption` set to `aes-256` with `user-password`, `owner-password` and
`permissions` encrypts the PDF (AES-256, R6); `object-streams` `on` packs it.
Its keys come from the config's entropy source, `SecureRandom` unless
`cfg.entropy(bytes -> ...)` replaces it; `cfg.fixedEntropy(seed)` fixes it for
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

A long-running server warms the JIT once and can keep the JVM's defaults. A
command that renders one document and exits spends much of its time compiling
(D1230 measured 46 s of JIT on one spec document). For short-lived processes,
run with `-XX:TieredStopAtLevel=1`, which cut CPU on that input from about 45 s
to 16 s. Output is the same either way.

## Threads

A long document's independent units run on the config's executor (PP0, D1472):

```java unverified: a fragment of a config; bb driver's --stage=stress and bb capi drive the executor in every binding
cfg.executor(Executor.workers(8)); // com._3sln.nome.Executor; or Executor.of(myExecutorService)
```

The default is serial and is the byte reference; **any thread count gives the same bytes**. nome wraps each unit: it runs under the engine's settings on whatever thread runs it, its failure is caught, the lowest-index one is re-raised after the join, and an executor that skips, repeats or abandons a unit is refused with `executor-contract`. Today the units are a resolve's image decodes and, 64 pages at a time, the pages' display lists and their deflated streams (PP1, PP2), each embedded face's subset and streams, the paint inputs' box rows, 2,048 boxes at a time (PP3), and, when an executor is configured, the text pass's leaf paragraphs, 32 at a time (PP4), and the layout facts' box rows, 2,048 boxes at a time (PP5); B21's later jobs join as they land ([threads](../settings.md#threads-the-executor)).

## Raster backends

```java unverified: a fragment of a config; bb limits' raster scenario runs these calls in every host
cfg.rasterBackend(new RasterBackend() {
    public String name() { return "mine"; }
    public java.util.List<String> capabilities() { return java.util.List.of("fill", "clip", "glyph-outline"); }
    // public Concurrency concurrency() { return Concurrency.SERIAL; } // default CONCURRENT
    public RasterSession open() {
        return new RasterSession() {
            public void define(RasterResource r) { /* keep r.id's font, image, picture or gradient */ }
            public void render(RasterUnit u, byte[] dst) { /* u.tape (raster tape v3) -> dst, width*height*4 samples */ }
            public void notice(String note) { System.err.println(note); } // optional
            public void close() {}                                          // optional
        };
    }
}); // RasterBackend.builtinTape() is the built-in behind the port
```

A unit the backend declares every capability for (and every word of its frame format) -- a PNG page, a raster island of a PDF or SVG page, or a filter primitive -- is lowered to a raster tape v3 stream and drawn by a session of the backend; any other is drawn by the built-in rasteriser, and the session hears one sentence a unit saying which and why. The `quality` setting picks the tier: `thumbnail`, `draft` and `preview` (the default) are fast, `review` and `master` always use the built-in. A session opens at a render's first raster unit and closes when the render ends; each resource a unit names (a font, image, picture or gradient, by content id) is defined on it once. `render` fills `dst` with width x height x 4 samples in the unit's frame format and, by default (`concurrency()` is `CONCURRENT`), may run on several threads at once; a `SERIAL` backend is called one call at a time. A failing backend (an exception, or an `open` that gives no session) fails the render with the named error `raster-backend-failed` (a `NomeException`), with no retry on the built-in. Output identity is per backend: the built-in's bytes are the reference, and the built-in behind the port (`builtin-tape`) gives exactly them ([raster backends](../raster-backend.md)).

## Writing to a stream

`renderTo` writes the PDF to an `OutputStream` as it is made (BG1a, D1623): the
same bytes as `render`, without the whole file in memory. Pages reach the stream as
their 64-page window is deflated; fonts and the page tree come last (D1630). An
imposed job's page streams wait in a `Spill` (default `Spill.memory()`); the
library never writes to disk itself.

```java unverified: bb limits' sink scenario runs these calls in every host
try (var out = new java.io.BufferedOutputStream(new java.io.FileOutputStream("out.pdf"))) {
    engine.renderTo(source, medium, out); // or emitTo(projection, doc, out)
}
```

A stream that throws is the `NomeException` `sink-failed` (kind `refused`, the
`IOException` its cause), a spill that fails `spill-failed`; the stream is not
closed and may hold a prefix of the file. `Engine.newConfig().spill(open)`
supplies an embedder's spill, closed after its emission.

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
`.required(true)`: a render with a request that ended without its bytes throws a `NomeException` (kind `refused`) with
`pack-required: NOTE | NOTE`. A character's font request follows its
element's `lang` as the fallback does (`zh-Hant` Han asks for cjk-tc).

```java unverified: a sketch of the calls; bb packs drives them in every binding
// import com._3sln.nome.*;
Packs pk = Packs.defaults()
    .onPackNeeded(r -> r.redistributable ? Packs.PackDecision.fetch() : Packs.PackDecision.decline())
    .onPackStatus(s -> System.err.println(s.pack + " " + Packs.stateName(s.state)));
Engine.Config cfg = Engine.newConfig().packs(pk);
byte[] pdf = new Engine(cfg).render(source, medium);
for (String n : pk.takeNotes()) System.err.println(n);
```
The document input is a built DOM; `Expand(html)` is the HTML compiler and `ExpandTree`. To feed a DOM from a parser you bring, see [Bring your own parser](dom-input.md).

The library's version is `com._3sln.nome.Engine.version()` (version.edn's, as the jar was packaged; D1536).

## Generators

A **generator** is a data-driven expander for a custom element (BG3a, D1698;
[SPEC 2.0.5](../../SPEC.md#205-generators-data-driven-expanders-bg3a-d1698)):
`cfg.generator(tag, GenOptions.of().token(t).replayable(r), open)` with `GeneratorSource open` (`Frame open(Context ctx) throws Exception`) answering a `Frame(head, tail, rows)`, and `Generator`, an `AutoCloseable` iterator: `String next(int want) throws Exception` (null at the end) / `close()`. Its open function is called with the element's context and answers a
frame -- the `head` and `tail` of the element's shadow root, e.g.
`<style>…</style><table><thead>…</thead><tbody>` and `</tbody></table>` -- and
a row source, whose `next` is pulled for chunks of rows until it says they have
ended. `want` is a hint, about one and a half pages of rows. The rows go into
the shadow root only, between the head and the tail, so the generator ships its
own sheet in `head`; the PDF is byte for byte the same document with the rows
written as a declarative shadow root.

- `close` runs exactly once for every row source open answered: after the
  last chunk, after an error and after a refusal alike.
- An exception from `open`, `next` or `close` is the `NomeException` `generator-failed` (`refused`), naming the tag and the place
  (`failed at chunk 3`, `failed opening`, `failed closing`); the embedder's exception is its `getCause()`.
- Each chunk is read once a render (memoised: the render a `Packs` answer runs again replays the chunks; with `replayable(true)` nome keeps nothing and opens the generator again for each pass).
- Every byte of the frames and chunks counts against the
  [`generated-bytes` limit](../limits.md) (default 1 GiB) and every chunk
  against the `work` gas, so a source that never ends is refused by name.

The financial report from a row source, an in-memory list standing in for a
database cursor (2,000 rows, 37 pages):

```java unverified: compiled and run in D1698; bb limits' generators scenario drives this API in every host
import com._3sln.nome.*;
import java.util.ArrayList;
import java.util.List;

public class Report {
    /** A ledger row, as a database cursor scans it (amounts in cents). */
    record Row(String code, String name, long[] q) { }

    /** Stands in for a JDBC ResultSet: an in-memory list read in order. */
    static List<Row> query(String year) {
        List<Row> rows = new ArrayList<>();
        for (int i = 0; i < 2000; i++)
            rows.add(new Row(String.format("%04d", 1000 + i), "Account " + i, new long[]{i * 1234L, -i * 77L, i * 501L, i * 9L}));
        return rows;
    }

    static String money(long c) {
        String s = Math.abs(c) / 100 + "." + String.format("%02d", Math.abs(c) % 100);
        return c < 0 ? "(" + s + ")" : s;
    }

    static String escape(String s) { return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;"); }

    static final String HEAD = "<style>table { border-collapse: collapse; width: 100% } th, td { padding: 1px 4px }"
        + " td.n { text-align: right } tr:nth-child(even) td { background: #f4f4f4 }</style>"
        + "<table><thead><tr><th>Code</th><th>Account</th><th>Q1</th><th>Q2</th><th>Q3</th><th>Q4</th><th>FY</th></tr></thead><tbody>";
    static final String TAIL = "</tbody></table>";

    /** The generator: {@code want} rows a chunk from the cursor; close releases it. */
    static final class Ledger implements Generator {
        private final java.util.Iterator<Row> cursor;
        Ledger(List<Row> rows) { cursor = rows.iterator(); }

        @Override public String next(int want) {
            if (!cursor.hasNext()) return null;
            StringBuilder b = new StringBuilder();
            for (int i = 0; i < want && cursor.hasNext(); i++) {
                Row r = cursor.next();
                long fy = r.q()[0] + r.q()[1] + r.q()[2] + r.q()[3];
                b.append("<tr><td>").append(escape(r.code())).append("</td><td>").append(escape(r.name())).append("</td>");
                for (long v : r.q()) b.append("<td class=\"n\">").append(money(v)).append("</td>");
                b.append("<td class=\"n\">").append(money(fy)).append("</td></tr>");
            }
            return b.toString();
        }

        @Override public void close() { } // resultSet.close()
    }

    public static void main(String[] args) throws Exception {
        Engine.Config cfg = Engine.newConfig().generator("x-ledger", GenOptions.of().token("ledger@1"),
            ctx -> new Frame(HEAD, TAIL, new Ledger(query(ctx.attr("year")))));
        Engine engine = new Engine(cfg);
        String source = "<!doctype html><html lang=\"en\"><head><title>Annual report</title></head>"
            + "<body><h1>Annual report 2026</h1><x-ledger year=\"2026\"></x-ledger></body></html>";
        byte[] pdf = engine.render(source, new Medium(794 * 64, 1123 * 64, 1123 * 64, 0, 0)); // NomeException: generator-failed, ...
        java.nio.file.Files.write(java.nio.file.Path.of("report.pdf"), pdf);
    }
}
```

## Lazy expansion

After the resolve phase, `doc.lazyEligibility(engine)` (a `String`) says which shadow hosts this engine expanded could be laid out lazily, as layout reaches them (BG2, ROADMAP): a line per host in the order it was expanded, its tag name, its node number and `lazy`, or `eager` and the first reason it is not (`x-ledger 12 eager intrinsic-ancestor`), and "" when the engine expanded none. The rule and the eight reasons are [SPEC 2.0.4](../../SPEC.md#204-lazy-expansion-which-hosts-may-be-laid-out-as-they-are-reached-bg2a-d1642). Every render is still eager; the report says what a later release will do.

## Supported API

Only what this guide names is the supported API (D1571); anything else may change in any 0.x release. The generated classes and the runtime they call (`Port`) are package-private, and so are the layout-inspection methods the gates read (`Document.boxTree`, `boxAt`, `display`, `layoutFacts`, `textPass`, `paintBoxes`, `marshal`, `Projection.displayList`, `rounds`, `Engine.settingOf`, the arena fields) and the `quirksSheet`/`hintsSheet`/`encodingSheet` style sheets; nome's own harnesses compile into the package.
