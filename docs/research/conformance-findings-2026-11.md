# Conformance findings, November 2026 (B18)

B18 grew the conformance suites without changing the engine. Every difference
it found is recorded as an expected failure (WPT, resvg), a known count
(`bb fragassert`) or a known rule (`bb conformsweep`). This note lists each
one, its likely cause and the ROADMAP batch that owns it: B16, B17, B19, B20,
B23, B24 or B25. "Likely" means the cause comes from reading the test and, where
noted, from a probe. It is not a confirmed diagnosis; the owning batch confirms
it with an engine row before fixing. Counts and suites are in
[docs/conformance.md](../conformance.md).

Measured on macOS with Poppler 26.08.0, veraPDF 1.30.4, and the four hosts at
the commit that adds this note, rebased on D1381.

## The suites in one table

| Suite | Gate | Cases | Pass | Expected failures | Other |
|---|---|---:|---:|---:|---|
| WPT static reftests | `bb wpt` | 110 | 70 | 38 | 2 font skips; css-gcpm suite skip |
| resvg test suite (MIT) | `bb resvg` | 67 | 45 | 22 | one tolerance for the suite |
| Fragment assertions (P8.1) | `bb fragassert` | 1,197 inputs | 1,130 with no break | 67 inputs with known counts | 3,680 pages, 144,228 placements |
| veraPDF over claims | `bb conformsweep` | 400 jobs | 333 compliant | 3 known rule failures | 64 correct refusals |

A wider WPT sample, run once with the Go driver only and not committed as a
gate, gives the rates behind the selection. It took up to 50 static
`rel=match` candidates per suite at the pinned commit, all `-print` tests
first. The matches were css-break 12/50, css-multicol 15/50, css-page 12/50,
css-text 33/50, css-writing-modes 17/50 and mathml 27/50 (4 rendered blank).
Print fragmentation (css-break, css-page) and multicol fall furthest behind.

## B16: wrong output in implemented features

1. **A block with a definite height taller than the page prints one page
   once it holds a line box.** `<div style="height:300vh">text</div>` makes
   one page. With `height:2475px` and a red background it also makes one
   page, but the same box when empty makes three (probe). css-break-3 4.4:
   the remaining block size continues on the next pages. The background past
   page one is lost, and so is everything that depends on those pages. WPT
   `css-page/fixedpos-003-print` (1 page against 3). **Fixed in D1385:**
   `bl-para-size` measured every paginated paragraph by the lines it took,
   and `bl-size-box` excluded boxes with lines from carrying a size; an
   author's `height` holding all its lines, or a `min-height`, now carries.
2. **The root element's margins are not applied.** `html{margin-left:100px}`
   draws text at x=0 while `html{padding-left:100px}` moves it (probe), and
   `html{margin-top:10in}` does not push the text to page two. WPT
   `css-break/root-margin-001-print`. CSS 2.1 8.3. The probe was found when a
   WPT mutant (an injected root margin) changed only one of ten mathml
   matches. **Fixed in D1385:** the page fragment is the root's and was
   never offset; it is now placed at the root's line-left offset and, on the
   first page, below its block-start margin, which the page's room leaves
   out (a margin the page cannot hold takes the page).
3. **A table row group overflows its table by the border spacing.** A
   `tbody`/`thead` is offset by `border-spacing` (or half the collapsed
   border) but keeps the table's full width. `bb fragassert` outside-parent
   finds this in 10 inputs, among them css2-visudet, css2-visuren,
   tall-table-row-between and WPT border-collapse-empty-cell. A row-group
   background would paint past the table's edge. **Fixed in D1385:** rows
   and row groups start after the edges and outer spacing and end before
   them.
