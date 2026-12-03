# Real document acceptance results

> **Superseded by D1187–D1190** ([ROADMAP](../../ROADMAP.md)), for the opening corpus count and “current results”: later feature decisions expanded acceptance to 72/72. The 24-document Chrome155 results below remain the original baseline; later sections and `test/acceptance/manifest.json` describe subsequent evidence.

Measured 2026-10-21 on macOS. The baseline is D1129 plus D1130; the
current results include D1132–D1137. Google Chrome **155.0.8059.85**,
Node 24.6.0, the repository's
`LiberationSansBold.ttf`, and Poppler for both arms. No document network access.
The same HTML, resource bytes, print media and authored page sizes reach both
engines. CDP waits for the bundled fonts and image decoding before printing.
Chrome's browser profile is temporary; no existing browser process is touched.

There are **24 documents / 36 pages per engine**. All page counts match.
The initial differential had **7 passes and 17 failures**. After the fixes below it has
**24 passes and 0 failures**. Twenty-two passes have narrowly documented raster
allowances; two pass the default limits. Resume and TOC permit only complete,
indexed extraction edits for the independently verified differences below. This is a test net, not a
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
| `quote` | 1/1 | 0.00604 | 0.1985 | 0.0000 | PASS | R (D1134) |
| `receipt-thermal` | 1/1 | 0.00649 | 0.2938 | 0.0000 | PASS | Q |
| `receipt-return` | 1/1 | 0.00379 | 0.1993 | 0.0000 | PASS | R (D1132) |
| `letter-business` | 1/1 | 0.00959 | 0.2980 | 0.0000 | PASS | R |
| `letter-window` | 1/1 | 0.00590 | 0.2784 | 0.0000 | PASS | R |
| `letter-multipage` | 2/2 | 0.01709 | 0.3062 | 0.0000 | PASS | R (D1133) |
| `report-quarterly` | 1/1 | 0.01052 | 0.2162 | 0.0000 | PASS | R (D1135) |
| `report-toc` | 4/4 | 0.00415 | 0.4850 | 0.0327 | PASS | F, X, R (D1137) |
| `report-footnotes` | 1/1 | 0.00666 | 0.3210 | 0.0000 | PASS | G, X, R (D1134) |
| `report-audit` | 5/5 | 0.00737 | 0.1790 | 0.0000 | PASS | R |
| `shipping-label` | 1/1 | 0.00564 | 0.1481 | 0.0000 | PASS | — |
| `shipping-customs` | 1/1 | 0.00795 | 0.2400 | 0.0000 | PASS | R (D1132) |
| `product-grid` | 1/1 | 0.00480 | 0.2874 | 0.0000 | PASS | R |
| `product-card` | 1/1 | 0.00255 | 0.1390 | 0.0000 | PASS | — (D1136) |
| `certificate` | 1/1 | 0.00306 | 0.2319 | 0.0000 | PASS | R |
| `certificate-landscape` | 1/1 | 0.00406 | 0.2464 | 0.0000 | PASS | R |
| `statement-bank` | 3/3 | 0.01328 | 0.2846 | 0.0000 | PASS | R (D1132) |
| `statement-account` | 1/1 | 0.00999 | 0.2006 | 0.0000 | PASS | R (D1132) |
| `resume` | 1/1 | 0.00914 | 0.2998 | 0.0222 | PASS | T, R (D1134) |
| `packing-list` | 1/1 | 0.00546 | 0.2183 | 0.0000 | PASS | R (D1134) |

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
and `packing-list` retained independent list/image failures at that stage,
resolved in D1134–D1135. The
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

