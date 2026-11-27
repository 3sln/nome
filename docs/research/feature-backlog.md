# Feature backlog after D1293: ranked batches

Written 2026-11-17, after D1293, when the user resumed the feature roadmap.
This note covers the remaining **feature and correctness** work, ranked and
deduplicated. It groups the work into batches of 3–6 items, each sized for one
implementer session. ROADMAP's "Next feature batches" section points here, and
the decision row is D1295.

**Out of scope.** Performance belongs to track CP, which has its own planned
revisit. Release publication waits on the user (PR.F). AcroForms is being built
concurrently. Track HK, the host-to-kin migration (HK.6's `style` sheets), is
refactoring, not features. Masonry stays out of scope, as SPEC says.

## How this was ranked

Items are ranked by their effect on real documents, judged against SPEC §1.3's
positioning: many small and medium documents (invoices, receipts, reports,
labels, letters), deterministic output, no browser.

**Losing content outranks wrong geometry, and wrong geometry outranks a missing
nicety.** The evidence came from five sources:

- **The chromediff corpus is closed.** `docs/research/chromediff.md` (D1284)
  leaves only CD47 and CD48 open. Every other difference is keep-nome or noise.
  That corpus is mostly one- and two-page documents, so it rarely tests a box
  taller than a page.
- **The WPT residues are not feature gaps.** `docs/conformance.md` lists 6
  known differences: transport, rasterizer artefacts, and `column-height` (a
  css-multicol-2 draft property).
- **Acceptance passes 72/72.**
- **New probes were run for this note.** They used a Go driver built
  2026-11-17 from a near-HEAD tree (`.cache/driver/6ef7d793…/driver-go`,
  `--stage=render`). The probe documents are template idioms: a two-column
  flex resume, a `min-height:100vh` column wrapper, a long notes cell, a
  Google-Fonts-style variable face, and others. The findings are below.
- **CSS print frameworks.** The features that WeasyPrint, Prince and Paged.js
  document and that invoice and report templates use: attachments and
  PDF/A-3 (WeasyPrint's Factur-X sample), multi-language hyphenation, CMYK,
  page floats (Prince), and variable web fonts (Google Fonts serves variable
  files for Inter, Roboto Flex, Montserrat and others).

### Probe findings (new evidence)

The table compares nome's rendering with Chrome, Prince or WeasyPrint.

| Probe | nome | Expected |
|---|---|---|
| A flex `nowrap` row, sidebar plus a 1,440-word main column (A5) | 1 page, 325 of 1,440 words; the rest is **lost** | all words, 5 pages (Chrome splits the items in parallel) |
| `display:flex; flex-direction:column; min-height:100vh` wrapper (sticky-footer pattern) | 1 page, 325 words, the rest **lost** | 5 pages |
| Grid `120px 1fr` with one tall item | 1 page, 278 words, the rest **lost** | split inside the row |
| A table row whose cell is taller than the page | 1 page, 324 words, the rest **lost** | the row splits (Chrome, Prince, WeasyPrint) |
| A float taller than the page | 1 page, the rest **lost** | the float fragments |
| Plain block, same text | 5 pages, 1,440 words | correct |
| Variable TrueType face, `@font-face{font-weight:1 1000}`, weights 200/900 and `font-variation-settings:'wght' 900` | all three runs have identical advances: **default instance only** | three different weights |
| CJK, Arabic and Devanagari text with bundled fonts | **blank, with no diagnostic** (text extracts, no ink) | tofu or fallback, at least a warning |
| `<img>` GIF and JP2 | **no image emitted** (PNG beside them is emitted; fixed in D1309) | images; `docs/css-support.md` claims GIF/JP2 input |
| `column-rule: 2px dashed` | no rule | a dashed rule |
| `list-style: inside` | marker stays outside (declaration dropped, parking lot D552) | marker inside |
| `li::marker{color:red}` | black marker | red |
| `@container (min-width:300px)` on a 100px container | rule applies (P2.19 [!]; fixed in D1323) | rule does not apply |
| `-webkit-line-clamp: 2` | 4 lines (fixed in D1321 on a vertical `-webkit-box`) | 2 lines |
| `filter: blur(4px)`, `backdrop-filter` | sharp box, nothing | blurred |
| `p::first-letter{initial-letter:3}` | coloured letter, no drop cap | 3-line drop cap |
| `writing-mode: vertical-rl` / `sideways-lr` on `th` | laid out horizontally | rotated header |
| `clear:both` on a container whose only float is its own child | container pushed down by the float's height (parking lot, D1165) | no clearance |
| Nested multicol, float inside a multicol | plausible on one page | needs a fixture and a Chrome check |
| Implicitly blockified flex `span` items | sized as blocks | the parking-lot entry looks stale; needs a fixture |

The five truncation rows share a cause. Each is a box nome treats as
monolithic, or as an atomic row, that is taller than its page. css-break-3 §4.4
allows a user agent to "break anywhere in order to avoid losing content" and
even to "fragment the contents of monolithic elements by slicing". nome instead
drops everything past the page edge. No gate saw it because no assertion checks
that the source's text reaches the PDF (P8.1's general fragment assertions).

## Ranked batches

Sizes: **S** is under a day, **M** is one to three days, and **L** is a session
or more. "Deps" names what must land first.

### B1 — Content that crosses a page is never lost (rows)

**Done in D1296.** `bb textcomplete` (items 1), slicing (2), and split table,
grid and one-line flex rows (3–5). The guard found no inventory document losing
text to a tall row; the losses it did find (content past the right edge, two
over-wide chromediff layouts, positioned boxes below page one, tall floats) are
appended to B2.

This batch lands first. It is the only class of bug that silently deletes
customer text, and long notes or description cells in invoices and reports hit
it.

1. **Content-conservation assertion** (P8.1). A gate check: every source
   text character in the cascade's rendered set reaches the PDF's text, in
   order, across the chromediff, acceptance and render corpora and a new
   "tall box" corpus. This is the first of TESTING.md's general fragment
   assertions.
   - Spec: css-break-3 §4.4.
   - Evidence: it would have caught all five truncation probes.
   - Size: S–M. Deps: none.
2. **Last-resort slicing of an overflowing monolithic box**. Where a box that
   nome will not break is taller than the page, slice it (paint the remainder
   on following pages with `box-decoration-break` behaviour) instead of
   dropping it.
   - Spec: css-break-3 §4.4 ("may also fragment … monolithic elements by
     slicing").
   - Evidence: a universal no-loss fallback for every case below and for
     tall images.
   - Size: M. Deps: item 1 to measure it.
3. **Table rows taller than a page split per cell**, as a parallel flow per
   cell, with row backgrounds and borders sliced.
   - Spec: CSS 2.1 §17 with css-break-3 §2.1/§4.4; css-tables-3's
     fragmentation section.
   - Evidence: the probe; D1128 made rows atomic. Long product descriptions,
     terms cells and report narrative cells are common.
   - Size: M–L. Deps: D1218's parallel-flow machinery.
4. **Grid rows break inside an item**: the items of one row continue in
   parallel.
   - Spec: css-grid-2 §13; css-break-3 §2.1.
   - Evidence: the probe (sidebar and content grid layouts, 278 of 1,440
     words kept).
   - Size: M. Deps: item 3's per-item tokens, and D999's window.
5. **A `nowrap` flex row's items fragment in parallel**, which undoes the
   "monolithic by decision" leaf for one-line rows.
   - Spec: css-flexbox-1 §10 rules; the D693 layout decision.
   - Evidence: the probe; two-column resumes and reports.
   - Size: M. Deps: item 4.

### B2 — Content that crosses a page is never lost (flows)

**Mostly done in D1298.** Items 6 (single-line, unreversed columns), 7 and 9,
and from D1296's guard: invoice-bootstrap (a flexed item's percentage `width`
was taken of the container again), fixedpos-001 (absolute boxes of the initial
containing block now make their pages), and a cause the guard had filed as
"past the right edge": a child that broke but whose fragment still overflowed
the page (a respec `<section>` whose flex `.header-wrapper` met the page's
foot) drew its heading below the page in png-3 and a dozen spec documents; it
now moves whole. Content wider than the page area is the page's clip (CSS 2.1
13.2.3), not a layout error: the wide `<pre>` lines and `nowrap` tables are laid
out as Chrome lays them out. Left: report-cover-page (flex and grid widths are
resolved once against the widest named page's area, `projloop`'s `pwidth`, and
`fg-rewidth` keeps them on narrower pages; per-page widths belong with B10),
a column whose first item cannot break (still sliced), item 10, and spanned
bands (sliced). D1349 did item 8 (`wrap-reverse` rows break between their
lines, each fragment its own stack) and the wrapping and reversed columns
(`column-reverse` in visual order, per-page stacks of lines for a wrapping
column with a height); it found a multi-line row's line taller than a page
sliced out of order (parking lot).