4. **Placed boxes have no `PageOf`.** Table cells and their content, the
   items of a fragmented column flex container, and a broken table's anonymous
   boxes are placed in the page trees, yet `Projection.PageOf` answers -1
   for them: 6,054 boxes in 56 inputs (`bb fragassert` page-of). SPEC 2.2.1's
   convergence state does not cover them. As a result, page-dependent content
   that names such a box, such as `target-counter(..., page)` to a cell, may
   converge on a stale page. This is not yet shown in a document. **Fixed
   in D1385:** the measure pass's row came first and is in no page tree;
   `fr-box-state` now takes the earliest page any row is placed on.
5. **A stopped fragment with no continuation.** An anonymous block box
   stops with a break token and no later fragment of it is placed. It shows up
   once each in css-images-3 (page 7) and css-page-3 (page 3). Content after
   the break may be lost. Not yet reproduced in isolation. **Diagnosed in
   D1385, not a loss:** both are boxes that ended with a float deferred to
   the next page (a 455px `float:right` image; a floated `img` in a `dd`).
   Their at-end token is the signal their parent carries on with; the float
   is placed on the next page by an ancestor, and nothing resumes the box
   itself. Marking that token complete loses deferred floats (16 engine rows
   went red), so the two counts stay listed with this reason.
6. **PDF/A-1b: reals beyond the implementation limit.**
   report-clipped-dispatch under PDF/A-1b writes path coordinates of
   magnitude 1,572,101, probably from a clipped box, which breaks ISO
   19005-1 6.1.12 (limit 32767). The writer should clamp coordinates under
   PDF/A-1. **Fixed in D1385:** under PDF/A-1 `pw-real` writes a number
   past 32767 as the nearest integer, which the integer limit allows.
7. **PDF/A-2b and PDF/A-3u: `.notdef` drawn.** The driver's doc.html draws
   a character no bundled face has. The u/a levels refuse it for the missing
   Unicode mapping, but the b level writes the `.notdef` reference, which ISO
   19005-2/3 6.2.11.8 forbids at every level. The writer should refuse it, or
   avoid it. **Fixed in D1385:** PDF/A-2 and -3 refuse a drawn `.notdef` by
   name (`pdfa-notdef`) at every level; the 3u job wrote one too (its glyph
   had a Unicode mapping).
8. **Vertical and sideways text, smaller cases.** A `vertical-rl` table
   orders rows and cells in horizontal geometry (WPT
   table-progression-vrl-001). In a `sideways-lr` flex row the main axis runs
   top to bottom (sideways-lr-main-axis). A soft hyphen in vertical text
   draws a different hyphen than U+2010 (hyphens-vertical-001).
   `text-combine-upright` composes `letter-spacing` (it must ignore it,
   text-combine-upright-letter-spacing-001). Greek uppercase with
   `lang=el` differs from the precomposed reference
   (text-transform-tailoring-003).

## B17: SVG input that loses content

D1388 fixed findings 1-4 (the cause of 1 was the arc's 12-unit numeric
floor against a budget pulled back through a CTM scaling past 4/3, not an
overflow; `mm-values` and `percentage-values-1` are rounded rects and were
the same loss), and of 5 context paint, `transform-origin` and the
self-referencing clipPath; `rgba(0, 127, 0, 50%)` is resvg's outlier and
`stroke-dasharray="none"` is edge antialiasing (svg-mathml.md "B17").

1. **Arc-built shapes vanish in large SVGs.** `<circle>`, `<ellipse>` and
   `<rect rx ry>` draw nothing once the SVG is drawn at about 250 CSS px or
   more. resvg's 300 px renders lose them all; the same files at 100 and
   200 px draw them (probe). Inline `<svg width=300>` loses a `<circle r=40>`
   too. A `<path>` with `C` or `A` segments draws at any size, so the fault is
   in the basic-shape-to-path conversion at large sizes. All 6 circle tests,
   10 of 12 ellipse tests and the rounded-rect tests fail for this reason, and
   so do 34 of 38 pattern tests, whose shapes have `rx`. resvg
   `shapes/circle/simple-case`, `shapes/ellipse/simple-case`,
   `shapes/rect/rounded-rect` and `paint-servers/pattern/simple-case` are
   in the gate.
