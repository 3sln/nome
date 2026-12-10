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

Text whose `font-family` names nothing the document or the bundled set has
-- no `font-family` at all, an unknown family, a list of webfonts none of
which is declared -- is drawn in the default font, the `serif` family
(Tinos), at its own weight and style (css-fonts-4 5.2, D1579): a `<b>` is
Tinos Bold. Until D1579 it was the document's first `@font-face` face, so a
webfont declared for headings only drew the whole body.

Croscore has regular, bold, italic and bold italic faces. Kin matches style
and weight with the ordinary CSS Fonts matcher. Author faces and family-list
order retain priority. Quoted generic names stay literal. Symbols 2 is the
last per-character fallback after the document and the other bundled faces;
unsupported characters still use the selected face's missing-glyph behavior.
This suite does not promise CJK, Arabic, Indic or colour emoji coverage.

## Variable fonts and synthetic styles (D1299)

A **variable font** (OpenType 1.9 `fvar`/`gvar` with TrueType outlines, as
Google Fonts serves Inter, Roboto Flex, Open Sans and Montserrat) is printed
at the instance each element asks for, following css-fonts-4 7.2:
`font-weight` sets `wght` (clamped to the `@font-face` `font-weight` range;
a rule with no range takes the font's own), `font-stretch` sets `wdth`,
`font-style: oblique <angle>` sets `slnt` and `italic` sets `ital` (or
leans on `slnt` at 14 degrees), `font-optical-sizing: auto` sets `opsz` to the
used size in CSS pixels, and `font-variation-settings` comes last. `avar`,
`HVAR` and `MVAR` are applied, as are `GPOS` values and anchors with
variation devices (kerning).

Kin makes each instance a **derived face**: a static TrueType program
written from the variable one (every glyph's points moved by `gvar` with
inferred deltas, advances from `HVAR`, metrics from `MVAR`, the variation
tables dropped), which the host appends to the face table after the
document's own faces. Shaping, line metrics, the subsetter and the PDF see an
ordinary font, so a PDF reader needs no variation support. The instancer
agrees with `hb-subset --instance` to within one font unit (every point,
advance and metric of the test fonts) and with `hb-shape --variations`
exactly on advances. `CFF2` (variable CFF outlines) is not instanced: such a
face prints at its default instance.

A family with no bold or no italic face gets a **synthetic** one
(css-fonts-4 `font-synthesis`): bold for `font-weight` 600 or more when the
face reaches no further than 599, an oblique for `italic`/`oblique` when the
face is upright and has no `ital` or `slnt` axis -- and, as Chrome, never over
a program that is itself bold (OS/2 weight 600 or more, or the bold style bit)
or italic, however its `@font-face` rule describes it. Synthetic bold widens every
contour by an em/48 each side (FreeType's emboldening, as Chrome's fake bold
looks) and keeps the advances; synthetic oblique shears by a quarter (about
14 degrees, Chrome's skew). `font-synthesis: none`, `font-synthesis-weight:
none` and `font-synthesis-style: none` turn them off. Both are derived faces
as above and need TrueType outlines; a CFF face keeps its regular style.

`Document.FaceCount`/`FaceAt` count only the document's faces; derived faces
are not bundled, and a bundle's reader derives them again.

## Characters no font has (D1299)

A character none of the faces can draw -- CJK, Arabic or Devanagari with the
default bundled fonts, which cover none of them -- used to print blank with no
diagnostic. It is now drawn as a visible `.notdef` box (css-fonts-4's last
resort: the element face's `.notdef`, or the bundled sans's where that glyph
has no outline, as in many subset web fonts), keeps its text for copy and
search (`ActualText`), and is reported: every binding's projection answers
`MissingGlyphs()` (Rust `missing_glyphs()`, Java `missingGlyphs()`, C#
`MissingGlyphs()`), the number of distinct characters affected (at most 256
are counted), and `MissingGlyphText()` in words, e.g.
`U+4E2D U+6587 (font-family: Inter, sans-serif)`. The CLI prints it to stderr
as `nome: warning: missing-glyphs: ...`.

To print those scripts, give the document a font that has them:

- **`@font-face`** with a font for the script (for example Noto Sans SC, Noto
  Naskh Arabic, Noto Sans Devanagari, all OFL), named in the element's
  `font-family` list or anywhere in the document's faces -- a character no
  family in the list, the default font or a bundled face has falls back to
  any declared face that has it (after the bundled faces since D1580);
- **system fonts**: `Config.setting("font-sources", "bundled+system")` (or
  `system+bundled`) lets installed fonts answer, at the cost of
  machine-dependent output ([determinism](determinism.md)); or
- an **add-on font pack** for the script, using its prepared `@font-face`
  stylesheet and an authorized resource resolver, or REGISTERED on the
  configuration (below), when text in the pack's script that no listed
  family covers falls back to it without naming it.

Arabic joining and left-to-right Indic shaping for Devanagari, Bengali and
Tamil are supported when the supplied font covers the script. The Indic
shaper selects the modern OpenType script table when available, applies
syllable-local substitutions, and reorders glyphs while retaining source
text. The PDF carries reordered syllables' logical text for copying and
search. Bengali and Tamil split vowel signs keep both pieces in the same
source cluster. The Universal Shaping Engine for other complex scripts is
tracked under B9.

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
reaches its family (a generic, an alias, its own name), plus face nought and,
for a list with no generic in it (or no `font-family` at all), the `serif`
faces of the default font that list falls back to (D1579). Every other face keeps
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

## Optional Noto font packages

Prepare one package locally with
`python3 sdk/font-packs/prepare.py arabic .cache/font-packs`. The other pack
names are `hebrew`, `devanagari`, `bengali`, `thai`, `cjk-sc`, `cjk-tc`,
`cjk-jp` and `cjk-kr`. Each package contains one unmodified regular face,
its upstream OFL-1.1 notice, a manifest and a stylesheet. Preparation checks
the SHA-256 and length of the font and licence. Use `--cache` to prepare
offline from a directory containing the font under its original filename
and its licence as `noto-fonts-LICENSE` or `noto-cjk-LICENSE`.
[Font pack catalogue](../release/font-packs.json).

Serve the prepared directory through a resolver that your embedder has
authorized. Include the pack's `font.css` as a stylesheet and name its
family in `font-family`. For example, the Arabic pack declares
`Noto Sans Arabic`. JavaScript can also import the prepared package's
`family` and `fontURL` exports to build an `@font-face` rule with the
embedder's chosen resource policy. Include the stylesheet for each script
the document needs. The default font catalogue and its 14 face files have
the same payload.

Registering a pack puts its family in the `nome-font:` catalogue of every
binding, and a `font-family` list that names it loads the face on demand;
without registration nothing changes. Native hosts take the unmodified face
bytes (`config.FontPack("arabic", bytes)` in Go, `Config::font_pack`,
`Config.fontPack` in Java, `Config.FontPack` in C#); the bytes must be the
pinned file, which the engine checks against the catalogue's length and
CRC-32. The Wasm SDK takes `config.fontPack("arabic")`, which reads the
prepared `@3sln/nome-fonts-arabic` package's `fontURL` when a document first
needs the face, or a source of your own (bytes, URL or function). The
families are `Noto Sans Arabic`, `Noto Sans Hebrew`,
`Noto Sans Devanagari`, `Noto Sans Bengali`, `Noto Sans Thai` and
`Noto Sans CJK JP`, `KR`, `SC` and `TC`. An authored `@font-face` of the
same family still wins.

A registered pack also draws its script where no family in the element's
`font-family` list can (D1360): Arabic, Hebrew, Devanagari, Bengali and Thai
text each go to their pack, and Han, kana, Hangul and Bopomofo to a CJK pack.
For such a character nome tries the listed families, then the document's own
`@font-face` faces, then the registered pack for its script, then the bundled
faces (Noto Sans Symbols 2 last), then the `.notdef` box. With more than one
CJK pack registered, kana goes to JP, Hangul to KR and Bopomofo to TC first,
and Han to the pack the content language names: `lang="ja"` JP, `ko` KR,
`zh-Hant`, `zh-TW`, `zh-HK`, `zh-MO` or `yue` TC, and any other Chinese SC;
with no such language, JP, KR, SC, TC in that order. The pack is fetched only
when a character needs it, as a named one is.

```html unverified: illustrative markup; the pack must be registered
<html lang="zh-Hant"><body style="font-family: serif">漢字</body></html>
```

draws `漢字` in Noto Sans CJK TC when `cjk-tc` is registered, and in the first
of JP, KR, SC registered otherwise. A configuration without packs falls back
exactly as before.

In the local build, the five non-CJK archives contain 17–110 kB each.
Each CJK region contains 16.43–16.47 MB of font data and packages to
13.65–13.70 MB. They are CID-keyed CFF faces, and the PDF embeds a subset of
each (D1360): only the glyphs the document drew, renumbered, with the Font
DICTs they use and every subroutine they do not reach emptied. A
three- or four-character CJK sample that produced a 14.6 MB PDF before is
about 0.1 MB, and draws the same pixels.

## Hyphenation

Set the text's language with HTML `lang` and opt in with CSS `hyphens: auto`.
For example, `<p lang="fr-CA" style="hyphens:auto">` uses the French
dictionary. The engine provides English (US), Danish, Dutch, French, German
(reformed spelling), Hungarian, Italian, Portuguese, Spanish, Swedish and Turkish.
Hungarian's non-standard breaks add letters before the hyphen (`asszony`
breaks as `asz-szony`), and a word typed with combining marks hyphenates as
its composed form. Inline elements can
override the inherited language. English is built in; the other ten are
BUNDLED (B15): the default native packages carry them, precompiled, and use
them as though registered first, so nothing changes for an existing user. A
SLIM build leaves them out -- `go build -tags nome_slim`, the Rust crate's
`slim` feature (`cargo build --features slim`, also the CLI's), the
`nome-VERSION-slim.jar` Maven classifier, the `Nome.Slim` NuGet package --
and those languages are then missing (reported, hand-hyphenated only) until
you register a resource pack for them. The dictionaries work with any font
that covers the text. Their minimum prefix and suffix lengths determine
which breaks are available.
[Pattern sources, checksums and licences](../test/hyphen/README.md).

### Resource packs

A resource pack is one file, `nome-pack-NAME.nomepack`, holding a language's
or a region's dictionaries, its pack fonts and their licence notices,
registered with one call (SPEC "Registered dictionaries", rule 6):

```go unverified: an excerpt; the engine gate's resource-pack rows run the same call
b, _ := os.ReadFile("nome-pack-europe-west.nomepack")
if err := cfg.Pack(b).Err(); err != nil { // chains; New returns it too (D1534)
	log.Fatal(err) // e.g. "resource pack: entry 3 is cut short: the pack ends inside it"
}
```

Rust `cfg.pack(&bytes)?`, Java `cfg.pack(bytes)`, C# `cfg.Pack(bytes)`,
JavaScript `config.pack(bytes)`; the CLI `--pack NAME` (fetched from its
catalogue member by member) or `--pack FILE`. The whole pack is checked
before anything is registered. The ten bundled dictionaries travel
precompiled (pack version 3, B21): the trie units a default build already
ships, checked before use, so registering `hyphenation-bundled` parses
nothing (0.17 s of Go CPU a process before, 0.02 s after). The packs
(`release/packs.json`): `hyphenation-da`, `-de`, `-es`, `-fr`, `-hu`, `-it`,
`-nl`, `-pt`, `-sv`, `-tr` (3.2 kB to 386 kB, the bundled dictionaries one by
one) and `hyphenation-bundled` (0.71 MB, all ten); `europe-west` (1.04 MB, 20
dictionaries), `europe-nordic` (0.70 MB, 8), `europe-central-east` (0.88 MB,
18), `mena` (0.30 MB: Noto Sans Arabic and Hebrew, Turkish and Kurmanji),
`south-asia` (0.48 MB: Noto Sans Devanagari and Bengali and twelve Indic
dictionaries), `southeast-asia` (0.13 MB: Noto Sans Thai and Thai) and
`cjk` (65.8 MB: the four Noto Sans CJK faces). Write them with
`python3 tools/resource_packs.py build --out DIR` (members come from the
vendored copies, `.cache/resource-packs`, or their pinned URLs, verified);
`tools/package.py --host packs` puts them beside the other release artifacts.
Every member is still available alone (`Hyphenation`, `FontPack`, the CLI's
`nome resources fetch ID`).

### Registering a dictionary

Any other language, or a different dictionary for a built-in one, is
registered on the configuration from its bytes (B15; SPEC "Registered
dictionaries"):

```go unverified: an excerpt; the engine gate's registered-hyphenation rows run the same calls
cfg := nome.NewConfig()
pl, _ := os.ReadFile("hyph-pl.tex") // hyph-utf8
if err := cfg.Hyphenation("pl", "tex", pl).Err(); err != nil {
	log.Fatal(err) // e.g. "hyphenation dictionary `pl`: a pattern has two digits in a row: a12b (line 40)"
}
```

Rust `cfg.hyphenation("pl", "tex", &bytes)?`, Java
`cfg.hyphenation("pl", "tex", bytes)`, C# `cfg.Hyphenation("pl", "tex", bytes)`,
JavaScript `config.hyphenation("pl", "tex", bytes)`. Formats: `tex`
(hyph-utf8 `hyph-xx.tex`, Esperanto's macros included), `pat` (hyph-utf8
`hyph-xx.pat.txt`, optionally followed by the `.hyp.txt` exceptions) and
`dic` (LibreOffice/Hunspell `hyph_xx_YY.dic` in UTF-8, ISO8859-1 to -16,
KOI8-R/U, microsoft-cp1250 to -cp1258 or TIS620-2533, with its
LEFTHYPHENMIN/RIGHTHYPHENMIN, the non-standard patterns that add letters
before the hyphen, and libhyphen's NEXTLEVEL compound-word level with its
COMPOUND*HYPHENMIN and NOHYPHEN). Scripts of more than 63 letters (the Indic
scripts, Thai, Ethiopic) are held too. The
dictionary answers for its tag and longer tags (`de-CH` for
`de-CH-1996`), the longest registered match winning, and replaces the
built-in one for those tags. A dictionary nome cannot hold is refused at the
call with the reason. nome never downloads a dictionary: a `lang` with
`hyphens: auto` and no dictionary is reported by
`Projection.MissingHyphenation()` (the CLI prints
`nome: warning: missing-hyphenation: ...`) and breaks only at soft hyphens.
The `nome` command goes further: it fetches a missing language's dictionary
from its pinned catalogue into a per-user cache, or registers a file you name
(`--hyphenation pl=hyph-pl.tex`); see [the CLI guide](guide/cli.md#language-resources).
In WebAssembly a registered dictionary needs no pattern pack: it is in the
configuration, so nothing is fetched for it.
Respect each dictionary's licence when you ship it (hyph-utf8 and LibreOffice
dictionaries carry their own; some are GPL-only).

### Registering a segmentation word list

Lao, Khmer and Myanmar break between words by a word list the embedder
registers (B14/B15; SPEC "Segmentation dictionaries"); Thai's is built in.
The format is ICU's brkitr dictionary source, one word a line:

```go unverified: an excerpt; the engine gate's B14 SEA segmentation rows run the same calls
lo, _ := os.ReadFile("laodict.txt") // ICU release-76-1, icu4c/source/data/brkitr/dictionaries
if err := cfg.Segmentation("lo", "icu", lo).Err(); err != nil {
	log.Fatal(err)
}
```

Rust `cfg.segmentation("lo", "icu", &bytes)?`, Java
`cfg.segmentation("lo", "icu", bytes)`, C# `cfg.Segmentation("lo", "icu", bytes)`,
JavaScript `config.segmentation("lo", "icu", bytes)`; or register the
`segmentation-lo`, `segmentation-km`, `segmentation-my` or `southeast-asia`
resource pack with `Config.Pack`. A run with no word list is reported by
`Projection.MissingSegmentation()` (`lo`, `km`, `my`) and breaks only where
UAX #14 or `overflow-wrap` lets it. ICU's Lao and Burmese lists carry BSD
terms of their own (in their headers and ICU's LICENSE), which a pack's
notice entry carries with them.

D1324's seven additional dictionaries grew the release-mode WebAssembly
module by 2.55 MB (0.48 MB gzip). The default English, French hyphenation,
and 12-chapter book document bundles had the same bytes across D1324.
The Wasm module is a slim build: it includes English, and the SDK loads the
ten bundled dictionaries once per instance when a projection first meets one
of their languages (or registers resource packs, which need no fetch);
`engine.missingHyphenation` says which languages no dictionary answered.
Prepare
`@3sln/nome-hyphenation` locally with
`python3 sdk/hyphenation/prepare.py .cache/hyphenation-pack` and place it
alongside the JavaScript SDK. When the pack is absent, Wasm uses manual
break opportunities for those languages. The optional local archive is
about 384 kB; `patterns.bin` is the bundled registry, 636,310 bytes
(D1370: the 636,126 bytes of tries D1364 measured, behind a 184-byte
directory of tags and minima). Against unsplit D1326, the default Wasm module is 2.57 MB
smaller raw and 0.48 MB smaller when gzipped.
