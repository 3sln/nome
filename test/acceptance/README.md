# Real document acceptance corpus

Sixty-one authored, script-free English documents exercise SPEC §1.3's small
and medium print jobs. Every HTML file contains its CSS and an explicit `@page`
size. Resources are original geometric raster/SVG assets in `assets/` and pinned
fonts via `fonts`, a repository symlink to `test/fonts`. Both engines receive
the identical HTML and font bytes. No system font or remote resource is used.
The example names, addresses and transactions are fictional.

`manifest.json` inventories the workload and feature coverage. Invoices include
single and multi-page items, spans, PNG/JPEG branding, repeated table frames,
footer totals and running page-margin text. Other documents cover quotes,
receipts, letterhead/address/signature blocks, statements, a resume, reports
with lists/tables/figures/captions, generated navigation and footnotes, 4×6-inch
shipping labels, a grid of product labels, care cards and certificates.
`oracle_gaps` is the closed list of Chrome features for which parity alone is
not evidence of correctness. Such documents still run and report differences;
none is silently excluded or given a blanket tolerance.

From the repository root:

```
bb acceptance                         # Go vs live headless Chrome; nonzero on differences
bb acceptance --verify                # Go vs committed Chrome metrics, no Chrome
bb acceptance --regenerate             # explicitly regenerate compact references for review
bb acceptance --output /tmp/nome-acceptance  # retain PDFs and JSON diagnostics
bb acceptance --doc invoice-multipage  # select a document (repeat --doc for several)
bb acceptance-check                   # no Chrome: render all twice; eight docs in four hosts
```

Requires Python 3.9+, Go and Poppler (`pdfinfo`, `pdftotext`; differential also
`pdftoppm`). Live Chrome needs Node with built-in WebSocket (22+) and Chrome or
Chromium; set `NOME_CHROME` if it is not found automatically. The exact version
is pinned in the manifest; upgrading requires an explicit pin edit followed by
`--regenerate` and review of the reference diff. The self gate
requires Rust, Java and .NET as well, and refuses to skip missing hosts.
`--drivers DIR` reuses a driver build deliberately, useful during investigation;
normal invocations build/cache drivers using the repository's bounded cache.
The differential is excluded from `bb gates`; `acceptance-check` is included.
Every run checks free space before building and between documents, stopping
below 10 GiB. Default artifact directories are temporary and removed on exit.

The committed `chrome-reference.json` holds the Chrome version, input/resource
SHA-256 hashes, raster settings, page dimensions, extracted word sequences and
zlib-compressed 4×4-pixel ink averages. Graphic regions additionally retain compressed RGB samples. `--verify` refuses stale inputs/settings. `--regenerate` is
explicit and full-corpus only, never a side effect of verification. Regeneration
can exit nonzero: saving Chrome's answer does not make nome's failures pass.
A Chrome bump captures first with `--regenerate --reference-out <scratch file>`
(no pin check, committed file untouched), diffs every record, and only then
replaces the reference and the `chrome` pin; the procedure is in
`docs/research/acceptance.md` (D1456). `supplementary_chrome` (158 since D1458) pins the separate
manual, `svginput` and `vectorpath` oracles; its procedure is in the same note.

Comparison uses Poppler for both PDFs, grayscale at 96 dpi, aligned at the
physical page origin. Each page reports mean absolute difference between ink
cell averages (0–1) and that difference divided by the larger total ink mass
(0–2). The latter prevents white page area from hiding displaced text. Both
limits apply to every page. Page counts must agree; page dimensions may differ
by one pixel, accounting for Chrome's physical-size quantization. Only the far
edges are padded white; content is never translated or rescaled. Missing pages,
image/font load failures, unavailable tools and malformed PDFs fail explicitly.
Text comparison is the whitespace-delimited `pdftotext -layout` word sequence,
using SequenceMatcher with autojunk disabled; no missing word is ignored.
`results.json` retains each page's scores and every word edit. On count
mismatches, paired-page scores are partial diagnostics, never a passing verdict.

The nome-only gate checks authored page counts, required body text and selected
item/header multiplicities, TOC target pages, every generated `Page X of Y`
footer, byte-identical repeat
renders, and byte-identical Go/Rust/Java/C# PDFs for the marked representative
subset (both logo formats, ordinary/repeated tables, letters, labels, navigation
and lists). It asserts contracts; it never updates expected nome output.

Per-document exceptions, if added, require a reason and issue reference and may
only cover measured font/raster differences. Actual layout or missing-content
bugs remain red. See `docs/research/acceptance.md` for results and triage.

For production footnotes, Chrome's original inline fallback remains a raw
comparison diagnostic. `manual/report-footnotes.html` is a separately authored
ordinary-CSS reference with literal numbers and hand-derived area positions.
`manual-reference.json` stores its pinned Chrome metrics and source hash.
`kin/scripts/manual-reference --regenerate` explicitly regenerates this small
reference without touching `chrome-reference.json`. The self gate also renders
the manual input in nome. This proves the report's geometry/content, not a
browser implementation of GCPM or every footnote pagination case. The GCPM
oracle-gap label remains; algorithmic cases have separate engine assertions.

D1146 extends the inventory to 36 documents: the original 24 stay passing and
12 SVG/MathML production gaps stay visible. `pending_slice` labels future work;
it never changes the comparator verdict. The self gate checks deterministic
output and authored text/page contracts, so unsupported graphics do not make
that gate falsely claim SVG support.

