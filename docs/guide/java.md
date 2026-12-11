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

## Lazy expansion

After the resolve phase, `doc.lazyEligibility(engine)` (a `String`) says which shadow hosts this engine expanded could be laid out lazily, as layout reaches them (BG2, ROADMAP): a line per host in the order it was expanded, its tag name, its node number and `lazy`, or `eager` and the first reason it is not (`x-ledger 12 eager intrinsic-ancestor`), and "" when the engine expanded none. The rule and the eight reasons are [SPEC 2.0.4](../../SPEC.md#204-lazy-expansion-which-hosts-may-be-laid-out-as-they-are-reached-bg2a-d1642). Every render is still eager; the report says what a later release will do.

## Supported API

Only what this guide names is the supported API (D1571); anything else may change in any 0.x release. The generated classes and the runtime they call (`Port`) are package-private, and so are the layout-inspection methods the gates read (`Document.boxTree`, `boxAt`, `display`, `layoutFacts`, `textPass`, `paintBoxes`, `marshal`, `Projection.displayList`, `rounds`, `Engine.settingOf`, the arena fields) and the `quirksSheet`/`hintsSheet`/`encodingSheet` style sheets; nome's own harnesses compile into the package.
