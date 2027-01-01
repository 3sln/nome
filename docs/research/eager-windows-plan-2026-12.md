# Eager documents a page window at a time: the BG2b-4b plan (D1866)

BG2b-4b's WIDENED note (owner, 2026-12-15) asks for the windowed
projection for every document, and D1760 asks for flat memory, about
0.1 MB a page. The windowed generator (D1818, bulk-generators note
§§31-33) already renders the financial ledger in about 116 MiB on Rust
at any length, because each window projects a small document of its own
and carries a few cells of state to the next. An eager document still
makes every box of the document before it lays out the first page. This
note measures where the eager peak sits today, lists what has to cross a
page window, lists the whole-box passes, and orders the work into slices
that can each land byte-identical. It is a design spike. No engine code
changes.

## 0. Summary

* **Peak today** (Rust live heap, main f98d29a95). On the 2,000-page
  ledger (1,977 pages) the peak is 991.1 MiB, or 0.50 MiB a page, and it
  falls in the prelude. The input phase (947.0) and the page writer
  (937.2) are within 6% of it. 101 MiB of the peak is the DOM. Another
  272 MiB is per-node cascade output, 64 MiB is the box tree, 235 MiB is
  per-box layout state, 122 MiB is text-pass output, and 185 MiB is the
  final text pass's transient. On book96 (675 pages) the peak is
  240.6 MiB, 0.36 MiB a page, in the rounds. The text cache and the
  refit records the general flow keeps across rounds are 90 MiB of it.
* **Design.** A window is a **small document**, as in D1818. It holds the
  document's skeleton plus a range of flow units, and every existing
  whole-box pass runs on it unchanged. The difference from D1818 is where
  the units come from. For a resident light DOM they are copied from the
  DOM, which is parsed and cascaded once. They are not re-parsed and
  re-cascaded per window. Sibling selectors, counters and quotes are
  therefore already settled when a window is built, and only sequential
  page state crosses the cut (§2). For the ledger's class there is a
  shorter route: the document's own bytes become the replayable source of
  the D1818 path, and no DOM is held at all.
* **Slices.** There are ten (§5). The first is a census (S). The second
  sends the ledger class down the D1818 path from its own bytes (S-M).
  That alone takes the ledger from 0.50 MiB a page to a projected
  0.066 at 2,000 pages and about 0.017 at 10,724. The general path
  follows: compact per-node state, the window document builder, the
  window loop, a portable break token, carried page state, passes for
  forward facts, and end-only emission records. At the end, the general
  path projects to 247-353 MiB on the ledger (0.12-0.18 MiB a page at
  2,000 pages) and to about 50-60 MiB on book96 (0.07-0.09). The floor
  is the DOM plus the compacted cascade output plus one window, about
  0.066-0.12 MiB a page. The low end, inside D1760's 0.1, holds only if
  EW3's census finds the per-node cascade rows to be functions of the
  style class.
* **Owner decisions** (§8): CPU for windowed eager documents (the
  generator's 1.6-2.8x), held pages or a count pass for `counter(pages)`,
  and the admission threshold.
* **Census** (§10, EW1, D1869). Over 1,740 documents, EW2 alone admits
  the four ledgers and nothing else: no tracked input, no small document,
  no book. That is 4 of the 13 bulk inputs, 58,028 of their 58,540 units
  and 46% of their estimated pages. No tracked input is above the size
  threshold, so the threshold alone keeps all 1,527 on today's path.
  D1818's byte screen and the census agree on every document.

## 1. The eager peak today

### 1.1 Method

The tree is main f98d29a95, which includes D1854/D1855. `kin/scripts/driver
build` produced the trees. D1758's counting allocator
([peakphase.rs](data/d1758/peakphase.rs)) and an inventory patch
([inventory.py](data/d1866/inventory.py), D1758's `rinv.py` re-anchored
to today's generated Rust) were added to the Rust driver. At each mark the
patch prints the highest live heap since the previous mark and the live
heap now. It also prints the capacity and length of every arena in scope.
The inventory covers `pj_run`'s arenas and parameters, the Document's arenas
(at `before-boxes`, `project-doc` and `emit-doc`), and the emission
arenas (`ep_tagged_paint_inputs`, `ep_table_paint_inputs`,
`ep_pages_file`). Renders use `NOME_RENDER_LAZY=1 --stage=render`, the
setup D1855 used. Each document was rendered once, one run at a time, and
both output hashes equal D1855's (`3803f3cde4944480` for the ledger). The
peak is 991.1 MiB, identical to D1855's. Raw data:
[ledger2000.txt](data/d1866/ledger2000.txt), [book96.txt](data/d1866/book96.txt),
[run.sh](data/d1866/run.sh). MiB throughout. "A page" means an actual
page (1,977 and 675).

### 1.2 Phases

| Phase (mark) | Ledger 2,000 peak / live after | book96 peak / live after |
| --- | ---: | ---: |
| parse and cascade (`before-boxes`) | 522.7 / 514.7 | 39.0 / 38.5 |
| box tree, layout facts, used values (`project-doc`) | 947.0 / 706.9 | 72.9 / 66.8 |
| `pj-step` entry (`pj-entry`) | 880.4 / 598.1 | 79.5 / 53.7 |
| **prelude** (`prelude-end`) | **991.1** / 806.5 | 192.5 / 181.4 |
| rounds (`loop-end`) | 912.5 / 856.7 | **240.6** / 229.9 |
| post-round placements (`before-mg`) | 879.0 / 640.2 | 231.3 / 105.1 |
| margin boxes, emission setup (`emit-doc`) | 689.3 / 556.6 | 105.2 / 95.3 |
| paint rows, 31 windows of 64 pages (`ep-box-rows-*`) | 689.2 / 685.5 | - |
| page writer (`ep-pages-flushed`) | 937.2 / 909.6 | 144.3 (exit) |

The ledger has three peaks within 6% of each other: input, prelude and
page writer. Lowering any single one moves the run's peak by at most 6%.
This is D1726's finding again, and it is why §5 projects all three phases
for every slice.

### 1.3 By arena, ledger at the prelude's end (live 806.5, peak 991.1)

| Group | Arenas (capacity MiB) | MiB | MiB a page |
| --- | --- | ---: | ---: |
| DOM | nodes 64.1, text 31.7, attrs 5.0 | 100.8 | 0.051 |
| Per-node cascade output, in `pj-run`'s scope | style 62.4, sindex 39.2, rows (computed text) 32.1, share 9.2, tsparse 6.9, lens 4.6, sizes 4.6, pgen 4.6 | 163.6 | 0.083 |
| Per-node cascade output, held by the Document only | ut_share0 37.3, disp 32.0, ut_share4 23.8, cw6 9.8, slot_of 5.0 | 107.9 | 0.055 |
| Box tree | boxes 41.2, kids 4.4, wmd 9.2, imgs 9.2 | 64.0 | 0.032 |
| Per-box layout | model 137.2, brk 29.8, facts 18.3, pnames 15.3, intr 9.1, track_intr 9.1, praw 5.7, auto 5.0, pused 5.0 | 234.5 | 0.119 |
| Text-pass output | texts 54.9, runs 36.7, tmemo 17.2, lines 9.1, heights 4.0 | 121.9 | 0.062 |
| Small arenas (< 1 MiB each), sheets, faces | | 13.8 | 0.007 |
| **Transient at the peak** (peak - live) | inside the prelude, not isolated by these marks (D1743 and D1809 place the final text pass's cache rows and dense runs there) | 184.6 | 0.093 |

Everything here is proportional to the document. The DOM alone is about half
of D1760's 0.1 MiB a page. The per-node cascade output is 2.7 times
the DOM. The page writer's 937.2 holds 309 MiB of its own arenas on top
of the input: the table painter's page model 83.2, `orig` 62.0 and
`win` 37.0 kept at capacity while empty, `wsteps`/`wix` 59.6, and the
membership maps (`members`, `by_box`, `by_grid`) 23.4. So after the
prelude, the writer is the next peak.

### 1.4 By arena, book96 at the rounds' end (live 229.9, peak 240.6)

| Group | Arenas (capacity MiB) | MiB |
| --- | --- | ---: |
| Text cache and refit records (flow 0, page-local fit) | tdata 63.7, tkept 6.7, trtexts 5.2, tlmemo 4.0, tlmpost 3.9, tc 3.4, tsnap 3.0 | 89.9 |
| Text-pass output | runs 49.5 (3.4 used between rounds), texts 5.2, tmemo 2.0 | 56.7 |
| Per-box layout | model 12.9, brk 4.0, facts 1.7 | 18.6 |
| Round state | frags 4.0, tokens 4.0, history 4.0, rwindows 2.3, state 1.0 | 15.3 |
| DOM | text 8.1, nodes 5.5 | 13.6 |
| Cascade output | sindex 3.1, style 2.4, pgen 1.4, rows 1.2, tsparse 1.0 | 9.1 |
| Box tree | boxes 3.9 | 3.9 |

The book takes the general block flow (`flow` 0, `pw-reasons` 128). It runs
more than one round, and its text cache is held for refits, so the cache
and the dense runs set the peak. That is the regime the generator path
never sees.

## 2. What crosses a page window

A window cut always falls at a page boundary. The window's last page is
speculative and is retried in the next window, as D1818 does. Under the
resident-DOM design, the cascade, generated content, counters, quotes and
list values are computed once over the whole flat tree (BG2a, BG2c's
D1683 summaries). Every sibling or ancestor selector (`:nth-child`, `+`,
`~`, `:last-child`, `:has()`) is therefore settled before the cut, and
none of it has to be carried. What is left is sequential page state.

| State | Computed today in | D1818 carries it? | Eager window plan |
| --- | --- | --- | --- |
| Page number offset (`counter(page)`) | margin pass, `mg-page-counters` (margin.kin:568) | yes, cursor cell 2 (pages committed) | same cell (EW5) |
| `counter(pages)` | margin pass after the loop | yes, a count pass (cell 3) | count pass, or held pages finished at the end (EW8, owner decision 2) |
| Auto table column widths across windows | `tl-prepare`/`tl-widths`, D1723's fold | yes, the measure pass's summary, or none when widths are known (D1832) | the same summary, folded over the resident rows (EW2, EW5) |
| Collapsed-border predecessor, `:nth-child` parity | cascade per window | yes, 1-2 carried rows | not needed: the cascade is resident; the border predecessor is a skeleton row (EW4) |
| Fragmentation state at the cut (split cell or paragraph) | `fl-run`/`rd-printed-break` tokens (box ids) | no, backs up to a whole row, declines if impossible | a portable break token in unit and node terms (EW6) |
| Repeated `thead`/`tfoot` | `rd-table-repeat-windows` (round.kin:3324) | yes, by construction: the frame holds them | the skeleton holds them (EW4) |
| PDF writer: object numbers and offsets, page tree, pictures, glyph use, ToUnicode order | `ef-step`, `ep-pages-file`, `tp-plain-clusters` | yes (`win.pdf`: index, sizes, sheets, xref, pics, seen, pairs, cmap) | the same writer state (EW2, EW5) |
| Named strings (`string-set`) | `mg-string-table` walks every box (margin.kin:1220) | no (the ledger's `h2` is in the frame) | one entry value per name, plus per-page first/last (EW7) |
| Running elements (`position: running()`) | `mg-running-table` (margin.kin:879) | no (screened) | entry element per name (EW7) |
| Bookmarks and outline | `ef-bookmarks` (emitfile.kin:643) | no (screened) | open-level stack and per-window records (EW7, EW9) |
| Page side, name, `:first`/`:blank`/`:left`/`:right`, forced-side blank pages | page geometry, `pj-page-geometry` (projloop.kin:473), named-page flow | no (screened except the one named flow) | current page name, side and blank parity at the cut (EW7) |
| Break kind at the cut (truncated or kept margin, css-break-3 5.5) | flow | implicit (row boundary) | part of the break token (EW6) |
| In-flow floats crossing the cut | float bands in the rounds | no (screened) | carried bands (BG2c's entry state) or a cut rule that backs up to a page with no crossing float (EW7) |
| Page floats deferred to later pages | `lb-page-floats` (layoutbreak.kin:267), `pj-float-offsets` | no | pending page-float queue (EW7) |
| Footnotes deferred past a page's area | `fl-run` notes, `mg-footnote-resets` (margin.kin:577) | no (screened) | pending-note queue; the footnote counter is resident (EW7) |
| Forward references: `target-counter()`, `target-text()` | `xp-*` (pageref.kin:82-469), the previous round's pages (SPEC 2.2.1) | no (screened) | a pass is a round: the id-to-page table from the previous pass, `nome.settle` over per-window digests (EW8) |
| Internal link destinations, named destinations | `ef-links`, `ef-anchor-index` (emitfile.kin:355, 245) | no (screened) | id-to-(page, y) table from the count pass, or annotations deferred to the file's end (EW9) |
| Structure tree, ParentTree, forms | `ep-structure-owners` (emitloop.kin:364), `ef-widgets` | no (excluded) | per-window records appended to the writer (EW9) |
| Stream digest across passes (B37) | `pl-end` (pull.kin:122) | yes: a mismatch is `generator-failed`, never remedied | the same check, as an assertion over an immutable DOM (EW2, EW8) |

## 3. The whole-box passes

Each pass below runs once (or once per round) over every box of the
document. That is why their arenas are dense tables by document box,
the obstacle D1717, D1735 and D1743 each named ("window-local
numbering"). In the window-document design none of them has to be
rewritten. Each one runs on a window's small document, and its arenas are
window-sized because the document is. The last column says what each
pass needs from outside its window.

| Phase | Function (file:line) | What it walks | Needs across a window |
| --- | --- | --- | --- |
| input | `cascade_once` (host/rust/src/nome.rs:4214), `cw-begin` (cascadeloop.kin:372), `cw-sheet` (cascadeloop.kin:1381) | every element against every sheet | none: runs once, resident |
| input | `gn-generate` (generated.kin:3926), `ct-resolve-runs` (counters.kin:872) | every element in flat-tree order | none: resident |
| input | `bt-build` (boxtree.kin:412) | every node, makes every box | the unit's node range |
| input | `lo-layout-facts` (layoutfill.kin:1991), `lo-facts-commit` (layoutfill.kin:1692) | every box, the model and facts | the window document's boxes |
| input | `uf-viewport-fill` (unitfaces.kin:338) | every node's used lengths | none |
| prelude | `pj-page-geometry` (projloop.kin:473), `fg-metrics` (flowpage.kin:600) | the page cascade and the named-page flow | page name and side at the cut |
| prelude | `fg-raw` (flowpage.kin:747), `fg-raw-packed` (832), `fg-insets` | a whole copy of the model, packed | none |
| prelude | `xp-begin-indexed`/`xp-prepare`/`xp-apply-plan` (pageref.kin:82, 319, 469) | every node with a page reference | the previous pass's id-to-page table |
| prelude | `tl-prepare` (tablelayout.kin:162), `tl-widths` (665) | every table's cells and edge records | the column summary |
| prelude | `tp-text-pass-inc` (textpass.kin:5876), `-defer` (5902), `-final` (5947) | every paragraph: shaping, breaking, text cache | the break token's line offset (EW6) |
| prelude | `lo-sparse` (layoutfill.kin:2086), `lo-positioned-rows-in` (799), `tl-position`, `tl-inline-cb` | every positioned box | containing block inside the window, or a decline |
| prelude | `in-fill-c` (intrinsic.kin:622) | every box's intrinsic sizes, folded up | a decline for an intrinsic container spanning units (reason 128), the summary for an auto table |
| prelude | `rd-ortho-widths` (round.kin:3671), `rd-flex-widths` (4429), `rd-grid-widths` (5041), `rd-shrink-inline-blocks` (3545), `pj-abs-widths` (projloop.kin:271), `fl-resolve` (formlayout.kin:31) | every box of each kind | none inside a unit, decline across units |
| prelude | `fg-item-flags` (flowpage.kin:181), `fg-breaks` (265), `rd-propagate-breaks` (round.kin:1138), `rd-grid-breaks` (1081), `lb-blank-blocks` | every box's forced breaks | the break kind at the cut |
| prelude | `bm-resolve-blocks-keep` (blocklayout.kin:1149), `rd-settle-shrunk` (round.kin:4394), `rd-stretch-pcts` (3945), `rd-stretch-tables` (4061) | every box's percentages and stretches | none |
| prelude | `lb-page-floats` (layoutbreak.kin:267), `pj-float-offsets` (projloop.kin:378), `rd-segment-plan` (round.kin:1696) | every box for page floats and sections | the pending page-float queue |
| rounds | `fl-run` (footflow.kin:940) / `rd-printed-break` (round.kin:2519) | the whole flow every round (D1813 retires accepted pages, but the source model is whole) | entry break token, float bands, footnote queue |
| rounds | `rd-placements-in` (round.kin:7766), `fg-bands` (flowpage.kin:1901), `rd-line-windows` (3056), `rd-para-bands-x` (6948) | every fragment and paragraph | none |
| rounds | `rd-bands-step` (round.kin:7446), `rd-push-band-digests` (7216), `se-push` (settle.kin:194) | the state vector, one entry per box | window-local: a window settles alone, cross-window feedback only through passes |
| rounds | `tp-refit` (textpass.kin:5853), `tp-text-pass-inc-changes` (5581), `in-fill-changed` (intrinsic.kin:644) | changed paragraphs, over a cache of every box | none |
| post | `tp-pack-text` (textpass.kin:5972), `pj-batches` (projloop.kin:2014; already 64-page batches), `pw-prune` (pjwindow.kin:691), `ir-block-strips` (inlinerect.kin:461) | every fragment | none |
| post | `rd-place-out` (round.kin:10401), `fg-windows` (flowpage.kin:1873), `rd-statics` (8266), `rd-absolute-paged` (9529), `rd-fixed` (8824), `ir-image-place` (inlinerect.kin:359), `rd-table-repeat-windows-whole` (3230) | every placement | the repeat header from the skeleton |
| post | `mg-pass` (margin.kin:3127; already 64-page windows), `mg-string-table` (1220), `mg-running-table` (879) | every box for strings and running elements | entry strings and running elements |
| post | `tp-plain-clusters` (textpass.kin:6117) | every run, in box order, for ToUnicode | the writer's cmap state |
| emission | `ep-tagged-paint-inputs` (emitloop.kin:175), `ep-table-paint-inputs` (315), `pf-box-rows` (paintfill.kin:659) | paint rows; D1789 made these 64-page windows | none |
| emission | `ep-pages-file` (emitloop.kin:1437) | every page; its arenas are kept at capacity (§1.3) | writer state |
| emission | `ef-file-early` (emitfile.kin:739) via `ef-links` (355), `ef-bookmarks` (643), `ef-widgets` (676), `ep-font-records` (emitloop.kin:1744); `ef-anchor-index` (emitfile.kin:245); `ep-structure-owners` (emitloop.kin:364) | every box for links, outline, widgets, anchors, structure | document-wide id tables, outline stack, ParentTree index |

## 4. Design

### 4.1 The window document over a resident DOM

1. **Resident, whole, once.** Parse the document. Run the cascade and
   generated content over the whole flat tree. Keep the DOM and the
   per-node cascade output, compacted to class indices (EW3). Release the
   cascade's working arenas as soon as the computed table is filled
   (EW10).
2. **Units.** The flow root's content is cut into units (EW1). Starting
   at the flow root, follow the spine: descend while one in-flow child
   holds nearly all of the content and is a block container, a table or a
   row group. The spine element's in-flow children are the units: table
   rows for the ledger, a chapter's blocks for a book. The skeleton is the
   spine's ancestors, the spine itself, and its non-unit children
   (`thead`, `tfoot`, captions).
3. **A window** is a small Document: the skeleton plus units [a, b),
   renumbered compactly, with the nodes' cascade output copied by class
   index. It is not cascaded again (EW4). The ordinary pipeline runs on
   it: box tree, layout facts, prelude, rounds, post, emission. Every pass
   in §3 is then window-sized without being changed.
4. **Carried state** goes in at entry (§2): page offset, break token,
   page name and side, strings, running elements, outline stack, float
   bands, page-float and footnote queues, column summary, writer state.
   It comes out at the last committed page. As in D1818, the last page is
   speculative and its units are retried in the next window.
5. **Passes.** The *measure* pass runs only when an auto table spans
   units, and folds D1723's summary over the units one window at a time.
   The *count* pass runs only when something reads a later page:
   `counter(pages)`, `target-*()`, or an internal link. The *write* pass
   emits. A pass that depends on the previous one is a round. `nome.settle`
   decides settle or cycle over the per-window digest vector, which is
   BG2c's run-length vector. The B37 digest compares passes, and a
   mismatch errors rather than being remedied (owner, on generators).
6. **Fallback.** A document with any census reason (EW1), or with a late
   decline in the count pass, takes today's whole path. That is
   byte-identical by definition. As in D1818, a decline is decided before
   the first byte is written.

### 4.2 The byte route for the ledger class

When an eager HTML document's source *is* a D1818 frame plus plain rows
(one table, repeated `thead`/`tfoot`, complete plain `tr` rows, the
`pl-frame`/`pl-chunk` grammar), the D1818 path can read the rows from the
document's own bytes instead of from a generator. Only the source string
is resident, at 12.8 MiB for 1,977 pages (0.0065 MiB a page). D1833
already showed the windowed, drained and plain-HTML forms of the owner's
ledger to be byte-identical (`--widths fixed|declared`, Go arm, and
`bb bglazy`'s window oracle). The work left is routing (EW2).

## 5. Slices

Peaks are Rust live MiB, projected from §1's inventories. "Ledger" means
the 2,000-page ledger on the general path unless the byte route is named.
For the window cost, the projection takes D1818's measured whole-run
generator peak, 116 MiB at every size, as one ledger window including the
writer. For book96 it takes 64/675 of today's per-box and text arenas plus
10 MiB fixed. Each slice is independently landable and byte-identical,
and keeps today's whole path as the fallback.

| Slice | What | Size | Gates (plus the cheap sweep and `drift`) | Ledger peak after (MiB a page) | book96 after |
| --- | --- | --- | --- | --- | --- |
| **EW1** census | `nome.eagerwin`: units, skeleton and prospective reasons from the DOM and computed style before the box tree; a report over every tracked input, the ledgers and the books; partition laws (§7) | S | `unit`, the gates `bb ci reach` names | 991 (0.50), unchanged | 240.6, unchanged |
| **EW2** byte route | an eager document with no EW1 unit reasons (skeleton-only reasons are D1818's frame screen's to judge) renders through `render_windows` with its own bytes as a replayable source; four hosts | S-M | `bglazy` (eager-plain vs windowed vs whole, auto/fixed/declared, 3,000/12,000/2,380 rows), `limits` (widths, generator rows), `driver`, `check`, `harnesses`, `identity`, `engine`, `settings`, `cli`, `embedders`, `api-diff`, inventory `--expect-identical`, bench-doc + smalldocs CPU | byte route: ~130 (0.066); 10,724 pages ~185 (0.017); 50,000 ~440 (0.009) | unchanged |
| **EW3** compact resident cascade output | a census of the per-node cascade arenas (as D1854 did for the model), then one class index a node where the row is a function of the class (computed text rows, display, generated, writing modes), and the matched rows released once only `@page` and shape readers remain | M-L | `cascade`, `computed`, `values`, `ua`, `selectors`, `identity`, `engine`, `unit`, `limits` (memory), `fuzz-replay`, inventory, perf pairs | whole path 750-855 (0.38-0.43): every phase loses 135 (half the 271.5 per-node MiB, conservative) to 240 (every row a class function) | ~235 |
| **EW4** window document builder | `ew-slice`: skeleton plus units [a, b) as a Document, renumbered, cascade output copied by class; oracle: the one-window slice renders the document byte for byte, and every window's per-node rows equal the resident rows under the renumbering | M | `bglazy`, `engine`, `unit`, `driver`, `identity`, `driverboxtree` | unchanged | unchanged |
| **EW5** window loop, whole-unit cuts | the D1818 loop over a resident DOM: measure, count and write passes over window documents, carrying page offset, column summary and writer state, committing pages whose units end on a page boundary; admits block-unit documents with no reasons left; a test-only window size of 1-2 pages forces dozens of cuts on every admitted tracked input | L | as EW2, plus `fragassert`, `tables`, `tablepage`, `floats`, `pagecol`, `fragmentainer`, `driverrows`, `wpt`/`reftest` (remote) | ledger general path ~450 (0.23): resident 132-237 + window 116 = 248-353, but the cascade's input phase (its working arenas) binds until EW10 | needs EW6 (pages break inside paragraphs) |
| **EW6** portable break token | the cut's fragmentation state as (unit, child path, line index, consumed block size, break kind), so a window can start inside a unit; D1735's poison oracle generalised: each window from its entry token places every fragment as the whole layout | L | as EW5, plus `linebox`, `bidi`, `shape`, `footnote` | unchanged | ~60 (0.089) once admitted; the plain book has floats (`.aside`) and internal links, so it also needs EW7 and EW9 |
| **EW7** carried page state | sub-slices, each lifting one census reason: (a) strings and running elements, (b) page name, side, `:first`/`:blank`, forced-side blanks, (c) float bands crossing a cut, or a back-up rule, (d) page-float queue, (e) footnote queue, (f) outline stack | M (S each) | `stringset`, `running`, `pagesel`, `namedpage`, `pagebox`, `floats`, `pagefloat`, `footnote`, `outline`, `fragassert`, `bglazy` | unchanged (admits more) | admits the realistic book once EW8 lands |
| **EW8** forward facts as passes | `counter(pages)` in body content, `target-counter()`/`target-text()`: a count pass is a round; the id-to-page table carried; `nome.settle` over per-window digests; B37 compare between passes; or held pages (D1761-D1769, slice 4) for margin-only `counter(pages)` | L | `xref`, `limits` (rounds), `bglazy`, `footnote`, `engine`, `identity`, inventory | +0 (passes) or +0.017 a page (held pages) | +0.017 a page if held |
| **EW9** end-only emission records by window | link destinations, named destinations, outline, structure tree and ParentTree, AcroForm, glyph and ToUnicode order from per-window records in the writer state | M | `link`, `outline`, `conform`, `svgprofile`, `pdffont`, `fontsubset`, `fuzz-replay`, `docs --check`, `package-check` | unchanged (admits more) | admits book96 |
| **EW10** cascade working arenas a batch at a time | the cascade's working arenas (cw0/1/7/10, 252 MiB at the ledger's `before-boxes`) bounded by a node batch, so the input phase is resident output plus a batch | M | `cascade`, `computed`, `selectors`, `limits` (memory), `identity` | general path 248-353 (0.12-0.18); asymptotically 0.066-0.12 a page; 50,000 pages ~3.3-6 GB | ~50-60 (0.07-0.09) |

Order and why:

* EW1 comes first because every later admission rule is one of its
  reasons, and it changes no byte.
* EW2 is next because it is the cheapest flat result: it reuses D1818 as
  is, for the owner's own benchmark document.
* EW3 is independent and lowers every phase of today's whole path as well
  as the window floor.
* EW4 to EW6 are the general path, and each one is under an oracle before
  any production document takes it.
* EW7 to EW9 widen what the path admits.
* EW10 lowers the last proportional transient.

The floor at the end is the DOM (0.051) plus the compacted cascade
output plus one window. If EW3 brings that output down to class indices
(about 0.015), the floor is about 0.066 MiB a page asymptotically on the
ledger, inside D1760's 0.1 MiB, and eager 50,000 pages comes to about
3.3 GB live. If only half of it compacts (0.069), the floor is about
0.12 and 50,000 pages comes to about 6 GB. Either fits the 32 GB machine.
Going below that means compacting the DOM itself (nodes are 64 MiB at
2,000 pages) or taking the byte route, which holds no DOM.

## 6. Risks and how each slice keeps byte identity

* **Round convergence.** Today the rounds are a document-wide fixpoint
  (`nome.settle` over every box's state). In a window they are a
  window-local fixpoint. This is equivalent only if no feedback crosses
  a cut. Floats and page floats only push forward, and the bands inside a
  page are page-local. The feedback that can cross a cut is page
  references and `counter(pages)` in content, and EW8 makes those
  passes. A window document whose own rounds do not settle in the limit
  declines the whole render before the first byte, as `pl-layout-feedback`
  does. *Identity:* EW5's oracle compares each window's settled state
  with the whole render's restricted to its pages (D1735's poison
  oracle), and the inventory with `--expect-identical` runs on every
  slice.
* **`counter(pages)`.** In margin boxes it changes nothing on the page
  area (D1110), so it needs either a count pass (2 reads, flat) or held
  pages finished after the last window (D1761's settled DEFLATE prefix,
  slices 1-3 built, about 17 KB a page). Both produce the same bytes as
  the whole path. The held form is checked at every page today behind
  `ep-hold-pages`. In body content it is a forward fact (below). *Owner
  decision 2.*
* **`target-counter()` forward references.** A reference to a later
  page cannot be known in the window that lays it out. The pass
  structure reproduces SPEC 2.2.1's rounds: pass k reads pass k-1's
  id-to-page table. The table is per referenced id, not per box, so it
  is small. A width change from a longer page number repaginates, and
  `nome.settle` decides as it does today. *Identity:* the same rounds
  in the same order give the same answers. The oracle compares the
  pass count and the final table with the whole render's rounds and
  `xp-*` state.
* **Page floats.** A page float deferred to a later page crosses the
  cut. The carried queue holds the float's unit and node, not its box.
  Until EW7(d), reason 16 declines. *Identity:* the poison oracle
  over a forced 1-2 page window size.
* **Footnotes.** A footnote that overflows the area moves to the next
  page (css-gcpm-3), so the queue crosses the cut. The footnote counter
  is resident (counters are whole-document), and the per-page reset
  comes from the page offset. Until EW7(e), reason 64 declines, as
  `pw-reasons` does today.
* **The cut inside a unit.** Paragraphs and table cells straddle page
  boundaries all the time, so book-class documents need EW6. The text
  pass must break a straddling paragraph identically in the next window.
  It does, because line breaking is a function of the paragraph, its
  width and its bands, all of which are carried or resident. Then it
  skips the consumed lines. D1818's backup (`pl-pages` backs up through
  split pages) is the safe fallback, and the census counts how often
  documents would need it.
* **Intrinsic containers spanning units.** A shrink-to-fit, flex, grid
  or multicol ancestor of the spine needs every unit's contribution.
  Only an auto table has a fold (D1723, the measure pass). Other cases
  decline (reason 128, as D1715's reason 8).
* **Style sharing determinism (EW3).** A class index has to answer
  exactly the cells the per-node row answered. The `styleshare` laws and
  a per-cell comparison of the class answer against the dense row in the
  BG build (`rn-bg-oracle`) catch any difference before bytes can.
* **Glyph and ToUnicode order.** Subsets and ToUnicode follow first use
  in the text pass's walk order, and the margin text comes after the
  body's (D1638). The writer state carries `seen`/`pairs`/`cmap` across
  windows as D1818 does. During development D1818 matched page streams
  but missed a ToUnicode difference, which is why every slice compares
  whole PDFs, not streams.
* **CPU.** Windowed rendering reads the document two or three times. For
  the generator that costs 1.6-2.8x (D1828, D1833). The eager whole path
  is 1x. *Owner decision 1.*

## 7. The first slice: EW1, the census

A new kin module `kin/eagerwin.kin` (`nome.eagerwin`). It is pure and
called only from a report and laws, so no production byte can move.

* `ew-units`: runs after the cascade and generated content and before
  `bt-build`. It finds the flow root: the root's principal box path, or
  the named-page flow's root where there is one. From there it follows
  the spine: descend while one in-flow child holds at least 7/8 of the
  descendant nodes and is a block container, table or row group. It
  answers the units as node ranges [first, end) in flat-tree order, and
  the skeleton's node list.
* `ew-reasons`: a bitmask from the DOM and computed values. The reasons
  are: 1 not an owned single-use render; 2 fewer units than two windows'
  worth (estimated); 4 `counter(pages)`, `target-counter()` or
  `target-text()` in body content; 8 an internal link or id reference;
  16 page floats or `float: footnote`; 32 an in-flow float in a unit;
  64 `string-set`, running elements or bookmarks; 128 an intrinsic
  container on the spine other than an auto table (shrink-to-fit, flex,
  grid, multicol); 256 an absolutely or fixed positioned box whose
  containing block is on the spine or above; 512 `@page` side, blank or
  `:nth()` selectors, or more than one named page; 1024 a unit with more
  than a window's share of nodes (it needs EW6's break token); 2048
  structure, forms or tagged output; 4096 container queries (projects
  again). Each reason names the slice that lifts it.
* **Laws.**
  * The units and skeleton cover the flow root's subtree exactly once,
    in flat-tree order, on fixtures: the ledger frame, a book chapter,
    nested sections, a table with `thead`/`tfoot`/caption, and
    generated content.
  * Each reason fires on a minimal fixture and not on its neighbour.
  * Reasons are kept apart for units and for the skeleton. The ledger
    at 200 pages has no unit reasons. Its skeleton has 64 (`string-set`
    on `h2`) and 512 (`@page cover`), and not 4, because a
    `counter(pages)` in a margin box is not body content. This pins
    EW2's screen: the skeleton-held cases are D1818's to judge, as they
    are for the generator's frame.
  * Mutants: drop the last unit (RED: coverage); descend one level too
    far (RED: the table fixture's units become cells); count margin
    content as body content (RED: the ledger law).
* **Report** `bb eagerwin` (a report, so it goes in the skip lists of
  `kin/scripts/gates` and `tools/ci.clj`). It prints the reason histogram
  and the unit count over every tracked input, `financial.py --pages
  200` in the three width forms, `benchbook.py 24` and `--realistic 24`,
  so §5's admissions can be recomputed on the corpus.
* **Gates:** the cheap sweep, `unit`, whatever `bb ci reach` names for
  the new module, and `drift`. Size S.

## 8. Owner decisions needed

1. **CPU for windowed eager documents.** The byte route and the general
   path read the document two or three times (measure, count, write).
   Taking the generator's measurements for the ledger, that is
   1.6-2.1x with known widths and 2.1-2.8x with automatic widths,
   against eager's 1x. The options are:
   * (a) always window an admitted document, flat at that CPU, the
     generator's choice;
   * (b) window only above a size threshold or under a memory budget,
     and keep 1x below it;
   * (c) never by default, an opt-in setting.
   Recommended: (b), with the threshold an estimate from EW1's unit
   count (for example, more than eight windows), since windowing a small
   document saves nothing.
2. **`counter(pages)` and other end-only readers: count pass or held
   pages.** A count pass stays flat at one more read. Held pages
   (D1761-D1769) keep one fewer read at about 17 KB a page (0.017 MiB),
   which is still under D1760's floor with the DOM resident.
   Recommended: held pages for eager documents, which already hold their
   DOM, and a count pass only where body content reads a later page
   (EW8).
3. **Admission granularity.** Should EW2 ship before the general path
   (EW4-EW6), with the ledger flat on its own while books stay at about
   0.36 MiB a page? Recommended: yes. It is the cheapest proof on the
   owner's benchmark, and it reuses gates that already exist.

## 9. Reproduce

`docs/research/data/d1866/run.sh SCRATCH` from the repository root
builds main's drivers, adds the counting allocator and `inventory.py`'s
marks, and renders the ledger and book96 once each. One run at a time:
the ledger takes about 23 s of CPU here.

## 10. The census (EW1, D1869)

### 10.1 What it is

`kin/eagerwin.kin` (`nome.eagerwin`) is pure. A report and laws call it,
and no render does, so no byte moves (the four-host inventory with
`--expect-identical`, D1869). It reads three things after the cascade and
generated content and before the box tree. The first is the DOM's node
arena. The second is `nome.display`'s arena, which gives the class of each
element: `display: none`, block container, table, row group, header or
footer group or caption, row, intrinsic container (flex, grid, multicol),
or other. The third is one cell of feature bits for each element, which
the host fills from computed values that the display arena does not hold:
`position`, `transform`, `float`, `float-reference`, `string-set`,
`bookmark-level`, `content` on the element and on `::before`, `::after`
and `::marker`, `href` starting with `#`, form controls, `container-type`,
`page`, and the column properties. Filling these bits is thin plumbing
(string tests on `Document.Value`). The rest is kin: the census tree (the
light tree's element and text nodes in preorder, as ordinals), the spine,
the units, the skeleton, the reasons, the slice for each reason, and EW2's
shape.

* `ew-tree`, `ew-sums`, `ew-spine` and `ew-units` follow §7. The spine
  descends while one in-flow child holds at least 7/8 of the rendered
  descendants and is a block container, a table, a row group or an
  intrinsic container. Its children are the units. A text node or a
  `display: none` element rides with the unit before it. A table's
  header and footer groups and its caption stay in the skeleton.
* `ew-reasons` keeps the reasons apart for the units, the skeleton and
  the document. The bits are the reasons of §7, with three readings made
  concrete. Reason 2 is the size threshold: the units' estimated weight
  is below two windows, where a window is `pw-pages` (64) pages. Reason
  256 is an absolute box whose nearest containing-block ancestor is
  missing or on the spine, or any fixed box. Reason 2048 is a form
  control, or tagged output. A `counter(pages)` in a margin box is a
  document flag, not a reason: held pages answer it (owner decision 2).
* `ew-slice` names the slice that lifts each reason: 4 by EW8; 8 and
  2048 by EW9; 16, 32, 64 and 512 by EW7; 1024 by EW6. No slice lifts
  1, 2, 128, 256 or 4096, so those documents keep the whole path.
* The weight is an estimate from the DOM alone: one for each rendered
  element and one for each character, at 2,900 a page. The characters
  alone come to 2,755 a page on book96 (675 pages) and 2,879 on the
  2,000-page ledger (1,977 pages), so elements add next to nothing. The
  estimates are 654 pages for book96, 2,170 for the 2,000-page ledger
  and 253 for the 200-page ledger. The estimate decides only the
  threshold and the big-unit reason, and is never a layout fact.
* **Laws** (`kin/eagerwintest.kin`, 15, in `bb unit`). Partition: the
  units and the skeleton tile the census tree in order, on the ledger,
  on a table with a caption, header and footer, on a table spine of
  three row groups, on a book chapter, on nested sections, and on a unit
  with generated content and hidden siblings. A tree out of preorder is
  refused. Each feature reason fires in its own unit and not in the
  neighbouring one. An absolute box whose containing block is inside its
  unit gives no reason, and one whose containing block is the spine gives
  256. An intrinsic spine is a skeleton reason. The big-unit and
  size-threshold windows are taken from the weights the census reports.
  Document flags give document reasons. The same feature lands in the
  skeleton's mask or a unit's, depending on where it is. A DOM built
  node by node gives the census tree (comments left out, classes from
  the display arena, characters from text spans, multicol as intrinsic).
  The ledger law: no unit reasons, a skeleton of 64 and 512, no 4 even
  with the margin flag set, and EW2's shape.
* **Mutants**, all RED in `bb unit`'s Go arm. Drop the last unit after
  the skeleton is taken: six partition laws. Descend one level too far:
  the ledger partition. Count the margin's `counter(pages)` as body
  content: the ledger law. Ignore a containing block on the spine: the
  positioned law. Take a header group as a unit: the three-group table
  law. That last mutant survived the first fixture set, because on the
  ledger the header groups are children of the table, not of the spine.
  The three-group fixture was added for it.
* **Report** `bb eagerwin [filter]` is a report: it is in the skip lists
  of `kin/scripts/gates` and `tools/ci.clj`. It expands and resolves each
  input as the inventory's driver does and prints one line for each
  document (the units, the estimated pages, the three masks, the general
  slice, EW2's shape and byte screen), then the tables below. It exits 1
  only if a real document's units and skeleton do not tile it. The full
  run takes about three minutes here. Output:
  [eagerwin.txt](data/d1869/eagerwin.txt).

### 10.2 Inputs

The inputs are the 1,527 tracked `test/**/*.html` files (each under the
inventory's resolver root), the 200 small documents
(`bench/path10x/smalldoc.py`), four ledgers and nine books. The ledgers
are `financial.py --pages 200` in all three width forms, plus `--pages
2000`. The books are `benchbook.py` at 3, 6, 12, 24, 48, 96 and 192
chapters, and `--realistic` at 24 and 96. That makes 1,740 documents, and
the census read every one. 33 have a shadow root, and the census walks
their light tree.

| Group | Documents | Units | Above two windows | Above eight windows |
| --- | ---: | ---: | ---: | ---: |
| tracked | 1,527 | 8,793 | 0 | 0 |
| small | 200 | 1,673 | 0 | 0 |
| ledgers | 4 | 58,028 | 4 | 1 |
| books | 9 | 512 | 6 | 3 |

The largest tracked estimate is 118 pages (`test/clip/filter-effects-1.html`).
Below two windows (128 pages), the size threshold keeps every tracked and
small document on today's path, whatever its other reasons.

### 10.3 Reasons

Each cell gives the documents with the reason in their unit, skeleton and
document masks, then the number of units that have it.

| Reason | Lifted by | Tracked | Small | Ledgers | Books |
| --- | --- | --- | --- | --- | --- |
| 1 not owned | none | 0/0/0, 0 | 0/0/0, 0 | 0/0/0, 0 | 0/0/0, 0 |
| 2 below two windows | none (threshold) | 0/0/1,527 | 0/0/200 | 0/0/0 | 0/0/3 |
| 4 `counter(pages)`, `target-*()` in content | EW8 | 4/0/0, 14 | 0 | 0 | 2/0/0, 122 |
| 8 internal link | EW9 | 71/2/0, 1,472 | 0 | 0 | 9/0/0, 503 |
| 16 page float, footnote | EW7 | 4/0/0, 14 | 0 | 0 | 2/0/0, 120 |
| 32 in-flow float | EW7 | 76/1/0, 142 | 0 | 0 | 9/0/0, 497 |
| 64 `string-set`, running, bookmark | EW7 | 199/23/0, 1,301 | 85/15/0, 85 | 0/4/0, 0 | 9/0/0, 503 |
| 128 intrinsic spine | none | 0/39/0 | 0 | 0 | 0 |
| 256 positioned box held by the spine | none | 474/10/0, 1,045 | 0 | 0 | 0 |
| 512 named page, page sides | EW7 | 10/2/10, 14 | 0 | 0/4/0, 0 | 2/0/0, 120 |
| 1024 unit above a window | EW6 | 2/0/0, 2 | 0 | 0 | 0 |
| 2048 forms, tagged | EW9 | 56/0/0, 103 | 0 | 0 | 0 |
| 4096 container queries | none | 7/0/0, 7 | 0 | 0 | 0 |

Two readings matter for the slices.

* **Reason 64 is mostly bookmarks.** nome's UA sheet gives `h1`-`h6` a
  `bookmark-level` (D958, SPEC 2.3's outlines from headings). So any unit
  that holds a heading carries 64: 199 tracked documents, 85 small ones,
  every book. A bookmark in a unit needs the outline stack (EW7(f)) and
  the outline's records in the writer (EW9). For the books it changes
  nothing, because their internal links (8) need EW9 anyway. The
  ledgers' headings (the cover `h1`, the statement `h2`) are in the
  skeleton, which is the frame's.
* **Every book has unit reasons**: 8 (the table of contents and the
  `a.ref` links), 32 (`.aside`), 64 (headings). The realistic books add
  4 (`target-counter`), 16 (`float: footnote`) and 512 (`article { page:
  chapter }`). Their units are chapters (97 for book96, at about 7
  pages each), so no unit is above a window.

### 10.4 Admissions

**EW2 alone** admits the documents with no unit or document reasons
whose spine is a row group of rows, if D1818's byte screen also passes.
The byte screen is `pl-frame`, `pl-safe` and `pl-chunk` on the
document's own bytes, split at its one `<tbody>`. EW2 admits exactly the
four ledgers: `200-auto`, `200-fixed`, `200-declared` and `2000-auto`.
It admits no tracked input, no small document and no book.

* **Tracked: 0 of 1,527.** None is above the threshold. 27 tracked and
  15 small documents have the ledger's shape and would qualify if they
  were long enough.
* **Bulk inputs: 4 of 13** (the ledgers and the books), which is 31% of
  the documents, 58,028 of 58,540 units (99%) and 2,929 of 6,388
  estimated pages (46%). The books need the general path.
* **The byte screen and the census agree** on all 1,740 documents. No
  document passes one and fails the other. So on this corpus, EW2 can
  route on the byte screen before any parse, and the census confirms the
  choice. The census is not needed in the render path. It would need the
  whole DOM and cascade, which is the peak EW2 exists to avoid.

**The general path** admits a document at slice k when every reason other
than the threshold is lifted by k or earlier. EW5 is the earliest, since
it is the window loop.

| After | Tracked | Small | Ledgers | Books (above two windows) |
| --- | --- | --- | --- | --- |
| EW5 | 793 (1,933 units) | 100 (955) | 0 | 0 |
| EW6 | 793 | 100 | 0 | 0 |
| EW7 | 939 (3,264) | 200 (1,673) | 4 (58,028) | 0 |
| EW8 | 939 | 200 | 4 | 0 |
| EW9 | 998 (6,353) | 200 | 4 | 9, 6 above (488 units) |
| EW10 | 998 | 200 | 4 | 9, 6 above |

At EW9, 529 tracked documents still hold a reason that no slice lifts:
mostly 256 (474 have an absolutely positioned box whose containing block
is the initial one or the spine, the WPT positioning tests), then 128
(39) and 4096 (7). On the general path, the ledgers need only EW7, for
their skeleton's string and named page. The books need EW9, with EW6
for pages that break inside a chapter (§5).

### 10.5 What EW2 needs

* Routing in four hosts: an eager `Render`/`RenderTo` whose source
  passes the byte screen (one `<tbody>`, a `pl-frame` head, `pl-chunk`
  rows, a `pl-safe` rest) and whose size passes the threshold goes
  through `render_windows`, with the document's own bytes as a
  replayable source. Owner decision 1 makes the threshold configurable;
  the census's two windows is a candidate default. The rows are counted
  from `pl-chunk`'s row ends, so the threshold needs no DOM.
* Skeleton reasons are the frame's: on every ledger they are 64 (the
  `h2`'s `string-set`, and the headings' bookmarks) and 512 (the cover's
  `page: cover`), which D1818's frame already renders.
* The margin's `counter(pages)` (on all four ledgers) needs D1818's
  count pass or held pages (owner decision 2).
* Gates as §5 lists them. `bb eagerwin ledger` reproduces the ledger
  rows here.


## 11. EW2 landed (D1876, D1877)

### 11.1 The route

`Render` and `RenderTo` on the four native engines try the route after the
generator's windows and before the whole path. It is decided on the bytes,
before any parse:

1. **No other configuration.** No expander or generator, no `Packs`, at most
   one user sheet, no setting but `eager-window-pages`, and an empty job (no
   encryption, object streams, Factur-X, attachment or output intent). The
   job rule is new in D1876: with `object-streams: on` the windowed write
   pass crashed (index out of range in the xref) on the 3,000-row ledger.
   The generator's windows take the same rule now.
2. **The screen** (`pl-document`, kin/pull.kin). The source is lowered
   byte for byte (`pl-lower`, ASCII only, so the offsets stay the
   source's). It must hold exactly one `<tbody`, and it must be a bare
   `<tbody>`. The head up to it needs a `<table>`, a `<thead>` and a
   `<tfoot>`, and nothing `pl-safe` refuses. The rows run from there to the
   last `</tbody></table>` and must pass `pl-chunk` as one range
   (`pl-chunk-in`, in place). The rest after it passes `pl-safe`. This is
   the census's `ew2Bytes`, which now calls `pl-document` itself, and it
   still admits exactly the four ledgers (`bb eagerwin ledger`).
3. **The threshold** (`pl-over`). The rows must be more than
   `eager-window-pages` × `gr-rows-guess` (32). The setting is kind 14 of
   `nome.settings`, 0 through 1,000,000. Its default is 128, two windows of
   `pw-pages`, as the census proposed. `0` windows every admitted document,
   which is the override the identity checks use.

The loop is D1818's, with the source's bytes standing in for the
generator. The resident rows are always one byte range [lo, hi) of the
source's rows. A fetch moves hi forward by `pl-want` rows, using the row
ends the screen recorded. A cut moves lo forward by `pl-advance`'s cut.
Each window document is head + source[lo, hi) + tail, expanded and
projected as a document of its own. The cursor (`st`, `summary`, the eight
PDF arenas) carries the page offset, the page total, the column summary,
the predecessor rows and the writer state. Measure, count and write are
D1818's passes. The same bytes are read in every pass, so a digest
mismatch (`pl-end`) is a nome bug. A decline (`pl-reason`) before the
write pass's first byte renders the document whole. After that byte,
under `RenderTo`, it is `emit-incomplete`.

### 11.2 `counter(pages)`: the count pass, not held pages

The ledgers' margin `Page X of Y` comes from D1818's count pass
(`pl-total`), not from held pages. Held pages are D1761's slices 1-3
behind `ep-hold-pages`. Their slice 4 (in-round emission, the held
stream made the written one) is not built, and it is not a routing
change. This is the gap against owner decision 2. With held pages, the
automatic ledger would take two reads instead of three (measure, write),
and a known-width ledger one read instead of two. That would remove about
a third or a half of the windowed CPU below. It belongs to EW8's held
form.

### 11.3 Byte identity

* `bb bglazy`, Go arm (`eagerOracle`). The 3,000-row plain ledgers in the
  three width forms (below the default threshold) and the 200-page
  automatic ledger (above it) are each rendered three ways: forced (`0`),
  at the default, and whole (1,000,000). The default must window only the
  200-page ledger. Forced must write at least two windows. All three PDFs
  must be equal. On the automatic 3,000-row ledger, `object-streams` and
  `pdf-ua` keep the whole path even when forced: no window is written and
  the bytes are the whole render's. Every tracked input that passes the
  screen is also rendered forced and whole. None passes today.
* `bb bglazy`, four hosts. The 3,000-row ledgers in all three widths go
  through each driver's `Engine.Render`, windowed (`0`) and whole
  (1,000,000). The two PDFs must be equal, and each host's must equal Go's.
  The windowed render runs under `NOME_LIMIT_NODES=70000`: the whole
  document breaches that, and a window does not. The same render with the
  threshold out of reach must breach `nodes`. That shows each host took the
  route.
* **The census's 27 tracked and 15 small documents of the ledger's shape
  do not pass the byte screen.** None has the frame's repeated `<thead>`
  and `<tfoot>`, or plain rows. So the forced variant over them, and over
  every tracked input, routes nothing, and the four-host inventory with
  `--expect-identical` is unchanged by construction.
* At 1,977 and 10,724 pages, the windowed PDF has the whole render's
  SHA-256 on both hosts (§11.4).

### 11.4 Peak and CPU (D1877)

The method is D1833's. These are single runs, one at a time, on the
loaded machine, on this change. "Whole" is the same binary with
`eager-window-pages=1000000`, so it takes today's path: the screen runs
and refuses on the threshold. Rust uses `Engine::render_to` into a
buffered file with D1758's counting allocator, and the figure is the
whole run's peak live requested bytes. Go uses `RenderTo` with `GOGC=20`
and `GOMEMLIMIT=12500MiB`, sampling live heap objects every 5 ms. CPU is
user plus system time from `/usr/bin/time -lp`. In each row, the windowed
and whole PDFs have one SHA-256. Raw lines are in
[data/d1876/measurements.txt](data/d1876/measurements.txt).

| Pages | Host | Windowed CPU s | Whole CPU s | Ratio | Windowed peak MiB | Whole peak MiB | Windowed MB/page | Whole MB/page |
|---:|---|---:|---:|---:|---:|---:|---:|---:|
| 1,977 | Rust | 49.96 | 23.11 | 2.16× | 131.9 | 992.1 | 0.0667 | 0.502 |
| 1,977 | Go | 112.94 | 48.22 | 2.34× | 188.6 | 1239.7 | 0.0954 | 0.627 |
| 10,724 | Rust | 229.56 | 111.46 | 2.06× | 174.5 | 4480.9 | 0.0163 | 0.418 |
| 10,724 | Go | 481.56 | 217.72 | 2.21× | 277.8 | 5364.4 | 0.0259 | 0.500 |

The Rust figures are what §0 and §5 projected for EW2: 0.066 a page at
1,977 pages (projected ~130 MiB), and 174.5 at 10,724 (projected ~185).
The whole render at 1,977 pages peaks at 992.1, which is D1866's 991.1. A
windowed render holds about one generator window, D1819's 116 MiB, plus
the source string. The source is 12.8 MiB at 1,977 pages and 57 MiB at
10,724, and that difference is the 42.6 MiB between the two Rust rows.
The CPU ratio, 2.06-2.34×, is inside the plan's 1.6-2.8× and close to
D1833's automatic-width generator (2.12× Rust, 2.78× Go at 1,977 pages):
the automatic ledger is read three times (measure, count, write).

### 11.5 What is left of EW2

* Held pages for `counter(pages)` (§11.2; owner decision 2). The count
  pass stays until EW8's held form lands.
* The CLI. Its HTML render is the staged path (`expand`, `resolve`,
  `project`, `emit`) for its warnings and its lazy report. Only a file
  generator goes through `try_render_windows`, so a ledger file given to
  the CLI still renders whole. Routing it means carrying the
  missing-glyph warning out of a windowed render. DONE D1885 (§13.3).
* The job rule. DONE D1884 (§13.1, §13.2): the windowed writer now
  carries a held file, and the rule admits what it carries.
* The source string stays resident (0.0065 MiB a page in Rust). A
  streamed source would need a reader port, which no SDK has.

## 12. EW3: the cascade output census and what it gave back (D1882, D1883, D1888, D1889)

### 12.1 The census

The tool is [census.py](data/d1882/census.py). It patches the Rust
driver the way D1866's inventory does and, at `project-doc` and
`emit-doc`, prints every per-node cascade arena of the Document cell by
cell. For each arena it reports the bytes a node, how many distinct rows
it holds, and whether each row is a function of the node's style class
(`nome.styleshare`: parent class, node kind, own style rows; `ut_share[1]`
holds each node's class). The tree is main b9d64081b. The output hashes
are D1866's (`3803f3cde4944480` for the ledger, `f3396b90da77b209` for
book96). Raw data: [census-ledger2000.txt](data/d1882/census-ledger2000.txt),
[census-book96.txt](data/d1882/census-book96.txt), and the 40 small
documents summed in [census-small40.txt](data/d1882/census-small40.txt).

Ledger, 2,000 pages (1,977 actual): 1,199,311 nodes and 65 classes.

| Arena | MiB | B/node | Distinct rows | Function of the class | Readers after `su-fill` / the box tree |
| --- | ---: | ---: | ---: | --- | --- |
| style (D1624 packed) | 62.4 | 54.6 | 27 runs over 601,933 elements, 6.82 rows a node | runs repeat by class; rows contiguous by element | every `sv-*` reader to the end of the render |
| style_index (chains) | 39.2 | 34.3 | 2,097,152 buckets + 8,180,796 links | no | `sv-first`/`sv-step` (computed.kin only) |
| ut_rows (computed text) | 32.1 | 28.1 | 65 blocks (44 distinct), 1,199,287 sparse rows, all `font-variant-numeric` | yes, 0 nodes not | many readers of the sparse footer |
| ut_share0 (`sy-index`, rows by element) | 35.8 | 31.3 | | | none after the table is complete |
| ut_share4 (`su-fill`'s footer key) | 22.9 | 20.0 | a copy of the sparse footer | | `su-footer-kept` only |
| disp (dp-size 7) | 32.0 | 28.0 | 8 | yes, 0 not | the box tree; the lazy order and cut |
| cw6 (writing modes) | 9.2 | 8.0 | 1 | yes | `pj-step` |
| share1 (class, rep) | 9.2 | 8.0 | 65 | | the classification |
| pgen (packed) | 4.6 | 4.0 | 1 | yes | `pg-cell` |
| slot_of, ut_sizes, ut_lens | 4.6 each | 4.0 | 1, 4, - | yes, yes, - | the computed-text readers |

book96 (103,037 nodes, 171 classes) has the same shape at a smaller
scale. Its style rows are 2.86 a node and still contiguous by element,
with 4,292 tail rows from generated content. It has 5,182 sparse rows.
pgen is the one arena that is not a class function there: 6,354 distinct
rows on 10,056 nodes of generated content. Over the 40 small documents
(4,260 nodes, 1,140 classes), no node of any per-node arena breaks the
class function.

### 12.2 What was given back

Not every arena that is a function of the class has to become a class
index. Three of them had no reader left once their phase was over, so
D1882 frees them instead of packing them:

* **`sy-index` (ut_share0), 35.8 MiB.** It is the classification's rows by
  element. Once the dense table is complete, `su-fill` drops it
  (`cells-drop`, `cells-trim`). `sy-classify` already rebuilds it whenever
  it is empty or the style row count has moved, so a later DOM growth
  (generated content, D1683) still finds it.
* **`su-fill`'s footer key (ut_share4), 22.9 MiB.** D1500's key was the
  head plus a copy of the sparse footer, so a footer rewritten in place
  would be rebuilt. The one writer that rewrites footer rows in place
  (`ul-settle`) acts only on a text holding `ut-mixed-mark`. So the key is
  now the head, a flag, and the copy only when the table holds that mark.
  The ledger holds none.
* **disp, 32.0 MiB.** The four hosts drop it after `pg-pack` in the box
  tree, unless the box tree is lazy (a held unit's lazy order and cut
  read it again). `Display` rebuilds it if a caller asks.
* **Rust's copies.** `box_tree` now lends the Document's disp and dense
  pgen to `bt-build`/`lz-box-tree` instead of cloning them (both copies
  were transient at the input phase, which is why D1882's input peak
  fell 168.5 MiB and its prelude 102.9), and `project_step` lends `cw[6]` to
  `pj-step` instead of cloning it (`wm_table`, 9.2 MiB). Go shared these
  pointers already.

D1883 replaces the one real index:

* **The style index by element range.** The cascade writes an element's
  rows together and in element order, so the candidates for (el, prop)
  are a range of rows. The new form is `[magic E covered B][E+1 starts][B
  heads][links for the rows past covered]`. It is used when the longest
  prefix of rows whose element does not go down covers more than the
  elements. Rows past that prefix (generated content, a host block at a
  time) are chained as before, in buckets sized to at least a sixteenth of
  the prefix, so `sv-index-more` appends without a rebuild. `sv-first`
  starts at the element's range. `sv-step` walks the range, then the tail
  chain. An arena that does not meet the condition keeps the chain form.
  Every answer is the scan's, which kin/cascadelooptest.kin's new law
  checks over every (element, property, origin, kind) of a 40-element
  fixture, after appends, after a rebuild, and with a far-element arena
  that keeps chains. The ledger's index goes from 39.2 MiB to 6.6.

Left as they are: style (62.4 MiB) and the computed-text table. Their
rows repeat by class, but they have readers to the end of the render
in kin modules that read them raw (eight read the sparse footer
directly). Packing them means a class indirection in every one of those
readers. That is §12.7's rest.

### 12.3 Peak, Rust and Go

The method is D1866's (§1.1) for Rust: the counting allocator and the
inventory marks ([inventory.py](data/d1882/inventory.py), re-anchored
for the borrowed `wmd`, built by [invbuild.sh](data/d1882/invbuild.sh)).
For Go it is D1854's sampler (GOGC=20, live heap objects every 5 ms).
Each render was run once, one at a time, on the whole path
(`NOME_RENDER_LAZY=1 --stage=render`, base b9d64081b; the driver's
`--stage=render` does not take EW2's route). Base is main, D1882 is the
first commit, and EW3 is both. All hashes are equal in each row. Raw:
[ledger2000-main.inv](data/d1882/ledger2000-main.inv),
[ledger2000-a1.inv](data/d1882/ledger2000-a1.inv),
[ledger2000-a2.inv](data/d1882/ledger2000-a2.inv) and
[heap.txt](data/d1882/heap.txt).

Rust, ledger 2,000, by phase (peak / live after, MiB):

| Phase | Base | D1882 | EW3 (D1882 + D1883) | Change |
| --- | ---: | ---: | ---: | ---: |
| parse and cascade (`before-boxes`) | 522.7 / 514.7 | 522.7 / 514.7 | 484.0 / 476.0 | -38.7 |
| box tree, used values (`project-doc`) | 947.0 / 706.9 | 778.5 / 604.6 | 739.7 / 565.8 | -207.3 |
| `pj-step` entry | 880.4 / 598.1 | 777.5 / 495.2 | 744.9 / 462.6 | -135.5 |
| **prelude** (`prelude-end`) | **991.1** / 806.5 | **888.2** / 703.6 | **855.5** / 671.0 | **-135.6** |
| rounds (`loop-end`) | 912.5 / 856.7 | 809.6 / 753.8 | 776.9 / 721.2 | -135.6 |
| post-round placements | 879.0 / 640.2 | 776.1 / 537.3 | 743.5 / 504.7 | -135.5 |
| emission setup (`emit-doc`) | 689.3 / 556.6 | 586.4 / 462.9 | 553.8 / 430.3 | -135.5 |
| page writer (`ep-pages-flushed`) | 937.2 / 909.6 | 843.5 / 815.8 | 810.8 / 783.2 | -126.4 |

Every phase gives back between 126 and 207 MiB, inside the plan's -135 to -240.
The prelude is still the peak, now 0.433 MiB a page instead of 0.501.
The input phase gives back the most because the two Rust clones were
transient there.

Whole-run peaks:

| Input | Host | Base | EW3 | Change | MiB a page, base -> EW3 |
| --- | --- | ---: | ---: | ---: | --- |
| ledger 2,000 (1,977 pages) | Rust | 991.1 | 855.5 | -135.6 (-13.7%) | 0.501 -> 0.433 |
| ledger 2,000 | Go | 1,246.8 | 1,092.3 | -154.5 (-12.4%) | 0.631 -> 0.553 |
| ledger 10,000 (10,724 pages) | Rust | 4,479.9 | 3,878.2 | -601.7 (-13.4%) | 0.418 -> 0.362 |
| ledger 10,000 | Go | 5,363.3 | 4,769.4 | -593.9 (-11.1%) | 0.500 -> 0.445 |
| book96 (675 pages) | Rust | 240.6 | 232.1 | -8.5 (-3.5%) | 0.356 -> 0.344 |
| book96 | Go | 330.4 | 323.6 | -6.8 (-2.1%) | 0.489 -> 0.479 |

D1882 alone was 888.2
(Rust) and 1,129.6 (Go) on the 2,000-page ledger, and 234.8 and 329.2 on
book96. The book gains little because its cascade output is small next to
its text cache (§1.4).

### 12.4 CPU

Interleaved base/EW3 pairs, alternating which goes first, five pairs a
row, on the loaded machine. CPU is user plus system time, and
instructions are retired instructions, both from `/usr/bin/time -lp`.
The minimum of the five is shown. Raw: [cpu.txt](data/d1882/cpu.txt),
[cpu.sh](data/d1882/cpu.sh).

| Input | Host | CPU s base / EW3 | Instructions G base / EW3 | Instructions |
| --- | --- | ---: | ---: | ---: |
| ledger 2,000 | Rust | 32.98 / 33.65 | 366.08 / 372.58 | +1.78% |
| ledger 2,000 | Go | 53.82 / 54.24 | 703.07 / 714.03 | +1.56% |
| book96 | Rust | 2.94 / 3.29 | 33.99 / 34.61 | +1.83% |
| book96 | Go | 5.73 / 5.78 | 64.66 / 65.78 | +1.74% |

D1882 alone costs nothing. On Rust, D1882 by itself retires 365.10 G on
the ledger (-0.27%, with the clones gone) and 34.08 G on book96. The
1.6-1.8% belongs to D1883. A ranged lookup walks every row of the
element, 6.82 a node on the ledger, where a bucket chain walked only the
rows that hashed with (el, prop). That is the price of 32.6 MiB (3.3% of
the peak). A per-element property mask would win most of it back, but at
a cell a node. CPU time moves within the machine's noise (the book's
Rust minimum, 2.94 s, is one fast run).

### 12.5 The guard

`bb limits memory` has a new row. It projects the table document at 200
and 800 rows (24 classes in both) and reads the new internal accessor
`Document.CascadeArenas`. Between the two documents, the footer key, the
rows by element, the classes, their buckets and the display arena must
each grow by less than one cell per added node. The style index must grow
by fewer cells than the style rows added. Today the five arenas add 0
cells over 8,070 nodes, and the index adds 14,214 cells for 66,630 rows.
Each of the four mutants turns it RED
([mutants.txt](data/d1882/mutants.txt)):

| Mutant | Gate | Says |
| --- | --- | --- |
| the rows by element kept (no `cells-drop`) | `bb limits memory` | per-node share-byel: 74,700 cells over 8,070 nodes |
| the key always copies the footer | `bb limits memory` | per-node share-key: 40,200 cells |
| disp kept after the box tree (Go) | `bb limits memory` | per-node disp: 56,490 cells |
| the style index always chains | `bb limits memory` | style index: 164,934 cells for 66,630 rows |
| `sv-step` walks one row past the range | `kin/scripts/unit go` | RED |
| `sv-first` ignores the range | `kin/scripts/unit go` | the scan's row: 387 lookups differ |

No stride changed (dp-size 7, pg-stride 21, ut-stride, tc-stride 26). So
`lk-node-ceiling` (arena ceiling / tc-stride) and docs/limits.md stand
as they are.

### 12.6 Bytes

No PDF changed. The ledger at 2,000 pages and book96 have main's hashes
on Go and Rust. The 40 small documents and book96 have main's hashes on
all four hosts ([identity.txt](data/d1882/identity.txt)). Remote
inventory run 51696519794, rebased on af4cd1687, found 1,834 of 1,834
PDFs byte-identical, and the four hosts agree on every one
([inventory-summary.json](data/d1882/inventory-summary.json),
[gates.txt](data/d1882/gates.txt)).

### 12.7 What was left of EW3 after D1883

The first two items below were done by D1888 and D1889 (§12.8); §12.8.6
is what is left now.

* **Style rows by class** (62.4 MiB on the ledger, 0.033 MB a page): a
  class's run once, plus an element-to-class cell. Every `sv-at` reader
  goes through the run. The run directory (D1624's blocks) is already
  nearly that. What is missing is the element's own row number, which
  the cascade's origin/specificity order and `sv-find` both return.
* **The computed-text table by class** (32.1 MiB): the block index is
  already one block a class (65 blocks, 44 distinct contents). The sparse
  footer has 1,199,287 rows, one a node, all of one slot. It is read raw
  by eight modules (cssbreak, filtervalue, fontfeatures, htmltransform,
  margin, shadowvalue, unitfaces, usedlen). Packing it needs one accessor
  for all of them first.
* **cw6, slot_of, ut_sizes and the packed pgen** (about 23 MiB together,
  each with 1-4 distinct rows on the ledger): small class indices. Each
  is worth about 1/40 of the peak.
* The guard reads Go's arenas. Rust's clones in `box_tree` are covered by
  the Rust peak above, not by a row.

### 12.8 The style rows and the sparse footer by class (D1888, D1889)

#### 12.8.1 What changed form

**The style arena: a directory an element (D1888).** D1624's packed
arena kept a row directory: two cells a row (the element, and the
offset of the row in a block of seven-cell rows shared by every run
with the same content). On the ledger the cascade writes each element's
rows together and in element order, and every element of a class has
the same run. So kin/computed.kin now packs such an arena as
`[magic -1888001 R T E][E pairs (start, block)][blocks][dense tail]`:
two cells an ELEMENT, not two cells a row. Row numbers do not change,
so the index, the cascade's origin and specificity order and
`sv-find`'s answer are the same rows. The element of row r is the last
element whose start is at most r (`sv-cl-el`: an interpolation guess,
a gallop, then halving). A reader that already knows the element skips
the search (`sv-at-of`, `sv-row-base-of`), and a reader walking the rows
in order passes the element of the row before (`sv-el-near`), which is
almost always the answer or one of the next few. `styleshare`'s
`sy-index`, `sy-hash` and `sy-rows-same`, `su-fill`'s two row walks,
`fg-declared`, `gn-bookmark-names`, `sv-find`, `layer-below` and
`cv-specified` were moved to these. An arena whose rows are not so
grouped (an element going down, or one element in two places) keeps
D1624's row directory, as does the lazy order while it edits rows: it
converts to the row directory (`sv-cl-rows`), works, and converts back
(`sv-cl-compact`) when the result is grouped.

**The style index takes the arena's starts (D1888).** D1883's ranged
index held its own E+1 starts. The new form (`[magic -1888002 E C B
M][M masks][B heads][links]`) reads them from the arena, and adds one
mask a block row: bit `(prop & 31) mod 30` of each property the run
holds. A lookup whose bit is not in its element's run skips the range.
`sv-find` reads an element's own rows in its run's block, without a
directory read a row (`sv-find-run`), then the chain past the covered
rows as before. M is the blocks' rows (399 on the ledger), not the
elements.

**The computed-text footer by block (D1889).** The sparse footer had one
record a node and slot (`[node slot from len writer]`, 1,199,287 rows on
the ledger, all of one slot). Its nodes already have one block a class.
kin/usedtext.kin now keys it by block (`[block slot from len writer-code
rep]`, trailer -1889001) when no text holds `ut-mixed-mark` and every
node of a block has the same rows; the writer is kept as a distance
(`ut-writer-code`), so it is the same for every node of the block. The
presence table still counts node rows, so `ut-sparse-count` answers as
before. Eight modules read the footer raw. They now go through one set of
accessors (`ut-sparse-head`, `-step`, `-node`, `-lower`, `-mine`,
`-writer`, `ut-sparse-end`): cssbreak, filtervalue, fontfeatures,
htmltransform, margin, shadowvalue, unitfaces and usedlen. `ut-local`
expands a block-keyed footer to node rows before it edits one.

#### 12.8.2 Peak

Same method as §12.3: Rust's counting allocator, Go's sampler at
GOGC=20, one render at a time, the whole path
(`NOME_RENDER_LAZY=1 --stage=render`), with EW2's window route turned
off (`NOME_SETTING_EAGER_WINDOW_PAGES=1000000`; without it the ledger
takes D1877's route and peaks at 133 MiB). Base is main 47a6a1200. All
hashes are equal in each row. Raw: [heap.txt](data/d1888/heap.txt).

| Input | Host | Base | D1888 | D1888 + D1889 | Change | MiB a page |
| --- | --- | ---: | ---: | ---: | ---: | --- |
| ledger 2,000 (1,977 pages) | Rust | 855.5 | 797.7 | 774.8 | -80.7 (-9.4%) | 0.433 -> 0.392 |
| ledger 2,000 | Go | 1,051.7 | 1,001.9 | 956.8 | -94.9 (-9.0%) | 0.532 -> 0.484 |
| ledger 10,000 (10,724 pages) | Rust | 3,878.2 | -- | 3,515.2 | -363.0 (-9.4%) | 0.362 -> 0.328 |
| ledger 10,000 | Go | 4,769.8 | -- | 4,612.3 | -157.5 (-3.3%) | 0.445 -> 0.430 |
| book96 (675 pages) | Rust | 232.1 | 230.2 | 230.1 | -2.0 (-0.9%) | 0.344 -> 0.341 |
| book96 | Go | 324.9 | 324.0 | 323.1 | -1.8 (-0.6%) | 0.481 -> 0.479 |

The census put 94.5 MiB on the two arenas. The Rust peak gives back
80.7: what stays is the element directory itself, two cells a node
(9.2 MiB), and the footer's block records. This Go base (1,051.7) is
lower than §12.3's (1,092.3), measured on another tree and machine
load. Go's sampler sees the 10,000-page peak in a phase where the
packed arenas are a smaller share.

#### 12.8.3 CPU

Interleaved base/new pairs as §12.4, five a row, minimum shown. Raw:
[cpu.txt](data/d1888/cpu.txt).

| Input | Host | CPU s base / new | Instructions G base / new | Instructions |
| --- | --- | ---: | ---: | ---: |
| ledger 2,000 | Rust | 27.61 / 28.49 | 373.32 / 370.92 | -0.64% |
| ledger 2,000 | Go | 50.39 / 49.80 | 716.00 / 707.84 | -1.14% |
| book96 | Rust | 3.15 / 3.05 | 34.70 / 34.53 | -0.48% |
| book96 | Go | 5.58 / 6.12 | 66.04 / 65.53 | -0.78% |

The first build of D1888 + D1889 (every reader through the search)
retired more: +5.4% on the Rust ledger (373.0 -> 393.0 G), +3.1% Go,
+3.5% / +1.7% on book96. The run mask was then worth 1.5% on its own
(399.5 G without it, 393.5 with it, one interleaved pair; it is kept).
A profile put the rest in `sv-cl-el` called from walks over every row
(`sy-index`, `su-fill`, `gn-generate`). The walk's hint and the
in-block `sv-find` turned it into a gain of 0.5-1.1%, which wins back
about half of D1883's 1.6-1.8%. CPU time moves within the machine's
noise.

#### 12.8.4 The guard

`bb limits memory`'s D1882 row now also bounds the packed arenas
between the 200- and 800-row table documents. The style arena must grow
by fewer than three cells a node added: two today, 16,140 over 8,070
nodes. The style index past its chain heads must grow by less than a
cell a node: 0 today. The computed-text table must grow by fewer than
three cells a node: 16,140. Rust has the same row (`kin/scripts/limits.rs`
scenario `memory-arenas`, through a hidden `Document::cascade_arenas`).
Mutants ([mutants.txt](data/d1888/mutants.txt)):

| Mutant | Gate | Says |
| --- | --- | --- |
| style packed by row (D1624's magic) | `bb limits` | style rows by row: 133,260 cells over 8,070 nodes |
| `su-fill` never keys the footer by block | `bb limits` | sparse rows by node: 56,340 cells |
| the index never takes the arena's starts | `bb limits` | 8,070 cells past its chain heads |
| `sv-cl-el`'s halving takes `<` for `<=` | `kin/scripts/unit` | RED (see below) |
| `ut-sparse-classify` ignores a row's length | `kin/scripts/unit` | RED |
| a run's mask from its first row only | `kin/scripts/unit` | RED, two laws |
| the walk's hint taken unchecked | `kin/scripts/unit` | RED |
| `sv-find-run` reads a run one row short | `kin/scripts/unit` | RED, three laws |

The `sv-cl-el` mutant SURVIVED the first laws: their fixture's elements
were even, so the guess was always right and the halving never met a
start equal to the row. kin/cascadelooptest.kin
`test-an-uneven-directory-finds-each-rows-element` (one element of forty
rows, forty of one, row-less elements at the end, every hint) turns it
RED.

#### 12.8.5 Bytes

No PDF changed. The ledger at 2,000 and 10,000 pages and book96 have
main's hashes on Go and Rust (heap.txt). Remote inventory run
51717799272 (base 47a6a1200) found 1,834 of 1,834 PDFs byte-identical, and the four hosts
agree on every one ([inventory-summary.json](data/d1888/inventory-summary.json),
[gates.txt](data/d1888/gates.txt)).

#### 12.8.6 What is left of EW3

* **cw6, slot_of, ut_sizes and the packed pgen** (about 23 MiB on the
  ledger, each with 1-4 distinct rows): small class indices. Not done:
  `ut_sizes` alone has readers in most of the text modules, and none of
  the four is a clean single-accessor change like the footer was.
  book96's pgen must stay per element (generated content).
* **The element directory** (9.2 MiB, two cells a node) could be one
  cell (a class number into a run table) if the row numbers were the
  run's. They are not: every cascade order and `sv-find` caller holds
  rows by number.
## 13. The rest of EW2 (D1884, D1885)

### 13.1 The crash under `object-streams`

With `object-streams: on` and the job rule lifted, the forced windowed
render of the 3,000-row automatic ledger panicked in the write pass:
`index out of range [897881] with length 890637`, in `pd-pack-rest`.
The cause is in `ef-emit-held` (`nome.emitfile`). A write window that is
not the last ended with `pw-flush out fxref` unconditionally, handing the
bytes it wrote to the sink. That is right for a file that streams, and
wrong for a HELD file (`pd-streams-file` 0: object streams, encryption,
PDF/X, a PDF/A or UA claim), which the end reads back whole by offset:
`pd-pack-rest` moves every non-stream object into object streams by its
xref offset, `pc-pass` rewrites the file for encryption. After the first
window the offsets were the file's and `out` held only the last window's
bytes, so the pack indexed past its end. The writer's arenas (`fxref`,
the page index, the font state) were carried; the file itself was not.

The fix has two halves. Kin: a window that is not the last flushes only
when the file streams, and `ef-step` drains `out` to the sink only when
the file streams or the window is the last. Hosts (plumbing): a window's
`out` is the window's own `held` arena, which the host carries from one
write window to the next as it carries the eight writer arenas (Go
`genWindow.held`, Rust `GenWindow::held`, Java and C# `GenWindow.held`);
the host's trailing put of what the port left in `out` skips a window,
whose last `ef-sink-rest` drains it. A held windowed file is in memory
until its end, as the whole render's is.

Encryption then still differed: each write window's emission drew its own
entropy (`withEntropy`), so with a source that gives other bytes each draw
the last window's keys were not the whole render's. The render now draws
once, at its first write window, and keeps that job for the rest (four
hosts). `FixedEntropy` answers every draw alike, so the Go arm of `bb
bglazy` uses a counting source.

### 13.2 What the job rule admits

`jb-windowed` (`nome.pdfjob`) replaces the empty-job rule in
`onlyWindowSetting` / `only_window_setting`, so it guards D1818's
generator windows too. Measured on the automatic 3,000-row ledger, forced
windowed against whole (the Go host, the rule lifted in scratch):

| Job input | Windowed = whole |
|---|---|
| `object-streams: on` | crashed before; equal after |
| `encryption: aes-256` with a password, `permissions` | differed (entropy per window); equal after |
| `object-streams` and `encryption` together | equal |
| an attachment | equal |
| `rendering-intent`, `black-point-compensation` | equal (inert without a conversion) |
| `pdf-ua: yes` (a setting) | differs: 3,474,901 bytes against 5,028,382 |

Admitted: object streams, encryption with its passwords and permissions,
attachments, the rendering intent and black point compensation, and the
engine's entropy record. Kept whole: imposition (`signature`, `creep`,
`sheet-size`: its pages are read back from the spill as sheets), the
colour conversion, PDF/X, the output intent and its condition (not
checked; they need a press profile), Factur-X (its PDF/A-3 claim is a
setting the windows refuse anyway), numeric output choices and a
document's colour profile table. PDF/UA stays declined: its structure
tree is a whole-document record, EW7(f)/EW9's.

### 13.3 The CLI and the other entry points

The CLI's HTML render (no generator, no `--lazy-report`) now tries the
Rust engine's hidden `try_render_eager` first. Its write windows' warnings
are taken as the staged path would print them:

* the missing-glyph warning, joined. `pj-missing-pairs` makes a
  projection's list portable (each character with its element's
  `font-family` text); `pj-missing-join` adds a window's list to the
  render's; `pj-pairs-text` words it -- and `pj-missing-text`, the whole
  render's own warning, is now those two calls, so the windowed and the
  whole words come from one function. The whole render lists every
  character a window does, and words them by character, so the join is its
  list except where the render's met order decides: two windows naming one
  character in different families, a full window list, a join past
  `tf-missing-cap`. Those decline.
* missing hyphenation or segmentation, and (with prince-compat a setting
  the windows refuse) the Prince warning: any of them in a window
  declines.
* a missing glyph while the CLI has a `Packs` to ask (no lockfile): the
  pack answer reads the whole projection, so the windows decline.

A decline after bytes reached the part file is harmless: the CLI discards
it and renders the staged way, so its output never changes.

FOUND HERE: today the join only ever joins empty lists on a real ledger. A
row with a character no face draws (Cherokee, say) or text that shapes
(Devanagari) is layout feedback for the windows: `pj-text-final-ok` answers
0 for the window, and the cursor declines in its count pass
(`pl-layout-feedback`, reason 4), before the write pass takes any warning;
the document renders whole. A missing glyph in a margin box is in neither
render's warning. So `bb cli` checks the CLI's file and warning against the
whole render's on a Cherokee ledger with and without a lockfile, and the
join is the kin laws' (`missingjointest`) until a window keeps such text.

CLI peak on the 2,000-page ledger (1,977 pages; one run each, one at a
time, the loaded machine; "whole" is the same binary at
`eager-window-pages=1000000`, which takes the staged path the CLI always
took; [data/d1885/cli-peak.txt](data/d1885/cli-peak.txt)): maximum
resident set 1,459.7 -> 276.8 MiB, peak memory footprint 1,208.2 -> 92.8
MiB, CPU 38.06 -> 86.71 s (2.28x), one SHA-256. The C ABI
(`nome_render`, `nome_render_to`), Dart (over the C ABI), the pod and
WebAssembly's synchronous `nome_render` call `Engine::render`/`render_to`
and take the route. The JavaScript SDK renders the staged way
asynchronously (fonts and assets are supplied between rounds) and does
not; routing it needs an async window loop like the generator's
`nome_window_open`.


## 14. EW4: the window document builder (D1890, D1891)

EW4 builds the small document a window projects. It takes a resident
document as `Render` holds it just before the box tree, and the census's
units (§9), and makes the document of the skeleton plus units [a, b): its
nodes renumbered, its cascade output copied by class from the resident
arenas, no cascade run again. Nothing renders through it yet. EW5's window
loop is the first user.

### 14.1 The builder (`nome.ewslice`)

`nome.eagerwin` already has an `ew-slice` (a reason mask to its slice,
§10), so the builder is the sibling module `nome.ewslice` and its names
are `ews-*`.

* **Owners** (`ews-owners`). A census ordinal's DOM node is recorded by
  the walk that makes the tree (`ew-tree-ids`, the same walk as `ew-tree`).
  Units' nodes take their unit, the census's other nodes (above the spine,
  the spine's header, attached text) the skeleton. Then the nodes the census
  does not see: a detached generated node (`::before`, `::marker`, a
  wrapper) takes the owner of the element whose `pgen` names it, a shadow
  root its host's (it hangs by `nf-shadow`, not by a parent), and every
  other node its parent's, up to the first owned node. A node with nothing
  above it is the skeleton's.
* **Groups** (`ews-index`): the nodes by owner, ascending, the skeleton
  group first: one pass, two cells a node.
* **Kept** (`ews-kept`): group 0 and groups a+1 .. b, merged in order.
  `ews-new` is a binary search over it.
* **Nodes** (`ews-nodes`): every kept record, its parent, flat parent and
  shadow renumbered; a sibling or child link to a dropped node is carried
  to the next kept node that way (the spine's first child in a window that
  drops unit 0 is the first kept child after it). The text and attribute
  spans are unchanged, so a window shares the resident's text and
  attribute arenas.
* **Per-node tables** (`ews-per-node`, `ews-pgen`, `ews-pimg`, `ews-gcx`):
  the slots, the writing modes (two cells a node), `pgen` (each node cell
  renumbered, 0 where the named node is dropped), the generated image
  nodes, and the resolved counters (the head, one row a kept node, the
  sections by counter row unchanged, the counter-style registry's node
  vectors renumbered).
* **Style rows by class** (`ews-style`). On D1888's class form a window
  arena has one directory entry a kept element and copies each class block
  a kept element names once, plus the kept elements' tail rows. A row
  directory arena (not by class) is copied row by row. The index is built
  again (`sv-index`).

The hosts' halves are internal (`Internal:` in Go, `#[doc(hidden)]` in
Rust; docs/guide/go.md and rust.md list them): `Engine.EwPrepare` runs
`Render`'s path up to the box tree (expand, resolve, `@media`, the page
medium, the viewport guess, generated content, the display arena);
`Document.EwGroups`, `EwWindow`, `EwRender` (project and emit), `EwDiff`
and `EwDiffTree` (§14.2). A window document shares the resident's
attribute and text arenas, sheets, declaration rows and texts, `@page`
rules, faces and decoded images. It makes its own computed-text table
(`su-fill`, from the copied style rows), display arena and box tree.
The cascade's working arenas by element are empty. Rust owns its
arenas, so `ew_window` moves the shared ones into the window and
`ew_restore` gives them back. Nothing is copied.

### 14.2 The oracle (`bb eagerwin --slice`)

`bb eagerwin --slice [filter]` (kin/scripts/ewslice.go, then
kin/scripts/ewslice.rs) prepares each input, groups it by its census
units and checks two things:

1. **One window over every unit** renders `Render`'s PDF byte for byte.
2. **Every window** of a partition has every per-node row equal to the
   resident row of the node it stands for (renumbered), and its tree is the
   resident tree with the other units taken out. The partition is three
   windows for a tracked input and a window's weight of units (64 estimated
   pages) for a ledger or a book, plus the first and the last unit alone.
   The rows checked: the style rows (through `sv-at-of`, both forms), the
   computed text (every dense and sparse slot's text and writer), the
   display arena, the font sizes, `pgen`, the writing modes, the slots and
   the counter rows. The tree check (`ews-diff-tree`) does not use the
   builder's owners. It walks the census tree, drops the spine-level nodes
   of the other units with everything under them, and compares that
   preorder with the window's (kind, text span, attributes, tag).

The Go arm admits the inputs: every tracked input the EW1 census gives no
reason but the size threshold (slice 5, §10), the small documents it
admits, and every ledger and book, whatever their reasons. It writes them
with their unit counts. The Rust arm checks the same windows, and checks
that its census finds the same number of units.

Result, both arms, one run each (main 30ce931c3 + this work; [data/d1890/oracle.txt](data/d1890/oracle.txt)):

| inputs | checked | one window = `Render` | windows | rows and tree equal |
|---|---:|---:|---:|---:|
| tracked (census slice 5) | 793 | 793 | 2,338 | 2,338 |
| small | 100 | 100 | 500 | 500 |
| ledgers (200 x3 widths, 2,000) | 4 | 4 | 54 | 54 |
| books (3-192, realistic 24, 96) | 9 | 9 | 74 | 74 |

The whole run took 708 s wall for both arms. Its peak was 3.0 GiB maximum
RSS, from the 2,000-page ledger held whole next to its `Render`. The ledger
has 1,199,311 nodes in 42,992 units, and its largest window keeps 35,593.
book96 has 103,037 nodes in 97 units, and its largest window keeps 10,833.

FOUND HERE (each is an oracle or a builder fix; no render changed):

* **The sparse extra fields go to slot 222.** `ut-sparse-width` (63) is the
  presence table's width. `su-fill-text` writes an extra field at 133 +
  field, up to `-webkit-box-ordinal-group` at 222. The oracle reads every
  sparse slot, and `ews-slot-prop` names its property (a dense slot's
  `ut-slot-row`, which answers `caption-side` for any slot it does not
  know, is not that).
* **An absent sparse row is a row of the initial value.** `su-fill-text`
  writes an extra field's rows only when some node of the table declares
  it. line-clamp-024's resident has a `max-lines: none` row on every node,
  and a window none of whose nodes declare it has no row. The readers
  answer the same.
* **A node out of the tree keeps a stale row.** `::first-letter` replaces
  a text node with its wrappers and leaves the old node detached. That
  node's computed row was filled while it still had a parent (12px from
  the body), and in a window it is filled with no parent (`medium`). No box
  reads it. The oracle skips the computed text of nodes it does not reach
  (`ews-reached`), and the builder still keeps them (they are the
  skeleton's).
* **Shadow roots** take their host's owner. The 3 tracked inputs with one
  were skipped until then and now pass.
* **The `pgen` check first used the builder's own renumbering**
  (`ews-pg-new`), so mutant M2 left it at 0 and only the bytes went red. It
  now reads each node cell back through `kept` (window node v - 1 is
  resident node kept[v - 1]).

### 14.3 Laws and mutants

`kin/ewslicetest.kin` (in `bb unit`, three languages) builds a document
with a table of eight rows, a comment between two of them, a `display:
none` head and a detached `::before` node. The laws:

* the owners and the group sizes;
* one window over every unit is the document cell for cell;
* window [1, 3) keeps the skeleton and units 1-2 and nothing else, with
  its links carried past the dropped rows;
* renumbering keeps order;
* `pgen` names the renumbered node, and `ews-diff-pgen` sees the node
  before it;
* the style rows by class equal the resident ones. The window's arena
  length is the head, one directory entry an element, and only the blocks
  the window names. A window holding tr1 copies tr1's run and the
  generated tail row;
* the counter rows are the kept nodes';
* a node out of the tree is not reached;
* the tree and table checks see a cut link, a window one unit wider and a
  changed cell.

Four named mutants of `nome.ewslice`, each RED in `bb unit` (Go) and in
`bb eagerwin --slice book/24` (Go and Rust):

| mutant | `bb unit` | oracle |
|---|---|---|
| M1 dropped unit (`<= grp b` -> `< grp b` in `ews-kept`) | one window is not the document | bytes differ; tree 2,902 |
| M2 off-by-one renumber (`ews-pg-new` answers y, not y + 1) | `pgen` names the renumbered node | bytes differ; pgen 2,383 |
| M3 wrong class row (a directory entry one row into its block) | style rows by class | the one-window render divides by zero (Go and Rust) |
| M4 skeleton node missing (group 0's last node not kept) | one window is not the document | tree 24,275 (bytes equal: the missing node draws nothing) |

M2 first survived the `pgen` row check (bytes red, `pgen=0`), and that
is how the check above was found.

### 14.4 The window document's memory (D1891)

`NOME_EWSLICE_MEM=1 bb eagerwin --slice <filter>` prints each window
document's arenas in cells next to the resident document's. It also
prints the window's own Go heap: `HeapAlloc` after a collection, once
the window's display arena and computed text are made, minus the same
just before the window was built, with the resident still alive. One
run each, Go, one at a time ([data/d1890/window-memory.txt](data/d1890/window-memory.txt)):

| document | resident heap | windows | kept nodes a window | window heap | a kept node |
|---|---:|---:|---:|---:|---:|
| ledger, 2,000 pages (1,199,311 nodes) | 690.6 MiB | 34 (about 1,269 units each) | 35,285-35,593 | 9.62 MiB (last 8.37) | 284 B |
| book96 (103,037 nodes) | 81.5 MiB | 10 (ten chapters each) | 10,700-10,833 | 3.07 MiB (last 2.14) | 300 B |

A window document's own memory is proportional to the nodes it keeps,
and it does not depend on the document's length. Each of the ledger's 34
windows is 9.62 MiB at any position, about 1.4% of the resident heap.
One unit alone is 0.22 MiB on the ledger: its skeleton (109 nodes, the
`@page` and header rows) and the fixed part of a computed-text table.
On book96 it is 0.84 MiB. The style rows a window copies are the
resident's divided by the windows: on the ledger, 73.6 k cells a window
x 34 = 2.50 M against the resident's 2.40 M. The skeleton is in every
window, and two classes' blocks are copied into each.

FOUND HERE: `pgen` is 43% of a ledger window's cells (35% on book96). It
is dense, 21 cells a node, because `ews-pgen` writes the dense form. So
is the resident's: 25.2 M cells, about 96 MiB on the 2,000-page ledger,
the largest per-node arena in the census above. D1702's packed form is
not what the eager path keeps. For EW5 the window's `pgen` can be written
packed (about 3 MiB less a ledger window). The resident's is EW3/EW10
work.

### 14.5 What EW5 needs

* **The loop.** Prepare once, then for each window build, project, write
  and drop: measure, count and write passes over window documents,
  carrying the page offset, the column summary and the writer state
  (D1818's `pl-*` and `ef-*` carry most of it, §4). A window document
  owns its computed text, display arena and box tree. Those are freed with
  it. The resident keeps the DOM, the style rows and `pgen`.
* **Cuts at a unit's edge.** A window ends where its last unit ends,
  so EW5's test-only 1-2 page window forces a cut at every unit edge of
  every admitted input. Cuts inside a unit are EW6.
* **What a window may not see.** Running elements, `string-set` and
  bookmarks are carried from the windows before (§3). Every admitted
  input has none, because those are reasons and the admission is slice 5
  (no reason). Counters already reach a window resolved (`gcx`, built
  once over the whole document).
* **The resident's cascade working arenas** still bind (EW10). The window
  documents are window-sized (§14.4), so the general path's peak is the
  resident's.
* **Nodes out of the tree** could be dropped from every window. That is
  safe only once a render is checked byte for byte, because node numbers
  reach structure IDs.

## 15. EW5: the window loop over a resident document (D1897, D1898)

EW5 renders an eager document a window at a time from one resident DOM and
cascade. The document is prepared once (`ewPrepare`/`ew_prepare_unguarded`:
expanded, resolved, `@media` taken, the page medium and viewport guess,
generated content, the display arena), the census cuts its flow into units
once, and each window is EW4's window document over units [lo, hi),
projected with D1818's cursor and, in the write pass, emitted, then
dropped. Java and C# keep the whole path (they have no window builder).

### 15.1 The loop and the route

* **The route** (`unitsScreen`, `renderUnits`; Rust `units_screen`,
  `render_units`). After the generator windows and EW2's byte route
  decline, an eager document on an engine with no expander or generator, no
  `Packs`, at most one user sheet and no setting but `eager-window-pages`,
  whose source is longer than `eager-window-pages` pages of census weight
  (`ew-over` on the byte length: a source's bytes are at least its census
  weight), is prepared and censused. It is windowed when `ew-admits` takes
  the census (owner decision 1: only above the threshold), the spine is a
  row group of rows (kind 1) or a block container (kind 2), and the units'
  weight is over the threshold. A document the census refuses is projected
  from the document the route prepared, so a refused document is expanded
  once; a decline inside the loop renders it whole from the source.
* **The cursor** (`pl-open-units`): cell 21 the kind, 22 the test-only
  window pages (0 = `pw-pages`), 23 the window document's spine, 24 the plain
  verdict (§15.3); `pl-head` is now 25. A table's rows (kind 1) are D1818's
  rows: the suffix is each resident row's count from the window's first, so
  `pl-prepare`, `pl-pages` and `pl-advance` read them unchanged and a cut is
  a number of units. A block's units (kind 2) have no measure pass: the
  first pass is the count pass, and the suffix is each unit's element in the
  window document, written again for every window (`pl-units-reset`,
  `pl-push-unit`).
* **A block window** (`pl-unit-prepare`, `pl-unit-pages`,
  `pl-unit-advance`) takes the named-page flow (`pj-page-geometry`'s new
  `named`, from `pl-named`), because D1818's machinery -- the split pages,
  the one-layout proof, the foreseen last text pass that marks the window's
  body glyphs -- is that flow's; one that the foreseen pass does not take
  declines (reason 50 + `pj-text-final-ok`'s refusal). The window ends at
  the latest page within its pages that a unit starts whole -- the flow
  began the page at that unit's box, a child of the spine, from its
  beginning (footflow now records each page end's next page and the spine
  child it starts with) -- with zero start margins, else the first such page
  after; with none it asks for more units (`pl-grow`): the host doubles the
  weight target (`pl-grow-window`) up to twice a production window's, then
  declines. The next window carries that unit's predecessor with a forced
  page break before it (`bk-page`) and skips the predecessor's pages; the
  forced break keeps the unit's start margin where the whole render's
  unforced break truncates it (css-break-3 5.2), which is why a cut is taken
  only before a unit whose start margins are zero. Its weight target is its
  pages and two more at the committed units' rate. `pl-box-of` takes an
  element's first box in tree order.

### 15.2 What the census refuses for it

Forcing the named-page flow on every tracked input's whole render changed
27 of 1,113 inputs. The loop oracle (§15.4) found the same ones windowed and
unequal once its reference was truly whole, and `er-flow` (8192, from the new
feature bit `eb-flow`) refuses them: a line clamp (`max-lines` or `continue`
set: `line-clamp` and `-webkit-line-clamp`'s longhands; 21 css-overflow
tests), a fieldset or legend (webkit-line-clamp-027-ref; chromediff's
form-application and legend-select-width are refused already as forms), and
the root's block-start margin (css-break's root-margin-001-print, a margin
taller than the page; constructed probes with a 10in root margin differed,
3in did not; any non-zero one is refused). invoice-flex-header is refused
by the census and invoice-bootstrap declined by the loop, so neither takes
a window. No slice
lifts `er-flow` yet: it is the named-page flow's own difference.

FOUND HERE: `ew-over` multiplied the setting by `ew-page-weight` in I32, so
the setting's most (1,000,000 pages, what callers and the oracles use for
"never window") wrapped negative and windowed every document. A threshold
past what an I32 weight can reach is now never passed (`ew-over-pages`).

The census is now paid by every eager document over the threshold, so its
cost matters: reading each element's pseudo-elements' computed `content`
was a sixth of book96's render and `propRow` per element and property two
thirds of the rest. The pseudo-elements are read only where a sheet or style
attribute names `pages` or `target-` (CSS escapes decoded), and the rows
are looked up once. Book96 (480 pages, refused: links, floats, strings) on
the production route against `eager-window-pages` 1,000,000: Rust 33.5 G
instructions against 32.5 (+3.1%, before 47.7: +47%), Go 64.8 against 64.0
(+1.3%, before 86.3), the same bytes, the same peaks.

### 15.3 The plain glyph where the windows' maps meet (D1898)

A whole render reads the glyph map of the whole document: the body pairs
(text visits rows in reverse) then the margin pairs, and a glyph whose run
of pairs spans two characters is no plain glyph (`tp-plain-index`). A
window's map ends its body and begins its margin boxes at its own cut, so
the run where the whole's last body pair and first margin pair are the same
glyph is split across windows, and the window would mark a glyph plain that
the whole draws under ActualText. `tp-plain-index` takes `cut` (the pair
index where the window's margin pairs start, which no run crosses) and
`force` (a raw glyph that takes the whole's verdict, -2); whole renders pass
-1 and -1. The count pass merges its windows' body pairs as the writer
merges them (`ef-plain-body-last`, over `ef-merge-map`); its last window is
projected once more as the write pass will (its cursor copied, the total
known) for the document's first margin pair (`unitsPlain`); where the two
are one glyph that glyph is forced (`pl-set-plain`). The write pass merges
again and checks the verdict at its last window (`ef-plain-collision`); a
mismatch declines.

### 15.4 The oracle (`bb eagerwin --loop`)

`bb eagerwin --loop [filter]` (kin/scripts/ewslice.go's `loopMain`, then
kin/scripts/ewloop.rs): every input the census admits (as `--slice` admits
them), every ledger and book, and eight block documents
(kin/scripts/blockdoc.py: zero-margin divs, `counter(page)` and
`counter(pages)` margin boxes, a margin glyph that is a body glyph, end
margins, `p` units with start margins, bordered sections, forced breaks) is
rendered through the loop (`EwLoopRender`, the byte route and the threshold
set aside) with windows of one and of two pages and must be `Render` at
`eager-window-pages` 1,000,000 byte for byte wherever the loop took it; and
every input rendered at `eager-window-pages` 0 (every admitted document
windowed in production windows, every refused one projected from the
prepared document) must be the whole render. The Rust arm checks the same
and that its loop wrote the windows Go's did. The tracked inputs and the
small documents each fit one window even at one page (a `p` unit has a
start margin, so a window grows past it), so the block documents are what
cut kind-2 windows; the ledgers cut kind 1. Results: §15.6.

### 15.5 Peaks and CPU

The 2,000-page ledger (1,977 pages) forced onto the general path
(`EwLoopRenderTo`, production windows: 31), against the whole render and
EW2's byte route, one measurement at a time
([data](data/d1897/measurements.txt); probes `gpeak.go`, `rpeak.rs`,
`run.sh`; Go GOGC=20). The same SHA-256 (41105df6...) in every row:

| | live heap MiB | mapped MiB | RSS MiB | footprint MiB | instructions G | CPU s |
|---|---|---|---|---|---|---|
| Rust whole | 775.8 | 0 | 1,079.3 | 635.0 | 367.4 | 24.5 |
| Rust EW5 loop | 667.0 | 113.2 | 759.8 | 635.0 | 837.7 | 57.4 |
| Rust EW2 bytes | 28.5 | 109.7 | 170.1 | 132.9 | 843.2 | 55.7 |
| Go whole | 956.3 | | 1,240.9 | 1,166.8 | 703.6 | 44.0 |
| Go EW5 loop | 919.9 | | 1,118.0 | 1,026.9 | 1,566.1 | 95.9 |

The loop's peak is the resident's preparation (the DOM, the style rows,
`pgen` and the cascade's working arenas, §12): the windows are
window-sized, so it saves only the whole layout (Rust -14% live, -30% RSS)
at 2.28x the instructions (Go 2.23x), the windowed render's cost (§11,
D1894). The ledger keeps EW2's byte route, which never holds the resident.
EW10 (the cascade's working arenas) is what makes the general path's peak
small. Book96 is refused, so it is measured as the route's cost (§15.2).


## 16. EW7 (a) and (f): named strings and the outline across a cut (D1899, D1900)

The census's reason 64 (D1869, §10.3) was in 199 tracked documents' units,
85 small documents' and every book's, almost all of it the UA's headings'
`bookmark-level` (SPEC 2.3), the rest `string-set`. EW7 (a) carries the named
strings across a window's cut and EW7 (f) gathers the outline's records by
window, so neither is a reason any longer. Running elements are not
carried (§16.5).

### 16.1 The named strings (D1899)

css-gcpm-3 1.1.2's four keywords read a page's own assignments and its ENTRY
value, the previous page's exit value (`nome.running`'s `rn-of`). A window
document holds the skeleton and its own units, so its assignment table
(`mg-string-table`) misses the units before it and holds again the carried
predecessor's and the skeleton's assignments on its skipped pages. An
assignment stands where the first box at or after it is (`mg-assigned`),
which in the block flow the loop admits is never before an earlier
assignment's page; so the whole table's rows of the pages before a window's
first committed page are summed up by one row a name -- the exit value at
the page before -- and the rows of its committed pages are its own.

* **The carry** (`pcarry`, the host's `genWindow.carry`, one a render;
  `mg-carry-open`, `mg-carry-commit`, `nome.margin`): cell 0 is 1 (EW5's loop
  carries; every other render passes an empty arena and keeps its table as it
  was), cell 1 the IN section's length, then IN (what entered the window),
  then OUT (what leaves it). An entry is a kind (0 a named string), a name's
  code points and a value's, so a value is text, not a node.
* **In** (`mg-string-carried`, over `mg-strings-carried`): the window's table
  is IN's rows at page -1 (not leading), then its own rows on page `pl-skip`
  and after, in document order. Both the margin pass (`mg-pass`) and a
  bookmark label's `string()` (`ef-label`) read it.
* **Out** (`mg-carry-out`, over `mg-strings-exit`): once the window's pages
  are known (after `pl-pages`, in the count pass and the write pass alike),
  each name's exit value at the window's last committed page (`pl-stop` - 1)
  from that same table. The host commits OUT to IN when the window is
  committed, so a window laid out again after it grew (`pl-grow`) reads the
  same IN; each pass opens an empty carry; D1898's foreseen last window
  (`unitsPlain`) takes the carry its count-pass window entered with.

### 16.2 The outline (D1900)

A bookmark is an end-only record (level, state, page, top, label) and the
outline's tree is built from the records in document order when the file
ends (`pd-outlines`); the open levels are that build's, so no outline stack
has to cross a cut -- the records do. Each write window adds the records of
the headings whose first box is on one of its committed pages
[`pl-skip`, `pl-stop`), numbered in the file's pages (`pl-offset`), to the
render's `marks`/`mbytes` (`ef-bookmarks-window`, `nome.emitfile`); a
heading laid out again on a skipped page, or past the last committed one, is
another window's. The last window's file takes those records instead of its
own (`ef-file-early`'s `held-marks`). A heading's `top` is its page's, so it
is the window's. Before this, a windowed render's outline was the last
window's alone, which was right only where every heading was the skeleton's
on page 0 (the ledgers' cover and statement headings, D1818's frame).

This is EW9's "end-only emission records by window" for the outline; links,
named destinations, the structure tree and forms are still EW9's.

### 16.3 The census

The hosts no longer set `eb-strings` for `string-set` or `bookmark-level`.
FOUND HERE: the census never saw a running element. `position: running()`
takes the element out of the flow, so the display arena has it `none`, its
census node is not live, and `ew-node-reasons` answered nothing for it; D1869's
reason 64 was the bookmarks and `string-set`s alone, and EW5 (D1897) would
have windowed a document with a running element in a unit. A node that is
not live now answers `er-strings` when its `eb-strings` is set (the running
element rides with the unit before it, as a `display: none` sibling does).

Over the same 1,740 documents ([before](data/d1899/census-before.txt),
[after](data/d1899/census-after.txt)): reason 64 in units 199 tracked / 85
small / 9 books -> 0 / 0 / 0, in the skeleton 23 tracked / 15 small / 4
ledgers -> 4 / 0 / 0 (letter-running-header, and the driver's invoice,
report and tagged documents: running elements outside the spine, which
`ew-admits` carries as the skeleton). Admitted by EW5 (no reason but the
size threshold): tracked 714 -> 799 (+85), small 100 -> 200 (+100, every
one); books 0 -> 0 (internal links 8 and in-flow floats 32 in all nine,
EW9 and EW7 (c)); ledgers unchanged (EW7's line, by their skeleton's named
page).

### 16.4 The oracle, laws and mutants

`bb eagerwin --loop` ([data](data/d1899/eagerwin-loop.txt), Go and Rust):
three new block documents from `kin/scripts/blockdoc.py` whose cuts happen --
`strings` (an h2 and h3 setter in zero-margin units, all four keywords and
`string()` with a counter in margin boxes; 9 / 8 windows at 1- / 2-page
windows), `strings-sparse` (a setter every 37 units, a hidden setter, the
body's own string; 16 / 15) and `outline` (h1-h3 units, a closed level,
labels from counters and `string()`; 9 / 10) -- and the formerly refused
`div` and `section` (headings: 12 / 10, 18 / 16) are the whole render byte
for byte; block 158 / 137 cuts in all; tracked admitted 799 (176 windowed),
small 200; the production route equal to whole for every input. `--slice`
([data](data/d1899/eagerwin-slice.txt)): 799 / 200 / 4 / 9 one window =
Render, every window's rows the resident ones.

Laws: `kin/ewlooptest.kin` -- a carried window answers every keyword on every
committed page as the whole table does, and its own rows alone do not;
`kin/eagerwintest.kin` -- a running element out of the flow is its unit's
reason, a hidden element without one is none. Mutants, each through the
real gate and each red: no carried rows (strings, strings-sparse), the exit
value at `pl-stop` (same), a record's page left the window's and records
past `pl-stop` kept (section, strings, strings-sparse, outline; Go and Rust
for all four), a running element no reason (`bb unit`, Go, Rust, C#).
The inventory (run 51802352359, [summary](data/d1899/inventory-summary.json)):
1,834 byte-identical, so every render off the loop is unchanged.

### 16.5 What is left

* **Running elements in a unit** (`er-strings`, 0 tracked documents today).
  The value an earlier window assigned is an element, and a window document
  has only its own units: the carried element would have to be in the window
  document without the rest of its unit (EW4's builder takes whole units:
  a ghost of the element's subtree, kept out of the window's cut units, and
  its assignment row pinned to page -1 as a named string's is). A running
  element in the skeleton is laid out in every window and is admitted as
  before.
* EW7 (b)-(e) and EW9's other end-only records.
## 17. Held pages for `counter(pages)` (D1902, D1903)

Owner decision 2 (2026-12-24): `counter(pages)` by held pages, with a count
pass only where body content reads a later page. A windowed render no
longer projects every window twice to learn the total. The page total
cannot change the page area (D1110: nothing in a margin box moves the
body), so a window lays out and lowers its body without the total, holds
each page compactly, and the last window -- where the total is known --
lays out every page's margin boxes, finishes the held pages and writes
them. This is D1761-D1769's slice 4 (`dz-hold`, the two-part lowering) put
into the window writer.

### 17.1 What is held and how it is finished

* **The cursor** (`pl-hold`, cells 25-26; `pl-head` is now 27). A held
  cursor goes from the measure pass (automatic widths) straight to the
  write pass, or starts in it (known widths, EW5's block windows):
  `pl-count-phase` is 2 for a held cursor and 1 otherwise. Cell 24 (the
  D1898 plain verdict) is set to "cut, no force" -- with no count pass
  there is no verdict to take, and the last window checks the collision
  itself (below). `pl-written` is 0 while held: nothing reaches the
  writer before the last window, so a refusal can re-render.
* **A window that is not the last** (`mg-held-pass`): no margin box is
  laid out. The window's page context is checked against the first
  window's (`pl-held-context`): the geometry rows, the `@page` candidates,
  the root's writing mode, font size and viewport, the page frames (a head
  of frames and one body frame repeated), and the running elements and
  named strings the window's document assigns -- and a window after the
  first may assign them only on pages it does not write (the head every
  EW2 window repeats). Its pages are lowered as the first part of D1768's
  two-part lowering (`pd-lower-run` over the body, state `st` and the ctm
  stack kept) and deflated with `dz-hold` -- the settled deflate prefix,
  packed four bytes a cell (`ep-held-pack`) -- into one record a page on
  the window's ninth writer arena `hs` (`ep-held-store`: the document's
  page, the flip height, the area's left, the box size, the range of
  `pairs` its body drew, the lowering state, the ctm stack, the body's
  resource uses, the packed prefix). No content stream object is written.
* **The last window** lays out the margin boxes of all T pages with the
  total known, numbered from the document's first page, into one tape
  (`mg-pass` on a copy of the cursor with no page accepted before, none
  skipped, T written, over the page view `mg-held-view` builds for T
  pages); its own pages take their slice of it, and the held pages' slice
  goes after the window's geometry behind `pcx-held-margin-marker`. Its
  emission (`ep-held-finish`, before its own pages) replays each held
  page in order: the body's first-drawn glyphs into the window's glyph
  order, the margin tape scanned for glyphs and alphas, the margin boxes
  lowered from the state the body left, the page's resource uses joined
  (`pd-pics-held-uses`), `dz-finish` on the held prefix plus the margin's
  ops, and the content stream object written. The held pages are the
  file's first content streams, in page order, as in the whole render, so
  object numbers, the xref, object streams and encryption (one draw, at
  the end) are the whole render's. The ToUnicode pairs are the whole
  render's because the margin pairs come from one pass over all T pages.
  The D1898 collision (the plain glyph where body and margin pairs meet)
  is checked at the last window against the window's map.
* **Refusals** (`pl-refuse-held`, reason 8): a page context that differs
  between windows, a named string or running element a later window
  assigns on a page it writes, a margin box with a background image or
  gradient (`mkeys`), an assignment that reaches back (`lag`), a footnote
  flow, an imposed or sheeted file, a held page whose pictures changed,
  a held record count that does not match the tape, or the D1898
  collision. Nothing has reached the writer, so the host renders the
  document again through the count pass (Go `eagerWindows`/`unitsWindows`,
  Rust `eager_windows`/`units_windows`, Java/C# `eagerWindows`/
  `EagerWindows`, each run first held, then counted).

### 17.2 When the count pass still runs

* Where the held pages refuse (above), as the fallback: e.g. a ledger whose
  subtotal rows set `string-set: statement content()` takes the held route
  for its measure pass and first window, refuses, and renders through the
  count pass, byte-identical. So do EW5's documents whose units assign the
  named strings D1899 carries across a cut (§16): the last window's margin
  pass would need every window's assignments, which it does not hold.
* The generator windows (`render_windows`, BG3) keep the count pass: the
  held route is the eager routes' (EW2's byte route and EW5's loop).
* Body content that reads a later page (`counter(pages)` in content,
  `target-*()`) never reaches a window: EW2's byte screen and EW5's census
  (`er-forward`) refuse it, so it takes the whole path (EW8's pass form).

### 17.3 Bytes

Windowed = whole, byte for byte, on Go: the 3,000-row ledgers in the three
width forms and the 200-page one, each with object streams, AES-256
encryption (one counting entropy source), both, an attachment and the
colour words (`bb bglazy`'s eager rows); the four hosts through `bb
bglazy`'s driver arm (the ledgers windowed under a node bound the whole
document breaches, with object streams and encryption); `bb eagerwin
--loop` on Go and Rust over its 1,751 inputs, D1899's figures unchanged
([data](data/d1902/eagerwin-loop.txt)); `bb eagerwin --slice`
([data](data/d1902/eagerwin-slice.txt)); the inventory, 1,834 of 1,834
byte-identical ([summary](data/d1902/inventory-summary.json)); and the
measurements below (one SHA-256 a size, main and this change).

### 17.4 CPU and memory

One at a time ([data](data/d1902/measurements.txt); D1897's probes, main
5dc087cd3 (before D1899) against this change; D1901's stress runs
overlapped some rows, so instructions are the comparable figure). The
production route (EW2's byte route), automatic widths:

| | instructions G main | this change | | held store |
|---|---:|---:|---:|---|
| Rust 1,977 pages | 842.1 | 570.1 | -32.3% | +33.4 MiB mapped (0.017 MB a page) |
| Go 1,977 pages | 1,600.2 | 1,081.1 | -32.4% | +23.8 MiB live |
| Rust 10,724 pages | 3,851.1 | 2,610.4 | -32.2% | +253.4 MiB mapped (0.024 MB a page) |
| Go 10,724 pages | 7,278.9 | 4,938.3 | -32.2% | +307.0 MiB live |
| Rust EW5 loop, 1,977 pages | 808.2 | 575.1 | -28.8% | +33.6 MiB mapped |

The cut is the count pass's projection of every window (the plan's
-33%). The held store is a ledger page's record, 16.8-22.3 KB, on one
arena that doubles as it grows, so its peak at 10,724 pages is 1.25x
(Rust's mapped arenas) to 1.5x (Go's slices) the records: 0.024-0.029 MB a
page against the 0.017 estimated. Storing the records in a byte arena
sized from the window's page count would take the doubling off.

### 17.5 The guard (D1903)

`bb bglazy`'s eager rows (`kin/scripts/bglazy.go`, `nome.ObserveHeld`):
every ledger, forced windowed, in every job form, must take the held route
with no window of phase 1 (the count pass), and the held store at its
largest must stay under 8,192 cells a held page (a ledger page's record is
4,200-5,600 cells, 16.8-22.3 KB); EW5's loop over the 200-page ledger the
same; the named-string ledger must refuse the held pages and render
through the count pass, = whole.

Mutants, each through `bb bglazy` with the tree committed first: a held
cursor taking the count pass (`pl-count-phase` answering 1) -- red, the
plain ledger's render crashes; the Go host never holding EW2's cursor --
red, two count-pass windows, the bytes still identical; 20,000 cells of
padding on each held record -- red, 1,636,924 cells for 64 pages, the
bytes still identical; `mg-held-tables` skipping the string and running
tables -- red, the named-string ledger held and 3,138 bytes off.

### 17.6 What is left

* The held store's doubling (§17.4): records in a byte arena sized from the
  window's page count.
* The generator windows (BG3) still take the count pass; the held route
  is the eager routes'.
* A refused held attempt costs its measure pass and the windows before the
  refusal (the named-string ledger: 3 measure and 1 write window before
  the count route's 9); a refusal the census could see would skip them.
* Found, not fixed: an eager ledger whose margin box has a gradient
  `background-image` is not byte-identical through EW5's loop on main
  either (forced, 4,054,127 vs 4,100,349 bytes). The held pages refuse it
  (`mkeys`), so the held route does not touch it.


## 18. EW6: the portable break token (D1904, D1905)

EW5's block windows were cut only before a unit that starts a page whole
with zero start margins, because the window put a forced page break before
the unit it resumed at, and a forced break keeps the margin an unforced one
truncates (css-break-3 5.2). A `p`-unit document never cut, and a unit
longer than a window grew the window and then declined. EW6 carries the
cut's fragmentation state from one window to the next as a token in the
terms every window shares.

### 18.1 What the fragmentation already carries

Nothing below is new. The design reads it.

* **The flow's break token** (`nome.blocklayout`, SPEC 2.2; D690). The
  token is an arena with one cell a box. It holds the path from the root to
  the deepest stop: a box's cell is the child it resumes at, or a line
  index at a box of lines, or `bl-split-base` plus a row inside a split row.
  Every box off the path holds `fr-complete`. `rd-tokens-in`
  (round.kin:1404) writes it off each accepted page, and the next page's
  layout is a pure call with it. Past the boxes sit three page cells and
  then the **consumed region**, one cell a box (D1215, `bl-consumed-cell`).
  It holds the content extent the box's earlier fragments took, so a box of
  definite size resumes with only what is left. After that come the path
  summary (D1629), the grid reach cells and the float cells (D1802). Rows
  of a split row, flex lines and grid rows are parallel flows, so each item
  keeps its own cell.
* **The break kind** is derived, not stored. A forced stop happens exactly
  before a child whose `break-before` (or whose predecessor's
  `break-after`) forces one, so `bl-leading-forced` asks `brk` about the
  child the token names. `bl-after-break` truncates a resumed fragment's
  first child's margin unless that answer is forced.
* **The round and continuation machinery** in `fl-run` (footflow.kin:940)
  re-lays a page from `current-tokens`, retries reservations, transforms a
  token for a new page geometry (`fl-progress-carry`) and keeps the frame
  model across geometries. It assumes the flow starts at page 0 from an
  empty token. Several of its arenas are only right after a whole run of
  earlier pages: the carry, the progress extents, the lent source and the
  root's first-fragment rule (`fl-root-first`).
* **D1818's cursor**. A window never starts inside a row. `pl-pages` backs
  up through a chain of split pages (`splits`, the grid token past
  `bl-split-base`) to a whole row. The next window carries one or two
  predecessor rows and skips their pages, which also gives its first page
  the box a forced break followed (D1735: the poison oracle found that the
  first page reads the page before it).
* **D1735's poison oracle** (`fl-poison-window`, `pj-flow-replay`). Under
  `rn-bg-oracle` the named-page flow is laid out again with every box the
  window plan released poisoned from each window's first page. It must place
  every fragment, page and page size as the clean run does. This is the
  claim a window has to meet: what it reads from before its first page is
  the page before it, and nothing earlier.

### 18.2 The token (D1904)

At each page end `fl-run` writes a record into `splits`
(`pl-token-push`, `nome.pull`). It does this for a block window only
(`pl-watched` < -1, the spine's box). The record has five parts:

| field | what | from |
|---|---|---|
| next page | the page the record starts | the page loop |
| unit | the spine's child index the token stops in, or -1 (outside the spine, or past its children) | the spine's cell |
| break kind | 0 inside a unit; 1 an unforced break before a unit begun whole; 2 a forced one | `bl-forced` over the spine's previous block child and the unit; the loop's `bk-resume` counts as 1 |
| depth | levels below the spine: 0 a unit begun whole, -1 not portable (past `pl-tok-depth`, 8, or a stop no window can resume: pushed, unstarted) | the walk |
| path | one (cell, consumed) pair a level: the child index the box resumes at, or the line index at a box of lines, which ends the path; the box's consumed block size | the token arena and its consumed region |

Box numbers differ between windows, but the fields do not. A unit's boxes
are the same boxes in every window that holds it, because EW4 copies its
nodes and their cascade output. So the cursor maps the spine's child to a
resident unit (its index in the window's suffix) and keeps the rest as it
is. The cursor holds the carried token in cells 29-47 (`pl-tok-at`), above
D1902's two (25-26). The replay is cell 27 and the anchor's break kind is
cell 28. The cut writes the NEXT window's replay, kind and token 21 cells
above them (48-68, `pl-tok-next`), and the commit (`pl-unit-advance`) moves
them down, so `pl-unit-pages` reads only what it does not write. A window
projected twice then reads the same cells both times. D1902's held pages
project a window again (letter-inline-fragments: the first window's second
projection took its own replay as its start), which the loop found on the
rebase. `pl-head` is now 69.

**Resume.** A window does not seed `fl-run` with the token. The
continuation machinery above is a whole-run fixpoint, and so are the root's
first fragment and the frame model. Making all of it start at an arbitrary
page is its own L-sized slice (§18.5). Instead the window **anchors** at
the unit of the latest page at or before the cut that a unit starts whole.
It lays that unit out after one carried predecessor, as EW5 did, and skips
the predecessor's pages and the pages it lays out again up to the cut (the
replay). The token is then a **check**, not an input. The first page the
window commits must start at the token it carries, field for field: the
same unit, kind, depth, child and line indices, and consumed sizes. A
window that does not reach it declines (`pl-token-mismatch`). The internal
`EwLoopRender`/`ew_loop_render` report that as an error, so the oracle
fails on it rather than taking the whole render's fallback. So the oracle
checks the claim D1735's oracle checks (a window reads nothing before its
anchor but the predecessor) at every cut, against an independent layout
of the same pages.

**The break kind at the anchor** is load-bearing. `pl-unit-prepare`
writes `page` before the anchored unit where the whole render's break there
was forced, and the new **resume break** `bk-resume` (12, `nome.breaks`)
where it was unforced. `bk-resume` forces the page for every reader of a
forced break (`bk-forces` for page and column, `bk-combine`, `pr-target`).
Only `bl-leading-forced` tells it apart: it answers unforced, so the unit's
start margins, and those that collapse through its zero edges, are
truncated as the whole render's unforced break truncated them. This is what
lifts EW5's zero-start rule (`pl-zero-start` is gone).

### 18.3 The cut (D1905)

`pl-unit-pages` takes the first of these that exists:

1. the latest page within the window's pages that a unit starts whole, with
   any start margins;
2. otherwise its last page within them, inside a unit, but not the last
   page laid out, which is speculative. The next window anchors at the
   latest unit edge at or before that page (its own anchor, or the
   document's start) and replays the pages in between, at most twice
   `pw-pages`;
3. otherwise the first page after the window's pages that a unit starts
   whole;
4. otherwise `pl-grow`, as in EW5.

`pl-unit-advance` rebases the token's unit onto the next suffix. A window
that commits no whole unit keeps the last rate, or takes the census's page
weight. The next target holds its pages, its replay and two more pages
(one more for the test-only window).

**The test-only window** (cell 22, `EwLoopRender`'s pages) now starts at
the smallest target, one unit's weight. `pl-grow` doubles that until the
window holds a page past its first. So every admitted document longer than
a page is cut, not only those whose census weight passes three pages.

### 18.4 Results

**What now cuts.** `bb eagerwin --loop` (data/d1904/eagerwin-loop.txt) forces
1- and 2-page windows on every admitted input. D1899's run cut no tracked
input (0/0); EW5's own targets cut one (textcomplete's tall-block). Now 16
tracked inputs cut (49/32 cuts; 814 of 1,527 admitted, 177 windowed, on
main dcca6d343, whose EW9 admits link documents), each equal to the whole
render: imposition/pages, woff2/woff2, acceptance counterinput/values,
letter-inline-fragments and stickyinput/initial, chromediff page-break-avoid
and page-string-set, hyphen/bundled, the flex and grid fragmentation
reftest references, textcomplete tall-block (4/3) and tall-clipped-box, and
four css-break WPT print tests. They are short documents of `p` units with
start margins, or units longer than a page. The other admitted tracked
inputs and all 200 small documents are one page. The block documents gain
`long` (units of 3-11 paragraphs, longer than a page: cuts inside a unit
with two-level tokens), `tall` (units of a definite height up to 370 mm:
the consumed size) and `forced-margin` (start margins after forced breaks:
the forced kind keeps them). With D1899's three and D1906's `links`, all 15 block documents cut
(`p` 17/17 windows; it cut once under EW5, now 16 cuts at unit edges with
margins) and are the whole render byte for byte at both sizes, Go and Rust.

**What the oracle found.** Three EW5 faults that whole-unit cuts never
reached:

* *Pictures across windows.* `pd-pics-uses` looks a picture's name up by
  global page while the write loop recorded it under the window's page
  (`ep-pages-file`), so a window's later pages lost their resources. Fixed:
  the loop records the global page (`gpg`). Even then, a window numbers its
  pictures by its own document, and the writer's carried picture names
  (D1651) match them through that window's rows. So a picture an earlier
  window wrote is taken for another one (acceptance renderinput/values:
  /Im9 drawn as an earlier window's /Im2). A document with any resolved
  picture or CSS image stays on the whole path (`ewPictures`, host-side).
  Numbering pictures as the whole render does is left to EW9.
* *A clipping box on the spine.* A body or wrapper with `overflow` other
  than `visible` paints and clips as one box. A window holding only some of
  its units drew its border to the window's height (textcomplete
  tall-overflow-hidden). The new census bit `eb-clip` is `er-flow` on the
  spine or above it, and a unit's own business inside one.
* *A monolithic unit sliced over pages* (D1870) reads `fr-complete` on every
  page it fills. Its later pages looked like unit edges (tall-clipped-box
  overran the page limit). A depth-0 record is an edge only on the page
  where its unit starts.

**Mutants** (each committed first, run through the real gate): the
consumed size dropped from a level (`bb unit`: the token law, Go index out
of range); the consumed size off by one (`bb
unit`, the token law; the loop cannot see it, because the carried token and
the check are both built by `pl-token-push`); the resume break's margin
truncation removed from `bl-leading-forced` (`bb eagerwin --loop block/`: p,
tall and forced-margin unequal, Go and Rust); a case-2 cut resumed from the
token's unit instead of its anchor (28 FAILs, `pl-token-mismatch` reported
as an error, Go and Rust).

**book96** is still refused: floats (EW7 (c)); links no longer since D1906. Its units
are chapters of headings and `p`s. The token covers that shape, and no new
reason comes from EW6. The ~60 MiB projection stays unmeasured until the
census admits it. D1901 held the machine's one measurement slot.

### 18.5 What is left of EW6

* **`er-big-unit` stays a refusal.** It is the census's reason that §7 gave
  to EW6 (1024: 2 tracked documents in D1899's census). A window still holds
  its units whole, and a cut inside a unit replays at most twice
  `pw-pages`. A unit heavier than a window would make the window grow to
  hold it and then decline, which is correct but takes no memory off. To
  lift the reason, the flow must be seeded from the token (below) and EW4's
  builder must cut inside a unit.
* **Seeding the flow from the token.** The replay re-lays the pages from
  the anchor to the cut. For a unit longer than twice `pw-pages` that bound
  declines (`pl-grow`'s bound). A window that started `fl-run` at the token
  would need a token arena built from the record (each box on the path and
  its consumed cell), the root's and spine's continuation fragments on its
  first page (`fl-root-first`), the carry and progress extents for a
  geometry change, and the D1818 foreseen pass's body-glyph mark from inside
  a unit. It would also still hold the whole unit in the window document,
  because EW4's builder cuts at unit edges. Doing it would save CPU, not
  memory.
* **Parallel flows.** The token is a path, so a page that starts inside a
  split table row, a flex line or a grid row (several items resuming) is
  not portable at the item level. Its record carries the container's
  `bl-split-base` cell and the path stops there. Such a page is never an
  anchor, but it can be the cut of case 2: the next window replays it from
  the unit edge before it.


## 19. EW9: links and destinations by window (D1906, D1907)

The census's reason 8 (D1869, §10.3) was an element with a `#` href: after
D1899/D1900 it was in 71 tracked documents' units (1,472 units), two
tracked skeletons and all nine books (503 units). EW9 carries an HTML
`<a>`'s `#name` link across a cut (D1906), and the same records carry the
URI links, which every windowed render lost before (D1907, found here).

### 19.1 What one render writes

A link is an annotation dictionary, one object a row of `annots`
(`pd-annot-stride`: page, kind, rectangle, two cells), written with the page
tree and the pages that name them when the file ends
(`pd-forms-document-body`), after every content stream. A `#name` link is a
GoTo with an explicit destination, `/Dest [page /XYZ null top null]`
(`lk-tagged-annot-goto`, D957), the page's object named by the page's index
in the file; nome writes no `/Dests` name tree and no named destination, so
nothing names a destination but the link. The target is the first element
in rank order with that id (`ef-anchor-index`, D1667) and its place the
first placement of its first box or of its nearest placed ancestor
(`rd-anchor-places`), a footnote body's source geometry first
(`fpd-anchor`). The rows' order is the text pass's link rows' order, which
walks the boxes in REVERSE rank order (the last paragraph's links first),
then the inline SVGs' `<a>` rows by page, then the form widgets.

### 19.2 The records (D1906)

Every write window of every windowed render (`ef-emit-held` with a cursor)
runs `ef-links-window` (`nome.emitfile`) after `ef-bookmarks-window`:

* its links through `ef-links-by` with `deferred` 1: a URI is resolved as
  always; a `#name` is a GoTo row whose bytes are the name, since its
  target may be in another window;
* the rows whose page is a committed one [`pl-skip`, `pl-stop`), page plus
  `pl-offset`, appended to the render's `wlinks`/`wlbytes` (nine cells a
  row: part, page, kind, rectangle, the bytes' start and length) after a
  window marker (part 3), part 0 a box's link and part 1 an inline SVG's
  (`ef-links-by`'s `split`);
* a destination (part 2) for every id whose window winner
  (`ef-anchor-index` over the window) is placed on a committed page: the
  file's page and the top, the id's code points as its bytes.

The last window's file (`ef-file-early`'s `held-links`) writes
`ef-links-held`'s rows instead of its own: each name's FIRST destination
record (a window records an id only where it first lays it out, and in the
block and row flows the loop admits an element is laid out first in the
window that commits its page, so the first window to record a name has the
whole document's winner); the boxes' links a window at a time from the last
window to the first (the text pass's reverse walk, restricted to a window,
is the whole's restricted to its pages), then the SVGs' links in window
order; a GoTo whose name has no record is dropped, as `ef-anchor` drops it.
A URI's bytes go to `abytes` in that order, as one render's do. The host
gives the two arenas a render (Go `genWindow.links`/`lbytes`, Rust's, Java's
and C#'s `GenWindow`); EW5's loop empties them each pass.

The census (`ewBits`, Go and Rust) no longer sets `eb-link` for an HTML
`<a>`. It still does for any other `#` reference -- an SVG `<use>` or
paint server resolves against the whole document, which a window document
is not -- and for an SVG `<a>`, whose picture no windowed render draws as
the whole does yet (§19.6).

### 19.3 URI links in every windowed render (D1907)

FOUND: before this, `ef-file-early` ran `ef-links` over the LAST window
alone, so a windowed render wrote only the last window's links. A block
document of 300 units with a URI link in each (11 windows at a 1-page
window) kept 44 of its 321 `/URI` annotations; a 200-page ledger with a URI
link in each row's first cell renders through EW2's byte route at the
production threshold (`<a ` is refused only in the frame's head and tail,
not in `pl-chunk`'s rows) and lost every link but the last window's. Both are
now the whole render byte for byte, because the URI rows take the same
records; D1818's generator windows too.

### 19.4 The census

Over the same 1,740 documents ([before](data/d1906/census-before.txt),
[after](data/d1906/census-after.txt)): reason 8 in units tracked 71 -> 13
(1,472 -> 27 units), in the skeleton 2 -> 0, books 9 -> 0 (503 -> 0); the
13 left are SVG documents (`<use>`, SVG `<a>`: blendinput, svg-masks,
svginput, svgout's textpath, vectorpath's geometry). EW5 admits tracked
799 -> 817 (2,779 -> 3,724 units), small 200 (unchanged); ledgers 0 (their
skeleton's named page, EW7 (b)). Books: still none, because in-flow floats
(reason 32) are in all nine; with EW7 (c) seven would be admitted (the
other two need EW8's forward facts), where before EW9 none would.

### 19.5 The oracle, laws and mutants

`bb eagerwin --loop` ([data](data/d1906/eagerwin-loop.txt), Go and Rust,
rebased on D1902's held pages): the new block document `links` (an id on
every unit and on a span, links forward and back by 41-90 units across two
to four windows, to the skeleton's heading, to an id given twice, to no
element, to an empty name, URI and relative links, `counter(pages)` in a
margin box) cuts 10 / 11 times at 1- / 2-page windows and is the whole
render byte for byte; tracked 817 admitted (180 windowed), small 200 (100),
the ledgers (1,299 cuts), the 12 block documents (168 / 148 cuts) equal,
and every input at `eager-window-pages` 0 the whole render. The inventory
(run 51830775821, [summary](data/d1906/inventory-summary.json)): 1,834
byte-identical. Laws (`kin/ewlooptest.kin`): two windows' rows resolve as
one render writes them. Mutants, each red through `bb eagerwin --loop
block/links` (Go and Rust) and, where a law reaches it, `bb unit`: a
destination's page not shifted by `pl-offset`; a forward link dropped; a
name resolved to its last record; the boxes' links in window order; links
on skipped pages kept; the last window's own links instead of the
records (D1907's bug).

### 19.6 What is left

* SVG: an SVG `<a>`'s `#` link and every other `#` reference stay
  `er-link` (13 tracked documents). FOUND: a block document whose units hold
  inline SVGs (`display: block`) is windowed and is NOT the whole render:
  the windows' pages name the SVG pictures' XObjects differently (`/Im50`
  in a page's resources; the windows' image objects numbered apart), with
  or without links -- a picture-sharing difference of EW5's windows, not of
  the links, and outside the oracle until now because no tracked input
  with SVG pictures is bigger than one window. Units with inline SVGs in a
  line decline in the loop.
* The structure tree, ParentTree and forms by window (`er-structure`): a
  tagged document's link annotations are structure children
  (`st-annotation`), which the records do not carry; refused.
* `target-counter()`/`target-text()` are EW8 (`er-forward`).
* EW2's byte screen still refuses a document with `id=`-bearing rows and
  `#` links; it could take them now.
* A window records every id it lays out first (nine cells and the id's code
  points), whether or not a link names it: about 50 bytes an id, small for
  books, a few MB for a ledger with an id on every row.

## 20. EW7 (c): floats across window cuts (D1908, D1909)

### 20.1 What crosses the cut (D1908)

A float placed and finished on a page is that page's alone (the exclusion
bands are per page), so nothing of it crosses a cut. What a cut must keep
is a float the page before left live: one deferred whole to the next page
(`fr-deferred`, its parent not finished while it waits) or broken and
resuming there (a float of definite size, D1801, `bl-float-carries`). Each
page end's portable token (D1904) now also records that state
(`pl-token-floats`, `nome.pull`): a depth-first walk of the spine's units
from the token's child counts every live box beside the token's path and
digests it -- its unit relative to the token's (so a window that holds more
units before it digests it the same), its pre-order place in its unit, its
token and its consumed size. A live box outside the spine's units makes the
count -1: that page is no cut. The window's cursor carries the two cells
(`pl-head` 69/70 the window's, 71/72 the next one's) and `pl-tok-matches`
compares them with the rest of the token, so a window that does not reach
the carried float state declines with `pl-token-mismatch` (an error under
the internal `EwLoopRender`, a fault for the oracle).

The cut rule is the one D1905 chose, with the float state in it: a page
that a unit starts whole is an EDGE only where no float is live; with one
live (`pl-tok-floated`) it is a cut INSIDE, replayed from the latest edge
where none is. So a window never starts with a float it did not lay out
itself, and clearance (a unit that clears a float from an earlier page) is
computed in the window that laid the float out. Nothing about exclusion
areas crosses a cut but what the token's float state pins.

A window with floats now lays out its own rounds: `pj-text-final-ok`'s -8
(floats) became the loop's decline 58 before; `pj-window-ok` passes it, the
final cursor check no longer asks such a window for exactly one layout, and
every incremental text pass now marks the window's body glyph pairs (cursor
cell 14; `tp-text-pass-inc-changes` and `tp-text-pass-inc` thread the
cursor through, where they passed a fresh one, so a re-fitted paragraph's
glyphs were left out of the window's merge -- FOUND by floats-tall).

### 20.2 Only under a declared page

A block window is on the named-page flow (`pl-named`); a whole render of a
document that declares no page is not (`pj-flow`: flow 0 there). Without
floats the two agree on every block document; with them they do not. The
bench book's `.aside` (a 30% right float of 9 pt type) ends near a page's
foot beside a paragraph of five lines: the round's form (flow 0) breaks it
4|1, its widows rule dropped by D1764's cycle relaxation, the named-page
flow 3|2 (FOUND: book-24 differs at pages 114-115 at every window size,
production's included; a one-chapter cut of it, `in/one.html`, at page 1's
foot). The window cannot follow flow 0 without changing the whole render,
and the whole render cannot change (byte identity), so `ew-reasons` lifts
`er-float` in a unit only where the skeleton declares a page (`er-page`
there, which EW5 already carries): the whole render is then on the
named-page flow too. A document declaring none keeps `er-float`; a float in
the skeleton is laid out in every window and stays `er-float` everywhere.

### 20.3 Links through a cut inside a unit (D1909)

FOUND while checking the books: D1906's file writes the boxes' links a
window at a time from the last window, which is one render's order (the
text pass walks the boxes in reverse rank order, each paragraph's links
forward) only while no box writes links on both sides of a cut. D1905's cut
inside a unit goes through the paragraph its token ends at, so that
paragraph's links after the cut were written before its links before it:
two annotation objects swapped (blockdoc's new `long-links`, at every
window size, and the declared-page book). On main this is reachable by any
admitted block document whose paragraphs are longer than a page's rest and
hold links. `pl-link-split` (`nome.pull`) makes such a page no cut: the
box the token resumes inside (the path's last box) holds a link
(`pj-link-boxes`, `nome.projloop`, from the text pass's link rows), or a
float is live and a float of the window holds one. The window ends at an
edge instead, grows, or declines.

### 20.4 The census

Over the same 1,740 documents ([census](data/d1908/census.txt), byte for
byte the report main gives): unchanged. Reason 32 in units stays
tracked 76 (142 units), books 9 (497 units), because no tracked input and
no book declares a page; EW5 admits tracked 814, small 200, books 0. With
the float lifted regardless of the page (the first cut of this slice) EW5
admitted tracked 866 and the books would follow -- and book-24 was not the
whole render. So NO BOOK IS ADMITTED, and book96 was not measured (the
task's condition). The 24-chapter book with `body { page: book }` is
windowed (111 / 85 windows at 1- / 2-page windows) and is the whole render
byte for byte; it is now one of `--loop`'s block documents
(`block/book-named`).

### 20.5 The oracle, laws and mutants

`bb eagerwin --loop` ([data](data/d1908/eagerwin-loop.txt), GitHub run
51858433160 and book-named locally): the
new block documents `floats` (left and right floats in units, some taller
than the rest of a page, `clear: left` and `both`, a float as its own unit,
floats after forced breaks), `floats-tall` (right floats of 120-240 mm
beside short units, `clear: right`), `floats-aside` (the book's aside in
sections of indented paragraphs), `long-links` (D1909) and `book-named`
cut and are the whole render, Go and Rust (block 19 documents, 664 / 447
cuts before book-named); tracked 814 admitted, 177 windowed, cuts 29 / 32
(D1905's 49 / 32: D1909 takes no cut through a linked paragraph), small 200
(100), the ledgers (1,299 cuts), the books (declined) equal, and every input
at `eager-window-pages` 0 the whole render; `--slice`
([data](data/d1908/eagerwin-slice.txt)) one window = Render on tracked 814,
small 200, ledgers 4, books 9. The inventory (same run,
[summary](data/d1908/inventory-summary.json)): 1,834 byte-identical. Every
block document now FAILs when it is not windowed at both sizes (it was a
silent pass). Whole-render CPU ([perf](data/d1908/perf.txt), Go, main
against HEAD interleaved): 40 small documents 1.929 / 1.911 s, book-24
1.720 / 1.725 s -- no difference past the noise. Laws:
`kin/eagerwintest.kin` (a unit's float carried under a declared page,
refused without one, the skeleton's refused); `kin/ewlooptest.kin` (the
float state: none, broken, deferred, the digest the same with more units
before, another consumed size another digest, the path's own box not
counted, a live box outside the spine; the cursor's 71/72 to 69/70;
`pl-link-split` on the token's last box, between children, at an edge,
with and without a live float). Mutants, each red through the real gate:
the float count always 0 (floats, floats-tall: a resumed window did not
reach its token, Go and Rust); the cell-14 mark not threaded through the
incremental text pass (floats-tall unequal); `fr-deferred` ignored (floats
unequal); the consumed size dropped from the digest (`bb unit`, three
languages); a page with a float live taken as an edge (floats,
floats-tall: reason 9, Go and Rust); the float lifted without a declared
page (`bb unit`, three languages); `pl-link-split` never refusing
(long-links unequal at both sizes, Go and Rust).

### 20.6 What is left

* The books: a document that declares no page keeps `er-float` until the
  named-page flow paginates a paragraph beside a float as the round's form
  does (D1764's widows relaxation in `pj-page-cands-x` has no counterpart
  in `fl-run`), or a block window can take flow 0.
* Floats in the skeleton (`er-float`), page floats (EW7 (d)), footnotes
  (EW7 (e)), float shapes (`pj-text-final-ok` -3) stay refused.
* A paragraph longer than a window with links in it now has no cut inside
  it: such a window grows, and past twice a production window declines.

## 21. The held pages' store and its bound (D1914, D1915)

§17.4 left the held store's growth: D1902 kept every held page's record on
the window's ninth writer arena `hs` until the last window, and D1910 found
the windowed live peak to be about twice the records (816.2 MiB joint at
30,312 ledger pages, 3.2x D1901's before held pages), not traced. This
section traces it, takes the copy off, and bounds the held bytes on the
embedder's spill. Probes, scripts and raw lines:
[data/d1914](data/d1914/).

### 21.1 The trace

D1910's Rust probe, with a line at every growth of a mapped arena of 32 MiB
or more (old and new storage, the cells kept, mapped bytes live at the
step; `build.sh` with `TRACE=1`), on main b1c1a6dc0:

* **The held store copies as it grows.** `hs` is the only arena that grows
  past 32 MiB before the last window. Past 4 Mi cells an arena grows by a
  quarter (`buf_reserve`, D1758), and a mapped arena takes fresh pages,
  copies its cells and only then unmaps the old ones (`Buf::grow_to`,
  D1895): the old and the new storage are live at once, 2.25x the old
  room. At 10,724 pages the last step, 142.5 -> 178.2 MiB of storage
  beside 28.4 MiB of window, IS the run's mapped peak (349.1 MiB). At
  30,312 pages the step 278.4 -> 348.0 MiB reached 649.9 MiB.
* **At 30,312 pages the last window adds the margin tape three times.** Its
  `mg-held-pass` lays out every page's margin boxes into one tape (`all`,
  grown to 109.4 MiB: 3.8 KB a ledger page), slices the held pages' part
  into a second (`hmtape`, grown to 114.0) while the first is live, and
  `pj-held-section` pushes that into `geo` (grown to 114.0 again) while the
  second is live, each growing by a quarter with its copies. The mapped
  peak, 696.6 MiB, is the store's 348.0 with two tapes and a step of the
  third beside it (682.4 at the last traced step).

So the "2x" was two things: the store's own copy (the peak at 10,724 pages)
and, at 30,312, the last window's three margin tapes on top of the store.

### 21.2 The store (D1914)

* **The records are the render's, not a window arena's.** `ep-held-store`
  builds a page's record as before (`nome.emitloop`: page, flip, left, box,
  the `pairs` range, D1768's lowering state, the ctm stack, the resource
  uses, the packed `dz-hold` prefix) and hands it to the host with
  `held-put` (`nome.port`, new), which answers its number; `hs` keeps
  only the index, three cells a page (record number, `pairs` range;
  `ep-hx-stride`), and `ep-held-check` reads the index. `ep-held-finish`
  reads each record back with `held-get` into one scratch arena, in page
  order, and finishes it as D1902 did. A host with no held store answers
  -1 and the held pages refuse (the count pass renders): every host has
  one, so none does.
* **The host keeps them in pieces that never move** (Go `port.HeldStore`,
  Rust `port::HeldStore`, Java `Port.HeldStore`, C# `Port.HeldStore`): one
  store a render, on the window loop's state (`genWindow`, `GenWindow`),
  put on each window's emission (`Emission.Held`, `with_held`), in pieces
  of 2^20 cells (4 MiB; a record larger than a piece gets its own), each
  record whole in one piece, with its piece and offset in a host index.
  Rust's pieces are mapped pages while a windowed render maps its arenas
  (`Buf::fresh`, D1895), so they go back whole when the render ends. A
  piece is never grown, so nothing is copied: the store's room is its
  records plus at most one piece. NOT LOGIC: the cells are kin's; the
  host only keeps them (kin has no arena of arenas, and a record list is
  what this needs). Justified as host plumbing: four small stores, no
  rule.
* **The margin tape in one growth each** (`nome.margin`, `nome.projloop`).
  `mg-tape-slice` reserves the slice's room before it copies
  (`cells-reserve`, the header and the pages it takes), `mg-held-pass`
  gives `all` back once both slices are cut, and `pj-held-section` reserves
  `geo`'s room, appends the tape and gives it back. The tape is still made
  twice (the whole and the held slice, then the slice and `geo`), but no
  copy grows a quarter at a time beside them.
* **Bytes.** None change: the records are the same cells, read in the same
  order (below, 21.5).

### 21.3 The held bytes (D1915)

What a held page needs at the finish is the margin boxes' state (the
lowering state and ctm stack the body left, its resource uses, its glyph
range) and its settled deflate prefix. The prefix is the page's body
already deflated with fixed codes, its open block's token bits and the few
raw bytes after the cut (`dz-held-unwind`: no raw window, D1763): it is the
page's content stream less its margin boxes, 4,040-5,703 cells (16-23 KB)
a ledger page against the file's 15.9 KB a page at 10,724 pages and 12.7
KB at 30,312 (fonts and objects included). There is no smaller form of it
that `dz-finish` can complete byte for byte; holding the body undeflated
would be larger, and re-laying it out at the last window is the count pass
D1902 removed. So the held bytes are bounded by where they are kept:

* **On the embedder's spill.** A render whose config has a spill opener
  (BG1a's `Config.Spill`/`spill`, D1623) puts its held pages on ONE spill
  the opener answers for the render, opened at its first held page and
  closed (Go `io.Closer`, Rust drop, Java `Closeable`, C# `Dispose`) when
  the window loop ends, four little-endian bytes a cell; only the index
  (12-16 bytes a page on the host, 12 in kin) stays in memory. Each record is
  read back once, at the last window. A spill that fails is `spill-failed`,
  an error (the SDKs return errors and never panic). The opener already
  says "where parked bytes may go", and SPEC's spill paragraph (BG1a)
  already expected per-page records there; SPEC now names it (the held
  pages' store, and the spill paragraph).
* **In memory otherwise**, in the pieces above. The library still never
  writes to disk unprompted (owner decision, 2026-12-10). No new setting:
  a bound in bytes past which records spill would need a spill the
  embedder gave anyway, so the opener is the switch.

### 21.4 Measurements

One render at a time (`run.sh`, `queue.sh`; D1910's probes, the Rust one
with the growth trace, which prints a line a step and costs nothing
measurable), each PDF streamed into a hasher. Main is b1c1a6dc0 (D1910,
D1911); "store" is D1914's held store alone, "D1914" adds the margin tape's
single growths. The machine was loaded (load 17-40), so compare
instructions, not CPU seconds.

| Pages | Host | Tree | Instr G | Heap peak MiB | Mapped peak MiB | Live (joint) MiB | Max RSS MiB | Footprint MiB | SHA-256 |
|---:|---|---|---:|---:|---:|---:|---:|---:|---|
| 10,724 | Rust | main | 2,615.1 | 61.8 | 349.1 | 409.9 | 378.0 | 377.3 | `6503765b` |
| 10,724 | Rust | store | 2,610.1 | 61.8 | 280.2 | 334.1 | 383.2 | 343.0 | `6503765b` |
| 10,724 | Rust | D1914 | 2,611.0 | 61.8 | 247.1 | 304.1 | 347.6 | 306.4 | `6503765b` |
| 10,724 | Go | main | 4,936.1 | 503.9 | -- | 503.9 | 564.5 | 523.6 | `6503765b` |
| 10,724 | Go | D1914 | 4,934.2 | 365.7 | -- | 365.7 | 452.2 | 424.6 | `6503765b` |
| 30,312 | Rust | main | 5,350.1 | 120.6 | 696.6 | 816.2 | 827.5 | 788.6 | `d7dc510f` |
| 30,312 | Rust | store | 5,351.8 | 121.1 | 681.1 | 801.2 | 830.4 | 788.0 | `d7dc510f` |
| 30,312 | Rust | D1914 | 5,352.3 | 121.1 | 563.7 | 683.8 | 724.9 | 682.8 | `d7dc510f` |
| 75,758 | Rust | main | 13,408.0 | 296.9 | 1,682.1 | 1,976.4 | 1,971.7 | 1,930.9 | `58114521` |
| 75,758 | Rust | D1914 | 13,401.1 | 299.0 | 1,385.9 | 1,682.1 | 1,461.7 | 1,673.8 | `58114521` |

* **Rust, 10,724 pages:** live -26% (409.9 -> 304.1 MiB), mapped -29%,
  footprint -19%, RSS -8% (the copy's new storage was never all touched,
  so RSS saw less of it than the mapped count), instructions -0.2%.
* **Go, 10,724 pages:** heap peak -27% (503.9 -> 365.7 MiB), RSS -20%:
  Go's held store was a slice that `append` grew with a copy, the old one
  garbage until a collection, which the pieces take away too.
* **Rust, 30,312 pages:** the store alone is -15 MiB (the copy step was not
  at the peak, the margin tapes were); with the tape's single growths live
  is -16% (816.2 -> 683.8), RSS -12%, footprint -13%, the same
  instructions.
* **Rust, 75,758 pages** (main is D1910's run): live -15% (1,976.4 ->
  1,682.1), mapped -18%, RSS -26%, footprint -13%, the same instructions.
* **The held cost a page.** The store holds 155.8 MiB at the last window's
  start at 10,724 pages (0.0145 MiB a page, 18.0 rows a page) and 344.5 at
  30,312 (0.0114, 12.8 rows a page), records and pieces: the 0.017
  estimated in D1902 was the record at 1,977 pages. The windowed live peak
  is now the source, the store and the last window: 0.028 MiB a page at
  10,724 pages and 0.023 at 30,312 (D1910: 0.038 and 0.027), 3.6-4.4x
  under 0.1. With an embedder's spill the store's part leaves memory.
* **What is left above source + window + store** at 30,312 pages is the
  last window's margin tape, made twice (all T pages' margin boxes, 109
  MiB here, and its slice into `geo`): about 2 x 3.8 KB a page at the
  peak.

### 21.5 Bytes

Every measurement above writes its size's file (one SHA-256 a size, main
= store = D1914 = Go). `bb bglazy`'s eager rows: every ledger windowed =
whole in every job form (object streams, AES-256, both, an attachment, the
colour words), four hosts (eager 9 of 9, four hosts 22 of 22), the held
store 4,040-5,703 cells a page. `bb limits held-spill`: windowed = whole
with the held pages in memory and on a counting spill, four hosts. `bb
eagerwin --loop` and the remote inventory, below (D1914's row).

### 21.6 Guards and mutants

* `bb bglazy` (D1903's bound, tightened): the held store at its largest at
  most 6,144 cells a held page (was 8,192; the ledgers' pages hold
  4,040-5,703, index included), and the window's own arena `hs` at most
  three cells a page: the records are not in an arena that copies as it
  grows. `nome.ObserveHeld` reports the index's cells beside the store's.
* `bb limits` `held-growth` (D1914, Rust, whose mapped arenas the port
  counts): 64 MiB of 16 KB records (a ledger page's) put through the port's
  `held_put` into a render's held store under the windowed render's mapped
  arenas, then each read back and checked: the mapped peak may pass what
  stays mapped by under one piece (4 MiB), and the records must be mapped
  (0.0 MiB over today).
* `bb limits` `held-spill` (D1915, four hosts): a ledger of 160 requested
  pages forced windowed is the whole render's bytes held in memory and on
  a counting spill, the spill written to and every write read back once;
  a failing spill is `refused:spill-failed`.

Mutants, each with the tree committed first, through the real gates (M1,
M3, M4 on the remote runners, one snapshot a mutant; M2 locally too):

| Mutant | Gate | Result |
|---|---|---|
| M1: `nome.emitloop` as at b1c1a6dc0 (the records back in `hs`) | `bb bglazy` | RED: "the window's own held arena is 356924 cells for 64 pages, bound 3 a page: the records are back in an arena that copies as it grows" |
| M2: Rust's held store one growing arena (`Buf::default`, every record in piece 0) | `bb limits held-growth` | RED: "the held store copies as it grows: ... the peak 32.0 MiB over that (under 4)" |
| M3: Go's held store never opens the spill | `bb limits held-spill` | RED: go "held-not-spilled(<nil> writes=0 reads=0) no-error" |
| M4: Java reads a spilled record one cell late | `bb limits held-spill` | RED: java "held-not-spilled(internal: writes=127 reads=1)" |

M2 first ran against a `window-rss` check of two margin-free ledgers
(mapped peak less the store's room, under a quarter of the store's growth),
which PASSED the mutant: at ~1,200 pages the store's copy is a few MiB inside
the window's own arenas' noise. That check was dropped for `held-growth`,
which puts the copy alone on the scale. M4 first threw out of the Java
scenario (an index out of range reading the shifted record); the scenario now
reports an error as "held-not-spilled", as the other hosts did.

### 21.7 What is left

* The last window's margin tape (21.4): its pages could be laid out in
  ranges into the held store's pieces instead of one tape copied into
  `geo` -- a projection-to-emission channel besides `geo` -- or `geo` could
  take the tape in place. About 2 x 3.8 KB a ledger page at the peak.
* The store is read at the finish and then dropped with the window loop;
  pieces could go back as their records are finished, if an emission were
  known to run once (a face refill reruns it, R1).
* The CLI has no spill option, so its held pages are always in memory
  (`--spill-dir` would open a temporary file a render).
* The generator windows (BG3) still take the count pass (§17.6).
## 22. The two flows agree beside a float (D1916, D1917)

### 22.1 Which flow was right (D1916)

D1908 found the named-page flow (the frame path, `fl-run`, which a block
window always takes) breaking the bench book's paragraph beside its `.aside`
3|2 where flow 0 breaks it 4|1. css-break-3 4.4 decides it: "If the above
doesn't provide enough break points to keep content from overflowing the
fragmentainer, then rule 3 is dropped to provide more break points" (rule 3
is `orphans`/`widows`; rules 1, 2 and 4 go only after it). Beside a float,
which of a paragraph's lines lands on which page sets their widths. Kept
whole on the page, the paragraph needs a fifth line, a widow, so `widows: 2`
breaks it 3|2. Broken there, its fourth line is on the next page at full
width, so the text fits in four lines and the page holds them whole. No
break that rule 3 allows is one the paragraph's own layout gives back, so
rule 3 leaves no break, and 4.4 drops it first.
Flow 0 does that (D1764's `pj-relax-rule3`, in the page-local fit). The
frame path corrects a paragraph's lines a whole round later and had only
D1069's pin: the union of the cycle's rows, which narrows a line beside a
float that is not on its page (book-24 page 69's first line, the D1764
fixture's page-two line at 100px past a left float that is on page one
only). The pin breaks rule 3 as well, since it relaxes nothing but the
geometry, and it draws text around a float that is not there. So FLOW 0 IS
RIGHT, and SPEC 2.2.1 already said so ("Rule 3 goes before the pin"). Only
its sentence that the frame path corrects a round later lacked the rule.
That sentence is amended (SPEC: the frame path drops rule 3 before the pin
too).

THE CHANGE. `rd-bands-step-x` (`nome.round`): where the next round's bands
would repeat an earlier round's (D1069's cycle), each paragraph whose float
rows differ across the cycle is checked before it is pinned. If the cycle's
union is not one round's own rows (`rd-bh-floats-cover`) and its `orphans`
or `widows` is above one, both are set to one in the projection's `brk`
(`rd-relax-rule3`, now shared with `pj-relax-rule3`). The paragraph is then
not pinned: the next round breaks it against its own derived rows and lays
it out without rule 3. A paragraph that comes back again is pinned (its rule
3 is gone). A union that is a round's own rows is pinned at once with rule
3 kept, as D1764 does. The search starts after the cycle (`hix`), as after a
pin, and `pj-run` drops the state history, so the next layout is a new
round map's. `rd-bands-step` is the same function with no break arena
(nothing relaxed), and both flows' whole rounds go through `-x`. On flow 0
the page-local fit has already relaxed such a paragraph, so a whole-round
cycle there is one the fit could not serve.

RESULT: the D1764 fixture under `@page n {} body { page: n }` is 3|1, flow
0's answer to the fill. book-24 with `body { page: book }` is byte for byte
book-24 (it was not: pages 68-69 in the inventory's medium, 114-115 in the
bench's). The two flows now give the same bytes on every book.

### 22.2 The differential (D1917)

`bb eagerwin --flows [filter]` (kin/scripts/ewslice.go `flowsMain`, Go)
renders every input as it is and again with a user sheet,
`@page nome-flows {} :root { page: nome-flows }`. That page of no rules
keeps every page's geometry and style, so for a document on flow 0 the
sheet changes only the flow. An author `page` on the root wins. Any
difference FAILs unless kin/scripts/flows-known.txt lists the input with
its reason. On main before D1916 the books differed (book-24 at least).
On the D1916 tree (GitHub run 51871268991) tracked inputs were 1,491 of
1,527 equal, small documents 200 of 200, ledgers 4 of 4, books 9 of 9. The
36 that differed fall into:

* 20 line clamps, the two webkit-line-clamp-027 files (a legend), 4
  fieldset/legend documents and css-break's root-margin-001-print: D1897's
  known divergences, which EW5 already refuses in a unit (`eb-flow`).
* FIXED, 6: multicol-span-all-004 and its ref (1 page -> 3),
  chromediff/newsletter-columns (1 -> 2), report-two-column (1 -> 3),
  contain-paint-015 and -016 (1 -> 2, PASS pushed to page two). The cause
  is `np-resolve` (css-page-3 8.1's used values), which walked the boxes in
  RANK order. A box allocated after the boxes it wraps (a column set's
  anonymous box; a table row group's) ranks past them (D1667), so its
  descendants took the empty string, and `fg-breaks` forced a page between
  a table and the spanner after it. That is wrong for any document that
  declares a page, windowed or not. `np-resolve` now walks down the tree
  from each box no box holds (`kin/namedpagetest.kin`; engine rows "D1917 a
  table before a spanner").
* OPEN, 3: chromediff/invoice-bootstrap, invoice-flex-header and
  acceptance/layoutmathinput/values. Each is a `box-sizing: border-box`
  table cell with a specified width, painted at another width on the frame
  model (the cell's background 115 px where flow 0 gives the column's 231;
  equal with `content-box`). The frame model restores the raw border-box
  flags and resolves again (`fg-layout-model`, D1734's one differing field).
  It is listed in flows-known.txt as OPEN. EW5 does not refuse it, but no
  admitted input has such a cell.

After the fix: 1,497 of 1,527 tracked inputs equal and the 30 listed (run
51874331089's Go arm, the list's every entry).

### 22.3 The books are not admitted yet

With the flows agreeing, `er-float` in a unit was lifted whatever the
document declares, and the census admitted all 7 books (3-192 chapters).
`bb eagerwin --loop book/` then showed that books 3-48 windowed are the
whole render at 1- and 2-page windows, and every book at threshold 0
(production windows) is too. But book96 (453 / 400 windows) and book192
(928 / 797) at 2-page windows are NOT. Two chapter headings' bold `C` is
drawn without the ActualText the whole render draws all 96 under (pages
545 and 553 of book96). The cause is not the flows. A window decides which
glyphs are plain from its own glyph pairs (`tp-plain-index` over the
window's `uni`). The whole document maps glyph `C` of the bold face from
`C` (the `Chapter ` before every heading) and from a small-caps `c`
(`span.term`, synthesized small caps draw the capital), so the whole draws
it under ActualText. A window holding a heading and no small-caps `c`
marks it plain. D1898 forced the whole's verdict only for the glyph where
the body and margin maps meet. The same failure is on main under a declared
page (book96 with `body { page: book }`, 2-page windows, on e0c2de3d4). It
passes with the small caps removed, and it still fails with the floats
removed. So the lift is reverted (`er-float` in a unit stays lifted only
under a declared page, D1908's rule) and the books are not admitted. The
fix it needs is the whole document's verdict in every write window: the
count pass's merged body map (`ef-merge-map`, the `sim` of the hosts' loop)
gives every glyph the whole draws under ActualText, and each write window
forces them all, where D1898 forces one.

A second fault turned up while measuring. On a probe tree with the lift,
book96 at A4 (794 x 1123 px) with no fonts resolved goes through production
windows (9 of them), and at pages 324-325 it lays a paragraph beside an
aside otherwise than the whole render does. The whole pushes the paragraph
to page 325. The windowed render starts it on page 324 beside the float,
one or two words a line. Go and Rust give the same wrong bytes (6,475,427
against the whole's 6,475,372). On main it fails the same way under a
declared page (`body { page: book }`, e0c2de3d4: pages 324-325). The two
whole renders, each flow, are equal there, so this is the window loop's own
fault (floats across a cut, EW7 (c)), not a flow divergence.

Book96 measured on that probe tree (not admitted, and the bytes differ as
above; production windows, A4, one run at a time, data/d1897's probes):
Rust live 56.5 MiB + 48.4 mapped against 230.9 whole, RSS 131-137 against
280-283, 55.0 G instructions against 32.5. Go 107.6 MiB against 326.2,
RSS 155 against 442, 107.7 G instructions against 63.9. The plan's
projected ~60 MiB holds for Rust's live heap.

### 22.4 Laws, mutants, inventory

Laws: `kin/bandcycletest.kin` (a flip drops rule 3 before it pins, then
pins on a second cycle; a cycle whose union is one round's rows pins at
once with rule 3 kept), `kin/namedpagetest.kin` (a used page value reaches
the children of a box ranked late), engine rows "D1916 widows no consistent
break meets, under a declared page" and "D1917 a table before a spanner".
Mutants, each red through the real gates on GitHub:

* m1, the frame path's relaxation removed: engine, the D1916 row.
* m2, the paragraph relaxed and pinned anyway (the relaxation order
  wrong): `bb unit` in three languages.
* m3, the union-is-a-member check skipped: `bb unit` in three languages.
* m4, `np-resolve` back to rank order: engine, the D1917 row, and
  `bb unit`.

The inventory ([summary](data/d1916/inventory-summary.json), run
51888555552 against main ee5153982; 51878182156 against e0c2de3d4 the same) has 1,834 inputs and 1 changed, test/driver/render/doc.html
pages 10-11. That is its D1067 cycling paragraph, which the page-local fit
does not serve: it was pinned 3|2 and is now 4|1 with rule 3 dropped, the
change D1764 made to the engine's copy of the same paragraph.

## 23. EW10: the cascade a batch of elements at a time (D1912, D1913)

At the 2,000-page ledger's `before-boxes` the cascade's working arenas were
252 MiB (D1866/D1882's inventory): the matches (cw1, 113.7), the kept
matches for D1108's replay (cw10, 90.9), the element list (cw0, 23.8) and
the order (cw7, 23.8). They are built over the whole element list before a
style row is written, so the input phase grew with the document, and EW5's
loop (§15.5) found the resident's preparation binding: 667 MiB live on the
ledger forced onto the loop.

### 23.1 The batched cascade (D1912)

A document of more elements than a batch (`cw-batch-default`, 4,096;
`NOME_CASCADE_BATCH` is the gates' poke, `cw-batch-size`) is matched and
cascaded a batch of element-list positions at a time (`nome.cascadeloop`,
every host):

1. `cw-batch-begin`; per sheet `cw-sheet-facts` -- `cw-sheet`'s hand-in
   without its match (declaration facts, counters, `@page`, the
   declaration rows, and where they start, kept in the batch state `cbs`);
   per `style` attribute `cw-inline` into `cin`; `cw-batches-begin` (the
   property order, the attributes' rows sorted by position, the packing
   started).
2. Per batch: `cw-batch-end` (the batch size on, and the batch that holds
   the root reaches its `body`); per sheet `cw-sheet-range` (the sheet's
   rows read back from `cdr` by the same walk that wrote them,
   `cw-sheet-rows`, its index, and `cw-sheet-match` over the range with
   nothing kept); `cw-batch` (the attributes' rows of the range appended,
   the matches ordered, the writing modes folded, the style rows written
   and packed 512 elements at a time as `cw-cascade` packs them, the
   pseudo-elements' matches kept in `cmt`, the batch's arenas emptied).
3. `cw-batches-end`: the pseudo-elements' matches ordered (`cor`), the
   packing ended, the batch arenas given back.

WHY THE ROWS ARE THE SAME ROWS. A position's matches are its sheets' rows
in sheet order and tree order, the `style` attribute last, whichever batch
matches it: a match reads only the sheet and the DOM (every combinator,
`:has()`, `nth-*` walks `nodes`; the sibling memo and the name verdicts are
caches keyed by element that a fresh batch rebuilds). Counters, custom
properties, `var()`, `@property` and inheritance are computed from the
style rows afterwards, not in the loop. The one top-down step inside it is
the writing mode, which reads the parent's entry of `cwm`, a whole-document
table every earlier batch filled (the list puts an element after its flat
parent). The principal writing mode (`cw-principal`) needs `body`'s before
the root's rows are written, so the root's batch reaches `body`, and a
child of the root in a later batch reads the root's own mode, saved in
`cbs`, as the whole list's did. The packing's result does not depend on how
the elements are grouped (`sv-pack-batch`'s state is the style, its blocks,
heads and chain). A batched cascade keeps no matches (cw10): a re-cascade
(media, container rounds) matches again, which is what a small document's
replay saves and a large one cannot afford to hold.

What stays the document's: the element list (cw0), the declaration facts,
rows, texts and property order (cw2-cw5, `cdt`), the `@page` candidates
(cw8), the writing-mode table (cw6), the packed style arena and its index,
the pseudo-elements' matches (cw1, cw7) and the DOM. A document under a
batch runs today's whole-list path unchanged.

### 23.2 The footnote pseudo-elements' matches (D1913)

HTML's sheet gives every element a `::footnote-call` and a
`::footnote-marker` (css-gcpm-3's defaults, `uasheet.py`), so the kept
pseudo-elements' matches were two rows an element: 24 MiB on the ledger,
~0.9 GB at 75,000 pages, all for elements that are no footnote. The only
reader of those two in a render is generated content, which asks only an
active note (`gn-active-footnote`) for its own position (`cw-pseudo-at`).
`float` is not inherited and nome has no `all`, so an element whose
computed `float` is not `none` has a `float` style row (`cw-winners` writes
one for every property with a candidate): a batch keeps a footnote
pseudo-element's matches only for such an element and counts the rows it
drops (`cbs` cell 8). A host asked for either pseudo-element's whole arena
on such a document (an embedder's `PseudoWinner`/`PseudoValue`, never a
render) matches the sheets again a batch at a time for that pseudo-element
alone (`cw-pseudo-dropped`, `cw-pseudo-batch`; Go `pseudoRematch`, Rust
`pseudo_rematch`, Java, C#), so the answer is the whole list's.

### 23.3 Results

Measured one at a time on main ae1813cca and this change on it (before
D1908-D1911), D1895's Rust probe
(counting allocator + mapped-arena sampler) with marks around the first
cascade, D1897's Go probe (GOGC=20, live heap every 5 ms), `/usr/bin/time
-l` instructions; every pair the same SHA-256
([data](data/d1912/measurements.txt)):

| input, route | cascade phase peak (Rust heap) | working arenas kept at its end | peak | RSS | instructions |
|---|---|---|---|---|---|
| ledger 1,977 pages, EW5 loop, Rust | 413.6 -> 191.0 MiB | 252.3 -> 27.8 | live 667.0 -> 442.6, heap+mapped 769.0 -> 547.9 | 756 -> 626 MiB | 576.3 -> 575.7 G |
| ledger, EW5 loop, Go | | | 1,000.5 -> 688.5 MiB | 1,087 -> 831 | 1,073.7 -> 1,071.5 G |
| ledger, whole, Rust | 413.6 -> 191.0 | 252.3 -> 27.8 | 775.8 -> 775.8 | 1,043 -> 1,134 | 368.0 -> 367.0 G |
| ledger, whole, Go | | | 986.3 -> 997.1 | 1,307 -> 1,098 | 703.1 -> 706.6 G |
| ledger 10,724 pages, EW5 loop, Rust | 1,734.3 -> 857.1 | 985.3 -> 103.2 | live 2,836.2 -> 1,954.1, heap+mapped 3,175.1 -> 2,293.0 | 3,137 -> 2,499 | 2,667 -> 2,670 G |
| ledger 10,724, EW5 loop, Go | | | 3,821.7 -> 2,711.7 | 4,477 -> 3,360 | 4,938.9 -> 4,944.6 G |
| book96, whole (refused by the census), Rust | 33.0 -> 24.9 | 11.0 -> 2.4 | 231.0 -> 231.0 | 301 -> 303 | 32.53 -> 32.52 G |
| book96, whole, Go | | | 359.4 -> 363.6 | 377 -> 377 | 63.85 -> 63.91 G |

Rebased onto D1908-D1911 (e0c2de3d4), the ledger on the loop, Rust: live
667.0 -> 442.6 MiB, heap+mapped 773.0 -> 563.9, RSS 924 -> 680, 574.8 ->
574.3 G instructions. book96 is admitted by the census since D1908 but the
loop declines it before a byte (no window), so it renders whole; its
cascade is the row above.

The ledger's cascade ran 147 batches (10,724 pages: 662), the most one
batch's working arenas held 271,343 cells (1.0 MiB), and 1,203,866
footnote pseudo-element match rows were not kept (5,415,262). The whole
render's peak is later than the cascade (the working arenas were already
given back after the box tree, D1702), so only the loop's peak moves; the
loop's resident preparation no longer binds at the cascade. Instructions
are within 0.5% either way (the sheets' indexes are built once a batch:
147 times on the ledger, a few hundred thousand instructions each).

### 23.4 The oracle, laws, guard and mutants

* `bb cascade` and `bb computed` (`kin/scripts/cascadewalk.go`'s
  `cwBatchCompare`): every case document cascaded the batched way at
  batches of 1, 2, 3 and 7 must equal the whole list's in the style arena
  and its index, the writing modes, the declaration rows, facts, texts,
  property order, `@page` candidates and every pseudo-element's arena (the
  footnote ones through the hosts' rematch), and each footnote
  pseudo-element's rows of every element with a `float` row
  (`cw-pseudo-at`, what generated content reads). New cases: sibling
  combinators and `nth-*` at every batch edge; a footnote's call and marker
  (three).
* `bb driverdocs cascade` and `computed` with `NOME_CASCADE_BATCH` unset, 1
  and 3: every assertion, Go and Rust byte-identical. Renders under
  batches of 4,096 (default), 7, 1 and 2^30 (whole): book96 and 18 tracked
  documents (footnotes, gcpm, page, writing modes, tables, invoices) the
  same bytes on C# (all 18), Go and Rust (the 12 their drivers render; the
  other six refused alike under every batch) ([data](data/d1912/ident.txt)).
* Laws (`kin/cascadelooptest.kin`): a batch ends at its size and the
  root's reaches the body (a batch boundary does not split the root from
  the `body` whose mode it takes); batched writing modes are the whole
  list's at batch sizes 1-7, a child of the root in a later batch reading
  the root's own mode.
* Guard: `bb limits memory` (Go) and `memory-arenas` (Rust): between the
  1,200- and 3,600-row ledgers, resolved, at least twice the batches, one
  batch's working arenas within a quarter (267,497 cells both), the
  pseudo-elements' matches under a cell a node added (0). `memory-peak`'s
  D1702 row now measures under one batch (100 and 500 rows), where the
  whole list's arenas are still the release's to give back; above a batch
  only the element list is (192 bytes a row).
* Mutants, each red through the real gates: (a) the root's batch not
  reaching `body` (`cw-batch-end`) -- both laws; (b) the root's own mode not
  saved for the later batches (an inherited value read from a batch that is
  gone) -- the writing-mode law; (c) a batch's sheet match starting one past
  its edge -- `bb cascade` (246 of 280 cases, the sibling case among them); D1913:
  no footnote match kept -- `bb cascade`'s `cw-pseudo-at` comparison; the
  hosts' rematch skipped -- `bb cascade`'s pseudo-element arena comparison;
  the guard: `cw-batched` never batching -- `bb limits memory` ("the
  cascade ran whole"); a batch's matches not emptied -- `bb limits
  memory` red, but by a panic (the stale matches index before the next
  batch's range), not by the guard's sentence
  ([mutants](data/d1912/mutants.txt)). No
  sibling state crosses a batch edge by construction, so (c) is an edge
  mutant; the sibling case is what pins a `+`, `~` or `nth-*` match at
  every edge of batches of 1-7.

### 23.5 What is left

* The element list (cw0) is still the document's: 13 cells a node and five
  key cells an element, 23.8 MiB on the ledger, 103 MiB at 10,724 pages.
  The batch could build its own range's keys.
* The footnote rematch re-runs every sheet over every batch for one
  pseudo-element; an embedder asking it of a large document pays a second
  cascade's matching.
* FOUND: `:has()` reads its argument as a descendant search only
  (`has-matches`): `:has(> li)` and `:has(+ x)` never match. Not this
  change's; a ROADMAP item.
* The loop's peak is now elsewhere in the resident's preparation (the box
  tree and layout facts of the resident, §15.5).

## 24. The books admitted (D1920, D1921)

§22.3 left the books out for two window-loop faults. Both are fixed here
and `er-float` in a unit is lifted whatever the document declares: the
census admits all 7 bench books.

### 24.1 Every write window reads the whole's plain-glyph verdict (D1920)

A cluster of one character and one glyph is drawn without ActualText only
where the whole document's glyph map names its glyph as that character
(`tp-plain-index`, R3). The map is first use: the text pass visits the rows
in reverse and keeps a glyph's first pairs (`tp-uni-settle`), the margin
pairs on their own after them. A window decided from its own pairs. The
bench book's bold face draws `C` for the `Chapter ` before every heading and
for a synthesized small-caps `c` (`span.term`), and the whole meets the
small-caps one first, so its map names the glyph `c` and the whole draws all
96 heading `C`s under ActualText. A window holding a heading and no
small-caps `c` named it `C` and drew it plain (book96 at 2-page windows,
pages 545 and 553; book192 too). D1898 forced the whole's verdict on one
glyph only, the one where the body and margin pairs meet.

The fix generalises D1898 in two halves.

* THE COUNT PASS'S MERGE IS THE WHOLE'S BODY MAP. The count pass already
  merges its windows' body pairs as the writer will (`ef-merge-map`, the
  hosts' `sim`). At its end that merge is the whole document's body map,
  and the hosts keep it (`genWindow.plain`, `GenWindow.plain`) for the write
  pass. Every write window's verdict, in the projection
  (`tp-plain-clusters-of`) and in emission where a replayed paragraph is
  marked (`ep-pages-file`), reads that map and then the window's own margin
  pairs (`tp-plain-index-of`, `nome.textpass`), with D1898's cut and force
  still on the junction. The map reaches kin as a new last arena of
  `pj-step` and `ef-step` (Java and C# pass an empty one, so their windows
  read their own pairs as before).
* THE HELD PAGES CANNOT KNOW IT. D1902 holds every page as its settled
  deflate prefix, so a window's ActualText is decided when it is lowered,
  and the whole's map needs every later window. So each write window notes
  the entry its verdict read for every glyph its own pairs name
  (`ef-plain-note`, `nome.emitfile`: an open-addressed table over the
  render that grows). Two windows that read two entries for one glyph
  cannot both be the whole's, so the held pages refuse at once. At the last
  window, before its emission writes a byte, every note is checked against
  the whole document's map, the writer's merge (`ef-plain-check`). Either
  failure refuses the held pages (reason 8, the count pass renders again,
  now giving the write pass the whole's body map). A counted render whose
  notes still fail (a margin box naming a glyph otherwise than every body)
  declines.

The held route stays where the windows agree. Book96 at production windows
(A4, no fonts, 9 windows; or with the bold face resolved at the oracle's
637.5 x 825 px pages, 14 windows) is held and checked with no clash. Only
the oracle's 1- and 2-page windows, which hold a few chapters each, clash
and take the count pass.

### 24.2 A cycle's new pin is read (D1921)

Book96 at A4 with no fonts, at production windows, laid chapter 64's
paragraph after an `.aside` at full width over the float on page 324
(window 6, global pages 270-329, its units 53-66). The whole render pushes
the paragraph to page 325 and narrows its first lines beside the rest of
the float. The windowed bytes were 6,475,427 against 6,475,372.

The window did nothing wrong. The window's document (chapters 53-66) has
the same paragraph wrong when rendered whole, and so has chapter 64 alone
(5 pages, `settled false`, 3 rounds, 1 pin). Chapters 63-66 and 60-66
settle and are right. It is a fault of the frame path, which every block
window takes. With the page undeclared, chapter 64 alone is right (flow 0
settles inside the round through the page-local fit).

The trace of chapter 64 alone on the frame path:

* Round 1 lays the paragraph out at full width beside the float, and its
  bands carry the float row (30 cells).
* Round 2 reads them. Narrowed, the paragraph cannot break, so it goes to
  the next page, and the float row is gone (24 cells).
* Round 3 reads that and lays it out at full width again (30 cells). The
  repeat is a cycle, and the paragraph's union of rows is round 1's rows
  (D1916: no relaxation, a pin at once).

So `next`, with the pin, is round 1's bands again, and the state digests
them. The history then said cycling, and the winner held the state, so the
loop stopped on round 3. Round 3 read round 2's bands, so the paragraph is
at full width under the float its pin keeps. The book's whole render was
still changing elsewhere at that round, so it ran on and read the pin.

The fix is in `pj-run`: a round whose `rd-bands-step-x` adds a pin drops
the state history, as a D1916 relaxation already does. The round after a
pin then reads it. Chapter 64 alone settles in round 5, byte for byte the
flow-0 render. The engine rows "D1921 a cycle's new pin is read before the
loop stops" use the same shape at 400 px pages: a one-word paragraph beside
a float at the top, then 340 px, a 100 x 40 px right float and seventeen
40 px words, which break neither 2|1 nor 1|2. Under a declared page it was
one page with the paragraph's two lines under the float. Now it is flow
0's two pages, and the paragraph is narrowed by the pin's rows on page two
too (8, 8 and 1 words). The inventory has 1,834 inputs, all byte-identical
(no tracked input, small document or book met a member-union pin on a
round that otherwise repeated).

### 24.3 The lift and the census

`ew-reasons` now clears `ew-unit-carried` in every unit, a page declared
or not ([census](data/d1920/census.txt), against
[D1908's](data/d1908/census.txt)):

* Reason 32 in units falls from 76 tracked inputs to 0 (the one skeleton
  float stays), and from 9 books to 0.
* EW5 admits 866 tracked inputs (was 814), 200 small documents and 7 books
  (was 0). The 7 are books 3-192. The two realistic books stay refused by
  their units' reasons 532: footnotes (16, EW7 (e)), `target-counter()`
  (4, EW8) and `article { page: chapter }` (512, EW7 (b)).

### 24.4 Book96 measured

This is book96 at A4 with no fonts resolved, on the production route. Its
9 windows are held. The whole render is at `eager-window-pages` 1,000,000.
The runs were one at a time, rebased over D1912's cascade by batch
([data](data/d1920/measurements.txt), which also has the rows from before
the rebase). Both PDFs are the same SHA-256 (d166ce6c..., 6,475,372 bytes,
480 pages).

| | live heap MiB | mapped MiB | RSS MiB | footprint MiB | instructions G |
|---|---|---|---|---|---|
| Rust windowed | 47.9 | 51.4 | 121.3 | 86.8 | 55.4 |
| Rust whole | 230.9 | 0 | 278.2 | 173.3 | 32.5 |
| Go windowed | 101.3 | -- | 156.9 | 123.3 | 108.6 |
| Go whole | 318.7 | -- | 435.8 | 358.7 | 63.9 |

Rust's live heap is 21% of the whole render's, heap plus mapped 40%
(sampled together, 91.5 MiB), and RSS 44%. Go's live heap is 32% and its
RSS 36%. Before the rebase, Rust windowed was 56.5 MiB live and Go 115.5.
D1912's batches took the rest of the resident cascade out of the window
peak. Windowing costs 1.70x the instructions on both hosts. Each window
lays its own rounds out, and the resident's preparation binds (EW10). The
plan's projected ~60 MiB holds for Rust's live heap.

### 24.5 The oracle, laws, mutants

`bb eagerwin --loop` now requires every `book/` input to be windowed at
both sizes, as every block document already was (`ewslice.go`). A decline
is a FAIL, not a silent pass. The books are its permanent cover for both
faults: D1920's by book96 and book192 at 2-page windows, D1921's by the
engine rows (the oracle's pages are not A4). On GitHub, run 51904861908
on the rebased tree ([loop](data/d1920/eagerwin-loop.txt), 41 minutes
for both arms; 51897068792 before the rebase gave the same counts):

* Books 3-192 are windowed at 1- and 2-page windows (7/9, 9/14, 32/47,
  92/103, 199/205, 453/400 and 928/797 windows), and each is the whole
  render byte for byte, Go and Rust. The two realistic books are declined
  by the census.
* Of 1,527 tracked inputs, 866 are admitted and 202 windowed (was 177),
  cuts 29/32, all equal. Small documents: 200 (100 windowed). Ledgers
  1,299 cuts. Block documents: 20, 755/549 cuts. All equal.
* Every input at threshold 0 is the whole render.
* `--slice` ([data](data/d1920/eagerwin-slice.txt)): one window is Render
  on tracked 866, small 200, ledgers 4 and books 9.
* `--flows` ([data](data/d1920/eagerwin-flows.txt)): tracked 1,497 of
  1,527 equal plus the 30 listed, small 200/200, ledgers 4/4, books 9/9.

Laws in `kin/ewlooptest.kin`:

* A write window reads the whole's body map: its own `C`, the whole's `c`,
  its margin pairs after the cut, and a margin pair naming the glyph
  otherwise.
* Two windows reading two entries for a glyph clash.
* The last window checks every note against the whole: a `c`, or a run of
  two pairs, fails.
* The notes grow and keep every entry.

`kin/eagerwintest.kin`: a unit's float is carried with or without a
declared page.

Mutants, each emitted with the stamp deleted, confirmed in gen/ and run on
GitHub:

* m1, the window verdict local again (`tp-plain-index-of` ignoring the
  map): `bb unit` RED in Go, Rust and C# (the body-map law); run
  51898154740.
* m2, the fault-2 carry dropped (no history drop on a new pin): engine RED
  on "D1921 ... under a declared page" (one page, the lines under the
  float); run 51898430885.
* m3, the notes and the check never failing (the held pages keep their
  own verdicts): book96 at 2-page windows is not Render's, Go and Rust RED;
  run 51898711468.
* m4, the lift back under a declared page: `bb unit` RED (the
  eagerwintest laws), and book-24 declined at both sizes, which `--loop`
  now FAILs; run 51899045524.

The inventory ([summary](data/d1920/inventory-summary.json), run 51904861908
against main fa728a978, expected identical; 51897068792 against 52f50ddf7
the same) has 1,834 inputs, all byte-identical, and the four hosts agree.

### 24.6 What is left

* EW2's generator windows (four hosts) still read their own pairs, with
  D1898's junction checked and nothing else. No generator input names a
  glyph two ways. The notes would carry over as they are.
* A counted render whose notes fail at the last window declines after its
  first bytes under `RenderTo` (`emit-incomplete`), as D1898's collision
  did. That needs a margin box naming a glyph as no body does.
* The held route clashes at small windows on the books and pays the count
  pass there (the oracle's 1- and 2-page windows). Production windows hold
  whole chapters and agree.
* Floats in the skeleton, page floats (EW7 (d)), footnotes (EW7 (e)) and
  float shapes stay refused. So did the border-box table cell on the
  frame model (D1917, open) until D1926 (§25).

## 25. The frame model keeps what the passes after the raw model own (D1926, D1927)

D1917's differential (`bb eagerwin --flows`) listed 30 tracked inputs whose
declared-page copy is not the document: 3 OPEN and 27 of D1897's `eb-flow`
divergences. The named-page flow lays its pages out on a frame model: the
source model with each box's style inputs restored from the raw model (the
model before the table pass and the text pass, `fg-restore`) and resolved
again at the page's geometry. The open three and the line clamps were cells
the raw model holds that a later pass owns.

### 25.1 Which path was right (D1926)

* **The table cell (invoice-flex-header's `th style="width:50%"`).** css-tables-3
  3.10.2: a cell's "width (including borders and paddings) is forced to the
  widths and inner spacings of the columns they span"; its `width` is only a
  column measure (3.8.2). Flow 0 gives a `width: 50%` cell its column (50%
  of the table). The frame was wrong: the table pass writes the cell's used
  width into the source (`tl-place-cell`) and clears its pending border-box
  conversion (`bm-resolve-edges-in`), and `fg-restore` restored a
  `border-box` cell's authored width (raw bit 1, the pending conversion)
  where it never restores a `content-box` one's. A frame the table pass does
  not lay out again (`fg-rewidth-restored`: the page's width is the nominal
  one) then resolved the 50% against the cell's own column: 115 px of a 231
  px column, 100 px of 200 in the engine row. FIX: `fg-restore-flags`: a
  non-orthogonal table cell takes the source's inline-axis bits (1 and 8192)
  in `fg-restore` and `fg-restore-self`, so nothing of its inline style is
  restored and both flows give it the column's width. Its block axis is
  restored as before.
* **The flex item (invoice-bootstrap's totals; its cells have no width, so
  D1917's diagnosis was the other document's).** The same fault in a flex
  container: Bootstrap's `.col { flex: 1 0 0% }` under `.row > * { width:
  100% }` and `*, ::before, ::after { box-sizing: border-box }`. Where the
  page's width is the nominal one and no inset applies, `fg-layout-restored`
  lays the frame out without the flex and grid passes
  (`fg-rewidth-restored`), so an item's inline size is still the source's,
  the flex algorithm's (css-flexbox-1 9.7) -- which a `content-box` item
  keeps. A `border-box` item's authored `width: 100%` was restored instead,
  and its right-aligned text was drawn a page width to the right (752 pt on a
  612 pt page; the engine row's second 100 px item 176 px wide). Flow 0 was
  right. FIX: on such a frame (`fg-keeps-items`) an in-flow flex or grid
  item keeps its inline axis as a cell does (`fg-item-marks`); a frame that
  sizes the tracks again restores the items' style inputs as before
  (`fg-track-inputs` reads them).
* **The percentage gap (layoutmathinput/values, case 37).** Not a table
  cell, as D1917 thought: a `box-sizing: border-box` wrapping flex container,
  224 x 124 px with 10 px padding and a 2 px border, `gap: 20% 10%`. css-align-3
  8.1 resolves a percentage gap against the content box: 20% of 100 px, flow
  0's. `mp-gaps` (`nome.layoutplans`) takes the block size cell as the basis,
  and on the frame that cell holds the restored border-box height until
  `bm-resolve-blocks` converts it, after the inline walk that resolves the
  gaps: 20% of 124 px, the second row 4.8 px low. FIX: `mp-gap-content`: a
  pending border-box height (bit 2) has its block edges taken off first.
  Flow 0 resolves the gaps after the conversion, so it is unchanged.

### 25.2 The line clamps (D1927)

The 20 line-clamp tests (and webkit-line-clamp-027's clamp) were the same
kind of fault: the text pass marks every box after a clamp point
(`bm-set-clamped`, bit 1024 of the box-sizing cell) and the boxes whose lines
end at one (`bm-set-clamp-point`, 2048) after the raw model is taken, and
`fg-restore` gave the cell back from the raw model but for D1414's
column-stretch bit 512. Every frame laid out and painted the boxes after the
clamp point (line-clamp-008: 2 pages where flow 0 has 1). FIX:
`fg-round-bits` (512, 1024, 2048) are the source's. 17 of the 20 now render
byte for byte as flow 0. The other 3 paint alike (every fill and every
glyph run the same) and differ in their font subset only:
line-clamp-auto-015 and -045 (a clamp by height, `line-clamp: auto`), where
flow 0 embeds the glyphs of the lines the clamp hides and the frame path
does not, and line-clamp-with-floats-006 (a float before the clamp point),
whose ToUnicode entries come in another order. Both come from which text
pass marks the glyphs, not from layout.

So `er-flow` stays on a line clamp: a window takes the named-page flow, and
windowed must be the whole render's bytes, which those three are not. A
census lift (a clamp a reason only on the spine, as `eb-clip`, since a
container in a unit counts only the unit's lines) is the next step once the
glyph marks agree; it was tried here and taken back.

### 25.3 What stays in flows-known.txt, and why it is not cheap

* **The three line clamps above**: the glyph marks of the text passes, a
  font-subset question on both flows (flow 0 embeds glyphs it never draws).

* **A fieldset's rendered legend** (case-35, case-42, form-application,
  legend-select-width, webkit-line-clamp-027 and its ref). `fl-resolve`
  (`nome.formlayout`, HTML 15.3.12) writes the legend's block margins -- it
  straddles the fieldset's block-start border -- into the model after the
  raw model is taken, and `fg-restore` gives every box its eight edge cells
  back from the raw model, so the frame draws the legend below the border
  (case-35: the legend 10 px low, the fieldset 10 px lower). The cells are
  ordinary margin cells, so the source's cannot be kept by a mask as the
  marks above are; `fg-restore` would need to know which box is a rendered
  legend (the node arena, which none of its callers pass) or a new mark in
  the box-sizing cell, and two of the four documents are refused as forms
  (`eb-form`) anyway.
* **The root's block-start margin taller than the page**
  (root-margin-001-print). Flow 0 gives that margin a page of its own
  (`rd-margin-page`, D1385: a blank first page, the root on the next); the
  named-page flow's page loop (`fl-run`) has no such page, so it truncates
  the margin. A margin page there is a page with no fragment through every
  per-page arena of the flow (sizes, budgets, frames, page names, footnote
  state, D1840's blank recheck) and shifts its first-page tests
  (`fl-root-first`). Not cheap; any non-zero root margin stays refused.

### 25.4 Not fixed: a border-box cell's length width as a column measure

The probes found flow 0 giving a `box-sizing: border-box` cell with `width:
150px` and 8 px padding a 166 px column, as a `content-box` one: css-tables-3
3.8.2 deduces the padding and border from a border-box width, so the column
is 150 px (the cell fills it on both flows now). Both flows share the column
measures, so the differential does not see it; fixing it changes flow 0's
bytes for every such table (Bootstrap's `*, ::before, ::after { box-sizing:
border-box }`) and is left as its own item.

  float shapes stay refused. So does the border-box table cell on the
  frame model (D1917, open).

**Fixed in D1930 and D1931.** `tm-want` takes a `border-box` cell's length
as its outer width (never below its edges; the boxes' `border-box` mark,
bit 65536, is never cleared, so the table pass still knows it after
`bm-resolve-edges` spends the pending bit), and -- by the owner's decision
of 2026-12-28 -- a cell's `width` is no longer its column's minimum
(css-tables-3 3.8.2, CSS 2.1 17.5.2.2's rule dropped), `min-width` and
`max-width` are measures, and a cell's intrinsic row is its content's
(`in-fill-pre`). Both flows still share the measures, so `bb eagerwin
--flows` is unchanged by it; flow 0's bytes move for the inputs D1930's row
lists. Dropping the width as a minimum unmasked two things the minimum had hidden: a table's own contribution to its ancestors' intrinsic widths was its widest cell, not its columns' sum (now `tl-intrinsic`, css-tables-3 3.9.1), and a declared-width page window (`pl-declared`) compared column minima that body content now raises -- it ignores them, and `pj-run` declines a window whose table is squeezed below its max-content width (`tl-squeezed`), the one case the minima reach the widths.

## 26. EW7 (b): page names, sides, blank pages and page groups across a cut (D1918, D1919)

Before this slice the census refused three things for this item with one
reason, `er-page` (512): a unit's `page` other than `auto` or a spread
break (`break-before`/`-after` `left`, `right`, `recto`, `verso`) in a unit,
and, as a document reason (`ed-page-sides`), an `@page` prelude naming
`:left`, `:right`, `:blank` or `:nth(`. `:first` was never refused, and a
named page in the skeleton was carried already (D1818's frame: the skeleton
is laid out in every window). Both kinds are lifted here.

### 26.1 What a page's selection reads

A page's `@page` rules (`pm-matches`, `nome.pagesel`) ask its name and four
facts of its number: whether it is the document's first page (css-page-3
4.2.2), blank, a left page or a right page (3.3, the parity under the page
progression); css-gcpm-3 3.1's `:nth(An+B [of name])` asks its index from 1
and its place in the page groups it is in (3.2). A spread break inserts a
blank page when the page after it would be the wrong side
(`rd-blank-before`). The name is the first box's on the page (8.1,
`fg-pending`), which a window holds. Everything else is the page's NUMBER,
and a window numbers its pages from its own first: the carried
predecessor's, whose page count there is known only once it is laid out.

### 26.2 The page base (D1918)

* **Where the document's numbering starts in a window.** A resumed block
  window lays out its anchored unit after the predecessor and a forced break
  (D1905), so the anchor begins a page whole and that page's end record
  (D1904's token) names it at depth 0. `fl-run` (`nome.footflow`) finds that
  record (`pl-base-anchor`, `nome.pull`) and from that page on numbers its
  pages as the document's: the anchor's page is the document's pages
  committed before less the replay (`cells[2] - cells[27]`), so the window's
  page p is the document's p + `pl-offset`, the offset the margin pass
  already numbered `counter(page)` by. Before it (the predecessor's pages,
  which no window commits) the window's own numbering stands, as it always
  did. `fl-run`'s new `pbase` arena carries this in: the anchored box, the
  anchor's document page, the document's progression; every other flow
  passes it empty and runs as before.
* **The progression is the document's.** A carried predecessor's spread
  break, as the first child of the spine in the window document, reaches the
  window's root (css-break-3 3.1.1) and suppresses one or two leading pages
  there (css-page-3 3.3, `rd-lead-blanks`) that the document does not have,
  so the window's own progression has other leading slots. The cursor keeps
  the progression of the window laid out from the document's start (cell
  73), and the window's pages from the anchor select by it.
* **What reads the number.** In `fl-run` from the anchor's page: the page's
  name with its `:nth()` conditions (`fl-src-nth`), its geometry
  (`fg-vcell`), its frame (`fg-vframe`, which the margin pass and emission
  read), its inset side, its footnote area's context, and the blank page
  decision (`rd-table-blank-before`) and the blank page's own name, geometry
  and frame. After layout the committed pages are read by side in the
  margin pass (`mg-context`), the page backgrounds, sheeting and marks,
  the bands' and line windows' insets and emission (`ep-page-geo`); each
  takes `pl-prog`: the document's direction with its leading slots shifted
  by the parity of `pl-offset` (`rd-page-right` adds the slots to the page),
  so the window's page p has the side of the document's page p +
  `pl-offset`. The held pages' margin pass (D1902) numbers every page as the
  document does and takes the document's progression itself (`pl-doc-prog`).
* **`:first`** is the document's first page only; a resumed window's
  committed pages are past its predecessor's, so none of them is page 0 in
  the window or the document.
* **Blank pages at a cut.** A page end record before a blank page named the
  blank page, so the unit after it was no edge (`pl-unit-pages` takes a
  depth-0 record as an edge only on the page its unit starts) and a window
  ended inside a unit or grew. The record now names the page after the
  blank, where the unit starts: the unit is an edge, the blank is committed
  by the window before it (which laid out the unit to find the edge), and
  the next window anchors at the unit with `page` (the whole render's break
  was forced) and makes no blank of its own. A blank page inside a window's
  pages is made by the document's parity like any other.
* **Declines.** A window whose flow does not find its anchor's page, or
  finds another than the one it commits from (`pl-base-missed`, 15), and a
  resumed window on pages with insets by side (`nome-inset-inside`/`-outside`,
  D1412: the rounds' bands take a page's inset side before the window knows
  its offset; `pl-insets-refused`, 14) decline. Under the internal
  `EwLoopRender` a decline the oracle forces is an error. Neither happened
  on any input.
* **Page widths.** A window whose named pages differ in content width still
  declines as before (`pj-text-final-ok`'s 52, varying page geometry), so
  the fixtures keep one width and vary heights, side margins and margin
  boxes.

### 26.3 The page groups the skeleton opens (D1919)

A group a unit or a box in one starts (an element with a `page` and a forced
`break-before`) opens on the window that lays the unit out from its start,
which every window that holds it does (a window anchors at a unit's start),
so its first page has the document's number. A group the skeleton starts --
the spine or a box above it -- opens on the window's first pages, before
the anchor, by the window's numbering, and only by chance where the document
opened it: a carried predecessor's `break-before: right` reaches the spine
and puts a blank page before the spine in the window that the document does
not have, so the spine's group opens a page late and every `:nth(... of
name)` after the anchor counts one off (FOUND: blockdoc's `groups` with that
carry removed, below). Each window leaves the group starts of the path from
the root box to the spine in the document's numbering (`pl-groups-out`,
`nome.pull`; up to `pl-groups-levels`, 8; deeper declines), the cursor keeps
those that opened by its last committed page (cells 84-92, moved to 75-83 by
the commit as the token is), and the next window sets them where its
anchored unit starts (`pl-groups-anchor`); a group not yet open in the
document opens again there. `pl-head` is 93.

### 26.4 The census

Reason 512 (`er-page`), documents with it in their units / skeleton /
document mask and units with it, main a39ba44fa (D1920, D1921) against this
slice ([before](data/d1918/census-before.txt), [after](data/d1918/census-after.txt)):

| group | before | after |
|---|---|---|
| tracked | 10/2/5, 16 units | 0/2/0, 0 units |
| ledgers | 0/4/0 | 0/4/0 (the skeleton's, carried since EW5) |
| books | 2/0/0, 120 units | 0/0/0 |

Fifteen documents' masks change. Ten are now admitted on every reason but
their length (EW5 tracked 866 -> 876 documents, 4,501 -> 4,546 units):
chromediff page-left-right, report-cover-page, repro/named-page,
named-page-margins, named-page-grid-width, result-rows-margins, driver
blank-pages and page-groups, WPT css-page layers-001/-003. All of them are
far under two windows, so the oracle's own fixtures carry the proof. The
other five keep another reason: doc.html and root-break (the document's
`:left`/`:right` gone, their units' other reasons kept), footnote-report
(footnotes, 16) and the two realistic books (units 532 -> 20: footnotes and
16/4 kept), so the books' admission (7 of 9, D1920) does not move.

### 26.5 The oracle, laws and mutants

Four new block documents (`kin/scripts/blockdoc.py`, in `bb eagerwin
--loop`'s block list) cut on every run, each one Go and Rust windowed at 1
and 2 pages and equal to the whole render byte for byte (cuts summed
for 1-page / 2-page windows):

* `named` (71 / 40): `chap`, `app` and `auto` runs of units, named pages
  with other margins and margin boxes, an inner box with its own page every
  17th unit.
* `sides` (75 / 63): `break-before` `right`, `left`, `recto` and `verso`
  in units, mirrored `:left`/`:right` margins and margin boxes, `:blank`
  and `:first`.
* `nth` (31 / 25): `:nth(2n+1)`, `:nth(7)`, `:nth(3n of chap)` and
  `chap:nth(1)` with chapters a `page` and a forced break each.
* `groups` (77 / 63): a cover, then the spine with a `page` and a forced
  break (a group the skeleton opens), units with `break-before: right`
  each followed by one after a forced page, `main:nth(1)`, `:nth(2n of
  main)` and `:nth(4n+1 of main)`.

`bb eagerwin --loop` (GitHub run 52438730995, the final tree rebased on
main 347bc397b, D1922's new tracked inputs included): tracked 1,559 inputs,
908 admitted, 224 windowed and equal, books 7/7, small 100/100, block 24/24
(cuts 1,009 / 740), routed equal everywhere, on Go and Rust; `--slice` 908 /
200 / 4 / 9 one window = Render; `--flows` tracked 1,529 equal and the 30
listed, small 200, ledgers 4, books 9 ([loop](data/d1918/eagerwin-loop.txt),
[slice](data/d1918/eagerwin-slice.txt), [flows](data/d1918/eagerwin-flows.txt)).
The census pair above is main a39ba44fa against this slice on it (876 then
admitted of 1,527 tracked).

Laws (`kin/ewlooptest.kin`): a window's committed pages take the
document's sides (`pl-prog` against `rd-page-right` on the document's page,
144 combinations of direction, leading slots and offset); the page base is
the anchor's document page; the base is set where the anchored unit begins
whole; the skeleton's groups cross the cut (`pl-groups-out` into
`pl-groups-anchor`, a group the window opened past its pages not carried); a
base that does not hold declines (`pl-base-check`'s 14 and 15). The census
laws (`kin/eagerwintest.kin`) now hold `eb-page` and `ed-page-sides` to no
reason.

Mutants, each committed first, emitted, and run through the real gates
(`bb eagerwin --loop block/<doc>`, Go and Rust; `kin/scripts/unit go`):

| mutant | change | result |
|---|---|---|
| M1 side parity flipped at a cut | `pl-prog`'s k is 1 - k | RED: block/sides, both arms, 1- and 2-page; unit: the sides law |
| M2 blank page dropped or added at a cut | a resumed window's blank decision takes the window's own progression | RED: block/sides, both arms |
| M3 page-group start not carried | `pl-groups-anchor` sets nothing | RED: block/groups, both arms; unit: the groups law |
| M4 `:first` on a window's first page | the anchor's page is document page 0 | RED: block/named, both arms |
| M5 no page base | `vbase` 0 (the window's own numbering) | RED: block/sides, both arms |

M3 SURVIVED the first `groups` (a `right` break on a long unit, no forced
page after it): no window there opened the spine's group at another page
than the document. The fixture now makes the `right` unit short and
follows it with a unit after a forced page, an edge a window anchors at
with the `right` unit as its predecessor, and M3 is red.

### 26.6 What is left

* Page widths that vary between named pages, `:left`/`:right` or `:nth()`
  pages still decline in the window (52) and take the whole path.
* Page insets by side (D1412) decline in a resumed window.
* Held pages (D1902) refuse where page frames vary between windows (named
  pages switching), and the render takes the count pass.

The inventory ([summary](data/d1918/inventory-summary.json), GitHub run
52438730995 against main 347bc397b) has 1,866 inputs and none changed; the
four hosts agree on every PDF (the earlier bases, 1,834 inputs, the same).

  float shapes stay refused. So does the border-box table cell on the
  frame model (D1917, open).

## 27. Footnotes across a cut (D1924, D1925)

EW7 (e). Before this, `float: footnote` in a unit shared the page floats'
reason 16 and kept the document whole. The two realistic books carried it
(beside `target-counter()` and their chapter pages), as did four tracked
inputs.

### 27.1 The footnote queue in the token (D1924)

A footnote's state at a page break is the area's queue: the called notes
not yet placed whole. A note is deferred because the area is full or a
policy moved it, or split with the rest of its body to come. `fl-run`
(`nome.footflow`) places notes in document order, so the queue is a count
(`pending`) and where its first note resumes. `pl-token-notes`
(`nome.pull`) pushes both into each page's token record, after the floats:
the count, then a digest of count, split or whole, the first note's body
token cell and consumed size. An empty queue has digest 0.

The cut follows D1908's float rule. A page that a unit starts whole with a
note waiting is no edge (`pl-unit-pages`: the record's depth becomes
`pl-tok-floated`), so a cut there is a cut inside and is replayed from an
edge where the queue is empty. The next window must reach the carried
queue with the rest of the token. `pl-tok-matches` compares the two cells
(cursor cells 93/94, the next window's 95/96, above D1918's 73-92; `pl-head` 107), and a mismatch is
`pl-token-mismatch`, a fault for the oracle. Nothing else of the area
crosses a cut: the window that replays the page lays out the area itself.

A window lays its own rounds out with its notes (`pj-window-ok` passes a
footnote's -5, and a note body's inline flow root is no atomic inline for
-9). Its carried predecessor is in its document, and so are its notes,
which the whole render placed on earlier pages: `pj-notes-from`
(`nome.projloop`) drops every note record whose body is before the live
unit. Under the queue rule no note of the predecessor is still waiting at
the anchor.

An inline or compact note (`footnote-display: inline`, or `compact`) is
laid out in the area's one shared paragraph. Its glyph pairs come after
every body pair in one render's map, which a window does not reproduce
(the fixture drew 52 equal pages with a different ToUnicode). Such a note
still answers -5 and the document is laid out whole. `footnote-display:
block` and the `line` and `block` policies are windowed.

### 27.2 The footnote counter across a cut (D1925)

Without a page reset, a note's number is its document value, the same in
every window. css-gcpm-3 2.5.2's `@page { counter-reset: footnote }`
makes the number depend on pages. The whole render resolves it in
`xp-footnote-values` (`nome.pageref`) from the calls and the page
contexts' resets, and the calls become page-reference placeholders.

A window cannot see the pages before its anchor, so the window before it
carries the counter's state there in the cursor (cells 97-101, the next
window's 102-106): whether a note was counted yet, the running value, the
previous note's document value, and a reset waiting between the last call
and the anchor. `xp-footnote-carry` computes it at the next window's
anchor page from the same scan. `xp-footnote-values-from` starts from it
and skips the records on pages before the anchor. Round 0 reads no carry:
its pages are not laid out yet. `pj-window-ok` admits the placeholders
when every one is a footnote call's (`pj-plan-notes`).

### 27.3 The held pages

The held pages (D1902) take footnotes. The area is part of each page's
lowered body, and its tape marker is in the page context the held windows
check against the first. `block/footnotes-full` reads `counter(pages)` and
is held at every window and equal to the whole. The count pass is not
needed for footnotes.

### 27.4 The census

[Census](data/d1924/census.txt), against [D1920's](data/d1920/census.txt):

* Reason 16 in units falls from 4 tracked inputs (14 units) to 1 (2) and
  from 2 books to 0. The new reason 16384 (`er-footnote`) is in no
  skeleton.
* EW5 admits 868 tracked inputs (was 866: the acceptance and chromediff
  report-footnotes inputs, each under two windows). Small documents stay
  at 200 and books at 7.
* The two realistic books stay refused at 516: `target-counter()` (4,
  EW8) and `article { page: chapter }` (512, EW7 (b)). Their footnotes are
  no longer a reason.

### 27.5 The oracle, laws, mutants

New block documents (`kin/scripts/blockdoc.py`), in `bb eagerwin
--loop`'s list:

* `footnotes`: one to three notes in every third unit.
* `footnotes-full`: every 31 units, three with two to four long notes, so
  the area fills and notes defer and split over several pages, and
  `counter(pages)` in a margin box.
* `footnotes-reset`: `@page { counter-reset: footnote }`.
* `footnotes-first`: `@page :first { counter-reset: footnote 10 }`, a reset
  read by every later window.
* `footnotes-policy`: `footnote-display: block` and the `line` and `block`
  policies.
* `footnotes-pages`: EW7 (b) and (e) at the same cuts (D1918's carries and
  these). Runs of units on a named page that resets the footnote counter,
  spread breaks whose blank pages fall before and after cuts, `:left`,
  `:right`, `:blank` and `:first` rules of differing heights. FOUND on the
  rebase over D1918: a window with no note of its own, whose carried
  predecessor's calls are page references (the named page's reset), took
  its final text pass's -4 as layout feedback and declined (`pl-measure` 4).
  Such a window lays out its own rounds as one with notes does
  (`pj-run`'s final check, `pj-plan-notes`). It now cuts 89 and 72 times
  and is the whole render.

Each cuts 14 to 43 times and is the whole render byte for byte at 1- and
2-page windows, Go and Rust (`--loop block/foot`, locally).

Laws in `kin/ewlooptest.kin`:

* The queue is a count and where its first note resumes: an empty queue
  has no digest whatever the cells, and another count, split or whole,
  resume cell or consumed size each give another digest.
* A cut's advance moves the next window's queue cells and counter cells
  down.
* The footnote counter crosses a cut as one render numbers it: a
  `:first` reset to 10, a reset on page 4, cuts before pages 2 and 5 give
  every later note the whole's number, and with nothing carried the
  predecessor's pages reset it (100, not 14).
* The carried counter with no note yet keeps the reset waiting.
* Round 0 reads no carried counter.

`kin/eagerwintest.kin`: a footnote is carried in a unit and not in the
skeleton.

Mutants, each emitted with the stamp deleted, confirmed in gen/ and run
through the real gate ([outputs](data/d1924/mutants/)):

* m1, the queue lost at a cut (`fl-run` records an empty queue): `bb
  eagerwin --loop` RED, Go and Rust. Every block document's windows are
  not Render's, and `footnotes-full` declines at 1-page windows.
* m2, the footnote counter not carried (cells 82-86 zero, before the cells moved above D1918's): RED on
  `footnotes-first` at both sizes, Go and Rust. Its `:first` reset is read
  by every later window. `footnotes-reset` resets on every page and does
  not see it.
* m3, the consumed size out of the digest: `bb unit` RED ("another
  consumed size another digest").
* m4, a cut taken with a non-empty queue (the no-edge rule off): RED, every
  block document declines with `pl-token-mismatch` (reason 9), Go and
  Rust.

### 27.6 Byte identity

On GitHub, run 52463399508 on the tree rebased over D1918 (c95b70186)
([loop](data/d1924/eagerwin-loop.txt), [slice](data/d1924/eagerwin-slice.txt),
[flows](data/d1924/eagerwin-flows.txt)):

* `--loop`: of 1,559 tracked inputs, 911 are admitted and 226 windowed,
  all equal. Both report-footnotes inputs are admitted
  and are one window. Small documents 200 (100 windowed), ledgers 4
  (1,299 cuts), books 7 of 9 windowed (1,713/1,568 cuts). Block documents:
  30, 1,282/928 cuts. All equal, Go and Rust, and every input at threshold 0
  is the whole render.
* `--slice`: one window is Render on tracked 911, small 200, ledgers 4,
  books 9.
* `--flows`: tracked 1,549 of 1,559 equal plus the 10 known, small
  200/200, ledgers 4/4, books 9/9.

The inventory ([summary](data/d1924/inventory-summary.json), the same run,
against main c95b70186, expected identical) has 1,866 inputs, all
byte-identical, and the four hosts agree.

### 27.7 What is left

* Inline and compact notes across a cut. A window would need the area's
  shared paragraph laid out as the whole render lays it out, and its glyph
  pairs placed after every body pair of the document.
* Footnotes in the skeleton (`er-footnote` there).
* The realistic books are still refused for `target-counter()` (EW8) and
  their chapter pages (EW7 (b)).

## 28. Page references across a cut (D1932, D1933)

EW8's pass form. Before this, a unit whose content named
`target-counter()`, `target-counters()`, `target-text()` or
`counter(pages)` (`eb-forward`, reason 4) kept the document whole: four
tracked inputs (report-toc, report-toc-leaders, driver/render/report.html,
root-break.html; 14 units) and both realistic books (122 units). The
books' chapter pages (`@page chapter`, half of the old "516") were already
lifted by D1918; reason 4 was all that still refused them.

### 28.1 A count pass is a round (D1932)

SPEC 2.2.1 has the whole render write round n's references from round
n-1's pages, round 0 reading every target on the first page and one page
in all. The window loop makes each count pass a round. `fwd`
(`nome.pageref`'s `xp-fwd-*`, the hosts' `genWindow.fwd`) is a table over
the resident document's nodes: T in, the document page the last pass gave
each element (-1 none), T out, what this pass records, and read marks.
`fids` is the resident document's id index (`xr-index`), so a URL
resolves to the element the whole render resolves it to, whatever window
holds it.

* Planning (`xp-plan-item`): with the table on, a `#id` resolves through
  `fids`. A page or total becomes kind 5 or 6, read from T in (and marked
  read); a `target-text()` whose target the window holds stays kind 2 or
  3 (it is the DOM's text, the same in every window), and one whose target
  it does not hold is kind 7.
* Writing (`xp-write`): kind 5 is T in's page plus one, styled; kind 6 is
  the total the last pass gave. Neither moves with the window's own
  rounds, so a window's layout loop treats them as settled
  (`pj-plan-notes` with `fon`).
* Recording (`xp-fwd-record`, called where the window's settled pages are
  known): each kept node whose page (`xp-page-index`, the reading the
  whole render's references take) is a page the window commits,
  [`pl-skip`, `pl-stop`), at its document page. A page is committed by
  one window, so a node is recorded once. The last window of a pass also
  keeps the pass's page total.
* Settling (`xp-fwd-settle`, `pj-fwd-next`, `pl-fwd-next`): after a count
  pass, the pass settled when T out equals T in at every read entry and
  its total is the one it read (where one was). Then the next pass reads
  what this one read, lays out the same pages, and is the write pass. If
  not, T out becomes T in and the count pass runs again, the rounds limit
  (`lk-rounds`) its bound. The write pass checks the same at its end.

The first count pass reads the empty table, which is round 0's reading:
page 1 for every target, total 1. The passes then follow the whole
render's rounds, except that the whole render's rounds can stop early
where a round's text was unchanged; both stop at the same fixed point
since each pass's references are a function of the pass before it.

New reasons (cursor cell 8): 16 `pl-fwd-unsettled` (no settled pass
within the rounds limit: decline), 17 `pl-fwd-outside` (a window would
write a target's text it does not hold: decline), 18 `pl-fwd-paged` (a
page context resets or increments the `page` counter while a window
reads a target's page: `counter(page)` is then a fold over earlier pages,
`ct-page-value`, which the table's document page does not carry:
decline), 19 `pl-fwd-mismatch` (the write pass did not reproduce the
table it read: nome's bug, an error, never bytes). No cursor cells were
added and nothing to the token record (`pl-head` is D1934's 144).

The held pages (D1902) are not tried for a document with page
references: their single write pass cannot be a round. The hosts
(`unitsWindows`, Go and Rust) open the table where the census saw
`eb-forward`, clear T out at each pass, give each window its kept nodes
(`xp-fwd-window`), and run the count pass again while `pj-fwd-next` says
so. A count pass run again merges its own body glyph pairs from none
(D1898, D1920). `unitsPlain`'s probe window reads a copy of the settled
table.

`counter(pages)` in body content is the document counter of that name
(nome gives it 0 in the whole render; no page moves it), so it is
window-independent and needs nothing: a 100-page probe with `p::after {
content: counter(pages) }` is byte-identical windowed (17 windows).
`ew-unit-forward` clears reason 4 from units; one in the skeleton, which
every window lays out, stays.

### 28.2 A replayed paragraph's glyph table (D1933)

`bb eagerwin --loop realistic/24` first failed with the windowed file
not the whole: the pages drew the same, but the whole render's ToUnicode
mapped face 2's glyph `0` to `00` and named the digits 3, 5, 6 and 8
twice, so `(p. 108)` extracted as `(p. 1008)`. The bug was the whole
render's. D1470's text cache kept, for a record its pass had cut, the runs
no earlier paragraph named then, and a replay copied that cut. A page
reference before it whose digits changed a round later (a glyph gained or
lost) left the replayed table naming a glyph twice or not at all. Every
window cuts afresh, which is why the windows disagreed.

`tc-uni-replay` now copies the record's whole table and cuts it against
the pass's table as it is (`tp-uni-settle`), as it already did for
`tp-refit`'s records; `tp-uni-cut-order` and the record's cut length
(`tc-uni-cut`, cell 25, now unused) are gone. A whole render of
realistic/24 and of a 48-chapter bench book took the same CPU with and
without it (2.56-2.70 s and 2.25-2.39 s user, three interleaved runs
each); the bench book's bytes are unchanged. Law:
`test-a-replay-cuts-its-glyph-table-against-the-pass-s-own`
(`kin/textcachetest.kin`).

Cutting afresh then showed a window's map naming a glyph the whole
render's body never drew: `bb eagerwin --loop block/footnotes-reset` (a
page context's `counter-reset: footnote`) on GitHub, windowed not the
whole, its ToUnicode naming `0` twice. A window lays out its carried
predecessor's notes but drops their records (`pj-notes-from`, D1924), and
`xp-footnote-values-from` gave a note not among the records nought, so the
predecessor's calls and markers read `0`. Under the old cut the pairs were
hidden where an earlier pass had named `0`; under the new one they reached
the window's body map. A dropped note now shows the carried running value,
the last number called before the anchor, which the whole render draws
there, so the window's map names only glyphs the whole render's
predecessor draws, where it draws them. Law:
`test-a-dropped-predecessor-note-shows-the-last-number-before-the-cut`
(`kin/ewlooptest.kin`). A whole render carries nothing and is unchanged.

### 28.3 Census

`bb eagerwin` ([before](data/d1932/census-before.txt) on main 9836f400d,
[after](data/d1932/census-after.txt)):

* Reason 4 in units: tracked 4 -> 0 documents (14 -> 0 units), books
  2 -> 0 (122 -> 0 units); in the skeleton 0 before and after.
* EW5 admits tracked 960 -> 963 (5,208 -> 5,231 units) and books 7 -> 9
  (388 -> 512 units; above two windows 4 -> 6). The fourth tracked input
  has another reason.

### 28.4 The oracle

Two block documents in `bb eagerwin --loop` (`kin/scripts/blockdoc.py`):
`target-toc` (a table of contents with leaders and `target-counter()`,
references forward and back in four styles, `target-counters()`,
`target-counter(..., pages)`, a margin `counter(pages)`) and
`target-text` (`target-text()` of a target in its own unit, `content(before)`
and a page reference beside it). `ewslice.go`'s FAIL on a decline now
covers the books too, so a realistic book that declines is a failure.

Locally, Go and Rust: `report` 34 inputs, 20 admitted, 8 windowed, all
equal (report-toc 3 windows, report-toc-leaders 4); `block/target-`
target-toc 26/25 windows (1-/2-page), target-text 17/17, equal;
`realistic` both books windowed, realistic/24 90/98 windows, realistic/96
413/406, equal, and at threshold 0 the production route equals the whole.
[Loop](data/d1932/loop-realistic.txt).

### 28.5 Mutants

Each through `bb eagerwin --loop` and `bb unit` ([logs](data/d1932/mutants/)):

* m1, settling ignores the read marks (a moved page a window read counts
  as settled): RED, target-text windowed not the whole, target-toc's
  write pass a mismatch (declined), Go and Rust; `bb unit` RED.
* m2, a window records pages it does not commit (the predecessor's and the
  speculative ones): `bb unit` RED; the loop SURVIVES (the first record
  stands, the predecessor's pages were recorded by the window before, and a
  speculative page lays out as its next window does in every fixture).
* m3, the total not carried (`target-counter(..., pages)` always 1): RED,
  target-toc, Go and Rust.
* m4, a replay not cut (D1933 undone the other way, every run kept): RED,
  `bb unit`, and 6 of the 8 windowed report inputs not the whole.
* m5, a dropped note shows nought again: `bb unit` RED.

A first m1 (settle answering 1 always) left a variable unused, which Go
refuses to build; it is not counted.

### 28.6 Byte identity

On GitHub, run 52513148053 on the tree rebased over D1934 (e3fdff028),
`bb eagerwin --loop` split by group (the whole gate no longer finishes in
the 90-minute job limit: run 52492417201's was cancelled after 90 minutes
in the Rust arm's books):

* `--loop:test` matched every input, and its job was cancelled at 90
  minutes too, with the Go arm finished and the Rust arm at realistic/24,
  no FAIL in its output ([loop](data/d1932/eagerwin-loop.txt)). Go: tracked
  1,608 inputs, 963 admitted, 277 windowed, all equal. Small documents 200
  (100 windowed), ledgers 4, books 9 of 9 windowed (2,214/2,070 cuts),
  blocks 35 of 36 windowed (pfloat-defer-refused declines as built), all
  equal, and every input at threshold 0 is the whole render. Rust: every
  tracked, small, ledger and bench-book input equal.
* `--loop:realistic` (both books, 90/98 and 413/406 windows) and
  `--loop:block` (35/35 windowed) PASS in both arms
  ([realistic](data/d1932/eagerwin-loop-realistic.txt),
  [block](data/d1932/eagerwin-loop-block.txt)); `--loop:small`, `:ledger`,
  `:book` PASS.
* `--slice`: one window is Render on tracked 963, small 200, ledgers 4,
  books 9. `--flows`: tracked 1,598 of 1,608 equal plus the 10 known, small,
  ledgers and books all equal.
* engine, unit, identity, limits, bglazy, namedpage, footnote and xref PASS.

The inventory ([summary](data/d1932/inventory-summary.json), the same run,
against e3fdff028) has 1,915 inputs, 1,912 byte-identical, and the four
hosts agree. The three changed are line clamps (WPT css-overflow
line-clamp-auto-015, -045, line-clamp-with-floats-006): the same pages
drawn and the same text extracted, only the order of their ToUnicode
entries differs. Their clamps break paragraphs again, and a replay now
cuts against the pass's table as it is (D1933).

### 28.7 What is left

* A page reference in the skeleton (`er-forward` there).
* `target-text()` of a target in another window (17 declines).
* A page context that numbers pages while a window reads a target's page
  (18 declines).
* Java and C# have no EW5 loop.
* `bb eagerwin --loop` takes longer than GitHub's 90-minute job: the
  realistic books now window, and their count passes run again. Splitting
  it by group (`eagerwin:--loop:block` and so on) works, but `test` as a
  filter matched every input.

## 29. Page floats across a cut (D1934, D1935)

EW7 (d). A page float (css-page-floats-3: `float: top`, `bottom`,
`snap-block` with `float-reference: page` or `column`) in a unit was reason
16 and kept the document whole. Only one tracked input had it in a unit
(`test/driver/render/doc.html`, whose `float: Right` the census reads as no
in-flow keyword: the host's `ewBits` compares the specified value's case),
and it is refused for its positioned boxes (256) besides.

### 29.1 The whole render first (D1935)

The new block documents (§29.4) found the whole render broken before any
window was cut. Two bugs, both reachable through `Engine.Render` on any
document whose page floats meet a page break:

* **A stack overflow.** A unit whose first child no longer fits beside the
  page floats it anchored is deferred (`bl-defer`'s `occupied`, the page
  its floats occupy), but `broke`, left from that child's own layout, then
  stopped the walk past every child, a stop no retreat equals. The second
  pass, capped before its first child (which a capped walk still takes),
  deferred it again for ever: a stack overflow in every host, a fatal error
  no `recover` catches in Go. Eleven units and four small floats were
  enough (blockdoc pfloat with 15 units). A deferred child now clears
  `broke`: the walk stops before it and the box moves whole, as its parent's
  break.
* **Floats left on a page before their anchors.** `bl-layout-frame` plans
  the floats whose anchors its probe places, and the probe takes no room for
  them. The flow beside the reservations can stop earlier, or (the first
  bug's case) move the anchor's box whole to the next page; the floats stayed
  placed where the probe found their anchors. css-page-floats-3 8 searches
  forward only. pfloat drew pages of floats alone, their text on the pages
  after. Now, of the floats planned for an anchor the flow did not reach
  (`bl-pf-before`: the flow is not complete and the anchor's parent row
  there stopped at or before it, or is not in the flow at all), the latest
  in document order loses its anchor and the frame is planned again
  (`bl-pf-absent`), a round a float at most; floats are placed in document
  order (8), so the latest gives way first (taking every unreached anchor at
  once also dropped floats the replanned flow did reach: FOUND, pfloat-defer
  rendered the bytes of pfloat, its `float-defer` lost). A float whose anchor went and which the flow then
  places after all waits for the next page's top or foot (`bl-pf-late`), as
  one this page had no room for, and the flow is laid out once more without
  its anchor row (its text was drawn at the anchor, FOUND on the first cut
  of the fix). An engine row holds it: a 40 px float anchored in an
  unbreakable 80 px box after 20 px of flow on 100 px pages lands at page
  two's top, the box whole on page one. Two of D1330's rows had the anchor
  after a 30 px block and an 80 px bottom float: the float stayed on page
  one, its anchor on page two (the unbreakable block's page one was the
  float alone). They now anchor first, with the same answers, and the old
  fixtures are D1935 rows: the block on page one, the float at page two's
  foot.

No tracked input changes: the three that hold page floats render the same
bytes (the inventory, §29.7).

### 29.2 The page-float queue in the token (D1934)

What a page float carries across a page end is its token: a marker the
round writes (`rd-tokens-in`) and `bl-pf-plan` reads on the next page.
Deferred for want of room (`fr-pf-deferred-start`/`-end`) or held back by
an authored `float-defer` (`fr-pf-wait`, its count down a page at a time),
it is placed first on the next page and takes room from that page's flow.
`pl-token-pfloats` (`nome.pull`) pushes its count and digest into each
page's token record, after the float state and before the footnote queue:
each waiting float's unit counted from the token's, its pre-order place in
the unit and its marker. A float placed in a unit the page has not begun
(after the token's unit, or the token's own where the page begins it whole)
counts too: that is the state §29.1's second bug left, and a window
anchored at that unit would place it on the unit's own page. A waiting
float outside the spine's units makes the count -1.

The cut follows D1908's rule and D1924's. A page that a unit starts whole
with a float waiting is no edge (`pl-tok-floated`), so the cut is taken
inside and replayed from an edge where none waits. The next window must
reach the carried queue: `pl-tok-matches` compares cursor cells 140/141
(the next window's 142/143, moved down by the commit; `pl-head` 107 -> 144,
above EW8's 107-139). A window with page floats lays out its own rounds
(`pj-window-ok` passes -7, and the final check no longer asks such a window
for one layout).

A block window drops its carried predecessor's page floats
(`pj-pfloats-from`, `nome.projloop`). The whole render placed them before
the anchor's page (the anchor is an edge only where none waits), but the
window lays the predecessor out from a page's top, and one could be
deferred, or held back by its `float-defer`, onto the anchor's page. Each
is marked `pf-style-dropped` (9, a reference no pass of `bl-pf-plan` asks
for) and laid out as if absent (`bl-pf-anchor-action` 2).

`pl-link-split` counts the waiting page floats with the live floats, and
`pj-link-boxes` marks a page float's subtree as a float's: a float
deferred past a cut is written after the boxes that follow it in the tree
on the page before (FOUND by pfloat-links at 2-page windows: unequal
annotation order). pfloat-links therefore cuts less often.

### 29.3 The census

[Census](data/d1934/census.txt), against [main at 9836f400d](data/d1934/census-base.txt)
(1608 tracked documents; D1924's census had 1527): reason 16 in units
tracked 1/0/0 u2 -> 0/0/0 u0 (`test/driver/render/doc.html`, which keeps
reason 256), books 0 -> 0; EW5 admits tracked 960, small 200, books 7, as
before, and every other row is the same. No tracked input authors
`float-defer` in a unit (§29.5's `eb-flow` changed no row).

### 29.4 The oracle, laws, mutants

New block documents (`kin/scripts/blockdoc.py`), in `bb eagerwin
--loop`'s list:

* `pfloat`: figures floated to a page's top or foot, one to three in a
  unit, some tall enough to be deferred, in units after forced breaks.
* `pfloat-defer-refused`: and `float-defer: 1` and `2`; it must decline
  (§29.5; a block document named `-refused` fails the loop if it windows).
* `pfloat-links`: and a link in the first figure of each unit to a unit
  in another window.
* `pfloat-notes`: and footnotes in the same pages (EW7 (d) and (e) at one
  cut).

At one- and two-page windows (`bb eagerwin --loop block/pfloat`, Go and
Rust): pfloat 63 / 48 windows, pfloat-links 28 / 28, pfloat-notes 77 / 46,
every one the whole render byte for byte; pfloat-defer-refused 0 / 0.

Laws in `kin/ewlooptest.kin`: the queue is every float still waiting,
deferred to the top or the foot or held back, the same digest in a window
that holds more units, another edge, another page to wait or another float
another digest; a placed float waits for nothing, unless its unit is not
begun; a waiting box outside the units is -1; the commit moves 142/143 to
140/141. `kin/eagerwintest.kin`: a page float is carried in a unit, the
skeleton's is a reason. `kin/scripts/engine.go`: D1935's row.

Mutants ([data](data/d1934/mutants.txt), each baked into kin or the Go
host and run on a scratch Go harness), all red: the queue lost (count and
digest 0: pfloat and pfloat-notes unequal), the no-edge rule off (reason
9), the predecessor's page floats kept (reason 9), `broke` kept (the stack
overflow), `bl-pf-absent` off (D1935's fixture and pfloat render other
bytes), a page float's subtree not counted for `pl-link-split`
(pfloat-links unequal at one-page windows), and `float-defer` admitted
(reason 9).

### 29.5 `float-defer` stays a reason

An authored `float-defer` (5.1) holds a float back N pages, and N past the
last page is the last. A window's flow ends sooner than the document's, so
the float it holds back is placed on its anchor's page where the whole
places it pages on, and that page can be one the window keeps: the block
document pfloat-defer-refused (figures with `float-defer: 1` and `2`) failed at the
first cut with `pl-token-mismatch` (the whole's page 1 starts at unit 4 with
none waiting; the two-unit window's, inside unit 1 with the held float
placed on page 0 and the rest pushed on). The same two units as their own
document render that way on main too: it is the clamp, not a bug. The
hosts mark a box with an authored `float-defer` other than `none` or 0
`eb-flow` (the window flow lays it out otherwise, a reason anywhere);
`bb eagerwin --loop` requires block/pfloat-defer-refused to decline. Carrying it would need a window to
know its flow is not the document's end.

### 29.6 Footnotes shared in one paragraph (D1924's leftover)

Not done. An inline or compact note is laid out in the area's one shared
paragraph, whose glyph pairs one render's text pass puts after every body
pair of the document (`funi`); a window's map has its own body pairs only,
so the area's pairs would land at other indexes (D1924 saw 52 equal pages
with another ToUnicode). Carrying it needs the write window's merge to
place a window's note-area pairs after the pairs of every later window,
which the merge (`ef-plain-*`) builds per window from the count pass's body
map and does not order by paragraph. `pj-window-ok` still answers -5.

### 29.7 Byte identity

No tracked input changes. The remote inventory (run 52490915032, base
f893ea3e7) rendered 1915 inputs on four hosts: 1915 byte-identical,
`--expect-identical` passed; the final one (run 52503196364, base
44632998e, after the rebase) again 1915/1915. Of the 1915, only the three tracked inputs with
page floats could change, and none does: their floats already stood on
their anchors' pages.

### 29.8 What is left

* Page floats in the skeleton (`er-page-float` there).
* A paragraph with a page float holding a link: no cut while such a float
  waits; the window grows, and past twice a production window declines.
* §29.1's frame plans a float again only after its anchor went; it does not
  try to keep the float on its anchor's page by moving less of the flow.
* Inline and compact footnotes (§29.6).
* `float-defer` (§29.5).

## 30. Target text and the page counter across a cut (D1944, D1945)

EW8's rest after D1932 (§28.7): `target-text()` of a target in another
window (decline 17), a page context that resets or increments `page` while
a window reads a page (decline 18), and a page reference in the skeleton
(reason 4 there).

### 30.1 What refused inputs

The census has no column for the window loop's declines, so they were
counted with a probe: the Go loop with its decline reason printed
(`EwLoopRender`'s `decline`), over the 67 tracked inputs that name
`target-`, `counter(pages)` or `counters(pages` anywhere, and the block
documents `target-toc` and `target-text`. On main (db425ff00):

* declines 16-19: none. The only tracked inputs whose units hold a page
  reference are report-toc and report-toc-leaders (windowed, equal),
  test/driver/render/root-break.html (declined 52, its page geometry
  varies) and test/driver/render/report.html (reason 64 in its skeleton,
  not admitted). Both realistic books window (§28.3); the bench books
  hold none.
* reason 4 in the skeleton: 0 documents in every group (`bb eagerwin`,
  [census](data/d1944/census.txt), byte-identical to D1932's after).

So none of the three refused a real input. What the probe found instead
was a production byte-identity bug beside (b):

* **A window numbered its pages from its ordinal.** The margin pass
  (`mg-pass`) reset a window's page 0 to `pl-offset`, the value only where
  no page context touches `page`. The block document `named` with
  `@page :first { counter-reset: page 7 }`, `@page chap { counter-increment:
  page 2 }` or `@page app { counter-reset: page 100 }` rendered windowed not
  the whole, the bottom-right number 1, 2, 3 where the whole drew 8, 9,
  10, and with `:first` Render at threshold 0 (the production route) too.
  The EW2 byte route had it as well: the 200-page ledger with `@page :first
  { counter-reset: page 10 }` and `@page cover { counter-increment: page 5 }`
  rendered at threshold 0 is not the whole render on main.

### 30.2 The page counter carried in (D1945)

`counter(page)` on page p is a fold over every page before it
(`ct-page-value`), and a window's page contexts are its own pages' only. So
what the pages before a window did comes in as one value: cursor cell 144,
the counter on the document's last page committed before the window (0
before the first), and 145 the same for the next window, which a commit
moves down (`pl-advance`, `pl-unit-advance`; `pl-head` 144 -> 146). A
window's page counters (`mg-page-counter-base`) make its last replayed page,
`pl-skip` less one (the document's page before its first committed one),
reset to that value less its own increment, so the fold reaches the value
there; a window that replays none takes it before its first page unless that
page resets the counter itself. After its layout each window computes its
page counters so and gives the next window the counter on its last
committed page (`mg-page-counter-next`, in `pj-project` where the forward
facts are recorded, which every pass reaches, the count pass included). The
margin pass, the page counter section bookmark labels read (B12's
`mg-page-counter-values`, now written in every window), and the forward
table (30.3) read the same counters. The held pages' last window lays out
every page from the document's first, nothing carried (`hc` cell 144 0);
its page 0 no longer loses its own reset either.

Where no page context resets or increments `page` the value carried is the
page's ordinal and every page's increment is 1, so the counters are the
ones the old reset gave: the bench books (96 chapters, realistic 24) render
the same bytes at threshold 0, in the same CPU time (7.31-7.36 s and
8.30-8.36 s user, three interleaved runs each).

### 30.3 Page references read the counter (D1945)

T in and T out (§28.1) hold the `page` counter's value on the target's page,
not the page's place: the window that commits the page records
`ct-page-value` of its page counters (30.2), and kind 5 writes that value,
1 where none is known (round 0's reading, as before). `xp-fwd-none` marks an
entry none is known for (a counter can be any integer). Where no page
context touches the counter the value is the document page plus one, what
D1932 wrote. A reference's text is a function of the value, so the passes
settle on values: a target moving a page where the counter does not (a
page that resets it) is settled. Decline 18 (`pl-fwd-paged`,
`xp-fwd-paged`) is gone.

### 30.4 Target text carried (D1944)

`target-text()` is carried as a page is: the window that holds the target
records its text, and every window writes the text the pass before gave.
The table's text region (`nome.pageref`, after the kept nodes, carried from
window to window by `xp-fwd-window`): the resident spine and its ancestors,
then one entry per (target, `content(text)` / `before` / `after`) -- the
key, a read mark, T in's and T out's text in a pool. A window planning a
`target-text()` (kind 7, `xp-fwd-text-read`) marks the entry read and
writes T in's text (`xp-write`, nothing where none is known); after its
layout every window records T out for the entries whose target it holds
(`xp-fwd-texts`: `ss-value` of its node, or `mg-pseudo-child`'s
`mg-box-text`, as the whole render's kinds 2 and 3 write them), the first
record standing. `xp-fwd-settle` holds a read entry settled only where T out
has its text and it is T in's, then T out becomes T in. The write pass
checks the same (19 on a mismatch).

Every window takes kind 7, also for a target it holds. FOUND by
block/target-text-far: with the held targets still read locally (kinds 2
and 3), a resumed window missed its token (`pl-token-mismatch`) -- the unit
a window ends with is the next window's carried predecessor, and there a
reference whose target the next window holds read the real text where the
window before had read T in's. A target's text must not depend on which
window holds it. D1932's target-text document (targets in their own units)
still renders windowed = whole.

The one decline left (17, `pl-fwd-outside`) is the text of the spine or an
ancestor of it (`xp-fwd-spans`, the chain `xp-fwd-open` takes from the
host's spine): each window holds its own units of it, so none can give the
whole render's text. block/target-text-spine-refused (`target-text(#main)`
of the spine) must decline. Before D1944 a window holding such a target
read its own units' text, which no input does.

### 30.5 The oracle, laws, mutants

New block documents (`kin/scripts/blockdoc.py`, in `bb eagerwin --loop`):
`target-text-far` (references to headings far before and after:
`content(text)`, `before` (a counter), `after`, `first-letter`; headings
holding a page reference, so a carried text moves as the pages settle;
26/20 windows), `target-text-plain` (the same with no page reference, so the
texts alone decide the passes; 26/20), `target-text-spine-refused` (must
decline) and `target-paged` (30.1's three page contexts, references across
windows, margins in decimal and upper-roman; 45/34). On main the first two
declined 17 and `target-paged` 18; all are windowed = whole now, Go and
Rust, and the three `named` variants of 30.1 too (a local probe).

Laws (`kin/ewlooptest.kin`): test-a-window-takes-the-page-counter-the-window-before-gave,
test-a-window-records-the-page-counter-of-what-it-commits (D1932's row, the
values now), test-a-count-pass-settles-where-its-windows-read (a moved page
with the same counter settles), test-a-target-s-text-is-carried-as-a-page-is.

Mutants, each through `bb eagerwin --loop target-` (Go and Rust) and
`bb unit` ([logs](data/d1944/mutants/)):

* m1, no counter carried in (`mg-page-counter-base` a no-op): RED, every
  `target-` document windowed not the whole (their margins number pages),
  Go and Rust; `bb unit` RED.
* m2, a page reference records the document page plus one (D1932's), not
  the counter: RED, target-paged (windowed and at threshold 0), Go and
  Rust; `bb unit` RED.
* m3, the texts never unsettle a pass: `bb unit` RED; the loop SURVIVED on
  target-text-far, whose page references run the passes the texts need
  anyway; target-text-plain was added for it and is RED (m3b: declined, 0
  windows).
* m4, a held target read locally again: RED, target-text-far and
  -spine-refused (`pl-token-mismatch`), Go and Rust; `bb unit` survives (no
  law lays two windows out).
* m5, no spine decline: RED, target-text-spine-refused windowed (27/21
  windows) and not the whole, Go and Rust; `bb unit` survives.

### 30.6 Byte identity

On GitHub, run 52554204008 (the commit before target-text-plain): engine,
unit, every `eagerwin:--loop` group (tracked 1608 inputs, 963 admitted, 277
windowed, all equal; books, ledgers, small documents and both realistic
books equal; block 39 inputs, 37 windowed, all equal), `--slice`,
`--flows`, identity, limits, bglazy, bg-stream, namedpage, footnote and
xref PASS; with target-text-plain, run 52562135386's block group (40
inputs, 38 windowed, all equal, the two `-refused` declined) PASS
([block](data/d1944/eagerwin-loop-block.txt)). The inventory
([summary](data/d1944/inventory-summary.json), base db425ff00): 1915
inputs, 1915 byte-identical, the four hosts agree. No inventory input above
the threshold has a page context touching `page`.

### 30.7 What is left

* A page reference in the skeleton (reason 4 there): no input in any group
  has one. Every window lays the skeleton out; lifting it needs its
  placeholders planned in every window from the table and recorded once (a
  skeleton element's first box is on the first window's pages), which the
  table could do, but nothing exercises it, so it stays a reason.
* `target-text()` of the spine or above it (30.4).
* A bookmark label's `target-counter()` or `target-text()` resolves in the
  window's own document (`ef-bookmarks`): a label naming a target in
  another window is not carried, and the census does not read
  `bookmark-label` for page references. (D1946, §31: carried.)
* Java and C# have no EW5 loop; their EW2 byte route takes 30.2 through
  kin, but no gate renders a ledger with page counter resets there.

## 31. Bookmark labels across a cut (D1946)

§30.7's third item. `bookmark-label` is a content list (css-content-3 3.2)
that nome evaluates when the file is written (`ef-label`, from
`ef-bookmarks`), against the document the emission has. In a window of
EW5's loop that is the window's document, so a label's
`target-counter(url, page)`, `target-counters()`, `target-counter(url,
pages)` or `target-text()` naming an element in another window resolved
nothing, and its page was the window's (`xp-page-index` over the window's
boxes, the window's page counters, the window's page count). The census
(`ew-value-bits`, D1940) read `content` and the `::before`/`::after`/
`::marker` contents for `eb-forward`, never `bookmark-label`, so such a
document did not open the forward table either.

### 31.1 Wrong bytes on main

Yes, in production. A probe block document (labels on block `<a>`s with
`bookmark-level: 2` naming units about 53 units away, the forms of 31.3)
at 1- and 2-page windows on main fb3c4d7c3: windowed not the whole, every
cross-window label empty where the whole render wrote it (`p. ` for
`p. 12`, `of ` for `of 32`, `[]` for `[19]`, `\u201c\u201d` for the
heading's text). And in production: `python3 kin/scripts/blockdoc.py
target-bm-labels 2400` (250 pages) rendered by `Render` with no setting
(the default `eager-window-pages`, 128) wrote 318 of its 480 outline titles
otherwise than with `eager-window-pages 1000000` (the whole render); the
page content is the same, only `/Title` differs. With this change the two
are byte-identical. EW2's byte route never reached it: its byte screen (`pl-tags`)
refuses `bookmark-` and `target-counter` anywhere in the source.

The other places a forward value can stand, probed the same way (windowed
against whole, Go, 1- and 2-page windows):

* `string-set: ref 'see p. ' target-counter(attr(href), page) ' '
  target-text(attr(href))`: equal. nome's named strings write neither
  function (css-gcpm-3's `string-set` content list has no `target-*()`), in
  the whole render and in a window alike.
* a margin box's `content: target-counter(url(#u290), page)`: equal; nome
  writes no `target-*()` in a page-margin box (the margin's only forward
  fact is `counter(pages)`, held or counted since D1902).
* `::footnote-call`/`::footnote-marker` content with
  `target-counter(url, page)`: the loop declined it (no bytes).
* `target-counter(attr(href), u)` of a document counter in `::after`
  content: equal. Generated content is made once on the resident document
  (`pgen`, D1866), before any window, so its counter targets are the whole
  document's.
* `counter(pages)` in a bookmark label: equal (nought, the document counter
  of that name, as in content, §28.1).

So bookmark labels are the only census miss with wrong bytes.

### 31.2 The labels read the forward table (D1946)

A label is carried as content's page references are (§28.1, §30.3,
§30.4):

* The census reads `bookmark-label` where a sheet could name a forward
  reference (`ewForwardText`; Go `ewBits`, Rust `ew_bits`, the value's
  escapes decoded): `ew-value-bits`' new `prop-bookmark-label` branch is
  content's `ew-forward-text`. A unit's `eb-forward` is no reason
  (`ew-unit-forward`), but the document opens the table and takes the count
  passes, never the held pages; a skeleton's stays reason 4.
* Every window of every pass reads its elements' labels as its page
  references are planned (`xp-fwd-labels`, `nome.pageref`, called from
  `pj-run` beside `pj-plan-spans`): each element with a `bookmark-level` of
  1 or more and an authored label, each `target-*()` item resolved by the
  resident document's ids (`xp-fwd-target`, the URL by `xp-url-run`, now
  shared with `xp-plan-item`); a page marks T in read (`xp-fwd-read`), the
  total marks the total read, a `target-text()` of `content(text)`,
  `before` or `after` adds and reads its text entry (`xp-fwd-text-read`;
  `xp-fwd-which` -- a `first-letter` or `marker` source writes nothing, as
  in the whole render, and its key would be another node's). So the passes
  record the texts the labels will write and settle on everything they
  read, and the write pass's B37 check covers them.
* The write pass's labels (`ef-label`, given the table: `ef-step` ->
  `ef-emit-held` -> `ef-bookmarks-window` -> `ef-bookmarks` take `fwd` and
  `fids`; the whole render passes none) write T in: the `page` counter on
  the target's page (`xp-fwd-page-in`, 1 where none is known, what kind 5
  writes), the total (`xp-fwd-total-in`, kind 6's), and the target's text
  (`xp-fwd-text-in`). `xp-write`'s kinds 5 and 6 now call the same two.
* Two declines, both in the count pass, before any byte: a label's
  `target-text()` of the spine or an ancestor of it (17, `pl-fwd-outside`,
  as content's), and a label's `target-counter()`/`target-counters()` of a
  counter other than `page` or `pages` whose target the window does not
  hold (28, `pl-fwd-label`, new). Unlike content's, a label's counter is
  read from the window's counter tree (`gn-target-text` over the window's
  `gcx`, a slice of the resident's), which has no row for an element the
  window does not keep; one the window holds is the resident's row and is
  written as before.

Hosts: Go and Rust pass their `genWindow.fwd`/`fids` to `EfStep`, Java and
C# empty arenas (no EW5 loop). No cursor cell and no token cell was added
(`pl-head` stays 146).

### 31.3 The oracle, laws, mutants

New block documents in `bb eagerwin --loop` (`kin/scripts/blockdoc.py`):
`target-bm-labels` (labels on 60 block links: `'p. '
target-counter(attr(href), page)` in decimal and lower-roman,
`target-counters(attr(href), page, '.')`, `target-counter(attr(href),
pages)`, `content() ' / ' counter(pages)`, `target-text(attr(href))` and
`target-text(attr(href), content(before))` of headings whose `::before`
is a counter, the targets about 53 units away; 31/22 windows),
`target-bm-mixed` (the same beside page references in content, which move
pages between passes; 32/20), `target-bm-counter-refused` (a label's
`target-counter(attr(href), u)`, must decline: 28) and
`target-bm-spine-refused` (a label's `target-text()` of the spine, must
decline: 17). On main all four render windowed (31/22, 32/20, 31/22,
32/22 windows), none equal to the whole; now the first two are equal, Go and
Rust, and the other two decline.

Laws (`kin/ewlooptest.kin`):
test-a-bookmark-label-reads-the-resident-document-s-target (the document's
first `#x`, which the window does not hold, not the window's own later one;
the text arena given back; no element is -1) and
test-a-bookmark-label-writes-the-pass-before-s-page-and-total (round 0's
one and one, a pass writing the pass before's record, not its own, then the
counter on the target's page and the pass's total).

Mutants ([logs](data/d1946/mutants/)), the first five through `bb eagerwin
--loop target-bm` (Go and Rust), the last two through `bb unit`:

* m1, a label's page not T in's (`ef-label` keeps the window's page
  count): RED, target-bm-labels and -mixed windowed not the whole, and
  Render at threshold 0 not the whole, Go and Rust.
* m2, a label's `target-text()` not read in the passes (`xp-fwd-labels`
  marks a page instead of adding the text entry): RED, -labels and -mixed,
  Go and Rust (no window records the text, so the labels write none).
* m3, the Go census not reading `bookmark-label`: RED in Go, -labels
  windowed not the whole (no table opened) and both `-refused` documents
  windowed; -mixed survives there (its content's references open the
  table), and the Rust arm, unchanged, passes.
* m4, no decline for another counter's target outside the window: RED,
  -counter-refused windowed (31/22) and not the whole, Go and Rust -- the
  decline is what keeps those bytes right.
* m5, no decline for the spine's text: RED, -spine-refused windowed and not
  the whole, Go.
* m6, `xp-fwd-total-in` writing nought before a total is known: `bb unit`
  RED (test-a-bookmark-label-writes-the-pass-before-s-page-and-total).
* m7, `xp-fwd-target` not giving the text arena back: `bb unit` RED
  (test-a-bookmark-label-reads-the-resident-document-s-target).

### 31.4 Census

`bb eagerwin` ([census](data/d1946/census.txt)) is byte-identical before
(main fb3c4d7c3) and after, and to D1944's: no tracked input, small
document, ledger or book has a bookmark label naming a page reference or a
target's text (the five tracked inputs with an authored `bookmark-label`
name `content()`, counters and strings), so none now opens the forward
table, and the skeleton's reason 4 is 0 in every group. Only the new block
documents exercise it.

### 31.5 Byte identity

On GitHub, run 52572338580: engine, unit, every `eagerwin:--loop` group
(tracked 1608 inputs, 963 admitted, 277 windowed, all equal; small 200,
ledgers 4, the bench books and both realistic books windowed and equal;
block 44 inputs, 40 windowed, all equal, the four `-refused` declined),
`--slice`, `--flows`, identity, limits, bglazy, bg-stream and xref PASS. The
inventory ([summary](data/d1946/inventory-summary.json), base fb3c4d7c3):
1915 inputs, 1915 byte-identical, the four hosts agree -- a whole render's
labels take the path they took (`ef-label` with no table), and kinds 5 and
6 write what they wrote. Locally `bb unit`, `bb limits`, `bb api-diff` and
the cheap sweep, and `bb eagerwin --loop target-bm` (Go and Rust,
[block](data/d1946/eagerwin-loop-block.txt) for GitHub's block group).

### 31.6 What is left

* A bookmark label's `target-counter()` of a counter other than `page` and
  `pages` whose target is in another window declines (28): carrying it
  would need the resident counter tree at emission, or the counter's text
  recorded as a target's text is. No input has one.
* A label's page reference to an element inside a footnote body: the whole
  render's label reads the target's page without the footnote anchors
  (`ef-label`'s `xp-page-index` with none), the table holds the reading
  content's references take (with them, `xp-fwd-record`); no block document
  or input has one, and the oracle would show it.
* D1818's generator windows lay their bookmarks out window by window with no
  forward table; a generator's rows naming `bookmark-level` with page
  references are not covered (no gate renders one).
* §30.7's other items stand.

## 32. A generative differential for the windows (D1948)

Every gate before this one renders inputs someone wrote: the tracked
inputs, the small documents, ledgers, books and `blockdoc.py`'s block
documents, each written to exercise a feature EW5-EW9 had just carried. A
cause no fixture combines stays unseen until production meets it. D1948's
`bb eagerwin --fuzz` writes the documents.

### 32.1 Design

`kin/scripts/fuzzdoc.py SEED [--units N] [--only f,g] [--drop f,g]
[--list]` writes one long document from a seed. The seed picks a shape
(block `div`s, `main`, `section`, `p` units, an `ol`, a block table's rows
or a D1818 ledger), a page size, margin and font, and switches each of
about 70 features on by its own probability: page counters and totals,
`:first`, named pages of one width and of differing sizes, `:left`/
`:right`, spread breaks, `:nth()`, page groups, custom and document
counters in margin boxes and in content, `counter-reset: page` in a page
context, named strings, running elements, the footnote area, footnotes
(block, inline, compact, `footnote-policy`), headings with counters and
bookmark levels and states, `bookmark-label` in every form D1946 carries,
links, `target-counter()`/`target-counters()`/`target-text()`, a table of
contents with leaders, floats (and inline-level ones, shapes), page floats
(and in columns), breaks, widows, `box-decoration-break`, long and tall
units, margins, the root's margin, positioned boxes, transforms, multicol,
tables, line clamps, overflow, `display: none`, quotes, `@counter-style`,
`::first-line`, `text-transform`, RTL and vertical text, flex and grid,
forms, SVG, containers, `@media`, structural selectors, hyphens, lists,
line heights, captions, a ledger's row classes (zebra rows, a string set
from a row, a forced break, total rows); and, over the whole style text,
keyword case variations (ASCII case folding, D1940), CSS escapes and HTML
tag/attribute case. Each feature draws from its own stream (splitmix64
over sha256 of seed and feature name), so dropping one leaves every other
as it was -- what the minimizer needs. Most ledgers keep to the features
EW2's byte screen takes, so the byte route is exercised too (283 of 3,000
hunt seeds rendered through it, against 2 before that tuning).

`kin/scripts/eagerwin --fuzz` builds the two arms (Go: `ewslice.go`'s
`fuzzMain`, which also gives the census reasons and the D1917 flows
verdict; Rust: `ewloop.rs`) and runs `kin/scripts/ewfuzz.py`. For every
seed each arm renders the document whole, through EW5's loop at 1- and
2-page windows, and through `Render` at `eager-window-pages` 0 (the
production route: 64-page windows, or EW2's byte route where its screen
takes the bytes). THE RULE: every windowed render is the whole render's
bytes or a decline; the two arms write the same windows; neither errs. A
whole render that errs is counted and listed, not judged. Any other outcome
prints `FAIL`, the seed, whether the two flows differ (D1917's class) and a
fuzzdoc command line, then a minimized repro: delta debugging over the
features the seed switched on, then the unit count halved and cut by
eighths, each probe re-rendered on the arm that failed, within a time
budget (`--budget`, default 1,500 s) so a hunt's job ends inside GitHub's
limit.

The gate is the fixed set, seeds 1-150 (`GATE_SEEDS`): 4 min 11 s locally
for 60 seeds at two jobs with the repros, 453 s for the next 90, on this
loaded machine. `--seeds N --from S`, `--list S,T` and `--shard K/N` are for
hunts; `--jobs`, `--keep DIR`, `--no-minimize` as named. Remotely it is
`eagerwin:--fuzz`, one job (a GitHub runner takes its core count as jobs),
and a hunt is any number of `eagerwin:--fuzz:--seeds:250:--from:S` jobs
(16-27 min each).

`kin/scripts/fuzz-known.txt` lists the fixed set's seeds whose failure is a
recorded cause (reported `known`, not `FAIL`; a listed seed that passes is
printed, to come off the list) and, as `repro` rows, each recorded cause's
minimized document -- the committed fixtures: the fixed run renders every
repro after its seeds and says whether it still fails; neither outcome
fails the gate.

### 32.2 The hunt

Two hunts on GitHub, 6,000 seeds, plus the fixed set on each run.

* Run 52597003548 (main's census plus 32.3's first fix): seeds 1-60 and
  1001-4000. 3,000 hunt seeds, 861 windowed at 1 or 2 pages, 2 through EW2's
  bytes, 159 whole renders failed, 136 failures.
* Run 52602065456 (32.3's fixes 2-4, fuzzdoc's ledger tuning): seeds 1-60
  and 4001-7000. 3,000 seeds, 783 windowed, 283 through EW2's bytes, 164
  whole renders failed, 89 failures, every one minimized.

Every minimized repro was rendered again locally with the PDFs kept and
classified by its first difference (the page count, ActualText spans,
ToUnicode entries, an error, anything else).

### 32.3 Fixed: the census declines

1. **A row group's pages are its windows' own** (seed 80, `--units 87
   --only nth`). The page base (`pl-page-base`) is a block window's only;
   D1818's row windows (kind 1) number their pages from the window, so
   `:nth()`, `:left`, `:right` and `:blank` rules and a row's named page or
   spread break selected the window's page, not the document's. Now
   `ew-rows-spine`: under a row-group spine `ed-page-sides` is the
   document's `er-page`, and a row's `eb-page` keeps its unit's `er-page`
   (`ew-unit-paged` is stripped under a block spine only). Law
   test-a-row-group-s-pages-are-its-windows-own.
2. **A multicol box in a unit** (seeds 1725, 2329, 2799, 2858, 2986; of the
   first hunt's repros 17 minimized to `multicol` alone and 7 more with it): a window wrote its
   glyphs' ToUnicode entries in another order than the whole render, the
   pages' bytes alike. `eb-multicol` anywhere in a unit is now
   `er-intrinsic` (it was a reason on the spine only). Law in
   test-each-reason-fires (a multicol box in a unit).
3. **`:left`/`:right` rules on the document's own flow** (seeds 1574,
   2922, 3728 and 26 minimized repros of the first hunt named `sides`;
   `@page :left { margin-top }`). The whole render lays out a document with
   no declared page and no footnote on flow 0, which paginates pages of
   side-varying heights otherwise than the named-page flow a block window
   takes (D1917's class: every one printed "the two flows differ"). New
   document flag `ed-page-lr` (`ew-page-lr`: an `@page` prelude naming
   `:left` or `:right`; Go and Rust `EwDocFlags`), and the document's
   `er-page` where no node has `eb-page` or `eb-footnote`
   (`ew-tree-any`). The second hunt found no `sides` repro. Laws
   test-side-rules-on-the-document-s-own-flow-are-a-reason,
   test-the-side-and-note-screens.
4. **A footnote call's or marker's page reference** (seed 3701, 30 units:
   `::footnote-call { content: target-counter(attr(data-to), page) }`).
   The census read `content` and the `::before`/`::after`/`::marker`
   contents for `eb-forward`; the forward table carries content's and
   labels', not a note's call or marker, which a window wrote from its own
   pages. The hosts now read a footnote's (`float: footnote`, the one
   element with either pseudo-element) `footnote-call` and
   `footnote-marker` contents (escapes decoded) through
   `ew-note-content-bits`: `eb-flow`. Read on every element, the two
   pseudo-element values cost the 200-page ledger's census 236 s against
   5.6 s (found by the remote `--loop` ledger group running long); on
   footnotes only it is unchanged.

And one whole-render fault, small and found by the first 100 seeds: **a
`target-counter(attr(href), page)` in the `::after` of a link inside a
`display: none` subtree crashed every render of the document**
(`index out of range [-6]`, 90 of the first hunt's 159 whole failures;
seed 60, `--units 4 --only tc-page,hidden`): `xp-plan-item` passed element
-1 to `xp-attr`, which read its attributes. `xp-attr` answers -1 for no
element. After it the fixed set's whole failures went from 2 to 0.

### 32.4 Recorded: the parking lot

Each with its repro in `fuzz-known.txt` (ROADMAP parking lot, "What D1948's
fuzz leaves"). Counts are of the second hunt's 90 failures (89 and seed 48).

* (a) **A window's glyphs for carried footnote numbers** -- 52 of 90. With
  footnotes in units, a window draws a note's number (call or marker) under
  ActualText spans, or names a glyph in ToUnicode, that the whole render
  draws plain or does not name (5255: `7`, `8`, `9` only ever drawn as note
  numbers; 5448: glyph `0` named by the window only). Both arms, at 1- and
  2-page windows and on production's 64-page windows (146, 4169, 4367,
  5500). The plain-glyph check (D1920, `ef-plain-check`) compares windows
  with the writer's merge of the windows, not the whole's map for glyphs
  only the carried numbers draw. One more of the class without footnotes
  (4828: named pages, spread breaks, floats).
* (b) **A page context's `counter-reset: footnote` before the first call**
  (3507: `@page :first { counter-reset: footnote 17 }`): windowed numbers
  restart.
* (c) **A window lays out one page more** (4626 footnotes only, 4884 long
  and tall units, 6208 headings only at 1,306 units: 102 pages against
  103; 55: a trailing empty page at an exact fit).
* (d) **Lines beside a float band** with footnotes and `nth-child` margins
  (48), and (i) a float's place in a window (4581, 4353, 4487, 4855,
  6079 at 10 units, 4898, 5839) -- 9 of 90.
* (e) **The rounds limit** -- 19 of 90: documents with floats (5955, 5790,
  4144, 4164, 6110, 6120, 6324 on the production route; 4443, 4817, 4876,
  5135, 5271, 6599, 6716 in EW5's loop) that the whole render lays out
  reach 8 rounds windowed. On the production route that is an error where
  the whole render succeeds.
* (f) **EW2's byte route and a row's named page** (5837, 6898): a ledger
  whose rows carry a class naming a page of another geometry
  (`.c { page: chap }`, `@page chap { margin-top }`) renders through the
  byte route (the census declines it, 512 since 32.3's first fix, but EW2
  routes before any census) and its pages differ. The screen (`pl-safe`)
  cannot refuse `page:` (the financial ledger's cover names one).
* (g) **A bookmark label's `target-counters()` at 1-page windows** (5304):
  `[6]` whole, `[11]` windowed.
* (h) **A resumed window misses its token** (5756, reason 9): an error from
  `EwLoopRender`.
* (k) **The whole render's stack overflows** (4978 at 56 units, 6945, 4047:
  page floats with `box-decoration-break: clone`, or named pages, rows and
  page floats; `BlLayoutBody` recursing) -- a fatal Go error, so the whole
  process, not a returned error.
* Whole renders that fail without windows (not judged): the rounds limit
  (69 of the first hunt's 159; 1118, `--units 111 --only
  sides,strings,footnotes,breaks,margins`), and once the pages limit
  (1395, `--units 409 --only strings,footnotes,floats`: a whole render
  past 100,000 pages).

### 32.5 Mutants

Through the fixed set on GitHub (seeds 1-200, two jobs), each against the
census fixes above:

* D1946's bug (`ew-value-bits` ignoring a bookmark label's forward text):
  run 52603143310 RED, seed 41 (minimized `--units 37 --only bm-labels`)
  and in seeds 61-200 185 and 192 (`bm-labels` alone).
* D1945's bug (`mg-page-counter-base` resetting a window's page 0 to
  `pl-offset`): run 52603961152 RED, seeds 28, 34, 40 (`page-first,toc`,
  `page-num,page-first,rows`, `page-first,tc-counters`).

### 32.6 Census

`bb eagerwin` ([census](data/d1948/census.txt)) against D1946's: reason
128 (`er-intrinsic`) in units, tracked 0 -> 24 documents (42 units: the
multicol test inputs and the chromediff documents with columns, 32.3's
second fix); the document's reason 512, tracked 0 -> 3
(test/chromediff/page-left-right.html, test/driver/render/doc.html,
test/driver/render/root-break.html: `:left`/`:right` rules on flow 0, the
third); EW5 admits tracked 963 -> 946 documents (5,231 -> 5,136 units).
Small documents, ledgers and books are unchanged (no multicol, no side
rule, every row-group ledger already 512 in its skeleton). The first fix
changes no tracked input (no row-group spine with page selectors), the
fourth none (no footnote call naming a page reference).

### 32.7 Byte identity

On GitHub, run 52619140223: engine, unit, every `eagerwin:--loop` group
(tracked 1608 inputs, 946 admitted, 269 windowed, all equal, every input
routed equal), `--slice`, `--flows`, `eagerwin:--fuzz` (150 seeds, 34
windowed at 1-2 pages, 11 through EW2's bytes, known 3: 48, 89, 146; every
repro still failing as recorded; 358 s at four jobs, a 714 s job),
identity, limits and bglazy PASS. The inventory
([summary](data/d1948/inventory-summary.json), base 215b36dca): 1915
inputs, 1915 byte-identical, the four hosts agree -- the census only
declines, and `xp-attr`'s new answer is for an element the whole render
never had. Locally `bb unit` (1937 laws, Go, Rust, C#), `bb limits`, `bb
eagerwin`, `bb eagerwin --fuzz` (4 min 11 s for 60 seeds), `bb api-diff`
and the cheap sweep.

## 33. The whole render's stack overflow, and two whole-render failures triaged (D1952)

D1948's hunt left (k): the whole render, no windows, overflowing Go's stack
in `BlLayoutBody` -- a fatal error, so the process gone, not a returned
error -- for `fuzzdoc.py 4978 --units 56 --only pfloat,bdb` and seed 4047
(named pages, rows and page floats). It also listed two whole renders that
fail without overflowing (not judged by the gate): the rounds limit (~2% of
seeds, 1118) and a render past the 100,000-page limit (1395).

### 33.1 One cause: a list item's outside marker deferred alone

Both seeds are the same cause (an instrumented copy of the generated Go,
printing each retreat): `bl-layout-body`'s second pass, called with the
same box, room and `upto` 0 for ever, the first pass's `retreat` 0 and its
`stopped` 1. The box is an `li` -- a box of lines (3 in 4978, 2 in 4047)
whose one block-level child is its outside `::marker` (`bf-el` -2). The
item starts at a page's foot with less room than its block-start edge
(4978: 4.8px left, a cloned 3px border and 5px padding; 4047: 0.2px) on a
page its page floats occupy, so D1934's `occupied` makes the marker, its
first child, deferrable, and `bl-defer` defers it: `retreat` is child 0
and `stopped` 0. Then the paragraph's own stop runs -- `bl-lines-take`
takes its first line whatever the room -- and sets `stopped` to line 1. A
child index and a line index: no retreat equals the stop, so the walk ran
again capped at child 0, deferred the marker again, took the line again.
`box-decoration-break: clone` matters to 4978 only for the edge it adds;
the class is any list item reaching a page float's page with its start edge
past the room.

The fix (`bl-marker-kid`): an outside marker of a box of lines is never
deferred alone. It is placed beside the first line box (css-lists-3 3.1,
CSS 2.1 12.5.1) and css-break-3 4.1 has no break between a marker and its
line, so it goes where that line goes and the lines decide the box's stop.
Placed, the item's first line passes the room and its parent moves it whole
(D1298's test; the break before it is class A, css-break-3 4.4) -- the same
pagination as the item without a marker. Both seeds now render whole
(Go, locally; 4047: 1.5 MB; 4978 at 56 units: 50 KB).

Engine row `D1952 page floats: a list item's outside marker is not deferred
apart from its first line` (fixture [marker-min.html](data/d1952/marker-min.html)
in a 400x100px medium with a real face): a 20px top page float, 10px and 60px
blocks, then an item with 20px padding and three 12px lines in the 10px left.
Page one holds the two blocks (red 0,1280,25600,640 and 0,1920,25600,3840)
and none of the item; page two the whole item at its top (2560,0,23040,3584:
the list's 40px inline padding, 20 + 36 = 56px), and the same item with
`list-style: none` the same. On main the row's projection overflows the stack.

### 33.2 The guard: a retreat that repeats its own pass

The second pass is documented as bounded because its `upto` is strictly
earlier than the stop that caused it. D1935's deferred child and this
marker were the same failure of that invariant: a pass capped at `upto`
retreating to `upto` again, which -- `bl-layout-body` being pure in its
inputs -- is the call it is in. `bl-retreat-check` now refuses exactly that
with a kin `panic`, which every SDK returns as a `KindInternal` error
(owner decision 2026-12-03: SDKs return errors, never panic), instead of a
fatal stack overflow no `recover` catches. It costs one comparison a second
pass. Other content-driven recursion is already bounded: the box tree's
depth by `tree-depth` (ceiling 256). Law
`test-a-retreat-that-repeats-its-own-pass-is-refused`. A longer cycle
(capped at a, retreating to b, capped at b, retreating to a) is not
caught; none is known.

### 33.3 Triage: the rounds limit (1118) is an engine bug

`1118 --units 111 --only sides,strings,footnotes,breaks,margins` reduces to
`sides,strings` and then, by hand, to eight `div`s of text under
`@page :left { margin-left: 21mm } @page :right { margin-right: 13mm }`
(content 110mm against 118mm wide) with an `h3` in the seventh
([rounds-1118-min.html](data/d1952/rounds-1118-min.html), 2 pages; no
strings, footnotes or margin boxes needed). It never settles: 16, 64 and
256 rounds all reach the limit. `widows: 1; orphans: 1` settles it, as does
dropping the `h3` or its margins, or either side rule. An instrumented
`pj-run` shows a clean two-state cycle A, B, A, B: the paragraph split
between the right page and the left one, its widows/orphans choice changing
which lines are broken at which width. That is the ambiguity `nome.settle`
was written for (SPEC 2.2: a cycle's winner is its smallest state) -- but
every A round also reports a band cycle from `rd-bands-step-x`
(`frame-cycles` 2), and that branch of `pj-run` (projloop.kin, D1916/D1920's
frame cuts) drops the state history (`cells-drop history 0`) every other
round, so `se-status` never sees the repeat and the tie-break never runs;
the frame cuts it records change nothing. Not legitimate non-convergence --
a sequential paginator lays this out, and settle's own tie-break would --
but a fix in `pj-run`, which another worker holds (left: parking lot).

### 33.4 Triage: 100,000 pages (1395) is an engine bug

`1395 --units 409 --only strings,footnotes,floats` (a table of rows with a
header and footer, footnotes, side floats, A6) needs all three features and
reduces only to 116 rows ([pages-1395-min.html](data/d1952/pages-1395-min.html));
removing any one of its four floats renders it (15-16 pages). 3,000 pages in
0.4 s: the pages are empty. An instrumented `fl-run` (footflow.kin): round 1
places all 20 notes on 15 pages; round 2's flow ends on page 16 (`done` 1)
with note 19 not called on any page, and the loop `(while (or (== done 0)
(< from n)) ...)` makes page after page with no main fragment and
`fl-called-prefix` 0, so no note is placed and `from` never moves -- a loop
with no progress that only the pages limit stops. An engine bug (css-gcpm-3
places a note on its call's page or after; a note with no call on any page
is not placed at all), in `fl-run`, held by the footnotes worker (left:
parking lot): the loop should end when the flow is done and no note left is
called, and why round 2 loses note 19's call is the open half.

### 33.5 Mutants and gates

Mutants, each through GitHub: the marker not exempted (`bl-marker-kid`
answering 0) -- engine RED, run 52633489628, the row's projection now an
internal error (`nome internal: a layout retreat repeats its own pass`)
where main overflowed the stack, and locally both seeds and the fixture
return that error instead of killing the process; the exemption keyed to
boxes without lines -- engine RED, run 52634353387, the same; the guard off
(`bl-retreat-check` never refusing) -- unit RED, run 52633939080, the new
law on Go, Rust and C#.

Run 52633013083: engine, unit, identity, limits, fragmentainer, floats,
pagefloat, every `eagerwin:--loop` group and `eagerwin:--fuzz` (known 48,
89, 146 as before; every remaining repro still failing as recorded) PASS;
the inventory ([summary](data/d1952/inventory-summary.json), base
80b0beb07) 1915 inputs, 1915 byte-identical, the four hosts agree: no
tracked input reaches the marker's deferral or the guard. Locally `bb
limits`, `bb unit` (1938 laws, Go, Rust, C#), `bb pagefloat` (18/18), `bb
api-diff`.
## 34. Footnote numbers' glyphs and the page-context reset across a cut (D1954, D1955)

D1948's fuzz left two footnote causes in the parking lot (§32.4 (a) and (b)):
52 of the second hunt's 90 failures, on production's 64-page windows too.
Both were wrong bytes, not declines. Both are fixed; nothing new is declined.

### 34.1 The windows' body pairs (D1954)

The ToUnicode map and the plain-glyph verdict read the windows' glyph pairs
merged as the writer merges them (`ef-merge-map`): each window's body pairs,
newest first, then the pairs of the windows before not yet seen, so the
merge is the whole render's first-use order. A window's body pairs are those
its text pass's reverse walk gathers before it reaches the frame and the
shell (cursor cell 14). D1818's rows set it when the walk reaches the first
row's box, and D1897's block windows took the same rule with the box before
the first unit by rank (cell 13, `pl-unit-prepare`).

That is the walk's moment only while the walk goes by rank. A document whose
boxes are not in tree order for the walk (an anonymous block numbered after
an atomic inline it wraps, `tp-needs-postorder`) is walked in the boxes'
tree order (`tp-box-postorder`), and there the box before the first unit by
rank can come first. In seed 5255 (`--units 40 --only footnotes,headings`)
a section holding a heading, its text and a note makes the text an anonymous
block, and the box before the first unit is the white space between
`div.main` and the first `section`, a leaf that walk reaches before any
text. Every window resumed after that took cell 14 = 0: it gave the merge
no body pairs. The glyphs only its pages drew -- the note numbers `7`, `8`,
`9`, a heading's `4` -- were named in no ToUnicode entry, and the window,
reading its own pairs, drew them under ActualText where the whole draws
them plain. A window that does not walk in tree order (the first two of
5255's) was right.

The cut is now the walk's step past the first unit's box, whatever the
walk's order: cell 13 below -1 names that box (`-2 - box`), and the walk
(`tp-text-pass-lift`) and the packed round's replay (`tp-pack-text`, which
kept no cut at all) set cell 14 once they have passed it. In the walk by
rank that is the moment it was (the step past the first unit is the step to
the box before it), so a document that walks by rank is unchanged.

The carried predecessor's pairs stay in the window's body, as before. Laid
out again with its notes dropped (`pj-notes-from`), it shows a note number
the whole may never draw -- seed 5448 (`--units 37 --only
footnote-area,footnotes,margins`, `@page { counter-reset: footnote }`): the
last window's only note was its predecessor's, so no round after round 0
ran, and round 0 numbered the dropped note with nothing carried, `0`, a
glyph no page draws and the merge then named. Round 0 now shows the counter
carried in for a note not among the records (`xp-footnote-values-from` at
cell 97, as every later round does), the last number called before the
anchor, which is what the whole draws there when the predecessor has one
note. TRIED AND DROPPED: cutting past the first LIVE unit instead, so that
the predecessor's pairs come only from the window before. The fixed fuzz
set's seeds 30 and 49 and the hunt's 21732 and 21899 (tables, named pages,
long units) then failed -- a Rust slice past the pairs' end, other bytes on
Go -- in run 52634908709 (cancelled), so the window before's speculative
tail is not the whole's either; with the predecessor kept all four are the
whole render.

### 34.2 The check (D1954)

`ef-plain-check` (D1920) compared each window's verdict with the merge's.
A window that lost its pairs read none for its glyphs (-2), and the merge,
naming them nowhere, read -2 too: they agreed. Now a note of a glyph the
merge does not name fails it as well. Every glyph a window lays out is in
its own body pairs or its frame's, which the first window's merge holds,
and the whole's map names every glyph the whole lays out, so the merge must
name every noted glyph. With the cut's
bug restored (mutant m1) seed 5255 and the new block document declines
instead of writing other bytes. Law
test-a-glyph-the-merge-does-not-name-fails-the-check (`kin/ewlooptest.kin`).

### 34.3 The page context's reset in a window with no note (D1955)

D1925 carries the footnote counter's state at the next window's anchor
(cells 102-106: whether a note was counted, the running value, the previous
note's document value, a reset waiting and its value), computed by
`xp-footnote-carry` from the page contexts' resets (`mg-footnote-resets`).
The rounds read those resets only for a window's own notes (and only with
page-reference placeholders to rewrite), so a window with no note carried
no reset: seed 3507's `@page :first { counter-reset: footnote 17 }` on the
first page, whose first window holds no note, gave the next window a counter
waiting with no reset, and its notes counted from 1 where the whole counts
from 18. The carry now reads the window's pages' resets itself where the
rounds did not (the same call, over the final pages).

### 34.4 A carried predecessor's notes take the window before's numbers (D1954)

The hunt of 34.6 found the same bytes as 34.1's on main and on the fix:
seeds 21135, 21610 and 21767 (`--with footnotes`), each with `@page :first {
counter-reset: footnote N }`: ToUnicode's `<0013> <0030>` (`0`) out of
place. A block window lays its carried predecessor out again with its notes
dropped (`pj-notes-from`), and where the calls are page references a dropped
note shows the counter carried in (D1933, 34.1's round 0): right for a
predecessor of one note, but a predecessor of three showed the last number
called before the anchor three times where the whole draws three numbers,
and those calls' glyphs are in the window's body pairs. The window before
lays that unit out as its own and numbers it: at the carry site it now
hands on the numbers of the notes the next window's predecessor holds
(`pl-notes-out`, cells 153-159: a count, at most `pl-notes-max` = 6, then
the numbers in document order; `pl-next-pred-box` names the unit, -2 where
it is the window's own predecessor, whose numbers it hands on again), the
commit moves them down to 146-152, and the window gives each dropped note
its number after every numbering (`pl-notes-apply`, the dropped notes'
elements from `pj-notes-owners`). A count not the dropped notes' (more than
six, or a predecessor of two units) keeps the carried value, D1933's rule.
Cells 146-159 sit below D1956's 160 (`pl-head` 161).

### 34.5 Fixtures and mutants

New block documents (`kin/scripts/blockdoc.py`, in `bb eagerwin --loop`'s
list, a decline a failure):

* `footnotes-glyphs`: sections with a heading before their text and notes,
  white space before the first unit, `footnote-display: block` on every
  second note.
* `footnotes-carried`: `@page { counter-reset: footnote }`, a note in the
  unit before each forced break and none in the last run of units, so the
  last window's only note is its predecessor's.
* `footnotes-first-late`: `@page :first { counter-reset: footnote 17 }`,
  no note in the first 40 units and forced breaks there, so the windows
  before the first note cut and carry with no note of their own.
* `fuzz-21135`: fuzz seed 21135 as the fuzz minimized it (`fuzzdoc.build`,
  202 units, footnote-area, footnotes, breaks). A hand-made document of
  three notes before each forced break and `@page :first { counter-reset:
  footnote 6 }` was the whole render before the fix too, so it was dropped.

Mutants, each emitted with the stamp deleted in a copy of the tree and run
through the fuzz arm on the fixtures and the repros (5255, 5448, 3507, and
the minimized 21135, 21610, 21767). `fuzz-known.txt` lists 5255, 5448, 3507
and 21135 as `fixed` rows (D1956's kind: the fixed run requires them to
pass).

* m1, the block window's cut at the box before the first unit by rank (the
  old rule): `footnotes-glyphs` and seed 5255 decline at 1- and 2-page
  windows (the check of 34.2; without it, the bytes of §32.4 (a)): RED.
* m3, the carry not reading the resets itself: `footnotes-first-late` and
  seed 3507 not the whole render at 1- and 2-page windows: RED.
* m5, the check's new test removed: `bb unit` RED (the new law).
* m7, `pl-notes-apply` off: `fuzz-21135` and the three hunt repros not the
  whole render: RED.
* m9, the commit not moving cells 153-159 down: the same four: RED.
* m2, round 0 numbering a dropped note with nothing carried: RED before
  34.4 (`footnotes-carried`, seed 5448); now a survivor, since 34.4 gives a
  one-note predecessor its number in round 0 too. Kept for the counts 34.4
  does not hand on.
* m8, the notes handed on taken from every unit before the next anchor
  rather than the predecessor's: a survivor. The count is then not the
  dropped notes' only where the window has notes before its last unit, and
  then the carried value stays, which is wrong only for a predecessor of
  two notes or more: no fixture or repro is both.
* m6, the cut before the first unit's box instead of past it: a survivor,
  equivalent on every fixture and repro -- a unit box's own pairs are few
  (its text is in its line boxes' paragraphs) and the window before holds
  that unit in its range too.

### 34.6 Hunts, gates, census

Remote run 52656551213 (base 57754061c): engine, unit, `eagerwin --loop`
(8 of 8 groups, the four new block documents among them), `--slice`,
`--flows`, `--fuzz` (150 seeds: 31 windowed, no failure but the known 48;
every `fixed` row passes, the four of this note's among them), identity,
limits, bglazy, footnote: PASS. The inventory
([summary](data/d1954/inventory-summary.json)): 1,915 inputs byte-identical,
the four hosts agree. Locally `bb unit` (1,940 laws, Go, Rust, C#), `bb
limits`, `bb api-diff`; `bb eagerwin`'s census (with this fix whole, on
base 89f04058c) is the one in data/d1948/census.txt line for line, so the
fix declines nothing more (census cost zero). Earlier run 52639692565 (the fix without 34.4) gave
the hunts that found 34.4.

Hunts (`eagerwin:--fuzz:--seeds:N:--from:S`, Go and Rust):

* `--with footnotes` from 20000 and 21000 (449 footnote seeds of 2,000;
  85 windowed): one failure, 20586 (`toc,floats,breaks,escape`, reason 9,
  a resumed window misses its token: §35.6's (h), no footnote), the same on
  57754061c. Before 34.4 the 21000 hunt failed 21135, 21610, 21767; now
  none.
* From 10000, 750 seeds (D1958's range; 177 windowed): only 10717, §35.8's
  recorded flows class. D1958's twelve footnote seeds (10097, 10351 on the
  production route; 10120, 10251, 10377, 10385, 10491, 10503, 10575, 10600,
  10678, 10702 at 1- and 2-page windows) are each the whole render here at
  both sizes and routed, as built locally on Go; on 57754061c every one of
  them fails.
* General, from 30000, 500 seeds (95 windowed): 30274 (`sides,escape`, the
  two flows differ, D1917's class) and 30328 (`forms,rows`), both the same
  on 89f04058c and 57754061c, neither a footnote: left for the parking lot.

## 35. What D1948's fuzz left, the production route first (D1956, D1957, D1958)

The parking lot's "What D1948's fuzz leaves" (f), (g), (h), (c), (d)/(i) and
(e), each reproduced from its `fuzz-known.txt` row, its cause found, and the
production route (`Render` at `eager-window-pages` 0: 64-page windows, or
EW2's bytes) checked at the repro's size and again at 1,000-1,200 units of
the seed's own features. New pull reasons 44-46, cursor cell 160 (`pl-head`
161).

### 35.1 (f) A byte-row window's named strings (D1956)

Not the page geometry. `5837 --units 2103 --only named,rows` renders through
EW2's bytes (a D1818 frame and plain rows; `pl-document` admits it: `page:`
is not a `pl-safe` tag, and must not be, the financial ledger's cover names
one), and the PDFs differ only in the `@top-left { content: string(acct,
start) }` margin box: empty on every window's first ten pages (65-74,
129-131, ...) where the whole shows the string a row with `.sa { string-set:
acct content() }` set many pages before. A byte-row window (`pl-kind` 0) is
the head, its carried rows and its own, and nothing carries a row's
assignment across a cut (EW5's `mg-carry-*` are a resident document's). The
held pages (D1902) check exactly this (`mg-held-tables`: every window's
string and running tables are the first's, and no window after the first
assigns on a page it writes) and refuse to the count pass -- which checked
nothing. Without the named page the ledger declines anyway (flow 0: the
byte route's windows are the named-page flow's, `pj-text-final-ok` -1), and
with it the held pages refuse (the frames vary), so the count pass wrote it.
Without the string-set (`f4`), named rows of another `margin-top` window
equal to the whole.

FIX: the count pass of a byte-row window runs the held pages' table check
(`mg-rows-carried`, kin/margin.kin): a window after the first assigning on a
page it writes, or tables other than the first window's (cell 160,
`pl-rows-digest`), declines with 44 (`pl-rows-strings`) before any byte.
The financial ledger's cover and headings assign in the head every window
repeats, so its tables agree (`bb bglazy`, `eagerwin --loop` ledger group).
COST: `bb bglazy`'s variant of the 200-row ledger whose subtotal rows set
`string-set: statement` (D1902/D1903 asserted the count pass renders it, =
whole) now declines to the whole path. It was equal only because a subtotal
row assigns on every page. The rule is the held pages' own (a later window
assigning on a page it writes), not a finer one (no page reading a carried
value before its own assignment); the gate asserts the decline now.

### 35.2 (g) A target's page beside `<details>` (D1957)

`5304 --units 119 --only bm-labels,forms`: `[6]` whole, `[11]` windowed, for
`bookmark-label: '[' target-counters(attr(href), page, '.') ']'` of `#u118`,
which is on page 11. The window was right. `xp-page-index` (the page of
every node, for `target-counter(page)` in content and labels alike, D1340)
took each node's page as the least-ranked box among the nodes from it to the
last -- a suffix minimum meant for a node with no box -- and `<details>`'s
user-agent shadow tree (`sr-ua-details`, D859) appends its nodes after every
element while its boxes sit early in rank order: every element before them
in node order took the details' page. A node with a placed box of its own
now takes that box's page; the suffix minimum is an absent node's only.
D1340's law asserted the old reading ("earliest box wins even when its
element sorts later", element 2 on page 1 with its own box on page 0); it
now asserts the element's own page (css-content-3 / css-gcpm-3: the page of
the target's first box). A WHOLE-RENDER change: a page reference to an
element after a `<details>` (or any late node with an earlier box) now
names the element's page. The inventory says which tracked inputs move
(35.7).

### 35.3 (c) The last window's trailing margin page (D1958)

Every (c) repro is one cause: the windowed render's last page is empty.
`55 --units 271 --only ,` (no feature at all), 4626 (footnotes), 4884 (long,
tall) and 6208 (headings). The last page's last line ends 3.3pt above the
page area's foot and the last `p`'s 9pt block-end margin passes it. The
whole render lays no page out for that margin; the same content after a
FORCED break does (`<div>x</div>` then the units from the last window's
anchor with `break-before: page` and `margin-top: 0`: 7 pages against 5 + 1;
the same after an unforced break, 6). A window always resumes after a forced
break (its anchor's, EW5/EW6), its pages otherwise the whole's to the point,
so its last page is one page more: a page past every unit whose only box is
the collapsed white space block after the last unit. The whole-render
inconsistency is blocklayout's (a resumed box's block-end margin after a
forced break: `bl-end-refused` and the continuation rule beside D1543,
D1719), recorded, not changed here (another worker is in blocklayout).

DECLINE: the last block window after a cut whose last page starts no unit
and continues none (its page-end record not inside a unit, no unit's box
starting there: `pl-trailing-empty`) declines with 45 (`pl-trailing-page`),
in the count pass (held renders: before the sink sees a byte, `pl-written`).
It also requires that no box on that page be a unit's, nor ranked at or before
the last unit's box: block/footnotes' last page holds an earlier unit's
footnote body (record -1, like the real cases), and the first form of the rule
declined all five block footnote documents (gate run 52639217486). A late box
of the last unit's own still declines, which costs a window, never bytes.
Reachable in production: of ten hunt seeds at 1,200 units through the
production route, one declined 45 at its last window (after 256 pages).

### 35.4 (e) The rounds limit in a window (D1958)

`5955 --units 290 --only floats`: the whole settles, the production route's
window reached 8 rounds and the render was an ERROR. A window with floats
lays out its own rounds (EW7 (c)); its bands can take more of them than the
whole's. In a window (`cursor-state` not empty) the rounds limit is now a
decline, 46 (`pl-rounds-window`), not the render's breach; the whole path's
own limit stands. The cause (why a window's rounds exceed the whole's) is
not found; the windows decline it.

### 35.5 (d)/(i) A float beside a page reference (D1958)

(i) is reachable in production with wrong bytes: seed 4353 (its own
features: `page-first, strings, links, tc-page, floats, widows, bdb,
margins, lists`, all nine needed) at 1,200 units, 64-page windows, differs
from the whole on page 5, inside the FIRST window, which is laid out from the
document's start: lines beside a float. At its own 214 units (one window,
46 pages) the production route differs too. The whole settles in 4 rounds,
the window in 7, both settled (`se-settled`, no cycle): two fixed points. A
window's rounds start a page reference whose target another window holds
from the forward table's value (EW8), the whole's rounds start every
reference from nothing, and a float's layout follows the rounds before it
(a float pushes forward only). Without either `tc-page` or `floats` it is
equal. DECLINE: a unit's float and a unit's page reference together are the
document's `er-float` (`ew-float-forward`, kin/eagerwin.kin), the census's
own reason. It costs the documents with both: the realistic bench books
(`.aside` floats, `target-counter()` in `nav` and `a.ref`), tracked inputs
counted in 35.7. Lifting it again needs a window's rounds to reproduce the
whole's (one round a count pass, say).

(d) seed 48 (footnotes, headings, floats, `nth-child` margins) still fails
at 1- and 2-page windows (no page reference; the footnote area's room by
round is the likely analogue). Not reached in production: seeds 48-53 with
its features at 1,000 units through the production route -- 48 the whole
render's own rounds limit (not judged), 49, 51, 52, 53 equal, 50 differs in
the font's map only (ToUnicode bytes, the pages' text alike: (a)'s class,
footnotes alone suffice). Recorded.

### 35.6 (h) A resumed window misses its token (recorded)

5756 (footnotes, headings, page floats, breaks, widows; all five needed):
EW5's loop at 1-page windows errs with reason 9 (`pl-token-mismatch`), an
oracle error (`EwLoopRender`). On the production route reason 9 is a
decline (`unitsWindows`: `eagerDecline`, the whole path renders), and it
cannot first arise in the write pass: the write pass lays out the count
pass's windows again from the same cursor and the settled forward table.
The production route renders 5756 equal to the whole at 137 and at 1,200
units. Bytes safe; the cause (a page float's or note's queue at the cut) is
not found.

### 35.7 Fixtures, mutants, gates

`fuzz-known.txt` takes `fixed` rows (D1956): a fixed cause's minimized
repro, which the fixed run requires to pass the rule (`ewfuzz.py`: a
failure is a `FAIL`). Eight: 5837 (f), 5304 (g), 55, 4626, 4884 (c), 5955
(e), 4581 (i) and 4353 (i, production's route at its own size); their
`repro` rows are gone. Laws: `test-xref-page-index-box-order-and-footnotes`
(a node's own box; a late node's own), `test-a-float-beside-a-page-
reference-is-the-document-s-reason`.

Mutants (each the Go arm rebuilt with the fix undone, the fixture rendered):
the count pass's table check skipped -- 5837 routed unequal; the own-box
branch dropped from `xp-page-index` -- 5304 unequal at 1-page windows; the
trailing-page decline off -- 55, 4626, 4884 unequal at 1- and 2-page
windows; the rounds decline off -- 5955 routed an error (the rounds limit);
`ew-float-forward` answering 0 -- 4353 routed unequal at 214 and at 1,200
units, 4581 unequal at 1-page windows. All RED.

### 35.8 The hunt after the fixes

Seeds 10000-10999 (four 250-seed jobs, run 52639217486, both arms): 13
failures, 16 whole renders at the rounds limit (not judged). Twelve involve
footnotes (10097 and 10351 on the production route, `footnotes,long` and
`strings,footnotes`; ten at 1- and 2-page windows: 10120, 10251, 10377, 10385,
10491, 10503, 10575, 10600, 10678, 10702). Those are the footnote carrying's,
§34's, left to it. One does not: 10717 (`strings, floats, breaks, margins`, all
four needed) differs on the production route, at 136 units (page 14, a line
beside a float) and at 1,200. The whole render's two flows differ there
(`--flows`, D1917's class), and windows take the named-page flow. The census
sees no reason (its strings are not a unit reason; a generated `counter()`
in `::before` is the likely trigger). Recorded (a `repro` row), not declined: the
only rules that catch it (a window with floats laid out more than once, or no
float carried) decline every EW7 (c) float document (block/floats 43 -> 0
windows), an owner-sized reversal of D1908/D1920.

## 36. The whole render's rounds limit: a frame cycle the history never kept (D1960)

D1952 (§33.3) triaged the parking lot's (l): about 2% of fuzz seeds make
the WHOLE render, no windows, stop at the rounds limit (`1118 --units 111
--only sides,strings,footnotes,breaks,margins`; by hand
[rounds-1118-min.html](data/d1952/rounds-1118-min.html)).

### 36.1 The diagnosis, confirmed

An instrumented `pj-run` (the generated Go, printing each round's state
digest, the band step's `frame-cycles`, the history's length and the
cutoffs) on the minimized document: rounds 1, 3, 5 ... hold one state and
2, 4, 6 ... another, to any limit. The two states give every box the same
page and differ in the band digests only: the paragraph split between the
right page (content 118mm) and the left one (110mm), its frame rows -- the
page-two lines broken at page one's width, then at their own -- and the
widows rule moving the split back. Every odd round `rd-bands-step-x` finds
the round's bands an exact repeat and reports a frame cycle (the paragraph's
frame rows differ across it, its float rows do not), and it moves its own
band history's start to the present (`hix`), so the report comes every
other round. `pj-frame-cuts` retains no cutoff -- the paragraph is split,
not a complete paragraph moved a page, so `cuts` stays empty -- but the
frame branch dropped the state history (`cells-drop history 0`) at every
report regardless. With at most one state on the history, `se-status`
never saw round 1's state come back, and `nome.settle`'s tie-break never
ran. D1952's reading was right in every part.

### 36.2 The fix: the history starts again only for a new input

A round is a pure function of the previous round's state and of what the
projection carries between rounds (SPEC 2.2.1): bands, page references,
pins, relaxations, cutoffs. D1916 and D1921 already start the history again
when a relaxation or a pin is added -- the round map changed, so earlier
states are no evidence of a cycle. A cutoff is the same kind of input. A
frame cycle that retains none changes nothing the next round reads, so its
round is an ordinary one and its repeat is a cycle of the round map, which
is exactly what the tie-break is for (SPEC 2.2.1: "If another kind of
feedback cycles, the loop can replay it to obtain the lexicographically
smallest state").

`pj-frame-cuts` now answers how many cutoffs it set or lowered, and the
frame branch drops the history only where that is above zero. Otherwise the
round goes down the ordinary path: pushed on the history, `se-status`, and
for a cycle `se-winner`/`se-holds` and, when the round in hand is not the
winner, the chase. A chase no longer gives up on a frame-cycle report (it
retains no cutoff, as before, so nothing it reads changes). SPEC 2.2.1's
frame bullet said only that a cutoff can be retained; it now says which
frame cycles start the history again and that the rest are the
tie-break's. No new settling policy: the existing tie-break settles it.

The minimized document now ends at round 3 (round 1's state again; the
winner, the smaller of the two, is round 1's, the one in hand, so no chase)
and seed 1118 at 111 units at round 6 after a one-round chase; the
document itself (default units) renders in 65 pages.

A caveat worth the record: a two-state cycle's members are neither of them
a fixpoint, so the winner is one consistent pagination of a paragraph broken
for the other. In the engine row's fixture the winner breaks the page-two
line at page one's width and it overflows the left page's content box by
about 14pt. The tie-break is the documented answer (any total rule would do
for typography; SPEC 2.2.1), and it is what this change applies. Extending
D1916's rule 3 relaxation to frame-only cycles was tried (scratch build):
the fixture then settles at a true fixpoint in 5 rounds (one widow on page
two, no overflow), 1118, 10692 and 10832 settle too in 6-8 rounds, 10181
then reaches the rounds limit, and none of the rest is helped. Whether a
frame cycle drops `orphans`/`widows` before the tie-break is a policy
change for the owner, not taken here.

### 36.3 The regression row and the fuzz's fixed row

Engine row `D1960 a frame cycle that retains no cutoff ends on the
tie-break` ([rounds-cycle-min.html](data/d1960/rounds-cycle-min.html):
D1952's minimized document in a real face, InvoiceSerif at 9pt on a
148x196mm page; the bundled serif's cycle at 10pt and 180mm moves with the
face, so the page and size were searched until the face cycled): 2 pages,
not settled (a cycle's winner), 3 rounds, no pin, no relaxation. On main
the same projection is the rounds limit error.

`kin/scripts/fuzz-known.txt` gets `fixed 1118 --units 111 --only
sides,strings,footnotes,breaks,margins`. A fixed row passed whenever the
differential found nothing to judge, and a whole render at a limit is
exactly that (`whole_error`), so the row could not have caught this
regression: `ewfuzz.py` now counts a fixed row's whole-render failure as
the row failing (`go:whole`, `rust:whole`).

### 36.4 The hunt's rounds-limit seeds

D1958's hunt (§35.8, run 52639217486) and the gate's fixed set listed
whole renders at the rounds limit: 16 hunt seeds (10114, 10154, 10181,
10194, 10320, 10352, 10650, 10692, 10710, 10713, 10791, 10820, 10832,
10880, 10906, 10999) and the fixed set's 118 and 121. Each rendered whole
on the Go arm at its default units, before and after:

- Resolved at the default limit (8): 10181 (7 rounds), 10692 (4), 10832
  (5) -- 3 of 16 -- and 1118 itself; on main each is the rounds limit
  at 64 too.
- The same cause, but needing more than 8 rounds once the cycle is seen:
  10791 (15 rounds), 10820 (23), 10906 (11), 118 (15), 121 (38). On main
  each is still the rounds limit at 64; with the fix each settles or
  chases a cycle's winner within 64.
- A second, distinct cause, not this one: 10114, 10154, 10194, 10320,
  10352, 10650, 10710, 10713, 10880, 10999 converge on main too, given
  rounds -- 9 to 21, bytes the same before and after the fix -- a long
  transient of states that do not repeat, the history restarted by each
  relaxation, pin or cutoff on the way (10352: 12 distinct states, then a
  frame cycle retaining 112 cutoffs and three pin rounds). That is the
  default rounds budget of 8 being short of what these documents take,
  not a missed cycle; whether the default should be larger is the
  owner's call (a limit is a bound on nome).

So with the default limit, 3 of the hunt's 16 render whole (13 left: 3
of this cause needing more rounds, 10 of the second); at a 64-round limit
all 16 and both fixed-set seeds do, 8 of the 18 (6 hunt seeds, 118, 121)
only with the fix.

### 36.5 Mutants and gates

Mutants, each through GitHub: the fix undone (main's `pj-run` and
`pj-frame-cuts`) -- engine RED (the new row, the rounds limit error, 7922
of 7923) and `eagerwin:--fuzz` RED (`FAIL fixed repro ... go:whole,rust:whole`
for 1118), run 52660778874; `pj-frame-cuts` answering 1 whatever it
retained (every frame cycle starting the history again) -- engine RED, the
new row, run 52661685918.

Run 52662270294 (base 484988d11): engine, unit, identity, limits,
fragmentainer, every `eagerwin:--loop` group and `eagerwin:--fuzz` (the
1118 fixed row passes; the fixed set's 118 and 121 still at the rounds
limit, §36.4) PASS; the inventory ([summary](data/d1960/inventory-summary.json))
1915 inputs, 1915 byte-identical, the four hosts agree -- no tracked input
reaches a frame cycle that retains no cutoff. Locally `bb limits` and
`bb unit` (1940 laws, Go, Rust, C#).

## 37. Windows over a declarative shadow host (D1962, D1963)

The owner decided on 2026-12-29 (D1959) that a document whose content sits in a
declarative shadow host (`financial.py --shadow dsd`) gets eager windows, so
that ST44 (lazy against eager at 75,758 pages) can run. D1942 had found the
500-page DSD ledger rendered whole, with no window and no decline.

### 37.1 Why it was whole, and silent

There were two refusals, and nothing reported either one.

* **EW2's byte screen** (`pl-document`) refuses a head that holds `<template`
  (`pl-safe`'s tag 30). The DSD ledger's head is the light ledger's head plus
  `<x-ledger><template shadowrootmode="open"><style>…</style>`, so it fell
  through to EW5.
* **EW5's census walked the light tree** (`ew-tree-ids` followed `first-child`
  and `nf-next`; the comment said a shadow root was "counted by the report,
  not walked"). The host `x-ledger` has no light children, so the census
  of the 500-page DSD ledger was 23 nodes. The spine was `body` (block, kind 2)
  with four units (the cover, the `h2`, the lead paragraph, the host), and they
  weighed 320. The source's 3.6 MB passes `unitsScreen` (`ew-over` on the
  byte length). The units' 320 do not pass `ew-over`, so `renderUnits`
  returned false. That exit, like every other refusal before the loop
  (`ewCuttable`, `projectsAgain`, `ewPictures`, kind 0, `ew-admits`), set no
  `pl-reason` and called no probe. The render went on whole.

A Go probe confirmed this on main `24ab4f82e`: DSD 500, 23 nodes, spine 7,
4 units, reasons 0/0/2 (`er-small` in the document mask), weight 320. The
light 500-page ledger gives 322,563 nodes, spine 76 (the `tbody`), 11,561 units,
and weight 1,690,867.

### 37.2 What a unit is when the units live in a shadow tree

The census tree is the **flat tree**, which is the tree the boxes are built
from (CSS Scoping 1 §2.2, `nome.flat`). `ew-tree-ids` now walks
`flat-children`:

* A shadow host's children are its shadow root's children.
* A `<slot>`'s children are its assigned nodes, in the host's child order, or,
  when nothing is assigned, its own children (the fallback).
* A host's light child that no slot took has no box and is not in the tree.

The ordinals, ranges, spine and units are therefore unchanged in meaning. A
unit is still a flat child of the spine. On the DSD ledger the spine is the
shadow tree's `tbody` and the units are its rows (kind 1). On a block document
wrapped in a host, the spine is the host itself, and the units are the shadow
root's children (kind 2). A slot is `display: contents` (HTML's UA sheet), so it
is `ec-other`. The spine does not descend through it, and it is one unit with
its assigned nodes under it.

**Owners** (`ews-owners`) already put a shadow root with its host. The other
census nodes take their unit from their ordinal. That now includes a slotted
light node, which goes with its slot's unit and not its host's. A node outside
the census (an unassigned light child, a comment) takes its owner from its DOM
parent. The window's node records (`ews-nodes`) already renumber `nf-shadow`,
`nf-flat-parent` and a shadow root's `nf-first`/`nf-last`, and they copy the
slot table (`SlotOf`), so a window document holds the same shadow root, slot
assignment and flat parents, renumbered.

**The oracle's tree walk** (`ews-preorder`, `ews-diff-tree`) now descends into
each `nk-shadow` root right after its host and before the light children, so a
slot comes before its assigned nodes. A node leaves a window with its DOM
parent or with its flat parent (the slot), and a unit is a spine child in the
flat tree (`flat-parent`). Before this change the oracle walked no shadow tree
at all. A shadow-hosted window would have compared only its light half.

### 37.3 Shadow-scoped styles, `:host`, and the census bits

**EW5 runs no cascade per window.** The resident document is cascaded once,
with its shadow trees, scoped sheets, `:host`, `::slotted` and `::part` as
the whole render cascades them. A window copies each kept element's style rows
by class (`ews-style`). So nothing about scoping is re-decided in a window,
and nothing new is needed for `:host` rules. They match the host, which is in
the skeleton or a unit like any element.

**The feature bits** (`EwFeatures`) already read every element of the document,
shadow trees included (`Document.Elements` descends `nf-shadow`). The sheet
scan for `pages`/`target-` reads `d.sheets`, which holds the shadow trees'
sheets too. So a shadow tree's page references, floats, footnotes and other
features are reasons in their units exactly as light ones are.

**EW2** cascades each window document as a document of its own. Every window
holds the same head, so the same declarative shadow root and the same shadow
sheet. The rows are the shadow tree's rows in every window, as a generator's
rows are (SPEC §2.0.5: a generator is exactly the same document with its rows
written as a declarative shadow root).

### 37.4 EW2's screen with one declarative shadow root

`pl-document`'s head check is now `pl-safe-head`. That is `pl-safe` with one
exception: a single `<template shadowrootmode="open">` or `"closed">`,
written exactly so (ASCII case folded, as the rest of the frame), whose bytes it
skips (`pl-shadow-tag`, tags 97 and 98). The template must be the first child of
a custom element's bare start tag (`<x-ledger><template …>`: a name with a
hyphen, starting with a letter, and no attributes). A valid custom element name
can always host a shadow root (DOM §4.2.2.3), so the template is never inert.
Everything else still refuses:

* a second `<template` anywhere, since rows pass only `pl-chunk` and the rest
  only `pl-safe`;
* another spelling of the attribute;
* an inert `<template>`;
* a template inside a `div`, after white space, or after a host with
  attributes;
* a `<slot` (`pl-safe`).

The laws are in `kin/pulltest.kin`.

### 37.5 What declines

The invariant is unchanged: windowed equals whole byte for byte, or a decline.
Nothing in the shadow tree is admitted by the census on trust. Everything the
census refuses in the light tree it now refuses in the shadow tree, because
the shadow tree's elements are census nodes with their bits. Three shapes stay
whole:

* **A slot on the spine's path.** Content is often projected through a slot
  into a shadow wrapper (`<x-page><slot>` around light content). The slot is
  one `ec-other` unit, so the spine stops above it. Such a document has fewer
  than two units, or one unit holding the rest. It is refused (48, kind 0), or
  its windows find no cut and decline. No window treats a slot's assigned
  nodes as units. Descending through `display: contents` is parking lot (q).
* **A shadow root in a unit** is the unit's: it goes with its host and is
  never cut.
* **Anything EW2's screen refuses**, under §37.4.

### 37.6 Refusals name a reason (48, 49)

Every EW5 refusal before its first window now has a code (`pl-units-why`,
`nome.pull`):

* **48 `pl-units-refused`**: the document cannot be cut (lazy marks, container
  queries, a picture), its spine is neither a row group of rows nor a block
  container, or the census holds a reason `ew-admits` refuses.
* **49 `pl-units-light`**: the source's bytes pass the screen, but the units'
  census weight is not over the threshold. This is D1942's silent case.

The codes are only 48 and 49. 50-59 are `pl-measure`'s already: 50 minus
`pj-text-final-ok`'s negative answer, so the allocation's 50 and 51 were
taken.

The hosts report every decline (these two, and every `pl-reason` decline in
the EW2 and EW5 loops, through `eagerDecline`) to a test seam:

* Go: `declineProbe(reason, detail)`, set by the harnesses' `ObserveDecline`.
  The detail is the census's ORed reasons for 48, -1 for a document that
  cannot be cut, and -2 for no spine.
* Rust: a thread-local last decline, `ew_take_decline`.

The render itself goes on whole. A public diagnostic would be an API change,
and is parking lot (q). `bb bglazy`'s eager oracle checks the reasons. A
500 KB comment with one line gives 49. A unit with a form control gives 48
with `er-structure` in the detail. A 170-page body of paragraphs declines
nothing.

## 38. The whole render's 100,000 pages: lines lost beside a float that broke (D1965)

D1952 (§33.4) triaged (m): `fuzzdoc.py 1395 --units 409 --only
strings,footnotes,floats` (and its 116-row reduction
[pages-1395-min.html](data/d1952/pages-1395-min.html)) renders empty pages
until the pages limit, because round 2's flow ends with note 19 called on no
page and `fl-run`'s loop has nothing left that it can place.

### 38.1 The diagnosis, confirmed and corrected

Instrumented `fl-run` (Go, the minimized document): round 1 calls all 20
notes on 15 pages. In round 2 note 19's paragraph (the last row's text cell,
box 897, six lines beside a `float: left` of 21mm) is placed on page 14
with lines 0-3 (`rd-lw-to` 4; the call is on line 4), and on page 15 the
cell continues with the float's rest alone -- box 897 is placed on no page
again, so `fl-page-calls` never finds the call. The flow is done there
(`done` 1). On every later page the main flow is skipped, so `rootfrag` is
-1 and the note-only branch (the one that reads `fl-called-prefix`) is never
reached: the page's count is `fn-place` over `pending`, the called notes not
yet placed, which is 0 -- no note is placed, `from` stays 19, and the loop
`(while (or (== done 0) (< from n)))` makes the next page in the same state.
The pages limit is checked every page (`limit-breach` after each push), so
the render stops at the limit + 1 -- the default limit is 100,000, which is
all "past 100,000 pages" was (3,000 in 0.17 s at a 3,000 limit). That is not
D1942's entry (an eager window loop that can only count its pages as it
goes): here the check is prompt and the loop has no progress to count.

THE REAL BUG IS NOT A FOOTNOTE'S: the lines are lost with no footnote at
all. A table cell (or any formatting-context root with a block-end edge: a
`display: flow-root` with `padding-bottom`) holding a float that breaks at a
page's foot and lines that break beside it draws the lines after the cut on
no page. Without the end edge (a bare `flow-root`, a plain `div`) it is
right. The cause is D1747's `bl-split-holds` (§ B25 leftovers (79)): "a
formatting context's root holding a float that broke here has not ended",
so it resumes PAST ITS END (`bl-end-token` + 1) and its end edge follows the
float's rest. It is right for a root whose in-flow content ended, but it
never asked: the cell's walk had STOPPED at child 1 (the anonymous block of
lines, stopped at line 4), and D1730's pending-float block replaced that stop
with "past the end", so the continuation walked none of the lines. The trace:
`bl-layout-body` for the cell, `stopped` 1 before the block, 3 (two children
+ 1) after; the cell's continuation placed the float's 1334 LU rest and was
complete.

### 38.2 The fix

`bl-split-holds` takes the walk's `stopped` and holds only where the root's
in-flow content ended: `fr-complete`, or a stop at or past its end
(`bl-end-token`). A stop inside the content goes on from that stop, the
float's rest beside the lines (css-break-3 2.1: a float and the content
wrapping it are parallel flows, each fragmented on its own; 5.1 the float's
continuation). css-gcpm-3 2 then holds by itself: the call is on a placed
line, so the note goes on its call's page or later. SPEC says nothing that
contradicts it (no amendment). The minimized repro renders 16 pages, the
fuzz document 65 (both whole, Go).

### 38.3 The guard

A page after the main flow ended holds notes only; one that places none is
the page it followed, so the loop cannot end. `fl-progress-check` (footflow)
makes it a kin `panic` -- an internal error in every SDK, never a hang (owner
decision 2026-12-03), as D1952's `bl-retreat-check`. With the fix undone and
the guard kept, the minimized repro is refused at its first such page, in
0.18 s: `nome internal: a footnote page after the main flow places no note
(D1965), so the pages would never end`. Every note `from` and after is either
called (then `pending` > 0 and the page places at least a part of it: a
note-only page ignores the area cap) or called nowhere, which is now this
error. Law `test-a-notes-page-that-places-nothing-is-refused`.

### 38.4 The rows

Engine row `D1965 a float that breaks beside lines that break: the lines go
on ...` (a real face, 400x100px, after a 40px block, a 10px-wide 100px float
and six 12px lines, glyph runs a page): a 200px table's cell with 5px end
padding `4 / 2` (main `4 / 0`), the same in a `flow-root` `4 / 2` (main
`4 / 0`), the cell with a footnote on the last line `4 / 5` (the lines, the
call, the marker and the body; main the pages limit, 40 in the row), a
control without the end edge `4 / 2` (main the same). The 60px left take five
lines and `widows: 2` moves one. `fuzz-known.txt`: a `fixed` row for 1395
(D1960 made a `fixed` row's whole-render failure a FAIL, so it can fail).

SEEN, NOT FIXED (a second, separate bug; not (m)'s cause): a shrink-to-fit
box (an `auto`-width table's cell, a float) holding a 70px float and six
12px lines at a 100px page's top breaks after two lines (2 / 4 runs, on main
too) where a 200px table, an `inline-block` or a `flow-root` holds all six
beside the float on one page -- likely the box's width leaves the float no
room beside the lines (not traced). Recorded, parking lot.

### 38.5 Mutants and gates

Each mutant baked into a snapshot and run remotely: the `stopped` test in
`bl-split-holds` off -- RED, `engine` (only the D1965 row: `4 / 0 | 4 / 0 |
error | 4 / 2`) and `eagerwin:--fuzz` (only the 1395 `fixed` row,
`go:whole,rust:whole`), run 52666610933; the guard never firing
(`finished` 7) -- RED, `unit` (`test-a-notes-page-that-places-nothing-is-
refused`), run 52666867063; the guard reading `done` after the page's
layout instead of at its start -- RED, `engine` (a page that ends the main
flow placing no note is refused), run 52670163387. With the fix undone and
the guard kept, the minimized repro is refused in 0.18 s (§38.3).

Run 52666245234 on f385f1951 plus this change: `engine`, `unit`, `identity`,
`limits`, `footnote`, `fragmentainer`, every `eagerwin:--loop` group and
`eagerwin:--fuzz` (150 seeds, failures 0; the 1395 fixed repro passes) PASS;
the inventory ([summary](data/d1965/inventory-summary.json)) 1915 inputs, 0
changed, against f385f1951 (none of them breaks a float and the lines beside
it in a root with an end edge). Locally `bb unit` (1941 laws), `bb limits`,
`bb footnote`, `bb api-diff`, the cheap sweep.

## 39. A widow judged on another break's rows, and a right page given the left page's room (D1967, D1968)

The parking lot's (n) (`fuzzdoc.py 10717 --units 136 --only
strings,floats,breaks,margins`, §35.8) and the 30274 part of (o)
(`30274 --units 23 --only sides,escape`) were both D1917's class: the whole
render's two flows differ, flow 0 (the rounds' page-local path) against
flow 1 (`fl-run`, the frame / named-page path, which every eager window
takes). Different causes; one was flow 1's bug, the other flow 0's.

### 39.1 10717: the minimized document

By hand, [widow-probe-min.html](data/d1967/widow-probe-min.html): B5, 10mm
margins, 10pt serif. A 257.82pt spacer; a paragraph beside a 59mm float;
an `avoid-page` paragraph; a cleared 88pt block; a paragraph beside a 30mm
float; then the blue paragraph beside a 147mm left float (`.fl2`, 30% wide),
which breaks at the page area's end. The blue paragraph starts at 610.67pt;
69.64pt of room is left, six 11.07pt lines. The strings, the generated
`counter()` and the escapes of the fuzz seed are not needed. All four
fuzz features are needed only because they move the paragraph to that
position.

### 39.2 Where the flows diverge

Instrumented `pj-run` (the generated Go: each round's band rows and each
paragraph's take). Flow 0 breaks the blue paragraph 6|2. Flow 1 breaks it
5|2, settled at round 4. That round read band rows from a round that broke
the paragraph 5|..: its lines 1-5 beside the float's first-page part, and
from line 6 on beside the float's rest on page two (x 0 to the float's
width). Under those rows the room has grown to fit six lines, but the
sixth line is fitted at page two's width. It takes more text, so one line
is left after it, `widows: 2` refuses the take, and `bl-lines-take` falls
back to 5|2. The round's bands are then the same rows again (5|2 gives
them back), so the round map has a fixpoint at a layout no round ever
tried at the later break. Flow 0 reaches 6|2 because its page-local fit
refits the paragraph inside a round (D1742's `tread`), on a history the
frame path does not have.

### 39.3 Which side is right

css-break-3 §4.4 (widows) and CSS 2.1 §13.3.2: `widows` is the least
number of lines of a block container that must be left in a fragment
*after* the break, i.e. the lines the next page lays out, at the next
page's width. Breaking after six lines leaves the rest on page two beside
the float's rest, where it lays out as two lines: allowed. It is the
largest allowed take, so 6|2 is the one `bl-lines-take` must choose
(css-break-3 §4.4 rule 3, as few breaks pushed as possible). Flow 0 (the
whole render) was right; flow 1 counted the widow on rows that only a 5|..
break gives.

### 39.4 The fix: a widow probe at a fixpoint

`rd-widow-probes` (round.kin) finds, among a round's placements, a
paragraph continued on the next page (`q` after `p`, `q.from == p.to`)
where `bl-lines-fit` fits more lines into `p`'s page room than were taken,
`bl-lines-legal` refuses that larger take at level 0 (the widow) and
allows it at level 1 (the widows rule relaxed). `rd-widow-probe-apply` moves
the two windows to that break (`p.high`, `q.from/low/shift`), and
`rd-widow-probe-bands` derives the bands again through the same derivation,
the frame path's (`rd-frame-bands-x` with widths, budget, ordinal,
origins) or flow 0's (all empty). The next round then lays the paragraph out
against the later break's own rows, and `bl-lines-take` judges the widow on
its own lines. Where the widow is allowed, the round settles there. Where it
is not, the paragraph is marked `probed` and the rows of the break it takes
come back. Three conditions keep the probe a correction rather than a new
source of rounds. The first two were found by a scratch differential (800
random Ahem documents of floats beside paragraphs broken at a page end, both
flows, before against after), and the third by the hunt.

- Only at a fixpoint. The probe runs only where the round's bands, merged
  with the pins (`rd-bands-merge` on a copy), are the ones the round read
  (or, on flow 0, its `tread`). Probing earlier spent a round on every
  paragraph that became a candidate on the way. On the remote gates the
  first version (run 52673947727) took `realistic/96` to the rounds limit,
  and D1960's row went from 3 rounds to 4.
- The probe's rows are a new round map's input. The band history starts
  again (`rd-bands-begin`), and so does the state history (as a pin or a
  relaxation does, D1916/D1921), so the break it gives back is not taken
  for a cycle.

- One probe a run, with its own rounds. After a probe every box counts as
  probed, and the rounds limit counts from the probe (`probe-base`). A
  probe comes at a fixpoint, so the rounds before it already converged.
  The second hunt (run 52686957752) found six whole renders (40016, 40039,
  40241, 40255, 40339, 40350) that settled in seven or eight rounds on main
  and reached the limit with the probe, as did `realistic/96` on the
  gates. Instrumented on 40016: round 6 is a fixpoint, nine paragraphs are
  probed, and the loop settles at round 9 (40039 and 40241 at 10). A
  layout that settles is therefore the same one an unlimited budget gives,
  and a run is bounded by twice the limit. A `fixed` row, `40016`.

A fourth rule, dropping a probe whose paragraph's rows were the ones the
round read, was written and then removed. Its mutant survived the engine,
the fuzz and 1,600 scratch documents. Behind the fixpoint rule it cannot
act: such a probe gives the round's own rows back, and `rd-bands-same`
already reports no change.

Flow 0 has the same exposure through a different history. The scratch
search found two documents (`(6, 12, 200, 120, 21, 30, 140)` in its
parameters, and one more) where flow 0 itself settled 10|2 on the eleventh
line fitted at page two's width. The probe runs on both flows
(projloop.kin, after `rd-para-bands-x`, each page's room `rd-page-room`),
and there both now give 11|2. That is the engine row "D1967 flow 0 probes a
widow's later break".

### 39.5 30274 (D1968): a right page given the left page's room

`@page :left { margin-top: 30mm }`, equal inline widths. Flow 0 gives every
page after the first `next-room`, the left page's room
(`rd-page-room`'s fallback). Page 3, a right page, therefore took 30mm less
than its page area. `pj-varying-block` sent a document to the frames only
when a box had a percentage block size. css-page-3 §3.2/§4.2.2: a page's
area is its own page context's, so the whole render (flow 0) was wrong.
`pj-varying-block` now answers 1 where the left and right page rooms
differ, so such a document takes the frame path, whose budget is per page.
The engine row (400px pages, `:left` 100px from the top, 70 20px blocks)
gives 20, 15, 20, 15 on both flows; flow 0 gave 15 on page 3 before.

### 39.6 Rows, mutants, gates

Engine rows (real faces; the first by the bundled serif, the others Ahem or
fills): "D1967 a widow counted on another break's rows" (control flow 0
6|2; under a declared page 6|2; flow 0's bytes), "D1967 flow 0 probes a
widow's later break" (11|2 on both flows), "D1968 a right page's room is
the right page's" (20 15 20 15, and the same under a declared page).
`fuzz-known.txt`: `fixed` 10717, 30274 and 40016; `repro` 20586 and 30328
((o)'s other two, not this cause and still failing).

Mutants. Each was baked into a snapshot and run remotely through `engine`
and `eagerwin:--fuzz`:

| Mutant | Result | Run | What caught it |
|---|---|---|---|
| `rd-widow-probes` answers 0 (first version) | RED | 52674422790 | The D1967 rows (declared page 5\|2, bytes); fixed 10717 on every arm |
| `pj-varying-block` without the left/right test | RED | 52685442355 | D1968 `20 15 15 15 5`; fixed 30274 on every arm |
| no flow-0 probe | RED | 52685774675 | D1967 flow 0 `[1 x10 \| 7,4]` |
| no fixpoint gate | RED | 52686029634 | D1960 `2 false 4 0 0` |
| no band-history restart | RED | 52686732503 | D1965 `5 / 4`; fixed 5955 loop2 |
| the limit not counted from the probe | RED | 52695086132 | fixed 40016 `go:whole,rust:whole` |
| the rows-same drop off | SURVIVED | 52686275023 | Also 1,600 scratch documents; the rule is removed (§39.4) |

On the first version, before the fixpoint gate, two mutants were tried
locally only and survived the repros: `q`'s window not moved, and no
state-history drop. Neither was rerun on the final code.

Gates. Run 52694677832 on f687f215b, base 5e3dc1b74: `engine`, `unit`,
`identity`, `limits`, `floats`, `pagefloat`, `fragmentainer`, `namedpage`,
every `eagerwin:--loop` group, `--slice`, `--flows`, `--fuzz`,
`fragassert`, `pagesel`, `pagebox`, `driver`, `check`, `harnesses` and
`footnote` all PASS. The inventory has 1915 inputs, 1915 byte-identical,
and the four hosts agree. No tracked input has a widow refused beside a
float that breaks, and none has `:left`/`:right` rooms that differ under
flow 0, so the inventory does not reach either change. The first version
changed one input (`test/driver/render/doc.html`, `@page :left {
margin-left: 48px }` and `:first { margin-top: 10% }`) and took
`realistic/96` to the rounds limit. Final run 52698706396 (the same gates, rebased onto 59dd96352, the base for the inventory): every gate PASS but `harnesses`, which fails on main too (D1970's `kin/scripts/ewprobe.go`, `package nome`, beside `ewslice.go`'s `package main`: "found packages nome and main"; no file of this change). The inventory ([summary](data/d1967/inventory-summary.json)) has 1915 inputs, 1915 byte-identical, and the four hosts agree. Locally on the final code:
`bb unit` (1945 laws, Go, Rust and C#), `bb limits` (exit 0, no FAIL) and
`bb api-diff`.

### 39.7 Left

- Other flows divergences the scratch hunts saw, not this cause
  (InvoiceSerif/serif over seeds 10700-10900 at 136 units): 10756, 10798
  (InvoiceSerif), 10850 (serif: a table cell's line drawn only on flow 1),
  10892 (an error). Not classified further.
- The probe can add a round. In the 800-document differential, rounds grew
  on 16 documents (none past the limit that was not past it before). The
  default budget is still the owner question of §36.4.
- Hunts over seeds 40000-40499 (`eagerwin:--fuzz:--seeds:500:--from:40000`).
  First version (run 52674087713): one failure, 40436, a whole render at
  the rounds limit on flow 1, the same on main. Second version (run
  52686957752): 0 failures, but 17 whole renders at the limit, six of them
  new (§39.4). Final (run 52695108867): 0 failures, 98 windowed, 40 through
  EW2's bytes, 11 whole renders at the limit (not judged). Main also fails
  11 of the second hunt's 17 locally; the seeds were not matched one by one.

## 40. EW5's window loop in the Java and C# hosts (D1970)

Until D1970, Go and Rust windowed an eager document that EW5's census
admitted over `eager-window-pages`, while Java and C# rendered it whole.
They had EW2's byte route, but no census, window builder or loop.

Now all four hosts window the same documents and decline the same ones.
Each host's windowed file is the other hosts' file and its own whole render.

### 40.1 What moved into kin, and what each host keeps

**Into kin.** The hosts' reads that Go and Rust each wrote out by hand are
now in `nome.eagerwin`, under "the hosts' reads". All four hosts call them,
so Go and Rust lose their copies:

* `ew-unescape` is Go's `ewUnescape`, exactly:
  * an escape takes up to six hex digits and eats one space, tab or
    newline after them;
  * a surrogate, or a value past U+10FFFF, becomes U+FFFD;
  * a backslash before any other byte is that byte;
  * a backslash at the end stays.
* `ew-sheet-forward` says whether a sheet names `pages` or `target-`, after
  unescaping and ASCII folding.
* `ew-hash-ref` says whether a value's first character after Unicode
  White_Space is `#`.
* `ew-element-bits` gives an element's census bits:
  * link: an `href` or `xlink:href` that is a hash reference, on anything
    but an HTML `a`;
  * form: `input`, `select`, `textarea` or `button`;
  * flow: `fieldset` or `legend`.
* `ew-kind` is the cursor's source kind for the spine:
  * 1, a row group whose units are all rows;
  * 2, a block container;
  * 0, anything else, or fewer than two units.

Three `bb unit` laws pin these functions:

* `test-the-hosts-reads-decode-escapes`;
* `test-the-hosts-reads-a-hash-reference` (U+00A0, U+0085 and U+1680 as
  white space; U+200B not);
* `test-the-hosts-read-the-spine-kind` (the ledger fixture gives 1, a book
  gives 2, and a non-row unit, one unit or no spine gives 0).

**In each host.** The rest is host glue, the same shape as Go's
`renderUnits` / `unitsWindows` / `unitsPlain` and Rust's `render_units`
family:

* In `Engine.java` and `Engine.cs`:
  * `ewPrepare`: expansion, resolution, and the face-refill loop over the
    media, viewport and display prefix;
  * `unitsScreen`;
  * `renderUnits`, which takes the held-pages route first unless the census
    is forward, and runs again on `pl-held-refused`;
  * `unitsLoop`, with the cursor (`pl-*`): grow, token mismatch, phases,
    unit advance;
  * `unitsPlain`.
* In `Document`:
  * the census (`ewCensus`): cuttable, pictures, groups, features, bits,
    document flags;
  * the window document builder (`ewWindow`), which shares the resident
    document's attrs, text, sheets, inline styles, computed tables, faces,
    images and profiles, and owns its renumbered nodes, slots, styles and
    pdf maps.
* The window state (`GenWindow`) gains, as on Go and Rust:
  * `carry` (`mg-carry-open` / `mg-carry-commit`, D1899);
  * `marks` and `mbytes`;
  * `plain`, the count pass's merged body map (D1920);
  * `fwd` and `fids` (`xp-fwd-*`, `pj-fwd-next`, EW8);
  * `uni`.
* The projection and the emitter pass these through.
* The decline seam is a thread-local `ewDeclined` / `ewTakeDecline`, the
  same as Go's `declineProbe` and Rust's `ew_take_decline`.
* The oracle's entries `ewLoopRender` / `ewLoopRenderTo` (Java) and
  `EwLoopRender` / `EwLoopRenderTo` (C#) are package-private (Java) and
  internal (C#), so the public API is unchanged (`bb api-diff`).
* A token mismatch throws `IllegalStateException` (Java) or
  `InvalidOperationException` (C#), as Go's entry returns an error.
* Production never throws from here. A decline renders whole.

**A render the loop took now reports itself.** Every host's seam now also
reports a render the loop took, as reason 0 with its window count as the
detail. Before D1970 a host that never entered EW5 and rendered whole
passed the oracle, because whole equals whole. Now `--loop` compares the
routed render's `0:windows` with Go's. The `java-route` mutant (§40.3)
shows the check catching that host.

The `bglazy` refusal case `windowed` expects exactly this report.

### 40.2 The oracle

`bb eagerwin --loop` still runs Go's arm first (`ewslice.go`'s
`loopMain`). That arm now writes, for every input:

* the 1- and 2-page loops' windows;
* each loop's decline and the routed render's decline (`ObserveDecline`,
  through the gate-only `kin/scripts/ewprobe.go`);
* its whole PDF.

All of it goes into the list the other arms read.

Rust (`ewloop.rs`), Java (`ewloop.java`) and C# (`ewloop.cs`) are built
first, then run side by side, each as one thread. Each arm requires, on
every input:

* Go's windows at 1 and 2 pages;
* Go's declines;
* Go's whole bytes;
* its own windowed PDF equal to its own `render`;
* `render` at threshold 0 equal to the whole render.

A missing JDK or `dotnet`, an arm that fails to build, or an arm that exits
non-zero is a FAIL. `ewfuzz.py`'s six-field list still drives `ewloop.rs`;
the decline and whole-render checks apply only to `--loop`'s ten fields.

`bb bglazy` gains a four-host EW5 section. It covers four block documents
(`div`, `footnotes`, `strings`, `target-toc`) and the 24-chapter bench book,
each through every host's driver at `eager-window-pages` 0 and 1000000.
Each host's windowed file must equal its whole file and the Go driver's.

### 40.3 Mutants

Each mutant was baked into the tree, run under `bb eagerwin --loop` with a
filter, and restored. Each was confirmed applied before it ran.

* **java-carry** (`Margin.mgCarryCommit` skipped in the Java loop): RED.
  `block/strings` and `strings-sparse`: "the 1-page windows' PDF is not
  render's" and the same for 2 pages, four FAILs.
* **java-route** (`unitsScreen` always false, so Java never enters EW5):
  RED. "the routed render declined 0:0, Go's 0:1" on both strings
  documents. Only D1970's reason-0 report can catch this.
* **csharp-fwd** (`Pageref.XpFwdWindow` skipped in the C# loop): RED.
  `block/target-toc` at 1 and 2 pages, and threshold 0 not whole.
* **csharp-plain** (`gw.plain` left empty after the count pass): SURVIVED
  on the `glyph` inputs (`div-glyph`, `footnotes-glyphs`). `ef-plain-note`
  reads `plain` only to find two windows that read two different entries for
  one glyph. No `--loop` input has such a clash, so an empty map changes no
  verdict. This is a fixture gap, not a C#-only one: the same mutant in Go or
  Rust meets the same inputs. Left open (§40.5).

Kin mutants (emitted, checked in gen, `bb unit`, restored with
`git checkout`):

* `ew-unescape` taking five hex digits: RED,
  `test-the-hosts-reads-decode-escapes` in every language.
* `ew-kind` answering 0 for a block container: RED,
  `test-the-hosts-read-the-spine-kind`.

### 40.4 Measured

On `financial.py --pages 10000` (10,724 pages; stress-financial §21):

| Host | Route | Live (MiB) | CPU (s) |
|---|---|---:|---:|
| Java | EW2 | 452 | 334 |
| Java | whole | 4,308 | 256 |
| C# | EW2 | 632 | 265 |
| C# | whole | 4,691 | 200 |

* Every render writes the same file, `6503765b…`.
* EW5's loop forced onto the ledger cuts 168 windows. It holds 2,785 MiB
  (Java) and 3,154 MiB (C#), because the prepared resident document is most
  of the whole render (EW10).
* On the small inputs, Java's `--loop` arm is the slowest of the four
  (about 2x C#).

### 40.5 Gates

Run 52689775980, the tree after `19163155f` (`--inventory --base 5e3dc1b74
--expect-identical`), passed:

* `engine`, `unit`, `identity`, `limits`;
* all eight `eagerwin:--loop` groups;
* `eagerwin:--slice`, `--flows`;
* `bglazy`, with its EW5 section 5 of 5;
* `driver`, `hosts`, `embedders`.

The loop groups cover 1,870 inputs. On every input each of the Go, Rust,
Java and C# arms printed a line, and no arm printed a FAIL. Adding the two
arms raised the group times: the longest group, `book-192`, took 2,816 s
against 1,663 before (the job limit is 90 minutes), `ledger` 1,778 s and
`book` 1,735 s.

The inventory ([summary](data/d1970/inventory-summary.json)): all 1,915
inputs byte-identical, and the four hosts agree.

`eagerwin:--fuzz` FAILed in that run, because `ewloop.rs` refused
`ewfuzz.py`'s six-field list. `c86235a9e` fixed it, and run 52693002891
passed (150 seeds, 0 failures).

Run 52693222826 (`bb ci reach`'s `bg-stream`, plus `wasm`, `capi`, `cli`
and `pod` for the Rust host) passed.

Locally all of these were green:

* `bb unit` (1,948 laws);
* `bb limits`, `bb api-diff`, `bb hosts`, `bb eagerwin`;
* `bb eagerwin --loop strings`;
* `bb eagerwin --fuzz --seeds 6`;
* the cheap sweep: `seams`, `release-check`, `tables`, `gen
  kin/hello.kin`, and `docs --lint` (green on a rerun).

### 40.6 What is left

* A `--loop` input whose windows read two entries for one glyph, so that
  `plain` is load-bearing in the oracle (the csharp-plain survivor).
* EW10 (the resident's preparation) applies to all four hosts now.

## 41. EW2's byte screen takes a cell's structural pseudo-classes (D1972)

Until D1972, EW2's byte screen (`pl-safe-in` in `kin/pull.kin`) refused
every tag that starts `:first`, `:last`, `:only` or `:nth`, except the two
exact strings `:nth-child(even)` and `:nth-child(odd)`. A ledger with a
column rule such as `td:nth-child(11) { width: 18.5mm }` therefore rendered
whole. D1950 met it (stress-financial §19.6): a 100,000-page ledger with that
rule was stopped at 646 s of CPU and 6.4 GB RSS.

### 41.1 Why the row parity was already safe

A byte-row window is head + rows + tail, and the rows are a run of the
document's rows behind the predecessors the window carries. `pl-advance`
commits a window by dropping `used - carry` rows, with `carry = 2 - (used
mod 2)`, so it always drops an even number. Its comment says so ("or two so
that the discarded prefix has even length (zebra)"). A row's place in its
window's `tbody` therefore has the parity of its place in the document,
and `tr:nth-child(even|odd)` matches the same rows in a window as in the
whole document. D1972 keeps this unchanged. Only the two exact parity
strings are taken for a row. Any other An+B on a row would need its period
to divide every drop, which nothing guarantees.

### 41.2 Why a cell's place is safe

Each row's bytes reach the window as they are, or for a one-shot source are
replayed field for field (`pl-values` / `pl-replay`). So a cell's
siblings in a window are the same cells as in the whole document. The head
holds the `thead`, `tfoot`, `colgroup` and their cells, and it is the same
bytes in every window. That makes these the same in every window: a `td`,
`th` or `col` compound's `:first-child`, `:last-child` and `:only-child`;
their `-of-type` forms; `:nth-child()`, `:nth-last-child()`,
`:nth-of-type()` and `:nth-last-of-type()`; and an `of S` whose S is
matched against the cell's siblings, which are cells. A row's place is not
the same, so a pseudo-class whose compound may be a row's must refuse.

### 41.3 The grammar the screen takes

At each `:first`, `:last`, `:only` or `:nth` the screen takes the
pseudo-class (`pl-cell-pseudo`) only when all of the following hold:

* **The compound is a cell's** (`pl-cell-type`). Scanning back over name
  bytes, `.`, `#` and `:` must reach white space, `>`, `+`, `~`, `,`, `{`
  or `}`. The compound must then start with the whole type selector `td`,
  `th` or `col`, so not `thead` or `tdx`.
* **The name is one of the ten** (`first-child`, `last-child`,
  `only-child`, `first-of-type`, `last-of-type`, `only-of-type`, then
  `nth-child(`, `nth-last-child(`, `nth-of-type(`, `nth-last-of-type(`).
  A non-functional name must not run on into a longer name. That excludes
  `:first-letter` and `:first-childx`.
* **The argument closes before the range ends** (`pl-cell-args`). It is an
  An+B written in digits, `n`, signs, white space and the letters of `even`
  and `odd`, optionally followed by ` of ` and a comma-separated list of
  names, classes and ids. White space in the list may only sit beside a
  comma or the closing parenthesis, so the list holds no combinator, no
  pseudo-class and no attribute.

Everything else refuses as before. That includes `tr:nth-child(3) td`,
`tr:nth-child(3) > td`, `tbody > :nth-child(2)`, `:first-child`,
`.n:first-child` (a row may carry the class), `*:first-child`,
`td:not(:first-child)` (the back scan meets `(`) and
`td:nth-child(2):last-child` (it meets `)`). It also includes
`td[x]:first-child`, `td:nth-child(1 of tr td)` and
`tbody tr:nth-last-child(even)`, whose parity counts from the end.
`td + td` and `tr > td` were never refused. `+ tr` and `~ tr` still are.
Matching ignores case, as the frame's does. An invalid argument that the
screen takes is a parse error in the window and in the whole render alike.
No decline code or cursor cell is added.

### 41.4 The oracle and mutants

* **The laws** (`kin/pulltest.kin`): 15 admitted and 23 refused
  documents, each through `pl-document`, in the head, the tail and upper
  case.
* **`bb bglazy`'s Go arm** renders the 200-page ledger with
  `tbody td:nth-child(11), td:last-child, td:first-child + td` red. Forced
  windowed, it must write at least two windows and equal the whole render.
  With `tbody tr:nth-child(3) td` red it must write no window and equal the
  whole render.
* **`bb bglazy`'s four hosts:** the declared ledger now carries a
  `td:nth-child(N)` width for every amount column. Each host renders it
  windowed under a `nodes` bound the whole document breaches. A new
  `trnth` ledger (`financial.py --css`) must breach the bound at threshold
  0 on every host, and equal the whole render without it.

The mutants are in §41.6. Measurements are in stress-financial §22.

### 41.5 The whole render the rule exposed (D1973)

Once the declared ledger carried its `td:nth-child(N)` widths, its whole
render at 10,000 pages took 3,296 s of CPU. D1950's form took 129 s and wrote
the same file. Windowed it took 129 s. A sample put the time in
`sibling-index` (`kin/selectors.kin`), under the cascade.

The cause is ST15's sibling memo. It keeps the last four answers to each
question, taken in turn. A row's `tr:nth-child(even)` and its cells'
`td:nth-child(N)` ask the same question (all elements, from the start). So
each row's cells pushed the row before out of the memo, and every row then
walked back over the rows before it. Its 2,765 G instructions, against
1,704 G, were memory-bound walks over a 193,000-row `tbody`.

D1973 changes which slot an answer takes:

* a slot holding a sibling of the element (the same parent);
* else a slot holding a cousin (the same grandparent, another parent), such
  as an earlier row's cell, which a walk in tree order does not ask about
  again;
* only otherwise the next slot in turn.

The values are unchanged, because the memo is a cache. A sibling-only first
version still lost the row every fourth row: each row's first cell took the
next slot. An instrumented Go build counted the walk on a 3,000-row ledger
at 1,171,009 steps before and 55,132 after. A 12,000-row ledger took 407,982
steps after.

What is left: the cascade matches in ranges of positions, with a fresh memo
for each (`cw-sheet-match`). So the first row of each range (about 290 rows
here) walks back to the `tbody`'s start. That is O(rows² / 290) and predates
D1972: about 6e7 steps at 193,000 rows. **D1977 removes it**: each sheet's
memo is carried from one range to the next of the same pass (measured
66.5 M -> 2.5 M steps at 10,000 pages; stress-financial §23).

### 41.6 Mutants

Each mutant was baked into the tree, its emit confirmed in `gen/`, then run
and restored.

* **`row-admitted`** makes `pl-cell-type` accept any compound. It turns the
  laws RED: 17 refusals fail, among them `tr:nth-child(3) td`, `tbody >
  :nth-child(2)`, `thead:first-child` and the row's in the tail. In remote
  `bglazy` (run 52704040142) it is RED twice. The Go arm's row rule wrote 3
  windows and the wrong bytes (4,029,149 against whole's 4,029,083). The
  four hosts' `trnth` ledger windowed under the bound and differed from
  whole. So the refusal is load-bearing: a window renumbers its rows.
* **`cell-refused`** makes `pl-cell-tag` answer 0. It turns the laws RED: 14
  admissions fail. In remote `bglazy` (run 52704272377) it is RED twice. The
  generator `fin-declared` wrote no windows, and the four hosts' `declared`
  ledgers breached the `nodes` bound in each job form.
* **`type-prefix`** drops the whole-name check after `td`/`th`/`col`. Laws
  RED: `thead:first-child`, `tdx:first-child`.
* **`list-space`** lets white space sit anywhere in an `of` list. Laws RED:
  `td:nth-child(1 of tr td)`.
* **`pseudo-suffix`** drops the whole-name check after a non-functional
  name. Laws RED: `td:first-childx`.
* **D1973's `no-cousin`** keeps the sibling step but not the cousin step.
  `dombuildtest` RED: one row forgotten.
* **D1973's `no-sibling`** goes back to the slots in turn. `dombuildtest`
  RED: six rows forgotten.

### 41.7 Gates

* **Remote run 52716537140** on dc4a13951 + 151f8b2ff, rebased on
  e0eaf9088: every gate passed, with no FAIL in any output. The gates were
  engine, unit, identity, limits, selectors, bglazy, `eagerwin:--loop` (8
  of 8 groups), `eagerwin:--fuzz`, and the gates `bb ci reach` names for
  `selectors` (cascade, computed, values, ua, cssparse, driverrows,
  bg-stream, harnesses, absolute, annot, color, counters, fontface,
  fontmatch, fontpick, fontrun, imageset, namedpage, pagesel, shape,
  supports).
* **The inventory** ([summary](data/d1972/inventory-summary.json)): all
  1,915 inputs byte-identical against e0eaf9088, and the four hosts agree.
  No tracked input carries a cell structural pseudo-class that the screen
  now takes. `bb eagerwin`'s report has 0 of 1,608 tracked inputs passing
  the byte screen, as before.
* **Locally green:** `bb unit` (1,950 laws), `bb limits`, `bb api-diff`,
  `bb eagerwin`, `seams`, `release-check`, `tables`, `gen kin/hello.kin`,
  `docs --lint` and `research-index`.

## 42. A shrink-to-fit box's float and its lines; the frame path's band cycles (D1974, D1975, D1976)

The parking lot's (p) (D1965's second bug, §38.4) and (r) (D1967's
unclassified flow divergences, §39.7).

### 42.1 (p): the repro

A 400x100px medium, LiberationSansBold at 10px/12px, at the page's top:
`<div style="float:left;width:10px;height:70px"></div>a<br>b<br>c<br>d<br>e<br>f`
inside an `auto` table cell (`border-spacing:0`, no padding), a
`float:left` div, a 200px table's cell, an `inline-block` and a
`flow-root`. On main the auto cell and the float break the lines 2 / 4; the
other three hold all six on page one.

### 42.2 (p): the diagnosis

The cell's and the float's border box was 10px wide (7.5pt, the float's
width), so no line fitted beside the float and every line went below it:
`a` at 70.4px, two lines in the 30px left, four on page two. The 2 / 4 is
right for a 10px box. The width is wrong. `nome.intrinsic`'s max-content
fold (D982) gave an in-flow child after a run of floats `max(run, its own
outer max)`, Blink's block-level rule. The anonymous block holding the
lines is such a child (the float is its sibling in the box tree), so the
box's max-content was max(10, 6.11) = 10px.

### 42.3 (p): which side is right

css-sizing-3 §5.1 leaves a float's size to CSS 2.1 ("This specification
does not define how to determine the size of a float"). CSS 2.1 §10.3.5's
preferred width formats the content breaking lines only where explicit line
breaks occur. In that formatting, the in-flow content after the float
starts at the float's top. Its line boxes are shortened beside the float
(§9.5). A box that may not overlap a float's margin box (a box that
establishes a formatting context, a block-level replaced element: §9.5) is
placed beside it. So the preferred width is the float's plus the widest
line beside it: 10 + 6.11 = 16.11px, every line beside the float, all six on
page one. The 2 / 4 was wrong. A block that establishes no formatting
context and has a definite width overlaps the float (§9.5 shortens only its
line boxes), so D982's `max` stays right for it: a `width:50px` block
holding `x` after a 300px float leaves the container 300px wide. The same
block as a `flow-root` sits beside the float: 350px.

The `inline-block` "control" in §38.4 was not one. Its box is also 10px on
main (16.11px now), and its lines are drawn over the float at x = 0,
whatever its width: lines inside an `inline-block` (or an absolutely
positioned box) do not flow around a float the box holds. The same holds in
a 200px inline-block, with `<span style="float:left">` inside it, and with
padding. That is a separate bug, recorded in §42.10 and not fixed here.

### 42.4 (p): the fix (D1974)

`in-sits-beside` (intrinsic.kin) answers whether an in-flow child sits
beside a float run before it: it establishes a formatting context
(`af-bfc`), or it is a replaced box, or it is an `auto`-width paragraph
(`pa-context`). `in-beside` gives such a child `max(c, run + c)`, and keeps
`max(run, c)` for any other child or a negative contribution. It is
applied at all four copies of the fold: `in-inner-max`, `in-fill-fold`,
`in-fold-every`, and the kept fold tree's leaf (`in-ft-leaf`, D1669: P = c
for a child beside the run, so a join's `max(w, r + P, B)` is the step).
`fm-fold-width` (column flex items) is unchanged, because a flex item is
never a float and its run is always 0. The sum is an upper bound: exact
where the child's widest line is beside the run, and wider by at most the
run where that line falls below the floats, whose heights the fold does not
know. A child after the first in-flow one is still taken as below the run
(D982's reset). Both are approximations that are named and not chased.

### 42.5 (r): the named seeds

Seeds 10756, 10798 and 10850 were tried on main (e0eaf9088) under the
flows differential (`ewslice.go`'s `flowsOne`: a render as it is against a
render with `@page nome-flows {} :root { page: nome-flows }`) in eight
variants: whole and `--units 136`, all features and 10717's `--only
strings,floats,breaks,margins`, each in the bundled serif and with every
`serif` sheet font swapped for `@font-face` InvoiceSerif. They were also
tried on D1967's own intermediate builds (43d7a05c7, 005d1be2e). No variant
differs. §39.7 does not record the hunt's exact setup, so these three are
recorded as not reproduced. 10892 reproduces at `--units 136 --only
strings,floats,breaks,margins` in InvoiceSerif. On 43d7a05c7 the two flows'
bytes differ. On 005d1be2e and main flow 1 reaches the rounds limit (8),
and with `NOME_LIMIT_ROUNDS=40` it settles in 9 rounds on flow 0's bytes.
That is §36.4's class: a whole render that converges past the default
budget, which D1969 keeps at 8.

The same eight-variant sweep over seeds 10700-10900 (804 documents) found
these on main:

| Seed (136 units) | Face | Main | Class | After D1975 |
|---|---|---|---|---|
| 10783 (min `--units 29 --only target-text,floats,widows,bdb`) | both | bytes differ | flow 1: a pin kept after a relaxation | equal (D1975) |
| 10894 (min `--units 79 --only strings,headings,floats,float-inline,media`) | serif | flow 1 rounds limit (min: bytes differ) | flow 1 relaxes nine paragraphs where flow 0 relaxes one | still differs |
| 10787 (min `--units 118 --only sides,target-text,floats,tables,hidden`) | InvoiceSerif | bytes differ | 10894's (one relaxation a step makes it equal) | still differs |
| 10853 | serif | flow 1 rounds limit | §36.4 budget | equal at 40 rounds |
| 10892 (`--only strings,floats,breaks,margins`) | InvoiceSerif | flow 1 rounds limit | §36.4 budget | equal at 40 rounds |
| 10819 (min `--units 81 --only strings,headings,floats,widows`) | InvoiceSerif | bytes differ | flow 1: a paragraph pushed whole by its widows | still differs (§42.8) |

### 42.6 (r): 10783 and 10894, and which flow is right

Both come from the band cycle-breaker in `rd-bands-step-x` (round.kin), and
both are on the frame path, flow 1. The traces are of the generated Go,
instrumented.

10783: flow 1's band rows alternate between two states (48 and 54 cells).
At round 4 the cycle is seen. Paragraph 108 (`u27`) has float rows that
differ across the cycle and whose union is no member's, so rule 3 relaxes
it (D1916). In the same step paragraph 111 (`u28`, a `.bd` box) is pinned
to a member's row, the float's rest at `-448..689` LU. That row comes from
the state where 111 sat at page 5's top. After the relaxation, 111 sits at
1798 LU, and the float's rest (0..1137 LU) ends 7.7pt above its border box.
The pin keeps the row anyway, so the settled layout narrows 111's first
line beside a float that is not beside it. CSS 2.1 §9.5 shortens only line
boxes that a float overlaps, so flow 1 was wrong. Flow 0 settles in 3 rounds
on the self-consistent layout, with no pin.

10894: flow 1 relaxes nine paragraphs in one cycle step, every one whose
float rows differ across the cycle. That is D1916's rule as SPEC §2.2.1
writes it. Flow 0's page-local fit relaxes one, the first. The others differ
only because the first moved them. css-break-3 §4.4 rule 3 drops
`orphans`/`widows` only where no break satisfies them, so those eight
relaxations were not owed, and page 18 drew a line more than flow 0. Flow 1
is wrong here too, but see §42.7 for why it is not fixed.

### 42.7 The fix (D1975), and the one that was withdrawn

RULE 3 BEFORE THE PIN ACROSS THE CYCLE. In `rd-bands-step-x`, a paragraph
after one that the step relaxed (in rank order) is not pinned in that step.
The relaxed paragraph's next layout moves it, so the cycle's rows are no
longer the round map's. A paragraph whose cycle comes back is pinned at
that later detection. A paragraph before the relaxed one is pinned as
before, because its layout does not follow the later one. 10783's flow 1
now settles on flow 0's bytes, in the same 7 rounds, with no pin.

ONE RELAXATION A STEP, WITHDRAWN. The first version also relaxed only the
first differing paragraph of a step and left the rest for later cycles,
which is D1676's one paragraph at a time. That made 10894's and 10787's
minimized documents equal. On the first remote run (52713487784) it took
`driver`'s stress document, `threads-doc.py --text 200`, from 7 rounds to
15, past the limit of 8, on all four hosts: each of its three relaxations
then needs a cycle detected again, two or more rounds each. The rule is
withdrawn, so 10894 and 10787 stay recorded. Their fix needs a relaxation
that does not cost a cycle, for example relaxing the first paragraph and
re-deriving the rows of the ones after it in the same round, as flow 0's
page-local fit does. With the deferral alone `threads-doc --text 200` is 7
rounds, its PDFs byte-identical to main's on both flows (main pinned three
paragraphs there with no effect on the bytes; now none).

### 42.8 10819 and the widow probe "once a run"

10819 (InvoiceSerif) is D1967's class, one step further. A paragraph that
starts beside a float's foot near a page's end, with `orphans: 3; widows:
3`, breaks 3|3 on flow 0: six lines (the first beside the float), three on
each page, both rules met.
That break is legal and fits, so it is the one css-break-3 §4.4 wants.
Flow 1 pushes the whole paragraph to the next page, where it is five lines
at full width. It settles there, a fixpoint of its round map: the rows of
the pushed layout have no float beside it, so at those rows 3|2 is refused.
D1967's probe takes only a paragraph split across two pages
(`rd-widow-probes`: `q.from == p.to`, `to > from`), not one pushed whole.
Probing a whole push needs the room before the paragraph on the earlier page
and bands for a placement that no round made, so it is not cheap. Recorded,
not fixed.

The "one probe a run" note (§39.4). To test whether it is a real gap, a
scratch build let every later fixpoint probe again (only the probed
paragraphs marked). It rendered the 804 sweep documents on both flows
against the shipped build: no byte differs. In none of them does a later
fixpoint bring a new widow candidate whose probe changes the layout, so the
rule stays as it is. A case would be a document whose layout after the
first probe makes a different paragraph a candidate. 10819's paragraph is
not one, because it was never split.

### 42.9 Rows, mutants, gates

Engine rows (real faces): "D1974 a shrink-to-fit box's float and the lines
after it sit side by side" (LiberationSansBold: the auto cell, the float,
the 200px cell: `6 | 6 | 6`, main `2 / 4 | 2 / 4 | 6`); "D1974 a float
beside a 50px block holding a line" (`253.125 215.625`: the block overlaps
the float, the `flow-root` sits beside it); "D1975 a band cycle pins no
paragraph after the one it relaxed" (the bundled serif, 10783's minimized
document, [data/d1975/pin-after-relax-10783.html](data/d1975/pin-after-relax-10783.html):
the frame path's pins and relaxations and whether its PDF is flow 0's,
`pins 0 relaxed 1 equal true`; main `pins 1 relaxed 1 equal false`). No
`fuzz-known.txt` row: `eagerwin --fuzz` passed 10783's and 10894's
minimized documents with each fix undone (runs 52714778033, 52715010818),
because the fuzz compares windowed with whole and these documents' windows
decline or match. A `fixed` row there could not fail. What reaches them is
the flows differential, which is the engine row. 10894 and 10787 are not
`repro` rows for the same reason, and 10819 because fuzzdoc cannot swap
the face.

Mutants, each baked into a snapshot and run remotely:

| Mutant | Result | Run | What caught it |
|---|---|---|---|
| `in-sits-beside` answers 0 (D982's fold back) | RED | 52714009069 | engine D1974 `2 / 4 \| 2 / 4 \| 6` |
| the fold tree's leaf never sets P (`in-ft-leaf`) | RED | 52714244302 | unit `TestTheKeptFoldIsTheWholeFold` (the tree against the whole fold) |
| `in-sits-beside` without the `auto`-width test | SURVIVED, then RED | 52714484745, 52720427647 | the D982 row's block holds no line; the new row's 50px block with `x`: `215.625 215.625` |
| `in-sits-beside` without the formatting-context test | RED | 52720973224 | the new row's `flow-root`: `253.125 253.125` |
| the pin deferral never fires (`<` for `>`) | RED | 52727379554 | engine D1975 `pins 1 relaxed 1 equal false` |
| (withdrawn code) one relaxation a step off | RED | 52715010818 | its 10894 row, `relaxed 9` |
| (first version) the deferral off beside one relaxation a step | SURVIVED | 52714778033 | none: one relaxation a step covered it; that version was withdrawn |

`eagerwin:--fuzz` passed on every mutant run that included it.

Gates. Final run 52726765745, on the branch's code rebased onto 6258fe139
(the base): `engine`, `unit`, `identity`, `limits`, `floats`, `tables`,
`fragmentainer`, `pagefloat`, `harnesses`, every `eagerwin:--loop` group,
`eagerwin:--fuzz`, `driver`, `check`, `fragassert`, `driverboxtree`,
`driverrows`, `bg-stream`, `bglazy`, `cascade`, `computed`, `shape`,
`positioned` and `multicol` all PASS. The inventory
([summary](data/d1974/inventory-summary.json)) has 1915 inputs, 0 changed,
and the four hosts agree. No tracked input has a shrink-to-fit box holding
a float and an in-flow child beside it, and none has a band cycle that
relaxes a paragraph and pins a later one. An earlier run on e0eaf9088
(52713487784, with one relaxation a step) was 1915 / 0 too, and every gate
passed but `driver` (the rounds limit on `threads-doc --text 200`, §42.7).
Locally on the final code: `bb unit` (1,948 laws), `bb engine` (7,953
rows), `bb limits`, `bb api-diff`, `seams`, `release-check`, `tables`,
`gen kin/hello.kin`, `docs --lint`.

The hunt `eagerwin:--fuzz:--seeds:500:--from:50000` on the final code (run
52725464899): 1 failure, 50270, `a resumed window did not reach its token
(reason 9)` on Go and Rust. That is (h)/(o)'s class, and main (e0eaf9088)
fails the same seed locally. 105 seeds were windowed, 54 went through EW2's
bytes, and 10 whole renders reached the rounds limit (not judged). The run
on the first version (52715083945) gave the same failure and 11 at the
limit.

### 42.10 Left

- Lines inside an `inline-block` or an absolutely positioned box are drawn
  over a float the box holds (§42.3), at any width.
- A paragraph pushed whole by its widows beside a float settles on the
  frame path where flow 0 splits it (10819, §42.8).
- The frame path relaxes every paragraph whose rows differ across a cycle
  step, where flow 0 relaxes one (10894, 10787; §42.6-42.7).
- 10756, 10798 and 10850 not reproduced (§42.5).
- 10853, 10892 and the full 10894 reach the rounds limit on flow 1 and
  settle in 9-12 rounds on flow 0's bytes (§36.4's budget).
- The max-content sum is an upper bound (§42.4).

## 43. Lines over a float that an inline-block, a positioned box or a margin box holds (D1979)

Parking lot (s), D1974's find (§42.3, §42.10).

### 43.1 The repro

A 400x100px medium, the real face (LiberationSansBold as `A`, `10px/12px`),
a 70px-wide, 30px-tall `float: left` and four lines `a`-`d`. In a
`display: flow-root` box the first three lines start at x = 70px and the
fourth, below the float, at 0 (CSS 2.1 9.5: line boxes beside a float are
shortened). On main, the same content in `display: inline-block` (200px or
shrink-to-fit), `position: absolute` (200px, or `top:0;left:0` and an
`auto` width), `position: fixed`, an `inline-flex` or `inline-grid`
container's item, an inline-block nested in another, and a running element
in a `@top-left` margin box drew all four at x = 0, over the float. A right
float did the same from the line end: eleven `aaaa` words in a 200px
inline-block beside a 70px right float broke 39 / 14 glyphs (200px lines)
where the flow-root breaks 24 / 24 / 4 (130px).

The probe also ran the contexts the task listed and that do not share the
path. A `display: flex` or `grid` container's item, a table cell, a
`float` box holding a float, and a multicol container were already right on
main (70 70 70 0). Their boxes are laid out in the flow, so they are in the
page placements.

### 43.2 The cause

The text pass breaks a paragraph against its float bands. The bands are
rows that the loop reads after each round from the round's placements
(`rd-placements-in`: the page fragments' trees, then `rd-para-bands-x`). An
inline-block (`rd-inline-blocks`), an absolutely positioned box
(`rd-absolute`) and a fixed box are laid out and placed only by the passes
after the loop. The loop's placements never hold their contents, so a
float in one bands no paragraph: `rd-para-flts` finds no row and the lines
are full width at x = 0. An inline-flex or inline-grid container is an
inline-block on that path (its item is the float's formatting context).
The margin pass (`mg-boxes`) breaks its boxes' text three times, each time
with `(new-cells)` as the bands, so a float that a running element brings
into a margin box was never banded either.

Each of these boxes establishes a formatting context (CSS 2.1 9.4.1;
css-page-3 5.3 for a margin box), which contains its floats. The box is
monolithic (an inline-block, css-break-3 4.1) or never breaks (a margin
box). So the places of its floats relative to its lines come from its own
layout, not from the page.

### 43.3 The fix

`rd-root-bands` (kin/round.kin) runs in the loop after the round's bands
(both flows, and not on the folded flow, whose proof refuses atomics and
positioning). For each float, it finds the nearest ancestor that the passes
after the loop lay out (`rd-held-root`: an in-flow inline-block that
`rd-is-inline-block` takes and that is no flex or grid item, or an
out-of-flow box that is not a float or a column footnote). It lays each
such box out as those passes do: `rd-ib-layout` for an inline-block, in its
own mode where that is parallel to the page's. A positioned box is laid
out in its margin box: its used width, or for an `auto` width that the
ladder has not written, the content walk's width, which is the one its text
was broken at. Each box is placed at the corner of a page of its own (its
index) and banded by `rd-para-bands-x` with no windows. The rows are merged
into the round's rows in rank order (`rd-root-bands-merge`), and the loop
settles them like any other rows (the band digests, `rd-bands-step-x`).
Nothing is laid out when no float is inside such a box, so a document
without one is byte-identical.

`mg-float-bands` (kin/margin.kin) does the same for the margin boxes. After
the second text pass, each box is laid out alone (`mg-layout`), placed on a
page of its own, and banded. The text is broken again against those bands
until the rows repeat (three times at most), and the last pass uses them
too.

### 43.4 Left (seen, not this bug)

- An inline-block inside a running element is not drawn at all, with or
  without a float (`@top-left { content: element(h) }` around
  `<div style="display:inline-block;width:200px">a<br>b</div>`: only the
  body's text is on the page). The margin pass places pictures
  (`rd-place-atomics`) and never runs `rd-inline-blocks`. This is a
  separate bug and is not fixed here.
- An inline-block's bands are read in its own frame at the page's mode. A
  box that is orthogonal to its line keeps the page's mode, as
  `rd-ib-mode` does without a placement. It is not exercised.
- A positioned box with a flipped mode (`bm-flip-mode`) is banded in the
  page's mode.

### 43.5 Rows, mutants, gates

Engine rows (LiberationSansBold, the D1965 block's 400x100px medium):
"D1979 lines beside a float in an inline-block or a positioned box are
shortened" (a flow-root, a 200px and a shrink-to-fit inline-block, a 200px
and a `top:0;left:0` absolute box, a fixed box: `70 70 70 0` each; main
`0 0 0 0` for all but the flow-root); "D1979 and in an inline-flex or
inline-grid item, a nested inline-block, an inline float" (`70 70 70 0`
three times and `70 75 70 70 0`); "D1979 a right float shortens a held
box's lines from their end" (glyphs a line: the flow-root and the
inline-block `24 24 4`, main's inline-block `39 14`; an `auto` absolute box
with `auto` insets at its containing block's 400px `64 44`, main `79 29`);
"D1979 a running element's float in a margin box shortens its lines"
(`0 70 70 70 0`, the body's `y` first; main `0 0 0 0 0`).

Mutants, each baked into a snapshot and run remotely (`engine`):

| Mutant | Result | Run | What caught it |
|---|---|---|---|
| `rd-held-root` never answers 1 (no inline-block) | RED | 52746945667 | the inline-block, inline-flex/grid, nested and right-float rows |
| `rd-held-root` never answers 2 (no positioned box) | RED | 52747223188 | the absolute and fixed cases; the `auto` absolute box `79 29` |
| the margin pass never bands (`tries` loop off) | RED | 52747485874 | the running element row, `0 0 0 0 0` |
| an `auto` absolute box laid out at width 0 | RED | 52747746492 | the right-float row's absolute box, `79 29` |
| the loop's `rd-root-bands` call removed | RED | 52748008455 | every held-box row |
| `rd-root-bands-merge` takes the rows in reverse rank order | SURVIVED | 52748320684 | none (below) |

The merge survivor: the text pass reads a paragraph's rows through
`tc-band-index`, by box, so the order of whole paragraphs in the arena does
not change a line. The merge keeps the arena in paragraph order, which is
the documented form of the arena that `rd-bands-merge` and
`rd-bands-step-x` read with the pins. Breaking it would be seen only by a
held paragraph that is pinned in a band cycle, and no fixture builds one.
It is kept as an invariant, not as a behaviour a row can pin.

Gates. Run 52748376859 (on 25819b1a9): every gate named below PASS,
inventory 1915 inputs, 0 changed, four hosts agree. No tracked input (WPT
included) has a float inside an inline-block, a positioned box or a running
element whose lines it shortens, so no expectation moved. Final run
52756919123, on the branch rebased onto d35404d87: `engine`, `unit`,
`identity`, `limits`, `floats`, `positioned`, `inlinebox`, `linebox`,
`tables`, `flexline`, `gridplace`, `multicol`, `wpt`, `fragmentainer`,
`running`, `pagebox`, `fragassert`, `driverboxtree`, `driverrows`,
`bg-stream`, `bglazy`, `cascade`, `computed`, `shape`, `driver`, `check`,
`harnesses`, `textcomplete` and all eight `eagerwin:--loop` groups PASS;
inventory 1915 inputs, 0 changed, hosts agree
([summary](data/d1979/inventory-summary.json)). Not measured: the bench
cost. A document with no float in such a box pays one scan of the boxes a
round (`rd-is-float` on each) and lays nothing out. Locally: `bb limits`, `bb unit` (1,951
laws), `bb api-diff`, `bb floats` (519 of 519), `seams`, `release-check`,
`docs --lint`, `gen kin/hello.kin`, `tables`.

## 44. Reason 9: a resumed window that misses its token (D1981, D1982)

The parking lot's (t), with (h) and (o)'s 20586: 5756, 20586 and D1974's
hunt's 50270. In each, EW5's loop at 1- or 2-page windows erred with
`pl-token-mismatch` (9), and the production route declined before any
byte. There are two causes. Neither is the token's path or a box tree
built differently. Each is state that a window computed from its own end
or its own start, where the whole render had the document around it.

### 44.1 5756: a footnote trial that reads the window's end (D1981)

Minimized by hand to five units (`fuzzdoc 5756 --units 137 --only
footnotes,headings,pfloat,breaks,widows`, units u121-u125). The first unit
holds three calls and a 56 mm `float: bottom; float-reference: page`
float. The next units hold more calls. The whole render with the five
units puts eight notes on page one and defers the float to page two. The
same document without u125 puts three notes and the float on page one,
and page one ends two lines into u124. So the whole render's page one
depends on a unit that is not on it. The 1-page window that held
u121-u124 cut after page one with the token inside u124, at line 2. The
next window, holding u125 as well, laid page one out the other way, so its
page two started inside u125 with the float waiting.

The mechanism is `fl-run`'s footnote trial. A page is laid out once at its
whole room (the trial), the notes it takes are the calls that trial
places, and the page is then laid out again beside those notes. Where the
notes and a page float anchored earlier do not both fit, the float waits
(css-page-floats-3 8) and the page holds more text. That text's calls are
already in the count, so the page settles. Its layout therefore reads the
flow as far as the trial reaches, which is a page of room past the page's
own start, into the next page. In a window that is not the last, the flow
ends at the window's last unit. A trial that reaches that unit sees fewer
calls than the whole's trial does.

THE FIX (`pl-token-ahead`, pull.kin; footflow.kin's `ahead`): in a block
window, from the first page whose trial completed (reached the flow's
end), every page end record's footnote queue is -1. A state no window can
name is no edge and no cut inside. A window whose pages are all past that
point asks for more units (`pl-grow`). The last window commits every page,
so its marks change nothing. The whole render, which has no page base,
never sets the flag.

Seen, not changed: the whole render lets notes whose calls come after a
page float's anchor push that float to the next page. Dropping u125 gives
the other settled layout. Both layouts are admissible readings of
css-gcpm-3 2.6 together with css-page-floats-3 8. Neither spec orders a
note against an earlier float.

### 44.2 20586 and 50270: a carried predecessor's float (D1982)

20586 minimized (`m20586s`): a 100 mm block before `div.main` (the
skeleton, which every window lays out again), a unit u10 holding a 152 mm
`float: right`, and u11 with `break-before: page`. In the whole render, u10
sits on page two after two short units, its float fits there, and page
three starts at u11 with no float live. The window anchored at u11 lays
its carried predecessor u10 out on its first page after the skeleton's
100 mm. There the float does not fit and is deferred (`fr-deferred`), and
u10's box stays open waiting for it. The anchored page starts with both of
them live beside the path (the record's float count 2) and the float
placed first, narrowing u11's lines. The token expects 0. 50270 minimizes
to `--units 167 --only floats`: the body is the spine, there is no
skeleton and no forced break, and the anchor is an unforced edge. It is
the same class, because a predecessor laid out from a page's top is in
another place than the whole's.

THE ESCAPES IN 20586 ONLY KEEP IT ADMITTED. `.toc a::\61 fter { content:
leader(solid) target-counter(...) }`: the whole render does not match the
escaped pseudo-element (no leaders and no page numbers in its TOC), so the
census rightly sees no page reference in the skeleton. With `::after`
written plainly, the document declines `er-forward` (skeleton). An
escaped pseudo-element name is a valid `::after` (css-syntax-3 4.3.11:
an ident's escapes are decoded), so this is a selector bug in the whole
render. It is reported, not fixed here (selectors were D1977's area).
Without the TOC rule (`m20586p`) the failure stands.

THE FIX (`pl-pred-floats-end`, pull.kin, called from `fl-run`): the anchor
is an edge only where no float is live beside the path
(`pl-token-floats`), so the whole render finished every float of the
predecessor before the anchor's page. The predecessor's notes
(`pj-notes-from`) and page floats (`pj-pfloats-from`) are already dropped
for the same reason. Now its floats end at the page end that the anchored
unit starts after. This applies only before the anchored page and only
where the token starts the next page at the anchored unit begun whole.
Each box in the spine's children before the anchor whose cell is a resume
point or `fr-deferred` gets `fr-complete`. The change is logged as
`rd-tok-put` logs, so a transformed page's `fl-tok-sync` carries it, and
it is made before the record and the path summary. It is made in both
token arenas: the accepted `tokens`, and `current-tokens`, which the next
page reads when its geometry is the accepted one (`rd-tokens` rebuilds
that arena from the page's rows and would bring the float back). Only the
first arena is reached where the predecessor waits on the window's first
page, because the first page is always a transformed one.

FOUND by the second arena's mutant: with `tokens` dropped and
`current-tokens` not, the record says no float is live, so the token
matches, but the anchored page is laid out beside the float. That gives
wrong bytes, not reason 9 (blockdoc floats-pred at 1- and 2-page windows,
unequal). Every float in it waits at the end of its predecessor's second
or later page.

### 44.3 Fixtures

* `fuzz-known.txt`: the `repro` rows for 5756 and 20586 became `fixed`
  rows, and `fixed 50270 --units 167 --only floats` was added.
* blockdoc `fuzz-5756` (fuzzdoc's 5756 as the `fixed` row names it) and
  `floats-pred` (a 100 mm skeleton block; every ninth unit is 700+ words
  with a 100-140 mm float after its text, then a `break-before: page`
  unit), both in `eagerwin --loop`'s block group. Locally on Go:
  `floats-pred` is windowed 98/64 and equal. Both mutants of D1982 fail it
  (reason 9 with both drops off; unequal with only `current-tokens`'
  off). `fuzz-5756` is 35/22 and equal, and fails with D1981 off.

### 44.4 Mutants and gates

Each mutant was baked into a snapshot and run remotely
(`eagerwin:--loop:--group:block eagerwin:--fuzz`):

| Mutant | Result | Run | What caught it |
|---|---|---|---|
| `pl-token-ahead` never called (`ahead` 2) | RED | 52744861992 | block/fuzz-5756 reason 9 on all four hosts; the `fixed` row 5756 (Go and Rust error) |
| the `tokens` drop off | RED | 52745432530 | block/floats-pred reason 9 on all four hosts; the `fixed` rows 20586 and 50270 |
| the `current-tokens` drop off | RED | 52746044676 | block/floats-pred unequal at 1- and 2-page windows AND on the production route (`eager-window-pages` 0), all four hosts; `--fuzz` passed (its rows' floats wait on the first page) |

Gates. The final run was 52747118883, on the branch rebased onto
25819b1a9: `engine`, `unit`, `identity`, `limits`, `harnesses`, all 8
`eagerwin:--loop` groups, `eagerwin:--slice`, `eagerwin:--flows`,
`eagerwin:--fuzz` and `bglazy` PASS. The inventory had 1915 inputs, 0
changed, expect identical ([summary](data/d1981/inventory-summary.json)).
No tracked input changes bytes, because both rules act only in block
windows. A document that declined 9 before now windows to the whole's
bytes. The same gates on cf9b74a74 (run 52744335624) were all PASS with
1915 / 0 inputs changed. Locally: `bb unit` (1,950 laws a language),
`bb limits`, `bb api-diff`, `bb eagerwin`, `seams`, `release-check`,
`tables`, `docs --lint` and `gen kin/hello.kin`.

The host code is unchanged, and so is each host's loop. The two rules are
in kin (`nome.pull`, `nome.footflow`), so Go, Rust, Java and C# take them
from gen/.

### 44.5 The hunt, and what is left

`eagerwin:--fuzz:--seeds:1000:--from:60000` (run 52744428430, before the
rebase, with the same code) gave this:

* 228 seeds windowed, 772 declined, 105 through EW2's bytes.
* 1 failure: 60103 (`--units 307 --only named,floats,breaks` minimized).
  Its 1-page windows are unequal on Go and Rust. Its 2-page windows and
  the production route are equal. It fails the same way with both of
  D1982's drops off, so this change did not cause it. It is untraced and
  recorded as a `repro` row, parking lot (u).
* 21 whole renders reached the rounds limit. These are §36.4's budget
  class and are not judged.
* No reason 9.

Left:

- 60103 (above).
- The whole render's choice between deferring a page float and taking
  later notes (§44.1).
- ~~An escaped pseudo-element name in a selector (`::\61 fter`) does not
  match in the whole render (§44.2).~~ Fixed D1983 (§46).
- `pl-token-ahead` makes each window's last trial-reached pages uncuttable.
  At 1-page test windows that means more `pl-grow`. Production's 64-page
  windows lose a page or two of cut choices at their end.

## 45. A margin box's atomic inlines; D1979's bench cost (D1985, D1986)

Parking lot (v), D1979's find (§43.4).

### 45.1 The repro

A 400x100px medium, the real face (LiberationSansBold as `A`, `10px/12px`),
`@page { margin-top: 60px; @top-left { content: element(h); width: 300px } }`
and a running element `.h { position: running(h) }` holding `x` and the
case. Each case was also rendered in the body, where the flow lays it out;
the margin box should give the same glyph x's. On main (a9940ea02), every
host (the margin pass is kin):

| Case in the running element | Flow (x of `x`, then the case's glyphs) | Main's margin box |
|---|---|---|
| `inline-block`, 200px, `a<br>b` | 0 5 5 | 0 (the box drawn, none of its text) |
| `inline-block`, `auto` width | 0 5 5 | 0 |
| `<button>b</button>` | 0 13 | 0 |
| `inline-flex`, two items | 0 5 11 | 0 |
| `inline-grid`, `auto` / two 20px columns | 0 5 5 / 0 5 25 | 0 / 0 |
| `inline-table`, two cells | 0 8 21 | the render fails (index out of range) |
| a block `table`, two cells | 3 15 | the render fails |
| a block `display: flex`, two items | 0 5 | 0 300 (the first item 300px wide) |
| `<input value=v>`, `<textarea>`, a checkbox | 0 9, 0 8, 0 | the render fails |
| `::before { content: 'q'; display: inline-block; width: 50px }` | q 0, x 50 | x at 10 (no `q`; a box as wide as `q`) |
| `::before` with `padding-left: 50px` / `margin-left: 50px` | 50 56 | 10 / 0 6 |
| an `<svg>`, an `<img>`, a `<canvas>`'s fallback, an empty inline-block | drawn | drawn (pictures and empty boxes were placed) |
| D1979's float in a 200px inline-block | 70 70 70 0 | nothing of the inline-block |

### 45.2 The causes

css-page-3 4.2: a margin box is a block container, and its content is
laid out normally. `mg-boxes` (margin.kin) builds the running elements'
synthetic document and runs a reduced copy of the flow's passes. Four
things were missing:

1. PLACEMENT. After `rd-place-out` it called only `rd-place-atomics`,
   which places pictures and skips every inline-block (D944: those are
   `rd-inline-blocks`'). An inline-block's own fragment and its contents
   were never laid out or placed. Its border box was painted (an empty
   inline-block was right), and its text was not.
2. WIDTHS. The flow's prelude writes the used widths before layout
   (projloop): `rd-flex-widths`, `rd-grid-widths` (from
   `lo-grid-columns`), the grid's flex items, `rd-shrink-inline-blocks`
   and `tl-widths` (after `tl-prepare`). The margin pass ran none of them.
   An `auto` inline-block stayed `auto`, so `rd-is-inline-block` refused
   it. Flex items were as wide as their container, grid items had no
   area, and a table had no grid.
3. PAINT INPUTS. `ep-paint-inputs` passes empty `attrs` and `text`.
   `fp-build` reads an element's attributes (`fc-type`) and tag name
   (`fc-tag`) for every box, so a running element holding an `<input>`,
   a `<textarea>` or a table indexed an empty arena, and the render
   failed.
4. PSEUDO-ELEMENTS. `mg-clone-generated` cloned a `::before`/`::after`'s
   content nodes only. D1235 gave each pseudo-element its own detached
   node (the wrapper, `pg-wrappers`), which holds its declarations. The
   clone had none, so its box took the sentinel `bx-before` and no style:
   no width, padding, margin or font size.

### 45.3 The fix (kin only, nome.margin)

- `mg-place-inline-blocks` follows the flow's order: the pictures, then
  `rd-inline-blocks` (each inline-block laid out by `rd-ib-layout` and
  placed with its contents), then the pictures on the inline-blocks' own
  lines (`rd-place-atomics-from`). It uses no windows, because a margin
  box never breaks.
- `tl-prepare` runs after the facts, as in the flow's prelude. After the
  second text pass (at the widths the boxes were given), where a margin
  box holds a table or a box whose widths the prelude writes
  (`mg-any-shrinks`: a flex or grid container, or an atomic inline with
  contents and an `auto` width), the pass fills the intrinsic widths, runs
  `lo-grid-columns`, then `mg-widths` once (flex, grid, grid-flex, shrink,
  tables). The text pass then runs again while a shrink moves, four times
  at most, as projloop's loop does. `mg-widths` runs once because the grid
  sizing writes implicit tracks into `gridcols`: a version that ran it on
  every pass hung in `gt-size`. With no such box nothing changes, so the
  side edges are still placed from the first pass's intrinsic widths.
- `ep-tagged-paint-inputs` gets the margin document's `attrs`, `text`,
  faces and a scratch tag arena (`st-build` writes there only when tagging
  is on, and the margin boxes' tags are not kept, as before).
- `mg-clone-generated` clones a pseudo-element's wrapper
  (`mg-orig-wrapper`) with `mg-clone`'s new mode 2: detached, its parent
  the clone, and its own rows (the pseudo-element's declarations). Its
  children are the content clones, as in the document. The clone's
  `pg-wrappers` cell names it, so `bt-build` gives the box its style, and
  `pairs` carries its font size and lengths.
- `mg-float-bands` also places the inline-blocks before it bands, so a
  float in an inline-block in a running element shortens that box's lines
  (D1979's rule, which the flow applies with `rd-root-bands`).

Every value in the table's flow column is now the margin box's too. No
host code changed.

### 45.4 Rows, mutants, gates

Engine rows (real face, the D1979 block): "D1985 an inline-block in a
running element is drawn with its contents" (`0 0 5 5 | 0 0 5 5 | 0 0 13`,
the body's `y` first); "D1985 inline-flex, inline-grid and inline tables
... block tables and flex containers" (`0 0 5 11 | 0 0 5 5 | 0 0 5 25 |
0 0 8 21 | 0 3 15 | 0 0 5`); "D1985 form controls in a running element
are drawn" (`0 0 9 | 0 0 8 | 0 0`); "D1985 a running element's ::before
keeps its own style" (`0 0 50 | 0 50 56 | 0 50 56`); "D1985 a float in a
running element's inline-block shortens its lines" (`0 70 70 70 0`).

Mutants, each baked into a snapshot and run remotely (`engine`):

| Mutant | Result | Run | What caught it |
|---|---|---|---|
| `mg-place-inline-blocks` places no inline-block (`got` 0) | RED | 52771913298 | all five D1985 rows |
| the widths step never runs (`(and (< tables 0) ...)`) | RED | 52772238372 | the inline-block row (shrink-to-fit, button), the flex/grid/table row (inline flex and grids, tables `error`), the `::before` padding case |
| the paint inputs given empty `attrs`/`text` again | RED | 52772561997 | the table row and the form-control row (`error`) |
| no pseudo-element wrapper cloned (`mg-orig-wrapper` -1) | RED | 52772993251 | the `::before` row, `0 0 6` three times |
| `mg-float-bands` places no inline-block | RED | 52773325503 | the float row, `0 0 0 0 0` |
| `mg-widths` without `rd-shrink-inline-blocks` | RED | 52773624046 | the inline-block row (shrink-to-fit, button), the auto inline-grid `0 0 0 0`, the `::before` padding case |

Gates: run 52770534091 (base a9940ea02). These PASS: `engine`,
`unit`, `identity`, `limits`, `running`, `pagebox`, `inlinebox`,
`linebox`, `floats`, `harnesses`, all 8 `eagerwin:--loop` groups,
`bg-stream` (what `bb ci reach` names for nome.margin), `driver`,
`check`, `fragassert`, `tables`, `flexline`, `gridplace`,
`driverboxtree`, `driverrows` and `wpt`. The inventory has 1915 inputs,
0 changed, and the four hosts agree
([summary](data/d1985/inventory-summary.json)). No tracked input has an
inline-block, a flex, grid or table container, a form control, or a
styled pseudo-element in a running element, so no expectation moved.
Locally: `bb running` (20440 of 20440), `bb limits`, `bb unit` (1,951
laws a language), `bb api-diff`, `seams`, `release-check`,
`docs --lint`, `gen kin/hello.kin` and `tables`.

### 45.5 D1979's bench cost (D1986)

D1979 added a box scan to every round (`rd-root-bands`, round.kin, called
from projloop) and one to every margin pass (`mg-float-bands`). Without a
float in a held box, each scan finds nothing and lays nothing out. I
measured instructions retired (`/usr/bin/time -l`) for the Go one-process
harness (`bench/path10x/smalldocsgo.go`) built from three trees: d35404d87
(D1979's parent), a9940ea02 (main), and D1985. The work was
`benchbook.py 24` (192 pages) and 200 `smalldoc.py` documents (208
pages). Runs were interleaved: 10 a tree for the first two, 5 for D1985.

| Tree | Book min / median (G) | 200 small docs min / median (G) |
|---|---|---|
| d35404d87 | 16.727 / 16.747 | 23.885 / 23.905 |
| a9940ea02 (D1979) | 16.748 / 16.759 (+0.13% / +0.07%) | 23.883 / 23.895 (-0.01% / -0.04%) |
| D1985 | 16.761 / 16.764 (+0.08% / +0.03% on main) | 23.899 / 23.908 (+0.07% / +0.05% on main) |

Every difference is under the 0.5% noise bound, so the scan was not made
cheaper. The three trees give the same page counts and output byte totals
(192 pages, 1,665,895 bytes; 208 pages, 4,409,148 bytes). A run's spread
is about 0.3% (book 16.727-16.801 G on d35404d87), wider than any
difference between the trees.

### 45.6 Left

- A `<textarea>` in a running element sits about 6px lower against the
  line's baseline than in the flow (its UA padding and border; with
  `padding: 0; border: 0` they agree within 1px). Before this change the
  render failed. Untraced.
- The margin pass still has no writing-mode table (`wmd` empty): an
  orthogonal inline-block in a running element is laid out in the pass's
  mode. Not exercised.
- An absolutely positioned box inside a running element is not
  positioned. In `<div style="position:relative;height:20px">x<span
  style="position:absolute;left:50px;top:0">a</span></div>`, the flow draws
  `a` at 50px and the margin box draws it at its static position, 5px. The
  margin pass has no `rd-statics`/`rd-absolute` step. This is the same
  class as (v), but for out-of-flow boxes, and it is not fixed here.

## 46. Escaped names: a sheet is parsed unescaped (D1983)

§44.2 found 20586's `.toc a::\61 fter { content: leader(...)
target-counter(...) }` ignored by the whole render. css-syntax-3 4.3.7
and 4.3.11 say an ident's value is its unescaped name: `\61 ` is `a` and
eats the one space after it, so `::\61 fter` is `::after`.

### 46.1 What compared the source bytes

Each claim here was checked on main (d35404d87) with an engine row (below)
before the fix.

Wrong on main, because they compared the source bytes:

- Pseudo-class and pseudo-element names. `name-is` in `nome.selectors`
  reads `pseudo-code`, `element-code`, `footnote-element-code` and
  `placeholder`. `:\66 irst-child`, `::\6d arker` and `:\62 efore` all
  failed.
- Keywords inside a selector function, such as `:nth-child(\6f dd)`.
- The attribute selector's case flag, `[a=b \69]` (`attr-flag`).
- Keyword values in the value parsers. `color: \72 ed`, `float: \6c eft`,
  `position: ab\solute` and `size: A5 \6c andscape` all failed.
- Function names and units: `\72 gb(`, `7\70 x`.
- The census. It reads the computed values, so `float: \6c eft` was no
  float to it. It also reads the `@page` prelude in the sheet's source
  (`ew-page-lr` and `ew-page-sides` over the host's copy), so
  `@page :\6c eft` was no side.

Already decoded on main, and unchanged:

- Property names and custom property names.
- At-rule names (`@\6d edia`, `@\70 age`) and media types.
- `@page`'s `:first` (the `pagesel` matching).
- Type, class, id and attribute names. Since D556 `text-matches` decodes
  them as it compares.
- `!important`.
- SVG's paint keywords (`fill: \72 ed`).

### 46.2 The fix: one rewrite before the parse

Fixing each reader one at a time would have meant changing hundreds of
keyword comparisons. Instead, `css-canon` (`nome.csstokens`) rewrites the
sheet before it is tokenized for good:

- Each name token's decodable escapes become UTF-8. A name token is an
  ident, a function name, an at-keyword, a hash or a unit.
- Every other byte is copied as written.
- A sheet with no backslash is answered after one scan, and its bytes are
  kept as they are.

It runs in `rb-parse` and `rb-style-body`, which every HTML sheet and
`style` attribute goes through. That covers the UA sheet cache, whose
sheets hold no backslash. It also runs in `ss-build-into`, the SVG
image's own cascade, through `ss-canon`.

An escape stays as written when decoding it would change the tokens:

- A code point that is not a name code point (`\3a`, `\ `).
- A first code point that would not start an ident (`.\31 0` is the class
  `10`). A `-` written first also stays.
- After a leading `-`, a code point that would not start an ident (`-\31`).
  `-\2d >` also stays, because `-->` would be a CDC.
- In a unit whose first code point is `e`, anything that would read as an
  exponent (`1\65 3` and `1e\33` are dimensions; `1e3` is a number).
- Strings and urls, which `text-decode` decodes where they are read.

A hex escape that stays without its white space gets one before a decoded
hex digit, so `\3a\62` becomes `\3a b` and not `\3ab`. The laws check that
the rewrite changes no token: the same kinds and the same decoded text on
inputs built to break each rule (`nome.csscanontest`).

### 46.3 The census and EW2's byte screen

- The census reads `Document.sheets[].Src`, which is the rewritten sheet,
  and the cascade's computed values. On main, 20586 was admitted with a
  skeleton reason of 0. Its plain `::after` copy had `er-forward` in its
  skeleton (4). After the fix both have 4 (`kin/scripts/eagerwin.go`'s
  census over the two). The engine rows check the same thing for a
  pseudo-element's page reference, an `@page :\6c eft` and an escaped
  float keyword.
- EW2's byte screen does not decode. It refuses any backslash
  (`pl-tags`'s `\`), so it never admits a name that the parser reads
  differently. A pulltest law pins this: an escaped `f\6c oat` is refused.
- 20586's `fixed` row still passes (`eagerwin:--fuzz`). Its production
  route now declines in the census.

### 46.4 Rows, mutants, gates

The engine rows `D1983`:

- 21 property, pseudo and selector cases, and a `style` attribute's
  keyword. Each one compares the escaped spelling with the plain one,
  after first checking that the plain one styles at all.
- 3 page-size cases.
- 4 SVG cases: inline, and an SVG image.
- 3 census cases.

That is 63 checks.

Mutants, each turned RED:

- `rb-parse` skipping the rewrite: 21 rows (52765041790).
- `rb-style-body` skipping it: the two style attribute rows (52765340581).
- `ss-canon` disabled: the two SVG image rows (52768836225). Before those
  rows were added, this mutant survived run 52765635257, because inline
  SVG's `<style>` and `style` are HTML sheets.
- `canon-keep`'s first-code-point rule, its exponent rule and the
  separator: each fails the csscanontest laws.
- `pl-tags`'s `\`: fails the pulltest law.

One mutant survived: `canon-keep`'s rule that a `-` stays in the first two
places. It was redundant, because the first-code-point and after-a-`-`
rules already cover it, so the rule was removed.

The inventory has no change: 1,915 inputs are byte-identical on all four
hosts. No tracked input escapes a name the readers compared, and no WPT
selectors or css-syntax case in the tree exercises it.

## 47. A running element's positioned boxes, border-box heights and writing modes (D1987, D1988, D1989)

Parking lot (w), what §45.6 left. The repro is §45.1's, with the running
element in a 300px `@bottom-left` box (`vertical-align: top`, its top at
40px of the 100px medium, so the glyph y's are positive) and each case
also in the body, in a 300x60px positioned div. The margin box should
give the body's glyph places, 40px lower. On main (3a9c5e086), every host
(the margin pass is kin):

| Case in the running element | Body (x,y of each run after the body's `y`) | Main's margin box |
|---|---|---|
| `x<span abs right:0;bottom:0>a</span>` | 0,9 294,57 | 0,49 5,49 (inline after `x`) |
| abs in a 20px-margin, 5px-padded, 3px-bordered relative div | 28,17 281,38 | 28,57 33,57 |
| abs in a relative inline-block / in a relative inline | 35,11 / 15,9 | 11,49 / 16,49 |
| an abs box in an abs box | 30,9 60,29 | 0,61 0,49 (stacked blocks) |
| fixed and abs in a relative div shifted 20,5 | (fixed: the page area's) | 0,49 5,49 11,49 |
| relative span shifted 50,3 | 55,12 | 5,49 |
| auto-width abs at `left:250px`, 15 words | eight lines at 250 | two lines from 5 |
| `x<textarea>t</textarea>` / with `padding:10px;border:0` | `x` at 30 / 30 | 76 / 90 (36 and 50 + 40) |
| 30px `border-box` div with 10px padding, then `z` | `z` at 39 | 99 |
| `vertical-rl` inline-block `auto` / 20px; `vertical-lr` 20px | 17,9 17,26 / 29,9 29,21 / 17,9 41,21 | 0,49 5,49 31,49 (one horizontal line) each |
| horizontal inline-block in a `vertical-rl` div | 24,9 | 0,49 11,49 |

### 47.1 The spec reading (D1987)

css-gcpm-3 1.2 says nothing of a running element's positioned boxes, and
css-page-3 nothing of absolute or fixed boxes in a margin box (3.1: `position`
does not apply to the margin boxes themselves). 4.2 makes a margin box a
block container whose content is laid out normally; CSS 2.1 10.1 then makes
an absolute box's containing block its nearest positioned ancestor, else the
initial containing block. The initial containing block is the first page
area (css-page-3 3), which is the flow's box tree's; a box in a running
element placed there would be drawn from the margin box over the page's
content, and on the first page's coordinates on every page. So nome takes
the MARGIN BOX's padding box as the containing block where no box of the
running element is positioned, the margin box being its copy's whole
world; and the same for `position: fixed` whatever is positioned between
(the viewport in paged media is the page, 9.6.1 repeats a fixed box on every
page, and a running element's copy already is on every page that names it).
SPEC.md said nothing; it now says this (running elements, after the named
strings).

### 47.2 The causes

1. `mg-clone-rows` gave EVERY clone the initial `position` -- meant for the
   running element's own `running()`, which took it to the margin. Every
   absolute, fixed and relative box in a running element was static, so an
   inline at its static place.
2. The margin pass had no positioning step: no `rd-statics`, no
   `rd-absolute`, no 9.4.3 shift, and no `pj-abs-widths` before the lines
   are broken (an `auto`-width absolute box broke at its parent's width).
3. (D1988) It never ran the flow prelude's `bm-resolve-blocks`, which takes
   a `box-sizing: border-box` block size to its content box. HTML's UA sheet
   makes a `<textarea>` `border-box` (`input:not([type=image i]), textarea`)
   and the form sheet gives it `height: 30px`, so in the margin box its
   content box was 30px and its border box 36px. Its baseline is its bottom
   margin edge (`overflow: hidden`, CSS 2.1 10.8.1), so the line's sat 6px
   lower -- `padding: 0; border: 0` hid it, the edges being what the
   conversion takes off. Any `border-box` height in a running element was
   its content's.
4. (D1989) It passed an empty writing-mode table (`wmd`) to every step and
   ran no orthogonal sizing (`rd-ortho-widths`, `rd-ortho-turn`), so every
   box was laid out horizontally.

### 47.3 The fix (kin only, nome.margin; projloop passes `wmd`)

- `mg-clone-rows` resets `position` only on the running element's clone
  (`c` its `top`).
- `mg-oof-rows`: the margin document's positioned rows, each margin box a
  containing block (`posn` 1), each fixed row moved into the absolute rows
  with its margin box as its containing block (`po-container` reads a `posn`
  of -2 - box), in tree order.
- `mg-position`, after the inline-blocks are placed: `rd-statics`, then
  `rd-absolute-range` with the flow rows taken into each margin box's own
  frame (each margin box's fragment tree is its own, so `rd-cb-origin`
  carries a containing block to the margin box, not the page area), the
  inline containing blocks' rectangles (`ir-cb-rects`, from the last text
  pass's stats, `tp-text-pass-inc`), the placements put back by the margin
  box's place, the atomics on the positioned boxes' lines, then
  `rd-rel-percent` and `rd-place-shift`. The last layout now starts from
  empty fragment arenas, so a box's first fragment (`rd-first-ix`) is that
  layout's, not the content-height pass's. Nothing is read where no box is
  positioned.
- `rd-abs-widths` before the second text pass, against the same rows.
- (D1988) `bm-resolve-blocks` on each box under a margin box, before
  `tl-prepare` as in the flow's prelude. A percentage height there still
  resolves against `auto` (the margin box's height is placed later).
- (D1989) `mwmd`, the margin document's writing-mode table: each clone's
  cells the original's (`pairs`), a margin box and the root nought
  (horizontal, `ltr`, as before). `mg-pass`, `mg-held-pass`, `mg-pass-run`,
  `mg-pass-window` and `mg-boxes` take the document's `wmd`. After the second
  text pass, where a box is an orthogonal flow root, `rd-ortho-widths` (the
  page area's block size available, the initial containing block's,
  css-writing-modes-4 7.3), the text pass again where it wrote, and
  `rd-ortho-turn`; the shrink loop turns them too, as the flow's does.

No host code changed.

### 47.4 Rows, mutants, gates

Engine rows (real face, after D1985's): "D1987 an absolutely positioned box
in a running element is placed in its containing block ..." (`0,19 0,49
294,97 | 0,19 28,57 281,78 | 0,19 0,49 5,49 35,51 | 0,19 0,49 5,49 15,49 |
0,19 30,49 60,69`); "D1987 a running element's fixed and relative boxes; an
auto-width absolute or fixed box's lines" (`0,19 20,54 30,49 50,54 | 0,19
0,49 55,52 | 8 8`); "D1988 a border-box height in a running element"
(`0,19 0,70 8,55 | 0,19 0,70 15,62 | 0,19 10,59 0,79`); "D1989 vertical
and orthogonal boxes in a running element" (`0,19 0,66 17,49 17,66 | 0,19
0,60 29,49 29,61 29,60 | 0,19 0,60 17,49 41,61 29,60 | 0,19 0,49 24,49`).
Each is the body's value 40px lower (the fixed box's lines are the margin
box's 50px, by §47.1's reading).

Mutants, each in a worktree of its own and run remotely (`engine:D198`):

| Mutant | Run | What caught it |
|---|---|---|
| `position` reset on every clone again | 52786682539 | both D1987 rows |
| the oof placements not put back by the margin box's place | 52786842191 | both D1987 rows (every y 40px high) |
| fixed rows not moved to the margin box | 52786985090 | the fixed/relative row |
| no `rd-abs-widths` | 52787131502 | the lines, `2 2` |
| no `bm-resolve-blocks` | 52790383541 | D1988: 76, 90, 99 (main's) |
| `mwmd` modes left nought | 52787942584 | D1989 |
| no orthogonal sizing | 52788399109 | D1989's `auto` case (`0,49 5,49`) and the horizontal-in-vertical case |
| the last layout's fragment arenas not emptied | 52788867983 | `bottom:0` read the content-height pass's fragment (294,49) |
| no `ir-cb-rects` | 52789466243 | the inline containing block (10,49) |

Nine of nine RED. Gates: run 52789437372 (base 0a8427ce8, main after D1983,
this change rebased onto it): `engine`, `unit`, `identity`, `limits`,
`running`, `pagebox`, `inlinebox`, `linebox`, `positioned`, `floats`,
`harnesses`, all 8 `eagerwin:--loop` groups, `driver`, `check`, `bg-stream`
(what `bb ci reach` names), `fragassert`, `driverboxtree`, `driverrows` PASS;
the inventory 1915 inputs, 0 changed, the four hosts agree
([summary](data/d1987/inventory-summary.json)); run 52786522858 on the
pre-rebase base 3a9c5e086 the same. No tracked input has a positioned,
`border-box` or vertical box in a running element. Locally: `bb running`
(20440 of 20440), `bb limits`, `bb unit` (1,951 laws a language), `bb
api-diff`, `seams`, `release-check`, `docs --lint`, `gen kin/hello.kin`,
`tables`, `research-index`.

### 47.5 Left

- A percentage height in a running element resolves against `auto`; the
  margin box's height (definite for a top or bottom box) is placed after
  the step that would resolve it.
- `position: sticky` in a running element is a containing block and no
  more (the flow's `sp-resolve` is not run; with no scrolling it moves
  nothing in print).

## 48. Escaped Prince names and media queries; a pinned paragraph's page is no cut (D1990, D1991)

The parking lot's (x) and (u).

### 48.1 (x): what D1983's canonicalisation left (D1990)

Each claim was checked with an engine row on main (0a8427ce8) before any
change. Each row compares the escaped spelling with the plain one, after
first checking that the plain one has an effect.

Already right on main, so no change was needed:

- Prince property names, keywords and the role-map name, escaped or not.
  `pc-prepare` runs before `css-canon`, but its matches decode as they
  compare (`pc-same` reads `name-cp`). So `m\61 rgin-inside`,
  `prince-column-f\6f otnote`, `-prince-pdf-r\6f le-map`, `@\70 rince-pdf`
  and an escaped name in a `style` attribute or a fetched sheet were all
  rewritten.
- Media queries held outside a sheet's rules. That covers `<style media>`,
  `<link media>` and `@import url() ...`, which are tokenized on their own
  by `rp-media` and never canonicalised, and `@media` inside the sheet.
  `parse-media` and `matches` compare decoded names, so these all match:
  `\70 rint`, `(m\69n-width:1px)`, `\6e ot screen`, `print \61 nd (...)`
  and the unit `1\70 x`. The parking lot's "unchecked" is now checked.

Wrong on main:

- A role map's type. `-prince-pdf-role-map: aside N\6f te` gave no role.
  `role-map` reads the type with `xn-role-named` on the source bytes, so
  `N\6f te` was no structure type.

THE FIX: `rb-prince` (`nome.resolvesheet`) canonicalises the sheet
(`css-canon`) before `pc-prepare` in both of its doors, `rb-build` and
`rb-style-attr`. The rewrite therefore reads what every reader after it
reads. A sheet without a backslash costs one scan and reaches `pc-prepare`
as its own bytes, so every unescaped sheet is byte-identical. A `style`
attribute holds no role map, so the canonicalisation in `rb-style-attr`
shows in no row. It is kept so that both doors read the same text.

Engine rows `D1990`: 18 cases, 36 checks. Eight are Prince cases: a
property, a property with a backslash before a non-hex character, a
keyword, a `style` attribute, a fetched sheet, the role map's key, its
type and its name, and `@prince-pdf` reaching the catalog. Nine are media
cases: `<style media>` type, feature, `not` and `and`; `<link media>`;
`@import`'s type and feature; and `@media`'s feature and unit.

### 48.2 (u): seed 60103 (D1991)

Minimized by hand to five units (fuzzdoc's u247 to u251) under its named
pages. The units are `class='a'`, which is `@page app` with
`margin-bottom: 23mm`. u249 holds a 110 mm `float: right`. u250 is
`break-inside: avoid-page`. The 1-page windows fail from `--units 252` on.
A window can only show the failure where earlier pages give it a cut
before u250's page.

THE WHOLE RENDER'S PARAGRAPH IS PINNED. The trace through the round loop's
`tbands`, `tread` and `next` on the frame path went like this:

- Round 1 has no rows. u250 is 8 lines at full width and fits the float's
  page, so the rows derived from its placement narrow it.
- Round 2 reads those rows. u250 is 12 narrow lines and does not fit. Its
  avoid moves it to the next page, which has no float, so it gives no
  rows.
- Round 3 is round 1 again, with rows from a slightly different place.
- Round 4 is a cycle, and D1069 pins u250 to the union of its rows.

`next` then equals `tbands`, so the round is settled, with u250 laid out
narrow on a page that holds no float. The 1-page window that starts at
u250's page lays it out without that history, at full width. Its bytes
differ, and the token cannot see why: no float is live at the edge.

Neither layout is wrong under SPEC 2.2.1. The pin is the round loop's
tie-break. A window has to give the whole render's tie-break, and it can
only do that when it holds the page the pinned rows came from.

THE FIX, a token decline (kin, `nome.projloop` and `nome.pull`): in a block
window, `pj-unsettled-cuts` compares two sets of rows for each paragraph
named in either one, as a set of rows:

- the rows the settled round was laid out against (`tbands`);
- the rows its placements give (`bands`).

They differ only for a pinned paragraph, or for one that D1742 settled
on `tread` in flow 0's page-local fit. Every page such a paragraph is
placed on gets `pl-token-unsettled`, which marks the page as
`pl-token-ahead` does: no edge and no cut inside. The window cuts
elsewhere and holds the page before it. A window with no float has no
rows, so the check costs nothing there. No whole render changes.

Seed 60103 at 307 units now gives 1- and 2-page windows of 74 and 54,
both equal, and the production route equal. On 0a8427ce8 it gave 75 and
54, and both were unequal: since D1983, the 2-page windows fail too,
which D1981's run had seen equal. At 252 units it now gives 63 and 46,
both equal, where before it gave 64 and 46, both unequal.
`kin/scripts/fuzz-known.txt`: the `repro` row became `fixed 60103 --units
252 --only named,floats,breaks`.

### 48.3 Mutants, gates, inventory, hunt

Each mutant was baked into a snapshot of the rebased branch and run
remotely:

| Mutant | Result | Run | What caught it |
|---|---|---|---|
| `pj-unsettled-cuts` given no rows (never marks) | RED | 52803495808 | the `fixed` row 60103: go and rust, loop1 and loop2 |
| `pl-token-unsettled` marks nothing | RED | 52800295295 | the same `fixed` row |
| `rb-prince` never canonicalises | RED | 52800296256 | engine `D1990 prince-compat: a role map's escaped type` |

A first form of the first mutant, which passed `tbands` twice, was
refused by Rust (E0499, run 52800296890) and is not counted. Nothing
discriminates the canonicalisation in `rb-style-attr` (§48.1).

GATES. Run 52799138355 was on the branch rebased onto 73e2acf8e. These all
passed: `engine`, `unit`, `identity`, `limits`, `cssparse`, `cascade`,
`computed`, `selectors`, `harnesses`, `driver`, `check`, `fragassert`,
`bg-stream`, all 8 `eagerwin:--loop` groups, `eagerwin:--fuzz`, `bglazy`
and `wpt`.

The inventory had 1,915 inputs, all byte-identical on the four hosts,
with expect identical ([summary](data/d1991/inventory-summary.json)).
No tracked input pins a paragraph in a block window, and none escapes a
Prince name or a role type.

Locally: `bb limits`, `bb unit` (1,956 laws a language), `bb api-diff`,
`bb cssparse` (234 of 234), `bb eagerwin`, `seams`, `release-check`,
`tables`, `docs --lint` and `gen kin/hello.kin`. The host code is
unchanged. The rule is in kin, so all four hosts take it from gen/.

THE HUNT. `eagerwin:--fuzz:--seeds:1000:--from:70000` was run 52805729159
on the same tree. Of the 1,000 seeds, 207 were windowed, 793 declined and
97 went through EW2's bytes.

There were 0 failures and 0 known.

24 whole renders reached the rounds limit. They are §36.4's budget class
and are not judged.

By shape, as seeds and how many of them were windowed:

| Shape | Seeds | Windowed |
|---|---|---|
| div | 307 | 87 |
| ledger | 197 | 0 |
| main | 73 | 25 |
| ol | 110 | 25 |
| p | 108 | 40 |
| section | 98 | 30 |
| table | 107 | 0 |

## 49. The frame path's later relaxations and a paragraph pushed whole by its widows (D1993, D1994, D1995)

Parking lot (r)'s two leftovers from D1975 and D1976 (§42.6-42.8). Both are
whole renders where the frame path (flow 1: the document with
`@page nome-flows {} :root { page: nome-flows }`, D1917's differential) and
the page-local fit (flow 0) differ, and flow 1 is wrong. The measurements
use a scratch harness over the generated Go (each document rendered on both
flows with `Project` for rounds, pins and relaxations and `Render` for the
bytes) at `sliceMedium` (40800 x 52800 LU). The sweep is seeds 10700-10900,
each written four ways (`fuzzdoc.py SEED`, `--units 136`, and both again
with `--only strings,floats,breaks,margins`), each rendered in the bundled
serif and with every `serif` swapped for `@font-face` InvoiceSerif: 1,608
renders a build.

### 49.1 10894 and 10787: which later paragraphs a relaxation moved

Instrumented, 10894's minimized document (`--units 79 --only
strings,headings,floats,float-inline,media`) cycles on flow 1 between rounds
5 and 6. Nine paragraphs have float rows that differ across the cycle, and
D1916's rule relaxes all nine. Flow 0 relaxes the first (336) only. The
first paragraph's start is the same in both members (page 12, 34622 LU).
Every later one starts lower in one member than in the other, on the same
page: 398 at page 14, 32840 against 29570; 403 at page 15, 2630 against 0;
and so on to 480 at page 18. The first relaxation moved them. css-break-3
§4.4 drops rule 3 only where no break satisfies it, so those eight were not
owed. With them dropped, page 18 drew a line more than flow 0.

The same trace on driver's `threads-doc.py --text 200` (the document D1975's
one-relaxation-a-step rule took from 7 rounds to 15) shows why "the first
only" is wrong there. Its cycle relaxes 1034, 2064 and 3094, on pages 15, 31
and 47. Each cycle is its paragraph's own (it is pushed whole one round and
not the next), and pages 17-30 and 33-46 are laid out the same in both
members. Starting position is not the test either, because each of the three
moves itself (page 15 against page 16, block 0).

THE RULE (D1993). A later paragraph is relaxed in the same step only where a
page lies after the last relaxed paragraph's last page and before its own
first page, and that page is laid out the same in every round of the cycle.
The frame path lays out pages in order, and the break at that page's end is
a function of that page. So the layout after it, and the later paragraph's
cycle, cannot follow from the earlier relaxation. A paragraph with no such
page is neither relaxed nor pinned in this step (D1975 already pins none
after a relaxation). It is judged again if its cycle comes back. In 10894
the eight never come back: flow 1 settles on flow 0's bytes.

The pages are kept as `rd-bands-step-pages` (kin/round.kin) steps the bands:
for each round that reads bands (`next` non-empty), `rd-round-pages` writes
the page count, two hashes per page over its placements' page, box, inline
and block offsets, and the first and last page of each paragraph that `next`
bands. `rd-ph-keep` stores that as round n's, dropping what a restarted band
history (`rd-bands-begin`) numbers again. `rd-ph-apart` answers the
question. The fragment index is left out of the hash because it shifts when
a paragraph before has one fragment more: with it, `threads-doc`'s pages
never matched and the document ran to the limit (mutant M5). A collision
calls two pages the same, which gives D1916's answer (relax), so a hash
error leans toward the old behaviour. A round whose pages were not kept
(`rd-bands-step-x`, the old entry, which `bandcycletest` still uses) also
gives D1916's answer.

| Document | Flow 1 relaxed, main -> D1993 | Rounds (flow 1) | Flows equal |
|---|---|---|---|
| 10894 minimized (serif) | 9 -> 1 | 10 -> 9 | false -> true |
| 10787 minimized (`--units 118 --only sides,target-text,floats,tables,hidden`, InvoiceSerif) | 13 -> 1 | 8 -> 10 | false -> true |
| 10787 `--units 136` (InvoiceSerif, sweep) | 20 -> 1 | 8 -> 10 | false -> true |
| full 10894 `--units 136` (serif), `NOME_LIMIT_ROUNDS=40` | 16 -> 1 | 12 -> 12 | false -> true |
| 10853 `--units 136`, `NOME_LIMIT_ROUNDS=40` | 8 -> 1 | 10 -> 10 | true -> true |
| `threads-doc.py --text 200` (both flows) | 3 -> 3 | 7 -> 7 | unchanged |

THE RENDERS AT THE ROUNDS LIMIT. The sweep's 31 renders that reach the
default limit (8) reach it on both builds. Rendered again at
`NOME_LIMIT_ROUNDS=40`, on main 7 of them settle with the flows' bytes
different: 10764 (two), 10787 whole, 10853 whole (two faces), and full 10894
(two). Flow 1 relaxes 11 to 37 paragraphs in each. With D1993 all 31 settle
on flow 0's bytes, and flow 1 relaxes 1 or 2 in each. Three of them change
round count: 10764 22 -> 21 and 12 -> 11, and 10787 whole 10 -> 12.

ROUNDS. `threads-doc --text 200` stays at 7 rounds on both flows (also under
the driver's stress settings, `imposition: cut`, n-up 1), with the same three
relaxations in one step. Over the sweep, D1993 alone changed one render's
bytes (10787 `--units 136` InvoiceSerif, fixed) and no render's round count
except that one (8 -> 10). The two extra rounds are 10787's deferred cycle.

### 49.2 10819: a paragraph pushed whole by its widows

10819 (`--units 81 --only strings,headings,floats,widows`, InvoiceSerif):
the last unit (`u80`, `orphans: 3; widows: 3`) follows a block whose left
float ends near the page's foot. Round one breaks it with no bands, at full
width: five lines. Three fit, 3|2 is refused, and the block layout moves it
whole (D1017). On the next page no float is beside it, so its derived rows
are none, which are the rows it was broken with. That is a fixpoint, and
the frame path settles there in 5 rounds. Flow 0's page-local fit lays it
out beside the float on the first page: two narrowed lines and a full one,
then three on the next page. That is 3|3, both rules met, and it is the
later break, so it is the one §4.4 wants. Flow 1 was wrong.

THE PROBE (D1994). D1967's widow probe (`rd-widow-probes`) moves the break
of a SPLIT paragraph at a fixpoint. `rd-push-probe-rows` takes the case where
nothing of the paragraph is on the earlier page. It applies to a paragraph
that meets all of these:

- its first placement is at its page's top (block 0, page > 0);
- `orphans` or `widows` is above one;
- it is not yet probed and has no rows of its own (no float or frame beside
  it where it is);
- its previous sibling is in normal flow and its last placement is complete
  on the page before.

For such a paragraph the probe reads the rows it would get at the block
offset where that sibling ended (the sibling's border box end plus the
collapsed margins between them). It reads them through the same per-page
float reading as a real placement (`rd-para-bands-on`, which
`rd-para-bands-at` now calls with the placement's own page and offset). The
next round breaks the paragraph against those rows. If its take there is
refused again, it moves whole again, its rows are none again, and the loop
settles where it was. So the answer stays a fixpoint of the round map. The
probe shares D1967's one probe a run (`probed`), and the rounds limit counts
from it (`probe-base`).

The first version probed every page-top paragraph that met those conditions.
It fixed 10819 and changed no other render's bytes. But about a hundred of
the 1,608 sweep renders spent one to four more rounds (10757 4 -> 8 on both
flows), because their probes were refused again. Two filters (D1995) bring
that down to six renders:

- WIDOWS ONLY: at the present lines, as many as fit at the probed offset
  (`bl-lines-fit` on the page's room) must meet `orphans` and leave fewer
  than `widows`. Lines narrowed beside a float are more lines in the same
  room, so they can meet `widows` but never `orphans`. A paragraph that fits
  whole, or that its orphans refuse, was not pushed by its widows.
- THE FRAME PATH ONLY: flow 0's page-local fit already lays the paragraph out
  against the floats of the page that refuses it. On the sweep the probe
  never changed a flow 0 byte, and it only cost flow 0 rounds.

Final sweep (main 73e2acf8e against the branch, 1,608 renders):

- Flow 0's bytes and rounds are unchanged everywhere.
- Flow 1's bytes change on three renders, each now flow 0's: 10787 `--units
  136` InvoiceSerif (D1993), and 10819 whole and `--units 136` InvoiceSerif
  (D1994).
- Flow 1 spends more rounds on seven renders: 10787's above, and six wasted
  probes (10715 `--only` x2 8 -> 10, 10784 `--only` x2 4 -> 6 and 6 -> 8,
  10729 6 -> 7, 10717 whole serif 6 -> 7). None reaches the limit.
- Flows equal: 1,570 -> 1,573. Rounds-limit failures: 31 -> 31, the same
  renders (§36.4's budget class).

10819's minimized document settles in 7 rounds on flow 1 (5 on main), on
flow 0's bytes. The rest of the sweep's 10819 variants: `--units 136 --only
...` and the whole `--only ...` InvoiceSerif renders still differ, and they
differed on main. They are not this probe's case.

Time, under the machine's load (user seconds, three runs each, both flows,
`Project` and `Render`): a 351-page sweep document 6.82/6.86/6.73 main
against 6.83/6.89/6.87 branch, and a smaller float document 0.60/0.60/0.56
against 0.59/0.60/0.58. That is within noise. A round with no bands records
nothing.

### 49.3 Rows, mutants, gates

Engine rows (docs/research/data/d1993, each rendered on both flows): "D1993
... (fuzz 10894, the frame path)" `pins 0 relaxed 1 equal true` (main
`relaxed 9 equal false`); "... (fuzz 10787, InvoiceSerif)" `pins 0 relaxed
1 equal true` (main `relaxed 13 equal false`); "... (control: threads-doc
--text 200, three cycles in one step)" `rounds 7 pins 0 relaxed 3`; "D1994
... (fuzz 10819, InvoiceSerif)" `pins 0 relaxed 0 equal true` (main `equal
false`). Unit law `test-a-later-paragraph-is-relaxed-only-past-a-page-the-same-in-every-member`
(bandcycletest): two paragraphs flip on pages 0 and 2. Both are relaxed when
page 1 is the same in both members. Only the first is relaxed, and the
second is not pinned, when page 1's box moved. No `fuzz-known.txt` rows, for
§42.9's reason: the fuzz compares windowed with whole, and these documents'
windows decline or match, so a `fixed` row could not fail. The flows
differential is what reaches them, and the engine rows are that.

Mutants, each in a worktree of its own and run remotely:

| Mutant | Result | Run | What caught it |
|---|---|---|---|
| M1 `rd-ph-apart` never apart (one relaxation a step) | RED | 52809866511 | the control: `threads-doc --text 200` reaches the rounds limit (8) |
| M2 `rd-ph-apart` always apart (D1916's every paragraph) | RED | 52809865221 | engine 10894 `relaxed 9 equal false`, 10787 `relaxed 13 equal false`; unit, the new law |
| M3 the whole push's probe off | RED | 52809864935 | engine 10819 `equal false` |
| M5 the page hash over the fragment index too | RED | 52809867248 | the control reaches the rounds limit (no page matches across members) |

Not guarded by a row: D1995's two filters. They cost rounds and not bytes:
without them the sweep spends up to four more rounds a render, and the bytes
are the same.

Gates: run 52815506113 on the branch rebased onto 03f7758e4 (the base): `engine`, `unit`, `identity`, `limits`, `floats`, `linebox`, `driver` (incl. `threads-doc --text 200`), every `eagerwin:--loop` group, `eagerwin:--fuzz`, `eagerwin:--flows`, `harnesses`, `bg-stream`, `bglazy`, `cascade`, `computed`, `shape`, `pagefloat`, `fragmentainer`, `tables` all PASS; inventory 1915 inputs, 0 changed, the four hosts agree ([summary](data/d1993/inventory-summary.json)). No tracked input has a band cycle with a later relaxation or a widows push beside a float on the frame path. Locally: `bb unit` (1,957 laws a language), `bb limits`, `bb engine D199` (the four rows), `docs --lint`, `research-index`.

### 49.4 Left

- 10853 and the full 10894 still reach the default rounds limit (8) on flow
  1. At 40 rounds they settle in 10 and 12 rounds on flow 0's bytes (§36.4's
  budget class, D1969).
- The sweep's other flow divergences, all on main too: 10718 (whole, both
  faces), 10729 `--only ...` InvoiceSerif, and 10819 `--only ...` InvoiceSerif
  (whole and 136 units). None is classified.
- The whole push's probe takes only a paragraph whose previous sibling ended
  on the page before. A paragraph that is a container's first child (its
  parent starting the page) is not probed.

## 50. Two window-only inequalities: a named string after `<details>` and a paragraph pushed whole (D1996, D1997)

The parking lot's (q)(3) and (d), the two cases a windowed render was
known to differ from the whole one without a decline. Both were the whole
render's bugs. (q)(3) is fixed here. (d) was traced here, and D1994 (§49),
which landed on main while this work was in progress, fixes it: its push
probe is the fix the trace called for.

### 50.1 (q)(3): seed 41578, a named string after `<details>` (D1996)

`41578 --units 146 --only strings,forms`: the page has `@top-left {
content: string(chapter, last) }`, `@top-center { content: string(part,
first-except) }` and `@bottom-left { content: string(sub, start) }`; the
headings set them. u118 ends with `<details open><summary>s</summary>
d</details>` (the `forms` feature), on page 18 of 23.

THE WHOLE RENDER WAS WRONG. From page 18 on, every page's top-left said
`Chapter 139` and its bottom-left `p139`, though chapter 139 is set on
page 22. The windows were wrong too, but only within the window that
held the details, where the late nodes are the window's own: at 2-page
windows page 18 said `Chapter 132`, the last chapter of that window. So
the windows differed from the whole, and the 1-page windows differed
from the 2-page ones.

The cause is D1957's (§35.2) in the margin pass. `mg-assigned-scan` and
`mg-assign-index` put an assignment on the page of "the first box, in box
order, of a node at or after it in document order", reading node order as
document order (css-gcpm-3 1.1.1 assigns where the element's box is first
created, or would have been). `<details>`' user-agent shadow tree
(`sr-ua-details`, D859) is appended after every element, and its boxes are
early in rank order. So for every element before those nodes in node
order, the first box "at or after it" was the details' summary, and its
assignment went to page 18. `last` then named the document's last
chapter there and on every page that took that page's exit value.

THE FIX (kin, nome.margin): an element with a placed box of its own is
assigned on its first box's page, by rank. The walk looks for the
element's own box first and only then for a later node's. The index
keeps each element's own least-ranked box and takes the suffix minimum
only for an element with none (`display: none`, a running element). This
is D1957's `xp-page-index` reading. The `leads` test (`start`,
`first-except`) still compares node order; see 50.3.

41578 at 146 units now gives 22 one-page and 15 two-page windows, all
equal to the whole, and the production route is equal as well. The whole
render changed, and page 19's `first-except` header is now empty, as it
should be on the page where `Part 122` is set: the old windows showed
`1. Part 122` there, because the details' nodes are late in a window too.

Engine rows `D1996 string: an element after a details is assigned on its
own page`. The walk row has one assignment, because the details' late
nodes are table candidates too and only `mg-few` (4) or fewer take the
walk. Its `b` is set five paragraphs after the details, on page 1, so
page 0's `string(hd)` is empty, where the bug gave `b`. The index row has
`a` after the details and five `b`s on page 1, so page 0's `string(hd,
last)` is `a`, where the bug gave `b`. `fuzz-known.txt` gets `fixed 41578 --units 146 --only strings,forms`.

### 50.2 (d): seed 48, a paragraph pushed whole (D1997)

`48 --units 36 --only footnotes,headings,floats,selectors` is A6 with
footnotes and two float classes. It has 5 pages. EW5's loop at 1-page
windows lays out `[0,10)` (cut 0, grow), `[0,25)` (cut at u19, the
carried predecessor of page 3's u20) and `[19,36)`. The 2-page windows
are `[0,32)` cut at u19, then `[19,36)`. Both last windows differ from the
whole on page 3 only.

Page 3 holds u29, a 30% `float: left` unit with notes 4 and 5. Beside it
are u30, then u31: an `h2` and three lines of text at full width. The
whole puts the heading on page 3 and all of u31's text on page 4. The
window puts the heading and two lines of the text on page 3 (the first
narrowed beside the float's last line, the second at full width) and two
on page 4.

THE TRACE (Go, the frame path's rounds, `next` and the placements):

- Round 0 has no rows. The whole's page 3 starts at u24. The rows that
  page 3's float gives are u30 `[0,7980]`, the `h2` `[-3659,4321]` and
  u31's text `[-5902,2078]`. The window's round 0, anchored at u20, gives
  the same three rows.
- Round 1 in the whole reads page 1's and page 2's rows from the 160 mm
  float of u3, and page 3 starts at u19, one unit early. u31's text no
  longer fits on page 3 and moves to page 4, where no float is, so it
  gets no rows.
- Round 2 in the whole starts page 3 at u20 again, as every window does.
  The text has no rows, so it is laid out at full width: 3 lines. The page
  holds 2 of them, and 2|1 is refused by `widows: 2` and 1|2 by `orphans:
  2`, so it is pushed whole again. Its rows are none again, so the round
  is settled (`next` = `tbands`).
- The window's round 1 reads the text's round-0 rows, so its first line
  is narrow: 4 lines, and 2|2 is allowed. It splits, and its placements
  give its rows `[-7618,362]` back. Settled at round 2.

Both are fixpoints of the same round map: neither pins, relaxes or
probes. The whole reaches its fixpoint through round 1's transient page
start, which comes from pages before the window. A window lays its first
page out from its anchor in every round, so it never sees that start.

THE WINDOW'S LAYOUT IS THE RIGHT ONE. On page 3 the text is beside the
float's foot, and 2|2 is allowed there (css-break-3 4.4). The whole's
layout leaves the page's last two lines empty, and it leaves the heading
alone at the page's foot. The whole's fixpoint holds only because a
paragraph pushed whole loses the rows of the page it left, so its next
break is judged at full width. A scratch build that gave u31's text, at
the whole's round 1, the rows it would have at its place on page 3 (the
window's `[-7618,362]`) settled at the window's layout, and its whole
PDF was byte for byte the 1-page windows' PDF.

That is D1967's widow probe (`rd-widow-probes`) extended to a paragraph
pushed whole, and D1994 (§49, on main from fc4c726c9) built it: a
paragraph pushed whole by its widows is probed beside the floats it left
(`rd-push-probe-rows`). On main (3654003bb), 48 at 36 units gives 3
one-page and 3 two-page windows, equal to the whole, and the full seed 48
gives 33 and 20, also equal. On 03f7758e4, before D1994, both were
unequal. With D1994's push probe removed (mutant, 50.4) the `fixed` row
fails again. No decline is needed. Before D1994 there was no narrow
decline to build either. At 1-page windows the cut before page 3 is made
by `[0,25)`, which does not hold u31. No carried state shows the whole's
transient, and no round keeps the full-width lines that a test in the
anchored window would need.

`fuzz-known.txt`: the seed row 48 and its `repro` row become `fixed 48
--units 36 --only footnotes,headings,floats,selectors`.

### 50.3 Mutants, gates, inventory

Each mutant was baked into a snapshot of the branch (on main 3654003bb)
and run remotely:

| Mutant | Result | Run | What caught it |
|---|---|---|---|
| the index's suffix minimum over every element again | RED | 52819974963 | both engine rows `D1996 string:`; the `fixed` row 41578 (go and rust, loop1 and loop2) |
| the walk's own-box test `>=` again | RED | 52829465607 | law `test-an-assignment-is-on-its-own-box-s-page` on go, rust, csharp |
| D1994's push probe removed (`npush` 0) | RED | 52824457100 | the `fixed` row 48 and seed 48 of the fixed set (go and rust, loop1 and loop2) |

The walk mutant SURVIVED the engine rows (runs 52819909380 and
52824088667). A `<details>` makes more late nodes than `mg-few` (4), and
the late nodes are table candidates (`mg-candidates`: every node made
after the sparse index), so a document with a details always takes the
index. The walk keeps D1618's "the same answer" with the index, and the
law checks it directly. The third mutant is D1994's code, run to show
that the 48 row discriminates.

GATES. Run 52824469345 on the branch rebased onto 3654003bb passed
`engine`, `unit`, `identity`, `limits`, `harnesses`, `driver`,
`bg-stream`, all 8 `eagerwin:--loop` groups and `eagerwin:--fuzz` (the
fixed set with the `fixed` rows 41578 and 48). The inventory had 1,915
inputs, all byte-identical on the four hosts, with expect identical
([summary](data/d1996/inventory-summary.json)). No tracked input sets a
named string or a running element after a `<details>`.

Locally on the same tree: `bb limits`, `bb unit` (1,958 laws a language),
`bb api-diff` and `bb eagerwin` passed. The rule is in kin, so all four
hosts take it from gen/.

### 50.4 The hunt

`eagerwin:--fuzz:--seeds:1000:--from:80000` was run 52830286391 on the
branch with `unit`, which passed. Of the 1,000 seeds, 206 were windowed,
794 declined and 99 went through EW2's bytes. There were 0 failures and
0 known. 20 whole renders reached the rounds limit, all of them at 8.
They are §36.4's budget class and are not judged.

| Shape | Seeds | Windowed |
|---|---|---|
| div | 301 | 103 |
| ledger | 207 | 0 |
| main | 87 | 25 |
| ol | 115 | 28 |
| p | 85 | 19 |
| section | 104 | 31 |
| table | 101 | 0 |

### 50.5 Left

* `mg-assigned`'s `leads` (`start`, `first-except`) still reads a box
  before the element in node order. A late node's box on the page before
  the element (a details' summary) does not stop it leading. An element
  with no box still takes the first box of a later node in node order. Not
  seen by the fuzz.

## 51. A legend on the frame path, the whole push's start, and an avoid box pushed whole (D1999, D2000, D2001)

Parking lot (z), D1993's sweep remainders (§49.4): 10718 (whole, both
faces), 10729 and 10819 with 10717's features in InvoiceSerif, and the
whole push's probe skipping a container's first child. All failed on main
(3654003bb). Each was rendered on both flows (flow 0 as it is, flow 1 with
`@page nome-flows {} :root { page: nome-flows }`) at `sliceMedium` by a
scratch harness over the generated Go (`Project` for rounds, `Render` for
the bytes), minimized by `fuzzdoc.py --units/--only` and then by deleting
units (delta debugging, the failure kept on main and gone on the branch).
Every case is flow 1's bug; flow 0's bytes do not move.

### 51.1 10718: a fieldset's legend (D1999)

10718 has no float. It minimized (`--only forms`, 142 units) to one
fieldset and its legend, and by hand to
[legend-10718.html](data/d1999/legend-10718.html): a line of text and
`<fieldset><legend>L</legend>f</fieldset>`, the bundled serif, one page.
Flow 0 puts the legend's top at the line's foot and centres the fieldset's
2px top border on it (HTML rendering 15.3.12). Flow 1 drew the legend 5pt
lower, inside the border, and the content 1.5pt low. That is §25.3's open
item: `fl-resolve` (`nome.formlayout`) writes the legend's block margins
(the start margin minus the fieldset's border and padding, the end margin
plus its padding) after the raw model is taken, and `fg-restore` gives every
box its eight edge cells back from the raw model. §25.3 noted that the
cells are ordinary margin cells, so a mask cannot keep them. A mark can:
`bm-set-legend` sets bit 262144 of the box-sizing cell on the legend (the
cell's first free bit, D1936's list), the bit is one of `fg-round-bits`
(the source's), and `fg-legend-keeps` keeps a marked box's two block
margins and their percentage cells in `fg-restore` and `fg-restore-self`.
The six tracked inputs `flows-known.txt` listed for a legend (case-35,
case-42, form-application, legend-select-width, webkit-line-clamp-027 and
its ref) now render alike on both flows (`bb eagerwin --flows` per name),
and they are off the list. `eb-flow` still refuses a fieldset in a unit.
Lifting it is EW5's call and is not made here.

### 51.2 10729: the whole push's start past an empty box (D2000)

`10729 --only floats,margins` (InvoiceSerif) differs at 381 units and
minimized to 40 ([push-empty-10729.html](data/d1999/push-empty-10729.html),
13 pages): a `p` (1em margins, default `widows: 2`) after a left float with
`margin-bottom: 33px` at a page's foot. At full width it is three lines.
Two fit, 2|1 is refused, and it moves whole. Flow 0 lays it beside the
float's margin box, four lines, 2|2. That is D1994's case, and D1994's
probe did run, but it read the rows 11pt too low. It found one narrowed
line, so 2|2 was refused again. The paragraph's previous sibling is an
anonymous block holding only white space (box 1595, no element, size 0).
Its margins collapse through it (CSS 2.1 8.3.1), so it is placed past the
collapsed margin already, and D1994 added the paragraph's own 1em margin
again. `rd-push-probe-y` now walks back past in-flow boxes with no border
box (size 0, no block edges), folding in each one's margins. It stops at the
first box with a border box and gives that box's end plus the collapse of
every margin between. A float, or a box not complete on the page before,
ends the walk with -1, as before.

THE FIRST CHILD. Where no earlier sibling has a border box, the walk climbs
to the container. It does so only where the container's first placement is
at the top of the paragraph's page (the container was pushed with it) and
the container establishes no formatting context and is not the root. The
container's start margin joins the collapse, or its start border and
padding come between. The fixture
[push-first-child.html](data/d1999/push-first-child.html) is D1994's 10819
fixture with the last paragraph inside a `section` (margins 6px and 4px).
Main never probed it and the flows differed. Now they are equal.

### 51.3 10819: an avoid box pushed whole (D2001)

The sweep's `10819 --only strings,floats,breaks,margins` is
`--only strings,floats,breaks` (10819 has no `margins`). It differs at 364
units and minimized to 25
([avoid-push-10819.html](data/d1999/avoid-push-10819.html), 5 pages). The
last unit is `break-inside: avoid` and holds an `h2`, a 118mm left float
and a paragraph. `strings,floats` alone reaches the rounds limit from 98
units on, and at `NOME_LIMIT_ROUNDS=40` it settles on flow 0's bytes, so
that one is §36.4's budget class, not judged.

The trace, per round, the unit's placements on flow 1:

| Round | Unit | Its paragraph's rows read |
|---|---|---|
| 1 | page 4 (index 3), float deferred to 5 | none |
| 2 | page 5 whole (earlier bands push more onto page 4) | none |
| 3 | page 5 whole, 11598 LU (was 9380) | the float's, from round 2 |

In round one the float does not fit and moves whole to the next page (P3.13
b-lite). The unit carries on beside nothing and fits: that is the engine's
rule on both flows. The same unit after a plain spacer stays on its page on
both flows at every spacer height from 280 to 440pt. In round three the
earlier content is back where it was in round one, with room for the unit at
full width (27725 + 9380 < 38702 LU). But the paragraph is now broken
beside its float's rows, six lines become eight, and the unit no longer
fits. That is a fixpoint none of the layout's own choices make. Flow 0's
page-local fit lays the paragraph against page 4's floats (none), and the
unit stays. Dropping the paragraph's rows by hand at round three settled
flow 1 on flow 0's bytes in 5 rounds.

THE PROBE (`rd-avoid-probe-drops`, round.kin, frame path only, at
D1967's fixpoint with its one probe a run). It takes a paragraph with rows
whose nearest ancestor that avoids a page break inside (`bk-avoids` of
`bl-inside`) meets all of these:

- the ancestor starts its page at the top (block 0, page > 0), placed there
  once and complete;
- it holds a float of its own on that page (`rd-holds-float-on`);
- it could have started on the page before (`rd-push-probe-y`);
- the paragraph has no rows at that offset there (`rd-para-bands-on`);
- it could fit there with the paragraph at its full width.

The last condition is `rd-rows-saving`: each overlapped line's height times
the widest row's share of the width, an estimate. Such a paragraph's rows
are dropped, and the box and the paragraph are marked probed. If the box
still does not fit, it moves again, its float's rows come back and the loop
settles where it was.

Without the estimate the probe changed no other byte on the sweep, but ten
renders spent 2 to 4 more rounds on probes whose box moved back (10784 4 ->
8, 10893 5 -> 8, 10762 7 -> 11, 10834 3 -> 5 on both its flows, it being a
named-page document), none past the limit. With it they spend none. The
control row's document ([avoid-probe-cost.html](data/d1999/avoid-probe-cost.html),
10834 minimized to 4 units against the estimate-off build) takes 2 rounds,
or 4 without the estimate.

Which flow is right. Taken alone, css-break-3 §4.4 would rather move a
`break-inside: avoid` box whole than leave its float on the next page. But
the engine's rule since P3.13 is that a float deferred whole is no break
inside its box (`bl-at-end`: the walk carries on past it), on both flows.
Both flows follow that rule in a plain document. Flow 1's layout here is not
that rule's answer either way: it came from a transient round. Whether a
deferred float should count as a break inside an avoid box is a separate
question, and it would change flow 0's bytes. It is not taken here.

### 51.4 Measurements

The sweep (§49's: seeds 10700-10900, four documents a seed, two faces, 1,608
renders), main 3654003bb against the branch:

- Flows equal: 1,573 -> 1,577 (10718 whole, both faces; 10729 `--only`
  InvoiceSerif; 10819 `--only` InvoiceSerif).
- Other bytes: 10777 whole changes, both faces, on both renders. It is a
  named-page document with three fieldsets, so it is on the frame path as it
  is. A build without `fg-legend-keeps` gives main's bytes, so this is the
  legend fix.
- Rounds: one change, 10718 serif's flow 1, 3 -> 2. Rounds-limit renders 31
  -> 31.

`driver`'s `threads-doc --text 200`: 7 rounds on both flows, three
relaxations, as before.

| Document | Flow 1 rounds, main -> branch | Flows equal |
|---|---|---|
| legend-10718 | 2 -> 2 | false -> true |
| push-empty-10729 | 6 -> 6 | false -> true |
| push-first-child | 5 -> 7 | false -> true |
| avoid-push-10819 | 3 -> 5 | false -> true |
| avoid-probe-cost (control) | 2 -> 2 | true -> true |
| 10718 whole (serif / InvoiceSerif) | 3 / 3 -> 2 / 3 | false -> true |
| 10729 `--only` InvoiceSerif | 7 -> 7 | false -> true |
| 10819 `--only` InvoiceSerif | 9 -> 9 | false -> true |

### 51.5 Rows, mutants, gates

Engine rows (docs/research/data/d1999, each rendered on both flows, with
InvoiceSerif behind `serif.ttf`): "D1999 a rendered legend straddles its
fieldset's border on the frame path (fuzz 10718)", "D2000 the whole push's
probe starts the paragraph where its margins put it" (10729 past an empty
box; a container's first child), "D2001 an avoid box pushed whole is probed
without its own float's rows" (10819) and its control (10834, `rounds 2`).
Each is `pins 0 relaxed 0 equal true`, where main gives `equal false` (the
control is equal on main too). No `fuzz-known.txt` row, for §42.9's reason:
the flows differential reaches these documents, the fuzz's windowed-against-
whole comparison does not.

Mutants, each in a worktree of its own (removed after) and run remotely:

| Mutant | Result | Run | What caught it |
|---|---|---|---|
| M1 `fg-legend-keeps` answers 0 | RED | 52837526012 | engine D1999; `eagerwin --flows` FAILs the six legend inputs no longer listed |
| M2 no walk past an empty box | RED | 52837526089 | engine D2000 (10729) |
| M3 no climb to the container | RED | 52837526888 | engine D2000 (first child) |
| M4 the avoid probe off | RED | 52837525143 | engine D2001 (10819) |
| M5 the fit estimate off | RED | 52837523967 | engine D2001's control (4 rounds) |

Each run's engine failed on its own row alone (8053 of 8054).

Locally: `bb unit` (1,957 laws a language), `bb limits`, `bb api-diff` (exit
0, no FAIL), `bb engine D2001`, `bb eagerwin --flows` on the six legend
inputs.

### 51.6 Left

- EW5 still refuses a fieldset or legend in a unit (`eb-flow`). Both flows
  now lay them out alike, so the census could lift it. Windowed must equal
  whole there, and that is EW5's own change, not made here.
- Whether a float deferred whole is a break inside its `break-inside: avoid`
  box. The engine says no (P3.13, `bl-at-end`). css-break-3 §4.4 alone would
  rather move the box, which would change flow 0's bytes.
- D2001 takes only an avoid box whose paragraph has no rows on the page
  before, and it estimates the fit from one paragraph. A box of several
  narrowed paragraphs, or one beside an earlier float on the page before,
  is not probed.
- `10819 --only strings,floats` from 98 units reaches the default rounds
  limit on flow 1 and settles on flow 0's bytes at 40 (§36.4's budget,
  D1969).

## 52. A running element's percentage heights and sticky boxes (D2008, D2009, D2010)

The margin-box part of parking lot (y), what §47.5 left. Repro as §47's: the
running element `.h` in a 300px `@bottom-left` box (`vertical-align: top`, the
60px bottom margin, its top at 40px of the 100px medium); each case also in
the body, the same `.h` in a 300x60px positioned div (`overflow: hidden` for
the sticky cases: its content box is then the scrollport). The margin box
should give the body's glyph places, 40px lower.

### 52.1 The spec reading

css-page-3 4.2 makes a margin box a block container whose content is laid out
normally, and 5.3 computes its dimensions. CSS 2.1 10.5 resolves a percentage
`height` against the containing block's height when that is specified, and
makes it `auto` when the containing block's height "depends on content
height"; 10.7 the same for `min-height` (nought) and `max-height` (`none`).
So the question is which margin boxes' heights depend on their content:

- A top or bottom box, and a corner: its height is the FIXED dimension (5.3.3),
  the margin's, whatever the content -- definite before layout.
- A side box whose `height` is not `auto`: its specified height (a percentage
  of the side, as `mg-spec` already resolved it), clamped by its own
  `min-height`/`max-height` -- 5.3.2.3's ladder re-runs the distribution with
  the clamp as the box's `height`, so a non-`auto` box ends at its clamp.
- A side box whose `height` is `auto`: the three boxes share the side by their
  max-content heights (5.3.2), so its height depends on content height and the
  percentage behaves as `auto`. css-sizing-3 5.2.1c's cyclic-percentage rule
  does not make it definite (only css-flexbox 9.4 and css-grid 11.1 say so for
  their items), so nome keeps `auto` there. Engineering call (D2010).

The margin box's child is the running element's clone, so a percentage there
is the running element's own (`.h{height:50%}`); its descendants then resolve
against `.h`'s definite height down the tree, as in the flow. A percentage
`top`/`bottom` on an absolute box already used the margin box (D1987's
containing block, laid out); a relative box's uses its containing block's
definite height (`rd-rel-definite`), which is now definite where `.h`'s is.

Sticky: css-position-3 3.4 offsets a sticky box within its nearest
scrollport. The flow's reading (D1185, `sp-resolve`) is the unscrolled
initial scrollport, the page area, or a nested scroll container's content
box. A margin box does not scroll, and D1987 already made it the running
element's viewport (a fixed box's containing block, its padding box). So the
scrollport of a sticky box in a running element is a scroll container inside
it, else the margin box's PADDING box -- the same rectangle a fixed box there
is placed in, as the page area is both for the flow. SPEC.md said only that
a percentage height there resolves against `auto`; it now says all of this
(running elements, after D1988's sentence).

### 52.2 The causes

1. (D2008) `mg-boxes` ran `bm-resolve-blocks` under each margin box with
   `sz-auto` (D1988), because the margin box's height is only placed after
   its content is measured. A top or bottom box's height never needed the
   content.
2. (D2009) `mg-position` ran the flow's positioning steps but not
   `sp-resolve`, so a sticky box was a containing block and nothing more.

### 52.3 The fix (kin only)

- `mg-definite-block` (nome.margin): a margin box's content height where it
  is definite before layout -- the top/bottom/corner equality `mg-place-fixed`
  solves (`mg-fixed`), a side box's specified height clamped, else `sz-auto`
  -- passed to `bm-resolve-blocks` as each child's containing block.
- `sp-resolve-ports` (nome.stickyposition): `sp-resolve` with a cell a box
  marking scrollports whose view rectangle is the padding box; `sp-resolve`
  is it with none, so the flow is unchanged. `mg-position` marks each margin
  box and runs it after `rd-rel-percent`, before the shift, as projloop
  does. Its rectangles are the placements in the page area's coordinates;
  each box's parent chain stays inside its own margin box, so the pages'
  stacking does not matter.

No host code changed.

### 52.4 Rows, mutants, gates

Engine rows (real face): "D2008 a percentage height in a running element is
of its margin box's height ..." (`0,19 0,79 | 0,19 0,64 | 0,19 0,94 | 0,19
5,74 | 0,19 0,81 | 0,19 0,70`; main `0,49`, `0,49`, `0,149`, `5,54`, `0,49`,
`0,49`); "D2008 a running element's own percentage min-height and
max-height" (bottom-aligned, `0,79` twice; main 97 and 49); "D2008 a side
margin box's height is definite where it is specified" (`-100,9` for `auto`,
then `-100,39`, `-100,29`, `-100,39`, `-100,39`; main 9 in all); "D2008
percentage offsets ..." (relative `top`/`bottom: 50%`, an absolute box at
`bottom: 0` in a 50% relative block: `0,79 | 0,19 | 0,67`; main 49, 49, 37);
"D2009 a sticky box in a running element ..." (`0,59 | 0,59 | 0,87 | 0,57 |
0,55 | 0,59`; main `49 49 104 64 49 59`: `bottom: 10px` after 55px is held at
the margin box's bottom, 47 + 40, where the page area would leave it at 64).
Each is the body's value 40px lower; the last case (10px top padding on the
margin box: the padding box, not the content box, is the port) only by the
reading above.

Mutants, each in a throwaway worktree, run remotely (`engine:D200`); the
unmutated tree passed (run 52863943400):

| Mutant | Run | What caught it |
|---|---|---|
| M1 `mg-definite-block` not used (`sz-auto`, main's) | 52864159610 | all four D2008 rows, and D2009's first case (`.h` 100%) |
| M2 the margin box's `bm-content-block` mark cleared before `rd-rel-percent` not done | 52864159820 | SURVIVED: the clear was not needed (a relative span whose containing block is an inline running element's margin box already resolved), so it was removed |
| M3 no `sp-resolve-ports` | 52864160172 | D2009 (main's values) |
| M4 no margin box marked as a port | 52864164779 | D2009 (49, 49, 87, 57, 49, 59: the page area as the port) |
| M5 the port's content box | 52864164197 | D2009's padding case (69) |
| M6 a side box's specified height ignored | 52864165781 | the side-box row (9 in all) |

Five of six RED; the survivor's code is gone.

Gates: run 52866839881 (base 567abd873, main; this change on it): `engine`
(8,063 of 8,063), `unit`, `identity`, `limits`, `running`, `pagebox`,
`positioned`, `harnesses`, `driver`, all 8 `eagerwin:--loop` groups, and
what `bb ci reach` names (`absolute`, `bg-stream`, `bglazy`, `cascade`,
`computed`, `shape`) PASS, no FAIL in any output; the inventory 1915 inputs,
0 changed, the four hosts agree. No tracked input has a percentage height,
a percentage clamp or a sticky box in a running element. Locally: `bb
limits`, `bb unit` (1,958 laws a language), `bb running` (20440 of 20440),
`bb api-diff`, `bb docs --lint`.

### 52.5 Left, and found on the way (D2010)

- A relative box whose containing block is a `middle`- or `bottom`-aligned
  margin box (an inline running element) takes its percentage of the
  content's height, not the box's: the alignment is carried as padding the
  box's height holds (`mg-boxes`), so `rd-rel-percent`'s content box is the
  content's (`top: 50%` gives 6px of a 12px line, not 30px of the 60px box).
- An `auto`-height side box keeps percentages `auto` (52.1).
- Two FLOW bugs, every host, found building the body comparators, not fixed
  here (outside the margin pass): a relative inline's percentage `top` in a
  paragraph whose `height` is a resolved percentage is nought
  (`<div style="height:60px"><div style="height:100%">x<span
  style="position:relative;top:50%">` draws `a` at 9, not 39: the paragraph
  reads as not definite, `rd-rel-definite`); and an absolutely positioned
  box's percentage `min-height`/`max-height` is ignored (`position:absolute;
  bottom:0; min-height:50%` in a 60px positioned div is its content's 12px,
  `x` at 57, not 39). Parking lot (aa).

## 53. A slot on the spine's path: the census looks through `display: contents` (D2011, D2012, D2013)

Parking lot (q)(1), §37.5's first shape. Content projected through a slot
into a shadow wrapper (`<x-page><template shadowrootmode="open">…<slot>
</slot></template>light children</x-page>`) made one `ec-other` unit of the
slot, so the spine stopped above it: the document was refused (48, kind 0)
or its windows found no cut. On main 567abd873 the 200-page slot ledger
(`financial.py --shadow slot`) is refused 48 (detail -2), and blockdoc's
`slot` and `contents` documents decline 6 or 48.

### 53.1 Box children (D2011)

A `display: contents` element has no box. Its children's boxes are its
parent's (css-display-3 §2.5), and HTML's UA sheet gives `slot` `display:
contents`. So the census now finds the spine and its units among an
element's BOX children: its flat children with every rendered contents
element replaced by that element's own children, at any depth.

* `ew-class` gives such an element `ec-contents` (9).
* `ew-box-first` / `ew-box-next` walk the box children in preorder
  arithmetic: into a contents element (`ew-looks-through`: class 9 and
  live), else past the child's subtree. A contents element's last child's
  end is its own, so the walk comes back out to its next sibling.
* `ew-spine` and `ew-units` iterate that walk. A looked-through element
  stays in the skeleton, so every window keeps it, its own styles and its
  counter and string properties, as the spine's ancestors are kept. Text or
  a `display: none` node a contents element opens with rides with no unit
  (a unit is one range, and the contents element would be inside it).
* The window documents need nothing new. ewslice already copies the shadow
  root, the slot table and the flat parents with the nodes it keeps
  (D1962), so the slot's inherited styles and `::slotted()` rules apply in
  each window as in the whole.

**EW8's forward table.** `xp-fwd-open` took the spine and walked its DOM
parents to find the nodes whose content spans windows (a `target-text()`
of one declines 17, D1944). A looked-through element is such a node too,
and the slot above the spine is a flat ancestor, not a DOM one, so the walk
missed both. Before the fix, blockdoc's `contents` with `target-text(#w2)`
(a contents section) gave each window the text of its own units: unequal.
`ew-spans` now lists the spine's census (flat) ancestors and every
looked-through element under the spine, and the hosts pass it to
`xp-fwd-open` (all four arms: Go `unitsWindows`, Rust `render_units`, Java
and C# `unitsLoop`). Such a document declines 17.

### 53.2 What the block windows decline (D2012)

Two shapes the walk now reaches cannot be carried, and decline before a
block window's layout (`pl-loose-check`, `nome.pull`, called from
`projloop` before `pl-measure`, kind 2 only):

* **93 `pl-units-order`: units out of node order.** Named slots
  (`<slot name=b></slot><slot name=a></slot>`) or a shadow paragraph after
  the slot put the flat tree's order apart from node order.
  `pl-unit-boxes` finds the unit boxes by binary search over node ids, and
  the whole render reads named strings in node order, so windows of such a
  document were unequal (`string(chapter)` named another chapter). The
  check needs the resident units' ids to ascend strictly.
* **92 `pl-loose-run`: ink between units no unit owns.** Loose words or an
  inline element straight in the spine, between two block units, make an
  anonymous block of no unit. Main windows it already (no slot needed), and
  its windows draw that block's glyphs in another ToUnicode order than the
  whole: unequal at 1- and 2-page windows (blockdoc `loose-refused`, and
  scratch `z-text-mid-big`, unequal even on the production route on main).
  A box between two units' boxes that is no unit's and holds ink declines.
  Whitespace-only anonymous blocks (`pl-blank-text`: spaces, tabs, line
  feeds, carriage returns, form feeds) are not ink. Text before the first
  unit or after the last still windows (it is skeleton), and equals whole.

### 53.3 EW2's byte route takes one bare default slot (D2013)

The 75,758-page ledger is past EW5's resident memory (31 windows at
2,000 requested pages already peak at 641 MiB RSS on Rust, see 53.4), and
EW2's screen refused the slot form (`pl-safe` refuses `<slot`). The
narrow case is safe on the bytes alone: `pl-safe-head` now also skips
`<slot></slot></template>` (ASCII case folded, tag 99 of `pl-tags`)
right after the one accepted shadow root's start tag. Its shadow tree is
then exactly one default slot with no fallback, so the host's light
children, the table and its rows, are what it projects through a
`display: contents` box. Every window parses the same frame, and its rows
are light rows. A named slot, an attribute, fallback content, or any
shadow node before or after the slot is still `<slot` and refuses (pulltest
`test-a-shadow-root-of-one-default-slot-is-admitted`, seven laws).
`financial.py --shadow slot` writes that form. `--shadow slotted` adds a
`::slotted(table)` rule in the shadow root, which EW2 refuses (`::`), so it
goes to EW5's census and measures D2011.

### 53.4 Measurements

Scratch probes (D1963's Rust `render_to` without the counting allocator;
D1963's Go `gpeak` probe, `GOGC=20`), each PDF streamed into SHA-256,
`/usr/bin/time -l` for CPU, instructions and RSS. Load 20-40 throughout,
so wall time is noise. A4 (794 x 1123 px).

200 pages, ewgo probe (loop at 1- and 2-page windows, and the routed
render):

| Form | main | branch |
|---|---|---|
| slot | refused 48 (-2) | EW2, windowed = whole `14c8c252e8fd6b6d` |
| slotted | (refused 48 (-2) at 2,000) | EW5, 3 routed windows, 83 at 2 pages, = whole |
| light | EW2 | EW2 (`14c8c252e8fd6b6d`) |

`--pages 2000`:

| Form | Build | Host | Route | CPU s | Instr G | Max RSS MiB | Decline | SHA-256 |
|---|---|---|---|---:|---:|---:|---|---|
| slotted | main | Rust | whole | 28.0 | 410 | 1,045 | 48 (-2) | `41105df6f4058795` |
| slotted | branch | Rust | EW5, 31 windows | 42.2 | 588 | 641 | none | `41105df6f4058795` |
| slotted | branch | Go | EW5, 31 windows | 73.0 | 1,108 | 794 (heap 658) | none | `41105df6f4058795` |
| light | branch | Rust | EW2 | 38.3 | 570 | 182 | none | `41105df6f4058795` |

EW5 over the slot costs what EW5 costs: its census and its resident
document hold about 3.5 times EW2's RSS and 3% more instructions than EW2
at this size, and more instructions than main's whole render of it (410 G).

`--pages 50000` (75,758 pages, the ST44 size, §20's numbers on main
1a2b5db56 + D1962 beside it):

| Form | Host | Route | CPU s | Wall s | Instr G | Max RSS MiB | Go live heap MiB | SHA-256 |
|---|---|---|---:|---:|---:|---:|---:|---|
| slot | Rust | EW2 | 904.8 | 1,040 | 13,555 | 1,461 | | `58114521b20984fd` |
| light | Rust | EW2 | 902.5 | 1,171 | 13,376 | 1,463 | | `58114521b20984fd` |
| slot | Go | EW2 | 1,628.4 | 1,785 | 25,814 | 1,646 | 2,018 | `58114521b20984fd` |
| light | Go | EW2 | 1,630.4 | 1,919 | 25,452 | 1,760 | 2,026 | `58114521b20984fd` |
| §20 shadow (dsd) | Rust | EW2 | 929.5 | 1,042 | 13,622 | 1,484 | | `58114521b20984fd` |
| §20 shadow (dsd) | Go | EW2 | 1,623.9 | 1,919 | 25,768 | 2,242 | 1,992 | `58114521b20984fd` |

75,758 pages, no decline, one file for every form. The slot form costs 1.3%
(Rust) and 1.4% (Go) more instructions than the light one, as §20's DSD
form did (1.2%, 1.3%): each window document cascades the shadow root and
parses one more template. CPU s are within 0.3%. Memory is the same.
Scripts and raw lines: [data/d2013](data/d2013/) (`build.sh` builds both
probes from a tree, with D1963's [gpeak.go](data/d1963/gpeak.go); `run.sh`
one render; `queue.sh` the order run; `results.txt`).

### 53.5 Rows, mutants, gates

Laws (each a language, Go, Rust, C#; `bb unit` 1,962 laws): eagerwintest
`test-the-unit-finder-looks-through-display-contents` (a contents element
against an `ec-other` one; the spine descends through the slot),
`test-the-spans-are-the-spine-s-flat-ancestors-and-the-looked-through`;
pulltest `test-a-block-window-declines-ink-between-units-and-units-out-of-order`
(192, 0, 193, and 0 for a row cursor), `test-a-shadow-root-of-one-default-slot-is-admitted`.
`bb eagerwin --loop` block documents (kin/scripts/blockdoc.py): `slot`
(25 and 16 windows at 1 and 2 pages, = whole), `contents` (26, 17),
`contents-target-refused` (17), `loose-refused` (92), `slot-named-refused`
(93). fuzzdoc's `slot` feature (12%: wrap, named or contents variants;
`fixed 4353` now pins its old `--only` list so its document is unchanged).

Mutants, each in a throwaway worktree (removed), run remotely on `unit` and
`eagerwin:--loop:--group:block`:

| Mutant | Result | Run | What caught it |
|---|---|---|---|
| M1 no look-through (`ew-looks-through` 0) | RED | 52866879904 | both eagerwintest laws; blockdoc slot/contents 0 windows |
| M2 `ew-spans` without the contents elements | RED | 52866921011 | the spans law; contents-target-refused windowed, not Render's |
| M3 no 92 | RED | 52866972764 | the pulltest law; loose-refused windowed, not Render's |
| M4 no 93 | RED | 52867016839 | the pulltest law only: the loop stays green, `slot-named-refused`, `i-named`, `n-after-unit` decline 6 (the binary search misses) |
| M5 EW2 skips no slot | RED | 52867062899 | the EW2 slot law |

M4 says 93 is not the only guard on these fixtures: a binary search over
ids out of order misses and declines 6. It is not a guarantee (a search can
land), so 93 stays, unconditional and named.

Gates. Local: `bb limits`, `bb api-diff`, `bb unit`, `bb eagerwin` (exit 0,
no FAIL). Remote on 01a86086c (main) + this branch: run 52874880004,
engine, unit, identity, limits, driver, `eagerwin:--loop` (8 of 8 groups),
`eagerwin:--fuzz`, bg-stream, bglazy (what `bb ci reach` names) all PASS;
inventory 1,915 inputs byte-identical, the four hosts agreeing on every
PDF. No change is expected: a document either windows equal to its whole or
declines to it, and nothing whole moved. `harnesses` with these notes, run 52880650409, PASS. Hunt: run 52868145069, seeds 90000-90999 twice: `--with shadow` 128 seeds
(27 windowed, 18 through EW2's bytes, 101 declined) and `--with slot` 114
seeds (27 windowed, 87 declined), no failure, nothing known. Five whole
renders failed and were not judged (rounds limit 8: 90102, 90204, 90428,
90938; the 300 s stage limit: 90185). The whole render does not touch the
census or EW2's screen, so they are not this change's; they are §36.4's
budget class.

### 53.6 Left

* The five whole-render limit seeds of the slot and shadow hunts (53.5) are
  not triaged.
* A `display: contents` element's `::before`/`::after` are not generated at
  all, even whole (scratch `m-before`, `a-before`): the census windows such
  a document equal, but both renders drop the content. A whole-render gap.
* A `bookmark-label` on a contents element emits no outline entry, and
  `target-counter(…, page)` of one names the page of the next box in node
  order. Whole-render gaps, windowed equal.
* 93 is broad: a named slot that keeps node order across units would
  window, but any unit out of order declines the document. Windowing named
  slots would need `pl-unit-boxes` to search by flat order and the whole
  render to read named strings in box order (§50.3's class).
* 92 declines where main windowed loose ink between units unequal. The
  ToUnicode order of such ink (production's 64-page windows too, on main)
  is not fixed, only declined.
* EW5 over a slot has EW5's memory: the 75,758-page slot ledger windows
  through EW2's bytes, the `::slotted` form only through EW5, which was not
  run at that size.

## 54. Parking lot (aa): a relative offset in a percentage-height paragraph, an absolute box's clamps, a margin box's alignment (D2014, D2015, D2016)

What D2010 recorded (§52.5), all three in the whole render, every host. Each
was reproduced on main (01a86086c) by a scratch harness over the generated
Go (`Expand`, `Resolve`, `Project`, each glyph run's first x,y in px; the
engine rows' `xy`), real face, 10px/12px lines, a 400x100px medium.

### 54.1 A relative inline's percentage offset in a percentage-height paragraph (D2014)

`<div style="height:60px"><div style="height:100%">x<span
style="position:relative;top:50%">a</span></div></div>` drew `a` at 9; at
`height:60px` it is at 39. CSS 2.1 10.5 resolves the paragraph's `100%`
against the 60px block, so its height is definite and 9.3.2's `top: 50%` is
30px of it (nome's D1447 reading: a percentage offset is `auto` only where
the containing block's height is indefinite).

The suspected cause (`bm-content-block`'s mark making `rd-rel-definite`
read the paragraph as indefinite) was half of it. A span has no placement:
the TEXT PASS moves its glyphs (`tp-inline-rel`, D1439), with the
containing block's height from `tp-definite-block`, and the pass ran before
`bm-resolve-blocks` (projloop: "after the text pass's percentage
paddings"), when the paragraph's height was still `auto` -- so the pass
read it as indefinite, wrote its line total into the size cell and marked
it. A trace showed `rd-rel-definite` reading the paragraph as definite once
a clear was added, and the span still at 9. The mark is the inline-block's
half: an inline-block is a placement, shifted by `rd-rel-percent` after
layout, which reads `rd-rel-definite`, and the resolved `100%` kept the
text pass's mark (`a` at 9 too).

Fix (kin): `lo-inline-rel-pct` (nome.layoutfill) is 1 when some inline box
(outer `inline`, inner `flow`) is relative with a percentage inset, and it
joins `bm-atomic-pct-blocks` as a reason for projloop's prelude to resolve
the percentage heights BEFORE the text pass (D1220's step, which already
exists for an inline-block's percentage height: `bl-content-inline` and
`bm-resolve-blocks-keep`, twice). The pass then finds the paragraph's
height a length it did not write. And `bm-resolve-blocks-in` takes
`bm-content-block`'s mark off a box whose percentage height it writes
(`bm-clear-content-block`): the size is no line total any more. Documents
with no such inline take the old path (the prelude's condition is the only
change for them), so their bytes cannot move.

### 54.2 An absolutely positioned box's clamps in 10.6.4 (D2015)

In a 60px positioned div, `position:absolute; bottom:0; min-height:50%`
drew `x` at 57, the box's content's 12px at the bottom -- and so did
`min-height: 30px`: the percentage was not the cause. The box was LAID OUT
clamped (with `top: 0` a nested `bottom: 0` box sat at its 30px foot), but
`rd-fx-one` handed `po-block` the size cell as it was: the text pass's line
total for an `auto` height (`bm-content-block`), or the specified `height`.
With `bottom` set and `top` `auto`, rule one or the over-constrained case
then placed `top` from the unclamped height. CSS 2.1 10.7: "If this
tentative height is greater than 'max-height', the rules above are applied
again, using the computed value of 'max-height' as the computed value for
'height'"; then `min-height` the same way. So `height: 100px; max-height:
30px; bottom: 0` drew at -31 (40px above the block), `max-height: 5px` at
57, and `height: 10px; min-height: 30px` at 59.

Fix (kin): `rd-fx-clamped-block` (nome.round) is the size cell held to
`max-height`, then raised to `min-height` (`auto` kept), as the ladder's
`height`; `mp-block` has already resolved percentage clamps against the
containing block. `top: 0` boxes and `auto` boxes between `top` and
`bottom` (D1240's step, clamped already) are unchanged. A fixed box takes the
same ladder (`rd-fixed-page`), so its length clamps were wrong the same way
(`bottom: 0; min-height: 50px` at the 100px page area's foot drew `x` at 97,
`height: 100px; max-height: 50px` at 9; both 59 now).

### 54.3 A margin box's alignment keeps its containing block (D2016)

§52.5: an inline running element (`<span class=h>`, so its relative spans'
containing block is the margin box) in a 60px `@bottom-left` box. A `top:
50%` span moved `a` by 30px in a top-aligned box, by 20 in a `middle` one
and by 9 in a `bottom` one. css-page-3 5.1 aligns the content as a table
cell's, and 4.2 makes the margin box a block container whose height is the
box's, so the containing block (CSS 2.1 10.1) is the 60px box whatever the
alignment. `mg-boxes` carries the alignment as padding: the space left goes
on the block-start edge and the size cell is the box's height less it, so
the content box was the content's height (`ch - off`). Both readers took
that: `tp-definite-block` for a span's glyphs and `rd-rel-percent` for a
placement.

Found on the way: a relative INLINE-BLOCK there did not move at all, even
top-aligned (`top: 10px` did): the alignment step makes the box's height
its own (`auto` 0) but kept the text pass's `bm-content-block` mark, so
`rd-rel-definite` read the box as indefinite where the span's path (which
reads the `auto` arena) did not.

Fix (kin): the alignment step records what it added in a cold field, 49,
spare since D1857 (`bm-align-pad`, nome.blocklayout; nome.tabledata's list
of the record's fields updated), and takes the box's `bm-content-block`
mark off; `tp-definite-block` and `rd-rel-percent` add the padding back to
the content height (`bm-align-pad-of`, nought for every other box). An
absolute box there already used the padding box (D1987), which holds the
alignment; `mg-definite-block` (D2008) is read before the alignment.

Engineering call (D2016): a relative box whose containing block is the
margin box itself takes its percentage offsets against the margin box's
laid-out height in every margin box, an `auto`-height side box's too. That
is what main did for a span (the `auto` arena is 0 after alignment); the
inline-block now agrees. An offset is applied after layout and sizes
nothing, so it closes no cycle -- unlike a percentage HEIGHT, which D2010
keeps `auto` in such a box (CSS 2.1 10.5), and CSS 2.1 9.3.2 gives an
offset no `auto` fallback. SPEC.md (running elements) says so.

### 54.4 Rows, mutants, gates

Engine rows (real face), each drawing its forms with the percentage and
again with the length it resolves to, the two halves alike: "D2014 a
relative inline's percentage offset in a percentage-height paragraph ..."
(`0,9 5,39 | 0,9 5,-5 | 0,9 5,39 | 0,9 5,29` twice; main `a` at 9 in all
four percentage forms); "D2015 an absolutely positioned box placed by bottom
takes its percentage min-height and max-height ..." (`0,39 | 0,39 | 0,63 |
0,59 | 0,59` twice; main 57, -30, 57, 97, 9); "D2016 a percentage offset in a
middle- or bottom-aligned margin box ..." (top, middle, bottom; each `a` 30px
below its `x`, or 30px above for `bottom: 50%`, as at 30px; main 20 and 9
for the spans in `middle`/`bottom`, and the inline-block unmoved in all
three).

Mutants, each in a throwaway worktree (removed after), run remotely
(`engine:D201`); every one RED:

| Mutant | Run | What caught it |
|---|---|---|
| M1 `lo-inline-rel-pct` never true (the prelude's old condition) | 52880458215 | D2014's span forms (`a` at 9) |
| M2 no `bm-clear-content-block` in `bm-resolve-blocks-in` | 52880502871 | D2014's inline-block (9) |
| M3 `po-block` given the raw size cell (main's) | 52881982127 | D2015, all five (57, -30, 57, 97, 9) |
| M4 the `max-height` clamp dropped | 52882557513 | D2015's maxima (-30, 57, 9) |
| M5 the `min-height` clamp dropped | 52882595155 | D2015's minima (57, 97) |
| M6 `tp-definite-block` without the alignment padding | 52880677726 | D2016's middle/bottom spans (main's 95, 56, 105, 87) |
| M7 `rd-rel-percent` without the alignment padding | 52882107713 | D2016's middle/bottom inline-blocks (95, 105) |
| M8 the margin box's mark kept | 52882147562 | D2016's inline-blocks, all three alignments (unmoved) |
| M9 the padding never recorded | 52882190302 | D2016 middle/bottom, spans and inline-blocks |

(M4 and M5 as first written did not compile in Go, an unused variable, run
52880590445/52880633557; they were rewritten as `(set h h)` and rerun.)
The unmutated rows: run 52878930042 found the first draft's fixed-box case
wrong (a fixed box's percentage height is not resolved at all, §54.5), so
that case uses lengths.

Gates: run 52883033749 (base 521507339, main after D2011-D2013; this change
rebased on it): `engine` (8,066 of 8,066), `unit`, `identity`, `limits`,
`positioned`, `absolute`, `running`, `pagebox`, `harnesses`, `driver`, all 8
`eagerwin:--loop` groups, what `bb ci reach` names (`bg-stream`, `bglazy`,
`cascade`, `computed`, `shape`) and the positioning kind's `fragassert`,
`driverboxtree`, `driverrows`: PASS, no FAIL. The inventory: 1915 inputs,
0 changed, the four hosts agree (expect identical): no tracked input has a
relative inline with a percentage inset, an absolute box placed by `bottom`
with a clamp, or a relative box in an aligned margin box. Locally: `bb
limits`, `bb unit` (1,958 laws a language), `bb running` (20440 of 20440),
`bb api-diff`.

### 54.5 Left, and found on the way

- A child's percentage height in a box whose own height is clamped by
  `max-height` (`<div style="height:100px;max-height:30px"><div
  style="height:100%"></div>z</div>`, in the flow and in an absolute box)
  is not of the used 30px (`z` at 9 in the flow, at 121 -- the 100px -- in
  an absolute box; CSS 2.1 10.5 takes the containing block's height, the
  used one). Not traced.
- A FIXED box's percentage `height`, `min-height` and `max-height` are not
  resolved against the page area at all (`position:fixed; bottom:0;
  height:50%` is its content's 12px, `x` at 97, where `height: 50px` gives
  59; on main too): at `rd-fx-one` its size cell holds the text pass's line
  total, where an absolute box's holds `auto` and its layout takes the
  percentage. Not traced; the D2015 row's fixed cases use lengths.

## 55. A `display: contents` element in the whole render (D2017-D2019)

Parking lot (ab), §53.6's whole-render finds. css-display-3 §2.5: a
`contents` element "itself does not generate any boxes, but its children and
pseudo-elements still generate boxes and text runs as normal ... as if it had
been replaced in the element tree by its contents (including both its
source-document children and its pseudo-elements, such as ::before and ::after
pseudo-elements, which are generated before/after the element's children as
normal)". It is no list item, so it has no `::marker`. Every repro was
checked first on main 6b0f0af2e with a scratch Go probe (`RenderTo`, A4); the
engine rows render each document beside the same one with the element's box
written out, and want the same bytes.

### 55.1 Its `::before` and `::after` (D2017)

`kids-of` (boxtree) recursed into a contents element's children and never
asked `pseudo-child`, so `.c::before` was not rendered at all. It now pushes
the element's `::before` box, its children, then its `::after` box into the
parent's run: block or inline, they are grouped with their siblings like any
child (an anonymous block round an inline one beside blocks, a flex item in a
flex container). The pseudo box's own node (`gn-new-wrapper`'s span, whose
DOM parent is the element) carries the element's styles, counters and quotes,
so `.c::before{content: counter(x); counter-increment: x 3}`, `open-quote`
and a `color` the element sets are the same bytes as real spans.

A page reference in such a `::before` (`target-counter(attr(href), page)`)
read the attribute of the wrong element: `xp-prepare` takes the originating
element as the pseudo box's parent box's, which for a contents element is its
parent's. It now takes the pseudo span's DOM parent where the pseudo box's
node is a wrapper (`bx-generated-el`) -- D2019's second row.

The census: blockdoc `contents-pseudo` (the first contents element opens the
spine with a block `::before`, the second closes it with a block `::after`,
both outside every unit, kept in each window's skeleton) windows equal at 1-
and 2-page windows (24 and 18 windows, all four hosts); `contents-pseudo-mid-refused`
(a block `::before` between two units, ink no unit owns) declines 92.

### 55.2 Its outline entry (D2018)

`ef-bookmarks` walks the boxes in rank order and writes each element's record
at its own first box, so an element with no box had none. Decision: a boxless
element's entry is at the first placed box of its flat descendants (its
`::before`'s, a child's) in rank order -- where its contents begin -- and it
comes before theirs, the outermost first. In the walk, every element with a
box was met at its own earlier box, so the unseen flat ancestors of a box's
node (`flat-parent`, so a slot is one) are the boxless ones. A box nothing
placed is no position: the chain waits for one that is. The label reads the
element itself (`content(text)` of a contents `div` holding an `h2` and a `p`
is the same as a real `div`'s). Row: the file is the same bytes as with the
`div` a block.

### 55.3 Its page and its link target (D2019)

`xp-page-index` gives a node with no placed box of its own the first placed
box at or after it, by a suffix minimum over NODE IDS. Two finds:

* For a contents element whose first box is a block that reading was already
  right on main (its children follow it in node order). The bug is the late
  nodes: a pseudo-element's span, `<details>`' shadow tree and a footnote
  pseudo are made after the tree, so their ids are past every node while their
  boxes sit early. A block `::before` on page 1 was therefore the first box
  `at or after` every later boxless node: `<div class=b>` (block `::before`) on
  page 1, then a `display: contents` or `display: none` target on page 2,
  named page 1 (on main too). Now a late node's box counts at its nearest
  ancestor made in the tree (`xp-late-from`: one past the end of the
  document's last-child chain; the walk stops at the first ancestor before it),
  and an absent late node reads its ancestor's page. A contents element's own
  `::before` is thereby at the element, the first of its contents.
* An empty contents element (or `display: none`) reads the next box's page,
  as before: the decision is that position is css-gcpm-3 1.1.1's `would have
  been created`, which the named strings' assignment already reads (D1956), so
  one rule for both.

Links: `ef-anchor-index` indexed only elements with a box, so `<a
href="#t">` to a contents element was no link at all (main: 0 link
annotations), and `rd-anchor-places` would have sent it to its nearest placed
ancestor's top. Now its id is indexed at its contents' first box
(`ef-boxless-chain`, the outermost first) and its place is that box's first
placement (`ef-anchor-places`, emitfile, so the windowed destinations of EW9
take it too). A `display: none` target still has no place and no link.

Left, and not a contents gap: a target inside inline content (an inline
element or text) has no placed box during the rounds -- `state` is a box's
first FRAGMENT's page, and lines are not boxes -- so it reads the first block
after it (`<p>p1 <span id=t>in</span></p><p style="break-before:page">`
names page 2; a contents span holding only text the same). The line a box
starts on is known only to the text pass after the loop; recorded in (ab).

### 55.4 Loose ink between blocks: the whole render's order (D2019)

92 (`pl-loose-run`) was added because main windowed loose words between two
units unequal. The whole render was wrong too: `<div>abc</div>Loose
words<div>def</div>` drew `abc`, `def`, `Loose words` -- and `pdftotext -raw`
read them in that order. Paint reads `tree order` as box order, and
`gather`'s two-pass grouping makes an anonymous block after its siblings
(D228), so its number and rank are past every later block sibling's. CSS 2.1
Appendix E paints the block-level descendants' line boxes in tree order, a
preorder of the box tree.

`lo-order-ranks` (D1555) already re-dealt the ranks inside a flex or grid
container whose child run was out of rank order. It now asks every container,
and where any child run is out of rank order (or a flex/grid item has an
`order`) it gives every box its place from one preorder walk of the child
runs as they stand (sorted for flex and grid by `lo-order-items`), a box no
run holds after them in rank order -- O(boxes), once a render (and once a
window). Paint alone reads it.

What is not changed: the ToUnicode map lists a face's glyphs in the text
pass's first use, and the text pass walks box numbers down (its post-order
needs, D1252), so the loose words in an anonymous block and the same words in
a `div` give two map orders. That order carries no reading order; the engine
row compares the glyph runs in drawing order, not the map.

92 stays. With 92 removed (M7), `loose-refused` windows at 26 and 17 windows
and its PDF is still not Render's on Go and Rust after this fix (the map's
order and more), so windowed = whole is not guaranteed there.
(`contents-pseudo-mid-refused` happened to be equal with 92 off; one equal
fixture is no guarantee.)

### 55.5 Rows, mutants, gates

Engine rows (`kin/scripts/engine.go`, after the bookmark rows; each pair of
documents must be the same bytes, or the same glyph runs): D2017 two rows
(block and inline pseudo-elements, counters, quotes, a flex item), D2018 one
(a contents section's bookmark with an `h2` in it), D2019 three (a boxless
target after a block `::before`, with a link; a contents element's `::before`
page reference; loose words drawn in tree order). Eighteen existing engine
rows pinned the old draw order of an anonymous block's lines, a caption, a
ruby annotation or a nested list's marker after content that follows it in the
tree; their expected orders are now tree order (the comment at `text in an
anonymous block beside a block sibling is drawn` says why).

Mutants, each in a throwaway worktree (removed), remote `engine:D201` or the
block loop:

| Mutant | Result | Run | What caught it |
|---|---|---|---|
| M1 contents generates no pseudo-elements | RED | 52890278793 | both D2017 rows, D2019's `::before` row |
| M2 no boxless chain in `ef-bookmarks` | RED | 52890349258 | the D2018 row |
| M3 no late anchoring (`late` = every node) | RED | 52890396620 | D2019's boxless target row |
| M4 originating element from the box parent only | RED | 52890451127 | D2019's `::before` row |
| M5 out-of-order runs only in flex/grid | RED | 52890499531 | D2019's loose-words row |
| M6 `ef-boxless-chain` finds nothing (links) | RED | 52890543942 | D2019's boxless target row (no link) |
| M7 no 92 | RED | 52890611848 | block loop: `loose-refused` windowed, not Render's (Go, Rust); `contents-pseudo-mid-refused` windowed |

Gates: run 52889006163 (base 6b0f0af2e) `unit`, `identity`, `limits`, `cascade`, `computed`, `harnesses`, `driver`, seven of eight `eagerwin:--loop` groups, `eagerwin:--fuzz`, what `bb ci reach` names (`bg-stream`, `bglazy`, `positioned`, `absolute`, `annot`, `color`, `counters`, `cssparse`, `driverrows`, `fontface`, `fontmatch`, `fontpick`, `fontrun`, `imageset`, `namedpage`, `pagesel`, `selectors`, `shape`, `supports`, `values`), `boxtree`, `fragassert`, `fuzz-replay`, `check`, `ua`, `driverboxtree`, `settings`: PASS (its `engine` failed the eighteen pinned draw orders, and the block group a variant then misnamed); run 52894633131 on the final tree: `engine` (8,072 checks, all ok), `eagerwin:--loop` block group, `wpt`, `reftest`, `textcomplete`: PASS. Locally: `bb limits`, `bb unit` (1,962 laws a language), `bb api-diff`, `bb eagerwin`, `bb docs` (example PDFs unchanged), `bb docs --check`, `seams`, `release-check`, `docs --lint`, `gen kin/hello.kin`, `tables`, `research-index`. Inventory: 132 of 1,915 inputs changed, every one draw order (D2019's row; [classes](data/d2017/inventory-classes.txt)).

### 55.6 Left

* A page reference to a target inside inline content reads the next block's
  page (55.3).
* The ToUnicode order of an anonymous block's glyphs, and 92 (55.4).
* Named slots still decline 93 (§53.6).

## 56. Parking lot (aa)'s last two: a fixed box's percentage heights, and a clamped containing block (D2020, D2021, D2022)

What D2014 left (§54.5), both in the whole render, every host. Each was
reproduced on main (6b0f0af2e) with a scratch harness over the generated Go
(the D2014 rows' `glyphsOf`: `Expand`, `Resolve`, `Project`, each glyph
run's first x,y in px, a `pN:` prefix past page 0), real face, 10px/12px
lines, a 400x100px medium, against the same build of this change.

### 56.1 The spec reading

CSS 2.1 10.1 makes the containing block of a fixed box the viewport, which
in paged media is the page area (css-page-3; SPEC.md: "A fixed box uses each
page area as its containing block"); 10.5 resolves a percentage `height`
against the containing block's height, 10.7 `min-height` and `max-height`
the same. So `position:fixed; bottom:0; height:50%` is 50px of the 100px
page area, its `x` at 59.

10.5: "The percentage is calculated with respect to the height of the
generated box's containing block" -- the box's height, which is its USED
height: 10.7 makes the clamped height the box's height ("the rules above
are applied again, using the computed value of 'max-height' as the computed
value for 'height'"). css-sizing-3 4.2 calls a size definite when it can be
determined without measuring content; a length `height` held to length
limits is such a size. So a `height: 100%` child of `height: 50px;
max-height: 30px` is 30px, whether the box is in the flow or absolutely
positioned. Where the height is `auto`, 10.5 makes the percentage `auto`
whatever `min-height` says (the height "depends on content height"), and
css-sizing-3 makes no exception outside flex and grid items (css-flexbox 9.8,
css-grid 11.1). Engineering call (D2022): an `auto` height raised by
`min-height` stays indefinite (`min-height: 30px` holding a `height: 100%`
child gives it nought, as on main).

### 56.2 The causes

1. (D2020) `ul-eval-text` keeps a positioned box's percentage `height`,
   `min-height`, `max-height`, `top` and `bottom` as a late length plan
   (D1803/4) only for `position: absolute` (the `positioned` keyword 1), so
   that `rd-fx-one`'s `mp-block` re-solves them against the containing block
   as laid out. A fixed box (keyword 2) got no plan: `bm-resolve-blocks`
   resolved its percentage against its parent's height -- `auto` in almost
   every document, so `auto`, spent -- and `rd-fx-one` found a size cell
   holding the text pass's line total (`bm-content-block`). D2015's clamp
   ladder then placed that.
   With a plan, the box itself is right, but its children are not: the
   resolve walk hands them the box's size cell, which `mp-block` had made
   `auto` against the parent's `auto` (a `height: 50%` child of a
   `height: 50%` fixed box was nought).
2. (D2021) `bm-resolve-blocks-in` hands a block box's children its size
   cell (`inner`), never its clamps: `height: 50px; max-height: 30px` gave a
   `height: 100%` child 50px (and with `height: 100px` the child pushed `z`
   to page 2 -- §54.5's "nought in the flow" was that: `z` at 9 on the second
   page). The text pass's `tp-definite-block`, which a relative inline's
   percentage offset reads (D1447, D2014), read the same cell, so `top: 50%`
   in that box was 25px, not 15. A relative block or inline-block reads the
   laid-out fragment (`rd-rel-percent`), clamped already.

### 56.3 The fix (kin only)

- `ul-eval-text` (nome.usedlen): a fixed box's percentage block sizes and
  insets are late plans too (keyword 1 or 2). `rd-fx-one` already called
  `mp-block` against `room`, the page area for a fixed box (`rd-fixed-page`),
  so the box's own `height`, `min-height` and `max-height` are right from
  this alone.
- `mp-attach` (nome.lengthattach) marks a fixed box's plan, `mp-flags` bit
  1024 (spare; nome.layoutplans' list of the flags updated), and
  `bm-resolve-blocks-in` takes an `icb`, the walk's root containing block
  (the page area from projloop's `bm-resolve-blocks-keep`; a margin box's
  definite height under `mg-boxes`; `sz-auto` from `bm-resolve-kids`, the
  stretched-item re-walk, where the old basis stays): a marked box's
  `mp-block` is solved against it, not the parent's height, so its children
  get its height.
- `bm-clamped-block` (nome.blocklayout): a definite content block size held
  to `max-height` and raised to `min-height`, content-box lengths there
  (`bm-resolve-blocks-in` has converted `border-box` and resolved the
  percentage limits before). `bm-resolve-blocks-in` clamps `inner` with it
  where the size is definite and not the text pass's line total
  (`bm-content-block`), and `tp-definite-block` (nome.textpass) the same
  (the prelude that resolves percentages before the text pass where a
  relative inline has a percentage inset, D2014, has converted the limits
  by then; without such an inline the value is not read).

No host code changed. No pass is added: a fixed box with a percentage
height now pays the late plan an absolute one always paid; the clamp is two
comparisons a box in walks that already ran.

Seen on the way, not fixed (56.5): a row flex container's `max-height` does
not clamp its line's cross size; an absolute box's children take its
percentage height as resolved against its PARENT, not its containing block.

### 56.4 Rows, mutants, gates

Engine rows (real face), each drawing its forms with the percentage and
again with the length it resolves to, the two halves alike (run 52890610573,
`engine:D202`, PASS): "D2020 a fixed box's percentage height, min-height and
max-height are of the page area ..." (`0,59 | 0,59 | 0,59 | 0,34 | 0,57`
twice; main 97, 97, 9, 9, -2); "D2021 a percentage height is of its
containing block's height as max-height and min-height clamp it ..." (`z` at
39 in seven forms and the span's `a` at 24, twice; main 59, 59, 19, 19, 69,
59, 59 and 34).

Mutants, each in a throwaway worktree (removed after), emitted with the
mutant confirmed in `gen/go`, run remotely (`engine:D202`); every one RED:

| Mutant | Run | What caught it |
|---|---|---|
| M1 no late plan for a fixed box (`ul-eval-text`, keyword 1 only) | 52894488112 | D2020, all five at main's values (97, 97, 9, 9, -2) |
| M2 a fixed box's plan solved against its parent's height, not `icb` | 52894493978 | D2020's child form (9) |
| M3 `bm-resolve-blocks-in` hands the unclamped size | 52894500114 | D2021's seven block forms at main's values |
| M4 `bm-clamped-block`'s `max-height` dropped | 52897454764 | D2021's max forms (59, 59, 69, 59, 59) and the span (34) |
| M5 its `min-height` dropped | 52897467045 | D2021's min forms (19, 19) |
| M6 `tp-definite-block` unclamped | 52897480787 | D2021's span (34) |

Gates: run 52897744738 (base a92cabf87, main after D2017-D2019; this change
rebased on it): `engine`, `unit`, `identity`, `limits`, `positioned`,
`absolute`, `running`, `pagebox`, `harnesses`, all 8 `eagerwin:--loop`
groups, what `bb ci reach` names (`bg-stream`, `bglazy`, `cascade`,
`computed`, `shape`), the positioning kind's `fragassert`, `driverboxtree`,
`driverrows`, and `check`, `values`: PASS, no FAIL. Its `driver` job hung
an hour in the runner's tool install and was cancelled; `driver` alone: run
52905938006, PASS. (Before the rebase, on 6b0f0af2e, the same set with
`driver` passed in run 52893443932.) The inventory: 1915 inputs, 0 changed,
the four hosts agree (expect identical; also 0 changed against 6b0f0af2e
before the rebase, run 52893379664): no tracked input has a fixed box with
a percentage height or a percentage child of a clamped box. Locally on the
rebased tree: `bb limits`, `bb unit` (1,962 laws a language), `bb running`
(20440 of 20440), `bb api-diff`, `bb docs --lint`.

### 56.5 Left, and found on the way

- A ROW flex container's `max-height` does not clamp its line's cross size:
  `height:50px; max-height:30px; display:flex` holding an item at
  `align-self: flex-end` draws it at the 50px foot (`a` at 47; at
  `height: 30px` 27; on main too, no percentage involved). A column
  container's main size is clamped (D2021's column row). Untraced.
- An absolutely positioned box's children take its percentage height as
  `bm-resolve-blocks` resolved it, against its PARENT's content height; only
  the box itself is re-solved against its containing block's padding box
  (`rd-fx-one`'s `mp-block`, D1803). So with the containing block's 10px
  padding, `position:absolute; top:0; height:50%` in a 60px block is 40px
  but its `height: 50%` child 15px, not 20; and under an `auto` parent
  (the positioned ancestor further up) the child is `auto`. The resolve
  walk does not know which ancestor is a box's containing block (positioning
  is in projloop's rows, not the model), and a percentage it spends cannot
  be resolved again; a fixed box's is known (the page area, D2020). Untraced
  beyond that.
- The `bm-content-block` guard on the clamp (D2022's reading) changes no
  tracked case: at the walk after the text pass a paragraph's percentage
  children were spent by the prelude, so no fixture tells it from its
  removal (probed by hand, five cases); kept as the spec's rule, not as a
  tested one.

## 57. A target inside inline content: its line's page (D2023-D2025)

§55.6's first item, parking lot (ab). `state` is a box's first FRAGMENT's
page and an inline box has no fragment -- lines are not boxes -- so
`xp-page-index` gave a `<span id>` mid-paragraph, or an empty `<a id>`, the
first placed box after it: the next block. Where the paragraph broke across
pages that was a page late (a TOC entry to a span on page 2 of a paragraph
running to page 4 said 4), the link landed on the paragraph's first
placement (page 1, or the containing block's border edge) and an inline
element with `bookmark-level` had no outline entry at all. Every repro was
checked on main a92cabf87 with a scratch Go probe (`Render`, the engine
rows' medium).

### 57.1 The reading

css-gcpm-3's page of an element is where its first box is; an inline
element's first box is its piece on the line holding its first character.
So: the line holding the first character whose owner is the element or
inside it, or is a node after it in the tree (an in-tree ancestor standing
for a node made late, §55.3's `xp-late-from`). An empty `<a id>` is thereby
on the line of what follows it, and at a paragraph's end on its last line.

### 57.2 The design (kin only)

* **Which boxes** (`xp-inline-mark`, pageref, run once a projection before the
  raw copy and every text pass): every inline element box (outer `inline`,
  inner `flow`) with an `id` or a `bookmark-level` -- a page reference's or
  a link's target, an outline entry. Its `bm-anchor-line` cold cell (a
  float's or abspos placeholder's line; never written for an inline box) is
  set to `bm-inline-wanted` (-2). Cost: one cold record a marked box.
* **The line** (`tp-inline-anchors`, textpass, in `tp-paragraph` where the
  lines are final): a walk of the paragraph's own inline boxes collects the
  marked ones in tree order; one pass over the owners assigns each its line.
  Written where the paragraph is broken, so a replayed paragraph keeps it,
  as a float's anchor is kept (the model snapshot already covers it).
* **The page, each round** (`xp-inline-anchors`, pageref; `pj-inline-anchors`):
  one pass over the fragment rows; each row of the paragraph holds the lines
  from where its previous row stopped to its break token (a finished row ends
  a layout, a pushed or deferred row holds none, a measured row has no page),
  the earliest page holding the line wins. The answers are `[node page 0 0]`
  records appended after the footnote anchors (which stand first), the
  overlay `xp-page-index` already applies -- so `state` is untouched (no
  `PageOf`, fragassert or window commit sees a change), and convergence is
  the loop's: a changed reference text is `xchanged`.
* **After the loop** (`xp-inline-places`): the place, `[node page inline
  block]`, the top of the line in the first placement of the paragraph holding
  it (the placement's block offset, `bl-edge-start`, the lines before it there),
  in a geometry section before the held one (`pcx-inline-anchor-marker`, found
  from the last cell). `ef-anchor-places` sends a link to it unless the target
  has a placement of its own (an inline box something paints, `ir-place`);
  `ef-dests-window` (EW9) the same; `ef-bookmarks` writes the entry there;
  a bookmark label's `target-counter(..., page)` reads the records over
  `xp-page-index`. EW8's forward table records with the same anchors, so a
  window records an inline target on the page it commits.

Not done: an inline target inside an inline-block (its own lines are laid
out after the loop) still reads the next block.

### 57.3 Measurements

Rounds (Go probe, `Project`, A4-like medium), main / this: `test/xref` and
`test/bookmark` `css-content-3.html` (37 pages, 314 `<a id>`, 48 `<dfn id>`)
2 / 2; `driver/render/report.html` 2 / 2; `root-break.html` 2 / 2;
`acceptance/report-toc.html` 2 / 2; `chromediff/report-toc-leaders.html` 2 /
2; `threads-doc --text 200` 7 / 7; `threads-doc` 2 / 2. A 20,000-entry TOC to
20,000 `<span id>` (646 pages): 2 / 2 rounds, about 6.6 / 6.8 s user (2%, on
a loaded machine; RSS within run-to-run noise). css-content-3's text is
unchanged; 245 of its 823 link destinations move on their page, to the line
of their inline target (159 by 1px, a table cell's padding; 75 by a line; 11
by two).

An oracle sweep (not a gate): the same document with the target a block on
that line (`<br>` either side), 27 lengths across the page 1/2 boundary and
mid-page, in plain flow, a declared page (flow 1), a table cell, two
columns, a float, a nested `<b>`: the page reference, every link
destination and the outline entry are the block's in every case. In a
footnote body the two documents lay out one line apart, and each lands on
its own line.

### 57.4 Rows, mutants, gates

Engine rows (`kin/scripts/engine.go`, after D2019's), each against an oracle
the engine already trusts -- the same document with the target a block on
that line (`<br>` either side), not a pinned number:
`D2023 a page reference to a span mid-paragraph names its line's page, as
with the span a block there` (a long paragraph breaking across pages, the
span on page 2: `2 2`); `D2023 and an empty <a id> the page of the line it sits
on`; `D2024 a link to the span lands on its line, the block's place; an
outline entry is there too` (the link's and a `bookmark-level` span's
`/Dest` page and top equal the block's). M1 below is main's behaviour.

Mutants (throwaway worktrees, `engine:D202` remotely, all RED, removed):
M1 nothing marked (main's behaviour) -- all three rows, run 52904013253; M2
the empty-box rule off (an empty box takes the paragraph's last line) -- the
empty `<a id>` row, 52905571930; M3 a row's break token ignored (every line on
the paragraph's first page) -- both D2023 rows, 52904464778; M4 links ignore
the inline records -- D2024, 52904646554; M5 outline entries ignore them --
D2024, 52904826064; M6 the rounds read the footnote anchors only -- both
D2023 rows, 52905019475.

Eager windows: no decline was needed (100-103 unused). The page a window
commits for an inline target is the whole render's: EW8 records from the same
anchors, and `eagerwin:--loop` (eight groups) and `--fuzz` pass.

Inventory against main bb91c4a70 (run 52907891194, after the rebase onto
D2020-D2022; run 52903547571 against a92cabf87 found the same 38): 1,915
inputs, 38 changed, the four hosts agree, VERDICT PASS. Every change is a link destination and nothing else -- page
count, text (`pdftotext`), every page's content stream and the outline are
identical in all 38: 13,757 links to targets inside inline content move to their target's line, 13,119 on the same page and 638 to a later page (none earlier: the line
is never before its paragraph's first placement), every one landing on a text
line's top on its page. No page reference's text changed in the inventory,
and no outline entry moved (no inventory input has an inline `bookmark-level`
element).

Gates: run 52907891194 (base bb91c4a70, the final tree) `engine`, `unit`,
`identity`, `limits`, `harnesses`, `driver`, `eagerwin:--loop` (8 of 8
groups), `eagerwin:--fuzz`, what `bb ci reach` names (`bg-stream`, `cascade`,
`positioned`, `absolute`, `bglazy`, `computed`, `shape`) and the page
reference gates `xref`, `outline`, `dest`, `link`, `annot`, `counters`,
`footnote`, `fragassert`, `stringset`: PASS, no `FAIL` in any output (run
52903547571 before the rebase: the same set, PASS). Locally, on the rebased
tree: `bb unit` (1,962 laws a language), `bb limits`, `bb api-diff`, `bb
eagerwin`: exit 0, no `FAIL`.

### 57.5 Left

* An inline target inside an inline-block (or any atomic inline: its lines
  are laid out after the loop) reads the next block's page.
* A target in a paragraph laid out only by a measure pass and never placed
  (a measured-only row, page -1) falls back to `xp-page-index`'s box reading.

## 58. Parking lot (aa)'s §56.5: a clamped flex or grid container, an absolute box's children, and a line total (D2026-D2028)

What D2020-D2022 left (§56.5), each in the whole render, every host.
Reproduced on main (bb91c4a70) with a scratch harness over the generated Go
(the engine rows' `glyphsOf`: each glyph run's first x,y in px, real face,
10px/12px lines, a 400x100px medium), against the same build of this change.

### 58.1 The spec reading

css-flexbox-1 9.4 step 15: a single-line container's line cross size is the
container's inner cross size, which is its used height -- CSS 2.1 10.7's
clamp of a specified `height` by `max-height`, then `min-height`; 9.2 step 4
and 9.3 take a column's main size the same way, and css-grid-2 12.1 sizes the
rows within the grid's (clamped) content box, `align-content` and the items'
`align-self` distributing its free space there. So `height: 50px;
max-height: 30px; display: flex; align-items: flex-end` puts its item's
foot at 30px, as `height: 30px` does, and the container is 30px tall.

CSS 2.1 10.5: a percentage height is of the containing block's height; 10.1
makes an absolutely positioned box's containing block its positioned
ancestor's PADDING box, 10.6.4 solves the box's own height against it (a
percentage, or the rest between `top` and `bottom` when `height` is `auto`),
and the box is then its children's containing block (10.1 item 2): a
`height: 50%` child of a `height: 50%` absolute box in a 60px block with
10px padding is 50% of 40px, 20px. A height between two insets does not
depend on content (css-sizing-3 4.2: definite), so its children resolve
against it too.

A line total the text pass wrote for an `auto` height is the content's
height, so a percentage against it is `auto` (10.5; D2022's reading).

### 58.2 The causes

1. (D2026) `bl-flex-row` takes its line's cross size `own` from the size
   cell (`bm-block-size`) and clamps only an `auto` one
   (`bl-flex-auto-main`, CD11); the column run (`bl-flex-col-run`) and the
   grid read the cell the same way at a dozen sites. A block box's size is
   clamped at its end (`bl-block-size`), these never: `height: 50px;
   max-height: 30px` flex, column flex and grid containers were 50px (`z`
   after them at 59), `height: 10px; min-height: 30px` 10px (19), their
   items aligned in that height (`a` at 47 / 7). Not only a row's line: the
   container's own size, every host, main too.
2. (D2027) The resolve walk (`bm-resolve-blocks-in`) hands a box's children
   its height as solved against its PARENT (`mp-block` with the parent's
   height, which for an absolute box is the late plan's provisional value)
   and spends their percentages (`bm-block-pct` set `auto`); `rd-fx-one`
   later re-solves the box alone against its containing block. The walk
   cannot know the containing block (positioning lives in projloop's rows),
   and a spent percentage cannot be resolved again. Against the parent:
   `height: 50%` in a 60px block with 10px padding was 40px placed but its
   child 15px (`z` 24, not 29); under an `auto` parent the child was `auto`
   (9, not 24); a box between `top` and `bottom` had `auto` for its
   children (9, not 39).
3. The `bm-content-block` guard on D2021's clamp: no walk before this change
   read a line total with a percentage child still to resolve (the prelude
   spends them first), so no fixture told the guard from its removal (§56.5).
   D2027's re-walk runs after the text pass, and there the guard was only
   half of the rule: the walk handed children the line total itself as a
   definite height (an inline flex column at `height: 100%` beside a 30px
   inline-block in an `auto` paragraph was 30px tall, its `y` at 27 where
   the length form's is 9).

### 58.3 The fix (kin only)

- `bm-clamp-container` (nome.blocklayout): in the resolve walk, after the
  box's own percentages and `border-box` conversion, a flex or grid
  container's definite, non-line-total height is written clamped
  (`bm-clamped-block`), its `height-zero` fact following. Every reader of the
  size cell -- the row's `own`, the column's `content`, its pagination
  sites, the grid's rows -- then reads the used height; clamping again is a
  no-op. A flex item's base size is unchanged where its height is a length
  its limits do not clamp; one they do gets the clamped size as its basis
  (9.2 step 3's hypothetical main size is that clamp, so only a shrinking
  line's distribution can tell, and the probes in 58.4 drew it alike).
- `bm-abs-pct`, `bm-abs-min-pct`, `bm-abs-max-pct`, `bm-abs-min-add`,
  `bm-abs-max-add`, `bm-abs-edges` (cold record fields 54-59, `sz-auto` by
  default; `td-cold-count` 60, `td-cold-width` 62): wherever the walk spends
  a block percentage it keeps it, the `calc()` lengths of the clamps and the
  `border-box` edges it took off. Only a box with a percentage height has a
  record already, so no record is added.
- `rd-fx-one` (nome.round): where the box's height was solved against its
  containing block -- a plan for `height`, `min-height` or `max-height`
  (`mp-has` 8, 28, 29), or the rest between the insets (which now also sets
  the plan's definite flag 256, so the walk hands it on where a percentage
  inset made the box a plan) -- the box's subtree is walked again
  (`bm-resolve-positioned`: `bm-resolve-blocks-in` with `cblock` the
  containing block's padding box, pend bit 32 carried to every descendant),
  and at each box `bm-abs-unstash` resolves what was kept against its
  containing block's height where that is definite, leaving the first
  walk's values where it is not. Nested absolute boxes are walked again by
  their own `rd-fx-one`, after their ancestor's (row order is tree order).
  A box between its insets whose cell held the text pass's line total is
  unmarked for that walk and marked again for its layout, which reads the
  mark as before. The kept cells stay, so every round's re-walk resolves
  against that round's containing block.
- (D2028) the walk reads a line total (`bm-content-block`) as `auto` for
  its children; D2022's clamp guard is that rule's half and is gone, the
  clamp applying to every definite height left.

Cost: no pass for a document without an absolute or fixed box whose height
depends on its containing block; for one, a walk of that box's subtree
beside the layout `rd-fx-one` already makes of it. The clamp is two
comparisons a flex or grid box in a walk that already ran.

### 58.4 Rows, mutants, gates

Engine rows (real face), each drawing its forms with the percentage or the
clamp and again with the length they resolve to, the two halves alike:
"D2026 a flex or grid container's height is clamped ..." (row max and min,
column, grid max and min, a wrapping row's `align-content`, an absolute
row's `height: 100%; max-height: 50%`; main `0,47 0,59 | 0,7 0,19 | 0,47
0,59 | 0,47 0,59 | 0,9 0,19 | 0,35 0,47 0,59 | 0,57`); "D2027 an absolutely
positioned box's children take their percentage heights of its height ..."
(a child, a grandchild, under an `auto` parent; `border-box`, min, max,
`calc()`; between insets, a percentage inset, fixed; an inline flex column
beside the box's text; a content-height containing block on page two; main
24, 16, 9, 24, 24, 24, 26, 9, 29, 9, `5,9`, 29); "D2028 a paragraph's line
total is no definite height ..." (an `auto` and a `max-height: 20px`
paragraph; main draws them alike, as it has no re-walk -- the row is
D2027's regression guard).

Mutants, each in a throwaway worktree (removed after), emitted with the
mutant confirmed in `gen/go`, run remotely (`engine:D202`):

| Mutant | Run | What caught it |
|---|---|---|
| M1 `bm-clamp-container` returns at once | 52914601321 | D2026, every form at main's values |
| M2 `bm-abs-unstash` never called (pend bit 32 unread) | 52914601165 | D2027, every form at main's values |
| M3 `rd-fx-one` never walks the subtree again | 52916450618 | D2026's absolute row (57), D2027 every form |
| M4 the rest between the insets does not ask for the walk | 52914599306 | D2027's inset forms (9, 29, 9, `5,9`) |
| M5 the line-total mark not cleared for that walk | 52914599585 | D2027's inline flex column (`5,9`) |
| M6 the walk reads a line total as definite (D2028 dropped) | 52915386431 | D2028 (`5,27`, `5,17`) |
| M7 the insets' height not marked definite (flag 256) | 52915385663 | D2027's percentage inset (29) |
| M8 the clamps' percentages not kept | 52915386106 | D2027's min and max (24, 24) |
| M9 the `border-box` edges not kept | 52915385309 | D2027's `border-box` child (33) |

(M3 was first written as a dropped call that did not compile, run
52914600795, not counted; rewritten as a gate that never fires.)

Probed by hand and alike in both forms (not rows): an absolute flex column
and grid with percentage children, a stretched item's percentage grandchild
in an absolute flex row, an absolute box's percentage table and
inline-block, a flex item that is itself a clamped flex container (row,
column with and without shrinking, grid item), `max-height: 0`, an
inline-flex container, `border-box` containers.

Gates: run 52914177310 (base 8d7218583, main after D2023-D2025; this change
rebased on it): `engine`, `unit`, `identity`, `limits`, the flex and grid
modules (`flexline`, `flexcross`, `flexmain`, `gridplace`, `gridtrack`,
`subgrid`, `gridline`, `gridgap`), `positioned`, `absolute`, `running`,
`pagebox`, `harnesses`, `driver`, all 8 `eagerwin:--loop` groups, what `bb ci
reach` names (`bg-stream`, `bglazy`, `cascade`, `computed`, `shape`),
`fragassert`, `driverboxtree`, `driverrows`, `check`, `values`, `tables`:
PASS, no FAIL. The inventory: 1915 inputs, 0 changed, the four hosts agree
(expect identical; also 0 changed against bb91c4a70 before the rebase, run
52911441908, whose only failure was the D2027 row's page prefix, fixed
after): no tracked input has a clamped flex or grid container, or a
percentage below an absolute box whose height depends on its containing
block. Locally on the tree before the rebase: `bb limits`, `bb unit` (1,962
laws a language), `bb api-diff`, `bb running` (20440 of 20440), `bb docs
--lint`.

### 58.5 Left

- None of (aa)'s items. Seen on the way, not changed: a `height: 50%`
  child of a stretched grid item's `auto` height in a 40px grid is nought
  on main and here alike (css-grid-2 11.1 would make the stretched area
  definite); not traced.

## 59. A float beside a page reference, lifted; a pinned paragraph's page (D2029-D2031)

D1958 (§35.5) made a unit's float with a unit's page reference the document's
`er-float` (`ew-float-forward`): a window's rounds start a reference whose
target another window holds from the forward table, the whole render's from
nothing, and seed 4353 (production's 64-page windows) and 4581 (1-page
windows) settled on different float layouts. It cost the realistic bench
books their windows.

### 59.1 The cost, measured first

The census (`bb eagerwin`) on main 8d7218583: two documents carry `er-float`
in the document mask, realistic/24 (26 units, 198 pages) and realistic/96 (98
units, 782 pages). No tracked input, small document, ledger or bench book
does (the tracked inputs' 32 is one skeleton float). Both books rendered whole
on the production route.

### 59.2 The cause: not the forward table

With `ew-float-forward` answering 0 on main:

* 4353 at its own 214 units and at 1,200: the 1- and 2-page windows (39/29,
  206/157 windows) and the production route equal the whole render. What
  D1958 saw is gone on this tree (the frame path's float and widow rules of
  D1994-D2001 came after it).
* 4581 (192 units, `tc-page, floats, breaks`): the 1-page windows differ on
  page 22, the 2-page windows and the production route are equal. In the
  whole render u151, `break-inside: avoid-page` after u150's 60 mm right
  float, is laid out narrow on page 22, where no float is; in the windows it
  is wide.
* THE SAME DOCUMENT WITH ITS 19 REFERENCES WRITTEN AS PLAIN TEXT, each the
  whole render's letter through `attr()` (block/pin-lost-refused): no page
  reference is left, the census admits it on main, and main's own 1-page
  loop differs on the same page in the same way (139,649 bytes against
  139,654). The decline hid a cause that needs no page reference.

The trace (the Go arm instrumented: each window's anchor unit, cut, rounds and
D1069 pins, and `pj-unsettled-cuts`' marks): the whole render settles in 4
rounds with one paragraph pinned, u151. The window anchored at u116 pins it
too, marks its page no cut (D1991, `pl-token-unsettled`) and cuts at u143;
the window anchored at u143 cuts at u150; the window anchored at u150 -- which
holds the float's page and u151's -- settles in 5 rounds with no pin, u151
wide on the next page, and commits it. D1991's premise was that a window
gives the whole's tie-break when it holds the page the pinned rows came from;
it does not: a pin is the union of a cycle's rows, and the cycle depends on
the rounds before it (round 0 lays every page out unbanded, from wherever the
render starts).

Which settlement is right: neither, by SPEC 2.2.1 (a pin is the round
loop's tie-break, rows no one layout gives); the reference is the whole
render. Making the whole render's pin independent of its history would change
D1069 and every whole render that pins; seeding a window's rounds with the
whole's history needs the whole. So the windows decline where their own rounds
show the hazard, and the page-reference decline goes.

### 59.3 The design (D2029, D2030)

* `ew-float-forward` is removed (`nome.eagerwin`): a unit's float beside a
  unit's page reference is no document reason.
* A WINDOW THAT PINS A PARAGRAPH IT DOES NOT COMMIT NAMES IT TO THE NEXT
  (`nome.pull`, cursor cells 280-286, `pl-head` 161 -> 288): `pj-unsettled-cuts`
  now lists the paragraphs laid out against rows their placements do not give
  (a pin, or D1742's `tread` settlement); once `pl-pages` has cut the window,
  `pj-pin-carry` (`nome.projloop`) names each one placed after the committed
  pages and on none of them -- its unit (a suffix index) and its box's rank
  past the unit's principal box (`pl-pin-name`, `pl-pin-keep`) -- and the
  commit moves it down, rebased onto the next suffix (`pl-unit-advance`).
* THE WINDOW THAT COMMITS A PAGE IT IS PLACED ON MUST PIN IT TOO: else the
  document declines, `pl-pin-lost` (104), in the count pass, before any byte.
  So does a named paragraph whose unit the cut passed, or which lands on a
  page an earlier window committed. A window that pins a second paragraph
  past its cut while one is named declines `pl-pins-two` (105). A window that
  places the named paragraph after its committed pages, or not at all, names
  it on.
* D1991's mark stays: a pinned paragraph's pages are no cut.

4581 now declines 104 at 1- and 2-page windows (the 2-page windows were
equal; the rule is the windows' evidence, not the outcome). Seed 60103,
D1991's fixture, stays windowed and equal (63 and 46 windows at 252 units, 87
and 61 at 307): the window committing its pinned item pins it.

### 59.4 Fixtures and laws

* block/pin-lost-refused (`kin/scripts/blockdoc.py`): 4581's plain-text form;
  `bb eagerwin --loop` requires a `-refused` block document declined.
* `fuzz-known.txt`'s `fixed` rows 4581 and 4353 keep (4581 now passes by
  104, 4353 by equal windows); their reasons say so.
* The loop now requires the realistic books windowed (`ewslice.go`: at least
  two windows at each size, as the bench books), where D1958 required them
  declined.
* Laws: `test-a-float-beside-a-page-reference-is-carried` (eagerwintest: no
  unit or document reason, admitted), `test-a-pinned-paragraph-past-the-cut-
  is-named-to-the-next-window` (ewlooptest: naming, refusing a second,
  rebasing at the commit, a passed unit lost, nothing named nothing carried).

### 59.5 Windows regained; memory and time

The census after: EW5 admits 9 books (was 7; tracked 946, small 200
unchanged), realistic/24 and /96 with no reason. With the lift alone (before
D2030) and with it, both books are the whole render byte for byte at 1- and
2-page windows (realistic/24 90 and 98 windows, realistic/96 413 and 406) and
on the production route. No block fixture, bench book or realistic book pins
a paragraph in any window (the Go arm instrumented), so D2030 costs them
nothing.

Go, GOGC=20, `/usr/bin/time -l`, the production default (64-page windows)
against `eager-window-pages` 1,000,000, on a machine at load 12-20 (CPU and
wall noisy; instructions retired are the steady number). Same SHA-256 each
pair:

| | pages | footprint MiB | max RSS MiB | instructions G | CPU s |
|---|---|---|---|---|---|
| realistic/24 windowed | 198 | 94 | 121 | 124.7 | 8.9 |
| realistic/24 whole | 198 | 114 | 135 | 35.4 | 2.5 |
| realistic/96 windowed | 782 | 163 | 187 | 650.3 | 44.0 |
| realistic/96 whole | 782 | 381 | 464 | 174.2 | 12.0 |
| realistic/96 on main (declined) | 782 | 385 | 438 | 208.2 | 13.6 |

So the book of 782 pages keeps 57% less (163 against 381 MiB) and takes 3.7
times the instructions. The time is the forward table's: realistic/24 lays out
two count passes and the write pass, four windows each, every window 49-83
pages (64 and its replay and spare) in 4-6 rounds, about 3.4 times the
whole's page layouts; bench book96 (no page reference, one count pass) was 1.7
times (D1920). On main the census and the decline cost 34 G before the whole
render. Not attempted here: fewer count passes (a pass whose table moved only
past a window's pages could skip it).

### 59.6 Mutants

Each in a throwaway worktree off the change, removed after:

* `pj-pin-carry` answering 1 at once (no check): run 52921140202 --
  `eagerwin:--fuzz`'s fixed 4581 row unequal (`FAIL fixed repro`), and
  `eagerwin:--loop:--group:block` block/pin-lost-refused windowed (26 and 18
  windows) and unequal in Go, Rust, Java and C#. RED.
* `ew-float-forward` restored (main's `nome.eagerwin`): run 52921141499 --
  `unit` (`test-a-float-beside-a-page-reference-is-carried`, Go and Rust) and
  `eagerwin:--loop:--group:realistic` (`realistic/24: the 1-page windows
  declined`). RED.
* `pl-unit-advance` not rebasing the named unit, and `pl-pin-keep` taking a
  second paragraph: `kin/scripts/unit go` locally, the new ewlooptest law
  each. RED.

### 59.7 Gates, inventory, hunts

Rebased onto main 6fdaf98d0 (D2026-D2028; no conflict, the generated code
unchanged by the rebase). Run 52922492784: `engine`, `unit`, `identity`,
`limits`, `floats`, `harnesses`, `driver`, `eagerwin:--loop` (8 of 8 groups;
realistic/24 90/98 windows and realistic/96 413/406, equal in Go, Rust, Java
and C#; the realistic-96 job took 66 of its 90 minutes), `eagerwin:--fuzz`,
`eagerwin:--flows`, `bg-stream`, `bglazy` (what `bb ci reach` names): PASS,
no `FAIL`. Its four `eagerwin:--fuzz:...:--shard:K/4` hunt jobs passed their
gate step (0 failures each) and failed only the artifact upload, which
refuses a `/` in the name; the same hunt ran again unsharded. (A `--with`
list of two features cannot be a gate token either: the cache key refuses
its comma, run 52920989136.) Inventory against 6fdaf98d0 (the same run):
1,915 inputs, 1,915 byte-identical, the four hosts agree, VERDICT PASS -- no
whole render changes. Locally on the rebased tree: `bb unit` (1,963 laws a
language), `bb limits`, `bb api-diff`, `bb eagerwin`: exit 0, no `FAIL`.

Hunts. Local, before the rebase: 335 `tc-page` seeds of 100014-101497 with
the decline lifted and no D2030 (96 windowed, 0 failures), then 600 seeds
with both `tc-page` and `floats` (100026-110382) with D2030 (152 windowed, 3
failures, 51 whole renders at the rounds limit); 30 more such seeds at 1,200
units through the production route against the whole (6 windowed, all
equal). The 3 failures minimized to repros with neither a page reference nor,
for one, a float, and each fails on main 8d7218583 as well (`repro` rows,
ROADMAP parking lot (ac)-(ae)): the lifted decline only hid them in documents
that also had both. Remote run 52924304834: `eagerwin:--fuzz` (the fixed set,
the three new repros reported known), `eagerwin:--fuzz:--seeds:1000:--from:
100000:--with:tc-page` (228 seeds, 67 windowed, 0 failures) and the
unfiltered `eagerwin:--fuzz:--seeds:1000:--from:100000` (1,000 seeds, 234 windowed, 2 failures, 24 whole renders at a limit: 100227 at 1- and 2-page windows, 100336 also on the production route, neither with a float, both failing identically on main 8d7218583 -- not minimized within the budget; `repro` rows, parking lot (ag), (ah)). Neither touches D2029 or D2030: the hunt's failures are all pre-existing.

### 59.8 Left

* A whole render that pins a paragraph which no window pins is not caught:
  D2030 reads the windows' own pins (none found in the hunts).
* The forward table's passes cost the realistic books 3.5-3.7 times the
  whole render's instructions (59.5).
* Parking lot (ac)-(ah), pre-existing on main.
* `fuzz-known.txt`'s `repro 30328` now passes (D1954 hunt (o)); the run says
  take it off -- left to its owner.
## 60. §57.5's and §58.5's leftovers: a stretched grid item's percentages, a target in an atomic inline, a label's inline target (D2032-D2034)

Three whole-render leftovers, every host. Reproduced on main 6fdaf98d0 with
a scratch Go probe over the generated Go (the engine rows' `glyphsOf` for
glyph positions, `Render` for page references and destinations).

### 60.1 The spec reading

css-grid-2 11.1 (a grid area is its items' containing block), 6.6 and
css-align-3 6.1 (`normal` behaves as `stretch` for a non-replaced grid item,
which takes the stretch-fit size of its area less its margins, within its
`min-height`/`max-height`), css-sizing-3 4.2 (a stretch-fit size against a
definite containing block is definite): an `auto` item stretched in a 40px
grid's `auto` row is a definite 40px, so its `height: 50%` child is 20px.
css-flexbox-1 9.8 item 1 says the same of a single-line flex container's
stretched item (D1414 already did it; probed alike here, `z` at 29 in both).

css-gcpm-3: an element's page is that of its first box. An atomic inline is
monolithic (css-break-3 4.1), so every box inside it, and the atomic itself,
is on the page of the line of its parent's paragraph that holds it (or, when
atomics nest, the line holding the outermost one).

### 60.2 The causes

1. (D2032) The resolve walk hands a grid item whose area is definite before
   the rows are sized (`bm-grid-area-of`, pend bit 16) that area as its own
   containing block, but the item's `auto` height stayed `auto` for its
   children: the stretched size (`bm-stretched-block`) was asked only of a
   flex row's items (`bm-stretch-cb`), and the kept-percentage path
   (`bm-grid-waits`, bit 8) only for an area NOT yet definite. So `z` after a
   `height: 50%` child was at 9 (the child nought), where the length form's
   is at 29 -- in an `auto` row, a 40px track, with margins and padding (19),
   a `max-height` (9), `border-box` (19), and a grandchild (9).
2. (D2033) `xp-inline-mark` marked only inline boxes (inner `flow`), and
   `tp-inline-anchors`' walk stops at an atomic inline. A target inside an
   atomic -- an inline span, a blockified flex item, a block -- is in a
   paragraph that is laid out after the round loop (the atomic's own lines),
   which has no fragment row in the rounds, so `xp-inline-anchors` found no
   page and `xp-page-index` gave the next block's (3 where the line is on
   2). The atomic itself with an `id` likewise: its box has no first
   fragment in the rounds. Links were already right (by the time they are
   written the atomic's lines are placed).
3. (D2034) D2024 made a bookmark label's `target-counter(..., page)` read
   the inline records (`pcx-inline-anchors` over `xp-page-index`), but only a
   scratch sweep had exercised it.

### 60.3 The fix (kin)

- `bm-resolve-blocks-in` (blocklayout): a grid item with a definite area
  (bit 16) and an `auto` height hands its children `bm-stretched-block`
  against the area: the area less its block margins and edges, clamped by
  its `max-height`/`min-height`, `auto` where it is not stretched (`align-self`
  other than stretch, an `auto` margin, orthogonal).
- `xp-inline-mark` (pageref) lists, besides inline boxes, an in-flow atomic
  inline asked of itself (`xp-in-flow-atomic`: outer `inline`, inner not
  `flow`, and not a float's, abspos box's or footnote's placeholder by its
  used `float`/`position`), and -- where the document has an atomic -- every
  box asked of (an `id`, a `bookmark-level`) whose outermost in-flow atomic
  ancestor exists (one memoized pass over the parents). `want` is pairs
  `[box holder]`, the holder the outermost in-flow atomic ancestor-or-self
  (the box itself where it is in none); a holder is marked
  `bm-inline-wanted`.
- `tp-inline-anchors` (textpass) takes `facts` and, in a paragraph's walk,
  also collects a marked in-flow atomic kid (`af-flow` 1), matched by its
  object character only (an anonymous one, an inline table's wrapper, has
  no node to be after). `pa-place-line` (para) treated an atomic whose
  `bm-anchor-line` was not -1 as a float's or abspos box's placeholder and
  did not place it; an in-flow one is ordinary now whatever the cell holds.
- `xp-inline-anchors` reads each pair's HOLDER's line in the holder's
  paragraph (`xp-holder-para`: an atomic's is its parent's). `xp-inline-places`
  keeps an inline box's own line in its own paragraph (placed after the
  loop, so a target on an inline-block's second line lands on that line, as
  before) and uses the holder's otherwise.
- projloop passes `kids` to `xp-inline-mark` (one argument; no other
  projloop change, pull.kin untouched).

Cost: none without an atomic inline (the second pass is skipped); with one,
one pass over the boxes for the parents and their outermost atomics. A cold
record for each holder.

### 60.4 Rows, mutants, gates

Engine rows (each against an oracle the engine already trusts, not a pinned
number): "D2032 a grid item stretched to a definite area is its children's
definite containing block ..." (six forms drawn with the percentage and with
the lengths they resolve to; main `0,9 | 0,9 | 0,19 | 0,9 | 0,19 | 0,9`);
"D2033 a page reference to a target in an atomic inline names the page of
the line holding it ..." (nine forms, each the block form's page by D2023's
`pageOf`; main 3 each); "D2033 and a link to a target on an inline-block's
second line, and its outline entry, land on that line, as the block form's"
(main passes it: the guard for the places keeping the inline box's own
line); "D2034 a bookmark label's target-counter(..., page) to a span
mid-paragraph names its line's page, as with the span a block there".

Mutants, each in a throwaway worktree off bae07afe6 (removed after),
emitted with the mutant confirmed in `gen/go`, run remotely (`engine:D203`):

| Mutant | Run | What caught it |
|---|---|---|
| M1 the stretched size never asked for a bit-16 item (main) | 52926998339 | D2032, every form at main's values |
| M2 the area itself, not less margins and edges nor clamped | 52927013463 | D2032 (`0,39 | 0,29 | 0,39` for margins, max, `border-box`) |
| M3 no holders (`xp-inline-mark`'s second pass off) | 52927025467 | D2033 page references (3 but the atomic itself) |
| M4 the text pass does not write an atomic holder's line | 52927036304 | D2033 page references (3 each) |
| M5 `pa-place-line`'s placeholder test unchanged | 52927876136 | D2033's link row (the inline-block not placed) |
| M6 places read the holder's line for an inline box | 52927883721 | D2033's link row (`true false`: the link on the atomic's top) |
| M7 an anonymous holder matched by node order too | 52927895105 | D2033 page references (the inline table: 1) |
| M8 a label's page ignores the inline records | 52927904558 | D2034 (`3 2`) |

Gates: run 52934737141 (base 05d52ed20, main after D2029-D2031 and the CI
slug fix; this change rebased on it): `engine`, `unit`, `identity`, `limits`,
the grid and flex modules (`gridplace`, `gridtrack`, `flexline`, `flexcross`,
`flexmain`, `subgrid`, `gridline`, `gridgap`), the page-reference gates
(`xref`, `outline`, `dest`, `link`, `annot`, `counters`, `footnote`,
`stringset`), `fragassert`, `linebox`, `driverboxtree`, `driverrows`,
`check`, `harnesses`, `driver`, all 8 `eagerwin:--loop` groups,
`eagerwin:--fuzz`, and what `bb ci reach` names (`bg-stream`, `positioned`,
`absolute`, `bglazy`, `cascade`, `computed`, `shape`): PASS, no FAIL. Run
52926644575 on base 6fdaf98d0, before the rebases: the same set, PASS. The
inventory (run 52934737141): 1,915 inputs, 0 changed, the four hosts agree
(also 0 against 6fdaf98d0): no tracked input has a percentage below a
stretched grid item in a definite area or a page reference, link or
bookmark into an atomic inline. Locally on the rebased tree: `bb unit`,
`bb limits`, `bb api-diff`, `bb eagerwin`, and the cheap sweep.

### 60.5 Left

- A column flex container's flexed item (`flex: 1` in a 40px column) does
  not hand its children a definite height: a `height: 50%` child is nought
  (css-flexbox-1 9.8 item 3: a definite flex basis in a definite main size
  is definite after flexing). Not 9.8 item 1's cause; not traced.
- Floats, abspos boxes and footnotes inside an atomic are not holders (their
  own placeholders keep the cell); a target in a float inside an
  inline-block takes the inline-block's line (correct: the float is laid
  out with it), but a target in an inline-block inside an abspos box inside
  another inline-block takes the outer inline-block's -- not probed.

## 61. The plain hunt's repros, and the two flows' fixpoints (D2035-D2037)

Parking lot (ac)-(ah) (§59.7, §59.8): the repros of D2031's hunts that gave
wrong bytes on the production route. Each reproduced on main 05d52ed20 with
the Go arm built alone from the tree (`ewslice.go`'s `--fuzz` and `--flows`
rows on one document), then cut down: ewfuzz.py's feature ddmin, then a
ddmin over the document's unit lines.

### 61.1 (ah) 100336: a `::before` in an anonymous block (D2035)

Minimized to `100336 --units 207 --only bm-labels,slot`, then to two units:

    a.bm1 { display: block; bookmark-level: 2;
            bookmark-label: target-text(attr(href), before) }
    .dcn::before { content: 'X. ' }
    <div id=u206 class=dcn>ipsum <a class=bm1 href='#u206'>eiusmod</a></div>

The whole render titles the outline entry `X.`; every window, the
production route included, writes an empty title. The whole render reads a
label's `target-text()` from the generated node (`ef-label-source`); a
window writes T in, which the window holding the target recorded from the
`::before` BOX (`xp-fwd-texts` -> `mg-pseudo-child`). The label's `a` is a
block, so u206's inline run -- the `::before` box among it -- is an
anonymous block's (CSS 2.1 9.2.1.1), a grandchild of u206's box, and
`mg-pseudo-child` looked only at the box's children. Not window-only: a
content list's `target-text(url, before)` of such a target was empty in the
whole render as well (`ref [X.]` against `ref []`).

Fix: `mg-pseudo-child` looks into the anonymous blocks (box element -1) of
the element's box. SPEC 2.3 (the outline titles) says where the text is read.
Fixture `block/bm-target-before` (`kin/scripts/blockdoc.py`, in `bb
eagerwin --loop`'s block group): odd units label their own `::before`, even
ones a far unit's; 29 and 18 windows, equal at both sizes and routed; before
the fix unequal at both and routed. `fuzz-known.txt`: `fixed` 100336.

### 61.2 (ag) 100227 and (ae) 109182: a late node's box (D2036)

(ag) minimized to `100227 --units 193 --only strings,text-transform,forms`,
then 15 units: `.sp { string-set: part content(before) ' ' content() }`,
`.sf { string-set: part content(first-letter) }` on an inline `<span>`
(which assigns the empty string: a span has no `::first-letter`), and a
`<details open>` before the spans. `@top-center { content: string(part,
start) }` on page 2: whole a run of the page's text, windows `1. Part 131`.
(ae) `109182 --units 74 --only strings,forms` is the same document class.

Cause: an element with no box of its own (the span: its boxes are its
lines') is assigned at the first box, in box order, of a node at or after it
(`mg-assigned-scan`, `mg-assign-index`'s suffix minimum), by NODE ID.
`<details>`' shadow tree is made after the tree (`sr-ua-details`): ids past
every element, boxes early in rank. So every boxless assignment after a
details element was on the details' page -- D1996 (q)(3) fixed it for an
element WITH a box and left the boxless ones. D2019 had fixed the same for
page references (`xp-page-index`): a late node counts at its nearest ancestor
made in order. Fix: the same in both assignment readers (`mg-late-from`,
`mg-in-order`; a late element with no box reads its in-order ancestor's).
Named strings and running elements alike (`mg-assigned-of`). SPEC 2.3's
paragraph on nodes made after the tree says so.

Law: `test-an-assignment-is-on-its-own-box-s-page` (margintest) extended --
a late node before the boxless element in the tree is not after it (the
last page, where it was the late node's page 0), and one inside it counts
there; the walk and the index alike. `fuzz-known.txt`: `fixed` 100227 and
109182.

Left, not a window difference: `start`'s "first element on the page"
(`rn-leads`) asks only the boxes whose FIRST page is the page, so a block
continued from the page before does not stop a later boxless element from
leading it (109182's span leads page 4 behind u71's continued lines, both
routes alike). Parking lot.

### 61.3 30328

`repro 30328 --units 203 --only forms,rows` is equal at 1- and 2-page
windows and routed on main 05d52ed20 (D2031's fixed run saw it): now a
`fixed` row, its fix not bisected (`forms` writes a `<details>`; D1996
(q)(3) is the likely one).

### 61.4 (ad) 108527: two fixpoints, not fixed (D2037)

Minimized (unit ddmin) to 11 units of `108527 --units 176 --only
headings,floats,pfloat,breaks`, then a word/rule ddmin; the repro needs page
floats (`float-reference: page`, top and bottom), two left floats that
break across pages (108 and 62 mm, 30% wide) and a right one. The last
unit, u174, opens with its own 62 mm left float, at the foot of page 3 (two
lines' room).

* Flow 0 (the whole render): u174's two lines full width on page 3, its float
  deferred to page 4.
* Flow 1 (the named-page flow, every window): u174's three narrowed lines on
  page 4 beside the float, page 3 ending a unit earlier.

Both are fixpoints of the round map. With `pj-page-local-on` answering 0
(no page-local fit, D1471/D1676) flow 0 settles where flow 1 does, on the
repro and on the whole 176-unit document: the difference is the path. The
Go arm instrumented (each round's bands, each page-local re-fit): round 0
lays u174 out unbanded beside the rest of the earlier 108 mm float, rows
(-17955, 2457) on both flows. Flow 1 corrects a whole round later: broken
against those rows, u174 has three lines, does not fit, moves whole to page
4, where its own float bands it (0, 14997); rounds 3-5 cycle through (0,
3215) and settle on (0, 14997) at round 6. Flow 0's page-local fit inside
round 1 re-breaks u174 against the rows of page 4 (1890, 16887), the
re-break moves it back to page 3 whole, and the fit re-breaks it against
page 3's rows -- none, its float deferred -- which give none back: settled
at round 2.

The sequential answer (CSS 2.1 9.5.1: lines after a float that moved on
stay where they fit, as a single pass lays them; nome's own simple case, a
spacer and u174 at the page foot, puts the lines on page 1 and the float on
page 2 on both flows) is flow 0's. Making the frame path find it needs the
page-local fit on the frame path, or a tie-break between fixpoints that both
flows apply -- a design change to the round loop, not attempted here. The
repro stays a `repro` row, its reason updated; ROADMAP parking lot (ad).

### 61.5 (ac) 106802

ewfuzz.py's minimizer leaves it as recorded (`--units 460 --only
sides,spread,footnotes,floats,long,line-height`, 39 probes, none smaller
failing). Unequal at 1- and 2-page windows, routed equal; not diagnosed.

### 61.6 Mutants, gates, inventory

* D2035 removed (the tree before it): block/bm-target-before unequal at 1-
  and 2-page windows and routed, `fixed` 100336 unequal. RED.
* D2036 removed: `fixed` 100227 and 109182 unequal. RED. `mg-in-order`
  answering its own node: the two rows survive (a late node's box is still
  kept out of the suffix minimum, which is what they need), and the
  extended margintest law goes RED (`kin/scripts/unit go`).

Rebased onto main 540e9427f (D2032-D2034; the generated code unchanged by
the rebase). Run 52943513784: `engine`, `unit`, `identity`, `limits`,
`driver`, `eagerwin:--loop` (8 of 8 groups), `eagerwin:--fuzz`,
`eagerwin:--flows`, `bg-stream`, `bglazy` (what `bb ci reach` names for
`nome.margin`): PASS, no `FAIL`; the fixed run's four new `fixed` rows pass,
106802 and 108527 reported known. Inventory against 540e9427f (the same run):
1,915 inputs, 1,915 byte-identical, the four hosts agree, VERDICT PASS -- no
tracked input has a block-child target of `target-text(url, before)` or a
boxless assignment after a `<details>`. Locally: `bb unit` (1,963 laws a
language), `bb limits`, `bb api-diff`, `bb eagerwin`: exit 0, no `FAIL`.

### 61.7 Left

* (ad): two fixpoints; the page-local fit on the frame path, or a tie-break
  both flows apply (61.4).
* (ac) 106802: not diagnosed.
* (ai): `start`'s leading test and a block continued onto the page (61.2).

## 62. §60.5's leftovers: a column's flexed item, a percentage below a stale size, a target in an absolutely positioned box (D2038-D2040)

Two whole-render leftovers from §60.5, every host. Traced on main 540e9427f
(rebased onto efe332d1a, D2035-D2037) with scratch Go probes over the
generated Go: the engine rows' `glyphsOf` (each glyph run's first x,y in
px, real face, 10px/12px lines, a 400x100px medium) and `ce`/`dests` (page
references read by rendering the number back as a string; links' and
outline entries' pages from the file).

### 62.1 The spec reading

css-flexbox-1 9.8: "If the flex container has a definite main size, a flex
item's post-flexing main size is treated as definite, even though it can
rely on the indefinite sizes of any flex items in the same line." In a
column the main size is the height: an item of a column whose height is
definite (a length, a percentage of a definite block, clamped by its
limits, or itself such an item) is of a definite height once flexed, and
its children's percentage heights resolve against that height -- whatever
its own `height` (`height: 10px; flex: 1` in a 40px column is 40px, and
its `height: 50%` child 20px). The flex base sizes and automatic minimums
were found with those percentages indefinite, so resolving them does not
flex the item again. A column with no definite height (an `auto` one, or
`min-height` only, D2022's reading) leaves its items indefinite. An
orthogonal item's height is the column's cross size, which 9.8's first
item, not this one, answers.

CSS 2.1 10.1/10.6.4 and css-gcpm-3: an element's page is that of its first
box, and an absolutely positioned box is placed against its containing
block (the nearest positioned ancestor's padding box, the initial
containing block where there is none; the page area for a fixed box): with
`top` and `bottom` both `auto`, at its static position; with `top`, from
the block's start; with only `bottom`, from its end. An atomic inline holds
what is laid out with it (D2033), which an absolutely positioned box inside
it is only where its containing block is the atomic or inside it.

### 62.2 The causes

1. (D2038) The resolve walk handed a column's item its own height cell --
   `auto` for `flex: 1`, the specified length otherwise -- so a `height:
   50%` child of `flex: 1` in a 40px column was nought (`z` at 9; the length
   form's 29), and of `height: 10px; flex: 1` 5px (14). No later pass
   re-resolved it: D1457's kept percentages (`bm-resolve-blocks-keep`,
   resolved by `rd-stretch-pcts` against an unpaginated layout's sizes)
   were asked only for a stretched item of a row whose block size layout
   decides (pend bit 2). Not 9.8 item 1's cause (D1414, rows).
2. (D2039) `rd-stretch-pcts` laid out once. A kept percentage resolved
   there can make a box below it definite whose own layout sizes ITS items
   -- a `height: 100%` column inside a flexed item or a stretched row item
   -- and the pass then resolved that column's item's kept child against
   the same layout's size for it, taken with the column `auto` (its
   content, 12px): 6px (`z` at 15, the length form's 29). The same in a
   D1457 row on main.
3. (D2040) The rounds do not lay out an absolutely positioned or fixed
   box's subtree (it is placed after the loop), so neither the box nor
   anything in it has a page there, and `xp-page-index` read the first box
   after it: a page reference to the box in a paragraph, or to an
   inline-block in it, named the paragraph's end (3) where its static
   position's line, and its link, are on 2; `top: 0` in a `position:
   relative` block from page one, 3 or 2 where its link is on 1; `bottom:
   0`, 2 where the block's end is on 3; a fixed box 2, not 1. And D2033's
   holder chain ran up through such a box: §60.5's form (an inline-block in
   a `top: 0` box in an inline-block, the containing block outside both)
   named the outer inline-block's line (2), not the box's page (1). Links
   and outline entries were right everywhere (written after the box is
   placed; `xp-inline-places` keeps an inline box's own line, and a block
   target its own placement).

### 62.3 The fix (kin)

- `bm-pend-col` (blocklayout): pend bit 64 for a flex column's items where
  its main size is definite (`inner`, already clamped, D2026) or will be
  after layout (its children kept, `kpend` 5); only in a keeping walk.
  `bm-flexed-item`: an in-flow, non-orthogonal item. Such an item's `inner`
  is `sz-auto` for its children (its height cell, if any, is not the flexed
  one), its `kpend` 5 (children's percentages kept), and it is marked
  (`bm-set-flexed`, `bm-border-box` bit 524288, spare; bits up to 262144
  were taken). `rd-stretch-pcts` resolves the kept percentages against its
  first fragment's size, and `bm-resolve-stretched` holds a marked item at
  that size as its `min-height` too (D1457 already made it the
  `max-height`), so the second layout neither shrinks nor grows it (a
  `height: 60px` item shrunk to 30px beside a 20px one: without the
  minimum, 31px and the sibling moved, `y` at 36 not 39).
- `rd-stretch-pcts` (round): each pass marks the subtree of every box it
  resolved (`rd-sp-stale`); a box with kept children under a marked one is
  not resolved from that pass's sizes and asks for another layout, at most
  `rd-sp-passes` (4) in all; then what is kept is spent, as before. A
  document whose kept percentages need one layout lays out once.
- `xp-inline-mark` (pageref): with any absolutely positioned or fixed box,
  the parents pass runs (it ran only with an atomic) and finds each box's
  nearest SELF-PLACED out-of-flow ancestor-or-self (`xo`; `xp-self-placed`:
  in no in-flow atomic, fixed, or its nearest positioned ancestor outside
  that atomic). Such a box is a barrier to the atomic chain (`outer` -1
  below it), and every box asked of at or in it (an `id`, a
  `bookmark-level`) gets a PROXY pair after the others, a negative holder
  (`xp-proxy-of`): static (`top` and `bottom` `auto`) -- the line of the
  atomic around the box, or the box's own placeholder line; `top` set --
  its containing block's first page; only `bottom` -- its last; fixed, or
  no positioned ancestor -- the first page. A containing block in a line
  (a relative span, an atomic) is listed too, for its line's page.
- `xp-inline-anchors`: a line proxy reads its holder's line in its parent's
  paragraph (`xp-holder-para` now takes an out-of-flow placeholder's
  parent too); a page proxy, after every other record, reads its
  containing block's record or first (last) fragment page in the round, or
  its nearest ancestor's with one, else the first page. `xp-page-index`
  lets the first record for a node stand, so a box's own record wins.
  `xp-inline-places` skips proxy pairs (`xp-place-source` -1): the link is
  the box's own placement, as before.

Cost: none for a document with no flex column of definite height holding a
percentage, and none without an out-of-flow box for the page references.
With one: the walk reads each box's `position` once more (`xp-oof-box`) and
climbs from each out-of-flow box to its containing block; a further
unpaginated layout only where a kept percentage sits under a box sized in
the same pass.

### 62.4 Rows, mutants, gates

Engine rows, each against an oracle the engine already trusts:
"D2038 a flexed item of a column with a definite main size ..." (seventeen
forms drawn with the percentages and with the items at the lengths their
flexed sizes are; main (M1) `0,9 | 0,9 | 0,9 | 0,9 0,29 | 0,14 | 0,39 0,51 |
0,9 | 0,19 | 0,19 | 0,9 | 0,9 | 0,9 | 0,9 | 0,9 | 395,29 | 0,9 | 0,9`, the
indefinite and row-reverse forms alike); "D2039 a percentage column in a
stretched row item ..." (`10,29`; main 15, the one pass); "D2040 a page
reference to a target at or in an absolutely positioned box names the page
its link lands on ..." (thirteen forms, each document's page reference
against its own link's page: static, `top`, nested, held by a relative
inline-block, `bottom`, fixed with and without `top`, a relative span's
block).

Mutants, each in a throwaway worktree off the code commit (removed after),
emitted with the mutant confirmed in `gen/go`, run remotely (`engine:D203`,
`engine:D2040`):

| Mutant | Run | What caught it |
|---|---|---|
| M1 `bm-pend-col` never fires (main for D2038) | 52950143328 | D2038 at main's values, D2039 (`10,9`) |
| M2 only an `auto` height is a flexed item | 52950482154 | D2038's flexed height (14) and shrinking (`0,39 0,51`) |
| M3 the item not held at its size (`min-height`) | 52950765914 | D2038's shrinking form (`0,24 0,36`) |
| M4 a pending column's items not flexed items | 52950992486 | D2038's nested and inner-column forms (9), D2039 |
| M5 one unpaginated layout | 52951312629 | D2038's inner column (9), D2039 (`10,9`) |
| M6 no stale marking | 52951542959 | D2038's inner column (15), D2039 (`10,15`) |
| M7 no barrier | 52951835426 | D2040's §60.5 form |
| M8 no proxy pairs | 52952052981 | D2040, every form but the held one |
| M9 a static box's atomic not its holder | 52952268316 | D2040's box in an inline-block |
| M10 `bottom` reads the first page | 52952504672 | D2040's `bottom` form |
| M11 a positioned ancestor inside the atomic does not hold | 52954619702 | D2040's block containing block in an inline-block (`1 2`) |
| M12 an inline containing block not listed | 52953121063 | D2040's relative span |
| M13 a fixed box read as absolute | 52953416955 | D2040's static fixed box |

(M11 first ran, run 52952869830, against the row's held form alone, a
relative inline-block: the self-placed reading names the same line there
(the inline-block listed as the containing block), so it survived; the
block-in-an-inline-block row was added for it.)

Gates: run 52952428774 (base efe332d1a, main after D2035-D2037; this change
rebased on it): `engine`, `unit`, `identity`, `limits`, the flex and grid
modules (`flexline`, `flexcross`, `flexmain`, `gridplace`, `gridtrack`,
`subgrid`, `gridline`, `gridgap`), the page-reference gates (`xref`,
`outline`, `dest`, `link`, `annot`, `counters`, `footnote`, `stringset`),
`positioned`, `absolute`, `fragassert`, `linebox`, `driverboxtree`,
`driverrows`, `check`, `values`, `tables`, `running`, `pagebox`,
`harnesses`, `driver`, all 8 `eagerwin:--loop` groups, `eagerwin:--fuzz`,
and what `bb ci reach` names (`bg-stream`, `bglazy`, `cascade`,
`computed`, `shape`): PASS, no FAIL. The D2040 block-in-an-inline-block
row was added after that snapshot: `engine:D2040` on the final tree, run
52954372020, PASS. The inventory (run 52952428774): 1,915 inputs, 0
changed, the four hosts agree (expect identical; [data](data/d2038/inventory-summary.json)):
no tracked input has a percentage under a flexed column item or a page
reference into an absolutely positioned box. Locally (before the rebase,
on 540e9427f): `bb unit` (1,963 laws a language), `bb limits`, `bb
api-diff`; on the rebased tree `bb eagerwin`: exit 0, no FAIL. (A first
run of the set on 540e9427f, 52949707461, was cancelled when main moved.)

### 62.5 Left

- A percentage `min-height`/`max-height` under a stretched row item (D1457)
  or a column's flexed item is not kept, only `height`: `min-height: 50%`
  there is spent `auto` (on main too, rows alike).
- A grid inside a flexed or stretched item: its item's percentage child
  reads the item's content size (`z` at 15, the length form's 29; D1457
  rows the same on main). Not traced: the grid's `bm-grid-frozen` path.
- A page reference to an absolutely positioned box whose offset carries it
  past its containing block's first page (`top: 900px` in a block from
  page one: placed, and linked, on page two) names the first page; the
  rounds have no position for the box. A percentage inset reads the same.
- Seen on the way, not traced: two absolutely positioned boxes inside an
  atomic on page two's line are placed (and linked) on page one -- one with
  a static position in an inline flex container, and one whose containing
  block is a `position: relative` block inside an inline-block (so the
  D2040 row for that form compares against the inline-block's own page,
  not the link); and css-flexbox-1 4.5's automatic minimum is
  not held for a column item with a `height` shorter than its content
  (`height: 10px` beside a shrinking 80px item shrinks to 4px, on main too).

## 63. (ad) 108527: the frame path finds the sequential fixpoint (D2041-D2043)

§61.4 left fuzz 108527 (`--units 176 --only headings,floats,pfloat,breaks`)
with the whole render's two flows on two fixpoints of the round map: u174,
which opens with its own 62 mm left float at the foot of a page with two
lines' room, keeps two full-width lines there with the float deferred to the
next page on flow 0, and three lines narrowed beside the float on the next
page on flow 1 (the frame path), the page before ending a unit earlier.

### 63.1 Which answer (D2041)

The sequential one, flow 0's. A single pass lays u174's lines where they fit
and moves on the float that does not (CSS 2.1 9.5.1); both flows give that in
the simple case (a spacer and u174 at the page foot); flow 1's answer is a
fixpoint only because its first correction read rows a round late: round 0
laid u174 unbanded beside the end of an earlier 108 mm float, round 1 broke
it into three lines against those rows, three lines do not fit in two lines'
room (2|1 is refused by `widows: 2`), it moved whole, and its own float then
narrowed it there for good. Flow 0 is left as it is; the frame path is made
to find flow 0's answer.

Not by the page-local fit on the frame path: `fl-run` lays the frame path's
page tree (named pages, margin boxes, footnotes) whole, with no page step
and no unwind (`rd-pages-step`, `rd-page-unwind` are `rd-printed-break`'s),
so that is a rewrite of the frame path's layout. The frame path already
reaches flow 0's answers by probes taken at a fixpoint (D1967 a split
paragraph's widow, D1994 a paragraph pushed whole by its widows beside the
floats it left, D2001 an avoid box pushed whole beside its own float), each
keeping the answer a fixpoint of the round map. This one is D2001's case
with the widows, not `break-inside: avoid`, doing the push.

### 63.2 The probe (D2042)

Instrumented (the Go arm, `rd-avoid-probe-drops` at the settled round): u174's
paragraph is box 62, the ANONYMOUS block of u174's inline content (CSS 2.1
9.2.1.1: the `div` holds the float box and an inline run), whose parent box
58 (u174) holds the float. D1994's push probe skips it (it has rows of its
own on its page); D2001's finds no avoid ancestor. Taken as its own owner it
failed both of D2001's tests that read the box pushed: the float's parent is
58, not 62 (`rd-holds-float-on`), and the place it would have started is
read past its previous sibling, the float (`rd-push-probe-y` answers -1).

`rd-avoid-probe-drops` now takes, where no avoid ancestor holds the paragraph
and its `orphans` or `widows` is above one, the box its widows pushed:
`rd-push-owner`, the paragraph and each container it starts at the top of
its first page with nothing in flow before it (a float may come first: it is
placed apart), not past a root. Then D2001's tests as they were (the box at
its page's top, placed there once and complete, holding a float of its own
on that page, able to start on the page before, the paragraph without rows
at that offset there, the box fitting at the full width by
`rd-rows-saving`'s estimate), plus D1994's widows test at that place
(`rd-widow-pushed`: as many present lines as fit meet `orphans` and leave
fewer than `widows`). The probe drops the paragraph's rows; the next round
breaks it at the full width, two lines, which fit; the float, which does
not, is deferred, the rows stay none, and the loop settles on flow 0's
answer. Where the lines still do not fit, the box moves again and its
float's rows come back: the loop settles where it was. Frame path only, as
D1994 and D2001 (`widths` non-empty): flow 0's bytes cannot change.

SPEC 2.2.1 (the probes' paragraph) says so. kin: a local named `self` is
emitted `r#self` for Rust, which rustc refuses (3sln/kin#14); named `alone`.

### 63.3 Fixtures, mutants

* `block/fuzz-108527` (`kin/scripts/blockdoc.py`, `bb eagerwin --loop`'s
  block group): the 176-unit document. 29 and 18 windows, equal, routed
  equal, on Go, Rust, Java and C#. Before the fix (round.kin at efe332d1a):
  unequal at 1- and 2-page windows and routed, every host. RED.
* `fuzz-known.txt`: 108527 a `fixed` row (was `repro`).
* The 10-unit cut of it (units 165-174, ddmin over its unit lines with the
  flows differential): the declared-page copy is the document's after the
  fix, not before.
* Mutant `rd-push-owner` answering the paragraph (no climb): the 176-unit
  document's two flows differ again, and the 10-unit cut's. RED.
* Mutant `rd-widow-pushed` answering 1: survives. It is the case's
  definition, not its outcome: without it a paragraph at a page top that a
  forced break or a full page put there is probed too, its rows dropped, and
  the next round moves it back where it was -- the same bytes a round later.
  A guard on rounds, as D2001's `rd-rows-saving` is.

### 63.4 Gates, inventory

Rebased onto main 9baae993e (D2038-D2040; the generated code re-emitted,
unchanged by the rebase). Run 52963212245: `engine`, `unit`, `identity`, `limits`, `floats`, `driver`, `harnesses`, `eagerwin:--loop` (8 of 8 groups, block/fuzz-108527 among them), `eagerwin:--fuzz` (the 108527 `fixed` row passes), `eagerwin:--flows`, `bg-stream`, `bglazy`, `cascade`, `computed`, `shape` (`bb ci reach` for `nome.round`): PASS, no `FAIL`.
Inventory against 9baae993e (the same run): 1,915 inputs, 1,915
byte-identical, the four hosts agree, VERDICT PASS -- no tracked input has a
paragraph its widows push whole beside its own float on the frame path, and
flow 0 cannot change. Run 52953944911 (before the rebase, against
efe332d1a): the same gates and verdict. Locally: `bb unit` (1,963 laws a
language), `bb limits`, `bb api-diff`, `bb eagerwin`: exit 0, no `FAIL`.

### 63.5 (ai) (D2043)

css-gcpm-3 1.1 `start`: "If the element is the first element on the page,
the value of the first assignment is used. Otherwise the entry value is
used." A block continued onto the page (its fragment heads the page) is an
element on the page before the assigning one, and not its ancestor; so the
assigning element is not first, and `start` reads the entry value. That is
the reading, not a spec sentence: the spec does not say how a continued
fragment counts. `rn-leads` is built from `state`, each box's FIRST page
(`fr-box-state`), in `mg-assigned-scan` and `mg-assign-index`; a fix needs
each box's last page (or each page's continued boxes) threaded through the
string and running tables (`mg-string-table`, `mg-running-table`, the
window's `mg-held-tables` and `mg-string-carried`), and the windows must
read it alike. Not done here; parking lot (ai) stays, with the reading.

### 63.6 Left

* (ai) as 63.5.
* (ac) 106802: not diagnosed.

## 64. §62.5's leftovers: a column item's automatic minimum, a flex child's static position and a containing block in an inline-block, a kept percentage minimum or maximum (D2044-D2046)

§62.5's four, in the order asked; traced on 9baae993e with scratch Go probes
over the generated Go (glyph runs' first x,y on 400x100px pages; link
destinations and page references read as §62's rows read them), rebased
onto 34fa9d525 (D2041-D2043).

### 64.1 The spec reading

css-flexbox-1 4.5: a flex item's automatic minimum (not a scroll container)
is its content-based minimum: the content size suggestion (its min-content
size in the main axis, for a column its content height), capped by the
specified size suggestion (its definite `height`) where there is one, both
clamped by a definite max. `overflow` other than `visible`/`clip` makes it
nought, and an authored `min-height` replaces it. So a `height: 10px` item
holding one 12px line has a minimum of 10px, a `height: 30px` one 12px.

css-flexbox-1 4.1 / css-grid-2 9.2: an absolutely positioned child of a flex
or grid container is placed statically as the container's sole item -- in
its first fragment, wherever that is. CSS 2.1 10.1: a box's containing block
is its nearest positioned ancestor's padding box, wherever that box is laid
out (in an inline-block too).

D1457/D2038's reading extends to the limits: a percentage `min-height` or
`max-height` of an item that layout makes definite resolves against that
size (css-sizing-3 5.2.1c is the indefinite case).

### 64.2 The causes

1. (D2044) `bl-col-content` (D1860's content size suggestion) read only the
   item fragment's child links. An item holding text is a paragraph: its
   lines are the text pass's (`lines`/`heights`), not links, so its content
   read nought and the minimum `min(0, 10px)` was nought: the `height:
   10px` item beside an 80px one in a 40px column shrank to 4.4px (`b` at
   13, not 19), on main and every earlier main. An `auto` item was right
   (its fragment's size is its line total); rows were right (D1860's
   `in-content-min`).
2. (D2045, static) `rd-statics-later` skipped a flex or grid container's
   child (D1557: "in the first fragment") and `rd-statics` reads that first
   fragment carried to the page root, page-relative but on page one: a
   block flex container starting on page two, or an inline-flex one on page
   two's line, drew its static absolute child on page one at its page-two
   offset, and linked it there.
3. (D2045, containing block) D1447 solved an absolutely positioned box
   against an ATOMIC containing block's flow placement, but a containing
   block inside an atomic (a `position: relative` block in an inline-block)
   carried up to the atomic's root fragment -- offset nought -- and
   `rd-abs-page` found no page for it: page one at `0,21`, on one page as
   well as two.
4. (D2046) `bm-resolve-blocks-in` kept only a percentage `height` for a
   pending item (`pend` 5); a percentage minimum or maximum was spent at
   once (nought, `none`). And a kept percentage on a `border-box` box was
   resolved by a later walk with no edges taken off (the first walk had
   converted the box's sizes and cleared bit 2): `height: 50%` with 4px top
   padding under a 40px stretched item was 24px (on main).

### 64.3 The fix (kin)

- `bl-col-content` (blocklayout) takes `lines`/`heights` (threaded through
  `bl-col-item`, `bl-col-fold-items`, `bl-col-line-end`,
  `bl-col-line-definite`, `bl-col-struts`, `bl-col-line-oracle`,
  `bl-col-line`) and counts a paragraph item's own lines' total, from its
  block-start edges, beside its links.
- `rd-statics-later` (round) no longer skips sole items; `rd-static-later`
  treats one as having no previous sibling (its first fragment, re-read
  only where that is on a later page than the containing block's first) and
  adds `rd-statics`' alignment shift (`rd-sole-shift`, the same
  `rd-sole-align` arithmetic).
- `rd-absolute-range`: D1447's branch asks of the containing block's
  fragment ROOT (`rd-atomic-root`): where that is an atomic inline not
  itself out-of-flow-placed, the containing block's own flow placement is
  its page and padding-box origin.
- `bm-resolve-blocks-in`: a bare percentage minimum or maximum under `pend`
  5 (not a grid item's) is kept in its cell, the limit nought/`none`
  meanwhile; `bm-pending-pct` counts it, so `rd-stretch-pcts` resolves it
  with the `height` ones, and `bm-spend-pending` spends what is left. A
  kept percentage records its `border-box` edges (`bm-abs-edges`, D2027's
  cell) and `bm-kept-edges` takes them off when a later walk resolves it.
  A `calc()` limit is still spent.

Cost: one line-count read per column item measured; one more parent walk
per absolute box with a containing block; the sole items join the
static-position re-read (one flow chain walk each, as any other box).

### 64.4 Item 3 not done: an offset past the containing block's first page

`top: 900px` (or a percentage inset) in a block from page one is placed,
and linked, on page two; the page reference names page one (D2040's page
proxy reads the containing block's first page). Not done, because the
rounds cannot answer it cleanly: the box's page is where its border edge
falls in the continuous flow, which needs the containing block's block
offset on its first page and the rooms of the pages after it (the rounds'
page records are a page per fragment, no offsets), the box's resolved
insets and margins -- and for a percentage the containing block's whole
height, summed over its fragments (`rd-abs-tall`) -- and for `bottom` the
box's own height, which only its layout knows. That is `rd-absolute` and
`rd-abs-pages` again inside the page-reference pass; a second copy of
placement is the wrong shape. The clean route is to read the placed page
after placement (the link already does) and re-run the rounds when it
differs from what the proxy assumed, which costs a layout per such
document; left for a decision with that cost measured. SPEC already says
the offset is not followed.

### 64.5 Rows, mutants, gates

Engine rows, each against an equivalent explicit form or the box's own
link: "D2044 a column item's automatic minimum holds its own lines ..."
(eleven forms, each against the minimum written out; main differs in the
first seven and the reverse: `b` at 13, 20, 20, 27, 25, 13, 19, 45);
"D2045 an absolutely positioned flex or grid child on a later page ..."
(six, against the box first in a plain block; main draws all six on page
one); "D2045 a box whose containing block is a block in an inline-block
..." (`T` where the block's first glyph is, three forms; main `0,21` on page
one); "D2045 a link to a target ... lands on its reference's page" (three,
D2040's oracle); "D2046 a percentage min-height or max-height ..." (seven,
against the lengths; `max-height: 50%` is 21px because the item was sized
with it `none`, 42px; main 9, 39, 13, 9, 39, 13, 33). The D2040 comment on
the block-in-an-inline-block row no longer says the link is wrong.

Mutants, each in a throwaway worktree off the code commit (removed after),
emitted with the mutant in `gen/go`, run remotely (`engine:D204`):

| Mutant | Run | What caught it |
|---|---|---|
| M1 `bl-col-content` reads no lines | 52972574864 | D2044 |
| M2 the lines counted without the block-start edges | 52972576362 | D2044 (the padding form) |
| M3 `rd-statics-later` skips sole items again | 52972575387 | D2045 sole row, D2045 link row |
| M4 no sole alignment shift | 52972575538 | D2045 sole row (`flex-end` forms) |
| M5 `rd-atomic-root` answers the box itself (D1447's test) | 52973045282 | D2045 block-in-inline-block row, D2045 link row |
| M6 no bound percentage kept | 52973044469 | D2046 |
| M7 `bm-kept-edges` nought | 52973496449 | D2046 (border-box forms) |
| M8 `bm-pending-pct` ignores the limits | 52973495805 | D2046 |

Gates: run 52971071608 (base 34fa9d525, main after D2041-D2043; this change
rebased on it): `unit`, `identity`, `limits`, the flex and grid modules
(`flexline`, `flexcross`, `flexmain`, `gridplace`, `gridtrack`, `subgrid`,
`gridline`, `gridgap`), the page-reference gates (`xref`, `outline`,
`dest`, `link`, `annot`, `counters`, `footnote`, `stringset`),
`positioned`, `absolute`, `fragassert`, `linebox`, `driverboxtree`,
`driverrows`, `check`, `values`, `tables`, `running`, `pagebox`,
`harnesses`, `driver`, all 8 `eagerwin:--loop` groups, `eagerwin:--fuzz`,
and `bb ci reach`'s (`bg-stream`, `bglazy`, `cascade`, `computed`,
`shape`): PASS. `engine` there FAILED two rows that pinned the old minimum:
`and shrink, but not below their content` (two 40px items holding a 20px
line shrank to 15px -- css-flexbox-1 4.5 holds them at 20px, as two `auto`
items; the 15px form is now pinned with `min-height: 0`) and D2038's
shrinking form (its 20px item's 12px line is now its minimum; the form
gives it `min-height: 0`, the oracle unchanged). With those, `engine` on
the final tree: run 52978346016, 8,093 of 8,093, PASS. The inventory (run
52971071608): 1,915 inputs, 0 changed, the four hosts agree -- no tracked
input has a definite-height column item holding text that shrinks below
its line, a static absolute child of a flex container past page one, a
containing block inside an inline-block, or a kept percentage limit (the
final tree differs from that snapshot in engine.go only). Locally on the
rebased tree: `bb unit` (1,963 laws a language), `bb limits`, `bb api-diff`,
`bb eagerwin`: exit 0, no FAIL.

### 64.6 Left

- An atomic inline with no inline size (an inline-block or inline-flex
  holding only blocks or only out-of-flow boxes, no `width`) has no
  `atomics` row (`pa-place-atomics` takes `pa-outer-inline > 0`), so it is
  never laid out: an absolutely positioned box in it, static or against a
  block in it, has no static position and sits at the page's corner on page
  one (seen, not changed: it also decides painting of empty atomics).
- §64.4: an offset past the containing block's first page.
- A `calc()` percentage `min-height`/`max-height` under a pending item is
  still spent.
- A grid inside a flexed or stretched item: its item's percentage child
  reads the item's content size (§62.5, not reached).
## 65. (ai) `start` behind a continued block; (ac) 106802 was (ad) (D2047-D2049)

### 65.1 The reading (D2047)

§63.5's: css-gcpm-3 1.1.2 `start` takes the page's first assignment "if the
element is the first element on the page", else the entry value. A block
continued onto the page (its fragment heads it) is an element on that page
before a later assignment it does not contain, so that assignment does not
lead and `start` reads the entry value. A continued ANCESTOR of the
assigning element does not stop it leading (as a first-page ancestor never
did), nor does text before it on its line. Running elements (`element(name,
start)`) alike: one table machinery (`mg-assigned-of`).

### 65.2 The change (kin)

* `fr-box-last` (fragment): each box's last page beside `fr-box-state`'s
  first, one pass over the rows, the same marker filter.
* `rd-box-last` (round): the same from placements. Needed because a FOLDED
  flow (D1813, `fl-run` with `fold`) keeps no fragment -- `pages` holds the
  slice count and the state comes from the directory (`pw-fold-page`) -- so
  `fr-box-last` there answered first pages only. The fixture found it: the
  production route (64-page windows, which fold) wrote the old reading while
  the whole render and the 1- and 2-page windows wrote the new one.
  `pj-run` takes the directory when `folded` is non-empty, the fragments
  otherwise, right after the winner's state.
* `mg-on-page` (margin): a box is on a page from its first to its last; an
  empty `last` is every box's first (the old reading). `mg-assigned-scan`
  (the walk) asks it of every box, as it walked them before;
  `mg-assign-index` adds, after its per-page box lists, `np + 1` offsets
  and each page's CONTINUED boxes (pages after a box's first up to its last;
  `np` counts last pages too), which `mg-assigned` walks after the page's
  own boxes. The added cost is what the boxes span (a root, a body, a long
  table: one cell a page each), built once a pass -- no per-page rescan.
* `last` threaded through `mg-assigned`/`-scan`/`-of`, `mg-assign-index`,
  `mg-running-table`, `mg-string-table`, `mg-string-carried`,
  `mg-held-tables`, `mg-rows-carried`, `mg-pass`, `mg-held-pass`; `pj-run`
  hands `olast`. `mg-carry-out` passes none: it reads exit values only,
  which leading does not move. The outline's `string()` (`ef-label`) reads
  `rd-box-last` over its placements (`ef-bookmarks`, once a pass).
* A window computes its own last pages in its own numbering, as its first
  pages; a carried row is at page -1 (never leading), so the carried and
  held tables agree with the whole render's.

SPEC 2.2 (the named strings' paragraph) says so.

### 65.3 Rows, fixtures, mutants (D2048)

* Engine (`kin/scripts/engine.go`, `D2047 ...`), each with few assignments
  and with four more: a boxless span and a box after a continued paragraph
  read the entry value; an assigning element (a box, a span) that is the
  page's first reads its own; a continued section around the assigning
  element does not stop it, a continued paragraph inside the section does;
  `element(hd, start)` after a continued paragraph is the entry value and,
  leading, its own. 8 checks. RED before (`pj-run` handing no last pages:
  6 of 8 fail, the two leading rows pass).
* Law `test-a-continued-box-is-on-the-pages-it-continues-onto` (margintest):
  the walk and the index, with and without last pages, and the ancestor.
* `block/strings-continued` (`kin/scripts/blockdoc.py`, `bb eagerwin
  --loop`'s block group): 300 units, every sixth a paragraph longer than a
  page then a boxless span setting `part`; `string(part, start)` and
  `string(part, first)` in the top margin. 122 and 73 windows, equal, routed
  equal, on Go, Rust, Java and C#.
* Mutants: `mg-pass` handing no last pages in a window only (the whole
  render keeps them): block/strings-continued unequal at 1- and 2-page
  windows and routed, every host. RED. Without `rd-box-last` (the folded
  flow's): routed unequal, every host. RED. `mg-on-page` ignoring the
  continued pages: the running walk row RED, and the law. The index's
  continued list skipped: 5 of 8 RED. Its ancestor test always "not an
  ancestor": the leading and ancestor rows RED (6 of 8).
* A running element in a unit is a census reason, so the fixture holds no
  running element; the running reading is the engine rows', through the
  tables the fixture drives.

### 65.4 (ac) 106802 (D2049)

Reproduced with the Go arm alone: unequal at 1- and 2-page windows at
9baae993e and efe332d1a, EQUAL at 34fa9d525 (and on Rust), routed equal
throughout. A ddmin over the document's unit lines on the pre-fix build cut
it to 18 units (u396-u412, u414; A6 sides with a 26 mm left top margin, five
footnotes, `.fl2`/`.fr2` floats, `line-height: 1.6`). The difference was
pages 4-5: u412 opens with its own 113 mm left float at the foot of left
page 4; the whole render (the frame path: footnotes and sides put it on the
named-page flow) settled on u412's three lines narrowed beside the float on
page 5, the windows on two full-width lines on page 4 and the float
deferred -- the sequential answer. §63's cause exactly (the paragraph's
widows push it whole beside its own float, against stale rows), fixed by
D2042's widow-push probe: at HEAD the whole render is byte-identical to the
pre-fix windows. Mutant: `rd-avoid-probe-drops`' `rd-push-owner` branch off
-- unequal again, the 460-unit document and the cut. `fuzz-known.txt`:
106802 a `fixed` row.

### 65.5 Gates, inventory

Rebased onto main 4587dd121 (D2044-D2046; the generated code re-emitted,
unchanged by the rebase). Run 52982627050: `engine`, `unit`, `identity`,
`limits`, `running`, `stringset`, `pagebox`, `driver`, `harnesses`,
`eagerwin:--loop` (8 of 8 groups, block/strings-continued among them,
equal and routed equal on the four hosts), `eagerwin:--fuzz` (the 106802
`fixed` row passes), `eagerwin:--flows`, and what `bb ci reach` names
(`bg-stream`, `positioned`, `absolute`, `bglazy`, `cascade`, `computed`,
`shape`): PASS, no `FAIL`. (A `bookmark` job named in the call is no gate --
"File does not exist" -- and checks nothing.) Inventory against 4587dd121
(the same run): 1,915 inputs, 1,915 byte-identical, the four hosts agree,
VERDICT PASS -- no tracked input reads `start` on a page behind a continued
block. Locally: `bb unit` (1,964 laws a language), `bb limits`, `bb
api-diff`, `bb eagerwin`: exit 0, no `FAIL`.

### 65.6 Left

* An outline title's `string(name, start)` reads its placements' last pages
  and the margin boxes the fragments' (or the folded directory's): the same
  pages wherever both exist; no row pins the title's.

## 66. §64.6's leftovers: an offset past the containing block's first page, an atomic of no inline size, a stretched or flexed grid (D2050-D2052)

Traced on 4587dd121 with scratch Go probes over the generated Go (page
references read against each document's own link destination, as §62's
rows read them; glyph runs' first x,y on 400x100px pages).

### 66.1 An offset past the containing block's first page (D2050)

D2040's proxy names a self-placed out-of-flow target's page from its
containing block's first page (`top`) or last (`bottom`) inside the rounds,
which have no offsets or rooms. `top: 900px` in a relative block from page
one is placed and linked on page two, `top: 150%` on four, the initial
containing block's `top: 1000px` on two, a `bottom: 0; height: 900px` box in
a block ending on page three on two: each reference named the proxy's page
(one, one, one, three).

Not re-implemented in the rounds (the coordinator's call): after the rounds
settle and placement runs, `xp-proxy-feedback` reads, for each proxy pair
`xp-inline-mark` recorded with its box (`wox`, only where the document has
out-of-flow boxes), the box's least placed page from `placed`, for a node a
page counter (plan kind 0) names. Where any differs from the page the
references named, `pj-run` hands those pages to `pj-step` (`xfeed`), which
runs the projection again with them as overrides (`xover`):
`xp-inline-anchors` gives an overridden pair's node that page (its line
skipped). `pj-feed-next` keeps one override row a run; a feed equal to an
earlier row is a cycle, the least row of it runs once more and stands (SPEC
2.2.1's smallest state); a feed equal to the last row is the fixpoint. The
runs are counted against `lk-rounds`. A window declines 128
(`pl-abs-feedback`; already declined 56 by any abspos box, a backstop).

Cost, only on affected documents: a 400-paragraph document with one such
reference, 53.4ms a render against 36.1ms with the feedback off (one more
projection); the same document at `top: 0` (proxy right, nothing fed
back) 34.5ms against 33.6ms (noise). A document without out-of-flow boxes
or page references does not reach the comparison.

### 66.2 An atomic of no inline size (D2051)

`pa-place-line` gave an atomic an `atomics` row only where its margin box
was wider than nought, so a `width: 0` inline-block, or an inline-block or
inline flex container holding only an absolutely positioned box, was never
laid out: its text not drawn, the box inside at page one's corner, a
reference to it and its link on page one. It now asks whether the inline
size is known (`pa-sized`, not `auto`). And `rd-static-later` (D1626) took a
static position inside ANY atomic from the containing block's corner via
`rd-carry-ix`, which stops at the atomic root: `ab<inline-block>x<abs>TT`
drew `TT` at 5,9 where the same in a span draws it at 17,33. Where the
parent's first fragment is in an atomic the containing block is outside
(`rd-static-in-atomic`, horizontal pages), the flow rows' own offsets are
used, against the initial containing block or the containing block's own
flow row on that page.

### 66.3 A grid that is a stretched or flexed item (D2052)

The grid is laid out once at its content size and its fragment grown
(`bl-flex-redo` lays out again only flex containers), so its `auto` rows
and stretched items keep their content size; without percentages `z` at
the end of a column flex item in it sits at 9 where `min-height: 40px`
gives 37. Under D1457/D2038 the item's kept `height: 50%` child read that
12px item (`z` at 15, at the length 29). The general fix (laying a grid
out again at a forced size through `bl-grid-run`) was not taken: it changes
every stretched grid. For the percentage case: a stretched grid becomes a
`bm-flexed-item` (as a column's flexed item), and `rd-stretch-pcts` holds a
grid one of whose items has a kept percentage child at its laid-out size
(`bm-hold-grid`: `min-height` and `max-height`), its subtree waiting for
the next unpaginated layout, in which the rows stretch. Row, column, and
each nested in a flexed or stretched flex item: 29, as at `height: 40px`.

### 66.4 Rows, mutants, gates

Rows (kin/scripts/engine.go): D2050 page references against each form's own
link (five forms); D2051 references in zero-size inline-block and inline
flex containers against their links, and glyph positions against
equivalent forms (`width: 0` against `auto`, after `x` in an inline-block
against a span, on a relative block, alone in a zero-size atomic against a
1px one); D2052 the four grid forms against `height: 40px`. A four-host
driver fixture `test/driver/render/abs-page-ref.html`: its two references
read `p. 2` in every host. `bb fragassert` reads that fixture's box
against PageOf, which is the rounds' state: the rounds do not follow the
offset, so the state has no fragment of the `top: 400px` box placed on
page two (with `top: 100px` both agree). That is the rounds' vector, which
the fixpoint compares and D2050 deliberately leaves; it is a
`test/fragassert/known.json` entry with that reason.

The inventory (run 52986212880 against 4587dd121, then run 52993962490
against 3ebcba0b5 after the rebase onto D2047-D2049): 1,915 inputs, 5 changed,
the four hosts agree; every change is D2051's, an atomic of no inline size
now laid out (each read from Go renders of both trees):

- `css-contain/contain-paint-007.html` and its reference: an empty
  `ruby-text-container` is an atomic of no inline size; its absolutely
  positioned `::after` "PASS" was drawn at page one's corner (0,-0.6, over
  the first line) and is now at its static position below the paragraph.
  Test and reference still agree.
- `css-contain/contain-paint-ignored-cases-ruby-containing-block-001.html`
  and its reference: four inline-blocks around a ruby shrink to nought
  (a ruby's width is not counted in an inline-block's shrink-to-fit,
  pre-existing), so they were not laid out and their em spaces and yellow
  backgrounds were not drawn; now drawn, overflowing the nought-wide
  wrappers. The ruby shrink-to-fit is left.
- `acceptance/textinput/probes.html`: the `display: inline-block; width:
  min-content` probes (`min-anywhere`, `min-break-word`, `min-alias`,
  `min-nowrap`, the `space-*` four) had no `atomics` row -- an intrinsic
  `width` keyword is not `auto` but did not read as an outer size above
  nought (`pa-outer-inline`) -- and drew nothing; their
  `A`s are now drawn, one a line where `anywhere` breaks them, `AAAA` on one
  line with `nowrap`.

Mutants, each in a throwaway worktree off the code commit (removed after),
emitted, run remotely (`engine:D205`):

| Mutant | Run | What caught it |
|---|---|---|
| M1 `xp-proxy-feedback` answers 0 (no feedback) | 52988039962 | D2050 (all five false) |
| M2 `xp-over-at` answers -1 (the override ignored) | 52988090680 | D2050 (all five false) |
| M3 `pa-sized` back to `pa-outer-inline > 0` | 52988139407 | D2051 glyph row (`width: 0` text missing, zero-size forms at 0,9), D2051 reference row (page 1) |
| M4 `rd-static-in-atomic` off | 52988189954 | D2051 glyph row (5,9 for 17,33) |
| M5 no `bm-hold-grid` | 52988239732 | D2052 (15 for 29) |

Gates: run 52986212880 (before the rebase) passed every gate but
`fragassert` (the fixture's PageOf entry, above, then added to known.json)
and the `--expect-identical` merge (the five D2051 changes above). Run
52993962490 on the rebased final tree (base 3ebcba0b5): `engine` (8,105 of
8,105), `unit`, `identity`, `limits`, `positioned`, `absolute`, the flex
and grid gates, the page-reference gates (`xref`, `outline`, `dest`,
`link`, `annot`, `counters`, `footnote`, `stringset`), `fragassert`,
`linebox`, `driverboxtree`, `driverrows`, `check`, `values`, `tables`,
`running`, `pagebox`, `harnesses`, `driver`, all 8 `eagerwin:--loop`
groups, `eagerwin:--fuzz`, `eagerwin:--flows`, and `bb ci reach`'s
(`bg-stream`, `bglazy`, `cascade`, `computed`, `shape`): PASS; the
inventory 5 changed, the same five, the four hosts agree. Locally on the
rebased tree: `bb unit`, `bb limits`, `bb api-diff`, `bb eagerwin`: exit 0,
no FAIL.

### 66.5 Left

- PageOf (the rounds' state) has no fragment of a box an offset carries
  past its containing block's first page; references follow the placed page
  (D2050), the state does not.
- A grid that is a stretched or flexed item is not laid out again at its
  final size unless an item has a kept percentage child: its `auto` rows
  stay at their content (`bl-flex-redo` covers flex containers only).
- A `calc()` percentage `min-height`/`max-height` under a pending item is
  still spent (the add lives in the limit's cell; keeping it needs a
  meantime value and the add stashed elsewhere).
- A ruby in an inline-block does not count toward its shrink-to-fit (the
  ruby containing-block test's wrappers are nought wide).
- `rd-static-in-atomic` is for horizontal pages only.

## 67. Hunt 90000's untriaged whole renders, a fresh hunt, and an outline title's `start` (D2053-D2055)

§53.5 left five whole renders of the slot and shadow hunt not judged: the
rounds limit on 90102, 90204, 90428 and 90938, the 300 s stage limit on
90185. Re-checked on main 0ceec364f (after D1993-D1995, D2001, D2030,
D2041/D2042 and D2050's reruns), each whole on the Go arm.

### 67.1 The rounds-limit seeds: the budget, not a missed cycle

All four still reach the limit at 8 and converge given rounds, on the same
bytes at every larger limit. Each is on the frame path (`:nth()`, a named
page, page groups, `named-size`). A scratch probe printed each round's
state (`fr-box-state` plus the band digests), what changed against the
round before, and the relaxations, pins and probes:

* 90102: 17 rounds, no cycle, no relaxation, no pin, no probe. The rounds'
  first changed box walks forward through the document (76, 103, 120, 245,
  2108, 2665, 3483, ... 5163): the frame path corrects a paragraph's lines
  a round after the floats beside it move (SPEC 2.2.1), so each round
  settles a stretch and the next stretch reads bands a round stale. A long
  transient (§36.4's second class).
* 90204: 9 rounds. A two-state cycle (box 5890 on page 68 or 69, the bands
  of 1957-1963) at rounds 4-5, seen at 6 (the earliest a repeat can be),
  relaxed there (rule 3, D1916); the relaxed paragraph's break reaches the
  state a round later, settled at 9.
* 90938: 11 rounds. The same at rounds 4-7 (settled state at 8, needing 9 to
  confirm), then D1967's probe at 9 leads back to it at 10 (`probe-base`
  restarts the budget there).
* 90428: 27 rounds. A local two-state cycle (boxes 1637-1946, pages 36/37)
  from round 6 is not a repeat of the whole state until the transient
  elsewhere ends (round 14); relaxed there, settled at 16; the probe at 17
  (nine paragraphs' rows) moves pages from page 5 on and the loop walks back
  to round 16's state at 26.

Nothing here is a cycle the history misses or a probe that loses its
answer: each is the frame path's one-round-late correction run long, as
§36.4's documents. D1969 keeps the limit at 8 (every round a whole
re-layout; the error names `NOME_LIMIT_ROUNDS`), so these stay the budget's
answer; not changed. Two leads, not built: a paragraph's own two-state
cycle could be judged while the rest of the document still moves (90428
would relax 6 rounds sooner -- `rd-bands-step-pages`' page test already
says when that is safe), and a probe that walks back to the state it
started from costs its rounds for nothing.

### 67.2 90185: a multicol measured whole twice a page (D2053)

Not a hang but quadratic: the spine is `<ol style="columns: 2">` (1,331
items, nested `column-count: 2` items, `float: top; float-reference:
column` floats). A Go CPU profile and a probe in `bl-multicol` showed the
spine measured with no room twice a page (the parent's capped measure,
D1064) and each measure balancing every column of all its rest (~25 runs of
`bl-mc-run`, each running every nested multicol's own search). D1652's cut
(`bl-mc-cut`) answers such a measure in one capped column, but refused it
in any document with a page float (`bl-pf-metadata`). A hand repro (a
2-column `ol`, one column float at item 5): 100/200/400/600 items 0.1, 0.4,
3.0, 3.6-8.3 s; without the float 0.1 s at 600.

The bound (`ncol x hi >= tp - (ncol - 1) x mp`) holds with column floats: the
cut's single unbounded column lays a column float out at its place, the
balanced columns hold it whole in one of them, both count its size once, and
a measure with no room defers nothing past its last column. A
`float-reference: page` float reserves room on a page the cut's column has
none of, so it still refuses. `bl-mc-floats-open` (kin, blocklayout): 1
where a float in the box's subtree whose reference is not the column is not
yet placed (`fr-pf-placed`); floats outside the box, or placed on an earlier
fragment, are no part of the measure. The first cut refused any unplaced
float, column ones too: it helped only past the last one (the full 90185
still over 600 s).

Measured (Go, loaded machine): the repro at 600 items 3.6 -> 0.2 s, the
same bytes; `90185 --only multicol,pfloat-column` (1,331 units) 328.5 s (the
stage limit) -> 0.9 s; the engine row's 250/1,000-paragraph multicol with a
column float every 50 projects 17.1x -> linear; the full 90185 over 600 s ->
66 s. What is left of the 66 s is not this: `--only multicol,float-shape`
(shape-outside floats in the spine) is 0.5/2.7/9.8 s at 330/660/1,331 units,
the page-local fit (`pj-page-local`) laying the document out again from its
first page for every paragraph it re-breaks under a column set (SPEC 2.2.1:
an ancestor outside normal block flow), so quadratic in such paragraphs. By
design; not changed here (left, 67.6).

### 67.3 The hunt (D2055)

On 3ebcba0b5 + the D2054 rows (no layout change), remote run 52997507587:
`eagerwin:--fuzz:--seeds:1000:--from:120000` (1,000 seeds, 225 windowed,
105 through EW2's bytes, 1 failure, 24 whole renders failed) and
`--from:121000 --with:tc-page` (213 seeds, 66 windowed, 1 failure, 7 whole
renders failed). Each failure minimized (`fuzz-known.txt` `repro` rows,
ROADMAP parking lot (aj)-(al)):

* (aj) 120463, `--units 39 --only links,floats,widows` (ewfuzz's minimizer;
  a unit-line ddmin with the flows differential cuts it to 12 sections, no
  link left): the whole render's two flows differ. Flow 0's page-local fit
  settles at round 2 with six pinned rows and nothing relaxed; the frame
  path passes the same state at round 5 having relaxed box 48 (rule 3,
  D1916) and, re-broken, settles elsewhere at round 6. A 150 mm right float
  on a 154 mm page, `widows: 5; orphans: 3`. Not fixed: which rule (pin or
  rule 3 first) is right for a union that is a member's rows needs the
  D1764/D1916 rules read together.
* (ak) 121720, `--units 375 --only target-text,floats,breaks,margins,vertical`:
  reason 9 (a resumed window misses its token) on Go and Rust at 1-page
  windows -- (t)'s symptom, a new cause; not traced.
* (al) 120751 (`--units 218 --only footnote-area,footnotes,pfloat,flexgrid`,
  ddmin: 4 rows) and 121320 (`--units 85 --only
  named,named-size,leader,breaks,flexgrid`, ddmin: 3 rows): the WHOLE
  render stops on D1952's internal check, a layout retreat repeats its own
  pass. Both hold a `display: grid` table row; 121320 needs its
  `break-inside: avoid`, a row's `::after` leader and a row on a page of
  another size. Not traced.
* 29 whole renders at the rounds limit (67.1's class; not judged, as
  §36.4).

### 67.4 An outline title's `string(…, start)` (D2054)

§65.6 left the outline's reading unpinned: a bookmark label's `string(name,
start)` takes each box's last page from its placements (`rd-box-last` in
`ef-bookmarks`), the margin boxes from the fragments. Engine row `D2054
outline: ...` (with few assignments and with four more): an `h2` with
`bookmark-label: string(hd, start)` on page 1 behind the continued
five-line paragraph, a boxless span assigning `b` there -- title `a`, and
the margin box's `string(hd, start)` `a` (glyph 68); where the page's first
element is the span, both `b`. Mutant: `ef-bookmarks` without
`rd-box-last` (no last pages, the old reading): the title `b`, the margin
box still `a` -- RED (2 of 2).

### 67.5 Mutants, gates, inventory

* `bl-mc-floats-open` answering as main did (any page float in the document
  refuses; the engine run of the D1652 rows on main's blocklayout): the new
  row `D1652 scale hunt: multicol columns with column floats (D2053)` 17.1x
  against a 7.6x bound -- RED.

Gates: run 53010452614 (base 0ceec364f, before the rebase onto e6ab240a5)
and run 53016468848 on the rebased final tree (base e6ab240a5): `engine`,
`unit`, `identity`, `limits`, `floats`, `multicol`, `pagefloat`,
`pagecol`, `fragassert`, `driver`, `harnesses`, all 8 `eagerwin:--loop`
groups, `eagerwin:--fuzz`, `eagerwin:--flows`, and `bb ci reach`'s
(`positioned`, `absolute`, `bg-stream`, `bglazy`, `cascade`, `computed`,
`shape`): PASS; the inventory 0 changed of 1,916 (no inventory input holds
a multicol with column floats measured with no room), the four hosts
agree. Locally on the rebased tree: `bb unit`, `bb limits`, `bb api-diff`,
`bb eagerwin`: exit 0, no FAIL.

### 67.6 Left

* The rounds-limit seeds (67.1) and the hunt's 29: the budget (D1969).
* Shape floats in a multicol spine: the page-local fit lays the document out
  again from its first page per re-broken paragraph under a column set
  (90185 whole 66 s).
* (aj), (ak), (al): `repro` rows.

## 68. §66.5's leftovers: a stretched or flexed grid at its final size, a kept `calc()` limit, a static box in an atomic on a vertical page; the ruby shrink-to-fit read (D2056-D2058)

Traced on 0ceec364f with a scratch Go probe over the generated Go (glyph
runs' first x,y on 400x100px pages, `font: 10px/12px`, as the engine rows
read them).

### 68.1 A grid that is a stretched or flexed item (D2056)

css-flexbox-1 9.8 makes a flexed item's main size and a stretched item's
cross size definite, and 9.4 step 11 lays the item out again at it; css-grid-2
11 and 6.6 the same for a grid area. A grid that is such an item was laid out
once at its content size and its fragment grown (`bl-flex-redo`: flex
containers only), so its `auto` rows stayed at their content (12.8's stretch
needs a definite size), its `fr` rows did not share it (12.7), `align-content`
had no free space, and its items kept their content size: `z` at the end of a
column flex item in a `flex: 1` grid of a 40px column at 9, at 37 with the
grid's `height: 40px`. D2052 held such a grid only where an item had a kept
percentage child.

The fix lays the grid out again where a flex container is. `bl-relay-redo`
answers for `bl-flex-relay`, `bl-grid-relay` and a flex row's window: a flex
container as `bl-flex-redo` did, or a grid whose `height` is `auto`, whose
final size differs from its content size, which is whole (its fragment
complete, not a continuation: a continuation's rows are its fragment's, and
`bl-grid-at`'s token cases are not `bl-grid-run`'s) and not a row subgrid.
`bl-flex-again` runs such a grid through `bl-grid-run` with the forced size,
which `bl-grid-own` reads where the run read a definite `height`: the
flexible rows' definiteness (`gfdef`), the `fr` share, 12.6's free space
(`bl-grid-maximise-in`), `align-content`'s own size, and the grid's own
extent (no min/max clamp: the forced size is already clamped). A grid or
flex item stretched to the rows is then laid out again in turn
(`bl-grid-relay`). A flex row's line split across pages lays a grid item out
at its content size as before (`wfx` is for flex containers only).

The first try relayed a column's flexed grid that broke across pages, its
continuation too: `bl-grid-run` read the continuation's row token past its
rows (`index out of range`, engine's D1815 `flexed rest of grid`). Hence the
whole-grid guard; mutant M10 below removes it.

Cost: only where a grid is a stretched or flexed item sized otherwise than
its content -- one more grid layout there, and the container's other items
laid out again with it as for a flex container (D999). A 400-row document
of flex rows each holding two `width: 100px` grids (999 pages): 1.74-1.81s
against 1.70-2.95s on the base binary (noise; the projection dominates), the
same document with blocks for grids 1.71-1.79s both.

### 68.2 A kept `calc()` percentage minimum or maximum (D2057)

D2046 kept a bare percentage `min-height`/`max-height` under a pending item
(a stretched row item, a column's flexed item) and spent a `calc()` one:
what `calc()` adds is in the limit's cell (`bm-min-block`/`bm-max-block`),
which is also the meantime value, so keeping the percentage left a
meantime minimum of the add alone or lost it. `min-height: calc(50% +
2px)` was spent nought (`z` at 9 where `22px` gives 31), `max-height:
calc(50% + 1px)` `none` (39 for 31).

Now `bm-kept-add` stashes the add in `bm-abs-min-add`/`bm-abs-max-add` (the
cells a spent percentage leaves its add in, D2027), marks it with bit
1048576 or 2097152 of `bm-border-box`, and sets the cell nought or `none`,
as a spent one's (CSS 2.1 10.7); the percentage stays kept. Before the walk
reads a kept limit (`bm-resolve-blocks-in`), `bm-kept-add-back` puts the
add back in the cell, so the resolving walk adds it as before and a walk
that keeps it again stashes it again. `bm-spend-pending` leaves the
meantime values. Under `border-box` the kept edges come off as for a bare
one.

### 68.3 A static box in an atomic on a vertical page (D2058)

`rd-static-in-atomic` (D2051) returned nought on any vertical page: a
placement (`rd-fp-*`) is the fragment's physical corner, which D2051 read as
the inline (x) and block (y) offsets. On `vertical-rl` and `vertical-lr`
pages `TT` after `x` in an inline-block sat in the first line's column
(390,20 and 2,20 with `text-orientation: upright`; in a span, 366,42 and
26,42), and alone in an empty inline-block at the page's corner. `rd-fp-logical`
reads a placement back: horizontal x/y; vertical inline y, block x on
`vertical-lr` and, on `vertical-rl`, the page's room less the fragment's
right edge (`rd-place-descend` measures that page from its area's right
edge). Differences between two placements on one page (the in-flow
containing block's case) cancel the room. Not on `sideways-*` pages (their
inline axis runs bottom to top there) nor where the parent's fragment is not
in the page's mode (orthogonal): those still answer nought.

### 68.4 A ruby in an inline-block: not a bug (no decision)

§66.4 read `contain-paint-ignored-cases-ruby-containing-block-001`'s wrappers
as nought wide because a ruby is not counted in an inline-block's
shrink-to-fit. It is counted: `a<inline-block><ruby>XY<rt>z</rt></ruby></inline-block>b`
puts `b` where an inline-block holding `XY` does (18,9), a wide annotation
(`X` over `zzzzzz`) where the bare ruby does (20), in `rb`, `rbc`, `rtc`
and `rt` forms. The wrappers are nought because each holds only an
`&emsp;` (in `rt`, `rtc`, `rb`, `rbc`): U+2003 is an other space separator
at the end of the line, which css-text-3 4.1.3 hangs under `white-space:
normal` and 8.2 leaves out of the intrinsic sizes. The same without ruby:
`a<inline-block>&emsp;</inline-block>b` puts `b` at 5 (as an empty one),
`W&emsp;` as `W` (15); with `white-space: pre` the em space counts (15).
No change.

Seen on the way, not fixed (parking lot):

- An intrinsic `width` keyword (`min-content`, `max-content`,
  `fit-content`) on an inline-block, a float or a flex item takes no room in
  its line or its container: `a<inline-block style="width:min-content">XY</inline-block>b`
  draws `b` at 5 (at 18 for `width: auto`), a `width: min-content` float
  lets `b` sit at 0, a flex item of that width lets the next item start at 0.
  D2051's textinput probes are this (they lay out, the line does not make
  room).
- A `minmax(10px, 30px)` row in a 60px grid (`align-content: start`) is
  12px, its item's content, where 12.4 makes its base 10px and 12.6 grows it
  to its 30px limit (`z` in the next row at 21, not 39); also at `height:
  60px`, so not D2056's.

### 68.5 Rows, mutants, gates

Rows (kin/scripts/engine.go): D2056 the eight forms against the grid at the
explicit height (a column's flexed grid, a stretched row item,
`align-content: end`, `1fr 1fr`, a 10px row gap in a 60px column, a grid in
a stretched grid, a grid in a 40px grid area, `align-content: start`), and
the two indefinite forms (an `auto`-height column's `flex: 1` grid, a row
item under `align-items: flex-start`) against a grid that is no item; D2057
the four `calc()` forms (plus, a maximum, minus, `border-box`) in a column
and a row against their lengths; D2058 `vertical-rl` and `vertical-lr`, after
`x` and on a relative block, against a span.

Mutants, each in a throwaway worktree off the code commit (removed after),
run remotely (`engine:D205`, M10 `engine:D1815`):

| Mutant | Run | What caught it |
|---|---|---|
| M1 `bl-relay-redo` answers 0 for a grid | 53006429737 | D2056 |
| M2 `bl-grid-own` ignores `forced` | 53006475974 | D2056 |
| M3 `align-content`'s own size not the forced one | 53006521524 | D2056 |
| M4 the `fr` share from `bl-grid-definite` | 53006574378 | D2056 |
| M5 `gfdef` from `bl-grid-definite` | 53006624187 | survived, an equivalent mutant: the definite `fr` share (M4's) re-sizes every flexible row from the same size afterwards, as under a `height` (same glyphs in twelve `fr`/`max-height`/implicit-row forms, local probe) |
| M6 a `calc()` limit spent (no `bm-kept-add`) | 53006672510 | D2057 |
| M7 no `bm-kept-add-back` | 53006723769 | D2057 |
| M8 `rd-fp-logical` reads every page as horizontal | 53006776272 | D2058 |
| M9 `vertical-rl` read as `vertical-lr` | 53006817532 | D2058 |
| M10 no whole-grid guard in `bl-relay-redo` | 53006870347 | D1815 (index out of range) |

Gates: run 53007905933 (base 0ceec364f, the code commit before the D1407
row below): every gate PASS but `engine` -- `unit`, `identity`, `limits`,
the grid and flex gates (`gridplace`, `gridtrack`, `gridline`, `gridgap`,
`subgrid`, `flexline`, `flexcross`, `flexmain`), `linebox`, `driver`,
`harnesses`, all 8 `eagerwin:--loop` groups, `eagerwin:--fuzz`,
`eagerwin:--flows`, `bb ci reach`'s (`positioned`, `absolute`, `bg-stream`,
`bglazy`, `cascade`, `computed`, `shape`), `fragassert`, `driverboxtree`,
`driverrows`, `driverdocs` (cascade, computed), `check`, `values`, `tables`,
`running`, `pagebox`, `xref`, `footnote`, `logical`, `automin`, `multicol`;
the inventory 1,916 inputs, 0 changed, the four hosts agree. `engine` (8,108
of 8,109) failed D1407's `subgrid rows: (control) its own rows without
subgrid`: a grid item spanning the parent's two `auto` rows (50px and 10px)
whose own rows are its 20px and 30px items. Stretched to its 60px area it is
now laid out at that definite height, and its two `auto` rows share the 10px
(12.8): its second item at 25px, not 20px. The row pinned the old
content-sized rows; it now reads 25px (`1600`). Run 53013353720 on the final tree
(code commit 09f829c31): `engine` 8,109 of 8,109 and `subgrid` PASS.
Locally on the final tree: `bb unit`, `bb limits`, `bb api-diff`, `bb
eagerwin`: exit 0, no FAIL. (The first remote attempt, 53006226653, was
cancelled: `bm-kept-add-back` read `model` twice in one call, which Rust
refuses (E0499); bound to a local.)

### 68.6 Left

- PageOf has no fragment of a box an offset carries past its containing
  block's first page (§66.5, unchanged).
- A grid item of a flex row's line split across pages, and a grid that broke
  or is a continuation, is not laid out again at its final size.
- `rd-static-in-atomic` on `sideways-*` pages and for an orthogonal parent.
- The intrinsic `width` keyword on an atomic, float or flex item, and the
  `minmax()` row, above.

## 69. §68.6's two finds: an intrinsic size keyword is its content's size, a grid row with a length maximum grows to it; an atomic inline's advance clamped (D2059-D2061)

### 69.1 An intrinsic size keyword (D2059)

css-sizing-3 3.2: `min-content`, `max-content`, `fit-content` and
`fit-content(<length-percentage>)` on `width`, `min-width`, `max-width` are
the box's content's sizes. The grammar accepted them and `ul-eval-text`
evaluated them as nought: `a<span style="display:inline-block;
width:min-content">XY ab</span>b` drew `b` at 5, not 18; a float or a flex
item the same; a block's `max-width: max-content` collapsed it;
`fit-content(50%)` panicked in `abs-length-split` (a percentage kept for the
second walk that was no length).

The fix, in four places:

- READ (`usedlen`): `ul-size-kw-at` names the keyword (`kwt-size-keyword`,
  ASCII folded; `fit-content(` ... `)` by its name and closing parenthesis).
  `ul-eval-slot` gives a keyword an invalid value for the four inline slots,
  `fit-content(L)`'s argument evaluated as a length; `ul-size`/`ul-min`/
  `ul-max` read it as `auto`/nought/`none`; `ul-close-node` keeps no
  percentage for one.
- RECORD (`layoutfill`): `bm-size-kw` (cold field 60) holds the size's,
  minimum's and maximum's keyword, `bm-fit-arg` (61) `fit-content(L)`'s
  length. Not for a replaced element (its natural size is `auto`'s).
- SIZE (`round`): `rd-kw-of` is the keyword's size from the box's intrinsic
  row (min-content, max-content, `fit-content(L)` clamped between them, `L`
  of the `box-sizing` box); `rd-kw-bounds` writes keyword clamps.
  `rd-shrink-inline-blocks` sizes every non-table box with a keyword width
  (an atomic, float or out-of-flow box's `fit-content` is its shrink-to-fit,
  a block's and an item's instead of stretching), marking it shrunk so the
  loop decides it again; `rd-keyword-items` does a flex or grid item's before
  its container lays it out (its base size, css-flexbox-1 9.2; no `auto` to
  stretch, css-grid-2 6.2), not counted in `rd-flex-widths`' tracks.
  `rd-flex-lines` clears the shrunk mark once flexed. `rd-abs-widths` and
  `rd-fx-size` solve an absolutely positioned box's keyword as a given
  `width` (10.3.7). `tl-one-width` takes a table's from its columns' minimum
  or maximum (`fit-content` is `auto`'s already).
- CONTRIBUTE (`intrinsic`): `in-own-said` reads a keyword box's own size as
  `auto`, so its intrinsic row is its content's, not the size written from
  it (css-sizing-3 5.2: the keyword's contribution is that row).
  `mg-any-shrinks` counts a keyword box. In a paragraph's measure
  (`tp-atomics-to`, the float fold) `in-atomic-inner` gives a keyword
  inline-block or float its keyword's size for both contributions, from its
  content: a `min-content` inline-block in a `max-content` float or flex item
  had been measured at its own max-content (`b` at 33, not 19), a
  `max-content` one in a `min-content` float at its min-content (13, not
  27). Found by mutant M9 surviving (below): no row nested keywords.

In the block axis a keyword is the automatic size (`height: min-content` is
`auto`), a minimum's nought and a maximum's `none`. Before, a `max-height`
keyword collapsed the box to nought. Chrome clamps `height: 50px;
max-height: min-content` to the content height; left (§69.5). `fit-content()`
of a percentage is `fit-content`.

### 69.2 A grid row with a length maximum (D2060)

css-grid-2 12.4: a fixed maximum is the growth limit; 12.6: positive free
space is distributed equally to all tracks, frozen at their limits. D1846's
`bl-grid-maximise-rows` grew only split rows (an `auto` minimum with an
intrinsic maximum), so `minmax(10px, 30px)` and `minmax(auto, 30px)` stayed
at their item's 12px in a 60px grid (`z` at 21, not 39). `bl-grid-grows`
takes every non-flexible row with a length maximum too, `bl-grid-limit` its
length. Without a definite height or maximum `bl-grid-maximise-in` had
returned nought; the grid is sized under a max-content constraint, the free
space infinite (12.6), so every such row is set to its limit
(`bl-grid-maximise-rows` with -1). Columns were right (`gt-maximise`);
`fit-content(30px)` and `minmax(min-content, max-content)` rows already are
their content (their limits).

### 69.3 An atomic inline's advance (D2061)

Found on the way: `tp-atomic-width` advanced the line by the authored
`width`, unclamped, while layout drew the clamped box -- `width: 0;
min-width: 14px` drew `b` over the box (at 5), `width: 100px; max-width:
14px` left an 86px hole. Now clamped (`bm-clamp-inline`, CSS 2.1 10.4).
Not caused by D2059; it shows because a keyword minimum is now a clamp.

### 69.4 Rows, mutants, gates

Rows (kin/scripts/engine.go, each form against an equivalent explicit one):
D2059 fifteen forms -- `min-content` on an inline-block, a float, a flex item
against `XY<br>ab`; `max-content` on an inline-block and a no-shrink flex
item in a 20px box against `white-space: nowrap`; a block's `min-content`,
`max-content`, `fit-content`, `max-width: max-content`/`min-content`,
`fit-content(50%)` with `margin-left: auto` against right floats;
`fit-content(25px)` against `max-width: 25px`; `width: 0; min-width:
max-content` against `nowrap`; a table's `min-content`/`max-content` against
`XY<br>ab` and `nowrap` tables; a grid item; an absolute box at `right: 0`;
`height: min-content` against `auto`; and three nested ones (a
`min-content` inline-block in a `max-content` float and flex item, a
`max-content` one in a `min-content` float) against `auto` forms. B14's Thai
`width: min-content` row pinned the nought width (every break opportunity
taken, `ที่|มี`); it now compares with a `width: 1px` table cell's lines
(its min-content width, css-tables-3 3.9), where `ที่มี` fits. D2061 `width: 0; min-width: 14px`,
`width: 100px; max-width: 14px`, an empty `min-width: 14px` against `width:
14px`. D2060 `minmax(10px, 30px)` at a 60px and an `auto` height,
`minmax(auto, 30px)` both ways against `30px`; two `minmax(10px, 30px)` rows
and an `auto` one in 50px against `19px 19px` (18px free shared, 9 each);
controls a column, `fit-content(30px)`, `minmax(min-content, max-content)`.
Laws: `test-size-keywords` (usedlentest), the min-content slot `auto`, the
arenas 86, the keyword tables 80.

Mutants, each in a throwaway worktree off the code commit (M1-M10 0fb1c31d5,
M9 again and M11 17020dca4), in the kin source, run remotely
(`engine:D20`). A first batch put the mutants in `gen/go` alone; the
engine script emits before it builds, so a fresh worktree (no
`.emit-stamp`) rebuilt `gen/` from the unmutated source and two of them
"survived" (runs 53038863787, 53039085291); discarded, every mutant redone
in `kin/`.

| Mutant | Run | What caught it |
|---|---|---|
| M1 `ul-size-kw-at` answers none | 53041061580 | D2059 |
| M2 `rd-keyword-items` does nothing | 53041092884 | D2059 |
| M3 `rd-kw-of` reads `min-content` as `max-content` | 53041120808 | D2059 |
| M4 `tl-one-width` ignores the keyword | 53041152558 | D2059 |
| M5 `rd-abs-widths` solves a keyword width as `auto` | 53041181474 | D2059 |
| M6 `bl-grid-grows` leaves a length maximum's row | 53041210267 | D2060 |
| M7 an `auto`-height grid's rows not grown | 53041238964 | D2060 |
| M8 `tp-atomic-width` unclamped | 53041267609 | D2059, D2061 |
| M9 `in-own-said` reads the written size | 53041298739, 53045988752 | survived: the written size is the keyword's size of the same row, a fixpoint; it would differ only where a keyword box's content moves between rounds, which no form here does. Its first run is what found §69.1's nested contribution |
| M10 `rd-fx-size` ignores the keyword | 53041331036 | D2059 |
| M11 `in-atomic-inner` is `in-inner` | 53046026253 | D2059 (nested) |

Gates: run 53052894104 on the final tree rebased on main ee36dba27 (code
commits 334746e8e, 0d28476c0): every gate PASS -- `engine`, `unit`,
`identity`, `limits`, the grid and flex gates (`gridplace`, `gridtrack`,
`gridline`, `gridgap`, `subgrid`, `flexline`, `flexcross`, `flexmain`),
`linebox`, `automin`, `driver`, `harnesses`, all 8 `eagerwin:--loop` groups,
`eagerwin:--fuzz`, `eagerwin:--flows`, `bb ci reach`'s (`positioned`,
`absolute`, `annot`, `bg-stream`, `bglazy`, `blend`, `cascade`, `color`,
`computed`, `counters`, `cssparse`, `driverrows`, `fontface`, `fontmatch`,
`fontpick`, `fontrun`, `imageset`, `lines`, `namedpage`, `pagesel`,
`pdfimage`, `selectors`, `shape`, `softmask`, `supports`, `values`),
`fragassert`, `driverboxtree`, `driverdocs` (cascade, computed), `check`,
`tables`, `running`, `pagebox`, `xref`, `footnote`, `logical`, `multicol`
(`jp2` not run: it fails on the runner on main). Locally on the rebased
tree: `bb unit`, `bb limits`, `bb api-diff`, `bb eagerwin`: exit 0, no FAIL.
Earlier runs: 53038544043 (0fb1c31d5: all PASS but `engine`'s B14 Thai
`min-content` row, rewritten above), 53046090556 (17020dca4, cancelled:
its `driverrows` runner hung past an hour; the same gate passed in 53052894104
on the same code).

Inventory (data/d2059/inventory-summary.json): 1,916 inputs, 5 changed, the
four hosts agree. Each uses `width: min-content`, which was nought and is now
the content's min-content width; before/after PDFs compared:

- `test/acceptance/textinput/probes.html`: the `min-*` and `space-*`
  `width: min-content` inline-block probes, which broke at every letter in a
  nought-wide box: `min-break-word` and `min-nowrap` are now `AAAA` on one
  line (`overflow-wrap: break-word` does not lower min-content, css-text-3
  5.5), `min-anywhere` stays a letter a line (it does).
- `test/driver/render/doc.html`: the `width: min-content; max-width: 150px`
  block (`and a` on one line, no longer a word a line); the rest of the page
  moves up by the lines it saved.
- `test/wpt/css/css-multicol/multicol-width-004.html`: the bordered
  `width: min-content` multicol is its content's 100px, not nought (same
  glyphs; WPT expects 80px and 150px, a multicol's own min-content -- §69.5).
- `test/wpt/css/css-text/word-break/auto-phrase/word-break-auto-phrase-001.html`
  and its reference: the bordered `width: min-content` boxes are their
  longest word wide, not nought (same glyphs).

### 69.5 Left

- `max-height`/`min-height` keywords against an explicit `height` (Chrome
  clamps to the content height; css-sizing-3 3.2 makes the block-axis
  keywords the automatic size, so nome's `none` is defensible).
- `fit-content(<percentage>)` read as `fit-content`.
- A keyword inside a shrink-to-fit parent reads the parent's width of the
  pass before (decided again by the loop, at most 4 rounds).
- A multicol's own min-content width (css-multicol-1: its column width, not
  its content's; multicol-width-004 expects 80px, nome gives 100px).
- M9 (`in-own-said`) survives: no form moves a keyword box's content between
  rounds.

## 70. The hunt's (al), (ak), (aj): an anonymous cell's mixed children, a float in an orthogonal root, a pin before a relaxation (D2065-D2067)

§67.3 left three `repro` rows. Each traced on the Go arm (scratch probes in
`bl-layout-body`, `pl-tok-matches`, `pj-unsettled-cuts`,
`rd-bands-step-pages`, `pj-page-cands-x`, `rd-avoid-probe-drops`).

### 70.1 (al) 121320 and 120751: an anonymous cell holding lines and a block (D2065)

Both minimize to a `<tbody>` whose first child is a `display: grid` `<tr>`
(121320: three rows; 120751: four). The grid row is no table box, so the
white space before it survives stage one of css-tables-3 2.2.1 (its
neighbour is not a table-non-root box) and stage two wraps the run --
the white space and the grid -- in one anonymous row and cell. `wrap-into`
attached the run with `attach-run`, as a run already grouped, so the cell
had an inline child (the text) and a block child (the grid): CSS 2.1
9.2.1.1's anonymous block was never made. The text pass gave the cell
lines; `bl-layout-body` walked its block child as well, deferred the grid
(taller than the room, `break-inside: avoid` in 121320), retreated to
child 1, and the capped pass -- whose `bl-capped` still takes the first
attached child -- deferred it again: retreat 1 from upto 1, D1952's check.
Not the check's fault, and not a walk to teach about mixed boxes: the box
tree was wrong. `wrap-into` now attaches with `attach-grouped` (kin,
boxtree): the cell's inline run gets its anonymous block. A table or a row
holds only table boxes after `table-fix`, so grouping changes nothing there.
121320's minimized document now renders exactly as the same document
without the white space.

Fixtures: boxtree row `an anonymous cell around an inline and a block
groups them (D2065)` (`<div class=t>x<p>y</p></div>`, `.t{display:table}`:
`anon-cell[anon['x']|p['y']]`); engine rows `D2065 an anonymous cell's
children are grouped` over docs/research/data/d2065 (the two minimized
documents render); `fuzz-known.txt` `fixed` rows 120751 and 121320 (were
`repro`). Mutant `wrap-into` back to `attach-run`: `bb boxtree` 135 of 136
(the new row), engine D2065 rows RED.

### 70.2 (ak) 121720: traced, not fixed (D2066)

Minimized to three units (docs/research/data/d2066/vertical-float-121720.html):
a paragraph, one with `break-before: page`, and a 40 mm `writing-mode:
vertical-rl` box holding a left float and text. The 1-page loop's window
anchored at the forced break meets reason 9 on its second attempt: its own
anchor record has the footnote queue -1, `pl-token-ahead`'s mark, set by
`pj-unsettled-cuts` (D1991): box 12 (the vertical box's text) is read
against a row its placements do not give. The cause is the rows: a float
inside an orthogonal flow root banded in the page's axes (the row's block
range 17 mm is the float's height, its inline size in `vertical-rl`), so
round 0 gives a row, round 1, broken against it, gives none, and the
two-state cycle is pinned (D1069) to the union. The whole render draws the
float over the vertical text. The window before cut at the forced break
without the vertical box in it, so the mark lands on a record already
committed. Fixing it is banding a float inside an orthogonal root in that
root's own mode (`rd-para-bands-at` and the text pass's line windows for a
turned root) -- writing-mode work, not a window rule; left as the `repro`
row, its description now the cause.

### 70.3 (aj) 120463: which rule wins, and the frame path made to find it (D2067)

D1764 (flow 0's page-local fit) and D1916 (the frame path) state one rule:
in a cycle, a paragraph whose union is no member's rows drops rule 3 first,
else it is pinned. D1676 and D1993 add the order: flow 0 judges the first
changed paragraph and lays the rest again after its refit; the frame path,
which judges a whole cycle at once, relaxes a later paragraph only past a
page the same in every member, and D1975 pins none after one it relaxed.
The answer for 120463 is the single sequential pass's (as D2041): flow 0's.
Two causes, each its own document:

* The 12-unit cut (data/d2067/pin-then-relax-120463.html): the frame path's
  cycle (rounds 2-4) pinned box 25 (union a member's rows) and, in the same
  step, relaxed box 48, whose rows changed only because 25's did; relaxed,
  48 re-broke and settled elsewhere. Flow 0 pins 25 at round 1 and 48,
  laid out after the pin, settles with its widows. D1993's test now applies
  after a pin as after a relaxation (`last-pin`, `rd-relax-would`): a later
  paragraph the pin may have moved, with no page between the same in every
  member, is neither relaxed nor pinned in that step, and is judged again
  if its cycle comes back. A paragraph whose rule 3 is already one is
  pinned as before.
* The 38-unit document (data/d2067/push-past-deferred-120463.html): u37 is
  a right float that does not fit page 6 and is deferred to page 7; u38
  after it (`orphans: 3; widows: 5`, three lines at full width) fits at page
  6's foot on flow 0. The frame path, a round late, broke it beside the
  float, four lines that its widows refuse to split, so it moved whole to
  page 7 and stayed there: D2041's two fixpoints again. D2042's probe
  refused it twice: `rd-push-probe-y` stops at any float sibling (here the
  deferred u37, -1), and the float was not u38's own
  (`rd-holds-float-on`). Now the walk steps over a float whose first
  placement is past the page before (`rd-deferred-past`; any other float
  still ends it), and a paragraph pushed by its widows (`alone`) is probed
  beside any float; an avoid box keeps D2001's own-float test. The probe
  drops u38's rows, the next round lays it at full width on page 6, it fits,
  and the loop settles on flow 0's answer.

Each document needs its own fix: with the wait off the 12-unit cut's
flows differ and the 39-unit repro's agree; with the probe change off the
39- and 38-unit documents differ and the 12-unit cut's agree (the cut
dropped the units that defer u37's float). Frame path only: flow 0's bytes
cannot change (every document here renders flow 0 byte for byte as
before). SPEC 2.2.1 amended (a pin as a relaxation; the float need not be
the paragraph's own).

Fixtures: engine rows `D2067 ...` (flow 1's pins and relaxations and
whether its PDF is flow 0's: `pins 1 relaxed 0 equal true`, `pins 0 relaxed
0 equal true`); `fuzz-known.txt` 120463 a `fixed` row.

### 70.4 Mutants, gates, inventory

Mutants (each baked into gen/go and run through the engine rows): `wrap-into`
with `attach-run` RED (both D2065 rows: the D1952 error; `bb boxtree` 135 of
136); the pin wait off RED (the 12-unit row `pins 1 relaxed 1 equal false`);
`rd-deferred-past` answering 0 RED and `alone` no longer exempt from the
own-float test RED (the 38-unit row unequal).

Gates: run 53061930891 on the code commit rebased onto dea403b9a: `engine`,
`unit`, `identity`, `limits`, `floats`, `footnote`, `driver`, `harnesses`,
`boxtree`, `driverboxtree`, `tables`, all 8 `eagerwin:--loop` groups,
`eagerwin:--fuzz`, `eagerwin:--flows`, and `bb ci reach`'s (`bg-stream`,
`bglazy`, `positioned`, `absolute`, `annot`, `cascade`, `color`,
`computed`, `counters`, `cssparse`, `driverrows`, `fontface`, `fontmatch`,
`fontpick`, `fontrun`, `imageset`, `namedpage`, `pagesel`, `selectors`,
`shape`, `supports`, `values`): PASS. Inventory 1,916 inputs, 0 changed,
the four hosts agree: no tracked input holds an anonymous cell with an
inline and a block, or the two frame-path cycles. Locally: `bb unit`, `bb
limits`, `bb api-diff`, `bb eagerwin`: exit 0, no FAIL.

### 70.5 Left

* (ak) 121720: a float inside an orthogonal flow root banded in the page's
  axes (70.2).

## 71. (ak) fixed: a float bands its paragraph in the paragraph's own writing mode; §69.5's block-axis keywords, `fit-content(P%)` and a multicol's min-content width (D2068-D2070)

### 71.1 A float in a vertical paragraph (D2068)

§70.2's trace was half the story. `rd-para-bands-on` built a paragraph's
rows from placements, which have been physical points since D931, and read
the float's x and y as its inline and block offsets, its `ff-inline-size`
and `ff-block-size` as its extents. Right in a horizontal paragraph; in a
vertical one the rows were transposed -- not only in an orthogonal root
(121720's `vertical-rl` box on a horizontal page) but in every paragraph of
a vertical page, where a sibling float's lines ran over it too (a
paragraph's own float happened to land near its right place: its offsets
were small in both axes). The fix reads both border boxes as physical
rectangles and converts the float's offset back into the paragraph's flow
mode (`ff-flow`, the mode its lines are broken in; an orthogonal root that
is itself the paragraph has its parent's `ff-mode`) with `gm-inline-offset`
/ `gm-block-offset` from line-left (`wm-ltr`, as `rd-place-descend` placed
it), its sizes along the paragraph's axes, the paragraph's inline and block
content sizes likewise. Horizontal paragraphs compute the same numbers as
before. A `shape-outside` in a vertical paragraph is NOT YET: the strips
(`rd-shape-strips`) read the shape with x as the inline axis, so there the
float area is its margin box.

121720's minimized document now settles in two rounds with no pin, both
flows byte-equal, and the 1-page windows no longer meet reason 9: its
`fuzz-known.txt` row is `fixed`.

Found on the way, not fixed: in a `sideways-lr` root atomic inlines are
placed from the line's top, not its line-left bottom, with or without a
float (text is right, bands are right).

### 71.2 A block-axis keyword clamp (D2069)

css-sizing-3 3.2: in the block axis the keywords are the automatic size,
the content's height. D2059 read a `min-height`/`max-height` keyword as
nought/`none`, so `height: 100px; max-height: min-content` stayed 100px over
30px of content. `lo-block-kw-clamps` (layoutfill, after the orthogonal and
cell passes) rewrites such a box as the form that means the same over the
automatic size C, used = max(MIN, min(MAX, H)): a maximum keyword is
`height: auto; max-height: H` (max(m, min(C, H))), a minimum one `height:
auto; min-height: min(M, H)` with no maximum (max(C, min(M, H))), both no
clamp (C); a percentage H moves as a percentage clamp. Only where `auto` is
the content's height: in-flow blocks and atomic inlines and floats, not
replaced, table, flex or grid item, orthogonal or out-of-flow boxes; the
facts keep the written height (margins adjoin as before). Left: a minimum
keyword beside a percentage height and a length maximum (no length to
compare at fill time).

### 71.3 `fit-content(P%)` and a multicol's min-content width (D2070)

`fit-content(P%)` had been plain `fit-content`. Layoutfill keeps the
percentage as -1 - P in `bm-fit-arg`; `bm-fit-length` resolves it against
the containing block, which `rd-kw-of` rebuilds from the stretch-fit size
with the box's margins and edges back on, `tl-one-width` from its `cb`. In a
contribution (`in-atomic-inner`) the cyclic percentage is `fit-content`'s.

css-multicol-1 / WPT multicol-width-004: a multicol's min-content size is
the smaller of its `column-width` and its content's, or under
`column-count: N` alone N of its content's and N - 1 gaps; nome had no
multicol case in `nome.intrinsic`. `in-mc-min` applies it where a block
row is written (`in-fill-fold`, the incremental `in-ft-row`, the recursive
`in-inner`), max-content raised to at least it. A container with spanners
is no multicol box (D1259: its column sets are), so a spanner's row is not
capped: 80px, 150px, 210px, 250px, the reference's.

### 71.4 Rows, mutants, gates, inventory

Rows (kin/scripts/engine.go), each form against an equivalent one:
D2068 six forms (a left float, a right float, a float's inline-end and
block-end margins, a left and a right float, a cleared block, a paragraph's
own float, a float after a full line, the root's own right float where the
turned root is itself the paragraph), each as a horizontal-tb root on a horizontal page and with its
physical axes swapped as a `vertical-rl` root and a `vertical-lr` root on a
horizontal page and a `vertical-rl` page, read in the root's own frame;
(control) a horizontal root on a vertical page; a vertical root's
`shape-outside: circle(30%)` against `none` (not yet); and 121720's
document, `pins 0 relaxed 0 equal true` (main: `pins 1`). D2069 28 rows:
each keyword as a maximum and a minimum over shorter and taller content
against `auto` or the written height, both clamps, a length maximum beside a
minimum keyword, percentage heights, a float, an inline-block, border-box,
a vertical page's `width` clamps, and (control) a flex item. D2070
`fit-content(50%)`/`(25%)` of 200px against `fit-content(100px)`/`(50px)`
on a block, a narrower block (control), a float, an inline-block, margins
and edges, border-box, a table and a flex item; the four multicol-width-004
cases and a `column-width` wider than the content against the widths the
rule gives; a `column-count: 3` float's max-content.

One existing row changed: B9's `a vertical-lr line moved past a float turns
about its own band` (a vertical-lr page, `日本<i></i>語A`, the float
250px along the inline axis after a full first line). It had pinned the
transposed rows: the first line moved to 6400 past a float drawn at 8000.
The float cannot sit beside that line (CSS 2.1 9.5.1 rules 6 and 8), so the
first line stays at 0, the float takes [8000, 14400] and the second line
starts at 14400 -- what the same document does laid out horizontally (the
new `a float after a full line` form compares exactly that).

Mutants, each in a throwaway worktree off the code commit, in the kin
source, run remotely (`engine:D2068`, `engine:D2069`, `engine:D2070`):

| Mutant | Run | What caught it |
|---|---|---|
| M1 `rd-para-bands-on` reads the inline offset as x again | 53074700441 | D2068 (every vertical-rl form) |
| M2 no margin-box fallback for a vertical paragraph's shape | 53074701581 | D2068 (the shape row) |
| M3 `lo-block-kw-clamps` not called | 53074702968 | D2069 |
| M4 a minimum keyword ignores a smaller length maximum | 53074703370 | D2069 (`max-height:50px`, `height:100px`) |
| M5 `bm-fit-length` cannot resolve a percentage | 53074703471 | D2070 (every `fit-content(P%)` form but the control) |
| M6 the containing block rebuilt without the box's margins | 53074702419 | D2070 (margins and edges) |
| M7 `in-mc-min` ignores `column-width` | 53074695067 | D2070 (80px) |
| M8 `in-mc-min` ignores `column-count` | 53074696485 | D2070 (210px, the `column-count: 3` float) |
| M9 max-content not raised to the multicol min-content | 53074700510 | D2070 (210px, the float) |
| M10 the paragraph's inline size from `ff-inline-size` (turned) | 53074694311, 53077524637 | survived at first (no row had a turned paragraph); then the root's-own-right-float form |
| M10b and its block size from `ff-block-size` | 53077524666 | the same form |

Gates: run 53074583394 on the code commit 42bb9eef4 (snapshot 7348ac3b):
`unit`, `identity`, `limits`, `floats`, `logical`, `multicol`, `automin`,
`driver`, `harnesses`, all 8 `eagerwin:--loop` groups, `eagerwin:--fuzz`,
`eagerwin:--flows`, `bb ci reach`'s (`positioned`, `absolute`, `bg-stream`,
`bglazy`, `cascade`, `computed`, `shape`), `fragassert`, `driverboxtree`,
`driverrows`, `tables`, `linebox`, `check`, `exclusion`, `flexmain`,
`flexcross`, `gridtrack`: PASS; `engine` 8196 of 8197, the B9 row above,
rewritten in da20eece7; `engine` on the final tree (da20eece7): run 53080764770, 8205 of 8205. Locally on the
code: `bb unit`, `bb limits`, `bb api-diff`, `bb eagerwin`: exit 0, no FAIL.

Inventory (data/d2068/inventory-summary.json): 1,916 inputs, 1 changed,
the four hosts agree: `test/wpt/css/css-multicol/multicol-width-004.html`,
whose `width: min-content` multicols were 100px (cases 1 and 3, the
content's) and are now 80px and 210px, all four cases as its reference
draws them (both trees rendered and compared with the reference). No
tracked input has a float beside text in a vertical paragraph, a block-axis
keyword clamp or `fit-content(P%)`.

### 71.5 Left

- `shape-outside` in a vertical paragraph (its margin box there).
- `sideways-lr` atomic inlines placed from the line's top (71.1).
- A minimum block-axis keyword beside a percentage height and a length
  maximum; a keyword clamp on a flex or grid item, a table or an
  out-of-flow box (their `auto` is no content height).
- `fit-content(calc(P% + L))` is `fit-content`; an absolutely positioned
  box's `fit-content(P%)` where its stretch-fit size is unknown is
  `max-content`'s.
- A multicol's max-content size is still its content's (raised to its
  min-content); an orthogonal multicol root is 7.3.2's as before.
- M9 of §69 (`in-own-said`) still survives.

## 72. A fresh hunt (130000, 131000), `sideways-lr` atomics and shapes in a vertical paragraph (D2071-D2073)

### 72.1 The hunt

On main 41270dc39 (remote run 53082735366, Go and Rust):
`eagerwin:--fuzz:--seeds:1000:--from:130000` (1,000 seeds, 241 windowed,
103 through EW2's bytes, 0 failures, 21 whole renders failed) and
`--from:131000 --with:tc-page` (230 seeds, 63 windowed, 2 failures, 6
whole renders failed). By class:

* Wrong bytes on the production route, or the whole render's two flows
  differing: (am) 131083 (below; the seed itself reported only
  `go:loop2,rust:loop2`, its flows `differ` being the frame path at the
  rounds limit -- equal at `NOME_LIMIT_ROUNDS=60` -- but its 13-unit cut has
  both).
* Windowed bytes wrong at 1- and 2-page windows: (an) 131284 (72.2).
* A render stopping: none but the rounds limit.
* The rounds limit (the budget, §67.1's class, counted, not judged): 21 +
  6 = 27 whole renders (130069, 130086, 130101, 130107, 130134, 130135,
  130288, 130309, 130400, 130404, 130425, 130452, 130565, 130586, 130681,
  130770, 130827, 130860, 130958, 130959, 130997; 131053, 131239, 131258,
  131762, 131765, 131787), two of them reaching 13 (a probe restarts the
  count, D1967).

Neither is fixed. Both fail identically on main 41270dc39 (a Go arm built from
it). Each was cut down by ewfuzz's minimizer and then by a unit-line ddmin
over the Go arm (a scratch tool: the units are fuzzdoc's lines; a probe
renders the cut and keeps it while the named check still fails).

(am) `131083 --units 1502 --only floats,widows,margins,rows`, unequal at
2-page windows; its 13-unit cut
(docs/research/data/d2073/pin-flows-131083.html) has the WHOLE render's two
flows differ and the production route unequal. Both flows pin u1364 (D1069)
and lay it out narrow, below u1362's right float where no float is beside
it; the frame path pins u1366 too, its first line narrow. It needs `widows:
5`, `orphans: 4` and the float's `margin-top: 23px` (without any one of
them both flows agree, nothing pinned or one paragraph relaxed). A cycle's
tie-break the two flows take differently -- (ad)'s and (aj)'s class; not
fixed, a `repro` row and parking lot (am).

### 72.2 (an) 131284: a broken float's run and a window's cut (not fixed)

`131284 --units 240 --only named,floats,long` (a 12-unit cut): u214 is a
right float of several paragraphs on `chap` pages (`margin-top: 27mm`) that
breaks over three of them and ends on the page u224 starts, an `app` page
(`margin-bottom: 21mm`). A float broken over pages is painted on each page
as its whole box cut there (css-break-3 5.4.1, `ir-block-strips`: each
fragment's strip is the fragments' joined extent), so page 1's bytes hold
the size of the float's last fragment -- which is on a page named by a unit
past a 1- or 2-page window's units. The window laid that page out as
`chap`, and the box drawn (and clipped away) on page 1 was 7.6pt short;
every visible mark was the whole render's. Without the `app` page's bottom
margin, or with u224 `chap`, the windows are equal. The production route
is equal (it windows no such cut). Same on main 41270dc39.

Two fixes were tried and neither is kept (projloop and pull are main's):

* Every page end inside a float's run marked no cut (as
  `pl-token-unsettled` marks one), so a window cuts before the float or
  after its last page, with the unit that names that page. 131284 was equal
  (32 and 24 windows; main 41 and 27, unequal), the full seed too, and
  mutants of it were red; but the remote loop (run 53089945910) found
  `block/pin-lost-refused` -- D2029's document, built to be declined --
  windowed with its pinned paragraph wide on both arms: the marks moved the
  cuts so the window that commits u151's page was no longer one the window
  before named its pin to, and `pj-pin-carry`'s check never ran on it.
* A block window that commits a page of a float running on past its
  committed pages declined (a new reason). 131284 and `pin-lost-refused`
  declined, but so did `book/192` and `realistic/24` (run 53093990266),
  which the loop requires to window: a broken float is common in a book.

Left: the window lays out its pages past its own units under the last page
name it knows. A fix either reads a broken float's later fragments only
where the window's own units name their pages (and declines only then), or
paints the clipped box from what the page itself holds; the first also needs
D2029's check to see pins across a moved cut. A `repro` row and parking lot
(an).

### 72.3 `sideways-lr` atomic inlines (D2071)

css-writing-modes-4 2.1: a `sideways-lr` line's inline axis runs up the
page and its over side is the left; `db-turn-back` turns its glyphs a
quarter counter-clockwise about the fragment's bottom-left corner. Its atomic
rows were placed by `rd-atomic-y` as `vertical-lr`'s, from the fragment's
top down. Now a row at line-left offset i, s along the line, has its top at
the fragment's bottom less i + s (`x` was right already: the block offset
rightward from the left edge). Engine rows: D2068's eight float forms and
the words alone, each in a `sideways-lr` root on a horizontal page and on a
`sideways-lr` page, read in the root's frame (inline up from its bottom,
block rightward) against the horizontal form.

### 72.4 A shape in a vertical paragraph (D2072)

D2068 left a `shape-outside` in a vertical paragraph at its margin box: the
strips (`rd-shape-strips`) cut the shape with x as the inline axis and y as
the block axis, right only horizontally. A shape's geometry is physical --
its reference box, an `at` position, an inset's sides, a box's radii, a
polygon's and a path's points, an image's rows -- so it is resolved
physically and written in the paragraph's frame: `ex-rec-turn` (kin,
exclusion) maps a point (X, Y) to inline `oi + si Y` and block `ob + sb X`
(`rd-shape-turn`: `si` -1 in `sideways-lr`, whose inline axis runs up;
`sb` -1 in the `-rl` modes, whose block axis runs leftward) and writes one
of four plain forms -- a box (corners and their radii permuted, across and
down swapped), an ellipse (centre turned, radii swapped, a margin still
swept), segments (a path's, or a polygon's edges with no slack, which is
`ex-poly-span`'s walk), an image's rectangles -- which `ex-turned-span`
reads with the existing spans, so the margin sweeps and the image and path
readings are the horizontal ones transposed. The reference box and the
float's thicknesses are turned the other way first (the frame's inline
start is the physical top, or the bottom in `sideways-lr`; its block start
the left or the right). The strip cache's key has the paragraph's flow mode.
Horizontal paragraphs take the old path untouched.

Engine rows (`D2072`): ten forms -- `circle(30% at P)`, `ellipse()`, an
ellipse with `shape-margin`, `polygon()`, a polygon with `shape-margin`,
`path()`, `inset() round A / B`, `border-box` with one elliptical corner,
`content-box` with asymmetric margins and padding, `url()` of an alpha
triangle -- each as a left and a right float, written for the horizontal
root and mapped point by point (and side by side, corner by corner) for a
`vertical-rl`, a `vertical-lr` and a `sideways-lr` root, all on a horizontal
page, read in the root's frame against the horizontal form; (control) the
horizontal circle is not its margin box. D2068's "not yet" row is replaced.

### 72.5 Mutants

| Mutant | Change | Run | Verdict |
|---|---|---|---|
| M1 | `rd-atomic-y` without the `sideways-lr` branch | 53088880816 | RED (17 of 17 `D2071` rows) |
| M2 | `rd-shape-turn` always 0 (no turn) | 53088884800 | RED (41) |
| M3 | a vertical paragraph's shape its margin box again | 53090842655 | RED (57 of 67) |
| M4 | a box's radii not swapped across and down | 53088891864, 53090932923 | survived the first rows, RED (6) |
| M5 | a box's corners not flipped | 53088894563, 53090844335 | survived the first rows, RED (5) |
| M6 | the float's thicknesses not permuted | 53088897350, 53090847799 | survived the first rows, RED (3) |
| M7 | an ellipse's radii not swapped | 53088901418 | RED (9) |
| M8 | an ellipse's margin not swept | 53088904382 | RED (6) |
| M9 | an image's rectangles unturned | 53088907194 | RED (5) |
| M10 | an ellipse's centre unturned | 53088911114 | RED (6) |
| M11 | segments unturned | 53088913696 | RED (15) |
| M14 | the strip cache's key without the flow mode | 53090850196 | survives, equivalent |

M4-M6 survived the first rows because every radius and border there was
symmetric about the turn (one elliptical corner at the block-start
inline-start, which every vertical mode maps to a corner the lines never
pass; a right float's form not mirrored). The rows now put the elliptical
corner where the lines pass, mirror a right float's form, and add a
`padding-box` form whose one radius is stepped in by asymmetric borders.
M14 is equivalent: the cache is per float record, and a float bands only the
lines of its own formatting context, whose flow mode is one (a box whose
`writing-mode` differs from its parent's is an independent formatting
context); the mode stays in the key as the strips' own input.

### 72.6 Gates

On the final tree (785015449, SPEC and docs beside it): run 53095268134,
all PASS -- engine (8,288 of 8,288), unit, identity, limits, floats,
logical, shape, exclusion, driver, harnesses, the eight `eagerwin --loop`
groups, `--fuzz` (150 seeds, 0 failures), `--flows`, bg-stream, bglazy,
cascade, computed, fragassert, driverboxtree, positioned, absolute, tables,
linebox, check. Inventory: 1,916 inputs, 1,916 byte-identical, the four
hosts agree, 0 changed (no tracked input has an atomic inline in a
`sideways-lr` line or a shape in a vertical paragraph). Local: unit,
limits, api-diff, eagerwin green. Two earlier runs were cut short by the
D2073 attempts (53089945910, 53093990266; 72.2).

### 72.7 Left

- (am) 131083 and (an) 131284, `repro` rows (72.1, 72.2).
- From §71.5, still: a minimum block-axis keyword beside a percentage
  height and a length maximum; a keyword clamp on a flex or grid item, a
  table or an out-of-flow box; `fit-content(calc(P% + L))` is
  `fit-content`; an absolutely positioned box's `fit-content(P%)` where its
  stretch-fit size is unknown; a multicol's max-content size; §69's M9.
  §71.5's `sideways-lr` atomics (D2071) and vertical shapes (D2072) are done.
- A shape in a vertical paragraph on a vertical page is read through the
  same turn (the D2072 rows put the roots on a horizontal page; D2071's rows
  cover a `sideways-lr` page for floats without shapes).

## 73. (an) and (am) fixed: a broken float's run past a window's units, a later pin in a pin's step, a push beside a float's rest (D2074-D2076)

### 73.1 (an) 131284: the window asks for more units (D2074)

§72.2's case: u214, a right float broken over three `chap` pages, ends on
the `app` page u224 starts; every page draws the float's whole box cut
there (css-break-3 5.4.1, `ir-block-strips`), so a committed page's bytes
read the size of the float's last fragment, and that fragment's page was
laid out by a window whose units stopped before u224 -- under the last
page name it knew. The Go arm instrumented (each block window's committed
pages, its floats placed on more than one page, each resident unit's first
page): the two windows that committed pages 1 and 2 of the float held 20
units starting on pages 0-3 and placed the float on pages 1-5; every other
window holding a broken float had a unit starting on or after its last
page.

Neither direction §72.2 named was taken. Reading the float's later
fragments only as far as the window's units name their pages and declining
otherwise is attempt (ii) narrowed, still a decline; painting the clipped
box from the page's own fragment changes every whole render with a broken
float. The window instead asks for more units, as a window with no cut does
(D1897's `pl-grow`, doubled up to twice a production window's weight, then
the decline): once `pl-pages` has cut a block window that is not the last,
`pj-float-run-reach` (`nome.projloop`) finds a float placed on a committed
page and on a page past every resident unit's start, and answers `pl-grow`.
The grown window's units start on that page or later, so it names it as
the whole render does. It marks no page no cut, so the cut is the window's
own and D2029's check (`pj-pin-carry`) runs on it as before -- what broke
attempt (i). 131284: 39 and 24 windows, equal (main 41 and 27, unequal);
block/pin-lost-refused and 4581 declined as before; 60103 63 and 46
windows equal; book/192 928 and 792, realistic/24 83 and 97 windows, equal
(Go arm, locally).

### 73.2 (am) 131083's 13-unit cut: a later pin waits (D2075)

docs/research/data/d2073/pin-flows-131083.html. Instrumented
(`rd-bands-step-pages`' decisions): the frame path finds a cycle at round 6
(found 5); box 35 (u1364) has floats differing and a union that is a
member's rows, so it is pinned; box 38 (u1366), the next, likewise --
`member` 1, and `rd-ph-apart` after the pin 0 (no page between the same in
every member). D2067's wait applies only where `member` is 0 (the union no
member's, about to be relaxed), so box 38 was pinned in the same step, its
first line narrowed with no float beside it. Flow 0 pins u1364 in its
page-local fit and lays u1366 again after it: settled, unpinned. The wait
now applies whether or not the union is a member's rows (the test is
`last-pin`, then `rd-ph-apart`, then `rd-relax-would`, as D2067's). Flow 1
`pins 1 relaxed 0`, the PDF flow 0's; flow 0's bytes on this document are
main's (both PDFs compared).

### 73.3 The rest of 131083: a push beside a float's rest (D2076)

The full seed still failed at 2-page windows. A unit-line ddmin over the
1,502 units (the Go arm, criterion: a windowed render unequal) gave a
23-unit cut (docs/research/data/d2076/push-rest-131083.html) whose flows
differ with no pin: u1362's right float breaks over page 2's end, so its
fragment fills page 2 to the foot; flow 0 lays u1382 (`widows: 5;
orphans: 4`) there, four lines narrowed beside it, and six on page 3, five
beside the float's rest. The frame path, a round late (u1381 laid out
against rows from where it had been), pushed u1382 whole to page 3 and kept
it: broken against the rest's rows alone it is eight lines, 4|4 refused by
its widows -- D1994's fixpoint, but D1994's probe skips a paragraph with
rows on its page. `rd-push-probe-rows` now also takes a paragraph whose
rows are all floats' and every float on its page was placed first on an
earlier page (`rd-floats-continued-on`): its probe rows are the page
before's at the place it would start, then its own moved down by the
height of the lines that fit there plus its start edge (its next piece
starts after a break, with no start edge); `rd-widow-probe-bands` drops its
own rows before merging the probe's. The next round breaks it into ten
lines, 4|6 fit, and the rows it derives are the probe's: flow 0's answer.
Frame path only (`widths` non-empty), so flow 0's bytes cannot change.

Left, (ao): the full seed still fails. Its next cut
(docs/research/data/d2076/own-float-rest-131083.html) has u1385 open with
its own 105 mm left float: flow 0 lays it at page 2's foot beside u1362's
broken float, its own float broken too; the frame path keeps it whole on
page 3 beside the rest and its own float. D2076's probe takes only a page
whose floats are all rests, and D2042's avoid probe only a page before with
no rows at the place; this needs a probe that moves the paragraph with its
own float onto a page whose float runs to the foot.

### 73.4 Mutants

Each baked into a copy of the generated Go (the Go arm, `ewslice.go`'s
fuzz entry and a two-flow probe as the engine rows' `flows`), the fixture
rendered:

| Mutant | Change | Verdict |
|---|---|---|
| M1 | `pj-float-run-reach` answers 1 | RED (131284 41/27 windows, unequal) |
| M2 | D2075's wait only where `member` is 0 (D2067's) | RED (the 13-unit cut `pins 2`, unequal) |
| M3 | `rd-floats-continued-on` answers 0 | RED (the 23-unit cut unequal) |
| M4 | own rows not moved down (`down` 0) | RED (the 23-unit cut unequal) |
| M5 | own rows not dropped before the probe's merge | survives, equivalent |
| M6 | own rows not appended | RED (an index error) |

M5 is equivalent wherever a float's rest has the inline extent of its
fragment on the page before (one containing block, one inline geometry on
both pages): the unmoved copy of the rest's rows covers lines that the
page before's fragment (to the foot) and the moved copy already narrow with
the same extent; the cut settles in the same 6 rounds. The drop stays: the
probe's rows are the paragraph's rows at its probed place, not a union
with rows of a place it left.

### 73.5 Gates, inventory

Run 53106271876 on the code commit (5ce4e054a, on main 0aaaa00af): engine
(8,290 of 8,290), unit, identity, limits, floats, driver, harnesses, the
eight `eagerwin --loop` groups (block/fuzz-131284 39 and 24 windows, equal
on Go, Rust, Java and C#; block/pin-lost-refused declined; realistic/24 83
and 97, realistic/96 413 and 403, book/192 928 and 792), `--fuzz` (131284's
`fixed` row passes, 131083 reported known), `--flows`, `bb ci reach`'s
bg-stream, bglazy, cascade, computed and shape, and fragassert, boxtree,
driverboxtree, positioned, absolute, tables: PASS. Inventory 1,916 inputs,
1,916 byte-identical, the four hosts agree, 0 changed: no tracked input has
a float broken past a window's units (the inventory renders whole), a
second pin in a cycle's step, or a paragraph pushed beside a float's rest
on the frame path. Local: `bb unit` (1,965 laws a language), `bb limits`,
`bb api-diff`, `bb eagerwin`: exit 0, no `FAIL`.

### 73.6 Left

- (ao) 131083's next cut (73.3), a `repro` row.

## 74. The sizing leftovers: keyword clamps past in-flow blocks, `fit-content(calc(P% + L))`, a multicol's max-content width, §69's M9 (D2077-D2079)

§71.5 and §72.7 left five things. Every row below compares a form against
an equivalent explicit one (the same box with the size the keyword or the
calc comes to written out, or with `auto`), not a pinned number.

### 74.1 Keyword clamps where `auto` is not the content's height (D2077)

D2069's `lo-block-kw-clamps` rewrites `max-height: min-content` as
`auto` with `max-height: H` and so on, which holds only where a box's
`auto` height is its content's. A flex or grid item's `auto` is its line's
or area's stretch; an absolutely positioned box's is 10.6.4's leftover; a
table's height is a minimum. So for those (and for a minimum keyword beside
a percentage height and a length maximum, where there is no length to
compare when the facts are filled) layoutfill writes flags
(`bm-block-kw`: 1 a minimum keyword, 2 a maximum one) and layout applies
css-sizing-3 3.2 itself with C, the box's content block size:

- `bl-block-size` ends with max(MIN, min(MAX, H)) with C in place of the
  keyword bound. C is the raw content size asked past a definite height
  (`bl-block-size-raw` with `escaping` -1) less the block edges, and at
  least the text pass's line total (`bm-kw-content`, C + 1, written by
  `tp` after `ar-record-content`; a paragraph's lines are not children).
- A flex row item's stretch: `ca-item-cross` had been passed `ca-none` for
  both bounds, so a stretched item ignored `max-height: 30px` too
  (css-flexbox-1 9.4 step 11; main drew it 100px in a 100px line).
  `bl-flex-cross-bound` gives the outer bound, a keyword's the item's
  content cross size.
- A column item (`bl-col-item`): the keyword bound is the item's content
  main size (`bl-col-content`) for the hypothetical main size and the
  flexed clamps, in place of the automatic minimum.
- A grid item (`bl-grid-clamp` takes `have`, the content size as first
  laid out): the stretch to the area and an explicit height are clamped.
- An absolute box (`rd-fx-kw-block`): the height 10.6.4 places it by, so
  `bottom: 0; height: 100px; max-height: min-content` sits on its content.
- A table or cell: a maximum keyword is `auto` with no maximum (the
  content is a floor anyway), a minimum one nought.

In the inline axis a TABLE'S `min-width`/`max-width` had drawn its box but
laid its columns out at the unclamped width (main: `min-width: 200px` on a
table of two words, columns 92px wide in a 200px box). `tl-bound-width`
holds the table's used width to its `max-width` and raises it to its
`min-width` before the columns are laid out (css-tables-3 3.9.3), a
keyword bound being the columns' min-content or max-content width and
`fit-content` the `auto` one; a keyword-bound table's own intrinsic row is
`tl-intrinsic`'s (its `width` had been its row). Fixed layout still needs an
authored `width`.

### 74.2 `fit-content(calc(P% + L))` and an absolute box's `fit-content(P%)` (D2078)

`ul-fit-split` splits a `calc()` argument that is a percentage plus a
length into `bm-fit-arg` -1 - P and `bm-fit-add` L; `bm-fit-length` adds
L after the percentage, never below nought. Anything else with a
percentage stays `fit-content`. An absolutely positioned box's
`fit-content(P%)` had been `max-content`'s where its stretch-fit size was
unknown: `rd-abs-widths` now gives a keyword width its containing block's
width less margins and edges as the available size, and at its static
position (both insets `auto`) writes the clamped size too, so P% is of the
positioned ancestor's padding box, not of the parent's width (a 300px
containing block through a 100px parent: 150px for 50%).

### 74.3 A multicol's max-content width (D2079)

css-multicol-1 3.4's pseudo-algorithm, read backwards (Blink's rule): the
narrowest width at which every column takes its content unwrapped is N
columns, each max(`column-width`, the content's max-content width), and
N - 1 gaps, N the count or 1 where it is `auto`; at least the min-content
size (D2070). `in-mc-max` at `in-inner`, `in-fill-fold`'s end and
`in-ft-row`. Main gave a `column-count: 2` float of two 40px words 92px
(its content's); now 194px (2 x 92 + 10), against `width: 194px`.

### 74.4 §69's M9 (`in-own-said` reads the written size)

Hunting a form for it found two bugs, both fixed in D2079:

- A KEYWORD BOX'S SUBTREE WAS WALKED AT ITS `auto` WIDTH.
  `rd-shrink-inline-blocks` walks the content widths (`bl-content-inline`)
  once, before any keyword size is written, so a `fit-content` inline-block
  in a `width: min-content` block was shrunk into the block's stretch: the
  block 40px, the inline-block 92px on one line past it. It now walks a
  keyword box's subtree again from its own containing width once its size
  is written (`bl-content-inline-cache` keeps each box's).
- A KEYWORD CHILD'S CONTRIBUTION WAS ITS FIELD'S ROW. A float holding a
  `width: min-content` block of two words was 92px wide (the block's
  max-content row) with the block 40px inside it: css-sizing-3 5.2 makes a
  keyword box's contribution its keyword's size for both.
  `in-kw-row` (the rows the folds read) and `in-atomic-inner` (the
  recursive folds) give it, as the paragraph measure already did for
  atomics (§69.1).

Before these fixes the mutant told the trees apart on the forms that
found them (a probe on the generated Go: the inline-block's block 40px,
the mutant's 92px). On the final tree it survives every form tried (38
probes, the Go arm with and without the mutant: keyword boxes in
floats, flex items, grid items, table cells and shrinking inline-block
chains, a `fit-content` box whose container changes between passes), and
it is equivalent as far as the pipeline goes: a parent's fold reads a
written keyword box's cell, not its row (`in-contrib`, D1867), in both;
the box's own row is read only as the `fit-content` clamp of
`rd-shrink-inline-blocks`, and the written `fit-content` size is already
that clamp at the same available width, which each pass's walk gives again
from the root before the clamp is read. A form would need a `fit-content`
box whose available width grows between passes after it was written below
its max-content size; no such form was found.

### 74.5 Rows, mutants

119 engine rows: D2077 99 (19 block-axis forms for each of `min-content`,
`max-content`, `fit-content` and `fit-content(20px)` -- flex row item over
a length and over a line, stretched, column, grid, table, cell, absolute by
height, by insets and at the bottom, minimums, percentage heights -- 4
stretch and control rows, 19 inline-axis table, flex, grid and absolute
rows), D2078 10, D2079 10; and D2069's flex-item control, which had pinned
the item keeping its written height, now a row that it is its content's.
On main (run 53132032782, main's tree with these rows) 68, 8 and 8 of them
fail, and the D2069 row.

Each mutant in the kin source, re-emitted, the rows' filter run remotely:

| Mutant | Run | Verdict |
|---|---|---|
| M1 `bl-block-size`'s keyword clamp never applied | 53124542124 | RED, 40 of 99 |
| M2 the stretch's keyword maximum dropped | 53124713337 | RED, 4 |
| M2b the stretch's length maximum dropped | 53132670147 | RED, 6 |
| M3 `bl-col-item`'s keyword clamps never applied | 53124780917 | RED, 8 |
| M4 `bl-grid-clamp`'s keyword maximum dropped | 53124812688 | RED, 4 |
| M5 a table's maximum keyword not rewritten | 53124850403 | RED, 8 |
| M6 `rd-fx-kw-block` always the clamped height | 53126536963 | RED, 4 |
| M7 the text pass records no `bm-kw-content` | 53126568207 | RED, 4 |
| M8 a minimum keyword beside a percentage and a length max not flagged | 53126602530 | RED, 8 |
| M9a a table's `min-width` ignored in `tl-bound-width` | 53135102322 | RED, 2 |
| M9c a table's `max-width` ignored | 53135133025 | RED, 2 |
| M9b an `auto` table never takes a bound | 53126669117 | RED, 4 |
| M10 a keyword-bound table's row its `width` (not `tl-intrinsic`) | 53128764374 | RED, 4 |
| M11 `bm-fit-add` ignored | 53128795821 | RED, 6 of 10 |
| M12 an absolute box's keyword width given no available size | 53135166284 | RED, 5 |
| M13 no write at the static position | 53128864347 | RED, 1 |
| M18 `ul-eval-slot` does not evaluate a calc argument | 53131173753 | RED, 5 |
| M14 `in-mc-max` off | 53132705614 | RED, 5 of 10 |
| M15 `in-mc-max` without `column-width` | 53131064803 | RED, 2 |
| M16 `in-mc-max` without `column-count` | 53131098175 | RED, 4 |
| M17 a keyword box's subtree not walked again | 53131135014 | RED, 3 |
| M20 `in-kw-row` reads the field's row | 53132741621 | RED, 2 |
| M21 `in-inner-min`'s fold through `in-inner`, not `in-atomic-inner` | 53132780317 | survives |
| M19 = §69's M9, `in-own-said` reads the written size | 53131213137 | survives (360 D20xx rows) |

M1-M8, M9b, M10, M11 and M13 ran on the first form of the code (before
§74.4's fixes; their code and rows are unchanged since), the rest on the
fixes. M21 is equivalent by the loop: `in-inner`'s recursive
folds serve a keyword box's own measure, and a child whose keyword size
the first pass got wrong there is read at its written size from the next
pass on (`in-contrib`), which is what the 38 probes show; the change
stays, as the rule the row folds (`in-kw-row`) follow. M19: 74.4.

The first form of `tl-bound-width` also read a keyword bound itself; its
mutant (the keyword ignored) survived because `rd-kw-bounds` has written a
keyword bound as a length before tables are laid out, so that branch was
dead and is gone.

### 74.6 Gates, inventory

Run 53131356267 on the code commit (ce5852f94, on main 1f5f38e88): engine
(8,409 of 8,409), unit, identity, limits, gridplace, gridtrack, gridline,
gridgap, subgrid, flexline, flexcross, flexmain, tables, automin, multicol,
positioned, absolute, driver, harnesses, the eight `eagerwin --loop`
groups, `--fuzz` (150 seeds, 0 failures), `bb ci reach`'s bg-stream,
bglazy, cascade, computed and shape, and fragassert, driverboxtree,
driverrows, linebox, floats, check: PASS. Inventory
(data/d2077/inventory-summary.json): 1,916 inputs, 1 changed, the four
hosts agree. The change is test/flex/css-flexbox-1.html's overview
example, a `display: table` with `min-width: 672px` and two 300px cells:
main drew the table 672px wide but laid its columns out at their own
width (cells 320px and 279px, the rest empty); now the columns fill the
672px (332px and 315px), so "This is the best computer money can buy, if"
and "Only capable of printing ASCII art." take one line fewer each (74.1's
table bound; rendered on both trees' generated Go, the cells' fills as
above). Local: `bb unit` (1,965 laws a language), `bb limits`, `bb
api-diff`, `bb eagerwin`: exit 0, no `FAIL`.

### 74.7 Left

- M19 (§69's M9) and M21 survive, argued equivalent (74.4, 74.5).
- A flex or grid container's own block-axis keyword clamp stays nought or
  `none` (its `auto` is its lines' or tracks'; not asked here).
- An orthogonal multicol root's max-content size is 7.3.2's as before.
- Fixed table layout needs an authored `width`: a `min-width` alone gives
  an `auto` table its bound but not fixed layout (CSS 2.1 17.5.2.1 asks for
  a `width` that is not `auto`).

## 75. D2077's leftovers and the 132000 hunt (D2080-D2082)

§74.7 left three sizing items; a fresh `--fuzz` hunt over seeds
132000-133229 followed. Every new row compares a form against an
equivalent explicit one.

### 75.1 A flex or grid container's own keyword clamp (D2080)

`lo-block-kw-clamps` left a flex or grid container's `min-height` and
`max-height` keywords at nought and `none`: its `auto` height is its
lines' or tracks', so the D2069 rewrite (the keyword as the `auto` form's
length) holds for it as for a block. It now applies in flow, floated, as
an item (also flagged, `bm-block-kw`, so a stretch or a flexed size takes
the content's bound) and absolutely positioned beside an `auto`
block-start or block-end inset. The rows found one more bug on the way:
`bl-block-size` applied a maximum keyword after `min-height`, so a flex
item's `height: 100px; min-height: 50px; max-height: min-content` over
30px content was 30px; the maximum now applies first (CSS 2.1 10.7), the
minimum keyword last.

### 75.2 An orthogonal multicol root (D2080)

css-writing-modes-4 7.3.2 sizes an orthogonal multicol root from its
CONTENT's min-content and max-content sizes. `in-mc-min`/`in-mc-max` gave
its own-frame row a multicol's (N columns and N - 1 gaps), so a
`writing-mode: vertical-rl; column-count: 2` root of two words was 74px
tall on main, one column of words at its top; now 32px, as without
columns. Both return the content's row for a box with `bm-ortho-mode`.

### 75.3 Fixed table layout (D2080)

css-tables-3 3.5.1: a table is laid out in fixed mode when
`table-layout` is `fixed` and its specified width is not `auto` or
`max-content`. nome keyed fixed mode on any used width (`td-want`), so a
fixed `auto` table that a flex line or a grid area gave a width, and a
`width: max-content` one, were laid out fixed (equal columns), while a
`fit-content` one was laid out automatically. `tl-fixed-mode` reads the
specified width: a length, a percentage, `min-content`, `fit-content`
(fixed at its `auto` width) or `fit-content()` is fixed; a `min-width`
alone is not. CSS 2.1 17.5.2.1 lets a UA lay an `auto` table out fixed;
css-tables-3 does not, and SPEC now says so. `tl-squeezed` keeps
`td-fixed`: its only caller (`pl-known` 2) is never reached for an `auto`
fixed table (`pl-fixed` declines it).

### 75.4 The hunt (D2081, D2082)

Run 53141565589 on main 2c1e8de8b: `--seeds 1000 --from 132000` (241
windowed, 759 declined, 87 byte-row, 2,585 s) and `--seeds 230 --from
133000 --with tc-page` (49 qualified, 22 windowed). Three classes:

- 26 whole renders at the rounds limit (132038 132091 132154 132167
  132226 132276 132309 132379 132415 132439 132475 132534 132561 132620
  132636 132664 132719 132731 132746 132805 132840 132879 132901 132906
  132972 133075): the known class (the budget; their flows differ at the
  limit, not a (b') row).
- (ap) 132970, wrong bytes in both loops, flows equal. Minimized to
  `132970 --units 15 --only page-first,hyphens`: body text with
  `hyphens: auto` and a margin box holding `-`. The break's inserted
  hyphen had no ToUnicode pair (the shaped text holds no glyph for it), so
  the whole render drew it plain because the margin box's pair named its
  glyph as `-`, and a write window whose pages' margin boxes are held
  (D1902: laid out in the last window) drew it under ActualText; the
  notes (`ef-plain-note`) cover only glyphs a window's pairs name. Fix
  (`tp-hyphen-pair`): a paragraph whose lines break at an inserted hyphen
  names its glyph in its own table (`pa-hyphen-source`'s `-` or U+2010)
  unless the table already does, so every render reads it as the body's.
- (aq) 132295, reason 9 (a resumed window did not reach its token) in
  both loops, flows equal. Minimized to `132295 --units 156 --only
  named,floats,slot`, and by hand to four units: a block, a right-floated
  paragraph, a `page: app` paragraph, a paragraph. The first window cut at
  the `app` page's forced break; the next window, laid out from its
  carried predecessor (the float), had no in-flow sibling before the
  break, so no break, and laid the unit on the float's page. Fix
  (`pl-unit-pages`): a page whose unit follows a floated unit is no edge.

Both are `fixed` rows in `kin/scripts/fuzz-known.txt`. Neither is a flow
fixpoint case, so no (b') row.

### 75.5 Rows, mutants

84 engine rows (`D2080`): 72 container forms (18 for each of
`min-content`, `max-content`, `fit-content`, `fit-content(20px)`: flex
and grid containers in flow, a column flex, floated, inline-flex, as a
flex item, stretched, flexed in a column, as a grid item, absolute by
height and at the bottom, the max-before-min order on a container, a
flex item, an absolute box and a grid item), 4 orthogonal multicol roots
against the same root without columns, 8 fixed tables against the form
whose mode is not in doubt. Main's tree with these rows (local): 77 of 84
fail (the 7 that pass are the 4 "over 150px is 100px" rows and 3
controls).

| Mutant | Run | Verdict |
|---|---|---|
| M1 no container rewrite | 53146203448 | RED, 56 of 84 |
| M2 no absolute branch | 53146425675 | RED, 8 |
| M3 no item flag | 53146829087 | RED, 8 |
| M4 the maximum keyword applied after the minimum again | 53147039011 | RED, 12 |
| M5 `in-mc-max`'s orthogonal guard off | 53147266926 | RED, 3 |
| M6 `in-mc-min`'s orthogonal guard off | 53147533443 | RED, 1 |
| M7 a keyword width never fixed | 53147838596 | RED, 2 |
| M8 `max-content` counts as fixed | 53148241057 | RED, 1 |
| M9 the old rule (`td-fixed` and a used width) | 53148501080 | RED, 5 |
| M10 a fixed `fit-content` table's width not applied | 53148790355 | RED, 1 |

D2081's checks are its two `fixed` rows, which the fixed run requires to
pass; each fix reverted in the generated Go arm (`tp-hyphen-pair`
answering at once; the floated-predecessor test off) makes its row fail
again (132970 unequal; 132295 reason 9), the other passing.

### 75.6 Gates, inventory

Run 53150884693 on 0501bd638 (main 2c1e8de8b): engine, unit, identity,
limits, gridplace, gridtrack, gridline, gridgap, subgrid, flexline,
flexcross, flexmain, tables, automin, multicol, positioned, absolute,
floats, driver, harnesses, the eight `eagerwin --loop` groups, `--fuzz`
(with the two new `fixed` rows), `--flows`, `bb ci reach`'s bg-stream,
bglazy, cascade, computed and shape, and fragassert, driverboxtree,
driverrows, linebox, logical, check: PASS. Inventory: 1,916 inputs, 4
changed, the four hosts agree. All four are D2081's inserted hyphen:
test/hyphen/bundled.html, test/hyphen/registered.html,
test/packs/requests.html and test/chromediff/doc-justify-hyphens.html.
Rasterized at 72 dpi, every page of both trees is pixel-identical; the
ToUnicode map gains the hyphen glyph's `<002D>` entry. In the two
featureless documents an inserted hyphen had no mapping, so text
extraction dropped it (`Silben` / `tren` / `nungsver`); it now reads
`Silben-` and so on, as the ActualText path already read it. In the other
two, the hyphens drawn under ActualText `-` are drawn plain (9 spans to 8,
17 to 14), and the extracted text is the same. Local: `bb unit` (1,965
laws a language), `bb limits`, `bb api-diff`, `bb eagerwin`, `bb docs
--lint`, `bb driverdocs cascade` and `computed`: exit 0, no `FAIL`.

### 75.7 Left

- An absolutely positioned flex or grid container beside two block insets
  with a keyword clamp: `auto` is 10.6.4's stretch there, and the clamp
  stays nought or `none` (`top: 0; bottom: 0; max-height: min-content` is
  the stretch).
- A minimum keyword beside a percentage height and a length maximum on a
  flex or grid container is not flagged (the item case is, D2077).
- The hunt's 26 rounds-limit renders stay the known class.
