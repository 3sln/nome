# A deterministic work budget, the `nodes` default and the sibling memo (D1620, D1621)

B21 "stress: huge tables", ST5 and ST15. The owner's decisions (2026-12-10,
verbatim in ROADMAP B21 ST5): raise `nodes` for ~50,000-page single-table
reports and make sure nothing silently assumes the old bound; refuse runaway
work with a deterministic budget ("gas") charged at coarse grain only, with an
overhead within noise; calibrate it on the full inventory with generous
headroom; and show it refuses a super-linear path promptly.

## 1. The work budget (`work`, kind 14, `NOME_LIMIT_WORK`)

**What is charged, and where.** One number a page: the layout fragments the
page's layout pushed, every measure included. Layout already appends every
fragment it makes to one arena (`frags`, which a measure does not drop), so the
charge is that arena's length after the page less its length before
(`fr-count frags` - `mark`). Nothing is counted inside a layout loop: the
charge is one subtraction and one `lk-work-charge` call (i64 arithmetic, two
cells) per page.

- `rd-pages-step` (kin/round.kin), the page loop of every pagination without
  page-context rules: after `bl-layout-frame`, before the next page.
- `fl-run` (kin/footflow.kin), the page loop of a document with page rules
  (margin boxes, named pages, footnotes): after each trial layout of the main
  flow (`fl-layout` empties its arena first, so its length is that layout's
  fragments). Footnote bodies are measured once each and cached; they are not
  charged.

The gas lives in the pass's own state (`pst`: `rd-pst-gas`, two cells, and
`rd-pst-work`, the bound read once at `rd-pages-open` as `rd-pst-most` reads
`pages`). It is per pagination pass: a projection round lays the document out
again and starts at zero, and rounds are bounded by `rounds`. A page laid out
again after `rd-page-unwind`/`rd-page-rewind` keeps its gas spent (the unwind
restores every `pst` cell but those two), so a refit loop cannot hide work.

**The budget.** A pass is refused at the end of the first page whose gas exceeds

    work x (boxes + lk-work-base + lk-work-page x pages laid out)

with `lk-work-base` 4,096 and `lk-work-page` the tree-depth ceiling (256).
`boxes` is the box count (the layout's own size; DOM nodes are not in reach of
the page loop, and boxes track them). The base covers small documents whose
pages are mostly page and margin boxes; the page allowance covers a page laying
its open ancestors out again (one long paragraph over 20,000 pages pushes 3 a
page from 4 boxes; 100 nested blocks push ~102 a page). The refusal reports the
rate reached, `ceil(gas / size)`, against the bound: `the work limit is 8 and
this document reached 9. Raise it with NOME_LIMIT_WORK, ...`, the same in all
four hosts (`bb limits`).

**Default 8, calibrated.** An instrumented Go driver (a `println` in
`lk-work-charge`, scratch only) rendered every input of the four-host
byte-identity inventory (every tracked `test/**/*.html`, 200 small documents,
books 3-192, 100 SVG invoices: 1,833 inputs) and the stress inputs, with the
budget out of reach. All rendered (`data/d1620/calibration.tsv`). The highest
gas per unit of size in any pass:

| input | boxes | pages | max gas/size |
| --- | ---: | ---: | ---: |
| stress `split200` (60-row tables, 200 pages) | 189,491 | 201 | 0.46 |
| stress `sep-s8000` (8,000-row table, separate borders) | 223,233 | 360 | 0.46 |
| stress `sections100`, `s2000` (collapsed), `sep-s2000` | 55,865-94,377 | 62-103 | 0.44-0.46 |
| synthetic: 100 nested blocks over 138 pages | 103 | 138 | 0.36 |
| inventory: `test/driver/render/table-report.html` (the highest) | 1,852 | 13 | 0.18 |
| inventory: books 48 / 96 / 192 | 56,410-224,986 | | 0.14 |
| synthetic: 3,000 items under nine `nth` rules | 42,003 | 13 | 0.12 |
| synthetic: one 400,000-word paragraph, 522 pages | 4 | 522 | 0.01 |

Per box alone (no base, no page allowance) the tiny documents reach 5.08
(`test/textcomplete/tall-table-cell-text.html`: 61 fragments from 12 boxes),
which is what the base is for. The default of 8 is about 17 times the highest
rate measured (the stress tables) and 45 times the inventory's highest.

**Overhead** (Rust CLI, 1 thread, interleaved, CPU user+sys, before = main
b8f85500, after = this change with ST15; `data/d1620/perf.txt`). 60 small
documents: median 1.003 -> 1.002 s (0.998x). Book 24: 0.872 -> 0.859 s
(0.985x). The split stress input without its zebra rule (so ST15 does not
help it; 150 pages of 60-row tables): 6 rounds 1.025x, 10 rounds 1.014x
(min 1.008x); instructions retired 82.70/82.56 G before and 82.67/82.65 G
after, so the CPU difference is noise. All outputs byte-identical.

## 2. Promptness