Added by D1296's guard (`test/textcomplete/known.json` names each input):
content drawn past the page's right edge is lost (wide `<pre>` in the WPT/spec
inputs, chromediff `table-wide`); chromediff `invoice-bootstrap` lays a nested
`.col{flex:1 0 0%}` row out too wide and `report-cover-page` its
`repeat(3,1fr)` grid; `fixedpos-001-print-ref`'s `bottom:-100vh` boxes create
no further pages; a band of spanned table or grid rows taller than a page is
sliced rather than split.

6. **Column flex containers fragment between and inside items**
   (`lx-across-items`).
   - Spec: css-flexbox-1 §10.
   - Evidence: the probe. `body > .wrapper {display:flex; flex-direction:
     column; min-height:100vh}` (the sticky footer) puts the whole document in
     one monolithic box.
   - Size: M–L. Deps: B1 items 1–2.
7. **Floats taller than a page fragment** (parking lot "Floats split across
   pages"), with per-float break tokens and bands per placement.
   - Spec: CSS 2.1 §9.5; css-break-3 §4.4.
   - Evidence: the probe; float-based two-column letters and newsletters.
   - Size: M–L. Deps: B1 item 1.
8. **`wrap-reverse` flex rows** break between lines; they are still
   monolithic by decision.
   - Spec: css-flexbox-1 §10.
   - Evidence: rare.
   - Size: S. Deps: D1002.
9. **An inline-block inside an inline footnote no longer breaches the
   100,000-page limit** (P8.1 leaf, before D1223). Place `footpara`'s atomics
   after inline-blocks as D1223 does.
   - Spec: css-gcpm-3 §2 (`footnote-display`).
   - Evidence: a hard failure on valid input.
   - Size: S–M. Deps: none.
10. **Text form controls inside inline-block, flex and grid items** match the
    block case (P8.1 leaf): centring off by 1.4–2.6px, `height:auto` sizing,
    an empty control's `height`, checkbox baseline.
    - Spec: HTML §15.5; CSS 2.1 §10.8.
    - Evidence: forms corpus.
    - Size: S–M. Deps: none.

### B3 — Fonts that modern templates load

11. **Variable font instancing**. Read `fvar`/`avar`/`gvar`/`HVAR` (and
    `MVAR` metrics). Map `font-weight`/`font-stretch`/`font-style` and
    `font-variation-settings` to axis coordinates. Shape and measure at the
    instance, and embed an instanced `glyf` subset, so the PDF needs no
    variation support. CFF2 comes later.
    - Spec: CSS Fonts 4 (`font-variation-settings`, range descriptors in
      `@font-face`); OpenType 1.9 variations.
    - Evidence: the probe gave identical advances at 200 and 900. Google
      Fonts' Inter, Roboto Flex, Montserrat, Open Sans and others are
      variable, so their bold prints as regular. P2.21c's [!] leaf.
    - Size: L. Deps: a variable test font. fontTools is not installed, but
      an OFL variable font (for example Inter or Roboto Flex, OFL-1.1) can
      be vendored under `test/fonts` with its notice.
12. **Missing-glyph diagnostic**. When no face, bundled or authored, covers a
    character, report a named, countable warning through every binding, and
    draw `.notdef` visibly (tofu) instead of blank ink.
    - Spec: css-fonts-4 §5 (the last-resort font).
    - Evidence: the probe; CJK, Arabic and Devanagari vanish silently.
    - Size: S–M. Deps: none.
13. **Verify and pin `font-synthesis`** (synthetic bold and oblique) when a
    family lacks the face. Add engine rows; fix if absent.
    - Spec: css-fonts-4 `font-synthesis`.
    - Evidence: single-face corporate fonts.
    - Size: S. Deps: none.

### B4 — E-invoicing and PDF output that invoices need

DONE (D1300): items 14-18. Attachments are a config call in every binding,
not resolver-fetched; `<a rel=attachment>` is not done. Encryption derives its
keys from the hosts' CSPRNG seed and the file identifier (the D row states
it); the wasm binding refuses it for want of a random source. veraPDF and
Mustang validate the output (PDF/A-1/2/3, Factur-X EN 16931); veraPDF also
found link annotations without `/Contents` under PDF/UA, pre-existing.