**C — HTML image dimensions: resolved in D1135.** The existing kin-generated
attribute hint sheet now maps HTML `img` width/height through the standard
[dimension parser](https://html.spec.whatwg.org/multipage/common-microsyntaxes.html#rules-for-parsing-dimension-values) and emits `aspect-ratio: auto W / H` for length pairs.
The rule remains at author origin with zero specificity before authored CSS;
author `auto` overrides it. Parsing skips leading ASCII whitespace, requires
an initial digit, retains fractional digits and an immediately following
percent sign, and ignores remaining junk. Signed and leading-dot values fail
as HTML dimension rules require. Percentages do not supply an aspect ratio.

Quarterly now renders its JPEG at **240×80px**, removing the 30pt caption
and following-section displacement. All matched word origins are within
**0.16pt x / 0.41pt y**, pages/text are exact, and a bounded ink allowance
**0.24** covers residual measured ink 0.2162 (MAE 0.01052 keeps the default
0.012 limit). The original 30pt displacement fails both limits. Every other
acceptance metric is unchanged.

Ten engine assertions cross-check Chrome 155 for both/single dimensions,
loaded natural-ratio sizing, zero-specificity author `auto` overrides,
mismatched attribute ratio with CSS auto height, fractional/trailing-junk
values, percentages, invalid signed values and the computed auto ratio hint.
Seven were RED before fixing. Existing decoded-image ratio sizing supplies
the natural ratio when auto prefers it; no host sizing logic is added.

**D — List marker placement: resolved for the acceptance documents in D1134.**
Outside marker glyphs keep their Unicode, font, baseline and ink but consume
no principal-line advance; their visual positions hang into the margin.
Inside markers retain their inline advance. RTL punctuation is placed in
visual order without reversing decimal digits. Seven engine rows cover
outside/inside decimals, bullets, continuation baselines, suppression and
RTL one/two-digit markers. The first three outside fixtures were assertion
RED before fixing. At 12px Liberation, the decimal plus suffix measures
`427+213+213=853` LayoutUnits and the bullet plus suffix `269+213=482`;
content starts at `24*64=1536` for outside, not 2389 or 2018.

All five affected documents now have matched word origins within 0.16pt
horizontally. Four pass the measured allowances below; quarterly retained
the independent 30pt image-height discrepancy until D1135. Footnotes remain a
production gap despite their document now matching Chrome's inline fallback.

**E — Flex item margins: resolved in D1136.**
[Flexbox §4](https://www.w3.org/TR/css-flexbox-1/#flex-items) and
[Grid §6](https://www.w3.org/TR/css-grid-1/#grid-items) give items independent
formatting contexts. The kin fact caller now marks those contexts so first
and last child margins remain inside the item. A map of represented DOM
ancestors skips `display:contents` without changing any host interface.
Six production rows cover row/column/grid items, outer item margins,
`display:contents` and ordinary block collapse; five were assertion RED
before fixing and all six match Chrome's DOM geometry.

`product-card` now passes the **default limits**, without an exception:
MAE **0.00255**, ink **0.1390**, exact words/page count. Its matched word
origins are within **0.43pt x / 0.26pt y**. The earlier headings and following
Made line are corrected by retaining 12px leading plus 10px trailing child
margins. No other acceptance score changes. The isolated 20px child measures
`12+20+10=42px` in its item; two column items measure 84px. Outer item margins
5/7px add to 54px. Ordinary parent/child margins still collapse: 20px leading,
20px content and 30px trailing give 70px, not 92px.

**F — Forced-page leading margins: resolved in D1137.**
[CSS Break 3 §5.2](https://www.w3.org/TR/css-break-3/#break-margins)
truncates adjoining margins at an unforced break; at a forced break it
truncates the preceding margin and retains the following margin. A continued
ancestor at a forced boundary now keeps a fresh child's margin inside its fragment instead of
letting it escape through the ancestor's already consumed top edge. The
resume path recovers the previous in-flow sibling for `break-after`, and
only a fresh child can retain a forced-boundary margin. A continued child's
original margin is not repeated.

Ten production engine rows cover direct/section `break-before`, sibling
`break-after`, nested continued ancestors, a preceding 30px trailing margin,
continued content, explicit section margins, a second forced break inside a
continued section, ordinary overflow and first-page collapse. The six initial failing cases were assertion RED before fixing.
Chrome PDF geometry independently agrees for all ten: the 16px margin adds
1024 LayoutUnits to the 1990-LU baseline at 32px/40px; page three has the
original 1990-LU baseline. The old first-page collapse and overflow controls
remain exact. No historical engine expectation changes.

The complete TOC retains four pages and now has matched body/footer word
origins within **0.14pt x / 0.41pt y**, including the formerly displaced
headings. Only the already named Chrome generated-navigation gap remains.
The manifest permits exactly two full indexed text edits: replace the two
leader/target-bearing Overview and Participation tokens at `(4,4)` with
Chrome's plain words, and delete the exact dotted-leader-plus-4 token at
`(7,7)`. The literal tokens and dot counts are committed in the manifest;
raw difference **0.0327** and edits remain visible. Nome's authored self
contracts separately require dotted leaders and target pages **2/3/4**.
Changing any body word, edit position or navigation token fails.

The contents page's extra leader ink measures **0.48505**; the three body
pages measure at most **0.28558**, from residual font raster quantization.
A bounded ink limit **0.51** retains default MAE **0.012**, equal page counts
and one-pixel physical-size checks. Measured maximum MAE is **0.004154**.
The old 11.6pt heading displacement still fails (ink **1.7347**). No other
acceptance score changes. This allowance records Chrome's missing feature;
it does not establish general navigation parity.

**G — Footnotes: a manual geometry oracle, with Chrome's GCPM gap retained.**
D1140 moves both report bodies to the page-area foot and generates matching
calls/markers. Chrome 155 still renders the original input inline. Therefore
that original corpus comparison is preserved as a raw diagnostic rather than
used as an oracle for correct GCPM placement. A separately authored ordinary-CSS
reference with literal numbers and hand-derived positions is rendered by
Chrome and nome. Against its stored Chrome result, production has exact pages
and text, MAE **0.00538**, ink **0.2582**. The allowance tightens from ink0.35
to **0.28**, with MAE limited to **0.0065**. The self gate also compares nome's
production/manual renders and all four hosts. See [the plan](footnotes.md).

This manual reference validates this report's geometry and content. It cannot
validate the general fitting algorithm, policies, continuations, note-only
pages, page-context styling or named-page variation. Spec-derived engine rows
cover block/auto, policies, styled areas and inline/compact continuation;
P6.3 keeps the remaining named-width and context limits open. The GCPM oracle-gap label remains.

**X — Expected Chrome limitations, not nome bugs.** Chrome 155 does not support
`leader()`/`target-counter()` in `report-toc`, nor GCPM footnotes. Nome does
produce dotted leaders and page targets 2/3/4 in the TOC; those generated tokens
explain its text diff. The manifest names these limitations from a closed
`oracle_gaps` vocabulary. The tests still run; their other failures are not
excluded. General reftests for Chrome-only gaps remain open in P8.1.

**T — Expected extraction representation difference, narrowly allowed in D1134.**
Nome's five resume bullets extract as standalone `•` words; Chrome's painted
markers do not. Their geometry is now within 0.12pt horizontally of Chrome.
The manifest permits exactly five deletion edits, including their nome/Chrome
word indices: `(41,41)`, `(50,49)`, `(59,57)`, `(75,72)`, `(83,79)`. Raw
text difference 0.0222 and every edit remain visible. Any changed body word,
other token, changed edit position or different edit count still fails. The
comparator has a control proving this allowance rejects a missing body word;
a mutation broadly accepting text whenever an allowance exists is RED.
No punctuation stripping or general text threshold was added.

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
has different PDF glyph-coordinate/ink rounding between engines. At the initial D1131 baseline, no threshold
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
that receipt still failed on different table columns until D1132 (A).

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

## D1134 marker raster and extraction evidence

Matched word origins were checked against the original live Chrome PDFs,
including marker digits where both extract them. Exact pages/text remain
required, with only resume's five indexed bullet edits allowed:

| Document | Max absolute x/y word-origin difference (pt) | Ink limit | MAE limit |
| --- | --- | --- | --- |
| quote | 0.08 / 0.41 | 0.22 | 0.012 |
| report-footnotes | 0.15 / 0.41 | 0.35 | 0.012 |
| resume | 0.12 / 0.41 | 0.32 | 0.012 |
| packing-list | 0.05 / 0.41 | 0.24 | 0.012 |

The old driver still fails these allowances on displaced markers/content.
Quarterly's list x difference is at most 0.16pt; its image-height failure
stays red. Chrome's outside content begins at 24px, inside at 37.34375px;
nome differs by one LayoutUnit of glyph rounding in the inside case. A
separate RTL Chrome PDF confirms `.1` beside the content, and the two-digit
engine case preserves the digits' internal order. Body baseline 778 derives
from scaled hhea ascent 695, descent 163, and half-leading 83 at 12px/16px.

D1134 validation: engine **1292 → 1299**, no historical expectation changes;
unit **855 laws ×3**. Four mutations assertion RED: outside treated as inside,
retained marker advance, omitted margin hang, and a broad text allowance.
Restored, emitted, full engine/unit rerun. All 35 sequential gates are green:
engine, unit, limits, identity, driver, check, harnesses, values, ua, cascade,
computed, linebox, lines, positioned, tables, marker, bidi, shape, script,
wspace, fontpick, fontrun, fontmatch, fragmentainer, floats, exclusion,
pagecol, multicol, pagebox, leader, roles, paint, embedders, hosts and
acceptance-check. Self contracts **24/24**; Chrome verify **21 PASS / 3 FAIL**.
Post-commit drift is required too. Hosts are unchanged; disk stayed above
17 GiB free. The 595-document comparison has **581 byte-identical** outputs
and **14 intended marker placement/reflow changes**: the five D acceptance
documents, driver `report.html` and `tagged.html`, and all seven benchmark
books. All 200 small documents and every other tracked HTML output are exact.

## D1135 validation and compatibility

[HTML 15.4.3](https://html.spec.whatwg.org/multipage/rendering.html#attributes-for-embedded-content-and-images)
provides both dimension hints and the non-percentage auto aspect-ratio pair.
Kin extends the already connected dynamic hint sheet, reusing its exact
attribute selectors and CSS string escaping. Existing list hints retain their
bytes. Engine **1299 → 1309**, no historical expectations changed; unit
**855 laws ×3**. Width reading height, height reading width and omitted ratio
hints are three assertion-RED mutations. Restored, emitted, engine/unit rerun.

All 30 sequential gates are green: engine, unit, limits, identity, driver,
check, harnesses, values, ua, cascade, computed, linebox, positioned, tables,
counters, counterstyle, objectfit, pdfimage, pngread, jpeg, srcset, imageset,
pagebox, fragmentainer, bidi, shape, script, embedders, hosts and
acceptance-check. Self **24/24**; stored Chrome **22 PASS / 2 FAIL**.
Post-commit drift is required too. No host changed; disk stayed above 17 GiB.

Compared 595 documents with the pre-change driver: **590 exact bytes** and
five intended image-dimension/reflow changes: quarterly,
`test/clip/css-shapes-1.html`, `test/driver/render/doc.html`,
`test/flex/css-flexbox-1.html`, `test/wm/css-writing-modes-4.html`.
All seven books, all 200 small documents and every other tracked HTML output
are exact. Original Chrome references and authored acceptance HTML are intact.

## D1136 validation and compatibility

Engine **1309 → 1315**, no historical expectation changes; unit **855 laws ×3**.
Three source mutations are assertion RED: omit independent item contexts,
use the direct DOM parent, and omit grid items. The second is caught only by
the `display:contents` fixture. Restored, emitted, full engine/unit rerun.

All 34 sequential gates are green: engine, unit, limits, identity, driver,
check, harnesses, values, ua, cascade, computed, linebox, positioned, tables,
flexline, flexcross, flexmain, automin, gridplace, gridtrack, fragmentainer,
floats, exclusion, pagecol, multicol, pagebox, bidi, shape, script, marker,
leader, embedders, hosts and acceptance-check. Self **24/24**; stored Chrome
**23 PASS / 1 FAIL**. Post-commit drift is required too. No host interfaces or
host sources changed; disk stayed above 17 GiB during this slice.

The 595-document comparison has **594 exact bytes** and one intended change,
`product-card.html`, whose item child margins now remain inside the flex
formatting context. Every other tracked HTML file, every driver render PDF,
all seven books and all 200 small documents are exact. No tolerance changed.


## D1137 validation and compatibility

Engine **1315 → 1325**; unit **855 laws × three targets**. Ten engine rows
agree with Chrome PDF geometry. Three source mutants are assertion RED:
allow margin escape on a forced continuation, lose forced-boundary recovery,
and treat a continued child as fresh. The last repeats 16px at the second
forced break inside the same section, caught by the tenth row. Restore,
re-emit and rerun full engine/unit before committing. No historical engine
expectation changes and no host changes.

Reset margin escape only on the continuation path containing a forced
boundary. Against the saved pre-D1137 driver, **593/595 PDFs are byte-identical**.
Only `test/acceptance/report-toc.html` and `test/driver/render/doc.html` change:
retained leading heading margins and their following flow. All seven books,
all 200 small documents, the compositing specimen and every other render
fixture are exact. Ordinary page overflow receives no incidental change.

All 35 sequential gates are green: engine, unit, limits, identity, driver,
check, harnesses, values, ua, cascade, computed, linebox, lines, positioned,
tables, fragmentainer, breakprop, earlybreak, floats, exclusion, pagecol,
multicol, pagebox, pagesel, pagesize, namedpage, running, leader, marker,
bidi, shape, script, embedders, hosts and acceptance-check. Self **24/24**;
stored Chrome verification **23 PASS / 1 FAIL → 24 PASS / 0 FAIL**. The old
TOC still fails the new raster allowance; removing `volunteers` from the
fixed TOC still fails the exact-edit allowance. Post-commit drift is green.
Disk remained above the 10 GiB stop threshold, approximately 17 GiB free.


## D1138 footnote plan validation

Production integration remains open under P6.3 and P8.3; this group records
the permitted plan because collection, generated content, independent layout,
page fitting and painting have no production connection. No new engine row
claims footnote support. The plan requires before-fix production geometry
rows and an independently authored manual reference for the eventual caller.

Three mutations of the existing arithmetic kernel are assertion RED: remove
the one-based numbering offset, retain a separator on a page with no calls,
and cap a note-only final page at zero. These prove the existing helper tests,
not production placement. Sources were restored, all targets re-emitted,
and full engine **1325/1325**, unit **855 laws × three targets**, and footnote
**25628/25628** passed. The committed change contains no Kin, generated-code,
host, acceptance input, reference or allowance change.

Twelve sequential gates are green: engine, unit, limits, identity, driver,
check, harnesses, footnote, values, selectors, pagebox and acceptance-check.
Self **24/24**; stored Chrome verification remains **24 PASS / 0 FAIL**, with
all per-document scores, limits and raw edits identical to D1137. Disk remained
above the 10 GiB stop threshold, approximately 17 GiB free.

Against the saved pre-group driver, **595/595 PDFs are byte-identical** across
the corpus, render fixtures, seven benchmark books and 200 small documents.
There are no intended output changes. Post-commit drift is required.

## D1139 footnote preparation validation

Both footnote pseudo-elements now parse and cascade, and kin has stable source
records with line rebinding. Production extraction remains inactive, so this
slice does not claim generated calls, markers, reservation or placement.
The report's GCPM oracle-gap label and its allowance remain unchanged.

Six production cascade assertions (five RED on the original tree) and four
new unit laws pass: engine **1331/1331**, unit **859 laws × three targets**.
Three mutations are assertion-RED: misroute the call cascade, misroute the
marker cascade, and advance a source record's number twice. The restored tree
was emitted and passed full engine/unit again, then 29 other sequential gates.
Acceptance self and stored verification remain **24/24**; every result metric,
limit and raw text edit is identical to D1138. The independent production
reference requirements remain in [the plan](footnotes.md).

All **595/595** corpus/render/acceptance/book/small PDFs are byte-identical to
the saved pre-change driver, including seven bench books and 200 small docs.
No inputs, Chrome references, tolerances or allowances changed.

D1140 validation: self 24/24 and stored verification 24/24. The footnote report
uses the independent manual reference described above; exact pages/text,
MAE 0.00538246 and ink 0.258169 pass the tightened 0.0065/0.28 allowance.
All 595 inputs without footnotes remain byte-identical to the pre-change
driver; the two footnote reports are the only changed inputs out of 597.
No original Chrome corpus reference was regenerated.

D1141 production policy integration retains self24/24 and stored verify24/24;
the report's independent-reference scores and tightened allowances are
unchanged. The repeated pre-change sweep again retains 595 identical PDFs
without footnotes; only the two footnote reports differ out of 597 inputs.

## D1142 styled footnote areas

Self acceptance and stored verification remain **24/24**. The manual footnote
report result remains MAE **0.00538246**, ink **0.258169**, with exact text and
page count. Its tightened 0.0065 MAE / 0.28 ink allowances remain unchanged
because this slice does not improve that report further. The reference checks
fixed report geometry; it cannot check arbitrary area styling, max-height,
policy/continuation combinations or named-width reflow. Those remain explicit
engine/spec coverage or open work, as recorded in [the plan](footnotes.md).
The four-host heavy driver now exercises a styled capped area and queued
bodies. All 595 ordinary PDFs remain identical to the pre-change driver;
only the two footnote reports differ out of 597 inputs.


## D1143 inline/compact footer flow

Self acceptance and stored verification remain **24/24**. The fixed report
keeps MAE **0.00538246**, ink **0.258169**, exact text and one page. There is
no additional improvement to that block-only report, so its tightened
**0.0065 / 0.28** allowances remain unchanged. Its independent manual reference
cannot check inline/compact fitting, width-dependent source continuation,
strict policy with shared line costs, or deferred source destinations. Those
have separately derived engine rows and source-identity laws; Chrome's GCPM
fallback remains diagnostic. The heavy four-host driver now mixes all three
display modes with pictures, links and policies. No acceptance source, stored
Chrome reference, manual reference or tolerance changed in this slice.

The optimized final D1143 tree repeats all 49 sequential gates, engine
1399/1399 and 885 laws in three native test hosts. Stored verification and self
acceptance remain 24/24. All 595 ordinary PDFs match the pre-change driver;
only the two intended footnote reports change out of 597 inputs. The private
cursor-entry optimization changes no acceptance result or allowance.


## D1144 named physical page frames

Self acceptance and stored verification both remain **24/24**. The independent
fixed footnote report retains MAE **0.00538246**, ink **0.258169**, exact text and
one page. There is no further improvement to that input, so the tightened
**0.0065 / 0.28** allowances remain unchanged. No acceptance HTML, stored Chrome
corpus, independent manual reference or comparator allowance changed.

The fixed manual reference cannot validate named page selection, first/later
width reflow, queued continuation, percentage edges, RTL page boundaries or
legacy block-area canvas/opacity layering. D1144 covers these with independent
spec/font-derived engine geometry and typed laws. The heavy ordinary/tagged
four-host report now changes from 420px to 480px named pages, with a named area
style and limit. Chrome's GCPM fallback remains diagnostic; the oracle-gap label
stays explicit. Per-page footnote counter resets and the excluded call contexts
remain outside the bounded production plan.


The final D1144 tree passes all52 sequential gates, engine1425/1425 and899 laws
in each native test host. Self/stored acceptance remain24/24 and all595 ordinary
PDFs remain byte-identical to the initial driver. The final width controls also
cover percentage border-box dimensions, clamps, fixed-height visible overflow
and oversized-word progress; none is inferred from the fixed manual report.

## D1162: WebP image proofs

Three new documents cover VP8L natural sizing and object fitting, VP8 with
compressed filtered ALPH and backgrounds, and an offset animated first frame.
Their Chrome 156.0.8078.48 print records are appended; all previous 40 Chrome
records, authored contracts, thresholds and manual references remain identical.
The original Chrome155 pin is retained for that original corpus.

The decoder's 69-image oracle has no numerical tolerance: all 1,691,533 pixels,
including invisible RGB and every alpha value, match libwebp 1.6.0 exactly.
Lossy reconstruction explicitly selects `dwebp -nofancy`; default fancy chroma
interpolation is a separate policy. The full atlas has four byte-identical,
qpdf-valid PDFs and 56 unique pixel-exact RGB/mask planes.

The new sheets exposed a shared PDF background error: a pattern's default-page
matrix omitted the left margin applied to ordinary stream operations. New
WebP and PNG engine rows reproduce 24pt instead of 48pt. Passing the existing
page offset into pattern collection fixes both without host changes. The
lossy sheet then measures MAE 0.00987/ink 0.1446 under the original thresholds.

The animation sheet's remaining difference is independently observable in
Chrome's image XObjects: alpha is exact, but 578 straight RGB samples change
through premultiplication, with the largest errors at very low alpha; opaque
RGB is exact. Nome's planes match libwebp exactly. All 71 word origins agree
within 0.138pt horizontally and0.414pt vertically. This sheet alone has a 0.18
ink bound, retaining default 0.012 MAE and exact page/text checks. Its measured
MAE/ink is 0.00720/0.1737; the original misplaced background scores 0.2529 and
is rejected by that same bound. No earlier exception is broadened.
`data/d1162/chrome-alpha.json` and `acceptance-control.json` retain the plane,
geometry and negative-control evidence. Full results accompany the final
sequential `acceptance-check` and `acceptance --verify` records.


D1163 appends three original border-image parcel-frame documents to the prior
43 documents. SVG, original raster and gradient sources cover nine-slice fill,
widths/outsets, all four repeat modes and square border-image corners. Twelve
288-dpi RGB regions accompany whole-page/text checks. All prior references,
manifest contracts and thresholds remain unchanged. See
[border-images.md](border-images.md) and `data/d1163/` for measured bounds,
negative controls, native-resource checks and final validation. The gradient
space/round region retains Chrome's original observation and records a spec
oracle gap: an independent exact-rational clipped-gradient reference checks
whole tiles and equal end gaps where Chrome paints partial tiles.

## D1164: resolved padding in background areas

`background-percentage-padding` adds four fixed RGB regions and exact text/page
contracts. It covers asymmetric percentage edges, content-origin image
positioning, content clipping, percentage corner radii and a nested calc/RTL
control. Chrome156 prints the identical offline source and bundled font;
all 46 earlier reference records and limits remain unchanged. See
[resolved padding](resolved-padding.md) for arithmetic and final measurements.

## D1165: multiple leaders and per-line float widths

`leaders-dispatch` adds a dispatch index with two/three stretchable leaders,
left/right float bands and widening below a float within one paragraph.
Chrome's unsupported `leader()` result is retained; an independently authored
flex/explicit-line Chrome156 reference checks the intended positions and two
RGB regions. The self gate compares native production and independent flex
outputs too. All 47 earlier primary records and seven manual records remain
unchanged. See [leader layout](leaders.md) for the specification policy,
arithmetic, negative controls and final measurements.


## D1166: SVG masks

`svg-masks` adds twelve Chrome156 regions for alpha/luminance, independent
units, nested clip/opacity, gradients, CSS, use and text. A PNG/WebP supplement
checks original raster contents. Original Chrome invalid-reference behavior is
retained beside a spec-derived empty-mask reference; all earlier 48 primary
and seven manual records remain unchanged. See [SVG mask evidence](svg-masks.md).

## D1169: ordinary inline decorations

Three dispatch documents append ordinary badges/highlights, nested borders and
padding, a three-page slice/clone routing letter, and nested opacity groups.
They use the original authored inline elements and bundled font in Chrome156.
All 51 earlier primary records, contracts and thresholds and nine manual
references remain unchanged. See [inline box evidence](inline-boxes.md) for
original assertion failures, geometry, negative controls and final measurements.

## D1172: HTML clipping and ellipsis

The dispatch report adds native rounded card clips, clipped positioned bars,
and three single-line route labels. Its 28 printed words match Chrome156;
word-origin differences are within 0.112pt horizontally and 0.414pt vertically.
All 56 prior primary records, contracts and thresholds remain unchanged.
Four-host vector proofs additionally cover axis coercion, containing-block
exemptions, and both pages of rounded slice/clone containers. Original crop
and sample-prediction failures are retained, with no threshold increase.
See [overflow evidence](css-overflow.md).

## D1173: HTML transforms on a dispatch approval report

The corpus now has **58 passing documents**. All 57 prior contracts,
thresholds, primary reference records and measured result records remain
unchanged; the complete manual-reference file is unchanged too.

`report-transformed-dispatch` uses a translated routing panel, a rotated
approval stamp, a scaled content-box panel and a matrix-skewed vector mark.
Chrome 156.0.8078.48 supplies its appended reference; the existing corpus
retains its original browser pins. It passes the default raster limits with
one page, 28 exact words, MAE 0.00251 and ink difference 0.0816. The frozen
D1172 driver fails the same contract (MAE 0.01672, ink 0.5554, text 0.0545).
No acceptance allowance is added.

Thirty matrix/origin probes, containing-block geometry, clipping/opacity RGB
samples, transformed SVG/image/inline-block/table content and the explicit
monolithic-pagination policy have supplementary browser records in
`test/acceptance/transforminput/reference.json`. The four-host proof retains
native text/vector output, one original raster image in the object sheet,
unchanged logical tagged ownership and byte-identical inactive tagged output
against the frozen baseline. See `css-transforms.md` and `data/d1173/` for
original RED observations, arithmetic, gates, mutations and measurements.


## D1174: rounded outer and inset box shadows

The corpus now has **59 passing documents**. All 58 prior contracts,
thresholds and primary reference records remain unchanged, as does the entire
manual-reference file. `report-shadow-panels` adds an inspection report with
outer, inset, multiple and asymmetric rounded shadows and a Chrome156 primary
reference. It needs no allowance: one page, 28 exact words, MAE 0.00419153 and
ink difference 0.0789532. All four 288-dpi RGB regions pass their default bounds;
the frozen D1173 driver fails all four regions and the whole-page contract.

The supplementary `shadowinput` references retain 29 computed-style cases,
21 independent sharp cast/hole predictions, four blur-support predictions,
13 visual probes and slice/clone/zero-height controls. The shared Kin lowering
preserves sharp vector silhouettes and bounds each blurred SMask to 1024 samples
per axis. Gaussian source error and Chrome viewer/clipping error are measured
separately in [the shadow record](css-shadows.md) and `data/d1174/`.

## D1181: HTML clip paths

`clipped-production-cards` adds a production cut sheet with inset, circle,
ellipse, polygon, path and a local SVG clipPath reference. The primary reference
is printed by Chrome156 through the acceptance harness. Twenty-three supplementary
shape/reference-box probes compare independently derived page bounds to printed
Chrome pixels. Earlier contracts, reference records and thresholds are preserved.
Implementation and validation evidence is recorded in `css-html-clips.md` and
`data/d1181/`.


## D1182: HTML masks

`masked-production-cards` adds gradient, SVG and raster mask sources, CSS
luminance and layered additive masks. Its Chrome156 reference retains all 66
earlier contracts and reference rows. Forty-seven supplementary scenes record
940 independent color samples plus three large-page/transformed no-clip
probes, ink bounds, computed values and print-media
screen/print differences through the acceptance CDP harness. The native PDF
proof uses the spec expectations for browser-difference cases and checks
fractional-alpha arithmetic independently. Source hashes, cold-process Chrome
composite trials and failed primary-asset receipts are in `data/d1182/`; the
algorithms and limitations are in `css-html-masks.md`.

## D1183: native blend and isolation groups

`blended-production-cards` adds separable/non-separable HTML modes and shared
versus isolated backdrops. Its independent Chrome156 reference includes six
288-dpi RGB regions and retains all 67 earlier contracts and reference rows.
Fifty-one supplementary HTML/SVG scenes record 1,020 independent floating-point
spec colors against both screen and print through the acceptance CDP harness.
The proof checks native four-host output, all pixels, SVG image isolation, group
opacity, native text MCIDs, PDF/A-2 profiles and A1 refusal. Source-bound
observations, corrected fixture trials and final receipts are in `data/d1183/`;
algorithms and retained admission limits are in `css-blending.md`.

D1185 adds `sticky-print-register` as the seventieth document. Its original
Chrome print reference uses two explicit unscrolled nested scrollports: the
first top20 constraint moves a label; a later label already50px into its
scrollport stays there. Exact selectable text, one page, unchanged global
raster bounds and native PDF identity in all four hosts are required.
`stickyprint-chrome` additionally measures thirty-two actual printed geometric
scenes and four pagination probes; the oversized fixed-height fragmentation
difference is retained and parked in `css-sticky-print.md`.

D1186 adds `filter-color-register` as the seventy-first document. Its original
Chrome156 print reference checks HTML grayscale, native SVG sepia, SourceAlpha
shadow placement and selectable text. Ninety-eight independently calculated supplementary
sRGB scenes include ordered gradient clamps, nonlinear translucent composites,
PNG/JPEG source preservation, transparent alpha holes, HTML/SVG text, opacity
ordering, filter containing blocks and Gaussian shadow profiles. See
`css-filters.md` and the source-bound receipts in `data/d1186/`.

D1187 adds `invoice-static-controls` as the seventy-second document. It prints
input values, a selected option, multiline textarea text, checked checkbox/radio
marks, a button and basic progress/meter bars. The reference comes from actual
Chrome print through the existing acceptance CDP harness; earlier contracts,
references and global limits stay fixed. Supplemental static-state and caption
scenes, native four-host PDF proofs and PrintField tagging are described in
`static-form-controls.md` and the source-bound receipts in `data/d1187/`.

## D1420 re-measure (2026-12-01)

`bb acceptance --verify` against the committed Chrome 155 references at main
5c0ad139 was **71 of 72**: `report-audit` failed raster (page 5 ink 0.5008,
limit 0.2) and text (0.0446). Bisected to D1402 (606dac14; D1399's 123f7de7
still matched Chrome): its `box-decoration-break: slice` tables dropped the
block-start edges on every continuation, so a page after the first held one more
row than Chrome (rows start EQ-001/020/043/066/089 against Chrome's
001/020/042/064/086) and the last page lost two rows. css-tables-3 6.2 asks for
the room: "when the header rows are being repeated, user agents must leave room
and if needed render the table top border"; the same for a repeated footer and
the bottom border. D1420 keeps those edges beside a repeated header or footer.
After: **72 of 72**; `report-audit` max MAE 0.00684, ink 0.1684, text exact, so
its ink allowance tightens 0.2 -> 0.19 (the measured value plus the corpus's
usual 0.02 margin; the D1402 regression stays far outside it). The only other
changed score is `invoice-multipage` (MAE 0.01086 -> 0.01097, ink unchanged; its
repeated header now keeps the table's top edge on page 2 and 3). The live
Chrome on this machine is 158, not the pinned 155, so the comparison is against
the committed references; no reference was regenerated. No other allowance has
more than 0.03 of headroom over its measured score; none was loosened.

## D1456: Chrome 158 re-pin (2026-12-02)

The 72-document reference is now pinned to **Google Chrome 158.0.8127.107**
(`manifest.json` `chrome`). It had been recorded under 155.0.8059.85, with
fourteen records appended later under 156.0.8078.48 (their per-record
`source_chrome`/`capture_chrome` labels). A full `--regenerate` with Chrome 158
into a scratch file, compared record by record against the committed one:

- identical fingerprints, raster settings and document inventory;
- **all 72 records reproduce exactly**: every page count, page size, 4x4 ink
  grid (96 dpi), `pdftotext -layout` word sequence and 288-dpi RGB region;
  58 records are byte-equal, and the other 14 differ only by dropping the stale
  156 label (a full capture records one version, at the top level);
- no Chrome-side or environment change is visible at the reference's
  resolution (macOS 14.6, the bundled fonts only, the same CDP print
  settings: `preferCSSPageSize`, backgrounds, zero margins, scale 1,
  `--force-device-scale-factor=1 --disable-lcd-text --window-size=1280,960`,
  print media, UTC, en-US). Nothing in 156-158 (font hinting, form-control
  UA sheets, print defaults) reaches this corpus.

nome's comparison therefore does not move: the live differential against
Chrome 158 (`bb acceptance`), `--verify` against the new reference and the
`--verify` run against the old 155 reference give identical per-document
results (72 of 72; every MAE, ink, text score and word edit equal; the
largest are `statement-bank` MAE 0.01269 and `report-toc` ink 0.6598, as in
D1420). No allowance changes: nothing loosens, and since the scores did not
move there is no new headroom to take (every raster exception is still within
0.03 of its measured value, the corpus's measured-plus-0.02 convention).

The supplementary oracles are separate captures; D1456 left them at 155 under
their own pin `supplementary_chrome`, and D1458 re-pinned them (below).

### Procedure for the next Chrome bump

1. `kin/scripts/driver build-go`, then capture without touching the
   committed file: `kin/scripts/acceptance --regenerate --reference-out
   <scratch>/chrome-new.json --output <scratch>/live --drivers <dir>`.
   `--reference-out` records the installed version and skips the pin check;
   without it, `--regenerate` and the live run still refuse a version that
   differs from the pin.
2. `kin/scripts/acceptance --verify --output <scratch>/before --drivers <dir>`
   for the scores against the old reference.
3. Diff every record (`pages`, `rasters` width/height and ink grids through the
   harness's own `compare`, `words` by edit opcodes, `regions` through
   `compare_regions`); the D1456 script is `docs/research/data/d1456/refdiff.py` (its output for
   this bump is `refdiff.txt`; per-document scores and headroom, `scores.txt`).
   Classify each changed record: a Chrome-side change (cite the release
   note) or environment (fonts, OS). Stop and write it up if any is
   unexplained.
4. Only then: copy the capture over `test/acceptance/chrome-reference.json`,
   set `manifest.json` `chrome` to the new version, and run `bb acceptance`,
   `bb acceptance --verify` and `bb acceptance-check`. Compare per-document
   scores with step 2; tighten an exception with headroom, and loosen one
   only for an explained Chrome-side cause, listed for review.

### Procedure for supplementary references (D1458)

The supplementary references are the oracles that are not the 72-document
reference: `manual-reference.json` (nine entries, several not plain Chrome
output), the seven `svginput/*-reference.json` layouts,
`test/vectorpath/chrome-reference.json`. Their pin is `manifest.json`
`supplementary_chrome`; each gate and regenerator asserts it. To bump:

1. Set `supplementary_chrome` to the installed Chrome (the regenerators refuse
   any other version), after copying the current reference files to a scratch
   directory.
2. Recapture with each file's own regenerator, never by hand: `svginput-reference.py
   --record --fixture F` (six fixtures), `svgpattern-reference` (the
   `patterns-markers` layout and the `svg-patterns-diagram` manual entry),
   `vectorpath --regenerate`, `mathml-reference`, `mathml-formulas-reference`,
   `mathml-matrices-reference` (these need fontTools 4.55.3, e.g. in a scratch
   venv), and `manual-reference --regenerate` for the remaining plain entries.
   `manual-reference` keeps every hand-added field of an entry (`proof`,
   `normalizer_*`, `source_sha256`, the `renderer`/`source_chrome` label) and
   replaces only `expected` and the label; before D1458 it rewrote every entry
   from scratch and would have dropped them. The one-shot `moderncolor-`,
   `svgmask-` and `borderimage-reference` scripts assert their own capture
   version and are not re-run.
3. `python3 docs/research/data/d1458/refdiff.py <old-dir>` lists every
   differing leaf per file (labels separately). Classify each as a Chrome-side
   change (cite the release note) or environment/tooling; stop and write up
   anything unexplained.
4. Keep the replaced files, rerun `bb svginput`, `bb vectorpath`, `bb acceptance
   --verify` (its manual-reference check), `mathml*`/`svgpattern` checks.

## D1458: supplementary references re-pinned to Chrome 158 (2026-12-02)

`supplementary_chrome` is now **Google Chrome 158.0.8127.107**, the same
version as `chrome`. The key stays: the separately regenerated oracles keep
their own pin so the next bump can be reviewed per oracle. Results of the
capture against the 155 files (`docs/research/data/d1458/refdiff.txt`):

- `manual-reference.json`: all nine entries' `expected` (pages, words, 4x4 ink
  rasters, 288-dpi regions) reproduce exactly; only version labels change
  (`chrome` 155 -> 158; `renderer`/`source_chrome` of eight entries, which were
  155 "for Testing" or 156). Nothing else differs, `proof` fields included
  (the recorded `chrome_metrics` are equal). One tooling bug surfaced: the two
  math regenerators stored the raw sha256 of `acceptance-chrome.mjs` as
  `chrome_metric_observer_sha256`, while the `mathml` gate hashes the observer
  with its optional CSS-metrics branch stripped, so a regeneration made the
  gate fail ("stale Chrome math metric observer"). Both now call the shared
  `math_observer_sha256` (kin/scripts/acceptance), which the gate uses too;
  the regenerated value equals the committed one.
- `svginput/{inline-layout,consumer-layout,nested-images,gradients,compositing,
  text}-reference.json`: identical apart from the `chrome` label.
- `svginput/patterns-markers-reference.json`: identical apart from the label
  and two informational `proof.screen` MAEs (the Chrome-vs-oracle comparison
  of the normalized sheet, entries 2 and 3) moving by 1e-8 and 1.4e-7 on
  values near 0.006 and 0.0016: float-level rasterization noise of the Chrome
  158 build/Poppler pairing, far below any threshold, and not used by a gate.
- `test/vectorpath/chrome-reference.json`: identical apart from the `chrome` label (pages, words, 4x4 ink grid and the 288-dpi region all equal; `bb vectorpath --regenerate` scores 0.00067 MAE page, 0.00037 region, text exact).
- Sources (`manual/*.html`, the normalized math sheets) regenerated
  byte-identically.

No allowance was changed, loosened or tightened. No nome bug found.
