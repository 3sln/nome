# Chrome differential on realistic documents (D1229)

Measured 2026-11-09 on macOS. nome is the Go driver built from HEAD 77b4b974
(D1227); Chrome is **Google Chrome 157.0.8103.39**, two minor versions past the
acceptance pin (155). Poppler is 26.08.0, the Darwin pin.

**Why.** D1220–D1225 each fixed an ordinary layout bug that every test had
missed: inline-block sizing, percentage images, images inside inline-blocks,
flex text, floats and viewport units. `test/acceptance` (72 documents) is a
regression gate. Its documents are deliberately conservative, and each one is
tuned until it passes. This corpus is the opposite. It is written the way
adopters write print HTML: framework CSS, `*{box-sizing:border-box}`, flex and
grid everywhere, pseudo-element decorations and `@page` rules. It is a report,
not a gate.

**Chrome is a reference to investigate, not an oracle.** Every difference
below was checked against the spec before it was classified. The cases where
nome is right or allowed, and Chrome is not, are recorded under (b) **keep
nome**, so that later fixes are not made "towards Chrome".

## Running it

```
bb chromediff                      # 73 documents, Go driver built from the working tree
bb chromediff --dir repro          # the 31 minimal repros below
bb chromediff --only invoice --driver PATH/driver-rust
bb chromediff --normalize          # neutralise the keep-nome factors (D1266)
bb chromediff --normalize line-height,extraction   # only some of them
```

The output (`.cache/chromediff/` by default) contains `report.md` and
`report.json`, plus both PDFs for each document. The harness exits 0 unless
the harness itself breaks.

- **Inputs.** Both engines get the same bytes and the same relative URLs.
  Chrome loads them from a loopback server; network access is blocked through
  the `acceptance-chrome.mjs` CDP pattern. Fonts are only the bundled
  `test/fonts` faces, through `test/chromediff/fonts.css`. That file maps every
  weight and style to one real file, so neither engine synthesizes bold or
  oblique. Lint rejects any other family, scripts and network URLs.
- **Comparison.**
  1. Page count and per-page MediaBox size.
  2. Geometry. Every word of both PDFs (`pdftotext -bbox`, page coordinates in
     points) is aligned by word sequence, and matched words compare their
     origins. Runs of consecutively displaced words that share one offset are
     reported with their text, page and position, so a moved column reads as
     one finding.
  3. Pixels. These use the pinned Poppler at 96 dpi grey: the mean absolute
     error of 4×4 ink cells per page, in fixed page coordinates, reusing the
     acceptance harness's raster code.
- **Ranking.** Render errors come first, then page-count or size mismatches,
  then geometry (≥5% of words displaced, or a run moved ≥6pt), then pixels.
- **Why word geometry instead of DOM rectangles.** CDP `getBoundingClientRect`
  under print emulation measures Chrome's continuous screen layout, not its
  paginated boxes. nome has no fragment-dump stage either. PDF word boxes are
  paginated on both sides and need no instrumentation. Text-free boxes are
  covered by the pixel score and by the repros.
- **Subdirectories.** The driver maps `--base` onto `--root`, so a
  subdirectory is its own root. `repro/` carries `fonts.css`, `fonts` and
  `assets` symlinks.

## Corpus

There are 73 documents (488 KB including assets; the assets are three tiny
SVGs and three small raster images):

- invoices (7);
- receipts and folios (3);
- statements (2);
- letters, including a DIN 5008 window letter and a GCPM running header (6);
- resumes (3);
- reports, including TOC/leaders, numbered headings, GCPM footnotes,
  endnotes, figures, callouts, two-column, a landscape named-page appendix,
  a cover page and KPI cards (11);
- tickets, labels and badges (5);
- certificates (2);
- newsletters, including multicol, email-table and float layouts (3);
- catalogue, menu and spec sheets (5);
- data tables: striped, rowspan/colspan, nested, wide, fixed, financial,
  long with repeated headers, vertical-align (8);
- forms (3);
- framework patterns: Bootstrap- and Tailwind-style utilities, navbar and
  cards, pricing, media objects, hero, flex-wrap, aspect-ratio, positioned
  badges (8);
- `@page` usage: margin boxes, left/right pages, break-avoid, string-set (4);
- text: nested lists, code blocks, inline formatting, justification and
  hyphens, definition lists (5).

### First run

All 73 rendered in both engines.

- **Page count.** 4 differ: catalog-grid-cards 3/1, newsletter-email-style
  2/1, report-cover-page 3/2 and report-landscape-appendix 1/2.
- **Geometry.** 56 documents are in the geometry tier. Most of these trace to
  a few causes: CD1, CD2 and CD3 alone touch about 30.
- **Pixels.** 13 documents are in the pixel tier, which means they agree
  closely: invoice-bootstrap, label-sheet, table-fixed-layout,
  fw-media-objects, receipts, report-endnotes, page-left-right and others.

## Triage

**Classes.** (a) nome bug; (b) Chrome deviates from the spec, or nome is
legitimately better or allowed: keep nome; (c) font, antialiasing or
extraction noise; (d) unsupported feature.

### (a) nome bugs, ranked by real-document impact

Each bug has a minimal repro in `test/chromediff/repro/`, confirmed against
Chrome with `bb chromediff --dir repro`. "Docs" lists the corpus documents
where the bug is visible.

1. **CD1. Flex items are sized at min-content, not max-content.**
   - *Repro:* `flex-item-max-content`.
   - *Behaviour:* with `flex-basis:auto` and `width:auto`, nome wraps an item
     ("Northwind / Labs") even when every item's max-content fits. The same
     happens to the fit-content cross size of `align-items:center` items in
     column flex. This is the single most common difference.
   - *Spec:* CSS Flexbox 1 §9.2 step 3 (E): a content-sized flex base size is
     the max-content size. §9.7 shrinks only when the line overflows. §9.4
     step 11 uses fit-content for non-stretched cross sizes.
   - *Docs:* invoice-flex-header, resume-two-column, resume-timeline,
     statement-utility, statement-bank, letter-window-envelope, spec-sheet,
     form-application, fw-flex-wrap-gap, fw-tailwind-utilities, ticket-event,
     certificate-completion and flex-min-height (about 14).
2. **CD2. `box-sizing:border-box` drops vertical padding from auto heights.**
   - *Repros:* `border-box-auto-height`, `border-box-pct-width`.
   - *Behaviour:* a block or table cell with `height:auto` is laid out as
     tall as its content, and its padding then overlaps the content or the
     next box. Every `*{box-sizing:border-box}` document is exposed: buttons
     whose text is struck through by their border, and table rows without
     their padding. It is not universal: Bootstrap card bodies inside flex
     items render correctly. A related symptom: under border-box, a
     percentage width inside a grid item resolves against the grid container,
     not the grid area. Resume skill bars run across the page.
   - *Spec:* CSS Box Sizing 3 §4.1: `box-sizing` changes only how a
     specified `width`/`height` is interpreted. CSS 2.1 §10.6.3: an auto
     height is the content height, and padding is added outside it.
   - *Docs:* invoice-flex-header, invoice-tailwind, fw-pricing,
     resume-two-column, label-shipping, ticket-event and others among the 20
     border-box documents.
3. **CD3. Percentage-sized descendants inflate min-content contributions.**
   - *Repros:* `pct-image-min-content`, `pct-block-min-content`.
   - *Behaviour:* an `img{width:100%}` in a `1fr` grid column or a
     `flex:1; min-width:0` item contributes its natural width. The same
     happens with a `div{width:82%}` progress fill or a `table{width:100%}`,
     which contribute a size resolved against something large. Grids and flex
     rows blow up: catalog-grid-cards goes from 1 page to 3, and fw-aspect-ratio
     shows one image the width of the page. Nested `width:100%` tables
     inflate auto-table columns the same way (table-nested,
     newsletter-email-style 2 pages vs 1).
   - *Spec:* CSS Sizing 3 §5.2.1c: a cyclic percentage is treated as `auto`
     for the min-content contribution. §5.2.2: compressible replaced
     elements, and `img` with a percentage width, contribute zero. CSS Grid 1
     §6.6 and Flexbox §4.5 use those contributions; `min-width:0` must zero
     the automatic minimum.
   - *Docs:* catalog-grid-cards, fw-aspect-ratio, fw-navbar-cards,
     report-kpi-flex, spec-sheet, newsletter-email-style, table-nested and
     form-application (inputs).
4. **CD4. `content:""` pseudo-elements generate no box.**
   - *Repros:* `clearfix`, `empty-pseudo-inline-block`.
   - *Behaviour:* the classic clearfix (`.cf::after{content:"";display:table;
     clear:both}`) does not contain its floats. The next row's floats stack
     beside the previous ones, and the container's background and border
     collapse. Decorative rules (`h2::before{content:"";display:inline-block;
     width:60px;border-top:…}`), checkmarks and timeline dots disappear.
   - *Spec:* CSS 2.1 §12.2 and CSS Generated Content 3 §1: only
     `none`/`normal` suppress the box. An empty string generates one.
   - *Docs:* invoice-float-layout, menu-restaurant, fw-pricing,
     resume-timeline and doc-definition-list.
5. **CD5. Grid track lists: `repeat(N, minmax(0,1fr))` collapses to one
   column, and an `auto` track is narrower than max-content.**
   - *Repro:* `grid-minmax-fr`.
   - *Behaviour:* every Tailwind `grid-cols-*` uses `minmax(0,1fr)`, and nome
     stacks those items in one column. `1fr auto` wraps the auto column's
     text.
   - *Spec:* CSS Grid 1 §7.2.3 (repeat), §7.2.4 (minmax), and §12.6
     (maximize tracks), which grows an auto track to its max-content growth
     limit before §12.7 expands the flexible tracks.
   - *Docs:* invoice-tailwind, fw-tailwind-utilities and invoice-grid-totals.
