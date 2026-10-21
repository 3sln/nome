# Real document acceptance results

Measured 2026-10-21 on macOS, Go driver from D1129 plus the D1130 text-pass
fix; Google Chrome **155.0.8059.85**, Node 24.6.0, the repository's
`LiberationSansBold.ttf`, and Poppler for both arms. No document network access.
The same HTML, resource bytes, print media and authored page sizes reach both
engines. CDP waits for the bundled fonts and image decoding before printing.
Chrome's browser profile is temporary; no existing browser process is touched.

There are **24 documents / 36 pages per engine**. All page counts match.
The differential has **7 passes and 17 failures**, with every failure kept red
and associated with the observations below. Six passes have narrowly documented
raster allowances; one passes the default limits. This is a test net, not a
claim of Chrome parity. `bb acceptance-check` separately checks render/content
contracts, repeat determinism and eight representative PDFs across four hosts.

## Results

Page counts are nome/Chrome. MAE is the maximum per-page difference of 4×4
ink-cell averages, divided by 255. Ink difference divides the same absolute
error by the larger total ink mass; white page area cannot dilute that score.
Text difference is `1 - SequenceMatcher.ratio()` on the full
`pdftotext -layout` word sequence; zero is exact. All three checks contribute
to the verdict. Both raster thresholds apply to every page, not an average
across the document. Page-size mismatches beyond one 96-dpi pixel fail too.

| Document (`test/acceptance/*.html`) | Pages | Max MAE | Max ink | Text diff | Verdict | Triage |
| --- | --- | --- | --- | --- | --- | --- |
| `invoice-single` | 1/1 | 0.00968 | 0.3139 | 0.0000 | FAIL | A |
| `invoice-services` | 1/1 | 0.00831 | 0.3029 | 0.0000 | FAIL | A |
| `invoice-multipage` | 3/3 | 0.02855 | 0.4758 | 0.0000 | FAIL | A |
| `invoice-spans` | 1/1 | 0.00543 | 0.2680 | 0.0000 | FAIL | A |
| `quote` | 1/1 | 0.01018 | 0.3344 | 0.0000 | FAIL | A, D |
| `receipt-thermal` | 1/1 | 0.00920 | 0.4166 | 0.0000 | FAIL | A, Q |
| `receipt-return` | 1/1 | 0.00473 | 0.2486 | 0.0000 | FAIL | A |
| `letter-business` | 1/1 | 0.00959 | 0.2980 | 0.0000 | PASS | R |
| `letter-window` | 1/1 | 0.00590 | 0.2784 | 0.0000 | PASS | R |
| `letter-multipage` | 2/2 | 0.05544 | 0.9919 | 0.0000 | FAIL | B |
| `report-quarterly` | 1/1 | 0.03209 | 0.6629 | 0.0000 | FAIL | A, C, D |
| `report-toc` | 4/4 | 0.00884 | 1.7347 | 0.0327 | FAIL | F, X |
| `report-footnotes` | 1/1 | 0.00788 | 0.3800 | 0.0000 | FAIL | D, G, X |
| `report-audit` | 5/5 | 0.00737 | 0.1790 | 0.0000 | PASS | R |
| `shipping-label` | 1/1 | 0.00564 | 0.1481 | 0.0000 | PASS | — |
| `shipping-customs` | 1/1 | 0.00998 | 0.3015 | 0.0000 | FAIL | A |
| `product-grid` | 1/1 | 0.00480 | 0.2874 | 0.0000 | PASS | R |
| `product-card` | 1/1 | 0.01727 | 0.9426 | 0.0000 | FAIL | E |
| `certificate` | 1/1 | 0.00306 | 0.2319 | 0.0000 | PASS | R |
| `certificate-landscape` | 1/1 | 0.00406 | 0.2464 | 0.0000 | PASS | R |
| `statement-bank` | 3/3 | 0.02920 | 0.4899 | 0.0000 | FAIL | A |
| `statement-account` | 1/1 | 0.02002 | 0.4018 | 0.0000 | FAIL | A |
| `resume` | 1/1 | 0.01115 | 0.3660 | 0.0222 | FAIL | D, T |
| `packing-list` | 1/1 | 0.00927 | 0.3705 | 0.0000 | FAIL | A, D |

## Engine bug fixed: D1130

