<img src="deck/assets/logo.svg" alt="nome" height="64">

# nome

> [!WARNING]
> **nome is pre-release software.** Nothing has been published yet: there is no
> release, no registry package and no stability promise, and APIs, settings and
> PDF output may change without notice. Use it with caution, if at all, for now.

nome turns static HTML and CSS into paginated PDFs, without a browser or script
engine. It is built for services rendering many small and medium documents:
invoices, receipts, reports, labels and letters. One Kin source generates the
Rust, Go, Java and C# libraries; JavaScript uses wasm, C, C++ and the Babashka
pod bind Rust, and Dart binds the C library. A thin native CLI uses the same engine.

[SPEC §1.3](SPEC.md#13-goals--what-nome-is-for) records the measured workload:
about 10× Chrome's CPU throughput for common small/medium jobs, with a separate
2× target and staged 4× plan for long books. Those are workload-specific goals
and measurements, not a guarantee for every input. Tagged PDF and PDF/UA support
belong to this workload; unsupported profile combinations refuse by name.

Paged media is the point: `@page` and margin boxes, running heads and running
elements, footnotes, page floats, cross-references and leaders, tables and grids
that break across pages, hyphenation, and SVG and MathML drawn natively
([CSS support](docs/css-support.md) says what is and is not done). Long
documents render in bounded windows: a 75,758-page synthetic ledger took 898 CPU
seconds and a 1,672 MiB live peak on the Rust host
([stress note](docs/research/stress-financial-2026-12.md), D1942).

**Documentation and demos:** [nome.3sln.com](https://nome.3sln.com/). The
[playground](https://nome.3sln.com/demo/) runs nome's WebAssembly module in the
page: edit HTML and CSS, load an example, choose PDF/A or PDF/UA, and download
the PDF; nothing is uploaded. The site is built from [`deck/`](deck/) and
`docs/` by `bb deck` (`bb deck --serve` runs it locally).

## Install

**Packages have not been published.** These are intended coordinates, not live
registry-install instructions. The version `version.edn` names is prepared locally. Build with
`bb package` and follow the guide for your language to consume its artifacts.
Registry eligibility and cross-platform release jobs remain unverified.

| Consumer | Planned registry / distribution | Local artifact / quickstart |
| --- | --- | --- |
| Rust | crates.io `nome` (provisional name) | Cargo `.crate` · [Rust](docs/guide/rust.md) |
| Go | `github.com/3sln/nome/go`, `go/vX.Y.Z` tags | module-proxy zip · [Go](docs/guide/go.md) |
| Java | Maven Central `com.3sln:nome` | jar/POM · [Java](docs/guide/java.md) |
| C# | NuGet `Nome` (or `Nome.Slim`, without the bundled dictionaries) | `.nupkg` · [C#](docs/guide/csharp.md) |
| JavaScript / TypeScript | npm `@3sln/nome` + `@3sln/nome-fonts` | two local tarballs · [JS/TS](docs/guide/js.md) |
| C | native release archive | static library + `nome.h` · [C](docs/guide/c.md) |
| C++ | same native archive | library + `nome.hpp` · [C++](docs/guide/cpp.md) |
| Babashka / Clojure | native pod archive | `nome-pod` · [pod](docs/guide/pod.md) |
| CLI | native executable archive | `nome` · [CLI](docs/guide/cli.md) |
| Dart | pub.dev `nome` (FFI over the C library, bundled per platform by a build hook) | the C archive + `host/dart/nome` · [Dart](docs/guide/dart.md) |

Each guide names the supported API; anything else a package exports is internal, hidden where the language allows, and may change in any 0.x release.

Build the CLI with `bb package --host cli`, extract the archive it writes to
`dist/cli/`, put its directory on PATH and copy [the invoice](examples/invoice/index.html)
to `invoice.html`; the PDF is the committed [output.pdf](examples/invoice/output.pdf), byte for byte:

```sh snippet=cli.sh
nome invoice.html -o out.pdf
nome --version
```

The guides contain compiled quickstarts for every SDK. The self-contained
[invoice source](examples/invoice/index.html) / [PDF](examples/invoice/output.pdf)
and [report source](examples/report/index.html) / [PDF](examples/report/output.pdf)
are checked across all four native hosts by `bb docs --check`.

## Determinism

With the same engine version, decoded input text, resource outcomes, fonts, configuration
and medium, nome promises byte-identical PDFs across Rust, Go, Java and C#,
across repeated runs and task schedules. Bundled fonts are the default. Opting
into system fonts or changing network resources changes the inputs. Versions
and wall-clock timestamps are not inserted into PDFs. See the full
[determinism contract](docs/determinism.md), including stage-time refusals and
0.x version policy.

## Documentation

- [CSS support](docs/css-support.md): generated recognition tables and honest rendering status.
- [Settings](docs/settings.md), [fonts](docs/fonts.md) and [generated limits](docs/limits.md).
- [Security and resolver policy](docs/security.md): no external schemes enabled by default.
- [Conformance results](docs/conformance.md): acceptance evidence and selected WPT differences.
- [SPEC](SPEC.md), [ROADMAP](ROADMAP.md), [testing](TESTING.md) and [research](docs/research/README.md).
- [Local packaging and release runbook](docs/releasing.md); publication requires separate authorization.
- [Changelog](CHANGELOG.md), [contributing](CONTRIBUTING.md) and the [security policy](SECURITY.md) (report vulnerabilities privately).

MIT licensed engine; bundled fonts retain their own licenses. See [LICENSE](LICENSE)
and [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES.md).
