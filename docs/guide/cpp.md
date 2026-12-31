# C++ quickstart

C++17 compiler; the same native archive as C.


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

Run `bb package --host c` and extract the archive. Save `consumer.cpp`; compile with `c++ -std=c++17 -I/path/to/archive consumer.cpp /path/to/archive/libnome.a -o consumer` (Linux also needs `-ldl -lpthread -lm`). Run `./consumer`.

```cpp snippet=cpp.cpp
#include "nome.hpp"
#include <fstream>
#include <iterator>

int main() {
    std::ifstream input("invoice.html");
    if (!input) return 1;
    std::string source((std::istreambuf_iterator<char>(input)), {});
    nome::Config config;
    nome::Engine engine(config);
    auto pdf = engine.render(source, nome::Medium(794 * 64, 1123 * 64, 1123 * 64));
    std::ofstream output("out-cpp.pdf", std::ios::binary);
    output.write(reinterpret_cast<const char*>(pdf.data()), pdf.size());
    return output ? 0 : 1;
}
```

Medium dimensions are **LayoutUnits (1/64 CSS pixel)**. This example supplies
794×1123 CSS pixels, horizontal writing mode and LTR direction as the fallback.
Author `@page` rules can replace that geometry.

The header-only wrapper uses move-only RAII handles, owned PDF vectors and nome::Error exceptions. Keep Config alive for Engine callbacks. This snippet writes out-cpp.pdf; its bytes must match the other quickstarts.

