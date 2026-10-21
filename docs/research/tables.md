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
repair decisions in `boxtree.kin`. The automatic width allocation remains
D323's documented algorithm, rather than a new approximation of Chrome.

`tablegrid` assigns slots to the repaired box tree. The first header and
footer are ordered around ordinary rows; additional header/footer groups
remain ordinary groups. HTML spans are bounded, rowspan zero extends to its
row-group end, and rowspans never cross row groups. Columns and column groups
supply their widths. Sparse records share the box model's existing grid-tail
pointer slot, with a distinct tag; documents without tables allocate no new
records and the fixed box-model stride does not grow.

`tablelayout` calls `tf-layout` or `ta-layout`, using intrinsic cell minima
and maxima, spans, caption minimum width and the containing block. Percentage
columns resolve against the available inner grid width. Fixed layout is used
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
Header/footer groups currently participate once in ordinary row order;
repeating their reserved frame is the next slice.


## Measurements

`bench/path10x/smalldocs.sh 200` before activation (200 invoices/letters):
394 pages, 4,654,925 bytes. Rust one-process CPU 1.0663s; Go one-process
wall 1.9549s and process CPU 2.140s. Interleaved per-process totals: Chrome
17.170 CPU seconds (80ms median/document), Go 1.020s (10ms median); Rust was
below the per-process timer's resolution. These single samples establish the
requested direct-script baseline; repeated interleaved before/after CPU
samples are needed for a performance conclusion.

## Bounds and remaining leaves

In the activation slice, 423 documents with no actual table-grid boxes
(all tracked HTML, render fixtures, seven bench-book sizes and 100 small
letters) match the frozen pre-change Go driver byte for byte in all four
hosts. The other 146 baseline cases contain real table grids, including 100
small invoices; their geometry is intentionally affected. Classification
uses the driver's box-tree output, not a source-text search.

Visibility collapse, vertical-writing-mode table painting and cyclic
percentage constraints are separate leaves. The conflict collector currently
visits grid edges and the table objects for each edge; wide sparse tables
and very large reports need an indexed collector before claiming scalable
behaviour at the configured million-node bound. No host layout or painting
algorithm is added.