Coordinate catalogue and writer changes with the concurrent AcroForms work.

14. **PDF/A-3 associated files: Factur-X / ZUGFeRD hybrid invoices**.
    Embedder-supplied files go into `/EmbeddedFiles` and `/AF` with
    `AFRelationship`, plus the Factur-X XMP extension schema (profile,
    document type, file name).
    - Spec: ISO 19005-3 (embedded files); ISO 32000-1 §7.11 (file
      specifications); Factur-X 1.0 / ZUGFeRD 2.x.
    - Evidence: EU e-invoicing (Germany B2B from 2025, France from 2026)
      makes this a requirement for the main workload. WeasyPrint documents a
      Factur-X recipe. P6.7's combine algebra already has the
      embedded-file row.
    - Size: M. Deps: D1122's XMP writer.
15. **Generic attachments API** (and optionally `<link rel=attachment>` /
    `<a rel=attachment>`, as WeasyPrint does). The bytes come through the
    resolver and are bounded by `docs/limits.md`.
    - Spec: ISO 32000-1 §7.11.4, §12.5.6.15.
    - Evidence: statements with CSV exports.
    - Size: S–M. Deps: item 14 shares the writer.
16. **Encryption and permissions**: AES-256 (PDF 2.0, R6) with user and owner
    passwords and permission bits. Determinism comes from deriving the IV and
    file key from the document ID and the embedder's seed, a choice the D row
    must state.
    - Spec: ISO 32000-1 §7.6 and ISO 32000-2 §7.6.
    - Evidence: bank and payroll statements are routinely password-protected.
      Open in P5.3.
    - Size: M. Deps: none. The licence is the algorithm only; AES and
      SHA-256 must be written in kin.
