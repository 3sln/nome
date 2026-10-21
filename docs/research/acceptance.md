# Real document acceptance results

Measured 2026-10-21 on macOS; initial Go driver D1129 plus D1130, updated
for D1132 automatic table widths and D1133 wrapping; Google Chrome **155.0.8059.85**, Node 24.6.0, the repository's
`LiberationSansBold.ttf`, and Poppler for both arms. No document network access.
The same HTML, resource bytes, print media and authored page sizes reach both
engines. CDP waits for the bundled fonts and image decoding before printing.
Chrome's browser profile is temporary; no existing browser process is touched.

There are **24 documents / 36 pages per engine**. All page counts match.
The initial differential had **7 passes and 17 failures**. After D1132 it has
**17 passes and 7 failures**, with every remaining failure kept red and associated
with the observations below. Sixteen passes have narrowly documented raster
allowances; one passes the default limits. This is a test net, not a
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
| `invoice-single` | 1/1 | 0.00638 | 0.2070 | 0.0000 | PASS | R (D1132) |
| `invoice-services` | 1/1 | 0.00526 | 0.1916 | 0.0000 | PASS | R (D1132) |
| `invoice-multipage` | 3/3 | 0.01158 | 0.1930 | 0.0000 | PASS | R (D1132) |
| `invoice-spans` | 1/1 | 0.00354 | 0.1746 | 0.0000 | PASS | R (D1132) |
| `quote` | 1/1 | 0.00754 | 0.2475 | 0.0000 | FAIL | D |
| `receipt-thermal` | 1/1 | 0.00649 | 0.2938 | 0.0000 | PASS | Q |
| `receipt-return` | 1/1 | 0.00379 | 0.1993 | 0.0000 | PASS | R (D1132) |
| `letter-business` | 1/1 | 0.00959 | 0.2980 | 0.0000 | PASS | R |
| `letter-window` | 1/1 | 0.00590 | 0.2784 | 0.0000 | PASS | R |
| `letter-multipage` | 2/2 | 0.01709 | 0.3062 | 0.0000 | PASS | R (D1133) |
| `report-quarterly` | 1/1 | 0.03001 | 0.6198 | 0.0000 | FAIL | C, D |
| `report-toc` | 4/4 | 0.00884 | 1.7347 | 0.0327 | FAIL | F, X |
| `report-footnotes` | 1/1 | 0.00788 | 0.3800 | 0.0000 | FAIL | D, G, X |
| `report-audit` | 5/5 | 0.00737 | 0.1790 | 0.0000 | PASS | R |
| `shipping-label` | 1/1 | 0.00564 | 0.1481 | 0.0000 | PASS | — |
| `shipping-customs` | 1/1 | 0.00795 | 0.2400 | 0.0000 | PASS | R (D1132) |
| `product-grid` | 1/1 | 0.00480 | 0.2874 | 0.0000 | PASS | R |
| `product-card` | 1/1 | 0.01727 | 0.9426 | 0.0000 | FAIL | E |
| `certificate` | 1/1 | 0.00306 | 0.2319 | 0.0000 | PASS | R |
| `certificate-landscape` | 1/1 | 0.00406 | 0.2464 | 0.0000 | PASS | R |
| `statement-bank` | 3/3 | 0.01328 | 0.2846 | 0.0000 | PASS | R (D1132) |
| `statement-account` | 1/1 | 0.00999 | 0.2006 | 0.0000 | PASS | R (D1132) |
| `resume` | 1/1 | 0.01115 | 0.3660 | 0.0222 | FAIL | D, T |
| `packing-list` | 1/1 | 0.00651 | 0.2603 | 0.0000 | FAIL | D |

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

**A — Automatic table widths: resolved in D1132.** Production automatic
layout now uses the CSS Tables 3 sizing guesses, percentage/length/auto
priorities and proportional excess distribution permitted by CSS 2.1
§17.5.2.2. Four engine rows cross-check exact widths against Chrome 155;
three failed before the fix. All twelve previously affected documents now
have matching table word origins within 0.2pt horizontally. Nine pass with
the measured residual raster allowances below. `quote`, `report-quarterly`
and `packing-list` retain their independent list/image failures. The
historical D323 solver is still independently gated; production calls the
new browser distribution. See `tables.md` for arithmetic and the changed
constrained-column unit expectation.

**B — Line wrapping: resolved in D1133.** The schedule sentence's raw font
advance is `91494*12/2048 = 536.09765625px`; independently rounded glyph
advances added to only `535.921875px`, incorrectly fitting the 536px line.
The word cache now retains signed sub-LayoutUnit fractions from both cached
and uncached shaping. The paragraph width index accumulates them before
truncation to LayoutUnits, including the hyphenated/none path and tab refits.
Painted glyph advances, intrinsic sizes and stored paint widths keep their
previous convention, so unchanged breaks retain byte-identical output.
Six engine rows include cold/warm cache, uncached RTL, `hyphens:none`, a
537px fit control and Chrome's sub-unit quantization control. The three main
fixtures and the separate `hyphens:none` fixture were RED before their fixes.

The complete acceptance document now has matching line/page placement:
matched word origins differ by at most **0.16pt x / 0.41pt y**, with exact
word sequences and two-page counts. Its dense text has residual MAE 0.01709
and ink difference 0.3062; the manifest permits at most **0.018 / 0.33**.
That allowance still rejects the original 12pt paragraph displacement
(MAE 0.05544 / ink 0.9919). Every other acceptance score is unchanged.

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

