# Changelog

Each release's notes are this file's section for its version, followed by the
ROADMAP.md decision rows added since the previous release (`bb release-notes`;
the first release lists none, the whole log being its history). During 0.x a
minor version may change public API and PDF bytes; a patch preserves both
([releasing](docs/releasing.md#versions-and-the-0x-contract)).

Nothing has been released yet. The 0.1.0 section below is the prepared notes
for the first release, not a published version.

## 0.1.0

The first release. nome turns static HTML and CSS into paginated PDF without a
browser or a script engine, for services that render many small and medium
documents: invoices, receipts, reports, labels, letters and books.

**One engine, every language.** The engine is written once in Kin and generated
into Rust, Go, Java and C#; JavaScript and TypeScript run it as WebAssembly (with
an opt-in threaded module), C and C++ link the Rust library, and Dart, a
Babashka pod and the `nome` command line tool sit on top of those. The same
input, configuration and fonts give byte-identical PDFs on every host, run after
run and at any thread count ([determinism](docs/determinism.md)).

**Layout and paged media.** Block, inline, table, flex, grid and multi-column
layout fragmented across pages; `@page` boxes, margin boxes, page names and
counters; floats, positioned boxes, footnotes, running elements, generated
content and cross-references; writing modes, bidirectional text, ruby, emphasis
marks and CJK spacing; hyphenation with per-language dictionaries. SVG (inline
and as images) and MathML are drawn natively. What is and is not done, feature
by feature, is [CSS support](docs/css-support.md).

**PDF output.** Tagged PDF and PDF/UA-1, PDF/A (1a/1b, 2a/2b/2u, 3a/3b/3u), PDF/X
with CMYK conversion and output intents, AES-256 encryption and permissions,
fillable forms, attachments and Factur-X, n-up and folded imposition with crop
marks and bleed; PNG and SVG page output. A claim the document cannot meet is
refused by name rather than written wrong ([settings](docs/settings.md)).

**Embedding.** Bundled fonts by default (system fonts are an explicit opt-in);
no file or network access unless the embedder registers a resolver; limits on
every resource a hostile document could exhaust ([limits](docs/limits.md),
[security](docs/security.md)); custom elements expanded by the embedder's own
code without script; optional font and dictionary packages and resource packs.
Every SDK entry point returns an error of one of six kinds (`limit`, `refused`,
`tree`, `config`, `executor`, `internal`) instead of panicking.

**One spelling a language.** Each SDK reports its version (Go `nome.Version()`,
Rust `nome::version()`, Java `Engine.version()`, C# `Engine.Version`, JS
`version`, C `nome_version()`, C++ `nome::version()`). The XHTML compiler runs
for an engine in every SDK, so a config's `entities` limit holds (C
`nome_compile_xhtml(engine, ...)`, C++ `Engine::compile_xhtml`, JS
`engine.compileXhtml`). Go's configuration setters all chain and keep the first
refusal for `Config.Err()`, registrations included; `Packs` setters have one
vocabulary (Go `Mode`, `Required`, ...; the HTTP fetcher is `httpFetcher` on
`Packs`, Rust `packs::http_fetcher`, Go `HTTPPackFetcher`). Every JavaScript
error carries `kind` and `code`. Rust's `ErrorKind` word is `as_str()`. The pod's
staged ops are `project` and `emit`; the CLI has one spelling a flag
([API differences](host/api-differences.txt)).

**Names and the supported API.** Java's package is `com._3sln.nome` (the Maven
group `com.3sln` in its legal Java spelling; Automatic-Module-Name
`com._3sln.nome`), and C#'s namespace is `Nome`, as the NuGet id is. What each
language guide names is the supported API; the rest is internal and hidden
where the language allows: Java's generated classes and `Port` are
package-private and C#'s `internal`, as are the layout-inspection accessors
and the quirks, hints and encoding sheets; Go's `port` package is
`internal/port`; Rust's `port`, generated modules and inspection methods are
`#[doc(hidden)]`; the threaded WebAssembly module no longer exports the
gate's pool hooks.

**Moving from Prince.** The `prince-compat` setting reads style sheets written
for Prince, and `nome migrate --from prince` rewrites them
([Prince compatibility](docs/prince-compat.md)).

Packages: crates.io `nome`; Go `github.com/3sln/nome/go`; Maven Central
`com.3sln:nome`; NuGet `Nome` and `Nome.Slim`; npm `@3sln/nome`,
`@3sln/nome-fonts`, `@3sln/nome-hyphenation` and nine `@3sln/nome-fonts-*`
script packages; pub.dev `nome`; and C/C++, pod and CLI archives for Linux
(x86_64, arm64), macOS (arm64, x86_64) and Windows (x86_64) on the GitHub
release, with the resource packs.
