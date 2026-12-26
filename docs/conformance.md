# Static reftests, the WPT and resvg subsets, fragment assertions and veraPDF

`bb reftest` renders the 21 feature cases in `test/reftests/<feature>/` and
all their `<link rel="match">` references through nome. `bb wpt` uses the same
runner for the pinned subset in `test/wpt/MANIFEST.edn`. Neither gate uses a
browser or the network. Hosts and engine behavior are unchanged by D1205.
These small seeds establish executable coverage, not complete CSS conformance.

B18 added three more gates and grew the WPT subset:

| Suite | Gate | Cases | Pass | Expected failures | Other |
|---|---|---:|---:|---:|---|
| WPT static reftests | `bb wpt` | 110 | 71 | 37 | 2 font skips; css-gcpm suite skip |
| resvg test suite (MIT) | `bb resvg` | 160 | 147 | 13 | one suite tolerance |
| Fragment assertions (P8.1) | `bb fragassert` | 1,197 inputs | 1,174 with no break | 23 inputs with known counts | 3,683 pages |
| veraPDF over claims | `bb conformsweep` | 400 jobs | 336 compliant | 0 known rule failures | 64 refusals |

Counts as of D1385, which fixed seven of the B16 findings (the fragment
page-of and table-spacing counts, the PDF/A number limit, `.notdef` and
`/Interpolate`); B18 measured 70/38, 1,130/67 and 333/3.

Every expected failure, known count and known rule carries a reason that
names its owning ROADMAP batch. The list is in
[conformance-findings-2026-11.md](research/conformance-findings-2026-11.md).

Run either gate with `--rasterizer kin` for the bundled 96 dpi rasterizer.
The runner requires identical PNG bytes from Go, Rust, Java and C#. It decodes
every page with the Python standard library and composites transparency over
white before comparing RGB. This route needs Babashka, Python 3 and the four
native toolchains.

The default Poppler route requires four-host PDF byte identity, checks the PDF
with qpdf and runs pdftoppm at 96 dpi, RGB, with text and vector antialiasing.
`test/reftests/rasterizer.edn` pins Poppler **24.02.0 on Linux** (Ubuntu 24.04)
and **26.08.0 on macOS**. Its receipt records the executable's version and
SHA-256. `--rasterizer both` runs both routes and compares each test's
match verdict.

On macOS the two routes agreed on all 21 local reftests and 23 of 24
executed WPT cases. Kin passes 19 WPT cases and Poppler passes 18.
The differing verdict is `css-flexbox/align-content-001`, where
Poppler adds a partially covered column at the edge of a PDF pattern fill.
Kin reports an exact match on that pair. Two font tests are skipped.

Both routes first compare page count and dimensions. They compare pixels at
fixed page coordinates, with zero crop, registration or resampling. Each
document needs at least one visible pixel.

The binding gate renders red and blue logical pages at 192 dpi.
Both images measure 16 by 10 pixels and record 7,559 pixels per metre.
Go, Rust, Java, C#, C, C++, pod and Wasm/JavaScript emit identical data.
The next case emits the same document as PDF through a default engine.

`bb svgout` checks SVG output (P5.15). Four hosts write identical SVG for
the 72 acceptance documents and the test/svgout fixtures. Headless Chrome
draws each page at 96 dpi after its embedded fonts load, and the picture is
compared with Poppler's raster of nome's own PDF by mean 4-pixel tile ink.

The cross-host `bb check` probe also exercises the kin display-list raster
backend. An opaque blue child occludes a red fill inside a group with alpha
128. Both paint steps carry the same clip. Clipping the result once yields
blue and alpha values of 64 at the half-pixel edge, with zero red
contribution. The gate pins these surface values in Go, Rust, Java and C#.

## CSS filter raster fallback

A positive CSS blur emits a sampled image and a PDF soft mask. The engine
fixture checks the halo outside the original red rectangle and transparent
pixels beyond the kernel. Two pixels of standard deviation produce a
34 by 30 image around a 16 by 12 source. The 96 dpi fallback preserves
native text for extraction and keeps zero-radius source paint as vectors.

Backdrop fixtures check the blend between earlier red and blue areas before
a later green element draws, the isolation of paint outside the nearest
opacity root, and grayscale of a captured red surface.

## Fixtures and tolerances