### D1132 allowances after table geometry converged

Every matched word token in the nine table-only documents was checked with
Poppler `-bbox-layout` against the original live Chrome PDFs. No content
alignment or coordinate translation was used. The bounds include page margin
text. Full word sequences and page counts are exact. The remaining differences
are subpixel font coordinates and raster quantization of collapsed borders;
the original displaced-column tolerance was not retained. These allowances
apply only after the new geometry is in place; the old driver still fails
every one of the nine documents under the new thresholds.

| Document | Max absolute x/y word-origin difference (pt) | Ink limit | MAE limit |
| --- | --- | --- | --- |
| invoice-single | 0.07 / 0.41 | 0.22 | 0.012 |
| invoice-services | 0.07 / 0.41 | 0.21 | 0.012 |
| invoice-multipage | 0.09 / 0.41 | 0.21 | 0.012 |
| invoice-spans | 0.08 / 0.41 | 0.19 | 0.012 |
| receipt-thermal | 0.19 / 0.36 | 0.31 | 0.012 |
| receipt-return | 0.06 / 0.41 | 0.22 | 0.012 |
| shipping-customs | 0.08 / 0.18 | 0.26 | 0.012 |
| statement-bank | 0.12 / 0.41 | 0.31 | 0.014 |
| statement-account | 0.10 / 0.41 | 0.22 | 0.012 |

`statement-bank` has dense repeated ruled rows; its residual per-page MAE
reaches 0.01328 despite matching word positions within 0.12pt horizontally
and 0.41pt vertically. Its bounded 0.014 allowance records that raster
quantization explicitly. Neither list displacements nor wrapping/image
failures receive allowances in D1132.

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

## D1132 validation and compatibility

Engine **1282 → 1286**; unit **855 laws in each of Go/Rust/C#**. Three
targeted mutations were assertion RED: equal excess instead of max-content
proportions, growth ignoring constrained columns, and percentage resolution
at half its preferred share. Restored, emitted, and reran full engine/unit.
The four engine geometry examples also match Chrome's CSS-pixel widths.

Sequential gates green: engine, unit, limits, identity, driver, check,
harnesses, values, ua, cascade, computed, linebox, positioned, tables,
tableauto, tablefix, tableborder, tablepage, pagebox, fragmentainer, embedders,
hosts and acceptance-check. The self gate is 24/24; stored-reference verify is
**16 PASS / 8 FAIL**, preserving every remaining failure. Post-commit drift
is required too. A C# local-name conflict in the first unit run was corrected;
no host changed. Disk remained at least 18 GiB free.

Compared **595** documents with the frozen pre-change Go driver: **471 exact
bytes, 124 intended changes**. Every `test/driver/render` document is exact.
The intended differences are automatic column widths, consequent cell text
alignment/wrapping, and their table geometry in the twelve A acceptance
fixtures; the actual tables in `test/counters/css-lists-3-ed.html`,
`test/counters/css-lists-3.html`, `test/flex/css-flexbox-1.html`,
`test/floats/css2-visuren.html`, `test/grid/css-grid-2.html`; books with
3/6/12/24/48/96/192 chapters; and the 100 invoice small documents with even
seeds 0 through 198. The 100 odd-seed letters are exact. The first 100 tracked
HTML files, including all seventeen changed tracked files, were also compared
in all four new hosts with no disagreement; driver/identity/acceptance-check
provide the regular cross-host checks. Chrome snapshot/resource bytes and
all authored acceptance HTML remain unchanged.

## D1133 validation and compatibility

Engine **1286 → 1292**; all previous expectations are unchanged. Unit has
**855 laws in each of Go/Rust/C#**. Three targeted source mutations were
assertion RED: omit refined fitting, omit cached word fractions, and omit
uncached run fractions (the RTL fixture alone catches the last). Source was
restored, all targets emitted, and full engine/unit rerun. Rust required the
uncached row count bound before borrowing its arena; no host changed.

The 32 sequential green gates are engine, unit, limits, identity, driver,
check, harnesses, values, ua, cascade, computed, linebox, lines, positioned,
tables, bidi, shape, script, wspace, fontpick, fontrun, fontmatch,
fragmentainer, floats, exclusion, pagecol, multicol, pagebox, leader,
embedders, hosts and acceptance-check. The self gate remains 24/24; stored
Chrome verification moves **16 PASS / 8 FAIL → 17 PASS / 7 FAIL**. Every
other acceptance score is identical. Post-commit drift is required too.

The pre-change driver comparison covers 595 documents: **542 exact bytes;
53 intended line-break/reflow changes** in `letter-multipage`, all seven
3/6/12/24/48/96/192-chapter books and 45 small invoices. Every other tracked
HTML document, every driver render fixture and all small letters are exact.
The changed small-document seeds are: 0,2,4,6,12,14,16,18,22,24,26,28,30,32,34,36,38,40,42,44,46,48,50,52,54,56,60,62,64,66,68,70,72,74,76,78,80,82,84,86,88,90,92,94,96. Glyph paint widths and intrinsic sizing keep their previous integer
convention; only fitting uses the accumulated fractions. Original references
and authored acceptance HTML are unchanged. Disk stayed above 17 GiB free.