17. **Cross-reference and object streams for untagged output**. D1121 did this
    for the tagged structure only.
    - Spec: ISO 32000-1 §7.5.7–7.5.8.
    - Evidence: smaller small documents.
    - Size: S. Deps: D1121.
18. **PDF/A-1 CIDSet inventory** (P6.7).
    - Spec: ISO 19005-1; PDF Association TechNote 0010.
    - Evidence: PDF/A-1 claims are refused today.
    - Size: S. Deps: none.

### B5 — Small cascade and paint correctness

Done (D1303-D1308; see ROADMAP's decisions log). Item 23 had already landed in D860.

These are six independent S items. Each is a "missing style" users notice.

19. **`list-style: inside` is dropped**: `<custom-ident>` must exclude the
    keywords valid beside it (parking lot D552).
    - Spec: css-values-4 §4.2; css-lists-3 `list-style`.
    - Evidence: the probe.
20. **`::marker` colour and font**: verify the cascade reaches the marker's
    paint; fix.
    - Spec: css-lists-3 §3.1; css-pseudo-4 `::marker`.
    - Evidence: the probe gave a black marker.
21. **Parent clearance ignores the container's own descendant floats**
    (parking lot, D1165).
    - Spec: CSS 2.1 §9.5.2.
    - Evidence: the probe; clearfix-era templates.
22. **`column-rule` non-solid styles** (dashed, dotted, double, groove and
    the rest) through `nome.border`'s runs.
    - Spec: css-multicol-1 §4.4.
    - Evidence: the probe; newsletters.
23. **A shadow sheet's rules are scoped to its tree** (parking lot).
    - Spec: css-scoping-1 §3.
    - Evidence: Stage 0 expanders emit declarative shadow roots, so an
      adopter's component CSS leaks to the whole document.
24. **`revert` on a pseudo-element rolls back** (parking lot).
    - Spec: css-cascade-4 §7.3.
    - Evidence: the engine row pins the wrong answer.

### B6 — Images and watermarks

**Done (D1309-D1313):** items 25-27, item 28's gradient and vector page layers,
and D1302's `figure` role finding. Still open: margin boxes' background images,
page backgrounds in vertical writing modes, page images in the host
`DisplayList` API, `image-orientation: none`, and EXIF in PNG/WebP.

25. **GIF and JPEG 2000 production callers**: `rp-image` recognition and
    `ef-image-row` emission (P5.6). `nome.gif` and `nome.jp2` already pass
    their module gates. Fix `docs/css-support.md`'s GIF/JP2 claim in the same
    commit.
    - Spec: SPEC §2.3.
    - Evidence: the probe emitted no image; GIF logos persist in legacy
      invoice templates.
    - Size: S–M. Deps: none.
26. **JPEG EXIF orientation**: `image-orientation: from-image`, the initial
    value. Rotate or flip the placed image, with intrinsic sizes swapped.
    - Spec: css-images-3 `image-orientation`.
    - Evidence: phone photos in inspection and expense reports print
      sideways. Neither `image-orientation` nor the EXIF Orientation tag is
      read in kin.
    - Size: S–M. Deps: none.
27. **`background-attachment: fixed` as page-anchored**: a fixed root
    background repeats on every page relative to the page box, and is
    "DRAFT"/"PAID" watermark territory. nome has no `background-attachment`
    property at all (P8.9 CD29 note).
    - Spec: css-backgrounds-3 `background-attachment`; css-page-3 §3.1.
    - Evidence: the WeasyPrint and Prince semantics.
    - Size: M. Deps: D1246/D1265 page backgrounds.
28. **Margin boxes' background images, gradient page layers and vector page
    images** (the CD29 "not done, recorded" list).
    - Spec: css-page-3 §3.1, §4.
    - Size: S–M. Deps: item 27.

### B7 — Framework CSS that is now common

**Done (D1319-D1323):** items 29-32 -- container size queries against the last
layout with inline-size containment (D1323), `line-clamp` and the
`-webkit-line-clamp` idiom (D1321), a column subgrid (D1322), implicit tracks
before line 1 with cycled `grid-auto-*` (D1320) -- and `bb identity`'s capped
runs (D1319). Still open: container units (`cqw`...), `inline-size`/
`block-size` features and `style()` queries, block-size containment, clamping
across descendant blocks, `subgrid` rows and a subgrid's own line names.

29. **`@container` evaluated**: size containers from layout, re-cascading
    through the fixpoint; container units (`cqw`, `cqh`, `cqi`, `cqb`) after
    that (P2.19 [!]).
    - Spec: css-conditional-5 container queries; css-contain-3.
    - Evidence: the probe applied the rule. Tailwind v4's `@container`
      variants make every breakpoint apply at once today.
    - Size: M–L. Deps: P3.18's fixpoint.
30. **`line-clamp` / `-webkit-line-clamp`** with ellipsis.
    - Spec: css-overflow-4 `line-clamp`.
    - Evidence: the probe; catalogue cards.
    - Size: M. Deps: D1172's ellipsis.
31. **Subgrid on the page**: parse `subgrid` and give `nome.subgrid` a caller,
    one axis first (P4.4).
    - Spec: css-grid-2 §9.
    - Evidence: card grids with aligned footers.
    - Size: M. Deps: none.
32. **Implicit tracks before line 1** (P4.3 leaf).
    - Spec: css-grid-2 §8.3.1/§8.4.
    - Size: S. Deps: none.

### B8 — Multicol leftovers

**Mostly done in D1316-D1318.** Items 33-36 landed (the avoid retreat into
the child before a refused break, and a block's own `avoid` kept in break
propagation; overflow columns, consumed heights and column breaks past the
count; CD48 closed; nested multicol, absolute boxes, floats and page
footnotes in columns as fixtures). Item 37's policy is decided (SPEC 12.2);
column-scoped footnotes themselves are not built.

33. **`break-*: avoid`, `avoid-column` and `avoid-page` between multicol
    children**: class-A avoid weighting in the column fill.
    - Spec: css-break-3 §3.2, §4.4.
    - Size: M. Deps: none.
34. **Overflow columns**: content past `column-count` in a constrained-height
    container makes further columns instead of spilling down (the probe
    overflowed column 2).
    - Spec: css-multicol-1 §8.1–8.2.
    - Size: M. Deps: none.
35. **CD48**: the balanced height search with `orphans: 1` is not monotone,
    so search the legal heights.
    - Spec: css-multicol-1 §7.1.
    - Size: S–M. Deps: none.
36. **Nested multicol, and floats and abspos inside columns**: write fixtures
    and Chrome checks, then fix what they show (the probes look plausible).
    - Spec: css-multicol-1 §2, §8.
    - Size: S–M. Deps: none.
37. **Column-scoped footnotes** (`float: -nome-column-footnote`, P6.8). Decide
    whether a note that does not fit goes to the next column or the next page.
    - Spec: SPEC §12.2.
    - Size: M. Deps: item 33.

### B9 — International text

38. **Add-on font packs**: Arabic, Hebrew, Devanagari, Bengali, Thai and CJK
    (SC/TC/JP/KR), from Noto (OFL-1.1). They are separate packages and
    `nome-font:` catalogues, opt-in, pinned by SHA-256 like
    `release/fonts.edn`, with the size budget measured. A CJK pack may need
    subsetting per region. docs/fonts.md: "does not promise CJK, Arabic,
    Indic".
    - Evidence: the probe; international invoices.
    - Size: M. Deps: B3 item 12. Fonts are in the release packaging (PR
      track), but not publication.
39. **Indic and USE shapers**: syllable segmentation and reordering (P3.9d).
    The packs also unblock Syriac and the Telugu/Thai/Tibetan `sh-ccc` rows
    that wait on a font.
    - Spec: the OpenType Indic and USE shaping specifications.
    - Size: L. Deps: item 38.
40. **Vertical CJK glyphs**: `vert`/`vrt2`, `text-orientation: mixed|upright`,
    `VORG`/`vmtx`, `text-combine-upright`, and the "caller that sets text
    vertically" (P5.5 leaf).
    - Spec: css-writing-modes-4 §5, §9.
    - Size: M–L. Deps: item 38.
41. **`writing-mode` on table cells and other non-root boxes**: vertical and
    sideways Latin headers (the probe ignored it).
    - Spec: css-writing-modes-4 §3, §7 (orthogonal flows).
    - Evidence: rotated column headers in reports.
    - Size: M. Deps: none for Latin.
42. **Hyphenation dictionaries beyond en_US**: de, fr, es, it, nl, pt, sv and
    da, from hyph-utf8 patterns. Audit each licence: prefer MIT or BSD files,
    allow LPPL as data with its notice, and avoid GPL-only LibreOffice
    dictionaries. Add language-aware case folding (Turkish dotless i, German
    ß) and non-standard `/` patterns (P3.12), then `-nome-hyphenate-patterns`
    (P6.8).
    - Spec: css-text-3 §5.4.
    - Evidence: German and Dutch compounds in narrow invoice columns.
    - Size: M. Deps: a licence review recorded in the D row.

### B10 — Pages of different widths in one flow

43. **CD47**: flex and grid tracks, and the text inside them, are sized per
    page frame in `fg-rewidth`.
    - Spec: css-page-3 §8.
    - Evidence: report-cover-page (`margin:0` cover, then an A4 grid).
    - Size: L. Deps: D1144.
44. **Table and multicol tracks per page frame**: D1144 names both as not
    inferred.
    - Size: M. Deps: item 43.
45. **§5.1 percentage-based progress across pages of different sizes**
    (P3.16 leaf).
    - Spec: css-break-3 §5.1.
    - Size: S–M. Deps: item 43.
46. **Oscillation audit** (P3.18 "What actually oscillates"): footnotes plus
    per-page geometry plus `:left`/`:right` size flips, each with fixtures.
    - Size: S. Deps: items 43–45.

### B11 — A raster backend in kin

D1338 covers item 47 and D1341 covers item 48. D1343 implements CSS
`blur()` in item 49 and `backdrop-filter` in item 50 at 96 dpi.
D1344 exposes the PNG option in item 51 across all bindings.
SVG filter graphs, including the SVG `feGaussianBlur` primitive, remain
open under P5.10.

47. **Display-list walker into `nome.surface`**: `dl-fill`, `dl-glyphs`,
    clips and groups, with `su-group` at the group's alpha (P5.14b leaf,
    parking lot "No backend rasterises the display list").
    - Size: L. Deps: none.