The first run extracted no `Page X of Y` from any document using the common
page `font:10px Acceptance` shorthand. Explicit `font-size`/`font-family`
worked; adding an explicit `/line-height` to the shorthand also worked.
The shorthand resets omitted line height to `normal`, as CSS Fonts requires.

`tp-paragraph` still refused nonpositive `ul-used-line-height`, carrying D829's
old assumption that nobody had built per-box font metrics. `textfaces` has
since built exactly those metrics before this caller runs, including the
selected face's scaled ascent+descent for `normal`. The fix consumes that
already measured line-height field. It adds no host logic and no guessed
font multiplier. The three new engine assertions cover page-context font
shorthand, margin-context shorthand and normal body line height. The body
baseline assertion derives 136 LayoutUnits of removed half-leading from
`(40*64 - (1854+434))/2` at 32px/2048 UPEM. One existing expectation had
explicitly asserted that normal paragraphs were unmeasured; it now asserts
that the one authored paragraph is measured, with the CSS 2.1 §10.8.1 reason
beside it. Engine: **1279 → 1282**; unit: **855 laws in each of three targets**.

An initial investigation tried treating empty shorthand components specially
in the margin reader. It did not fix the production failure and was removed.
A version of the fixture with explicit `/40px` was weak: removing that attempted
fix survived it. The final tests use the actual omitted line height; disabling
its metric fallback or reading an unmeasured box makes all three assertions
red. Source was restored, all four arms re-emitted, and engine/unit rerun.
After D1130, every footer contract passes and 22 documents have identical text
sequences. The other two extraction differences are described as X and T.

## Failure triage

**A — Automatic table widths: permitted algorithm difference, still a parity
failure.** The twelve documents marked A use automatic table layout. Nome's
D323 width distribution differs from Chrome's; fixed `report-audit` columns
agree within 0.05pt. Examples from matched word bounds: the Hours column in
`invoice-single` is 39.5pt left of Chrome, the Q2 column in `report-quarterly`
75.7pt left, and Transaction in `statement-bank` 13.1pt right. Row placement,
row count, repeated headers/footers, totals, body-item multiplicity and complete
word sequences agree. CSS 2.1 §17.5.2.2 leaves automatic sizing implementation
dependent, so these are not evidence of a specification violation. They remain
red because that degree of visible difference needs a deliberate parity policy,
not a font tolerance. ROADMAP P8.3 records every affected fixture.

**B — Line wrapping: nome investigation.** `letter-multipage` puts
`November.` on the preceding line, shifting subsequent paragraphs 12pt upward.
Small accumulated advance differences near the line's right edge are a likely
cause; the cause is not proven. The complete word sequence and two-page count
still match. A full shifted paragraph is not an antialiasing difference.

**C — HTML image dimensions: nome production gap.** `report-quarterly` declares
its JPEG `width="240" height="80"`; nome paints the intrinsic 120×40 image,
while Chrome uses the attributes. The caption/subsequent section move about
30pt. CSS-sized `.logo` images in the invoices render at their authored sizes.
This needs presentational-hint integration, not a fixture changed to avoid it.

**D — List marker placement: nome geometry gap.** In `resume`, bullet item
content is about 5.65pt too far right. Ordered list markers/content in the
reports, quote and packing list are about 10pt too far right. For example,
`report-footnotes` puts “Repeat” at x=52pt versus Chrome x=42pt; its “1.” is
at 42pt versus 31.99pt. The CSS has `padding-left:24px` and outside markers.
Record and isolate this before changing the marker/layout caller.

**E — Flex formatting-context margins: nome investigation.** `product-card`
starts Cleaning/Storage about 8.8pt above Chrome and the following Made line
16.5pt above. Horizontal origins agree within 0.43pt. Margin collapse across
flex item boundaries is a candidate cause, not an established diagnosis.

**F — Forced-page leading margins: nome investigation.** `report-toc` has four
pages in both engines, but the later section headings are about 11.6pt earlier
in nome. Retained/adjoining margins at forced breaks need an isolated engine
fixture; the unrelated generated-navigation difference does not excuse this.

**G — Footnotes: nome production gap without a Chrome oracle.**
`report-footnotes` leaves both notes inline without calls, markers or a
footnote area. Chrome also leaves them inline. Therefore matching text would
not establish footnote support; the current raster failure comes from D.
ROADMAP requests production integration plus a manually placed reference and
footnote-specific geometry assertions. This document deliberately surfaces the
gap rather than claiming its successful render means supported footnotes.