Local seeds cover tables, floats, multicol, grid and wrapped-flex fragmentation,
margin boxes, counters, generated content, mixed-direction bidi, SVG, MathML,
gradients, shadows, transforms, text form controls and replaced-element sizing
(percentage widths and `max-width` on SVG pictures, D1222) and replaced
elements inside atomic inlines (pictures, inline SVG, MathML, a checkbox,
`select` and `textarea` in inline-block, inline-flex, inline-grid and
inline-table boxes, table cells, floats and positioned boxes, D1223), text as
anonymous flex and grid items and inline-blocks in automatic table cells (D1224). Geometry references use
simple blocks/absolute positions, literal text replaces generated text, and the
MathML reference removes the explicit grouping row. Fragmentation references
place three colored pages with explicit page breaks. These complement the
existing engine/fragment assertions and document-level acceptance corpus.

Comparisons are exact by default. A case can declare `:tolerance` with
`:max-difference` (maximum RGB channel error) and `:pixels` (maximum number of
changed pixels), and both bound EACH PAGE on its own, as WPT's meta fuzzy bounds
one screenshot comparison (D1576; before, the pixels were summed over the
pages). The page counts must be equal and page i is compared with page i, so
content moved to another page fails however small. Both limits must hold; a
nonzero bound requires `:tolerance-reason`. The local gradient compares CSS and SVG representations of the same smooth
linear gradient. It permits at most 32 channel levels in 40 pixels: one vertical
antialiased column at the right edge (x=100 at 96 dpi). All interior pixels
match exactly. The allowance cannot align a moved object or permit a missing
color. WPT's angle-units test
retains its own upstream fuzzy upper bounds of 1 channel level and 4,400 pixels;
it currently differs by much more (its XHTML reference renders blank as HTML; see the triage) and remains an expected failure. All other
vendored cases compare exactly. Global tolerances are deliberately absent.

## WPT provenance and scope