48. **Hermetic reftests**: `bb reftest` and `bb wpt` compare kin rasters,
    four hosts byte-identical, which removes the per-OS Poppler pin and its
    rasterizer artefacts. Keep Poppler as a second oracle.
    - Size: M. Deps: item 47.
49. **`blur()` and SVG `feGaussianBlur`**, by rasterizing the filtered group to
    an image XObject at a declared resolution.
    - Spec: filter-effects-1 §13.1, §15.
    - Size: M. Deps: item 47.
50. **`backdrop-filter`**: rasterize the backdrop region under the element.
    - Spec: filter-effects-2.
    - Size: M. Deps: item 49.
51. **PNG page output** for thumbnails and label printers.
    - Size: S–M. Deps: item 47.

### B12 — Print typography extras

D1328 covers the horizontal alphabetic `::first-letter` path in item 52, including
raised and dropped initials and following-line exclusions within the paragraph.

**Implemented in D1325.** Item 55 covers literal and named strings, generated
text sources, counters and attributes. Item 54 covers the paragraph's inherited
minimum word and side lengths for automatic hyphenation outside float bands.
D1330 integrates the block edges and snap thresholds in item 53, with
automatic deferral across pages or columns. D1332 completes the listed
hyphenation controls in item 54, including explicit soft hyphens, inline
runs and lines beside floats. D1334 adds quote depth, leader patterns,
local `target-text()` and image alternatives to bookmark labels in item 55.
D1362 builds item 56 and adds in-document target counters to item 55's
bookmark labels. Authored `float-defer`, a target's page counter in a
bookmark label, and `initial-letter` beyond horizontal alphabetic
`::first-letter` (vertical modes, `initial-letter-align`,
`initial-letter-wrap`) remain open.