The font allowlist pins family, path and SHA-256. STIX Two Math 2.13 is an
unmodified OFL fixture with upstream revision and notices in `test/fonts`.
All nested assets enter the fingerprint. Namespace declarations identify
vocabularies; only resource attributes/CSS URLs enter the resource closure.
Fragments are separated from file paths; data image URLs remain embedded.
A fresh loopback server exposes only inventoried fixtures and pinned fonts.
Chrome's CDP interception permits exactly that origin and data resources;
nome receives the same origin/base and maps it to identical local bytes.
External `<use>` is therefore tested under ordinary same-origin HTTP rules.

Each new graphic also has a fixed 288-dpi RGB region, with no averaging,
alignment or rescaling. RGB MAE and ink-normalized differences catch damaged
thin bars and equal-luminance colour substitutions. The reference stores
compressed region pixels alongside the original whole-page gray ink grids.
Page, coordinates, size, DPI and thresholds are pinned with each region;
`--verify` rejects changed descriptors before rendering, even when pixels or
dimensions happen to match.

All repo Chrome launches disable `MacAppCodeSignClone` to prevent macOS
update-preservation bundle clones. Acceptance and warm benchmark modes reuse
one browser per run; the cold-process benchmark intentionally measures fresh
processes and also disables cloning. Existing clone directories are never
removed: they may belong to another session. See the research note for the
upstream mechanism and observed check.

D1164 adds `background-percentage-padding`: four RGB regions check content
clipping, content-relative backgrounds, percentage radius inner curves and
nested calc/RTL padding. The additional offline Chrome156 reference preserves
all 46 earlier records and thresholds. Arithmetic and provenance are in
`docs/research/resolved-padding.md` and `data/d1164/reference.json`.

D1165 adds `leaders-dispatch`: two/three leaders share per-line gaps beside
left/right floats and regain width below them. Chrome's unsupported leader
render remains recorded; an independently positioned flex source supplies
Chrome156 reference pixels, including two RGB regions. All 47 earlier primary
and six manual reference records are preserved. See
`docs/research/leaders.md` and `data/d1165/reference.json`.

D1172 adds `report-clipped-dispatch`: cropped dispatch cards with hidden/clip/
auto overflow, rounded corners, positioned bars and single-line ellipsis.
Its Chrome156 record is additive; all 56 earlier primary records, contracts
and thresholds remain unchanged. `overflowinput/` retains independent
computed-style/RGB probes and rounded two-page slice/clone fixtures.
`bb overflow-proof --drivers DIR --output FILE` requires four identical,
qpdf-valid vector PDFs for each input, spec-derived interior/exterior RGB
samples on every fragment page, and matching Chrome printed word origins.
See [overflow evidence](../../docs/research/css-overflow.md) for original
failures, negative controls, measurements and recorded remaining work.

D1175 adds `memo-text-shadows`: a dispatch memo with sharp, multiple and
blurred headings, one page and four default RGB regions. Its Chrome156 record
is additive; all 59 earlier primary records, contracts and thresholds and the
complete manual reference are unchanged. `textshadowinput/` retains 21
independent value observations, eleven RGB probes and native TrueType/CFF and
transparent-foreground checks. `kin/scripts/textshadows-proof` checks four-host
native PDFs, bounded masks, fixed blur crops and frozen failures;
`textshadows-profiles` compares tagged controls and named profile refusals.
See [text-shadow evidence](../../docs/research/css-text-shadows.md).

D1176 adds `review-outline-cards`: a release-review record with rounded solid,
offset double, dashed and inward document-control rings. `outlineinput/` retains
original computed values, RGB probes, two-page inline fragments and clip,
transform, opacity/table contexts. Auto uses Nome's solid print policy; the
native browser overlap difference is recorded explicitly. See
[outline evidence](../../docs/research/css-outlines.md).


D1177 adds `sizing-ratio-cards`; D1178 adds `type-alignment-register` with
four fixed 288-dpi regions for centered/end final lines, character distribution
and disabled justification. Both references are additive original Chrome
prints. `aligninput/` retains independent value, ligature, cursive and inline
boundary observations, including explicit browser/spec differences. See
[aspect ratios](../../docs/research/css-aspect-ratio.md) and
[text alignment](../../docs/research/css-text-alignment.md).

D1179 adds `layout-math-register` after the original 61 and the D1177/D1178
additions (64 documents total). Its original Chrome reference and three
288-dpi regions cover percentage flex gaps and min/max/clamp width branches.
`kin/scripts/layoutmath-chrome` cross-checks 60 supplemental scenes through
this harness. `layoutmath-proof` checks native four-host PDFs and a failing
frozen control; [the research](../../docs/research/css-layout-math.md) records
basis arithmetic and the explicit cyclic inline-flex browser difference.

D1180 adds `counter-style-register` (65 documents total), an original Chrome
print with three 288-dpi regions for named algorithms, affixes and padding.
`counterinput/` and `counterrules-chrome` retain 107 spec-derived scenes and
resolved Chrome accessibility strings, including explicit browser differences.
`counterrules-proof` checks native four-host PDFs, the named page-counter
footer and a failing frozen control. See
[named counter styles](../../docs/research/css-counter-rules.md).

D1184 adds `image-sampling-register` (69 documents), an additive Chrome156
print with two 288-dpi regions for sharp and smooth occurrences of one PNG.
`renderinput/` records HTML, inherited, background and SVG values, including
Chrome's rejected smooth and legacy optimize aliases. The PDF proof checks
per-occurrence flags, native SVG, byte-identical four-host PDFs, a frozen
negative control and PDF/A interpolation refusal. See
[image sampling](../../docs/research/css-image-rendering.md).