**X — Expected Chrome limitations, not nome bugs.** Chrome 155 does not support
`leader()`/`target-counter()` in `report-toc`, nor GCPM footnotes. Nome does
produce dotted leaders and page targets 2/3/4 in the TOC; those generated tokens
explain its text diff. The manifest names these limitations from a closed
`oracle_gaps` vocabulary. The tests still run; their other failures are not
excluded. General reftests for Chrome-only gaps remain open in P8.1.

**T — Expected extraction representation difference.** Nome's five resume
bullets extract as standalone `•` words; Chrome's markers do not. The harness
keeps the exact sequence difference visible. This alone is not a ToUnicode
bug; the independent marker placement discrepancy D still fails the document.
No blanket text tolerance or punctuation stripping was added.

## Raster allowances and page alignment

The default per-page limits were chosen before running the corpus:
MAE **0.012**, ink difference **0.15**, exact word sequence, equal page counts.
The six R documents were checked with Poppler `-bbox-layout`, matching identical
word tokens in order and comparing their origins. Their manifest exceptions
raise only the ink limit, retaining MAE, page-count and exact-text checks:

| Document | Maximum measured absolute origin difference x/y (pt) | Ink limit |
| --- | --- | --- |
| letter-business | 0.17 / 0.123 | 0.32 |
| letter-window | 0.12 / 0.12 | 0.30 |
| report-audit | 0.05 / 0.24 | 0.20 |
| product-grid | 0.30 / 0.68 | 0.31 |
| certificate | 0.52 / 0.22 | 0.25 |
| certificate-landscape | 0.60 / 0.34 | 0.27 |

These are subpixel/subpoint font, centering and physical-unit rounding
allowances at 96 dpi, not permissions to displace a paragraph or table column.
The exception records retain the measured bounds and link this decision.
The 12px, 16px, 20px, 24px, 28px and 32px Liberation text in these documents
has different PDF glyph-coordinate/ink rounding between engines. No threshold
was raised for any of the seventeen remaining failing documents.

**Q — Chrome physical-size quantization.** For `receipt-thermal`, nome's
80×160mm MediaBox is 226.770×453.539pt; Chrome's is 227.040×454.080pt. At 96 dpi,
that changes the raster height by one pixel. The comparison pads only the far
page edges with white, with a strict one-pixel size bound; it never translates,
content-aligns or rescales pages. This removes a false size mismatch, while
that receipt still fails on its genuinely different table columns (A).

## Running and evidence

```
bb acceptance --output /tmp/nome-acceptance
bb acceptance --verify --output /tmp/nome-acceptance-verify
bb acceptance-check
```

`bb acceptance` is opt-in and excluded from `bb gates`. It returns nonzero on
these known parity failures; there is no expected-failure laundering. `--verify`
returns the same result against the committed compact Chrome snapshot without
launching Chrome. `--regenerate` explicitly rewrites the reference and refuses
partial inventories; its diff, version pin and input hashes require review.
No PNGs/PDFs are committed. The compact Chrome reference is approximately
124 KiB; local `--output` artifacts contain PDFs, per-page scores and word edits.

The comparator first verifies an unchanged independent reference passes and
that four damaged copies fail: changed page count, missing word, moved ink,
and wrong page size. Source mutations disabling page/raster/text checks must
turn these controls red. The self gate passes **24/24** authored page/content/footer
contracts (including running headers and TOC targets 2/3/4) and repeated-byte
checks, then eight selected documents agree in Go/Rust/Java/C#;
it never regenerates expectations or treats host agreement as a layout oracle.

D1130's 32 sequential gates are engine, unit, limits, identity, driver, check,
harnesses, values, ua, cascade, computed, linebox, lines, positioned, tables,
pagebox, running, leader, marker, bidi, shape, script, fragmentainer, floats,
exclusion, pagecol, multicol, fontpick, fontrun, fontmatch, embedders and hosts;
post-commit drift is green. The final acceptance-check and harnesses gates are
green too; live and stored-reference differential results have identical
per-document metrics and word edits (7 pass / 17 intentionally red). The first identity run under inherited
`LC_ALL=C` made Java replace non-ASCII output with `?`; rerunning under
`LC_ALL=en_US.UTF-8` passed. No host or test expectation was altered for that
environment issue. Free disk was checked before and throughout long runs
(19 GiB initially, at least 18 GiB during validation).