52. **`initial-letter`** drop caps.
    - Spec: css-inline-3 initial letters.
    - Evidence: the probe gave no drop cap; newsletters and reports.
    - Size: M. Deps: D1260.
53. **Page floats laid out** (P4.10): `float: top|bottom` with
    `float-reference: page|column` and `float-defer`. Give `nome.pagefloat` a
    caller, and add the fragmentation container (§8 step 3).
    - Spec: css-page-floats-3.
    - Evidence: Prince users place figures this way.
    - Size: L. Deps: B8.
54. **`hyphenate-character`, `hyphenate-limit-chars`, `hyphenate-limit-lines`
    and `hyphenate-limit-zone`** (D1325, D1332).
    - Spec: css-text-4.
    - Size: S. Deps: none.
55. **Bookmark labels from `content()`, counters and `attr()`** (P5.12).
    - Spec: css-content-3, css-gcpm-3.
    - Size: S. Deps: none.
56. **`-nome-caption-page`** (P6.8, D1362): Prince's `caption-page` for a
    table broken across fragments.
    - Size: M. Deps: table fragmentation (P4.7), not item 53.

### B13 — Output formats, colour and imposition

57. **SVG output** (P5.15): one SVG per page over the display list.
    - Evidence: previews in web and wasm embedders.
    - Size: L. Deps: none. It shares glyph-outline needs with B11.