Upstream is [web-platform-tests/wpt](https://github.com/web-platform-tests/wpt)
at commit `7a1a52c0470d69eb825d5f07808fc36118563a48`. Tests, references and
support files are copied without edits, preserving upstream paths. `LICENSE`
is upstream `LICENSE.md`, BSD-3-Clause. Some files additionally dedicate their
copyright to the public domain; their notices remain intact. The manifest pins
every vendored file by SHA-256. Its source mapping identifies the license rename
and the two W3C Ahem documentation files. No generated upstream manifest or
large image corpus is included.

Ahem is the pinned upstream `fonts/Ahem.ttf`, with `fonts/ahem.css`, its W3C
README and full public-domain/Creative Commons Zero waiver in
`fonts/Ahem-COPYING`. The font's own copyright/license records identify the same
waiver. See [W3C's Ahem documentation](https://www.w3.org/Style/CSS/Test/Fonts/Ahem/).
It is a test font and is not added to production bundles or package licenses.

Only static `rel=match` reftests and their dependencies are selected. Tests with
scripts/event handlers, testharness.js, reftest-wait, keyframes or animation are
excluded, rather than stripped or rewritten. Runtime validation rejects missing
resources, external fetch dependencies, escaping paths, self references,
unlisted reftests and changed file pins. WPT's original source stays on disk;
a temporary render copy adds a directory base URL and, to a document that names
Ahem (itself or through a stylesheet it loads), the pinned Ahem stylesheet: WPT's
runners have Ahem installed, never as the default font. Until D1576 every
document got the stylesheet, and because nome draws text whose family list
matches nothing in the first `@font-face` face, every unstyled WPT page was drawn
in Ahem -- which hid D1574's forced-break regression in
multi-line-row-flex-fragmentation-082a-d (under Ahem's metrics the rows fall
where the unguarded path never runs; under the default font items 5 and 6 drew
on page one).
The temporary copy keeps an initial BOM, so every native driver receives the
same source bytes, including the transport change. D1297 covers the C# file
reader's original BOM handling.
The driver maps only that synthetic origin to the vendored root. This provides
relative and root-relative resources without network I/O. The HTML input path
is used; the two installed-CSSTest-font XHTML cases are skipped, and a flex
XHTML case requiring XML self-closing semantics was excluded during selection.

The manifest names all 20 requested suites (B18 added css-writing-modes and
mathml, whose tests live under `mathml/`; D1428 added css-overflow; D1436
css-contain and css-will-change; D1461 svg, for `<foreignObject>`). At this pin `css-gcpm` has 20 manual
HTML tests and no `rel=match` tests. Its suite-level skip records that constraint;
manual tests are not vendored or counted as passing. Two css-fonts cases have
individual skip reasons because they require installed CSSTest fonts. The
remaining 108 cases execute. D1207–D1212 diagnosed every D1205 expected
difference against its specification. Each remaining reason states its cause
and evidence (see the triage below). Each B18 reason starts with its owning
batch and `B18 triage`.

## Ratchet and commands

An expected pass that differs fails the gate. Expected differences are printed
as `KNOWN-DIFFERENCE`; a newly matching expected failure is printed as `NEW PASS`.
Promote that row to `:expect "pass"` in a reviewed commit to lock the improvement.
The runner never edits expectations. Every fail or skip needs a reason, and
render errors, missing hosts, malformed PDFs, pin changes and bad manifests
always fail, including for expected failures. Multiple match references use WPT's
alternative-reference semantics: at least one complete reference must match.

```sh unverified: illustrative CSS or maintainer command; outside packaged quickstarts
bb reftest
bb reftest --rasterizer kin
bb reftest --rasterizer both
bb wpt
bb wpt --rasterizer both
bb wpt --suite css-tables
bb wpt --shard 1/4 --output /tmp/nome-wpt-1.json
bb wpt --shard 2/4 --output /tmp/nome-wpt-2.json
bb wpt --shard 3/4 --output /tmp/nome-wpt-3.json
bb wpt --shard 4/4 --output /tmp/nome-wpt-4.json
bb reftest --lint
bb wpt --lint
```

Run gates sequentially under `kin/scripts/cap 900`; `bb repeat` instead needs
`kin/scripts/cap 1800` (D1204). Shards use 1-based indices over stable manifest
order, after any suite filter, so their union is the full selection. Each shard
audits the full manifest and retains four-host checks. `--drivers DIR` reuses an
explicit native driver build. `--output PATH` records PNG or PDF hashes, pixel
metrics, actual and expected outcomes, and per-suite rates. In cross-check mode
it includes both backends and their agreement. Scratch render files are removed
on normal exit, exceptions and SIGTERM. Evidence for D1205 is in
`docs/research/data/d1205/`.

## Known-difference triage (D1207–D1218)

Each of the 15 D1205 expected differences was diagnosed against the governing
specification. Seven were nome bugs, fixed in kin and promoted to
`:expect "pass"`; the other eight keep a reason with measured evidence. No
tolerance was added or widened. "Control" means a scratch, uncommitted render
with one stated substitution, used only as evidence.

| Case | Outcome | Cause |
|---|---|---|
| css-color rgb-001, hsl-001 | pass, D1207 | Comment bytes were copied into declaration text (css-syntax-3 §4.3.2 discards comments). |
| css-text white-space-pre-011 | pass, D1208 | A collapsible space after `<br>` was not trimmed at the line start (css-text-3 §4.1.2). |
| css-counter-styles counter-suffix | pass, D1208 | Same cause in the reference's `<br>`-then-newline lines; markers were correct. |
| css-page basic-pagination-001-print | pass, D1209 | Trailing collapsible white space formed an anonymous block that blocked break propagation (CSS 2.1 §9.2.2.1, css-break-3 §3.1.1). |
| css-backgrounds body-propagation-001 | pass, D1210 | The root/body canvas background was never painted (css-backgrounds-3 §2.11, css-page-3 §3.1). |
| css-fonts font-size-zero-1 | pass, D1211 | Unitless `font-size: 0` kept the parent size (css-values-4 §6.1). |
| css-text white-space-normal-011 | pass, D1213 | `ch` used the 0.5em fallback; it is now the primary font's `0` advance (css-values-4 §6.1.1), 1229/2048 em in the bundled monospace. |
| css-grid grid-fragmentation-between-rows-001-print | pass, D1225 | `vh` resolved against the configured 600px viewport, so 120vh of content fit the 825px page and nothing broke (a known difference from D1224). Viewport units now resolve against the first page's page area (css-values-4 §6.1.2, css-page-3 §3), as Chrome prints, and the grid breaks between rows. |
| css-break block-in-inline-001 | reference transport | Fragmentation matches css-break-3: the fixed-size block's size is consumed across the columns (D1215, D1217) and its overflowing descendant fragments as a parallel flow (§2.1, D1218). Since D1220 the two empty inline-blocks take their `height: 50px` (CSS 2.1 §10.6.6, baseline at the bottom margin edge per §10.8.1) and resolve `width: 100%` against the 25px column (§10.3.9) instead of shrinking to nothing, so the test paints the full green square: against the CDATA-free control the difference fell from 10,850 (D1217) to 2,551 (D1218) to one antialiased corner pixel (D1220, Darwin Poppler). The reference itself is blank as HTML, so it stays a known difference. |
| css-break abspos-001-print | pass, D1214 | A block taller than its page now carries its remaining block-size (css-break-3 §4.4), and an absolute box is placed against its whole fragmented containing block, on the page its offset falls in (css-break-3 §2.1). |
| css-multicol column-height-001 | out of scope | `column-height`/`column-wrap` are css-multicol-2 draft properties. |
| css-multicol column-count-used-001 | reference transport | The shared `.xht` reference wraps its style in `<![CDATA[`; parsed as HTML (nome has no XML parser) it renders blank. The CDATA-free control matches exactly. |
| css-values angle-units-001 | transport + rasterizer | Same reference; the CDATA-free control leaves only Poppler's pattern-fill spill in column 100 (100 pixels, 32 levels), beyond the upstream bound of 1. |
| css-flexbox align-content-001 | rasterizer artefact | Exact 0–225pt pattern fill; Poppler spills 1/8 coverage into column 300 (100 pixels, 32 levels). |
| css-backgrounds background-clip-content-box-001 | rasterizer artefact | Identical geometry; the reference's mitred border trapezoids antialias along shared diagonals and spill past the right/bottom edges (800 pixels, 60 levels). |

Evidence (mutations, gate logs and the four-host inventory) is under
`docs/research/data/d1207/` to `d1212/`.

## Rates (B18, as of D1442; macOS Poppler 26.08.0)

Rates count executed tests, and skips are counted separately. This is a
selected subset, not a rate over an entire upstream suite. D1205 vendored 26
cases. B18 added 84 cases from the same pinned commit: print-relevant static
`rel=match` tests from css-page, css-break, css-multicol, css-text,
css-writing-modes and mathml (the last two are new suites in the runner).
They were chosen from up to 50 candidates per suite in a Go-only pre-run, so
that each suite keeps passes as a ratchet and enough documented failures to
show its gaps.

| Suite | Pass / executed | Rate | Skips |
|---|---:|---:|---:|
| css-page | 12 / 15 | 80% | 0 |
| css-break | 13 / 16 | 81.3% | 0 |
| css-gcpm | 0 / 0 | N/A | suite: 20 upstream manual tests excluded |
| css-fonts | 1 / 1 | 100% | 2 |
| css-text | 16 / 17 | 94.1% | 0 |
| css-tables | 4 / 4 | 100% | 0 |
| css-flexbox | 0 / 1 | 0% | 0 |
| css-grid | 2 / 2 | 100% | 0 |
| css-backgrounds | 1 / 2 | 50% | 0 |
| css-color | 2 / 2 | 100% | 0 |
| css-values | 1 / 2 | 50% | 0 |
| css-counter-styles | 2 / 2 | 100% | 0 |
| css-lists | 2 / 2 | 100% | 0 |
| css-multicol | 9 / 15 | 60% | 0 |
| css-writing-modes | 9 / 14 | 64.3% | 0 |
| mathml | 10 / 16 | 62.5% | 0 |
| css-overflow | 84 / 85 | 98.8% | 0 |
| css-contain | 41 / 61 | 67.2% | 0 |
| css-will-change | 28 / 38 | 73.7% | 0 |
| svg | 1 / 2 | 50% | 0 |
| **Total** | **238 / 297** | **80.1%** | **2 cases + 1 suite** |

D1428 added 33 `css/css-overflow/line-clamp` cases and their 18 references
from the same pin, chosen from a Go-only pre-run of the 120 static
line-clamp, `-webkit-line-clamp`, float, abspos and block-in-inline cases:
the 29 that line-clamp across descendant blocks turned from fail to pass,
three that passed before (one paragraph; two phantom lines), and one documented
failure (a float before the clamp point is not clipped at the container's
edge). Cases whose reference is the XHTML green square were left out (the
transport renders it blank, see angle-units-001).

D1435 added 16 more from a Go-only pre-run of all 274 static cases in the
pinned `css/css-overflow/line-clamp` directory (120 pass before, 138 after, no
pass lost): the 16 non-tentative ones that turned from fail to pass --
`line-clamp`/`-webkit-line-clamp` as shorthands of one set of longhands
(line-clamp-019, 034), `block-ellipsis` strings, `no-ellipsis` and the
word-level fit (eleven block-ellipsis cases), and auto clamp points
(line-clamp-auto-011, 037) -- with their 10 references. with-floats-006 stays
a documented failure, now for its reference's float placement. 76 of the
still-failing cases size in `lh`, which nome resolved as `line-height:
normal`'s.

D1437 made `lh` the computed `line-height` (and `rlh` the root's): a second
Go-only pre-run of the same 274 cases passes 175 (138 before, none lost),
and the 36 non-tentative new passes are vendored with their 16 references --
the `line-clamp-auto-*` cases that size in `lh` (including the ruby,
balance, abspos/fixed-pos and `max-height` variants), line-clamp-011, 035,
042, block-ellipsis-041 and continue-001. line-clamp-auto-037 (`max-height:
0.5lh`, no line inside it) kept passing only once a container whose own
text has no line before the limit was given no content height.

D1434 added css-tables' percentage-sizing-of-table-cell-007 (a percentage-
height scroll container in an auto-height cell is 0px, css-tables-3 3.10.2;
it failed before) and css-writing-modes' table-progression-vrl-002 (a
vertical-rl table's column order; it passed before and guards the orthogonal
table and the table's direction on its columns).

D1438 vendored css-tables' visibility-collapse-colspan-003 as a documented
failure; D1442 makes it pass: a spanning cell's excess width now goes to the
auto column it spans before the width-specified ones (css-tables-3 3.8.3's
EDITORIAL note, 3.9.3.2).

D1436 added 61 `css/css-contain` and 38 `css/css-will-change` cases (and 49
references and support files) from the same pin: every static match reftest
there about stacking contexts, containing blocks, paint-containment clipping,
formatting contexts, the ignored cases and the general `contain-paint-0xx`
and `contain-content-*` set, and every static `will-change` stacking-context
and containing-block case; scripted and dynamic cases are out, and so are
cases whose reference is the XHTML green square (see angle-units-001). With
the D1435 drivers 23 of the 99 matched; with D1436's, 64, and none that
matched before stops matching. The 35 documented failures are pre-existing
gaps the containment rows only expose -- an inline as the containing block
of positioned boxes, a formatting-context root beside a float, absolutely
positioned generated content inside an inline, `offset-path`,
`view-transition-name` and `-webkit-perspective` -- and one-row or
antialiased-edge rasterizer differences.

The 84 added files total 170,673 bytes, pinned by SHA-256 like the rest. The
whole gate runs in about 3.5 minutes locally (four 50-second shards). The
selection excluded two candidates whose verdict depends on WPT's default 5in
by 3in page rather than on the engine.

Local seeds pass 15/15. The runner's controls reject wrong pixels, page counts,
dimensions, truncated PPMs and regressions. Five mutations disable pixel checks,
page-count checks and the ratchet, shift a real reference by one pixel, and mark
a known-differing WPT page test as passing. All five must be assertion-RED, restore
byte-for-byte in `finally`, and remove `.mutation-lock`. Emission, unit and engine
verification follow restoration. No historical acceptance reference, contract,
metric or tolerance changes.

D1555 added 14 `order` cases from the same pin (BSD-3), with their four
references: css-flexbox `order/order-with-row-reverse`,
`order-with-column-reverse`, `order-abs-children-painting-order` and
`-different-container`, and css-grid `grid-items/grid-order-property-auto-placement-001`
to `005` match (css-flexbox 1 -> 5 executed, 0 -> 4 passing; css-grid 7 of 12
on the canonical Linux pin); `grid-order-property-painting-001` to `005` are
documented failures for the reference transport alone (the XHTML green square,
see angle-units-001) -- their pages hold the whole green square and no red.

D1922 added a twenty-first suite, `selectors`: WPT's 16 static `:has()`
match reftests at the pin with their references -- the 15
`css/selectors/has-style-sharing-*` cases (seven element, eight
pseudo-element), which ask `:has(> span)`, `:has(> .a) .b` or
`:not(:has(span))` of siblings a style-sharing cache could confuse, and
`has-visited` (`:has(:link)`, `:has(:visited)`, `:has(:any-link)`). Before
D1922 a leading combinator made the rule invalid: the six element cases with
one failed, `has-style-sharing-007` (`:not(:has(span))`) passed, and the
eight pseudo-element cases rendered a blank page, which the runner refuses.
After it 15 of the 16 match on the canonical Linux pin (run 51911770575);
`has-style-sharing-pseudo-008` was a failure for marker placement, not
`:has()` -- an EMPTY `li`'s outside marker sat at the content edge where the
reference's, whose `li` holds an empty `span`, hung with its suffix space
trimmed -- until D1928 hung every outside marker with its space (16 of 16).
WPT's `:has()` testharness files are transcribed into `bb selectors` instead
(`test/selectors/README.md`).

D1929 added WPT's 26 static `:nth-child(An+B of S)` and
`:nth-last-child(An+B of S)` match reftests with their own references to the
same suite: `nth-child-of-*` and `nth-last-child-of-*` (class name, tag
name, compound and complex selectors, many children, nesting, no space after
`of`, a pseudo-element on the subject, style sharing), `nth-child-specificity-1`
to `4` and `nth-last-child-specificity-1` to `4`, and `nth-of-selector-before`.
Before D1929 nome refused the selector. The cases whose reference is the
shared XHTML green square (`nth-child-of-attribute`, `-classname-002`,
`-has`, `-not`, `-nth-child`, `-universal-selector`, `nth-of-invalid`) are
transcribed into `bb selectors` (`test/selectors/nthof.json`) instead, since
that reference renders blank here (see angle-units-001). The four
`*-specificity-1`/`-2` rows carry nome's own tolerance (one channel level,
16 pixels): their cascade is the reference's element for element, but the
test paints white boxes where the reference paints none, so Poppler blends
the anti-aliased edges of the red boxes and blue borders over different
backdrops (4-8 pixels one level apart).

## Verification receipts

D1205 finishes 30 sequential checks/cohorts and the eight large-document host
jobs, with postcommit drift before push. Required core gates, fonts, fuzz replay,
both acceptance modes (72/72), all bindings and clean package consumers pass.
The prior 1,090-input corpus has 4,360 unchanged four-host comparisons and 8,720
PDFs in completed proofs. Production/generated/host sources remain unchanged.

Two inventory attempts hit their 900-second cohort cap, and one Go render hit
the ordinary 180-second transport timeout. Original logs remain in
`gate-diagnostics.json`. Source-checked checkpoints preserve completed inputs.
The large Filter Effects specification uses eight separate foreground host jobs,
each retaining the same 180-second render timeout and 900-second outer cap;
all eight PDFs are identical. Its full command arrays, timings and hashes are
in `large-input-shards/receipts.json`, linked by the inventory row. Every other
input continues through the ordinary inventory runner. No input, comparison,
engine bound or pixel budget is dropped or relaxed. Inventory receipts are
compressed `.json.gz` files; raw gate logs are gzip-compressed too. Summary,
source fingerprints, five RED mutation receipts and the gcpm audit are alongside
them in `docs/research/data/d1205/`.

## resvg subset (B18)

`bb resvg` checks SVG input against a pinned subset of
[resvg's test suite](https://github.com/linebender/resvg) (tag v0.50.0,
`crates/resvg/tests/tests`, Apache-2.0 OR MIT, taken under MIT;
`test/resvg/LICENSE-MIT`). It covers 160 cases with no text and no external
resource, chosen across shapes, painting, paint servers, masking, structure
and filters. Each case is the upstream `.svg` and the `.png` resvg rendered
for it at 300 px wide. Nome draws the SVG as an `<img>` exactly the PNG's
size on a page of that size with no margin. The four hosts must agree on the
PDF bytes. Poppler (the pinned version) rasterizes it at 96 dpi, and both
sides are composited over white.

The comparison is tolerant because the reference comes from another
rasterizer, tiny-skia. A pixel differs when an RGB channel is more than 64
levels away, and a case matches when at most 400 of its 90,000 pixels differ.
That pair is the manifest's and covers the whole suite. A case cannot carry
its own bound. Calibration over 938 candidates: the 1.5 px antialiased image
frame every resvg test draws differs by 32-64 levels on about 2,400 pixels,
and by more than 64 on 4. At a 64-level threshold, 598 candidates are within
400 pixels and 624 within 900. A mutation that draws the same SVG 2 px
smaller (a 0.7% scale change) turns all 23 passes of a half-suite run RED.

| Area | Match | Expected failures |
|---|---:|---:|
| shapes | 14 | 0 |
| painting | 18 | 2 |
| paint-servers | 10 | 1 |
| masking | 7 | 0 |
| structure | 11 | 0 |
| filters | 87 | 10 |
| **Total** | **147** | **13** |

B19 added 71 filter cases (60 matches, 11 recorded differences) out of the 407
self-contained cases of resvg's `tests/filters`, choosing every implemented
primitive, the region and subregion rules, color-interpolation-filters and
flood properties; the differences and their reasons are in the manifest and in
docs/research/svg-filters.md. D1396 added 20 lighting cases (feDiffuseLighting,
feSpecularLighting and the three light sources) and two radial `fr` cases, all
matches, and flipped `fr=0.7` and `feDiffuseLighting/single-light-source`.

The ratchet is WPT's: an expected pass that does not match is RED, and an
expected failure that matches prints `NEW PASS`. The largest remaining gaps are
feImage (not evaluated), BackgroundImage, and filtered pattern fills, whose
SourceGraphic the raster island cannot draw (every resvg feConvolveMatrix case).

## Fragment assertions (B18, P8.1)

`bb fragassert` projects every inventory input (each tracked
`test/**/*.html`, plus books 3 and 12) with the Go host and the driver's
medium. It then reads the placement list and the fragment arena. These are
internal arenas, read through `reflect` in the test program
`kin/scripts/fragassert.go`, so the host API is unchanged. It checks the
following on every placed fragment:

| Check | Rule | Breaks / inputs |
|---|---|---:|
| page-range | every placement is on one of the document's pages | 0 / 0 |
| page-of | a box's first placed fragment is on `Projection.PageOf(box)` | 6,054 / 56 |
| size | no negative inline or block size | 0 / 0 |
| continuation | a fragment that stopped has a later fragment of its box | 2 / 2 |
| order | in the page trees, a box that finished does not stop again later | 0 / 0 |
| off-page | no fragment with an area lies wholly outside its page box | 215 / 7 |
| outside-parent | a child's border box is inside its parent's, with 1px slack | 177 / 32 |
| trees | the page trees rebuild from child counts | 1 / 1 |

Overflow that CSS allows is not counted. A child may leave its parent when it
is a float, positioned or transformed, when it has a negative margin, indent
or spacing, when the parent's or the child's own size in that axis is not
`auto` or the parent's overflow is not `visible`, or when the parent shows a
slice band. A positioned box may also leave the page. Everything else is
listed per input and per check in `test/fragassert/known.json` with a count
and a reason. An input may break a check at most that many times, and fewer
breaks print `IMPROVED`. Three checks have no breaks in any input and are, in
effect, strict. The run covers 3,680 pages and 144,228 placements, in about
6 minutes as six shards.

## PDF/A and PDF/UA sweep (B18)

`bb conformsweep` renders the 72 acceptance documents and the 8 driver
render documents under five claims: PDF/A-1b, PDF/A-2b, PDF/A-3u, PDF/A-2a
with PDF/UA-1, and PDF/UA-1 alone. veraPDF 1.30.4 validates every file nome
writes, using the matching flavours (both 2a and ua1 for the combined claim).
A job nome refuses at preflight writes no file and claims nothing. Such jobs
are counted and listed in `test/conformsweep/known.json`, so a claim cannot
turn into a refusal unseen. A written file must be compliant, or its failed
rules must be listed with a reason.

| Claim | Written | Compliant | Known failures | Refused |
|---|---:|---:|---:|---:|
| PDF/A-1b | 61 | 60 | 1 | 19 |
| PDF/A-2b | 79 | 78 | 1 | 1 |
| PDF/A-3u | 78 | 77 | 1 | 2 |
| PDF/A-2a + PDF/UA-1 | 59 | 59 | 0 | 21 |
| PDF/UA-1 | 59 | 59 | 0 | 21 |

The three failures are B16's: reals beyond PDF/A-1's 32767 limit in one
document, and a `.notdef` glyph that PDF/A-2b and PDF/A-3u forbid. The
refusals are correct ones (missing `lang`, missing `<title>`, a Figure
without alt text, transparency under PDF/A-1, a glyph with no Unicode mapping
at the u/a levels), apart from five `image-rendering` refusals that B23 could
avoid. veraPDF is GPLv3+/MPLv2+ and its validation profiles
([veraPDF-validation-profiles](https://github.com/veraPDF/veraPDF-validation-profiles))
are CC BY 4.0. Nothing of either is vendored; the gate runs the installed
tool (`~/.local/bin/verapdf` or `PATH`).