The super-linear input is a table with a height of its own, which D1610 left
measuring every row on every page (its window needs the room the height
removes): the stress table with `height: 10px`. Gas a page grows with the
rows, so the pass crosses `work` x size after about 2 x `work` pages, whatever
the table's length. Rust CLI, 1 thread, CPU s (`data/d1620/prompt.txt`):

| input | linear (no height) | runaway, default `work` 8 | runaway, `work` 32 | runaway, no budget |
| --- | ---: | ---: | ---: | ---: |
| 2,000 rows (79 pages) | 1.91 | refused at 2.49 | | 5.45 |
| 20,000 rows (1,072 pages) | 17.54 | refused at 26.95 | refused at 70.26 | ~630 (est.) |

At 20,000 rows each runaway page costs ~0.83 s (the difference between the
two refusals over ~52 pages), so the full render would be ~630 s and `stage-ms`
(300 s) refuses it only when the projection stage ends. The budget refuses it
~9 s of layout after a linear table of the same size would have finished its
preparation. In Go (instrumented driver) the same 20,000-row input was refused
at 131 s with `work` 32 and 244 s with 64, the pre-layout stages taking ~14 s:
time to refusal is about 2 x `work` runaway pages, which is why the default is
8 and not 64. Main before ST1 measured every row of every table on every page
(19,344 fragments against 2,064 for one page of a 400-row table, D1610), so
its gas a page is the same shape; its pages cost ~8.5 s each at 4,000 rows
(D1607), so it would be refused after about 20 pages, ~3 minutes, where
`stage-ms` waited 20 minutes. What gas cannot see is super-linear work that
pushes no fragments (D1607's cubic cell scan, ST2's collapsed-border
resolution); `stage-ms` remains the backstop there.

The behavioural check is `bb limits` (all four hosts): a 1,000-row table is
quiet at the default; the same table with `height: 10px` is refused by name;
both again under a page rule with a margin box, which paginates through
`fl-run`. Mutants removing either charge, restoring the gas on unwind, or
moving the node ceiling turn `bb limits`, `roundtest` or `limitstest` red.

## 3. `nodes`: default 100,000,000, effective 4,294,967

A 50,000-page single table is ~28 nodes a row x ~33 rows a page = ~46M nodes,
so the default is 100,000,000. But every host indexes an arena with an i32
(Go `int32(len)`, Rust `as i32`, Java/C# arrays), and the widest arena a node
owns is the dense computed-text table (`nome.usedtext`, 125 slots x 4 cells =
500 cells a node; `ul-fill`'s lengths are 39 x 5 = 195). The instrumented
driver's largest arena on every stress input is exactly 500 cells a box
(`sep-s8000`: 111,619,500 cells, 223,233 boxes). Past 2,147,483,647 / 500 =
4,294,967 nodes `su-fill`'s `(* n 500)` wraps: Go and Rust (release) wrap i32
arithmetic silently and then index out of range or, worse, read a negative
index as "absent". So kin clamps `nodes` to `lk-node-ceiling` (4,294,967) in
`lk-effective`, as it clamps `tree-depth` and `pixels`, and `new-node` checks
`lk-bound`, not the raw grant; the refusal names the bound in force.
`limitstest` derives the ceiling from the arenas' strides, so an arena that
widens fails there first. The ceiling is ~4,600 pages of the owner's table;
50,000 pages needs ST4's shared computed-text rows (D1616) first, and memory
(~6 MB a page) binds before it today anyway. The node arena itself (13 cells),
`pages` (100,000), the gas (i64, two cells) and fragment counts are well inside
i32 below the ceiling.

## 4. ST15: the sibling memo

`sibling-index` (kin/selectors.kin) walked every preceding sibling for each
`:nth-child`, `:nth-last-child`, `:nth-of-type`, `:nth-last-of-type`,
`:first-/last-/only-of-type` question, so a zebra rule over one `tbody` was
quadratic in its rows. It now takes the caller's memo (`sibs`): the last four
answers of each of the four questions (all elements or one type, from the
start or the end). An element asked again is answered from it; otherwise the
walk back stops at the first counted sibling it remembers, whose index is the
element's less (from the start) or more (from the end) the siblings between.
The cascade asks in tree order (`cw-sheet-match` creates one memo per sheet
pass, the DOM fixed under it), so the walk is one step: O(1) amortised. A
fresh memo is the plain walk (`sibling-walk`), which is what every other entry
point (`matches`, `match-list`, `sel-member-spec` ...) still passes, keeping
their signatures.

Rust CLI, interleaved, CPU, byte-identical: the separate-border stress table
at 2,000 rows 1.698 -> 1.653 s (0.973x), at 8,000 rows 7.400 -> 6.913 s
(0.934x); a selector-heavy document (3,000 list items, nine `nth`/`of-type`
rules over items and their children) 1.679 -> 1.538 s (0.916x). At 656,000 rows
the walk was ~2e11 steps; it is now ~656,000. `dombuildtest` checks a shared
memo against the plain walk, element by element, in tree order, reverse and
strided order, all questions interleaved, and the counts against the tree;
mutants of the memo arithmetic turn it red.