58. **CMYK**: `device-cmyk()` emitted as DeviceCMYK, and a PDF/X output
    intent and profile.
    - Spec: css-color-5 `device-cmyk()`; ISO 15930.
    - Evidence: print-shop labels and brochures (Prince parity).
    - Size: M–L. Deps: P5.7.
59. **PrinterMark annotations, quarto and octavo signatures, and
    `page-orientation` composed with a sheet** (P6.6).
    - Spec: ISO 32000-1 §14.11.3.
    - Size: S–M each. Deps: D1199.
60. **Rendering intents, non-isolated and knock-out groups, and `/TR`**
    (P5.7 leaves).
    - Size: S–M. Deps: item 58.

### Unbatched tail (low impact for the positioning)

The following stay parked until a corpus asks for them:

- 3D `perspective` and `preserve-3d` (P5.9);
- `visibility: collapse` (P4.1, P4.5);
- `wrap-flow` and `float-offset` (P4.10);
- the mask border (css-masking-1 §8);
- the remaining SVG filter primitives (`feTurbulence`, `feDisplacementMap`,
  `feImage`);
- SVG `textPath`, SVG fonts and SVG 2 flowed text;
- `@-nome-pdf` and `-nome-pdf-role` parsing (P6.8);
- `lang` to an OT LangSys (S4);
- vertical table painting;
- nested `image-set()`;
- the CFF leaves refused by name (`seac`, CID-keyed, arithmetic operators);
- `<select>`'s UA blocks gated on `appearance`;
- Knuth–Plass as an opt-in;
- veraPDF as an oracle, which waits on the profile-licence question.

