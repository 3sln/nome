# Fonts

Start with the [SDK/CLI guides](../README.md#install), [settings](settings.md)
and [determinism contract](determinism.md). All package coordinates below are
prepared locally and **not yet published**. Authored URL fonts require a matching
[resource resolver](security.md) or inline data URL; configured byte/pixel/fetch
bounds are listed in the [generated limits table](limits.md).

Nome's default `font-sources: bundled` uses the same unmodified font programs
in every host. Rendering needs no system font installation or application
resolver. The fourteen files are pinned in [release/fonts.edn](../release/fonts.edn)
by upstream commit, version, SHA-256, length and CRC32. The Croscore files are
the Apache-2.0 archive release 1.23 (Cousine’s embedded version is 1.21);
later Noto archive copies have different licensing.
STIX Two Math retains the existing 2.13 release bytes. Noto Sans Symbols 2 is
2.003. [Third-party notices](../THIRD_PARTY_NOTICES.md) carry their licences.

| CSS family | Bundled font |
|---|---|
| `serif`, `ui-serif`, `fangsong` | Tinos |
| `sans-serif`, `system-ui`, `ui-sans-serif`, `ui-rounded`, `cursive`, `fantasy` | Arimo |
| `monospace`, `ui-monospace` | Cousine |
| `math` | STIX Two Math |
| `emoji` | Noto Sans Symbols 2 (monochrome coverage only) |
| Arial, Helvetica | Arimo |
| Times, Times New Roman | Tinos |
| Courier, Courier New | Cousine |

Croscore has regular, bold, italic and bold italic faces. Kin matches style
and weight with the ordinary CSS Fonts matcher. Author faces and family-list
order retain priority. Quoted generic names stay literal. Symbols 2 is the
last per-character fallback after the document and the other bundled faces;
unsupported characters still use the selected face's missing-glyph behavior.
This suite does not promise CJK, Arabic, Indic or colour emoji coverage.

The UA-origin font sheet is generated into kin from the catalogue. Its internal
`nome-bundled …` family names prevent alias substitution from overriding an
author's same-named face. Its `nome-font:` URLs are exact catalogue identities;
unknown names, query strings and traversal spellings cannot read arbitrary
resources. These resources consume byte grants, but no external-fetch grant.
Length and CRC32 are checked before font admission; corruption refuses with
`bundled-font-integrity`. The pins gate additionally checks SHA-256. Native
hosts check each embedded face once per process and share its bytes between
documents; the bytes are linked into the binary and cannot change (D1287).

**Faces on demand (D1287).** The UA sheet declares all fourteen faces, but the
resolve stage fetches a bundled face only when a used `font-family` list
reaches its family (a generic, an alias, its own name), plus face nought, which
is every element's face when nothing it names matches. Every other face keeps
its place in the face order with no bytes. Layout fills them only when it would
need one: a character none of the fetched faces covers, or a MATH table the
element's face lacks. Kin's face selection then reports the want and the host
fills every pending face and runs the stage again, so the bytes are those of
a document that fetched everything. A document in one family fetches five of
the fourteen faces; `bb fonts` asserts these counts. Byte grants are charged
for the faces actually fetched. Inspecting faces (`FaceAt`, `FaceBytes`) and
writing a bundle fill them first.

Embedder API (D1287, recorded in `api/surface.json` by D1291): every host's
`Document` gains `PendingFaces()` (Rust `pending_faces()`, Java/C#
`pendingFaces()`/`PendingFaces()`), the number of faces still declared without
bytes, for diagnostics and gates. In Rust, `Face.sfnt` is now
`std::borrow::Cow<'static, [u8]>` rather than `Vec<u8>`, so a bundled face
borrows the linked-in bytes; read it as a slice (`&face.sfnt[..]`) or call
`.into_owned()` for a `Vec<u8>`.

`Config.setting("font-sources", "bundled")` explicitly selects the default.
`bundled+system` tries bundled families before system families;
`system+bundled` reverses that order. Authored faces, including B1 generic and compatible-alias mappings, keep priority in both.
`local()` resolves full or PostScript face names only with system sources on,
otherwise its source list continues to the next supported URL. Wasm and browser
builds have no system source and retain bundled fallback in either mode.

**Determinism:** system modes depend on installed fonts. Installing, removing or
updating a font can change layout and PDF bytes. Use the default `bundled` for
portable byte-identical output; it reads no system font directories.

Native hosts enumerate Linux `/usr/share/fonts`, `/usr/local/share/fonts`,
`~/.local/share/fonts`, `~/.fonts`; macOS `/System/Library/Fonts`,
`/Library/Fonts`, `~/Library/Fonts`; and Windows `%WINDIR%\Fonts` and
`%LOCALAPPDATA%\Microsoft\Windows\Fonts`. Nested directories are included.
Kin reads Unicode `name` and OS/2 metadata, including every TTC/OTC member,
and uses the existing stretch/style/weight matcher. Full programs are loaded
for requested families and explicit local candidates. The bounded process
index invalidates on directory mtimes and file path/mtime/size changes.

`NOME_FONT_PATH` replaces those roots with a platform-path-separator-delimited
list (colon on Unix, semicolon on Windows). Empty means no system fonts.
`bb system-fonts` creates a temporary inventory and checks the same fonts and
PDFs in all four hosts. `bb system-fonts --smoke` additionally exercises actual
installed fonts; real-machine results are never a fixture oracle.

Go embeds `host/go/resources/fonts/*.ttf` using `go:embed`. Rust uses native-only
`include_bytes!` resources; the C library and pod link those same bytes. Java
loads classpath/jar resources under `nome/fonts/`, avoiding constant-pool string
limits. C# uses assembly `EmbeddedResource` entries named `nome.fonts.<file>`.
`kin/scripts/font-assets` stages the resources in the existing host builds.

Wasm contains metadata and policy only. The JS resolver loop loads requested
`nome-font:` URLs from the separate **@3sln/nome-fonts** package. The prepared
layout is [sdk/fonts](../sdk/fonts), with a lazy module export for font URLs,
font files, manifest and notices. Node reads package files; browsers fetch the
exported URLs, with an import map for the package name. The repository layout
also works directly. Loading the SDK/module alone fetches no fonts. Resolving
a document requests the bundled faces its family lists reach through the
existing deferred-resource loop (D1286); when layout needs another, the
projection wants it, the SDK supplies it and projects again, so a page in one
family downloads five of the fourteen files. The module caches validated pinned
assets after resolving them. Raw synchronous wasm rendering can reuse those
bytes; a cold raw call, or a raw call needing a face no earlier document
fetched, refuses with `bundled-fonts-require-resolve`. Raw clients can instead expand/resolve/supply
and emit, as the asynchronous SDK does. D1197 prepares a publishable manifest
and local tarball for this package; it has not been published. See the
[release runbook](releasing.md) for installed consumer checks and dry runs.

`bb fonts` checks pins, runtime corruption refusals, generic/alias PDF equality,
all twelve styles against 1,140 independent original-font advance metrics,
four-host text and symbols extraction, linked artifact contents, and current
public binding comparisons. It reuses source-keyed binding receipts or runs
the missing binding gates sequentially. It also packs the fonts locally and
records artifact sizes in `.cache/fonts-sizes.json`.

Local B1 size measurements (Darwin arm64; driver/binding builds, before PR.F
release packaging) are recorded with toolchains in
[the size receipt](research/data/d1195/sizes.json). Native executables include
their gate probes; the Java jar includes `Render`. Sizes are build-specific.

| Artifact | Bytes |
|---|---:|
| go executable | 24,994,162 |
| rust executable | 14,183,000 |
| java jar | 8,101,503 |
| csharp assembly | 11,384,832 |
| C static library | 23,999,552 |
| pod executable | 14,731,496 |
| wasm core | 8,451,605 |
| font bytes | 6,920,476 |
| fonts package directory | 6,948,578 |
| fonts npm tarball | 3,782,027 |
| JS SDK sources | 53,674 |

B1 intentionally changes 382 of the 1,088 prior inventory inputs. The
[complete named change list](research/data/d1195/output-changes.json) includes
before/after PDF hashes and baseline font-resource counts. In 375 inputs the
baseline painted no embedded font program; bundled defaults now supply text
and metrics. Several internal probes declare `../fonts` URLs outside the
historical inventory resolver's fixed base, so a declaration alone did not
make their fonts usable. The seven books (`book/3`, `6`, `12`, `24`, `48`, `96`,
`192`) now use Cousine for their explicit `monospace` code spans, including
italic code, instead of the old first-face fallback. The other 706 PDFs stay
byte-identical to D1194. Every final PDF agrees across all four hosts, and all
72 acceptance documents pass both acceptance checks with unchanged references.