6. **CD6. Shrink-to-fit and auto-table widths omit the box's own padding and
   border.**
   - *Repros:* `inline-block-padding`, `table-auto-width`,
     `legend-select-width`.
   - *Behaviour:* `display:inline-block` buttons with padding wrap ("See what
     is / new"). A right-aligned inline-block with padding overlaps the text
     before it, because its painted box is wider than its advance. A
     shrink-to-fit table wraps its longest cell. A `legend` wraps.
   - *Spec:* CSS Sizing 3 §5.1: a box's intrinsic contribution includes its
     padding and border. CSS 2.1 §10.3.9 and §17.5.2.2: shrink-to-fit and
     automatic table layout. HTML §15.3.12: a legend's auto inline size is
     fit-content.
   - *Docs:* newsletter-email-style, receipt-hotel-folio, form-survey,
     form-application, fw-flex-wrap-gap and doc-code-blocks.
7. **CD7. Absolutely positioned `::before`/`::after` are laid out in flow.**
   - *Repro:* `abspos-pseudo`.
   - *Behaviour:* a "NEW" badge with `content:"NEW"` and
     `position:absolute; top; right` is drawn inline after the text.
     Ribbons, "Most popular" pills and list bullets drawn with abspos
     pseudo-elements land in the wrong place or vanish.
   - *Spec:* CSS 2.1 §12.1 and §9.3.1: generated boxes take `position` like
     any other box.
   - *Docs:* catalog-grid-cards, fw-pricing and resume-timeline.
8. **CD8. Absolutely positioned boxes do not solve auto sizes from two
   insets.**
   - *Repro:* `abspos-insets`.
   - *Behaviour:* `left:25mm; right:20mm; width:auto` should give the
     containing-block width minus both insets, but nome uses a shrink-to-fit
     width. The letter body overruns the page edge. `top:50%; bottom:0;
     height:auto` takes the content height instead of the remaining space.
     `bottom:2px` inside a stretched grid item resolves against the item's
     pre-stretch height.
   - *Spec:* CSS 2.1 §10.3.7 (rule 5) and §10.6.4 (rule 5); CSS Position 3
     §4.1.
   - *Docs:* letter-window-envelope, fw-positioned-badges and form-tax-boxes.
9. **CD9. `th` is not centred by default.**
   - *Repro:* `th-center`.
   - *Spec:* HTML §15.3.8 requires a UA rule that centres `th` whose parent's
     `text-align` is its initial value. It is prose rather than a CSS block,
     so `uasheet.py` never extracted it.
   - *Docs:* invoice-inline-block, doc-code-blocks and every table header
     without an explicit `text-align`.
10. **CD10. A list item whose text is followed by a nested list puts its
    marker on a line of its own.**
    - *Repro:* `list-nested-marker`.
    - *Behaviour:* `<li>Four weeks before<ol>…` draws "1." above the text.
    - *Spec:* CSS Lists 3 §3.1 and CSS 2.1 §12.5.1: an outside marker is
      placed against the first line box of the principal box, here the
      anonymous block that holds the text.
    - *Docs:* doc-lists-nested; any nested list.
11. **CD11. Flex containers ignore definite sizes from their parent and their
    own `min-height`.**
    - *Repros:* `flex-nested-definite`, `flex-min-height`.
    - *Behaviour:* a column flex item that was flexed (`flex:1`) or
      stretched does not lay out its own children against that size, so
      `justify-content:center` and an inner `flex:1` do nothing. Badges are
      not centred and pricing buttons are not bottom-aligned.
      `min-height:120px` or `100vh` on a flex container is ignored; the hero
      poster is half height.
    - *Spec:* CSS Flexbox 1 §9.8: the flexed main size and stretched cross
      size are definite. §9.2 step 4 and §9.3 clamp the container's main
      size by its min/max.
    - *Docs:* badge-conference, fw-pricing, fw-hero-centered and
      certificate-completion.
12. **CD12. `column-span:all` is ignored.**
    - *Repro:* `column-span`.
    - *Behaviour:* the spanner stays inside one column and following content
      overlaps it.
    - *Spec:* CSS Multi-column 1 §6.1.
    - *Docs:* newsletter-columns and report-two-column.
13. **CD13. The `page` property does not select named pages.**
    - *Repro:* `named-page`.
    - *Behaviour:* there is no forced break and no `@page wide` size or
      margins. A `margin:0` cover page keeps the default margins, and a
      landscape appendix stays portrait.
    - *Spec:* CSS Paged Media 3 §8.1: a page-name mismatch at a class A break
      point forces a page break, and the first page takes the root's start
      value. Chrome supports this; nome has a `namedpage` gate, so this may
      be a narrower path than the gate covers.
    - *Docs:* report-cover-page and report-landscape-appendix.
14. **CD14. A `textarea` does not reserve its height in flow.**
    - *Repro:* `textarea-height`.
    - *Behaviour:* content after it is drawn underneath it or hidden.
    - *Spec:* HTML §15.5.16: a textarea is an inline-block replaced-like
      widget with the given height.
    - *Docs:* form-survey.
15. **CD15. `::first-line` and `::first-letter` are not applied.**
    - *Repros:* `first-line`, `first-letter-float`.
    - *Behaviour:* there are no small-caps first lines and no drop caps.
    - *Spec:* CSS Pseudo-Elements 4 §2.1 and §2.2.
    - *Docs:* doc-justify-hyphens and newsletter-columns.
16. **CD16. Inline-block vertical margins do not enter the line box.**
    - *Repro:* `inline-block-margin`.
    - *Spec:* CSS 2.1 §10.8.1: an inline-block's margin box is used for the
      line box height.
    - *Docs:* report-callouts.
17. **CD17. An inline-block with `margin:… auto` loses its text.**
    - *Repro:* `inline-block-auto-margin`.
    - *Behaviour:* only the border is painted.
    - *Spec:* CSS 2.1 §10.3.9: auto margins on inline-blocks are 0.
    - *Docs:* certificate-completion (the recipient's name is missing).
18. **CD18. Cross-axis auto margins on flex items do not centre.**
    - *Repro:* `flex-auto-margin-cross`.
    - *Spec:* CSS Flexbox 1 §8.1 and §9.6.
    - *Docs:* certificate-completion.
19. **CD19. `<br>` inside a flex container's anonymous text item is
    ignored.**
    - *Repro:* `flex-br`.
    - *Behaviour:* "SEAL<br>2026" renders as one line.
    - *Spec:* CSS Flexbox 1 §4: contiguous text and inline content become one
      anonymous item, and the forced break applies inside it.
    - *Docs:* certificate-completion.
20. **CD20. A grid's `min-height` does not stretch its auto rows.**
    - *Repro:* `grid-min-height`.
    - *Spec:* CSS Grid 1 §12.8 (stretch auto tracks), with `align-content:
      normal` behaving as stretch.
    - *Docs:* resume-two-column (the sidebar stops short).
21. **CD21. `@page { background }` is not painted.**
    - *Repro:* `page-background`.
    - *Spec:* CSS Paged Media 3 §3.1: the page background's painting area is
      the bleed area, the whole page box including its margins.
    - *Docs:* menu-restaurant.
22. **CD22. `overflow:auto|hidden` clips at the content box, not the padding
    box.**
    - *Repro:* `pre-overflow-clip`.
    - *Spec:* CSS Overflow 3 §3: the overflow clip edge is the padding edge
      (`overflow-clip-margin` 0, `padding-box`).
    - *Docs:* doc-code-blocks.
23. **CD23. A `select` is narrower than its widest option.**
    - *Repro:* `legend-select-width`.
    - *Behaviour:* "Practice websit" is cut off.
    - *Spec:* HTML §15.5.15: a drop-down select's intrinsic width fits its
      widest option.
    - *Docs:* form-survey.

**Not yet reduced.** Some smaller residues may be consequences of the bugs
above; re-run after the fixes:

- ticket-boarding-pass: a flex row spanning grid columns 1–3 overflows into
  column 4.
- certificate-award: a negative `outline-offset` band sits at a different
  inset.
- report-cover-page: the cover's SVG logo has no blue square.
- catalog-price-list: flex dot leaders overflow their grid column. Probably
  CD1/CD3.

### (b) Keep nome: Chrome deviates, or both are allowed

Do **not** change nome towards Chrome for these.

- **GCPM running elements** (letter-running-header). Chrome 157 does not
  implement `position: running()` or `element()`, so it prints the header
  inline at the top of page 1. nome moves it to the margin box and honours
  `@page:first{…:none}`. See CSS GCPM 3 §2.2.
- **`string-set`/`string()`** (page-string-set). Chrome has no running
  strings; nome prints the chapter in `@top-center`. See CSS GCPM 3 §2.1.
- **`leader()` and `target-counter()`** (report-toc-leaders). Chrome prints
  bare TOC entries; nome prints dotted leaders and page numbers. See CSS
  GCPM 3 §5 and CSS Generated Content 3 §3. This matches acceptance gap X.
- **`float: footnote`** (report-footnotes). Chrome renders footnotes inline;
  nome moves them to the footnote area. See CSS GCPM 3 §3. This matches
  acceptance gap G.
- **Wide content is not scaled** (table-wide). When content overflows the
  page width, Chrome's print path scales the *whole page* down to fit; the
  geometry differs by up to 388pt. No CSS spec does this. CSS Overflow 3
  makes overflow visible, and the page clips it. nome keeps 100% scale, which
  is what an author who set `@page { size }` asked for.
- **Sub-pixel borders are not snapped** (thin-borders,
  invoice-multipage-thead). Chrome rounds `0.5px` up to one CSS px, because
  its print device pixel is 1 CSS px. CSS Values 4 snaps border widths to
  *device* pixels, and a PDF has no such grid: a 0.5px hairline is 0.375pt,
  which printers render. Rows are about 0.5px shorter per bordered row in
  nome, so pagination can differ by a row.
- **`line-height: normal` excludes the font's line gap** (`line-height-normal`
  repro; table-striped, statement-bank, table-financial and
  table-long-repeat). At 12px in Liberation Sans, nome's normal line is
  A+D = 13.41px. Chrome's is 14px: it rounds ascent, descent and line gap to
  whole pixels, 11+3+0. CSS Inline 3 §5.3 says the line gap "may" be
  incorporated, so both are conformant. Chrome's integer rounding is an
  engine detail. The effect is about 0.6px per line, which shifts page
  breaks in long tables by about one row per page. This is a policy
  question, not a bug: if matching browser pagination becomes a goal, the
  spec allows adding the line gap, but per-pixel rounding should not be
  copied. D1130's engine rows pin the current choice.
- **Orphans and widows hold in a balanced column set** (`column-span` repro,
  D1259). A three-line paragraph under the initial `orphans: 2; widows: 2`
  cannot be split between two columns, so nome keeps it whole in a taller
  first column. Chrome splits it 2+1. css-break-3 3.3 makes both rules
  apply to column breaks, and 4.4 relaxes them only when no break satisfies
  them; a taller column does. Every displaced word left in the repro is this.
- **Synthesized small capitals are 3/4 of the size** (`first-line` repro,
  doc-justify-hyphens, D1263). Neither bundled face has `smcp`, so both
  engines synthesize small capitals from scaled capitals: nome at 3/4 of the
  font size (`sh-synthesis-size`), Chrome smaller. css-fonts-4 leaves the
  simulation to the UA, so both are conformant; nome's wider small-caps line
  breaks one word earlier, which displaces every word after it. With
  `font-size` and `letter-spacing` instead of small caps the repro's first
  line is Chrome's to the point.

### (c) Noise

- Bullet markers extract as words in nome PDFs and not in Chrome's. This is
  acceptance's T allowance.
- `letter-spacing` text extracts letter by letter from Chrome.
- Text order differs at margin boxes and figure captions. The difflib
  alignment then pairs words across lines, as in the page-margin-boxes
  "Confidential" run: the word origins are identical within 0.4pt.
- Subpixel serif justification sometimes moves one word across a line break
  (letter-block, "fixed").
- QR conic-gradient tiles in ticket-event differ.

### (d) Unsupported

None was isolated. `text-overflow: ellipsis` (fw-tailwind-utilities) could
not be judged, because CD5 changes that column's width. Re-check it once CD5
is fixed.

### Class counts

| Class | Count |
| --- | --- |
| (a) nome bugs | 23 |
| (b) keep nome | 7 |
| (c) noise | 5 |
| (d) unsupported | 0 |

Four residues remain unreduced.

## After CD1-CD5 (D1231-D1236)

Re-run on 2026-11-10 with the same corpus, Chrome 157.0.8103.39 and Poppler
26.08.0, using the Go driver built from D1236. "Before" is the D1229 run
above.

| | render error | page count/size | geometry | pixels |
| --- | --- | --- | --- | --- |
| corpus, before | 0 | 4 | 56 | 13 |
| corpus, after | 0 | 4 | 50 | 19 |
| repros, before | 0 | 2 | 25 | 4 |
| repros, after | 0 | 1 | 18 | 12 |

**Per document.** A document counts as better or worse when its displaced
fraction moves by more than 2 points, or its largest shift by more than 2pt,
or its page count starts or stops matching.

- **Corpus:** 25 better, 46 the same, 2 worse.
- **Repros:** 11 better, 20 the same, none worse.

Documents that now match Chrome, with 0 displaced words:

- fw-flex-wrap-gap, invoice-float-layout and label-shipping;
- page-margin-boxes and report-kpi-flex;
- resume-timeline and resume-two-column;
- statement-bank and statement-utility;
- fw-tailwind-utilities (61% displaced before).

Other large improvements:

- invoice-tailwind: 98% -> 1% displaced.
- doc-code-blocks: 19% -> 2%.
- table-nested: 89% -> 36%.
- spec-sheet: 91% -> 42%.
- newsletter-email-style: 2 pages -> 1, as in Chrome.
- catalog-grid-cards: 3 pages -> 2.

**The two "worse" documents are explained, not regressions:**

- **fw-navbar-cards** (0% -> 16% displaced, at most 1.8pt). Before, the card
  list's words did not match at all: the card was blown up by the CD3
  picture. They match now, and the only difference is the `line-height:
  normal` line gap, which is on the keep-nome list.
- **fw-aspect-ratio** (2/2 pages -> 1/2). The pictures now match Chrome.
  Two later bugs are left:
  - The 16:9 box is `position:relative; padding-top:56.25%`, empty apart
    from an absolutely positioned child. nome lets margins collapse through
    it and takes no flow height for it (probe: `<div
    style="padding-top:50%"></div>` puts the next block at y=0). The square
    that follows therefore overlaps it. This is new and recorded as **CD24**.
  - The abspos label is CD8.

The page count matched before only because the oversized pictures pushed the
square onto page 2.

**Found by the re-run and fixed: D1236.** fw-positioned-badges' rooms
(`position:absolute; width:40%`) moved 38 -> 114pt after D1232. The
positioning ladder never resolved an absolutely positioned box's
percentage width. It shrank the box to fit instead. A content-box box had
always been shrunk this way. A border-box box escaped only while D1232's
walk froze it as a length. The document is now 32.6pt, better than before.

**The four residues listed above** (ticket-boarding-pass, certificate-award,
report-cover-page and catalog-price-list) are unchanged. ticket-boarding-pass
moved from 85% to 55% displaced, but its column-4 overflow remains.

**Not done, recorded as CD25.** A percentage picture inside a shrink-to-fit
inline-block or an auto table cell still draws at its natural width. The box
itself shrinks correctly. D967's re-shrink loop keeps that subtree
unsettled.

### Inventory

**Method.** The Go driver rendered the 1090-input inventory, using D1204's
listing and `kin/scripts/overflow-inventory`'s inputs and roots. Base was
a353120b, the tip before D1231; the comparison was against D1236. Each
changed input was then rendered with a driver built at every landed commit,
to attribute the change. Four-host agreement on every after-tree is covered
by `driver`, `identity` and `check` on each commit.

**Result.** 989 inputs are byte-identical and 101 changed. No input errored.
Attribution: 66 to D1231, 2 to D1232, none to D1233 or D1234, 42 to D1235,
and none to D1236. Nine inputs changed in both D1231 and D1235. Data is in
`data/d1236/inventory-*.json`.

**D1231 (CD1)** changed 46 small documents, 11 acceptance invoices,
statements and reports, 6 books, filter-effects-1, css-transforms-1 and
selectors/content.

- Most of these widen a shrink-to-fit or auto-table width by the fraction
  the breaker counts. Word origins move by at most 0.023pt (invoice-single
  0.012pt, report-quarterly 0.023pt, book/6 0.012pt).
- Some documents lose a wrong wrap. In small/0 and small/2, the
  right-aligned "Date: 2026-09-24" header no longer breaks after "Date:",
  so everything below rises one line (48.5pt). That is CD1 itself.

**D1232 (CD2)** changed two documents.

- acceptance tag-control (`*{box-sizing:border-box}`): the `.route` box gets
  its 12px vertical padding back, and what follows moves down by 15pt.
- css-flexbox-1.

**D1235 (CD4)** changed 42 inputs. Most are the W3C specifications, whose
sheets style `::before`/`::after`, plus acceptance report-toc, all 7 books and
driver report/root-break. The pseudo-element's own font, colour and
background now apply. css-lists-3's `<li>` brackets, for example, are now
set in the element-name style and extract as one word instead of three.
The text is otherwise unchanged. In report-toc, the ::after leader and page
number take the link colour and underline. The manifest records that
(bound 0.67).

## After CD6-CD10 (D1237-D1243)

Re-run on 2026-11-10 with the same corpus, Chrome 157.0.8103.39 and Poppler
26.08.0. "Before" is the Go driver built at 047e09e8 (the state described in
the previous section, re-measured: identical counts); "after" is 543aa3c2.

| | render error | page count/size | geometry | pixels |
| --- | --- | --- | --- | --- |
| corpus, before | 0 | 4 | 50 | 19 |
| corpus, after | 0 | 4 | 48 | 21 |
| repros, before | 0 | 1 | 18 | 12 |
| repros, after | 0 | 1 | 14 | 16 |

Same better/worse rule as above. **Corpus: 8 better, 65 the same, none
worse. Repros: 5 better, 26 the same, none worse** (data/d1243/chromediff-compare.txt).

- invoice-inline-block (CD9's `th`): 124.4pt -> 0.0pt; table-vertical-align
  65.6 -> 11.5pt; receipt-hotel-folio 36.9 -> 1.7pt.
- letter-window-envelope (CD8, the `left`/`right` letter body): 59% -> 19%
  displaced, 433.5 -> 6.0pt. fw-positioned-badges 32.6 -> 24.4pt.
- fw-aspect-ratio (CD8's abspos label): 315.1 -> 1.6pt; CD24 remains.
- doc-lists-nested (CD10): 98% -> 26% displaced; what is left is the
  `<li><p>` case below and the `line-height: normal` gap (keep nome).
- doc-code-blocks 81.9 -> 49.6pt.
- Repros: th-center, abspos-insets, inline-block-padding and abspos-pseudo
  now have no displaced word; list-nested-marker 100% -> 17%, max shift 0
  (the rest is the bullet glyph: Chrome's `◦` comes from a different face).
  legend-select-width: the fieldset's groove border is drawn now (D1239), as
  in Chrome; its ink MAE moved 0.0055 -> 0.0064 because the select is still
  narrower than Chrome's (CD23) and the groove's shades differ.

What each decision did:

- **D1237 (CD9)** HTML 15.3.8's prose `th` rule, in nome's sheet with its
  computed-value condition in `su-value`.
- **D1238 (CD6)** a shrink-to-fit width runs `min-width`/`max-width` (CSS
  2.1 10.4) before the line uses it.
- **D1239 (CD6, legend)** the deprecated system colours (CSS Color 4 6.3) are
  valid, so HTML's `fieldset{border:groove 2px ThreeDFace}` applies and a
  legend sits inside the border. The note's legend diagnosis ("its own
  padding") was wrong: the legend's padding was right and the fieldset had
  no border.
- **D1240 (CD8)** abspos widths are solved before line breaking, and an auto
  height between `top` and `bottom` before layout draws the box.
- **D1241 (CD7)** style sharing re-indexes a grown style arena, so a
  ::before/::after wrapper after a row-less `span` keeps its own style
  (a D1235 follow-up found while fixing CD7).
- **D1242 (CD7)** an absolutely positioned or floated ::before/::after is
  blockified (CSS 2.1 9.7).
- **D1243 (CD10)** an outside marker hangs beside the first line when a
  block follows the item's text.

None of these moves nome towards Chrome against the keep-nome list: each is
the spec's rule and Chrome happens to agree.

**Found, not done.** (1) A list item that STARTS with a block (`<li><p>`)
still draws its outside marker on a line of its own; Chrome places it on the
`p`'s first line (CSS Lists 3 3.5). (2) HTML 15.3.8's `td`/`th`
`align=left|right|center|justify` prose hints are not implemented. CD24 and
CD25 do not share a root cause with CD6-CD10 and are open.

### Inventory after CD6-CD10

**Method.** All four hosts rendered the 1090-input inventory (D1204's listing,
`kin/scripts/overflow-inventory`'s inputs and roots) at 047e09e8 and at
543aa3c2. At 047e09e8 all four agree byte for byte on all 1090 inputs, and
Go's hashes equal d1236's recorded after-hashes, so the D1231-D1236 Go-only
inventory holds in every host. Each changed input was then rendered with a Go
driver built at every landed commit to attribute it.

**Result.** At 543aa3c2 all four hosts agree on all 1090. 1051 are
byte-identical to 047e09e8 and 39 changed, none errored. All 39 are W3C
specifications (and driver render/tagged.html); no acceptance document, small
document, book or SVG invoice changed. Attribution: D1243 39, D1237 34, D1241
3, D1242 2, D1240 1; D1238 and D1239 none.

- **D1243**: the specifications' tables of contents are nested lists whose
  items start with a link and hold a nested `ol`; each item's bullet or
  number now hangs beside its text instead of taking a line above it.
  css2-box goes 15 -> 14 pages, css-flexbox-1 124 -> 121, css2-tables 24 -> 23.
- **D1237**: the specifications' `th` cells are centred.
- **D1241/D1242**: css-flexbox-1, woff2 and css-text-3 style their
  pseudo-elements after `span`s or position/float them.
- **D1240**: css-text-3 has an absolutely positioned box with both insets.

Data: data/d1243/inventory-four-host.json.gz, inventory-summary.json.

## After CD13, CD21, CD22, CD18 and CD11 (D1244-D1249)

Re-run on 2026-11-11 with the same corpus, Chrome 157.0.8103.39 and Poppler
26.08.0. "Before" is the Go driver built at 52d870a7 (the state described in
the previous section, re-measured: identical counts); "after" is 96574282.
Each decision was also measured against the one before it
(docs/research/data/d1244 ... d1249, chromediff-compare.txt).

| | render error | page count/size | geometry | pixels |
| --- | --- | --- | --- | --- |
| corpus, before | 0 | 4 | 48 | 21 |
| corpus, after | 0 | 2 | 50 | 21 |
| repros, before | 0 | 1 | 14 | 16 |
| repros, after | 0 | 0 | 12 | 19 |

**Corpus: 5 better, 68 the same, none worse. Repros: 5 better, 26 the same,
none worse** (data/d1249/chromediff-overall.txt). The geometry tier grows by
two because report-cover-page and report-landscape-appendix left the
page-count tier: their page counts now match Chrome's, and what remains of
them is geometry.

- report-cover-page (CD13 with D1245): 3 -> 2 pages, 999 -> 166.3pt, ink
  MAE 0.289 -> 0.039. The `margin:0` cover is its own page; the rest is the
  A4 body's `line-height` and the cover's absolutely positioned block.
- report-landscape-appendix (CD13): 1 -> 2 pages, as Chrome; 999 -> 21.3pt.
- menu-restaurant (CD21): the tan stock is painted, ink MAE 0.032 -> 0.010.
- certificate-completion (CD18): 64% -> 26% displaced, 76.3 -> 1.8pt.
- fw-hero-centered (CD11's min-height half): ink MAE 0.280 -> 0.027, max
  shift 234.9 -> 121.6pt (the `100vh` poster is full height again; the rest
  is CD11's nested-definite half).
- Repros: named-page 74% -> 0%, flex-auto-margin-cross 100% -> 0%,
  flex-min-height 100% -> 0%, page-background ink MAE 0.087 -> 0.007,
  pre-overflow-clip 0.0024 -> 0.0020 (the `0` that overflows into the
  padding is drawn, as in Chrome).

What each decision did:

- **D1244 (CD13)** a declared `page` takes the named-page path, which only
  footnote documents used to enter; a white-space-only anonymous block takes
  no part in it.
- **D1245** a forced `break-after` and the next sibling's `break-before`
  with only white space between them are one break (css-break-3 4.1/4.3);
  report-cover-page's third page came from that, not from CD13.
- **D1246 (CD21)** each page context's `background-color` is painted over
  the whole page box, under D1210's canvas (css-page-3 3.1). Colour only.
- **D1247 (CD22)** a clipped single line is cut at the padding edge; only an
  ellipsis cuts it at its own edge, and a form control's value keeps its
  content-area cut.
- **D1248 (CD18)** auto cross-axis margins take the free space and keep a
  column item from stretching.
- **D1249 (CD11, half)** an auto-height flex container is clamped by its own
  min/max height (the column's main size, the single row line's cross size).

Every one of these is the spec's rule, cited in its D row, and Chrome
happens to agree; none touches the keep-nome list (GCPM, no shrink-to-fit,
unsnapped hairlines, `line-height: normal`).

**Found, not done.** (1) CD11's other half: a flexed or stretched item laid
out again against its definite size (9.8): badge-conference, fw-pricing,
repro flex-nested-definite. (2) CD28: a `select` inside an inline-block sets
its value on the container's strut (2.55px high), hidden until D1247 by the
content-box cut. (3) CD29: page background images and vertical writing modes.

### Inventory after CD13-CD22 (D1244-D1249)

**Method.** All four hosts rendered the 1090-input inventory (D1204's listing,
`kin/scripts/overflow-inventory`'s inputs and roots) at 96574282. "Before" is
d1243's recorded after-hashes: 52d870a7 has 543aa3c2's kin and gen, and all
four hosts agreed there; a Go driver built at 52d870a7 reproduced the before
hash of every changed input. Each changed input was then rendered with a Go
driver built at every decision to attribute it.

**Result.** At 96574282 all four hosts agree on all 1090. 1069 are
byte-identical to 52d870a7 and 21 changed, none errored. Attribution: D1247
20, D1244 1; D1245, D1246, D1248 and D1249 changed no inventory input.

- **D1247** (20): W3C specifications (css-values-4, css-text-3,
  css-transforms-1, css-masking-1, css-lists-3, selectors-4 and others),
  acceptance probes (overflowinput, htmlclipinput, outlineinput,
  forminput/case-26) and driver render/doc.html. Each has a one-line block
  with `overflow: auto|hidden|scroll` (the spec sheets' `pre`/`.overlarge`
  rules); its text that runs into the padding is no longer cut at the
  content edge. Intended: css-overflow-3 3 and 5.1.
- **D1244** (1): driver render/footnote-report.html. Its last element is a
  `page: wide` div followed by a newline; the footnote-only sixth page was
  an unnamed 420px page because the newline's anonymous block carried the
  root's empty name; it is now the `wide` 480px page the content before it
  is on. Intended: css-page-3 8.1 (the blank block is no box).

Data: data/d1249/inventory-four-host.json.gz, inventory-summary.json.

## After CD27, CD19, CD16, CD17, CD26 and CD11 (D1250-D1255)

Re-run on 2026-11-11 with the same corpus, Chrome 157.0.8103.39 and Poppler
26.08.0. "Before" is the Go driver built at e86c7dd8 (D1249's runtime,
re-measured: identical counts); "after" is the D1255 tree.

| | render error | page count/size | geometry | pixels |
| --- | --- | --- | --- | --- |
| corpus, before | 0 | 2 | 50 | 21 |
| corpus, after | 0 | 2 | 48 | 23 |
| repros, before | 0 | 0 | 12 | 19 |
| repros, after | 0 | 0 | 8 | 23 |

**Corpus: 9 better, 64 the same, none worse. Repros: 6 better, 25 the same,
none worse** (data/d1250-d1255/chromediff-compare.txt).

- badge-conference (CD11): 46% -> 0% displaced, 83.4 -> 0.0pt; the centred
  name in its flexed column.
- report-callouts (CD16): 96% -> 0%; the badge's margins make its line.
- form-survey (CD16, CD14's textarea): 48.6 -> 7.9pt.
- certificate-completion (CD17, CD19): the recipient's name is drawn and the
  seal breaks at its `<br>`; 26% -> 24%.
- fw-pricing (CD11): 65% -> 63%; what is left is horizontal (its columns).
- fw-positioned-badges, ticket-event, invoice-bootstrap, invoice-inline-block:
  smaller residues (inline-blocks in anonymous blocks).
- Repros: flex-br, inline-block-auto-margin, inline-block-margin and
  textarea-height 100/67/82/64% -> 0%; flex-nested-definite 89% -> 12%,
  94.4 -> 0.0pt; legend-select-width ink MAE 0.0064 -> 0.0038 (its select
  is an inline-block in an anonymous block).

What each decision did:

- **D1250 (CD27)** HTML 15.3.8's prose `align` hints on table groups, rows
  and cells, transcribed beside the extracted hints.
- **D1251 (CD19)** a `<br>`/`<wbr>` stays in a flex or grid container's child
  text run.
- **D1252 (CD16, CD14)** the text pass walks in post-order where an atomic
  inline sits inside a box numbered after it (an anonymous block), so its
  margin box reaches the line; an absolutely positioned box takes no room on
  its line.
- **D1253 (CD17)** an in-flow atomic inline's `auto` margins are 0.
- **D1254 (CD26)** an outside marker opens a leading block's first line.
- **D1255 (CD11)** a flexed or stretched item that is a flex container is laid
  out again at its definite size.

Every one is the spec's rule, cited in its D row, and Chrome happens to agree;
none touches the keep-nome list (GCPM, no shrink-to-fit, unsnapped hairlines,
`line-height: normal`).

**Found, not done.** The legacy "align descendants" half of HTML's `align`
attributes (also `div[align]`); a nested list item's outer marker
(doc-lists-nested, `<li><ul><li>`), which still takes a line of its own;
a windowed (paginated, wrapping) flex row does not lay an item out again at
its definite size.

### Inventory after CD27-CD11 (D1250-D1255)

**Method.** All four hosts rendered the 1090-input inventory with drivers
built from the D1255 tree; "before" is d1249's recorded after-hashes
(96574282, whose runtime e86c7dd8 shares). Each changed input was rendered
again with a Go driver built at e86c7dd8 plus each fix alone, and its words
and rasters compared, to attribute it.

**Result.** All four hosts agree on all 1090. 1052 are byte-identical and 38
changed, none errored (book/192 in C# hit the 300s stage limit under gate
load; with the limit raised it matches, at 117s CPU before and after).
Attribution: D1252 35, D1254 3, D1253 1 (css-flexbox-1, also D1252's);
D1250, D1251 and D1255 changed no inventory input.

- **D1252** (35): 29 W3C specifications, whose `a.self-link` (absolutely
  positioned, `height: 2em`) no longer makes a heading's line 2em tall
  (26 of them one to three pages shorter) and whose inline-blocks in
  anonymous blocks size their lines; driver render/doc.html (an inline-flex,
  0.8pt) and selectors/content.html (two selects); and four acceptance probes
  whose rasters are identical and whose bytes moved because the post-order
  walk uses glyphs first in another order, which the font subsets follow.
  Intended: CSS 2.1 10.8.1, 9.6.
- **D1254** (3): css2-tables, HTML's rendering section (two pages shorter) and
  woff1: `<li><p>` markers hang on the paragraph's first line. Intended: CSS
  Lists 3 3.5.
- **D1253** (1): css-flexbox-1's `BUY NOW` buttons (`margin: 0 auto` on an
  inline-block) are drawn. Intended: CSS 2.1 10.3.9.

Data: data/d1250-d1255/inventory-four-host.json.gz, inventory-summary.json.

## After CD24, CD20, CD25, CD12 and CD15 (D1256-D1260)

Re-run on 2026-11-12 with the same corpus, Chrome 157.0.8103.78 and Poppler
26.08.0. "Before" is the Go driver built at the D1255 tree (re-measured with
this Chrome: the same counts as D1255's after); "after" is the D1260 tree.

| | render error | page count/size | geometry | pixels |
| --- | --- | --- | --- | --- |
| corpus, before | 0 | 2 | 48 | 23 |
| corpus, after | 0 | 1 | 48 | 24 |
| repros, before | 0 | 0 | 8 | 23 |
| repros, after | 0 | 0 | 7 | 24 |

**Corpus: 7 better, 66 the same, none worse. Repros: 2 better, 28 the same,
one explained** (data/d1256-d1260/chromediff-compare.txt).

- newsletter-columns (CD12, and its drop cap, CD15): 98% -> 39% displaced,
  463.4 -> 267.0pt; its spanning headline is across both columns and its
  sets' rules are drawn.
- report-two-column (CD12): 93% -> 81%, 491.6 -> 233.5pt.
- fw-aspect-ratio (CD24): the page count matches (1/2 -> 2/2); the 16:9 box
  holds its height. What is left is the `line-height: normal` gap.
- fw-positioned-badges: 97% -> 73%, 10.7 -> 2.6pt (an absolutely positioned
  badge's strut no longer sizes its line, D1260).
- resume-two-column (CD20): the sidebar fills the page, ink MAE 0.084 -> 0.010.
- form-tax-boxes (D1260, an out-of-flow placeholder's strut): 9% -> 0%;
  newsletter-email-style (D1258, a percentage picture in a cell), ink only.
- Repros: first-letter-float 100% -> 0% (the drop cap and its lines are
  Chrome's); grid-min-height ink MAE 0.141 -> 0.003. **Explained:**
  column-span keeps 68% displaced (150pt) and its ink MAE rises 0.041 ->
  0.049: the spanners now span, and its paragraphs keep their orphans and
  widows where Chrome splits them (keep nome, above), so its full-width bands
  sit a line from Chrome's. first-line is unchanged (not done).

What each decision did:

- **D1256 (CD24)** a percentage padding is a top or bottom edge for margin
  collapsing, so an empty `padding-top:%` box is that tall.
- **D1257 (CD20)** an auto-height grid stretches its auto rows to a definite
  `min-height` and is clamped by `min-height`/`max-height`.
- **D1258 (CD25)** a percentage picture under a shrunk inline-block or float,
  or in a table cell, resolves against that box's used width.
- **D1259 (CD12)** `column-span: all` splits a multicol container into column
  sets; a balanced column holding only empty boxes is no fit.
- **D1260 (CD15)** `::first-letter` is generated as a span around the first
  letter, with 2.5's properties; an out-of-flow placeholder is no part of its
  line's height.

Every one is the spec's rule, cited in its D row; Chrome agrees except where
the keep-nome list says (orphans and widows in a balanced set).

**Found, not done.** `::first-line`; a spanner deeper than a child of its
multicol container; a first letter inside `::before`, and `initial-letter`.

### Inventory after CD24-CD15 (D1256-D1260)

**Method.** All four hosts rendered the 1090-input inventory with drivers
built from the D1260 tree; "before" is d1250-d1255's recorded after-hashes
(the D1255 tree). Each changed input was rendered again with a Go driver
built at each of the five stages to attribute it, and its words, rasters and
content streams compared with D1255's.

**Result.** All four hosts agree on all 1090. 1087 are byte-identical and 3
changed, none errored. Attribution: D1258 1, D1260 2; D1256, D1257 and D1259
changed no inventory input.

- **D1258** (1): css-flexbox-1's overview `BUY NOW` buttons (`width: 90%` in
  a table cell) are 90% of the cell, their text centred in them; it had
  overflowed them. Intended: CSS 2.1 10.2.
- **D1260** (2): acceptance invoice-static-controls and
  transforminput/objects, an invisible space glyph each, 3pt and 19.3pt
  higher (a white-space line holding an out-of-flow placeholder); no word
  and no raster at 72 dpi moves. Intended: CSS 2.1 10.8.

Data: data/d1256-d1260/inventory-four-host.json.gz, inventory-summary.json.

## After CD28, CD23, CD15, CD11 and CD29 (D1261-D1265): closing summary

Re-run on 2026-11-12 with the same corpus, Chrome 157.0.8103.78 and Poppler
26.08.0. "Before" is the Go driver built at the D1260 tree; "after" is the
D1265 tree. Two repros were added: `select-in-inline-block` (CD28) and
`page-background-image` (CD29).

| | render error | page count/size | geometry | pixels |
| --- | --- | --- | --- | --- |
| corpus, before | 0 | 1 | 48 | 24 |
| corpus, after | 0 | 1 | 48 | 24 |
| repros (31), before | 0 | 0 | 7 | 24 |
| repros (31), after | 0 | 0 | 7 | 24 |
| repros (33), after | 0 | 0 | 7 | 26 |

**Corpus: 72 the same, one explained. Repros: 30 the same, one explained;
the two new ones better** (data/d1261-d1265/chromediff-compare.txt).

- select-in-inline-block (CD28): 60% -> 0% displaced, 8.6 -> 0.0pt.
- page-background-image (CD29): ink MAE 0.0158 -> 0.0077 (the logo is drawn
  where Chrome draws it; Chrome also draws the `@top-center` box's image,
  which nome does not, recorded below).
- legend-select-width (CD23): ink MAE 0.0038 -> 0.0036; the label is whole.
- **Explained:** first-line 59% -> 92% displaced and doc-justify-hyphens
  53% -> 52% (its run 318.4 -> 325.6pt): their first lines are now styled,
  and the style is `font-variant: small-caps`, whose synthesized scale is
  nome's own (keep nome, above). The same repro with `font-size` and
  `letter-spacing` has no displaced word.

What each decision did:

- **D1261 (CD28)** an atomic inline ends its text's chain of inline boxes, so
  a form control's value is set on the control's own line.
- **D1262 (CD23)** a drop-down `select` is as wide as its widest option plus
  its arrow's room.
- **D1263 (CD15)** `::first-line`, by twin spans the text pass splices at the
  first line's end; a first letter in `::before` content.
- **D1264 (CD11)** a flexed or stretched flex container in a paginated
  wrapping row's window is laid out at its definite size.
- **D1265 (CD29)** an `@page` background image, resolved for the root, laid
  out in the page area, painted over the page box under the canvas.

### Inventory after CD28-CD29 (D1261-D1265)

**Method.** All four hosts rendered the 1090-input inventory (D1204's listing,
`kin/scripts/overflow-inventory`'s inputs and roots) with drivers built from
the D1265 tree; "before" is d1256-d1260's recorded after-hashes (the D1260
tree, HEAD before these five). The changed input was rendered again with the
D1260 Go driver and its words compared.

**Result.** All four hosts agree on all 1090. 1089 are byte-identical and 1
changed, none errored. Attribution: D1262 1.

- **D1262** (1): test/selectors/content.html, whose single-letter selects
  are now as wide as their widest option plus the arrow's room (the words
  after the two selects move 3.6 and 6.6pt right). Intended: HTML 15.5.15.

D1261, D1263, D1264 and D1265 changed no inventory input (none has a form
control in an inline-block, a `::first-line`, a paginated wrapping flex row
or an `@page` background image).

Data: data/d1261-d1265/inventory-four-host.json.gz, inventory-summary.json.

### Where P8.9 stands

**Fixed** (CD1-CD29): every bug the first run found and the re-runs added.
Each is the spec's rule, cited in its D row; Chrome agrees except where the
keep-nome list says.

**Keep nome** (above, nine): GCPM running elements, `string-set`, `leader()`
and `target-counter()`, footnotes, no whole-page shrink of wide content,
unsnapped sub-pixel borders, `line-height: normal` without the line gap,
orphans and widows in a balanced column set, and synthesized small capitals
at 3/4 of the size.

**Recorded, not done:**

- a `column-span: all` deeper than a child of its multicol container (6.1
  allows one; it needs the blocks between split in the box tree);
- HTML's "align descendants" for `align` on table parts, `div` and `center`
  (not CSS; no corpus document uses it);
- `background-attachment: fixed` on a page (nome has no such property),
  vector page images, gradient page layers, margin boxes' background images
  and page backgrounds in vertical writing modes; the `DisplayList` API draws
  no page image;
- a first-line `em` font size or `inherit` is the text's parent's, not the
  container's; a first line beside a float or under `hyphens: auto` is not
  forced to end where its styled breaking ended; `initial-letter`;
- a select whose selected option is empty still has no width.

**Residues.** The corpus has 48 documents in the geometry tier and one in the
page-count tier. Most of what is left is the keep-nome list
(`line-height: normal` alone moves every long table and multi-page document)
and the four residues the first run left unreduced, which are still there:
catalog-price-list (48%, its dot-leader prices 269pt right),
ticket-boarding-pass (64%, the flex row spanning grid columns 1-3), report-cover-page
(91%, from the second page) and certificate-award (87%, 3.4pt, the
`outline-offset` band). catalog-grid-cards' page count (2 against 1) and
invoice-flex-header (89%, 93.6pt) were not triaged past the CD list either.
They are the next differential's work.

## Rust spot check

The Rust driver, built from the same HEAD in a detached worktree, produced
PDFs **byte-identical to Go's for all 73 documents**. Every finding above is
therefore host-independent kin behaviour.

## Decomposing the 48 (D1266)

Run on 2026-11-12 with the same corpus, Chrome 157.0.8103.78 and Poppler
26.08.0, using the Go driver built from D1265. The plain run reproduces the
closing summary: page count 1, geometry 48, pixels 24.

**Question.** Is the geometry tier mostly keep-nome and noise, or does a
keep-nome factor hide real bugs behind it? `line-height: normal` was blamed
for "every long table and multi-page document".

### `--normalize`

The harness can now neutralise each keep-nome factor in **both** renders.
It copies the corpus to a temporary root and appends CSS to the copy's
`fonts.css`, which every document links before its own style, so an author
rule still wins unless the factor needs `!important`. It is a diagnostic,
not a claim about what either engine should do. Each geometry result also
records the first displaced word in Chrome's reading order.

| factor | how | keep-nome reason |
| --- | --- | --- |
| `line-height` | `html` and form controls get `line-height: 1.15` | css-inline-3 5.3: the line gap "may" be included |
| `small-caps` | `font-variant-caps: normal !important` on elements and on block text `::first-line` | css-fonts-4: synthesized small capitals are the UA's |
| `letter-spacing` | `letter-spacing: 0 !important` | css-text-3 8.2: no spacing at the end of a line; Chrome appends it |
| `controls` | fixed sizes for checkboxes, radios, fields, selects and buttons | HTML 15.5: a widget's intrinsic size and margins are the UA's |
| `hairlines` | every px/pt border, outline and column-rule width is rewritten to Chrome's snapped integral px | CSS Values 4 snaps to device pixels; a PDF has none |
| `hyphens` | `hyphens: manual !important` | css-text-3 6.1: automatic opportunities are the UA's |
| `extraction` | (comparison only) bullet words dropped; words that only extraction split, joined or reordered are re-paired by glued text | class (c) noise: letter-spaced text extracts letter by letter, soft hyphens, margin-box and float order |
| `orphans` | `orphans: 1; widows: 1` (opt-in, not in the default) | css-break-3 3.3/4.4 in a balanced column set |

`::first-letter` and a universal `::first-line` are not injected: the first
panics nome (CD30) and the second moves flex items (CD31). Both were found
this way.

### What each factor explains

Plain run 48 geometry; all six default factors (before `hyphens`) 32;
leave-one-out runs show which documents only one factor clears.

| factor | alone, 48 -> | documents only it clears (leave one out) |
| --- | --- | --- |
| `line-height` | 43 | 8: table-striped, table-long-repeat, table-nested, table-financial (with extraction), fw-positioned-badges, fw-navbar-cards, certificate-award and certificate-completion (with letter-spacing) |
| `extraction` | 41 | 5: resume-two-column, doc-definition-list, page-break-avoid, invoice-bootstrap, table-financial |
| `letter-spacing` | 47 (with extraction 40) | 2: certificate-award, certificate-completion |
| `hairlines` | 47 | 1: invoice-multipage-thead |
| `hyphens` | - | 1: doc-justify-hyphens (with small-caps) |
| `small-caps` | 48 | 0 alone; resume-classic and doc-justify-hyphens with others |
| `controls` | 48 | 0 (form-survey 63% -> 23%, form-application 68% -> 47%) |

label-shipping, menu-restaurant and resume-classic need two factors at once
(letter-spaced text that Chrome also extracts letter by letter).

**`line-height: normal` is not the blind spot.** It alone clears 5 of the
48 and contributes to 3 more. 17 documents are noise or keep-nome in all;
what remains is mostly real.

One document moves the other way: table-rowspan-colspan is 0% displaced in
the plain run and 67% (4pt) under `line-height`. nome's rows beside a
spanning cell come out about 1px taller, which the 0.6px-per-line
`line-height: normal` gap had cancelled. CSS 2.1 17.5.3 does not define how
a spanning cell's height is distributed over its rows; recorded as a
residue, not a bug.

### Normalised tiers

`bb chromediff --normalize` (all seven default factors): **render errors 0,
page count 1, geometry 31, pixels 41** (plain: 0, 1, 48, 24).

### The 32 that remain, by cause

**(a) nome bugs: 17 documents, CD30-CD41** (ranked in ROADMAP P8.9, each with
a repro in `test/chromediff/repro/`):

| CD | bug | docs |
| --- | --- | --- |
| CD32 | a flex container that is a flex item lays out its items at min-content | invoice-flex-header, fw-hero-centered, invoice-tailwind |
| CD33 | `vertical-align: sub`/`super` do not enter the line box height | doc-inline-formatting, spec-sheet, report-two-column |
| CD36 | a growing flex item in a grid item flexes against the grid container's width | catalog-price-list, ticket-boarding-pass, fw-tailwind-utilities |
| CD39 | after a page-name change, vertical margins vanish | report-cover-page, report-landscape-appendix |
| CD34 | `flex: 1 1 0` (unitless zero basis) is rejected | fw-pricing |
| CD35 | grid `auto` tracks stretch under `justify-content: start|end|center` | ticket-event |
| CD37 | a `width:100%` image in a block in a column-flex grid card takes its natural size | catalog-grid-cards (2 pages vs 1) |
| CD38 | the `cellspacing` attribute is ignored | newsletter-email-style |
| CD40 | an absolutely positioned flex container placed by `bottom` counts its top padding twice | letter-window-envelope |
| CD41 | a replaced flex item never shrinks below its specified width | newsletter-columns |
| CD30 | a universal `::first-letter` rule panics nome (index out of range in `gnFirstLetters`) | none as authored; 3 under the rule |
| CD31 | `::first-line` on a flex container inserts a flex item | none as authored; badge-conference under the rule |

With `sub, sup { line-height: 0 }` added to both (which both agree on),
spec-sheet and doc-inline-formatting drop to the pixel tier and
report-two-column to 32%. Its remainder is a widow (below).

**(b) keep nome: 11 documents.**

- GCPM (report-footnotes, letter-running-header, page-string-set) and no
  whole-page shrink (table-wide), as before.
- **A `vertical-align: baseline` cell is aligned on the row's baseline**
  (table-vertical-align; repro `table-cell-baseline`). CSS 2.1 17.5.3: a
  baseline cell's first line baseline goes at the row's baseline. Chrome 157
  top-aligns a cell whose first line is smaller than its neighbour's.
- **An empty `clear: both` block with no float to clear does not stop
  margins collapsing through it** (newsletter-floats; repro
  `clear-empty-collapse`). CSS 2.1 9.5.2 introduces clearance only when the
  hypothetical position is not past the floats, and 8.3.1 collapses through
  a box with no clearance. Chrome keeps both margins (6px + 12px). Firefox
  has not been checked.
- **Symbolic inside markers are the bullet glyph and a space**
  (doc-lists-nested). css-counter-styles-3 lets a UA draw `disc`/`square` as
  a glyph or an image of its own size; Chrome's inside disc is about twice
  as wide.
- **Form controls' internals** (form-application, form-survey after
  `controls`). Where a select's or text field's text sits in its box and its
  baseline are the UA's (HTML 15.5).
- **A box that does not fit is moved whole to the next page**
  (fw-aspect-ratio's `aspect-ratio` square). css-break-3 4.4 lets the UA
  choose among allowed breaks; Chrome splits it.
- **Orphans and widows in a balanced column set** (report-two-column
  after CD33): Chrome leaves "Coated probes survived the full trial." alone
  at the top of the second column.
- **Rowspan height distribution** (table-rowspan-colspan, above).

**(c) noise: 4 documents.** invoice-grid-totals: Chrome draws the euro sign
from a system face (8.2pt) although InvoiceSerif maps it (glyph 684, 500
units; `hb-shape` agrees with nome). letter-block: one justified word
crosses a line. doc-code-blocks: Chrome culls glyphs clipped by
`overflow: auto` and nome does not, so extraction differs. report-figures:
one word wraps after a 0.8pt drift over a line of body text, and its
captions sit 3.4pt higher (not isolated: images match within 1px, and
every reduced figure agrees).

**(d) unsupported: 0.** fw-tailwind-utilities' `text-overflow: ellipsis` is
CD36: the text is not truncated because its flex row is the grid's width.

### Ten largest remaining displacements (normalised)

1. catalog-grid-cards (2 pages vs 1): CD37. The first card's image is 225pt
   tall, so the card's body moves to page 2.
2. table-wide (100%, 388pt): keep nome. Chrome scales the page.
3. report-footnotes (87%, page moves): keep nome. GCPM footnotes.
4. report-two-column (80%, 263pt): CD33, then a widow nome keeps.
5. report-cover-page (90%, 166pt): CD39. The cover h1's 10mm margin and
   page 2's paragraph margins are gone.
6. letter-running-header (57%, page moves): keep nome. GCPM running header.
7. fw-hero-centered (91%, 122pt): CD32. The inline-flex buttons wrap "Free /
   entry", and the centred column moves 6pt.
8. invoice-flex-header (88%, 94pt): CD32. "Northwind / Labs" wraps, and the
   following content is 31pt lower.
9. doc-lists-nested (21%, 437pt): keep nome. The inside disc is narrower,
   and one word rewraps.
10. catalog-price-list (21%, 270pt): CD36. The left column's dot-leader
    rows span the grid, so prices sit in the right column.

Repros: 14 new (12 bugs, 2 keep-nome), all in the geometry tier or, for
`first-letter-universal-crash`, a render error; `bb chromediff --dir repro`:
render error 1, geometry 20, pixels 26. No kin, gen or host change.

## After CD30-CD41 (D1267-D1277)

Re-run on 2026-11-13 with the same corpus, Chrome 157.0.8103.78 and Poppler
26.08.0. "Before" is the Go driver built at D1266's tree (623be16e); "after"
is the D1276 tree. Both plain and `--normalize` (the seven default factors).

| | render error | page count/size | geometry | pixels |
| --- | --- | --- | --- | --- |
| corpus, before | 0 | 1 | 48 | 24 |
| corpus, after | 0 | 0 | 43 | 30 |
| corpus normalised, before | 0 | 1 | 31 | 41 |
| corpus normalised, after | 0 | 0 | 22 | 51 |
| repros (47), before | 1 | 0 | 20 | 26 |
| repros (47), after | 0 | 0 | 10 | 37 |

**Corpus: 13 better, none worse, the rest byte-for-byte the same report row.
Normalised: 14 better, none worse. Repros: 11 better, one explained**
(data/d1267-d1277/chromediff-compare.txt).

- Page count: catalog-grid-cards is one page, as in Chrome (CD37 with CD36:
  the card's `width:100%` image is a quarter of the page, not 225pt tall).
- To the pixel tier (plain): fw-hero-centered and invoice-flex-header (CD32),
  fw-pricing (CD34), invoice-tailwind (CD32), fw-tailwind-utilities (CD36),
  letter-window-envelope
  (CD40). Normalised also catalog-price-list and ticket-boarding-pass (CD36),
  newsletter-columns (CD41) and ticket-event (CD35).
- Better within geometry: catalog-price-list 48% -> 7% (CD36), report-cover-page
  91% -> 43% (CD39), report-landscape-appendix 66% -> 49% (CD39),
  newsletter-email-style 100% at 11.6pt -> 95% at 1.8pt (CD38; what is left is
  `line-height: normal`), newsletter-columns 39% -> 30% (CD41), ticket-event
  56% -> 47% (CD35).
- Repros fixed, each geometry -> pixels (or render error -> pixels):
  first-letter-universal-crash (CD30), flex-shorthand-zero-basis (CD34),
  flex-in-flex-max-content (CD32), grid-item-flex-grow (CD36),
  grid-flex-wrapped-pct-image (CD37), named-page-margins (CD39),
  grid-auto-justify-start (CD35), table-cellspacing (CD38),
  abspos-flex-bottom-padding (CD40), flex-shrink-replaced-min (CD41),
  first-line-flex (CD31).
- **Explained:** pct-image-min-content (pixels) ink MAE 0.0031 -> 0.0034. Its
  three 4:3 grid images are now 68.238pt tall, not 68.25pt: with the natural
  ratio every picture has (CD41) the height is transferred through the ratio
  by `ar-convert`, which truncates to the LayoutUnit (5823.75 -> 5823) where
  the old path rounded. The text under them moves 0.012pt, closer to
  Chrome's (82.71 against 82.60; it was 82.72).

What each decision did:

- **D1267 (CD30)** a node generation makes after the host filled the rows (a
  `::first-letter`'s span) has no used-value row: `ut-at` bounds a dense index
  by the dense rows, not by the arena, whose sparse tail it read as garbage.
  Fuzz-replay seed crashers/Render-first-letter-universal.bin.
- **D1268 (CD34)** `flex: 1 1 0`: a unitless zero after two factors is the
  basis (css-flexbox-1 7.1.1).
- **D1269 (CD32)** a row flex container's intrinsic sizes sum its items'
  contributions and gaps (9.9.1); a multi-line row's min-content is its widest
  item's. Only percentage-gap containers did (D1179); the block fold took the
  widest item.
- **D1270 (CD36, CD37)** flex containers inside grid items are resolved after
  the grid's tracks, against their grid areas (css-grid-1 6.2, 11).
- **D1271 (CD39)** the footnote and named-page flow laid each page out with a
  fresh result arena while the fragment rows ran on, so every margin read
  nought after page 1; the arena is padded to the fragment rows.
- **D1272 (CD35)** `auto` grid tracks stretch only under a `normal` or
  `stretch` justify-content (css-grid-1 12.8).
- **D1273 (CD38)** `table[cellspacing]` maps to `border-spacing` (HTML
  15.3.10) in the per-document hint sheet.
- **D1274 (CD40)** an `auto`-height absolutely positioned box placed by
  `bottom` counts its content height, not its border box (CSS 2.1 10.6.4).
- **D1275 (CD41)** a picture without an `aspect-ratio` declaration has its
  natural ratio (css-sizing-4: the initial `auto`), so its automatic flex
  minimum is the smaller of its specified and content size suggestions
  (css-flexbox-1 4.5); and a flex row stretches a ratio-bearing item whose
  `height` is `auto` to its line (9.4 step 11).
- **D1276 (CD31)** neither `::first-line` nor `::first-letter` is generated
  for a flex or grid container (css-flexbox-1 4).
- **D1277 (CD33)** keep nome, below.

### CD33 is keep nome: HTML's `sub, sup { line-height: normal }`

HTML 15.3.4 (vendored, test/ua/rendering.html) has `sub, sup { line-height:
normal; font-size: smaller; }`, and nome's UA sheet is extracted from it.
Chrome 157's html.css sets `vertical-align` and `font-size` on `sub`/`sup`
but not `line-height`, so its superscript inherits the paragraph's 30px and
its half-leading box reaches 5pt above the strut, where nome's `normal` box
(the content area, css-inline-3 5.3) reaches 0.5pt. Proof: with
`sub,sup{line-height:normal}` added to the repro, Chrome's line grows 0.49pt,
as nome's does; only the superscript's own shift (the UA's "proper position",
CSS 2.1 10.8.1) differs, 2.1pt. Both engines put every aligned box in the line
box (10.8); nome follows HTML. CD33's three documents (doc-inline-formatting,
spec-sheet, report-two-column) keep the difference.

An aside found on the way: the corpus's `fonts.css` declares its faces under
the family names `Sans`, `Serif` and `Mono`, and an unquoted `Serif` in a
`font-family` value is the generic keyword (css-fonts-4 4.2: a family name
that is a generic keyword must be quoted). nome therefore draws "Serif" text
in its default serif face (Tinos, ascent 0.891 and descent 0.216 em; the
PDF's font descriptor says so), not in InvoiceSerif, and Chrome's word widths
are the same as nome's; the line metrics above are Tinos'. Not a bug in
either engine; recorded so the corpus is not misread.

### Inventory after CD30-CD41 (D1267-D1277)

**Method.** All four hosts rendered the 1090-input inventory (D1204's listing,
`kin/scripts/overflow-inventory`'s inputs and roots) with drivers built from
the D1276 tree; "before" is d1261-d1265's recorded after-hashes (the D1265
tree; D1266 changed no kin, gen or host). Each changed input was rendered
again with a Go driver built at each decision's commit to attribute it, and
its words compared with the D1266 driver's.

**Result.** All four hosts agree on all 1090. 1084 are byte-identical and 6
changed, none errored. Attribution: D1273 5, D1271 1; every other decision
changed no inventory input.

- **D1273** (5): test/adjoin/css2-box.html, test/floats/css2-visuren.html,
  test/linebox/css2-visudet.html, test/sizing/css2-visudet.html and
  test/tables/css2-tables.html, the vendored CSS 2.1 chapters, whose property
  tables are `<table cellspacing=0>`: their rows close up by the 2px default
  spacing they no longer have. Intended: HTML 15.3.10.
- **D1271** (1): test/driver/render/footnote-report.html, whose second page's
  paragraphs keep their margins (the footnote flow). Intended: CSS 2.1 8.3.1,
  css-break-3 5.2.

Data: data/d1267-d1277/inventory-four-host.json.gz, inventory-summary.json.

### Where P8.9 stands

**Fixed** (CD1-CD41 but CD33): every bug the runs found, each by the spec's
rule, cited in its D row. **Keep nome** adds CD33 (HTML's `line-height:
normal` on `sub`/`sup`) to the eleven of D1266.

**Recorded, not done:** a grid inside a flex item inside a grid item is sized
before the flex container around it is resolved against its area (D1270's two
phases); grid items with a ratio are not stretched (css-align-3 lets `normal`
behave as `start` for them, and nome does); the rest of D1265's list.

**Residues** (normalised geometry 22): report-cover-page's page 2 still
rewraps one line ("Reach net-zero emissions by 2030 and", 75pt), not triaged;
newsletter-email-style is 1.8pt of `line-height: normal`; the D1266 keep-nome
and noise documents are unchanged.

## The final round (D1278-D1284)

Re-run on 2026-11-13 with the same corpus, Chrome 157.0.8103.78 and Poppler
26.08.0. After D1277, `bb chromediff --normalize` left **22** documents in the
geometry tier. Each was triaged as D1266 did: the first displaced word, the
smallest CSS that removes it, then the spec, with Firefox 159 (headless,
screen) where an engine question was open.

### `--normalize`, extended for two documented keep-nome factors

| factor | how | keep-nome reason |
| --- | --- | --- |
| `sub-sup` (new, default) | `sub,sup{line-height:1.15}`, `sub{vertical-align:-0.25em}`, `sup{vertical-align:0.4em}` (no `!important`; an author rule wins) | CD33: HTML 15.3.4's `sub, sup { line-height: normal }`, which Chrome's UA sheet lacks, and CSS 2.1 10.8.1's UA "proper position" for sub/super |
| `controls` (extended) | fields, selects and buttons also get `vertical-align: top` | HTML 15.5: where a field's text sits, and so its baseline, is the UA's |

Nothing else was added. With them the old normaliser's 22 is 19 at HEAD
(doc-inline-formatting and spec-sheet were only CD33; form-survey only a
select's baseline).

### The 22, triaged

| document | first displaced | cause | class |
| --- | --- | --- | --- |
| report-figures | page 2 captions 3.4pt high | an inline-block's caption `margin-top` lost: the result arena behind the fragment rows | (a) CD42 |
| report-cover-page | cover `h1` 28.5pt low | the positioned `.inner`'s `h1` bottom margin lost on the named cover page | (a) CD42 |
| report-cover-page (page 2) | pillars 206pt apart, not 168pt | flex/grid tracks sized once against the widest page | (a) CD47, large |
| report-landscape-appendix | each row 0.75pt taller | named-page flow restores table parts' pre-table edges | (a) CD43 |
| catalog-grid-cards | prices not at the card foot | a stretched column flex grid item does not flex | (a) CD44 |
| newsletter-email-style | 1px right, 1.8pt down | `cellpadding` ignored | (a) CD45 |
| table-rowspan-colspan | two-line cells 1px taller | a cell's anonymous block took the cell's `middle` | (a) CD46 |
| doc-inline-formatting, spec-sheet | superscript lines | CD33 (HTML's `line-height: normal` on sub/sup) | (b), now normalised |
| form-survey | the line after a select | the select's baseline (HTML 15.5) | (b), now normalised |
| report-two-column | "Coated probes ..." | widows in a balanced column set (as authored) | (b); CD48 under `orphans` |
| table-wide, report-footnotes, letter-running-header, page-string-set | as D1266 | no whole-page shrink; GCPM | (b) |
| doc-lists-nested, fw-aspect-ratio | as D1266 | inside disc's width; a box moved whole | (b) |
| table-vertical-align | "Contact sales" | a baseline cell on the row's baseline | (b) |
| newsletter-floats | "Advent calendar" | an empty `clear` block with nothing to clear | (b), settled below |
| form-application | "Ms", then each check row | a select's internals; Chrome rounds a number `line-height` to whole px | (b) |
| letter-block, report-figures (after CD42) | one word wraps | Chrome's text is about 0.2% narrower | (c) |
| catalog-grid-cards (after CD44) | "USB-" | the same fit, 0.13pt | (c) |
| invoice-grid-totals, doc-code-blocks | as D1266 | euro from a system face; culled clipped glyphs | (c) |

**Bugs** (each with a repro in `test/chromediff/repro/`, fixed in D1279-D1283):

- **CD42** (`result-rows-margins`, 2 documents). `bl-layout` reads a child's
  collapsed margins at the child's fragment row in the shared result arena
  (`br-at`), and `br-set` appended a row assuming the arena was level with
  the fragments. It was not: `rd-place-atomics` pushes a fragment for every
  replaced inline with no result, and the named-page flow's pages push
  fragments that never reach the shared arena. An inline-block, a fixed or an
  absolutely positioned box laid out after them read nought. `br-set` now
  cuts or pads the arena to its row first (D1271's padding in `fl-layout` is
  the same rule for one caller).
- **CD43** (`named-page-table`, 1). The named-page flow's `fg-rewidth`
  restores each page's margins and edges from `praw`, a copy of the box model
  taken before `tl-prepare`; so a table's margins went back from its wrapper
  to the table and a collapsed cell's borders were whole again. `tl-prepare`'s
  part edits are now one function (`tl-part`) applied to the model and, in
  the flow, to `praw`.
- **CD44** (`grid-stretched-flex-column`, 1). css-grid-1 11 lays each item out
  in a definite grid area, and `stretch` makes it that tall; `bl-grid` set the
  fragment's height but never laid the item out again, so a column flex
  card's `flex: 1` had no free space. `bl-grid-relay` reuses CD11's
  `bl-flex-relay` for the stretched items.
- **CD45** (`table-cellpadding`, 1). HTML 15.3.10 maps `cellpadding` to the
  padding of the table's own `td` and `th`; the hint sheet now has
  `:where(table[cellpadding=N])>:where(tbody,thead,tfoot)>:where(tr)>:where(td,th)`
  (and without the row group) `{padding:Npx}`.
- **CD46** (`anonymous-block-vertical-align`, 1). A text box answers for its
  element's metrics, including `vertical-align`; in an anonymous block (a
  cell's text beside `<small style="display:block">`) that is the cell's
  `middle` (HTML's `td { vertical-align: inherit }`), so the line grew. CSS
  2.1 9.2.1.1: an anonymous box inherits only the inheritable properties.
  This was D1266's "rowspan distribution" residue: the rows differed with no
  rowspan at all.
- **CD47** (`named-page-grid-width`), a large feature, recorded in ROADMAP:
  the flow sizes flex and grid tracks, and shapes their text, once at the
  nominal (widest) width; only block widths are re-resolved per page.
- **CD48** (`multicol-balance-orphans`, 0 as authored), recorded open: under
  `orphans: 1` the balanced height search settles on a taller height than one
  that fits.

**Keep nome, settled.** D1266's clear-margin item: with Firefox 159, an empty
`clear: both` block between a 6px bottom margin and a 12px top margin leaves
a 12px gap both with no float in the context and with a float already
cleared, which is CSS 2.1 9.5.2 (no clearance unless the hypothetical
position is not past the floats) and 8.3.1 (a box without clearance
collapses through). Chrome 157 gives 12px with no float and 18px with one
before it. nome agrees with the spec and Firefox. The baseline-cell item:
Firefox and Chrome's own screen rendering both put a baseline cell's text on
the row baseline; only Chrome's print output top-aligns it.

**Chrome rounds a number `line-height`.** Measured in form-application: at
`9.5pt` and `line-height: 1.4` (17.73px) Chrome's lines are 18px apart and
its glyphs about 1px higher in the line; with an integral `line-height` the
two engines agree. CSS Inline 3 and CSS 2.1 10.8.1 compute the used value as
the number times the font size; this is the same per-pixel rounding as the
`line-height: normal` keep-nome item, so it is not copied. It also means the
`line-height` factor's `1.15` is rounded by Chrome at most sizes.

### Before and after

Go drivers built from HEAD (D1277, 1f67ea90) and from the D1279-D1283 tree;
the same normaliser for both.

| | render error | page count/size | geometry | pixels |
| --- | --- | --- | --- | --- |
| corpus, before | 0 | 0 | 43 | 30 |
| corpus, after | 0 | 0 | 41 | 32 |
| corpus normalised, before | 0 | 0 | 19 | 54 |
| corpus normalised, after | 0 | 0 | 16 | 57 |
| repros (54), before | 0 | 0 | 17 | 37 |
| repros (54), after | 0 | 0 | 12 | 42 |

Normalised: 7 better (report-landscape-appendix, newsletter-email-style and
table-rowspan-colspan to pixels; report-figures 19% -> 6%, report-cover-page
38% -> 36%, catalog-grid-cards 8% -> 3%, invoice-tailwind ink 0.0064 ->
0.0014), none worse. Plain: 7 changed, 6 better and one explained:
table-rowspan-colspan 38% at 0pt -> 88% at 3.3pt, because CD46's extra pixel
per two-line row had cancelled `line-height: normal`'s line gap (keep nome);
normalised it is 0%. Repros: the five bug repros to pixels, nothing else
changed (data/d1278-d1284/).

### Inventory (D1279-D1283)

All four hosts rendered the 1090-input inventory (D1204's listing,
`kin/scripts/overflow-inventory`'s inputs and roots) with drivers built from
the D1279-D1283 tree, against a Go driver built at HEAD (D1277, whose four
hosts agreed). **All four hosts agree on all 1090; 1082 are byte-identical,
8 changed, none errored.** Each changed input was rendered again with a Go
driver built at each decision's commit:

- **D1282** (5): test/adjoin/css2-box.html, test/floats/css2-visuren.html,
  test/linebox/css2-visudet.html, test/sizing/css2-visudet.html and
  test/tables/css2-tables.html, the vendored CSS 2.1 chapters, whose property
  tables carry `cellpadding`: their cells take the attribute's padding.
  Intended: HTML 15.3.10.
- **D1283** (3): test/clip/css-masking-1.html, test/clip/filter-effects-1.html
  and test/wspace/css-text-3.html, whose definition-table cells hold text
  beside a block child: the text is baseline-aligned and those rows are about
  1.3pt shorter. Intended: CSS 2.1 9.2.1.1.

D1279, D1280 and D1281 changed no inventory input.
Data: data/d1278-d1284/inventory-four-host.json.gz, inventory-summary.json.

### Closing table: the 16 left in the normalised geometry tier

| document | displaced / largest | reason | class |
| --- | --- | --- | --- |
| table-wide | 100% / 388pt | Chrome scales an overflowing page to fit; no spec does (CSS Overflow 3) | keep nome |
| report-footnotes | 87% / page | `float: footnote`, GCPM 3 §3; Chrome prints notes inline | keep nome |
| letter-running-header | 57% / page | `position: running()`, GCPM 3 §2.2; Chrome prints it inline | keep nome |
| page-string-set | 3% / 145pt | `string-set`/`string()`, GCPM 3 §2.1, in a margin box | keep nome |
| doc-lists-nested | 21% / 437pt | an inside `disc` is the bullet glyph and a space (css-counter-styles-3 leaves its form to the UA); one word rewraps | keep nome |
| fw-aspect-ratio | 6% / page | a box that does not fit is moved whole (css-break-3 4.4 leaves the choice to the UA); Chrome splits it | keep nome |
| report-two-column | 10% / 263pt | a three-line paragraph is not split 2+1 under `widows: 2` in a balanced column set (css-break-3 3.3, 4.4); under the opt-in `orphans` factor, CD48 | keep nome |
| table-vertical-align | 3% / 12pt | a `baseline` cell sits on the row baseline (CSS 2.1 17.5.3); Firefox and Chrome's own screen rendering agree, only Chrome's print top-aligns | keep nome |
| newsletter-floats | 15% / 3pt | an empty `clear` block with nothing to clear collapses its margins (CSS 2.1 9.5.2, 8.3.1); Firefox 159 agrees | keep nome |
| form-application | 47% / 4pt | a select's text position (HTML 15.5), and Chrome rounding a number `line-height` to whole px | keep nome |
| report-cover-page | 36% / 166pt | page 2's grid tracks are sized at the cover page's width | CD47, large feature |
| letter-block | 10% / 431pt | one word that fits Chrome's line by 0.5pt wraps in nome: Chrome's text is about 0.2% narrower | noise |
| report-figures | 6% / 431pt | the same, one word (its captions were CD42) | noise |
| catalog-grid-cards | 3% / 22pt | the same, "USB-" by 0.13pt (its prices were CD44) | noise |
| invoice-grid-totals | 11% / 3pt | Chrome draws the euro from a system face though the bundled face maps it (`hb-shape` agrees with nome) | noise |
| doc-code-blocks | 2% / 50pt | Chrome culls glyphs clipped by `overflow: auto`, so extraction differs | noise |

No document is unsupported. Every keep-nome entry cites the spec it follows,
and nothing was changed towards Chrome.

### Where P8.9 stands

The re-run is closed: every document left in the normalised geometry tier is
keep nome, noise, or CD47. Open: **CD47**, pages of different widths in one
flow (flex/grid tracks and their text per page frame; a large feature,
recorded as a ROADMAP step), and **CD48**, the balanced column height under
`orphans: 1` (0 documents as authored). The old residues are all explained:
report-cover-page's page-2 rewrap is CD47, newsletter-email-style was CD45,
not `line-height: normal`.