## Stale ROADMAP checkboxes found

Ticked in the same commit (unambiguous):

- **P5.17 SVG input + MathML** `[ ]` → `[x]`. Every slice landed:
  D1146–D1158, plus the mask slice D1166. Its parked remainder is the tail
  above.
- **P8.9's "D1266 decomposition"** `[ ]` → `[x]`. CD30–CD41 were fixed in
  D1267–D1277; CD33 is keep-nome.
- **P8.9** `[ ]` → `[~]`. Only CD47 and CD48 are open (D1284).
- **P8.1** `[ ]` → `[~]`. D1131 and D1205 landed; the general fragment
  assertions are open.
- **P2.21a `local()` to a `FontSource`** `[!]` → `[x]` (D1196: `local()`
  resolves full and PostScript names with system sources on). Its parent,
  "`local()` to a `FontSource` and `url()` to a `Resource`", goes
  `[~]` → `[x]`.
- **P5.10 `mask-repeat`/`mask-position`/`mask-size`** and **"The masking
  itself"** `[ ]` → `[x]`. D1182 shares background sizing, position and
  repetition and emits native soft masks.
- **Parking lot**:
  - `column-span: all` is struck as done in D1259.
  - The deprecated system colours are struck as done in D1239.
  - "Resolved percentage padding reaches background areas" is struck: D1164
    did it, and its box-shadow remainder is D1174.

Flagged, not ticked (judgement needed):

- **P5.3 "Cross-reference streams and object streams"** `[ ]`: D1121 emits
  both for the tagged structure. Untagged files still use the classic table
  (B4 item 17). `[~]` would be accurate.
- **P3.18 "Per-page named geometry in the projection loop"** `[ ]`: largely
  done by D1144 and D1244. The remainder is CD47 (B10).
- **Parking lot "Inline flex children still need implicit blockification
  coverage"**: the probe blockifies correctly; close it once a fixture pins
  it.
- **Parking lot "Nested multicol" and "Floats … inside a multicol
  container"**: the probes render plausibly; close them, or keep the parts a
  fixture refutes (B8 item 36).
- **P2.17 `<select>`'s six [!]**: `appearance` is now in `kin/props.kin` and
  D1187 and D1262 render selects. Re-check whether the blocker still holds.
- **P8.2 prose "9/24"** reads as current, but the WPT rate is 18/24
  (`docs/conformance.md`).
- **`docs/css-support.md` "Images"** claimed GIF and JP2 input while
  neither was emitted. Fixed with B6 item 25 (D1309): both now reach the page,
  and the support row says how.
