# Production tables

## Survey and baseline (D1126)

The existing `tablefix`, `tableauto`, `tableborder` and `tablepage` gates
proved their isolated algorithms. None had a production caller. The repaired
box tree already supplied wrappers, captions, row groups and anonymous table
objects; ordinary block layout then stacked every cell down the page.

The pre-change driver is frozen at `/tmp/nome-tables-before`, built from
07f2509c. `test/driver/render/table-invoice.html` has 36 body rows, a header,
three totals rows, a caption, five percentage columns, a rowspan and colspans,
right-aligned amounts, padding and collapsed borders. Its original output is
ten pages. Engine assertions recorded the first two cells as
`0:0,16187,34304,1855` and `0:0,18042,34304,1855` (page:x,y,width,height,
64 LayoutUnits per pixel): both 536px wide, one below the other. The baseline
assertions passed before activation. The driver PDF was rasterized and
inspected: even the five column headings were stacked vertically.

The second fixture, `table-report.html`, has 150 body rows, fixed layout,
separate borders with unequal horizontal/vertical spacing and a bottom
caption. Both fixtures are compared as complete PDFs across Go, Rust, Java
and C# by `bb driver`, including tagged output and the independent structure
validator.

## Grid integration

Normative sources: [CSS 2.1 chapter 17](https://www.w3.org/TR/CSS21/tables.html),
vendored as `test/tables/css2-tables.html`, and the existing CSS Tables 3 box
repair decisions in `boxtree.kin`. D1132 replaces production automatic width distribution with the sizing
guesses and excess priorities in css-tables-3 §3.9.3, permitted by CSS 2.1
§17.5.2.2. The historical D323 solver remains an independently gated module.

`tablegrid` assigns slots to the repaired box tree. The first header and
footer are ordered around ordinary rows; additional header/footer groups
remain ordinary groups. HTML spans are bounded, rowspan zero extends to its
row-group end, and rowspans never cross row groups. Columns and column groups
supply their widths. Sparse records share the box model's existing grid-tail
pointer slot, with a distinct tag; documents without tables allocate no new
records and the fixed box-model stride does not grow.

`tablelayout` calls `tf-layout` or `ta-browser`, using intrinsic cell minima
and maxima, spans, caption minimum width and the containing block. Percentage
columns retain their sizing class and resolve against the assignable width;
they do not become absolute min-content floors. Constrained length columns
and automatic columns retain their distinct growth priorities. Fixed layout is used
only with a definite table width and reads only its first row. Wrapper
margins surround captions and grid; its width is the table border-box width.
The grid's used cell widths feed a fresh text pass, so numeric text alignment
and line wrapping use the actual columns.

Row minima come from authored row height and single-row cells. Baseline cells
share a baseline; spanning-cell deficits are distributed over the crossed
rows. Cells stretch to their row/span; top, middle, bottom and baseline
alignment move their content independently of the cell background. A cell's
`vertical-align` must not also shift its own inline strut: an engine row
exposed that second interpretation and now pins `(60 - 20)/2 = 20px`.

The separate model counts spacing between columns and once at both ends.
For the fixed-layout engine row, `200 - 3*4 = 188px`; the two authored columns
start at 40 and 60px and each receives 44px of surplus, making 84 and 104px.
The 10px top caption and 6px vertical spacing put their tops at 16px.
Another row derives 25/35px rows from 20/30px single-row minima and a 60px
rowspan: the 10px deficit adds 5px to each row.

`tableedges` gathers table, column-group, column, row-group, row and cell
candidates and calls the existing conflict resolver. Hidden dominates;
width, style, origin and direction settle other conflicts. Spanning cells
suppress internal edges. Layout uses the winning half widths, including the
table's outer halves; collapsed tables have no padding. Paint retains the
winner's source colour and draws each segment once with the existing border
style painter. The 5px versus 3px shared-edge engine case and its hidden-edge
variant test the complete path.

Painting follows table, column groups, columns, row groups, rows, cells,
then borders. Row/column layers are clipped to cells, so separate-model gaps
retain the table background; background images keep their original lattice.
`empty-cells:hide` suppresses empty separate-cell background and borders.
D1128 corrects the initial slice's geometric-intersection coverage: spanning
cells belong to their originating row/column/group even beyond the donor's
rectangle. Hidden empty cells expose the table through all five upper layers.
Image positioning retains the donor's original area while the tile painting
area extends across the originating cell. Empty image tapes allocate no clip
commands. A production RTL engine row also pins the physical-column mapping
required by the resolver's direction tie-break.


## Pagination and repeating groups

D1128 connects `bl-table-window` to `tp-fragments`. Each call selects its
first row range against the actual remaining room and the page's full room;
the next call resumes with a row index. Rows crossed by a rowspan form an
atomic band. An oversized band is taken whole, preserving D325's progress
guarantee. Cell paragraphs are laid out without fragmentation; row-level
`break-inside:avoid` is therefore inherent, while orphans and widows never
count rows. Forced row boundaries honour page/spread values.

The five-row engine case has a 30px prefix and 10px caption before 40px rows
on 100px pages: one row on page one, then two and two. A one-child row-group
must not make row-index 1 look like a completed table. Its guard's mutation
initially survived; a domain law now specifically checks that token contract,
and the mutation is assertion RED. Further engine rows cover forced/spread
breaks, a 120px spanning band overflowing a 100px page, and rowspan zero
ending at its row group rather than occupying the footer.

The invoice's first cells now start at page 0, y=7904 (123.5px) rather than
moving the entire grid to page 1. The 36 body rows fit across three pages.
D1129 reserves the first header/footer groups' complete frame on every page.
Additional groups remain ordinary body groups. A 100px page with a 20px
header, 35px row and 20px footer takes one body row per page, not two.
Oversized frames still take one body band. Header/footer-only tables complete
once; a bottom caption follows only the final footer.

Nested repeated paragraphs reuse the first copy's line windows, matched by
box and fragment end token. Their later placements paint as layout artifacts
and do not add logical content or duplicate link annotations. The independent
qpdf validator checks one logical Table/THead/TBody/TFoot, all 40/154 TRs,
five column scopes, three spanning totals headers and the invoice's effective
rowspan. Effective spans and explicit/default TH scopes are Table attributes.
Explicit scope is retained; absent scope defaults to Column in a header group
and Row otherwise. Complex HTML auto/header-ID associations are not inferred.

Collapsed borders are resolved anew against each printed fragment's visible
rows. A repeated header meets that page's first body row; an absent previous
row cannot contribute a winning edge. Column boundaries are shared across
fragments, with equal interpolation only where every row spans the same
unobservable interior boundary. Engine rows pin both cases. An authored
minimum table height distributes surplus equally above row minima (CSS 2.1
17.5.3 deliberately leaves the distribution unspecified).


## Measurements

`bench/path10x/smalldocs.sh 200` before activation (200 invoices/letters):
394 pages, 4,654,925 bytes. Rust one-process CPU 1.0663s; Go one-process
wall 1.9549s and process CPU 2.140s. Interleaved per-process totals: Chrome
17.170 CPU seconds (80ms median/document), Go 1.020s (10ms median); Rust was
below the per-process timer's resolution. These single samples establish the
requested direct-script baseline; the repeated comparison below supplies
the performance evidence.

Final measurements use the same 200 deterministic documents and the same
vendored font. The repeated comparison builds `smalldocsgo.go` against each
frozen driver source tree, then alternates old/new order for one warm-up pair
and seven measured pairs. CPU is child user+system time; min and median are
reported separately from wall time. Mixed batches have 200 documents;
invoices-only and letters-only batches each have 100, retaining the original
even/odd seeds. The book comparison uses the 48-chapter driver's complete
render path, including serialization to its normal integer output. Its real
tables intentionally change layout, so that timing includes useful work
which the old production path omitted. No timing claim is inferred from a
single wall-clock sample on this shared machine.

The final `smalldocs.sh 200` run completes with 208 pages and 4,409,298
bytes, versus 394 pages and 4,654,925 bytes before activation. Rust
one-process CPU is 1.1495s. Go one-process wall time is 2.0723s and process
CPU is 2.270s. Per-process interleaved CPU totals are Chrome 16.680s and Go
1.030s; Rust's 0.020s total and zero median remain below useful per-process
timer resolution. Those are single direct-script samples, not paired claims.

Seven measured alternating pairs, CPU seconds:

| Workload | Before min | Before median | After min | After median | Median change |
| --- | ---: | ---: | ---: | ---: | ---: |
| 200 mixed documents | 2.068865 | 2.411330 | 2.266931 | 2.343471 | -2.8% |
| 100 invoices | 1.370592 | 1.465414 | 1.427064 | 1.491364 | +1.8% |
| 100 letters | 0.768488 | 0.872337 | 0.779397 | 0.846647 | -2.9% |
| 48-chapter book | 2.154533 | 2.183625 | 3.926693 | 4.004436 | +83.4% |

The invoice median rises 1.8% while replacing the stacked-cell output with
real grids; the invoice, letter and mixed ranges overlap. Letters retain
identical bytes. The table-heavy book has a clear 83.4% median CPU increase,
including newly implemented table painting; it is not a performance-neutral
change for that workload. Per-fragment model copying and empty background
clip construction remain useful painting optimization targets. These costs
must remain visible alongside the functional improvement.

`bb bench-doc 48 3` completes: 18,922 elements, 2,903,033 PDF bytes; best total
3.9133s (expand 0.1564s, resolve 0.0048s, project 1.7025s, emit 2.0267s).
Its profile assigns 39.1% of sampled CPU to projection and 41.1% to emission.
A one-run stage probe against the frozen pre-change source takes 2.1040s,
including 1.3718s projection and 0.5544s emission. The paired CPU table above
is the repeated comparison; these stage probes locate the extra work.

The first book profile exposed a whole-document column scan per table
fragment. Column fragments now walk only their table's children, retaining
nested column groups and source order. It also exposed appended model records
being mistaken for additional box rows by the margin-safety test. That disabled
bounded measurements and repeatedly measured the whole remaining book.
Pagination now uses the actual box count; a domain law guards metadata tails
and still rejects real negative margins. Collapsed-edge candidates are also
collected once per grid instead of scanning unrelated tables for every edge.
All three changes preserve layout semantics and have assertion-RED mutations.

## Bounds and remaining leaves

In the activation slice, 423 documents with no actual table-grid boxes
(all tracked HTML, render fixtures, seven bench-book sizes and 100 small
letters) match the frozen pre-change Go driver byte for byte in all four
hosts. The other 146 baseline cases contain real table grids, including 100
small invoices; their geometry is intentionally affected. Classification
uses the driver's box-tree output, not a source-text search.

The final comparison retains those 423 matches and excludes 148 documents
with real grids (the two new fixtures account for the increase). All seven
original benchmark books contain tables and intentionally change. Removing
their three tables per chapter gives seven additional documents, 3 through
192 chapters, whose complete PDFs match the pre-change driver in all four
hosts: 430 table-free document comparisons overall. The other render
fixtures and the 100 small letters are included in the original 423.
The root-break fixture and the table-free three-chapter book also match the
baseline as PDF/UA, PDF/A-2b/u/a, PDF/A-3b/u/a and combined PDF/A-2a+UA:
64 complete tagged/archival comparisons against the old Go driver across
all four new hosts.

Visibility collapse, vertical-writing-mode table painting and cyclic
percentage constraints are separate leaves. Candidate objects are collected once per grid; the conflict collector still
visits those objects for each grid edge; wide sparse tables
and very large reports need an indexed collector before claiming scalable
behaviour at the configured million-node bound. No host layout or painting
algorithm is added.

## Chrome comparison (D1129)

Headless Chrome 155 and nome render the identical fixtures and font with the
same CSS page size (600×760px, 32px margins). Chrome uses
`--headless --print-to-pdf --no-pdf-header-footer` with an isolated profile;
no stylesheet adjustments are needed. First-page invoice rasters were
inspected, including the rowspan and all three totals rows.

Both engines produce three invoice pages with 12, 13 and 11 body rows.
Both produce thirteen report pages: 11 body rows, eleven pages of 12 rows,
then 7. Every page has one heading and three totals rows. Raw PDF text
extraction verifies all 36 invoice items and all 150 report items exactly
once, and each caption once. The invoice's first and last page Description
and totals text have matching x coordinates to 0.00001pt. Nome's glyph ink
bounds are about 0.120pt lower; row and column alignment and page breaks
match in these fixtures. This comparison
does not replace the documented automatic sizing decisions or establish
complete browser parity for cyclic percentages or pathological sparse grids.

## Browser automatic width distribution (D1132)

[CSS Tables 3 §3.9.3](https://drafts.csswg.org/css-tables-3/#width-distribution)
provides four monotone sizing guesses: minima, preferred percentages,
preferred constrained lengths, and max-content. The production solver
interpolates adjacent guesses and gives excess first to unconstrained columns,
proportionally to max-content; zero-width columns, constrained columns and
percent columns follow the section's priority order. Cumulative proportional
boundaries conserve every LayoutUnit without multiplying full widths in i32.
Spanning content expands column measures in increasing span order.

Four production engine rows were cross-checked with Chrome 155. With a
200px table and content minima/maxima of 20/60px, columns are 50/150px.
With a constrained 40px column and a 20px automatic column they are 40/160px.
A 25% column with 20px content beside 60px content is 50/150px. Adding a
160px spanning cell over the 20/60px columns still gives 50/150px. The old
solver failed the first three rows before the fix. Its old unit assertion
that a constrained 100px column received half of a 200px surplus changes to
100/200px, because the automatic column takes that surplus (§3.9.3.2).

After the change, matched word origins in all twelve A acceptance documents
are within 0.2pt horizontally except for their separately tracked list markers.
The nine documents without another layout gap have explicit residual raster
allowances documented in `acceptance.md`; the other three remain red for the
list/image groups. Chrome references and authored acceptance inputs are intact.


## Performance follow-up (D1159, 2026-10-23)

The earlier remaining collector/painting costs are now addressed by stable
per-grid object and placement lists, spatial edge incidences, a reusable
fragment model, and local width refresh. Every post-feature PDF remains
byte-identical across the complete 726-input, four-host audit. The full-driver
48-chapter Go median CPU is 4.150 → 2.230 seconds; 192 chapters is
48.710 → 9.690. Rust is 2.555 → 1.325 and 31.040 → 5.810. These are ten
interleaved nome/Chrome repetitions per size. Named timers, index laws,
mutations and bounds are recorded in
[path-to-10x.md §12](path-to-10x.md#12-2026-10-23-table-regression-recovery-without-changing-a-pdf-d1159).
Large single-table clipping/width reductions and dense rows×columns edge
storage remain bounds; no million-node sparse-table scaling claim is added.

## Vertical tables, cell percentage heights and the edge collector (D1434, 2026-12-02)

**Vertical tables.** A table in a vertical writing mode was laid out in its
own mode but painted as though horizontal: `nome.tablepaint` read a
placement's physical point with its fragment's *logical* sizes, so row,
column and group backgrounds were clipped to rectangles of the cell's inline
size by its block size, and the collapsed-border lines and segments were
built on the wrong axes; `nome.tableedges` also read each candidate's
`border-top`/`-right`/`-bottom`/`-left` as block-start, inline-end, block-end
and inline-start whatever the mode. Now the grid lines are taken in the
table's logical frame (`tp-log`; the block offset is negated where blocks
run right to left) and each segment is turned back (`tp-phys`), clip
rectangles are physical (`tp-width`/`tp-height`), and a side is the physical
one the table's mode and used direction name (`te-physical`). A table whose
mode is perpendicular to its parent's was laid out in the parent's mode
altogether: its anonymous wrapper is now the orthogonal flow root
(`lo-orthogonal`), taking the table's mode, used direction and margins. Rows,
row groups, columns and column groups take the table's used direction
(`lo-table-dirs`; css-writing-modes-4 2.1 says `direction` does not apply to
them, WPT table-progression-* asserts it), and that is `ltr` under a
vertical `text-orientation: upright`.

**Percentage heights in cells.** css-tables-3 3.10.2: in a cell whose height
is not a length, a percentage-height child is `auto` if replaced or not a
scroll container (`visible`, `clip`, `hidden`), else 0px -- so its
`min-height`. WPT percentage-sizing-of-table-cell-007 passes with it.

**The indexed edge collector.** D1159 already indexes edge incidences
(`te-index`), so each edge visits only its own candidates. Measured again
with the Go driver built at 3d1dc510: a 1,500-row, 8-column table (12,000
cells, one text run each) renders in 18.17/18.65/16.48 s user CPU with
`border-collapse: collapse` and 16.91/16.70/15.67 s with `separate`
(alternating). Collapsed is 5-12% dearer at that size -- edge resolution and
per-edge segment painting together, both linear in the edges -- and the
whole table is dominated by what both models share, so a further index
would at most shave part of that margin; none is added and the margin is
parked unattributed.