Use this binding’s Config setting/limit methods before constructing the engine.
`forms` set to `interactive` makes HTML controls fillable PDF fields.
`Config::attach` embeds a file (Factur-X with `factur-x` and `PDF/A-3b`), and
`encryption` set to `aes-256` with `user-password`, `owner-password` and
`permissions` encrypts the PDF (AES-256, R6); `object-streams` `on` packs it.
Its keys come from the platform's CSPRNG; `Config::fixed_entropy(seed)` fixes
the source for tests only ([encryption](../settings.md#encryption)).
`Config::hyphenation(tag, format, bytes)`, `Config::segmentation(tag, "icu",
bytes)` and `Config::pack(bytes)` register a hyphenation dictionary, a word list
and a resource pack, as every binding does; a refusal throws `nome::Error`, whose `kind()` is the same word every SDK uses (`limit`, `refused`, `tree`, `config`, `executor`, `internal`; D1484).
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

```cpp unverified: a fragment of a config; bb driver's --stage=stress and bb capi drive the executor in every binding
cfg.threads(8); // or cfg.executor([](int32_t n, const std::function<void(int32_t)> &job) {
                //     tbb::parallel_for(0, n, job); });
```

The default is serial and is the byte reference; **any thread count gives the same bytes**. nome wraps each unit: it runs under the engine's settings on whatever thread runs it, its failure is caught, the lowest-index one is re-raised after the join, and an executor that skips, repeats or abandons a unit is refused with `executor-contract`. Today the units are a resolve's image decodes and, 64 pages at a time, the pages' display lists and their deflated streams (PP1, PP2), each embedded face's subset and streams, the paint inputs' box rows, 2,048 boxes at a time (PP3), and, when an executor is configured, the text pass's leaf paragraphs, 32 at a time (PP4), and the layout facts' box rows, 2,048 boxes at a time (PP5); B21's later jobs join as they land ([threads](../settings.md#threads-the-executor)).

## Raster backends

Subclass `nome::RasterBackend` (`name`, `capabilities`, optional `serial`, `open`) and `nome::RasterSession` (`define`, `render`, optional `notice`; the destructor closes it) and hand the config a `std::shared_ptr`:

```cpp unverified: a fragment of a config; bb capi's raster check runs this shape
struct Mine : nome::RasterSession {
    void define(const nome::RasterResource &r) override { /* r.kind, r.id, r.data, r.size */ }
    void render(const nome::RasterUnit &u, uint8_t *dst, size_t len) override {
        /* u.tape (raster tape v3) -> dst: u.width * u.height * 4 samples in u.format; throw to fail */ }
};
struct MyBackend : nome::RasterBackend {
    std::string name() const override { return "mine"; }
    std::string capabilities() const override { return "fill clip glyph-outline"; }
    std::unique_ptr<nome::RasterSession> open() override { return std::make_unique<Mine>(); }
};
cfg.raster_backend(std::make_shared<MyBackend>());
cfg.raster_builtin_tape(); // the built-in behind the port
cfg.raster_backend(nullptr); // restores the built-in rasteriser
```

A session is opened at a render's first raster unit and destroyed when the render ends. A unit the backend declares every capability for (and the frame format of) is lowered to a raster tape stream and drawn by it at a fast `quality` preset; any other is drawn by the built-in rasteriser, and `notice` hears one sentence a unit saying which and why. `u.damage` is the changed-region hint (`dst` then holds the previous frame). `render` and `notice` may run on several threads at once unless `serial()` is true. A throwing call fails the render with the named error `raster-backend-failed`, with no retry on the built-in. The config keeps the backend alive, so it must outlive every engine built from it. Output identity is per backend: the built-in's bytes are the reference, and the built-in behind the port (`builtin-tape`) gives exactly them ([raster backends](../raster-backend.md)).

## Writing to a stream

`render_to` writes the PDF to a `std::ostream` (or a callback) as it is made
(BG1a, D1623): the same bytes as `render`, without the whole file in memory.

```cpp unverified: bb capi's sink check runs this shape
std::ofstream out("out.pdf", std::ios::binary);
engine.render_to(source, medium, out); // throws nome::Error sink-failed if the stream goes bad
```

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
`NOME_PACKS_AUTO | NOME_PACKS_REQUIRED` as the mode: a render with a request that ended without its bytes throws `nome::Error` with
`pack-required: NOTE | NOTE`. A character's font request follows its
element's `lang` as the fallback does (`zh-Hant` Han asks for cjk-tc).

```cpp unverified: a sketch of the calls; bb packs drives them in every binding
cfg.packs(NOME_PACKS_AUTO, [](const nome_pack_request &r) {
    return nome::PackDecision{r.redistributable ? NOME_PACK_FETCH : NOME_PACK_DECLINE, {}};
});
// render, then:
std::string notes = cfg.pack_notes();
cfg.pack_cache_limit(200000000);            // D1483: cap the cache
std::string summary = cfg.pack_summary();   // "packs: 3 requested, 2 served (1 cached), ..."
std::string snapshot = cfg.pack_status_json();
```
The document input is a built DOM; `Expand(html)` is the HTML compiler and `ExpandTree`. To feed a DOM from a parser you bring, see [Bring your own parser](dom-input.md).

The library's version is `nome::version()`, `nome_version()`'s (D1536).

## Generators

`cfg.generator(tag, open, nome::GenOptions{token, replayable})` registers a
**generator** (BG3b, D1706; [SPEC 2.0.5](../../SPEC.md#205-generators-data-driven-expanders-bg3a-d1698)): `open` is a
`std::function<std::pair<nome::Frame, std::unique_ptr<nome::Generator>>(nome::Context &)>`,
the frame being `{head, tail, state}` -- the markup around the rows in the
element's shadow root -- and `nome::Generator` an interface with
`std::optional<std::string> next(int32_t want)` (`std::nullopt` at the end;
`want` about one and a half pages of rows) and `void close()`, called exactly
once for every source `open` answered. Any of them may throw: the render then
throws `nome::Error` `generator-failed` (kind `refused`) naming the tag, the
place and `what()`. The PDF is the same rows written as a declarative shadow
root, byte for byte (`bb capi`); chunks are memoised a render unless
`replayable`; `generated-bytes` and `work` bound them ([limits](../limits.md)).
As for `expander`, the config must outlive every engine built from it.

```cpp unverified: a sketch; bb capi's C++ generator program (kin/scripts/capi, D1706) runs this shape
struct Ledger : nome::Generator {
    Cursor cur;
    std::optional<std::string> next(int32_t want) override {
        std::string b;
        for (int32_t k = 0; k < want && cur.step(); k++) b += row_html(cur);
        if (b.empty()) return std::nullopt;
        return b;
    }
    void close() override { cur.release(); }
};
cfg.generator("x-ledger", [&](nome::Context &ctx) {
    return std::make_pair(nome::Frame{HEAD, "</tbody></table>", ""},
                          std::unique_ptr<nome::Generator>(new Ledger{db.query(ctx.attr("year"))}));
}, nome::GenOptions{"ledger@1", false});
```

## Lazy expansion

After the resolve phase, `engine.lazy_eligibility(doc)` (a `std::string`) says which shadow hosts this engine expanded could be laid out lazily, as layout reaches them (BG2, ROADMAP): a line per host in the order it was expanded, its tag name, its node number and `lazy`, or `eager` and the first reason it is not (`x-ledger 12 eager intrinsic-ancestor`), and "" when the engine expanded none. The rule and the eight reasons are [SPEC 2.0.4](../../SPEC.md#204-lazy-expansion-which-hosts-may-be-laid-out-as-they-are-reached-bg2a-d1642). Every render is still eager; the report says what a later release will do.

## Supported API

Only what this guide names is the supported API (D1571); anything else may change in any 0.x release. Names under `nome::detail` are the header's own plumbing and not API.