2. **Colour syntax in presentation attributes.** `hsl()`, `hsla()` and
   `rgba()` with a percentage alpha are not parsed in `fill` and
   `stop-color`, which leaves the shape in its fallback colour. resvg
   painting/fill hsl-*, rgba-*, and paint-servers/stop/hsla-color.
3. **Paint fallback.** `fill="url(#missing) green"` paints nothing instead of
   green.
4. **ROADMAP B17 items confirmed:** `paint-order` (painting/paint-order),
   `<switch>`/`systemLanguage`, and `<foreignObject>` HTML content (WPT
   mathml integration-point-1).
5. **Smaller gaps:** `context-fill`/`context-stroke` through `<use>`;
   `transform-origin` on SVG elements; `stroke-dasharray="none"` (also
   zero-sum or negative lists, which mean solid); `mm` and percentage lengths
   in geometry attributes; a self-referencing `clip-path` should disable
   rendering; radial `fr` larger than `r`; `spreadMethod="repeat"` drawn as
   pad.

## B19: SVG filter graphs

`filter="url(#f)"` with `feOffset`, `feFlood` or `feGaussianBlur` is not
applied (resvg filters/*; 2 of 9 feOffset and 0 of 9 feFlood cases match in
the sample). The CSS `filter` functions mostly match (15 of 37).

## B20: MathML beyond Core

Percentages in `mspace` attributes are resolved, but MathML Core rejects
them. Embellished-operator spacing (`mo` lspace/rspace on an embellished
`mfrac`/`msub`) differs, and so does `munderover` alignment with
`accent=false`. Padding, border and margin on `mrow` are not laid out, and
`position:absolute` inside math is not taken out of the math layout. These
are WPT mathml mspace-percentage-001, mo-lspace-rspace-2,
munderover-align-accent-false, padding-border-margin-001 and
absolutely-positioned-001.

## B23: paint leftovers

1. **Margin-box and page-box borders are not painted.** An `@page{border}`,
   and margin boxes with `content:""` and borders, draw nothing (probe image).
   Percentage `width`/`height` on margin boxes are not applied either. WPT
   margin-boxes/auto-margins-001-print and dimensions-001-print.
   **Fixed in B23:** an omitted longhand of `border: solid` is `initial` in a
   margin box too, and the page box has a border and padding (css-page-3 3),
   painted between the canvas and the contents. The margin-box widths and
   percentages are B25's.
2. **Vertical page backgrounds.** A `vertical-rl` root paginates
   horizontally first: body-background-vrl-print gives 3 pages against 2.
   **B23:** page backgrounds, layers and borders now paint in a vertical
   medium; the case itself needs the root's writing mode to become the page's
   (css-writing-modes-4 8), which B25 owns -- the page mode is the embedder's
   `Medium.Mode`.
3. **Column-rule paint order.** The rule is drawn over the column content
   when it should be drawn under it, just after the multicol's background
   (column-rule-002).
   **B23:** the rules are painted in the multicol's border phase, before its
   content, and column-rule-002 renders four squares at main; the case is
   rechecked by `bb wpt`.
4. **PDF/A and `image-rendering`.** Five acceptance documents are refused
   under PDF/A because an image asks for smooth interpolation. The refusal is
   correct, but the writer could drop the hint and avoid it. **Fixed in
   D1385:** the hint is dropped under PDF/A (the samples are unchanged), and
   the refusal, which also fired under PDF/UA alone, is gone.

## B24: CSS leftovers

`letter-spacing` and `word-spacing` percentages (css-text-4), and
`word-break: auto-phrase`, are not implemented.

Fixed in B24 (D1394): percentages are of the element's own font size, and
`auto-phrase` is `keep-all` with a Japanese phrase-boundary rule; the three
WPT cases (letter-spacing-percent-001, word-spacing-percent-001,
word-break-auto-phrase-001) pass.

## B25: print layout leftovers

1. **Margin-box widths:** an `@bottom-left` box with empty content is sized
   100 px where css-page-3 5.3.2 gives 200 (margin-boxes/content-001-print).
2. **Table fragmentation:** a one-cell table taller than the page prints 4
   pages where its block equivalent prints 2. The table's decorations and
   spacing are not consumed once (table-fragmentation-001a-print).
3. **Forced breaks in flex:** `break-before:page` on a column flex item is not
   honoured (single-line-column-flex-fragmentation-068a-print). Breaks on
   items of a nested multi-line row flex line are not propagated
   (multi-line-row-flex-fragmentation-082a-print).
4. **Absolutely positioned descendants of absolutely positioned boxes**
   overflowing the page make no pages. D1298 paginates only boxes of the
   initial containing block, so overflowing-block-print's reference prints
   one page.
5. **Multicol:** two `break-inside:avoid` boxes taller than a column print 3
   pages instead of fragmenting across columns
   (break-inside-avoid-multicol-001-print). `column-span:all` on tables, flex
   and grid boxes is ignored (multicol-span-all-005). Other gaps: a multicol's
   first baseline for flex baseline alignment (baseline-000), scroll
   containers that should be monolithic in columns (overflow-unsplittable-001)
   and min-content width with spanners (multicol-width-004). A nested
   multicol's fragment is also taller than its outer column
   (`bb fragassert`, column-balancing-paged-001-print, which still matches
   its reference).
6. **Writing modes:** body's `writing-mode` is not propagated to the
   principal writing mode (wm-propagation-body-041), and an orthogonal flow
   ignores the ICB's available size (available-size-006, 2 pages against 1).

Fixed in B25's first slice (D1399): the root's used writing mode and
direction (body's where the root has a `body` child) are the page's, so a
`vertical-rl` document paginates right to left (body-background-vrl-print
now prints 2 pages; its sliced gradient still differs); margin-box widths
(a box not generated takes no space; content-001-print passes) and
percentages (dimensions-001's remaining difference is in its reference);
`column-span: all` on a table (multicol-span-all-005 passes). root-margin-001
is re-triaged: the body's margin is kept at the top of page two; nome's UA
sheet has no 8px body margin. The rest are in ROADMAP's parking lot, "What
B25 slice 1 leaves".

Fixed in B25's second slice (D1402): a picture in a vertical line keeps its
physical sides and centres on the central baseline, and a `vertical-lr`
body's text is set vertically (wm-propagation-body-041 now differs only in
its orange square: nome writes a full colour channel as 255/256, and the
reference's square is a PNG one pixel larger under Poppler); an
inline-block's baseline in a `vertical-lr` line is measured from its over
side; a table's own border, padding and outer spacing are sliced across its
fragments (table-fragmentation-001a-print passes); a forced break on the
first-line items of a nested flex row reaches the outer row's lines
(multi-line-row-flex-fragmentation-082a-print passes); `break-inside: avoid`
is relaxed at the top of a whole fragmentainer, and not at the top of a
balancing column shorter than it (break-inside-avoid-multicol-001-print
passes). The rest are in
ROADMAP's parking lot, "What B25 slice 2 leaves".

## Not findings

The following stay in the known lists with their reasons, but they are not
engine faults:

- correct preflight refusals: missing `lang` or `<title>`, Figure without
  alt text, transparency under PDF/A-1, missing Unicode mapping at the u/a
  levels;
- `bb fragassert` counts for CSS-legitimate overflow: wide tables and `pre`
  content in auto-width containers, cells spanning rows, monolithic boxes
  taller than their column, and tables wider than the page clipped by the
  page box (D1298);
- the column-footnote document, whose unplaced marker makes the page trees
  unreadable.

Two WPT candidates were left out because their verdict depends on WPT's
default 5in by 3in page, not on the engine: css-page/media-queries-001-print
and css-multicol/auto-fill-auto-size-001-print (10 pixels, a rasterizer
edge). Injecting a 5in by 3in `@page` for every `-print` test was also
measured: it fixed one css-break case and broke six css-page cases, so the
transport stays as D1205 left it.
