# Stress profile: where the financial report's CPU and memory go (D1613, 2026-12)

D1607 (docs/research/stress-financial-2026-12.md) measured the owner's
~20,000-page financial report and found three super-linear table terms,
now being removed as ST1-ST3 by other workers. The owner asked for a profiler
attached to the stress tests, to find what ELSE matters. This note adds the
tool (`bench/stress/profile.py`), profiles the bounded-table split variant at
500 and 1,000 pages and the single table at 62 and ~200 pages on Rust and Go,
and ranks the remaining opportunities by what they would save on a
20,000-page render. It changes no engine code.

## 0. Result

- **After ST1-ST3, about 39 ms of Rust CPU a page is left** (1,000-page split
  run, 1 thread), so ~13 min at 20,000 pages, the same floor D1607 projected.
  **Per-document fixed costs are negligible**: a 32-page render costs
  1.31 s, 41 ms a page, and a line through 30, 500 and 1,000 pages meets
  zero pages at -0.3 s. All of the cost is per page.
- **What is left, by stage** (Rust, ms a page at 1,000 pages, ST terms
  removed): text shaping and line breaking 13.5; computed-style fills 6.2;
  block layout 5.7; PDF emission and deflate 2.9; table layout (not ST) 2.7;
  paint 2.6; parse 2.3; projection rounds 1.8; box tree 1.2.
- **Seven new opportunities, ST8-ST14** (§5). The three largest for Rust are
  all in the text and style path:
  - **ST8**: every table cell is broken twice, plain paragraphs once
    (436,107 breaks for 220,324 cells; 1,200 for 600 cells even in a 20-row
    table and with `table-layout: fixed`). Saves ~85-130 s at 20k pages.
  - **ST9**: numbers miss the word cache, so each cell is shaped in full,
    GSUB and GPOS. That is 9% of Rust CPU. ~70 s.
  - **ST11**: O(nodes) scans of the computed-text table for sparse
    properties (`position`, `string-set`, bookmarks), run once a round. They
    cost more per page as the document grows: `lo-running` went from 0.01 to
    0.49 ms a page between 500 and 1,000 pages, and the box-tree stage rose
    69%. ≥56 s, and growing.
- **The Go-Rust gap is Go's memory management, not its code.** Go took
  39.1 s of CPU at 500 pages, Rust 24.4 s (1.6x). 42% of Go's samples are
  runtime leaves:
  - `memclr` 20.6%, zeroing slices grown by `CellsPush`/`Append`/`Reserve`
    in per-call scratch arrays;
  - `memmove` 6.8%;
  - `madvise` and syscalls 6.2%;
  - the background GC 6.5%;
  - handing off a locked OS thread 1.3%.
  
  Go allocates 20.2 GB to render 500 pages (40 MB a page) against a 5.4 MB a
  page live set. Its sys time is 14% of its CPU (1.39 million page reclaims,
  against Rust's 0.45 million). Without the runtime, Go's kin code is about
  the same speed as Rust's (§4).
- **Memory: Rust 6.0-6.1 MB of peak footprint a page; the Go live set at
  peak is 5.4 MB a page.** Of that:

  | owner | share | what it holds |
  | --- | ---: | --- |
  | `su-fill` | 41.5% | computed-text table |
  | `sv-add` | 16.5% | cascaded value rows |
  | `ul-fill` | 13.0% | used lengths |
  | `te-build-objects` | 7.2% | collapsed-border edge records |
  | `fg-copy` | 4.6% | whole-model copies |

  ST4 (a)+(b) already targets the first and third (54.5%). ST14 adds the
  next three (28%). Together they take the 20,000-page live set from about
  108 GB to about 19 GB.

  **Update (D1616, D1617; §6a):** the computed-text and used-length tables
  are one block a style, and the cascade's origin and rank rows are written
  only where a `revert` can read them. Rust: 2.91 MB a page (58 GB at
  20,000 pages); Go peak in-use 2.6 MB a page. The text cache's model
  snapshot, the edge records and flowpage's model copies lead what is left.

  **Update (D1624, D1625; §9):** the cascade's arena is packed, the text
  cache's snapshot is a 128-bit hash a box and flowpage's raw model keeps
  each distinct row once: Rust 2.6 -> 2.0-2.1 MB a page (41 GB at 20,000
  pages, 103 GB at 50,000), Go peak in-use 2.1-2.2 MB a page. The text
  cache's records and the edge records lead what is left.
- **The single table is all ST1 and ST2.** At 62 pages (2,000 rows):
  - Rust: ST1 77.3%, ST2 19.3%, everything else 3.4%;
  - Go: ST1 82.5%, ST2 10.1%, the rest 7.4%.

  At ~200 pages (6,560 rows), the first 300 s of Go CPU are 95.6% ST2
  (`tl-cell-borders`), as are 98.5% of the first 112 CPU-s of Rust (§3).

## 1. The tool: `bench/stress/profile.py`

    python3 bench/stress/profile.py build --work DIR            # Rust CLI with line tables + dSYM; Go harness
    python3 bench/stress/financial.py --pages 500 --variant split --table-rows 60 -o DIR/split500.html
    python3 bench/stress/profile.py run --work DIR --host rust --input DIR/split500.html --label r500 --measure --keep-raw
    python3 bench/stress/profile.py run --work DIR --host go   --input DIR/split500.html --label g500
    python3 bench/stress/profile.py report DIR/r500.folded            # re-report (also .tp.xml, .traces, --sample)
    python3 bench/stress/profile.py callers DIR/r500.folded tp-paragraph --depth 4

**`build`** stages the CLI crate exactly as `tools/package.py`'s
`rust_tree`/`cli_tree` do. It builds it with `kin/scripts/driver
rustflags` (`-C opt-level=3 -C codegen-units=1`, the release flags) plus
`CARGO_PROFILE_RELEASE_DEBUG=line-tables-only`, then runs `dsymutil`. It
also builds a Go module from `gen/go` + `host/go`, as `kin/scripts/bench-doc`
does, with a `main` that:

- runs Expand, Resolve, Project and Emit, and prints each phase's CPU
  (getrusage) and the projection's counters (elements, boxes, pages, rounds,
  text cache broken and replayed);
- writes a CPU pprof;
- writes the heap at its peak, seen by a 50 ms `runtime/metrics` poller,
  and the allocs profile at the end.

**`run`**:

- On Rust it uses Instruments' Time Profiler (`xctrace record --launch`,
  1 kHz) by default; `--profiler sample` uses macOS `sample` at 1 ms instead.
  `--measure` first runs the same render unprofiled through D1607's
  `measure.sh`, for CPU, footprint and instructions.
- On Go it uses pprof at 500 Hz, under `/usr/bin/time -l`.
- `--window --max-seconds N` profiles only the first N seconds of a render
  too long to finish (the cubic single table), then stops it. On Rust it uses
  `sample`, because `xctrace --time-limit` on a launched target failed to stop
  and exported an empty table.

The limits are raised (`nodes=100000000`, `stage-ms=2000000000`), as in D1607.

**Folding and symbols.** Every stack is folded (`<label>.folded`, root first).
Each gen symbol is mapped back to the kin `defn` it came from: normalised
names, matched within the module, so `nome::nome::tablelayout::tl_part_ws`
and `nome/tablelayout.tlPartWs` both become `tl-part-ws` in
`kin/tablelayout.kin`. That is 15,757 `defn`s over 597 modules.

Instruments names each physical frame by its innermost inlined function
only: a `tl-part-ws` frame running inlined `tl-cell-borders` code shows as
`tl_cell_borders`, and `tl-part-ws` disappears. So every frame in the nome
binary is re-symbolised from its address with `atos -i` (return address - 1
for callers), which gives the whole inline chain. `sample` merges a
function's addresses, so it sees non-inlined functions only. Its
`tl-part-ws` inclusive (20.9%) agrees with the expanded Instruments profile
(ST2 19.8%) on the same 500-page input.

**Roll-ups.**

- **By API phase**: from the stack root (`Engine::expand`,
  `Document::resolve`, `Engine::project`, `Engine::emit`).
- **By pipeline stage**: from the NEAREST frame whose kin module names a
  stage (parse, cascade/style, box tree, text, table layout, block layout,
  projection rounds, paint, PDF emission, font subsetting, SVG, images...).
  Some frames are transparent and leave the time with their caller's stage:
  the port's cell arrays, `modelmeta`'s model reads (`mm-base-at`), the std
  library, the allocator, shared byte readers, and the computed-value
  READERS of `usedtext`/`usedlen` (`ut-word`, `ul-sort`), which every stage
  calls. Only their fills count as the style stage. A module with no stage
  prints as `other: <module>`.
- **By function**:
  - self and inclusive;
  - self with port, std, libc and runtime leaves folded into the nearest kin
    caller. That answers "whose own code to make cheaper", since 26-33% of
    Rust's raw self time is `port::cells_at`, the arena loads.
  - the same table with the in-progress terms' stacks left out.

  The in-progress terms are ST1 `bl-table*`, ST2 `tl-cell-borders`/`tl-part-ws`
  and ST3 `rd-table-repeat-windows`. `tl-prepare`/`tl-raw-parts` self counts
  as ST2, since that is where an Instruments profile leaves `tl-part-ws`'s
  inlined body. Go's peak heap and allocation profiles get the same roll-ups
  in MB.

**Caveats.** Linker identical-code folding can give two identical gen
functions one symbol: cmap's `u32` reads appear as `fontsubset`'s `sb-u32`.
Such byte readers are transparent for the stage roll-up. The machine was
loaded (load 15-28) and swap was nearly full (17 of 18 GB used), so shares
are firmer than seconds. Profiling cost about 5% in CPU on Rust (unprofiled
24.4 s against 26.1 s sampled at 500 pages).

## 2. Runs

M1 Pro, macOS 14.6.1, rustc 1.92.0, Go 1.21.3, main 9accf86d, 1 thread.

| run | host | CPU s (unprofiled) | footprint MB | instr G | MB / page | ms CPU / page |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| split, 32 pages | Rust | 1.31 (profile) | - | - | - | 41 |
| split, 500 pages | Rust | 24.42 | 3,072 | 314.1 | 6.1 | 48.8 |
| split, 999 pages | Rust | 60.64 | 5,969 | 691.7 | 6.0 | 60.7 |
| split, 500 pages | Go | 39.07 (33.48 user + 5.59 sys) | 6,493 | 503.9 | 13.0 | 78.1 |
| single, 2,000 rows (62 pages) | Rust | 96.24 | 542 | 922.5 | 8.7 | 1,552 |
| single, 2,000 rows (62 pages) | Go | 231.08 | 1,304 | 1,960.0 | 21.0 | 3,727 |
| single, 6,560 rows (~200 pages), first 300 s | Go | 196.6 (window) | 1,772 | 3,139.5 | - | - |
| single, 6,560 rows, first 150 s wall | Rust (`sample`) | 112.2 (window) | 987 | 1,725.0 | - | - |

Go at 500 pages: 238,655 elements, 947,314 boxes, 2 rounds (the floor),
20.2 GB allocated in 48.2 million mallocs, 24 GCs. Go split at 1,000 pages
was not run: its 13 GB footprint exceeds the ~8 GB a run may use on this
machine.

## 3. CPU by stage

Rust split, share of CPU (Instruments, inline-expanded):

| stage | 500 pages | 1,000 pages | ms/page at 500 | ms/page at 1,000 | of which ST1-3 |
| --- | ---: | ---: | ---: | ---: | --- |
| table layout | 26.8% | 24.0% | 2.5 + ST | 2.7 + ST | ST2 9.7 ms/page |
| text: shaping, line breaking | 25.9% | 23.9% | 13.5 | 13.5 | - |
| block / flex / float layout | 12.4% | 12.5% | 5.0 | 5.7 | ST1 2.7 ms/page |
| projection rounds / pagination | 7.5% | 12.0% | 1.6 | 1.8 | ST3 2.4 -> 5.1 ms/page |
| cascade / computed-style fills | 11.3% | 11.2% | 5.8 | 6.2 | - |
| PDF emission / deflate | 5.2% | 5.2% | 2.7 | 2.9 | - |
| paint / display list | 4.8% | 4.5% | 2.5 | 2.6 | - |
| parse (HTML/CSS/DOM) | 4.4% | 4.0% | 2.3 | 2.3 | - |
| box tree / generated content | 1.5% | 2.3% | 0.7 | 1.2 | - |
| **total** | 26.1 s | 56.5 s | 52.1 | 56.6 | ST 15.4 -> 17.5 ms/page |

By API phase (Rust, 1,000 pages): project 83.2%, emit 12.6%, expand 3.4%,
resolve 0.8%. Go phases at 500 pages (CPU s): expand 2.24, resolve 0.16,
project 30.15, emit 6.34.

**Go split, 500 pages**:

| stage | share |
| --- | ---: |
| text | 26.3% |
| table layout (ST 6.8 points) | 18.9% |
| block layout (ST 4.9 points) | 14.8% |
| cascade fills | 8.8% |
| paint | 6.9% |
| Go GC with no kin caller | 6.5% |
| projection | 6.5% |
| PDF | 5.1% |
| parse | 3.9% |
| box tree | 2.1% |

ST2 is 7.1% in Go, against 19.8% in Rust. Its inner loop is the same in
both: the Rust disassembly is a bounds-checked 7-cell stride, like Go's. The
reason is not known; ST2 removes the loop either way.

**Single table.**

- **62 pages, Rust**: ST1 77.3%, ST2 19.3%, the rest 3.4%.

  | function | share | note |
  | --- | ---: | --- |
  | `mm-head-at` (folded self) | 24.5% | |
  | `tl-cell-borders` | 19.2% | |
  | `td-at` | 18.0% | |
  | `td-base` | 14.5% | |
  | `bl-table` | 6.9% | |
  | `mm-base-at` | 6.4% | |
  | `bl-table-band-reach` | 6.3% | |

  Half of the cubic term is the model-read indirection (`mm-head-at`, ST10).
- **62 pages, Go**: ST1 82.5%, ST2 10.1%. The rest (7.4%) is mostly
  `mm-head-at`, and the runtime's thread handoff (`stoplockedm` ->
  `handoffp` -> `startm` -> `pthread_cond_signal`, 2.7% of all).
- **~200 pages, Go, first 300 s**: `tl-cell-borders` 95.4% self, `mm-head-at`
  1.2%. The table is 85,000 cells and ~170,000 edges, and table prepare
  has not finished.
- **~200 pages, Rust, first 150 s of wall time** (`sample`, 112 CPU-s):
  `tl-part-ws` 98.4% self, ST2 98.5%, everything else 1.5%. The owner's
  shape at this size does not reach layout inside either window.

**Superlinear terms outside ST1-ST3.** Per-page cost from 500 to 1,000 pages,
Rust:

| function | 500 pages, ms/page | 1,000 pages, ms/page | what it does |
| --- | ---: | ---: | --- |
| `lo-running` | 0.01 | 0.49 | `mg-running-table`, once a run, over every node |
| `gn-string-set-names` | 0.08 | 0.52 | every node's `string-set` |
| `ut-row-word` | 1.64 | 2.21 | |
| `sv-at` | 0.79 | 1.17 | |
| `ul-sort` | 0.86 | 1.21 | |
| `ut-from` | 0.25 | 0.63 | `ef-bookmarks`' `ut-integer` |

Each is a linear pass over every node's computed text, or a per-paragraph
read of the dense tables. None does more work per node at 1,000 pages. They
cost more per page because a 6 GB process on a machine with full swap
touches colder memory: cache and TLB misses, and decompressed pages. The
total outside ST went from 49.7 to 51.5 ms a page (+3.6%). These terms would
keep growing at 20,000 pages unless memory shrinks (ST4, ST14) or the passes
stop visiting every node (ST11).

## 4. Top functions (Rust split, 1,000 pages)

Kin functions by self time, with port, std and libc leaves folded into their
kin caller. Shares of all CPU; "rest" is the share with ST1-ST3 stacks left
out (69% of the CPU).

| # | function | module | all | rest | note |
| ---: | --- | --- | ---: | ---: | --- |
| 1 | `tl-cell-borders` | tablelayout | 16.8 | - | ST2, in progress |
| 2 | `rd-table-repeat-windows` (+ `rd-fp-at` 4.4) | round | 8.9 | - | ST3, in progress |
| 3 | `ut-row-word` | usedtext | 3.9 | 5.7 | computed keyword reads; 1.4 points from `lo-positioned-rows` each run (ST11) |
| 4 | `mm-head-at` (+ `mm-base-at` 0.7) | modelmeta | 3.7 | 3.4 | every model read's plan-head check (ST10) |
| 5 | `fb-u16` (+ `sb-u32` 0.5) | fontbytes | 2.5 | 3.7 | font table-directory scans under `table-offset` (ST12) |
| 6 | `ul-sort` | usedlen | 2.1 | 3.1 | used-length reads: line height per paragraph, border widths |
| 7 | `sv-at` | computed | 2.1 | 3.0 | specified values: `pick`, `gn-bookmark-names` (ST11) |
| 8 | `dz-find` + `dz-same` | deflate | 2.2 | 3.1 | LZ77 matching; already parallel (PP1) |
| 9 | `td-base` | tabledata | 1.3 | 0.9 | mostly under ST1 |
| 10 | `ut-from` | usedtext | 1.1 | 1.6 | `ef-bookmarks` reads every node (ST11) |
| 11 | `tf-text-cell` | textfaces | 1.0 | 1.5 | |
| 12 | `gn-string-set-names` | generated | 0.9 | 1.3 | ST11 |
| 13 | `sy-fold` | styleshare | 0.9 | 1.3 | style-sharing hash |
| 14 | `lo-running` | layoutfill | 0.9 | 1.3 | ST11 |
| 15 | `ut-at-sparse` | usedtext | 0.9 | 1.3 | |
| 16 | `sy-copy` | styleshare | 0.9 | 1.2 | copies a class's row into every node (ST4 a) |
| 17 | `ut-at` | usedtext | 0.8 | 1.2 | |
| 18 | `node-at` | dom | 0.8 | 1.1 | |
| 19 | `bm-at` | blocklayout | 0.8 | - | |
| 20 | `tp-para-runs` | textpass | 0.8 | 1.1 | |
| 21 | `utf8-size` | dom | 0.7 | 1.0 | |
| 22 | `bx-at` | boxtree | 0.7 | 0.8 | |
| 23 | `fg-copy` | flowpage | 0.6 | 0.9 | whole-model copies (ST14) |
| 24 | `tc-copy` | textpass | 0.6 | 0.9 | text-cache record copies |
| 25 | `pf-colour-state` | paintfill | 0.6 | 0.8 | |
| 26 | `lu-clamp` | lu | 0.5 | - | |

Inclusive, outside the ST terms:

| function | share | breakdown |
| --- | ---: | --- |
| `tp-paragraph` | 20.3% | `cs-shape` 9.0%, `tp-para-lines` 3.9%, `tp-para-text` 2.0%, `cb-index-ws` 1.0%, `tp-para-intrinsic` 0.8%, `ul-used-line-height` 0.6% |
| `cs-direct` -> `wc-shape-append-x` -> `sh-shape-native` | 6.5% | full shaping of word-cache misses |
| `cs-configs` | 1.6% | font-feature configuration, once a paragraph |
| `ef-emit-job` | 6.1% | deflate's `zlib_each` 3.7% |
| `su-fill` | 5.1% | |
| `sy-fill` | 3.7% | |

**Go top (500 pages, folded self, share of all):**

| function | share | note |
| --- | ---: | --- |
| `mm-head-at` | 7.1% | |
| `tl-cell-borders` | 5.7% | ST2 |
| `ul-sort` | 5.3% | 3.9 points `ul-used-line-height` per paragraph |
| `ut-row-word` | 4.3% | |
| `runtime.madvise` | 3.6% | |
| `bl-table` | 3.4% | ST1 |
| `tl-set` | 2.7% | |
| `lb-prepare` | 2.7% | almost all slice growth |
| `ep-flush-window` | 1.8% | |
| `pa-line-slices` | 1.6% | |

Raw leaves: `runtime.memclrNoHeapPointers` 20.6%, `runtime.memmove` 6.8%.
The `memclr` callers are `runtime.growslice` under `CellsPush`/`CellsAppend`
in:

- `bl-table` (3.0%, ST1);
- `lb-prepare` (2.2%, through `CellsReserve`);
- `zlib_each` (1.4%);
- `parse-color` (1.2%);
- `sh-default-features` (0.9%);
- `pa-unicode-faced`, `tp-uni-cut-order`, `pa-place-atomics-v`,
  `ft-keyword` and `pa-line-slices` (0.6-0.8% each).

These are all scratch arrays made afresh on every call.

**Where the Rust-Go gap comes from.** At 500 pages Go has 14.7 s more CPU
than Rust (39.1 against 24.4):

| cost | Go | Rust |
| --- | --- | --- |
| runtime leaves (allocation, zeroing, copying, GC, syscalls) | 41.6% of 31.9 s sampled = 13.3 s | 13-15% std/libc leaves (memmove, malloc) |
| sys time | 5.6 s (14%) | 1.95 s |
| page reclaims | 1.39 million | 0.45 million |
| background GC | 6.5% | - |
| allocated | 20.2 GB for a 2.7 GB live set | - |

Go's kin code without the runtime is about 18.6 s sampled, against Rust's
~22 s. Its compiled code is therefore not slower; the gap is allocation
churn. Two Go-only extras:

- **The engine runs on a locked OS thread** (`port.ExecutionContext.Enter`,
  `runtime.LockOSThread`), so each preemption hands the P to another M and
  back: 1.3% at 500 pages, 2.7% in the 62-page single table.
- `mm-head-at` and `ul-sort` cost Go three to four times Rust per page. They
  are tiny dense-table reads, so this looks like Go's bounds checks plus less
  inlining across packages. It is a constant factor.

## 5. Memory

**Go peak live heap**: 2,714 MB at 500 pages (5.4 MB a page), at the last
peak snapshot. Folded into its kin owner:

| owner | share | what it holds |
| --- | ---: | --- |
| `su-fill` (+ `su-footer-key` 0.4) | 41.5% | the computed-text table: 125 slots x 4 cells a node, dense |
| `sv-add` | 16.5% | the cascaded value rows a node (`cw-cascade` -> `cw-row` -> `cw-winners`) |
| `ul-fill` | 13.0% | the dense used-length table (`uf-viewport-settle`) |
| `te-build-objects` | 7.2% | the collapsed-border edge records, 7 cells an edge, kept in the model |
| `fg-copy` | 4.6% | whole-model copies in flowpage's raw and restore paths |
| `cw-sheet-match` | 2.6% | |
| `sv-index` | 2.2% | |
| `sy-index` | 1.8% | |
| `gn-base` | 1.4% | |
| the Go host's 32 MB heap floor | 1.2% | fixed |
| `af-push` | 1.1% | |
| everything else | 8.0% | |

By phase: project 75%, expand 23.7%.

**Go allocation over the whole run**: 20.1 GB at 500 pages.

| owner | share |
| --- | ---: |
| `sv-add` | 11.1% |
| `tc-copy` | 5.7% |
| `su-fill` | 5.6% (11.8% inclusive) |
| `fg-copy` | 5.0% |
| `pf-box-rows` | 4.7% |
| `sy-fill` | 4.5% |
| `bm-push-bounded` | 3.6% |
| `te-build-objects` | 2.4% |
| the long tail of per-call scratch | the rest |

By phase: project 55%, emit 27.5%, expand 16.5%.

**Rust peak footprint**: 6.0-6.1 MB a page (3,072 MB at 500 pages, 5,969 MB
at 999). Rust's `Cells` is a `Vec<i32>` where Go's is a `[]int32`, the same
records, so Go's attribution carries over. Rust's footprint is close to the
live set; Go's is 2.4x its live set, from the GC's headroom.

**At 20,000 pages** (5.4 MB a page live, ~108 GB):

- ST4 (a)+(b), one row per style-sharing class for the computed-text and
  used-length tables, removes ~54% (~58 GB).
- ST14 below (cascaded rows per class, edge records per table window, no
  whole-model copies) removes another ~28% (~30 GB).
- That leaves about 0.9-1 MB a page, ~19 GB, the "under 1 MB" ST4 aims at.

## 6. Ranked opportunities beyond ST1-ST7

Savings are Rust CPU-seconds on a 20,000-page split-table render: the
1,000-page per-page cost times 20,000, single thread. They are relative to
the post-ST1-ST3 floor of ~39 ms a page (~780 s). Go's savings are about
2x larger where noted. "Constant" means a per-page constant factor;
"growing" means the per-page cost rises with document size. None is needed
before ST1-ST3 land, and each must be byte-identical (perf-checkpoint
method: corpus, smalldocs and a bench book against a pre-change driver).

| ST | opportunity | kind | Rust saved at 20k | Go | memory | size | risk to byte-identity |
| --- | --- | --- | ---: | --- | --- | --- | --- |
| ST8 | table cells are broken twice | constant, per page | 85-130 s (4.2-6.5 ms/page) | ~6 ms/page | - | S-M | low: the cache already replays clean paragraphs |
| ST9 | per-glyph shaping for context-free numeric words | constant | ~70 s (3.5 of 5.1 ms/page) | ~2.5 ms/page | - | M | medium: must prove no lookup applies |
| ST11 | index the sparse computed properties | growing | ≥ 56 s (2.5-2.8 ms/page at 1,000 pages, rising) | similar | - | S-M | none: same nodes, same order |
| ST10 | model reads without the head indirection | constant | ~50 s (2.5 ms/page) + half of any remaining table scan | ~100 s | - | M | none in value; touches every model read |
| ST12 | cache the font table directory | constant | ~35 s (1.7 ms/page) | similar | - | S | none |
| ST13 | Go: reuse scratch arrays, drop the locked thread | constant, Go | small | 160-260 s (8-13 of ~26 ms/page runtime) | Go churn 40 -> ~20 MB/page | M | none |
| ST14 | memory beyond ST4 (a)+(b) | constant | (CPU: cold reads, ST11) | - | ~1.5 MB/page, ~30 GB at 20k | M | low |

**ST8: table cells are broken twice.** The text cache counts, from the Go
harness's `Projection.TextCache`:

| input | paragraphs | broken | replayed |
| --- | ---: | ---: | ---: |
| 300 paragraphs | 300 | 300 | 0 |
| a 2-column table, 300 rows | 600 cells | 1,200 | 0 |
| the same table, `table-layout: fixed` | 600 cells | 1,200 | 0 |
| the same table, a cell `width` | 600 cells | 1,200 | 0 |
| a 20-row, one-page table | 40 cells | 80 | 0 |
| the 500-page split | 220,324 cells | 436,107 | 7 |

Both breaks run under `pj-run` -> `tp-text-pass-inc` ->
`tp-text-pass-inc-changes`, in a 2-round projection. A plain paragraph is
broken in round 1 and not visited in round 2. Each cell is broken again,
most likely because the per-run table passes (`tl-prepare`, `tl-raw-parts`,
the cells' inline sizes) taint every cell (`tc-taint`, the `tdirty` row).
Confirm the cause first.

- **Mechanism**: keep a cell's text-cache record valid across rounds when
  its text, style and inline size are unchanged, so round 2 replays it
  (`tc-replay`), as it already does for other boxes.
- **Location**: kin/textpass.kin (the `tdirty` taint and
  `tp-text-pass-inc-changes`), kin/projloop.kin (what `pj-run` re-prepares
  each run).
- **Savings**: half the text stage that is not shaping, plus the
  re-shaping that round 2's word-cache hits do not avoid. That is 4.2 to
  6.5 ms a page, 85-130 s at 20k. Go saves about the same.
- **Size and risk**: S-M. The engine's text-cache rows count operations, and
  they would change by design.
- **Done (D1643, §13)**, by another mechanism: the cause was not the
  rounds. Both breaks are in the projection's prelude, before and after the
  table pass, and the width moves between them.

**ST9: per-glyph shaping for context-free numeric words.** Every cell holds
a different number, so the word cache misses. `cs-direct` ->
`wc-shape-append-x` -> `sh-shape-native` runs full GSUB/GPOS shaping per
cell: 6.5% of Rust CPU, and `cs-shape` 9% inclusive.

- **Mechanism**: for each face and feature set, derive the glyphs that no
  enabled contextual, ligature or pair lookup covers. `tnum` is a single
  substitution and stays per glyph. When every character of a word maps to
  such glyphs, shape it from a per-(face, features, code point) cache of
  glyph and advance, without running the shaper.
- **Location**: kin/wordcache.kin, kin/shape.kin, kin/cssshape.kin.
- **Savings**: most of the 5.1 ms a page, ~70 s.
- **Size and risk**: M. Medium risk: a kern pair on digits must disqualify
  the fast path. Prove it on `fuzz-replay` and the font gates. It
  complements ST6, which reuses a cached word and so misses here.

**ST11: index the sparse computed properties.** Several passes read EVERY
node's computed text for a property almost no node sets:

| pass | share at 1,000 pages | when it runs |
| --- | ---: | --- |
| `lo-positioned-rows` (`position`) | 1.4% | each run |
| `mg-running-table`/`lo-running` (`running()`) | 0.9% | each margin pass |
| `gn-string-set-names` | 0.9% | |
| `gn-bookmark-names` | 0.5% | |
| `ef-bookmarks`' `ut-integer` | 0.8% | |

Their per-page cost rose 2-50x from 500 to 1,000 pages (§3).

- **Mechanism**: during `su-fill` (or per style-sharing class), keep the
  list of nodes whose `position`, `string-set`, `bookmark-*` or running
  value is not the initial one. These passes then walk k nodes, not n.
- **Location**: kin/substitute.kin, kin/layoutfill.kin, kin/margin.kin,
  kin/generated.kin, kin/emitfile.kin.
- **Savings**: ≥56 s at 20k at today's per-page cost; more as memory grows.
- **Size and risk**: S-M. Byte-identical: the same nodes in the same order.
- **Done (D1618, §8)** for the projection's passes; the search for the
  other whole-document walks a page found four real quadratics.

**ST10: model reads without the head indirection.** Every `td-at`,
`td-base`, `bm-at` and `mm-row-count` goes through `mm-base-at` ->
`mm-head-at`. That is two dependent loads and five comparisons to find out
whether the address has a length-plan head.

| run | share |
| --- | ---: |
| Rust split | 4.4% |
| Rust single table | 30.9% |
| Go split | 7-8.6% |

- **Mechanism**: store the base value inline. Mark the addresses that have
  plans in a side bitmap or a sorted index, so the common read is one load.
- **Location**: kin/modelmeta.kin and its writers.
- **Savings**: ~2.5 ms a page on Rust (~50 s at 20k) and ~5 ms a page on
  Go. After ST1, it also halves what remains of any table scan.
- **Size and risk**: M. The values do not change, but every model read and
  write is touched (mutation-test it).

**ST12: cache the font table directory.** `table-offset`
(kin/cmap.kin) scans the font's table directory on every `glyph-for`,
`advance`, `hhea-off` and `sh-table` call. `fb-u16` + `sb-u32` +
`table-offset` are ~3% of Rust CPU (1.7 ms a page, ~35 s at 20k).

- **Mechanism**: resolve the dozen tags once per face, in the face record.
- **Size and risk**: S. Byte-identical.
- **Done (D1619, §8).**

**ST13 (Go host): reuse scratch arrays, drop the locked thread.**

- **Mechanism**:
  - (a) Use `let-scratch` (already in kin, as in textpass) for the
    hottest per-call scratch `Cells` in `lb-prepare`, `parse-color`,
    `sh-default-features`, `ft-keyword`, `pa-line-slices`,
    `pa-place-atomics-v`, `pa-unicode-faced` and `tp-uni-cut-order`, and
    `te-edge-run`. Their `growslice` + `memclr` is most of Go's 20.6% `memclr`.
  - (b) Do not hold `runtime.LockOSThread` for the whole engine call
    (host/go/port/port.go `ExecutionContext.Enter`). Carry the frame
    through the call, or lock only around the frame lookup.
- **Savings**: Go only, constant: an estimated 8-13 ms of Go's ~26 ms a page
  of runtime time, 160-260 s at 20k pages. Rust gains a little from fewer
  mallocs.
- **Size and risk**: M. Byte-identical. (b) needs the host thread-state gate
  set (`limits`, `settings`, `cli`, `embedders`, `capi`).

**ST14: memory beyond ST4 (a)+(b).**

- **Mechanism**:
  - (a) Share `sv-add`'s cascaded value rows per style-sharing class, as ST4
    (a) does for computed text: 16.5% of the live heap.
  - (b) Free or window `te-build-objects`' edge records once the table's
    paint inputs are built: 7.2%.
  - (c) Replace `fg-copy`'s whole-model copies (flowpage raw and restore)
    with a copy of the touched range: 4.6%.
- **Savings**: ~1.5 MB a page, ~30 GB at 20,000 pages. Smaller tables also
  make every O(nodes) read warmer, which is ST11's growth term.
- **Size and risk**: M. Low risk; (b) and (c) change lifetimes, not values.

**Not ranked**:

- **Deflate** (2.9 ms a page) is already parallel under PP1. It shrinks in
  wall time with `--threads`.
- **Parse** (2.3 ms a page) is linear and fixed per page.
- **ST3** is quadratic (2.4 -> 5.1 ms a page from 500 to 1,000 pages) and
  in progress.

**Projected floor.** After ST1-ST3, about 39 ms a page, 13 min at 20,000
pages. Adding ST8-ST12 removes 14-17 ms a page on Rust: about 22-25 ms a
page, 7.5-8.5 min of single-thread CPU at 20,000 pages, if ST11 and ST14
hold the growing terms flat. The per-page parallel stages (deflate, paint
inputs, text by paragraph) then become a larger share for the threaded
executor (ST7).

## 6a. After ST4 (D1616, D1617)

ST4 (a) and (b) landed, plus the largest part of ST14 (a) by another route.
All three are byte-identical (the four-host inventory, the split variant
at 250 and 500 pages and book 24 compared byte for byte).

- **(a) D1616, the computed-text table, one block a style.** A table
  `su-fill` makes is INDEXED (`nome.usedtext`): a header, then per node its
  block and its parent, then the blocks (125 slots x 4 cells and a flags
  cell), then the sparse rows as before. A node `sy-copy` shares takes its
  representative's block. The one per-node cell, the WRITER, is held as a
  distance up the index's parents (`-2 - d`) and `ut-writer-cell` answers
  the node the dense rows held, so every reader of a row is unchanged but
  the seven that read the writer cell raw. A block whose row holds a
  registered-length suffix (`ul-settle` rewrites it in place for its node) or
  a writer that is no ancestor is never shared. A dense table (hand-built,
  margin boxes, the footnote area's `ut-legacy` copy) is read as before.
- **(b) D1617, the used lengths, one block a style.** `lens` is indexed the
  same way (no writer: a record holds nothing of its node's own); a sharing
  node takes its representative's block. `ul-own` gives a margin clone a
  block of its own before its records are overwritten.
- **ST14 (a), by dropping what is never read (D1616).** `cw-winners` wrote,
  for every property, the overall winner and each origin's and each rank's
  winner. `cv-specified` reads past the overall winner only when that winner
  is `revert` or `revert-layer`, and then only that element and property's
  rows. The origin and rank rows are now written only for such a group:
  two thirds of the style arena (`sv-add` 184 MB to 60 MB of the Go peak at
  250 pages). Coarser style-sharing classes follow (two elements whose only
  difference was an unread origin row now share), which changes no value.

| run | Rust peak footprint | Rust MB/page | Go peak in-use (pprof) | Go MB/page |
| --- | ---: | ---: | ---: | ---: |
| split 250, before (9accf86d/c50907a3) | 1,497 MB | 5.96 | 1,316 MB | 5.2 |
| split 250, (a) | 1,082 MB | 4.31 | 934 MB | 3.7 |
| split 250, (a) + (b) + lean rows | 730 MB | 2.91 | 742 MB | 3.0 |
| split 500, before (D1613) | 3,072 MB | 6.1 | 2,714 MB | 5.4 |
| split 500, (a) | 2,141 MB | 4.28 | - | - |
| split 500, (a) + (b) + lean rows | 1,457 MB | 2.91 | 1,306 MB | 2.6 |
| book 24, before / after | 190.5 / 89.4 MB | | | |
| small docs (invoice, letter) | 6.9-8.1 / 7.5-7.7 MB | | | |

Go's process footprint at 500 pages went from 6,493 MB to 3,314 MB.
**Retained** after projection (document and projection alive, heap
collected, the Go probe; the marginal cost between 8 and 32 pages): 5,375
to 1,310 bytes a node, 5.09 to 1.24 MB a page. CPU (Rust, interleaved,
user+sys, best of 3 or 2): book 24 0.89 to 0.81 s, split 250 10.61 to
9.53 s, 40 small docs 0.40 s either way; instructions at split 250 149.5 G
to 145.1 G. Fewer cells written and read colder: a small win, no loss.

**At 20,000 pages** the Rust footprint is now ~58 GB (2.91 MB/page, linear
from 250 to 500 pages), 50,000 pages ~146 GB: half of before, still not the
"under 1 MB a page" ST4 aims at. **What the Go peak holds now** (500 pages,
1,306 MB): the text cache 31% (`tc-copy` 21.5%, of which `tc-snap`'s whole
copy of the model, facts and `auto` for the next pass's change test is
most, and `tc-record`'s records), the collapsed-border edge records
(`te-build-objects`) 14.9%, flowpage's whole-model copies (`fg-copy`) 9.8%,
the style arena (`sv-add`) 9.0%, `cw-sheet-match` 5.3%, `tp-para-runs` 5.0%.
The next steps, in that order, are ST14's remaining items:

- **`tc-snap`**: keep, a box, only what `tc-snap-taint` compares -- or a
  record of the rows a pass wrote -- instead of a full copy of three arenas.
  A hash a row would be smaller but makes a missed taint possible; it needs
  an owner decision. ~0.6 MB a page of the Go peak.
- **`te-build-objects`**: the edge records, 7 cells an edge, kept in the model
  -- with D1611's edge index (ST2), not beside it. ~0.4 MB a page.
- **`fg-copy`**: `fg-raw` keeps a whole copy of the model for the run
  (`praw`); `fg-restore` reads only a box's style inputs from it. ~0.25 MB.

**The guard** (`bb limits`, `memory`): a table of 200 rows and one of 800,
projected on the Go host; the heap kept per node the larger one adds must be
under one dense computed-text row (`ut-slot-count` x `ut-stride` cells, 2,000
bytes). It reads 1,096 bytes today; the dense table coming back reads ~3,100.
The used-length table's return alone (+780 bytes) is caught by its own law
(stylesharetest: the sharing `lens` is one block shorter), as the computed
table's is (substitutetest: siblings of one style are one block).

## 7. Reproduce

    W=/tmp/prof; python3 bench/stress/profile.py build --work $W
    python3 bench/stress/financial.py --pages 1000 --variant split --table-rows 60 -o $W/split1000.html
    python3 bench/stress/financial.py --rows 2000 -o $W/single62.html
    python3 bench/stress/financial.py --pages 200 -o $W/single200.html
    python3 bench/stress/profile.py run --work $W --host rust --input $W/split1000.html --label r1000 --measure --keep-raw
    python3 bench/stress/profile.py run --work $W --host go --input $W/split500.html --label g500
    python3 bench/stress/profile.py run --work $W --host go --input $W/single200.html --label g200 --window --max-seconds 300
    python3 bench/stress/profile.py callers $W/r1000.folded lo-running --depth 4

Nothing new is installed. `xctrace`, `sample`, `atos` and `dsymutil` come
with Xcode and macOS, and `go tool pprof` with Go. A `.trace` and its XML
take ~20 MB at 1,000 pages. Delete `--work` afterwards: the Rust target
directory is ~2 GB.

## 8. After D1618 and D1619 (ST11, ST12)

Measured on main b8f85500 (D1610 in, D1611/D1612 not yet) against the same
tree with both changes, Rust CLI, 1 thread, M1 Pro, load 13-39, swap full.

**What the profile showed, at two sizes of one input.** The split variant
has one `h2` and no running element, so its sparse passes are linear in
work: their per-page cost at 1,000 pages was cold memory (§3). To find the
passes that do whole-document work ON EVERY PAGE, the same search ran on a
generated book with a running head and a chapter string on every page
(500 and 2,000 pages, `incl` ms/page growing 1.6x or more). Five walks
grew; four are fixed here:

| walk | what it read on every page | now |
| --- | --- | --- |
| `mg-assigned` | every box, once per `string-set` or running element | one index per margin pass: first placed box at or after each element (suffix minimum) and each page's boxes; a pass of up to 4 assignments keeps the walk |
| `mg-element-of`, `mg-string-of`, `rn-of` | every assignment, for every margin box of every page | assignments grouped by name once a pass; a group whose pages never fall answers by two binary searches (`rn-of-sorted`) |
| `mg-find` | every margin box of every earlier page | binary search to the page's first row |
| `aj-first/next/last-in-flow` | every child of the body (flat documents) | stop at the answer; the last walks from the end |
| `rd-deepest` | every child of a spanning box | walks from the end (still O(children after the break)): ST19 |

Also quadratic and fixed: `pf-colour-state` sized every 2,048-box job's
memo to the whole text table. Left (ST19): `bl-layout-body`'s walk of the
children before a resumed box's resume point, for pending floats, and the
rest of `rd-deepest`'s walk -- 0.04-0.13 ms/page at 500-2,000 pages of a flat
document.

**The projection's sparse passes** (`lo-sparse`): one read of every node's
`position` and `string-set` a run, kept as each node's `position` word and
the running and `string-set` elements; `lo-positioned-rows` (twice a run,
every box) and the margin pass's two tables read it.
`gn-string-set-names`, `gn-bookmark-names` and `ef-bookmarks` are single
passes once a document in other phases (generated content, emission): an
index there would cost the pass it saves, so they wait for ST4's class rows.

**ST12.** `sh-shape-native` takes face `f`'s directory answers (the
Unicode `cmap` subtable, `hmtx`, `numberOfHMetrics`, `GSUB`, `GPOS`) from
its `pd` arena, found once a face (`sh-face-dir`), and normalisation, the
glyph lookup and the advances read them.

**Split variant, per page** (`sample`, inclusive ms/page at 251 / 501 / 999
pages):

| | main | D1618 + D1619 |
| --- | --- | --- |
| `lo-positioned-rows` (+ `lo-sparse`) | 0.26 / 0.08 / 0.56 | 0.06 / 0.04 / 0.05 |
| `sb-u32` (directory reads) | 1.08 / 0.82 / 0.86 | 0.23 / 0.19 / 0.18 |
| `sh-shape-native` | 3.74 / 3.02 / 2.89 | 3.41 / 2.14 / 1.95 |

Instructions (G, two interleaved rounds): 251 pages 141.1, 142.8 -> 135.8,
137.2; 500 pages 294.0, 298.6 -> 283.6, 287.3; 999 pages 638.2, 654.3 ->
619.8, 637.4 (-2.7 to -3.9%). The growth left from 251 to 999 pages is
ST3's (`rd-table-repeat-windows`, D1612). Every PDF pair `cmp`-identical.

**The generated book** (a page a chapter, flat body): 500 / 2,000 pages,
8.4 / 49.7 G instructions (5.9x for 4x) -> 6.8 / 32.6 G (4.8x; the rest is
ST19). The guard's input (six assignments a page, ten chapters a `div`):
400 / 1,600 pages 5.1 / 40.4 G, 0.34 / 2.67 s (7.9x) -> 3.6 / 17.6 G,
0.25 / 1.15 s (4.6x).

**Small documents and the book**: 60 `smalldoc.py` documents, CPU median
1.131 -> 1.093 s (0.97x); `benchbook.py 24`, 0.908 -> 0.897 s (0.99x); six
interleaved rounds, all byte-identical.

## 9. After D1624 and D1625 (ST14 (a), (c), (d))

Three per-box/per-row copies held through the projection are packed or
hashed; output is byte-identical (four-host inventory 1,833 inputs, 0
changed, runs 48717402160 and 48725362946; Rust split 250/500, book 24 and 40 small
documents `cmp`-equal).

- **(a) D1624, the cascade's arena.** A row keeps its element and the
  address of its seven other cells; an element's run of rows equal cell for
  cell to an earlier element's points into that one's block; rows pushed
  after packing (pseudo-elements) stay dense in a tail. The chain index
  stays: a first version without it scanned each element's run in
  `sv-first` and cost the split variant 4.5 G instructions (Go), mostly
  `cv-specified` and styleshare. `sv-add` + `sv-index` were 11.2% of the Go
  peak at 250 pages; `sv-pack` + `sv-index` are 6%.
- **(d) D1625, the text cache's snapshot** (owner decision: "Wide hash is
  fine"). Six cells a box instead of 85: a 128-bit hash of the model row
  (block-pending bit cleared) and facts row, the border-box cell and the
  `auto` cell exact, and one hash for the cells past the rows. The exact
  snapshot stays as textcachetest's reference.
- **(c) D1625, flowpage's raw model.** Before layout a long document's boxes
  have a handful of distinct rows (13 among 56,859 at 60 pages), so `praw`
  keeps one cell a box naming its row, the tail verbatim and each distinct
  row once.

**Measured** (Rust CLI peak footprint, 1 thread, interleaved; base main
42dbe626, which has D1611/D1612):

| run | before | after | MB/page before -> after |
| --- | ---: | ---: | ---: |
| split 250 | 637-670 MB | 529-533 MB | 2.60 -> 2.12 |
| split 500 | 1,243-1,273 MB | 975-1,069 MB | 2.52 -> 2.04 |
| book 24 | 85-88 MB | 76-85 MB | |

Go peak in-use (pprof, on the tree before D1611): split 250 678 MB ->
623 MB with (a) -> 528 MB (2.70 -> 2.10 MB/page); split 500 1,314 ->
1,119 MB (2.63 -> 2.24).

**At 20,000 pages** the Rust footprint is now ~41 GB (was ~50), at 50,000
~103 GB (was ~126): still about twice the "under 1 MB a page" ST4 aims at.

**CPU** (Rust, user+sys, interleaved, loaded machine): split 250 min
5.83 -> 5.92 s (medians 5.98 -> 6.05), split 500 12.46/12.75 -> 12.29/12.18 s,
book 24 min 0.69 -> 0.71 s (medians 0.76 either way), 40 small documents
0.40 s either way. Instructions +2.6% on the split variant, +1.9% on the
book, +0.9% on small documents: the hash (about 1 G of Go's 150 G at 250
pages) and the packed reads, against fewer pages touched.

**What the Go peak holds now** (500 pages, 1,119 MB): the text cache's
records 30% (`tc-record`: every paragraph's lines, kept for a replay the
split variant's second round makes 7 times in 218,053 breaks; and
`tc-compact` copies the live records into a fresh arena before copying
them back, so the compaction moment holds about three times the records),
the collapsed-border edge records (`te-build-objects`) 17%, `cw-sheet-match`
6%, `tp-para-runs` 6%, the cascade's packed arena and index 5%. The next
step is the text cache's records: compact in place, or drop a tainted
paragraph's record when the taint is known rather than at the pass's end.

## 10. After D1628 and D1629 (ST9, ST19)

Measured on main e71b460a against the same tree with both changes, Rust CLI,
1 thread, M1 Pro, load 11-24; instructions retired (G), two interleaved rounds,
every PDF pair `cmp`-identical.

**ST9's premise was wrong, and the fix is wider than numbers.** §4 read
`wc-shape-append-x` -> `sh-shape-native` as numbers missing the word cache.
They never reached it: under a CSS feature list (`ff-*`, the marker first)
`sh-cut-free` refuses every face with a legacy `kern` table, and every
bundled face (Arimo, Tinos, Cousine) has one, so no run of the report was
cut into words and each was shaped whole. `sh-apply-legacy` reads that table
only when the face has no GPOS `kern` for the script -- Arimo has one for
`latn` and none for `zyyy`, the script of a cell of digits.

So D1628 puts a word together from the shapings of its adjacent PAIRS wherever
every character of it is SOLO (`sh-solo-free`, kin/shape.kin "the solo
glyphs"), cut or not. A solo character is its own cluster and normalization
leaves it alone (a glyph in the face, combining class 0, no cluster
continuation, not ignorable, the second of no composition); the default
shaper takes it; no GSUB lookup but a single or alternate substitution may
start at its glyph or at anything those make of it (followed to a closure);
no GPOS lookup but a single adjustment or a pair with no second value may
start there, and no positioning lookup skips it. Every multi-glyph lookup
starts at a glyph of its primary coverage, so in a word of solo glyphs none
starts; a pair moves only its first glyph and values add, so a row is row 0
of its pair with the next character plus what the pair before did to it. A
legacy `kern` table, where it is read, moves both glyphs of every adjacent
pair by amounts read off the two ids: still local and additive, carried as
row 1 of the pair before less the character shaped alone. The pieces are the
shaper's own output on one and two characters (`wc-solo`, `wc-pair`, records
of the word cache's arena), so what the section proves is only locality.
In Arimo every printable ASCII character is solo but `i` and `j` (the
`ccmp` contexts that reach a following mark start at them).

| Rust CLI, instructions (G) | 250 / 500 / 1,000 pages: main | D1628 + D1629 |
| --- | --- | --- |
| split60 (251 / 500 / 999 pages) | 87.6 / 175.0 / 350.6 | 82.2 / 164.2 / 328.9 (-6.2%) |
| single table (278 / 650 / 1,473 pages) | 86.4 / 177.1 / 371.3 | 81.6 / 167.1 / 351.4 (-5.5%) |

At 250 pages of split60 `sh-shape-native` went from 10.9% to 4.3% of Rust CPU
(`sample`, inclusive); `wc-compose` costs 1.0%. What is left is text with an
`i` or a `j` in it.

**ST19.** D1618 left two walks of a flat document's body on every page: the
pending-float walk of the children before the body's resume point
(`bl-layout-body`) and `rd-deepest`'s walk of the children after it. Both look
for a child whose token cell is not `fr-complete`, and almost always there is
none but the child resumed at. D1629's page loop writes one PATH SUMMARY cell
past the token arena's consumed region after `rd-tokens-in`
(`rd-pend-summary`): clear when every box of the page's rows whose cell is a
resume point is the root or the child its parent resumes at, and no cell is
`fr-deferred`. With it clear (and no overlay pushed over a box's cell,
`bl-pend-clear`) the pend walk is skipped and `rd-deepest` descends by the
tokens. On a generated flat book (a page a chapter, every block a child of
`body`, a running head and chapter string):

| `sample`, inclusive ms/page | 500 pages | 2,000 pages |
| --- | --- | --- |
| `bl-layout-body`, main / now | 0.026 / 0.014 | 0.189 / 0.022 |
| `rd-deepest` (`rd-table-blank-before`), main / now | 0.012 / 0 | 0.068 / 0 |
| instructions (G), main / now | 4.0 / 3.7 | 19.7 / 17.1 |

The book's growth left (8.0 -> 9.9 M instructions a page on main, 7.4 -> 8.6
now) is the margin pass (`mg-boxes`) and `pf-colour-state`. A body of
chapters of 100 empty blocks, 300 -> 2,400 chapters: 16.1x the CPU on main,
8.2x now (Rust CLI).

**Small documents and the book**: 60 `smalldoc.py` documents, CPU median
0.605 -> 0.605 s (1.00x); `benchbook.py 24`, 0.745 -> 0.735 s (0.99x); six
interleaved rounds (`/usr/bin/time`, 10 ms resolution), all byte-identical.

## 11. After D1633 and D1634 (ST4 text cache, ST14 (b)) -- the Rust peak, measured

**A heap-peak profiler for Rust.** Instruments and `/usr/bin/time` give a
footprint, not who holds it. A scratch build of the CLI with a counting
global allocator (live bytes; at each new peak, in 4 MB steps, every live
allocation of 256 KiB or more with the backtrace that made it) names the
holders at the moment of the peak, deterministically. It counts capacity,
so it reads above the footprint (untouched capacity is not resident).
Base (main 9d4f6696), split 250, 878.6 MB live at the peak, which was in
`fg-windows` (after the loop):

| holder | MB |
| --- | ---: |
| the model (`td-new` grew it; 80.4 MB used) | 128.0 |
| the text cache's records (`tc-record`) | 112.0 |
| `fg-windows`' base copy of the model, and the frame's (`fg-restore`) | 80.4 + 80.4 |
| the named-page raw copy `rawdense` (2 objects with `track-intr`) | 64.1 |
| `cw-sheet-match` | 48.0 |
| `tc` rows (26 cells a box) | 32.0 |
| frags, runs, generated, line metrics, facts, ... | the rest |

Three findings:

- **A kin `let` is no Rust block.** D1625 packed the raw model and meant the
  whole copy (`rawdense`) to go with its `let`; the Rust emission declares it
  at function level, so the copy lived to the end of the projection (Go frees
  it by liveness, so its profile never showed it). Kin problem reported; the
  workaround is a port form, `cells-release` (empty an arena and give its
  storage back; `cells-drop` keeps the capacity), at the `let`'s end.
- **The text cache's peak was its garbage.** In the split variant's second
  round every paragraph but 7 is tainted; the old records stayed until
  `tc-compact` copied the live ones into a fresh arena and back (three times
  the records at that moment). Now a tainted paragraph's record is dropped
  before the walk (the walk breaks it again either way), and compaction
  slides records down in place behind a two-cell head: the new records take
  the old ones' cells. After the loop the cache, the kept rows and the
  line-metric memo are released.
- **`te-build-objects`' 17% of the Go peak is the model array**, not the edge
  records: one 195 MB object, allocated when the first edge record's push grew
  the model (Go grows by 1.25x). The edge records themselves are 6.2 MB at
  250 pages (11,809 cells a 62x13 table); they are read only while
  `tl-prepare` and `tl-raw-parts` resolve the parts' borders (paint builds its
  own per page since D1612), so they are cut from the model's tail once those
  are done -- and with them from every copy of the model the rounds and
  emission make.

**Measured** (split variant, 60-row tables, 1 thread):

| step | Rust live peak 250 | Rust live peak 500 |
| --- | ---: | ---: |
| base (9d4f6696) | 878.6 MB (3.50/page) | 1,807.1 MB (3.61/page) |
| + text cache: drop, in-place compaction, release after the loop | 807.6 | 1,641.1 |
| + `rawdense` released | 745.2 | 1,516.4 |
| + edge records cut from the model (D1634) | 733.8 (2.92/page) | 1,491.7 (2.98/page) |

Go peak in-use (pprof): 250 pages 578.1 -> 482.5 MB (2.30 -> 1.92 MB/page),
500 pages 1,121.7 -> 882.0 MB (2.24 -> 1.76); the text cache's records
284 -> 81 MB at 500. The peak footprint (`/usr/bin/time -l`, interleaved, a
loaded machine under memory pressure) moved within its noise: 500 pages
1,032-1,079 -> 1,026-1,057 MB, 250 pages 483-584 -> 450-523 MB. macOS
malloc keeps freed large regions dirty (`MALLOC_LARGE_REUSABLE` in
`footprint -p`) until it reuses them, so a lower live peak shows in the
footprint only where nothing else reuses the freed pages first; the
projection's peak live set is what bounds a host that returns memory.

**Byte-identical**: Rust split 250/500, book 24 and a small document `cmp`
equal; four-host inventory in the D rows. **CPU** (Rust, user+sys, six
interleaved rounds): book 24 min 0.694 -> 0.698 s, split 250 5.609 -> 5.630,
40 small documents 0.636 -> 0.626; instructions retired equal (split 250
84.4 -> 84.5 G, book 10.3 either way).

**What the peak holds now** (Rust, 250 pages, 733.8 MB, in `fg-bands` in the
loop): the model 128 (74.2 used), `fg-bands`' base copy 74.2 and the frame's
74.2, the text cache's records 60, `cw-sheet-match` 48, `tc` rows 32, frags
28.6, runs 28. Next, largest first:

- **`fg-bands`/`fg-windows`' base copy (0.3 MB/page).** `base` is the model
  with `fg-content` (the text pass's own `bl-content-inline`, same root, width
  and direction) applied again. A Go probe compared them cell for cell: equal
  on the stress input and on every flow-path test input it reached (16 of
  1,526 tracked inputs take the flow path; differ=0 everywhere). If the owner
  accepts "nothing writes the model between the text pass and the bands"
  (layout lays each frame out on its own copy) as the invariant -- it is an
  argument plus a probe, not a proof: `ar-height` and `nr-fit` rewrite cells
  the text pass may also write -- the copy can go.
- **The text cache's records between passes (0.24 MB/page).** In the flow
  (mode 1) a record duplicates the pass's own output arenas and is replayed 7
  times in 218,053. Records could point into the last pass's output and be
  copied only for the clean paragraphs at the next pass's start.
- **`tc` rows** (26 cells for every box; 0.13 MB/page): a cell a box naming a
  row a paragraph.

20,000 pages: from the live peak, ~60 GB of capacity live (was ~72); from
the footprint, ~40 GB, 50,000 ~100 GB as before -- not under 1 MB a page.
## 12. After D1635 and D1636 (ST20, ST13)

Measured on main 4ed15355 (D1630 in) against the same tree with both
changes, the four-host drivers (`--stage=render`, one process a document),
1 thread, M1 Pro, load 15-25; CPU is user+sys (`/usr/bin/time -l`),
instructions retired (G); three interleaved rounds at 250 pages and for the
books and small documents, two at 500; every output byte-identical between
the arms (and the four-host inventory, D1635).

**ST20.** `sh-cut-free` refused every face with a legacy `kern` table under
a CSS feature list. It now refuses only where `sh-apply-legacy` reads that
table (`sh-solo-legacy`: `kern` on and no GPOS `kern` for the script) AND a
pair of it names the cut glyph with a value on either side (`sh-cut-legacy`;
a format-2 subtable or an unreadable one counts as naming it). In Arimo,
Tinos (Cousine has no legacy table) that is `zyyy` (digits, punctuation) only; `latn`,
`grek` and `cyrl` text is cut into words again, so the word cache runs for
every bundled face's CSS text. The `zyyy` case stays refused because the
legacy tables kern `A space` (-113 in Arimo Regular): a pair `(x, space)`
moves the space, which belongs to the next unit. Carrying it as D1628
carries a pair's delta would need the next unit's first row moved before it
is scaled; a digit run is composed from its pairs anyway (D1628), so this
was left.

Arimo's `i` and `j` are solo now: its `ccmp` lookup 4 is a chained context
whose first input is `i`/`j`/dotless `i` and whose lookahead is one coverage
of GDEF marks only (combining marks above). `sh-solo-context` says a format-3
context whose glyph after the first input (the second input, or with one
input the first lookahead) must come from a coverage of GDEF marks never
matches in a word of solo glyphs, and `sh-solo-free` now requires no glyph
of a solo character's closure to be a GDEF mark -- so the glyph after `i`,
whatever the lookup's flags skip, is never in that coverage.

`bb shape`'s D1635 law: on all 65 faces, four scripts, five feature lists
(two CSS), seeded runs of two to five words (a third with a non-solo
character, combining marks among them) and fixed texts (`A A`, `AV  Y.`,
`i̇ j́`), `wc-shape-run` cold and cached equals the run shaped whole
(14,800 runs; 416 of the 1,052 cut contexts are CSS lists, 340 before);
Arimo `latn` CSS cut and `zyyy` not; `i`/`j` solo; a synthetic face whose
legacy table holds only `(A, space)` (cut refused under `zyyy`, `A A`
agrees); and a synthetic face whose context `x` `y` `z` (`y` its only GDEF
mark, no GPOS) makes `X`: `x` solo, `y` not, `xyz` agrees. Mutants (each
RED): the pair check dropped, the narrowing reverted, every format-3 context
blocked, marks allowed among solo glyphs, the pair check reading only the
first glyph.

**ST13.** The profile (Go harness, split 250, pprof) showed `syscall.RawSyscall`
at 14.8% of Go samples on main: `executionThreadID`, the thread-id system
call behind every `currentFrame` (each port read of a setting or limit, and
`ParallelFor`'s executor lookup, snapshot, `Enter` and a lookup a unit).
D1636 looks the frame up once a `ParallelFor` (the serial loop runs its units
in the frame `enter` installed), and `fl-run` reads the page limit once a
pass (`gas` cell 3) rather than once a step. RawSyscall 14.8% -> 6.5%; what
is left is `limit-of`/`setting-of` from the DOM builder (`new-node`,
`lk-check` a node) and `st-enabled` (a page). macOS delivers SIGPROF on
syscall return, so these shares overstate the time; the instructions below
are the firmer measure.

Allocation: `lo-layout-facts`'s serial loop reserves the model and facts
arenas a row a box (`bm-push-bounded` was 7.6% of Go samples, growing a
doubling at a time), and `sh-default-features` reserves its 17 cells.
`cells-reserve` is a Go-only hint. Go allocates 7,951 -> 7,831 MB at 250
pages (24.1 -> 22.5 M mallocs): still ~31 MB a page. What is left is
`tc-copy`'s text-cache copies (memmove 4.8%, the text-cache memory work's
own) and pushes onto long-lived arenas (`cw-sheet-match`, `sv-add`).

**The locked thread.** `runtime.pthread_cond_signal` (4.1-4.9%) is
`stoplockedm`: sysmon preempts the engine goroutine every 10 ms and, locked
to its thread, it must hand its P to another thread and be handed back.
The lock exists because the frame is keyed by OS thread; unlocking needs a
goroutine key, which pure Go does not give. The `getg` assembly
(`MOVQ (TLS)` / `MOVD g`) would do it, but some forty gate scripts and
`tools/package.py` copy `host/go/port/*.go` only, so a `.s` file breaks them
all; and `go:linkname` into the runtime is closed from Go 1.23. Left open.

| driver, CPU s (median) / instructions G | main | D1635 + D1636 |
| --- | --- | --- |
| split60 250 pages, Rust | 5.75 / 84.9 | 5.48 / 81.4 (-4.1%) |
| split60 250 pages, Go | 9.86 / 145.0 | 9.41 / 139.2 (-4.0%) |
| split60 500 pages, Rust | 12.25 / 170.1 | 11.52 / 163.1 (-4.1%) |
| split60 500 pages, Go | 20.88 / 290.1 | 19.27 / 278.8 (-3.9%) |
| single table 250 pages, Rust | 5.90 / 84.0 | 5.58 / 80.6 (-4.0%) |
| single table 250 pages, Go | 9.66 / 142.9 | 9.44 / 137.2 (-4.0%) |
| single table 500 pages, Rust | 12.59 / 172.1 | 12.21 / 165.4 (-3.9%) |
| single table 500 pages, Go | 20.34 / 292.4 | 20.49 / 280.4 (-4.1%) |
| `benchbook.py 24`, Rust | 0.77 / 11.0 | 0.63 / 8.7 (-20.7%) |
| `benchbook.py 24`, Go | 1.20 / 17.7 | 1.00 / 14.1 (-20.6%) |
| `benchbook.py 96`, Rust | 3.46 / 44.1 | 2.95 / 34.9 (-20.7%) |
| `benchbook.py 96`, Go | 4.95 / 70.4 | 4.04 / 55.8 (-20.7%) |
| 60 `smalldoc.py` documents, Rust | 0.60 / 6.67 | 0.60 / 6.68 |
| 60 `smalldoc.py` documents, Go | 0.96 / 11.87 | 0.85 / 11.81 |

The books gain most: their text is Arimo `latn` under the CSS feature list,
which was never cut and is now cut and cached. **The Rust-Go gap** (CPU,
median) is about where it was: split 250 1.71x -> 1.72x, book 24 1.56x ->
1.59x -- both hosts gained ST20's shaping, and D1636's share of Go's gain
is small in instructions (the system calls are a cost of time more than of
instructions).

## 13. After D1643 (ST8: a table cell is broken once)

**The cause.** Not the rounds, and not the snapshot's taint. A probe on
`tcBump`'s broken counter (Go harness) put every second break of a cell in
`pj-run`'s prelude: the first in the projection's first text pass, the
second in the shrink loop's pass after `tl-widths`. The first pass runs
before any table is solved -- `tl-widths` reads the intrinsic sizes it
writes -- so a cell has no column width yet, and `bl-content-inline` gives
it its table's containing block: on a 300-row two-column table, all 600
cells were broken at 49,664 (the page's content width) and then at 8,108
and 2,816 (auto layout), or 24,576 each (`table-layout: fixed; width:
100%`). The width moves, so no replay could serve the second break; a plain
paragraph's width does not, and the same pass replays it. The rounds after
the prelude broke nothing (7 replays in the stress run are the headings).

**The change.** The prelude's first pass is `tp-text-pass-defer` when the
document has a table (`pj-run`: a box tree and `tl-prepare` found one). A
paragraph in a table cell, or under one, and not math (`tp-defer-mark`),
is measured up to its intrinsic sizes only (`tp-paragraph`'s `only-intr`:
shaping, the line index, `tp-para-intrinsic`, the refinement and the select
widths, then a return before any line, height, run or model cell), and
`tc-defer` leaves it with no record and tainted, with every box above it.
The pass after the table pass -- which `deferred` now forces, though
`tl-widths` already did -- breaks it once at its column's width; a
paragraph holding it (an inline-table's) is tainted by that break and
broken after it in the same walk, as before. Nothing between the two passes
reads a cell's lines: the shrink, flex, grid, orthogonal and table passes
read the intrinsic rows. The parallel lift (PP4) skips a deferred
paragraph.

One thing a deferred paragraph still writes: its glyphs' characters
(`pa-unicode-faced` over the shaped buffer, cut by `tp-uni-settle`). A
paragraph later in the walk records only the glyphs no paragraph before it
named (D1470's cut), and its record is replayed in the next pass; without
the deferred cells' glyphs in the table, a heading after a table kept
glyphs the cells name, and the final ToUnicode CMap had them twice (the
first build changed both stress PDFs, `<0026> <00430043>`).

**Counts** (Go harness, `Projection.TextCache`, broken / replayed):

| input | before | after |
| --- | ---: | ---: |
| a 2-column table, 300 rows (600 cells) | 1,200 / 0 | 600 / 0 |
| the same, `table-layout: fixed` | 1,200 / 0 | 600 / 0 |
| split60, 250 pages | 218,053 / 7 | 109,167 / 7 |
| split60, 500 pages | 436,107 / 7 | 218,331 / 7 |
| single table, 250 pages | 211,527 / 7 | 105,767 / 7 |
| single table, 500 pages | 422,983 / 7 | 211,495 / 7 |

**CPU** (main 820e0861 against the same tree with D1643; the four-host
drivers' Rust and Go arms, `--stage=render` with the inventory's
`--base`/`--root`, one process a document, 1 thread, interleaved, median of
three rounds -- two at 500 pages -- load 7-21; CPU is user+sys, instructions
retired in G):

| driver | main | D1643 |
| --- | --- | --- |
| split60 250, Rust | 5.54 / 81.5 | 5.37 / 77.8 (-4.5%) |
| split60 250, Go | 9.84 / 139.0 | 8.93 / 132.9 (-4.3%) |
| split60 500, Rust | 11.59 / 163.1 | 11.11 / 155.8 (-4.5%) |
| split60 500, Go | 20.20 / 278.1 | 19.20 / 266.1 (-4.3%) |
| single table 250, Rust | 5.84 / 80.6 | 5.44 / 77.0 (-4.4%) |
| single table 250, Go | 9.65 / 137.3 | 9.48 / 131.4 (-4.3%) |
| single table 500, Rust | 12.21 / 165.1 | 11.55 / 158.0 (-4.3%) |
| single table 500, Go | 19.61 / 279.4 | 19.50 / 268.1 (-4.1%) |
| `benchbook.py 24`, Rust | 0.64 / 8.7 | 0.64 / 8.7 (-0.5%) |
| `benchbook.py 24`, Go | 1.01 / 14.1 | 1.02 / 14.1 (-0.4%) |
| `benchbook.py 96`, Rust | 2.79 / 34.9 | 2.74 / 34.8 (-0.3%) |
| `benchbook.py 96`, Go | 4.39 / 55.9 | 4.34 / 55.6 (-0.5%) |
| 60 `smalldoc.py` documents, Rust | 0.64 / 7.6 | 0.64 / 7.5 (-0.8%) |
| 60 `smalldoc.py` documents, Go | 1.11 / 13.3 | 1.15 / 13.2 (-0.5%) |

About 0.3 ms a page of Rust CPU (~6 s at 20,000 pages), not §6's 4.2-6.5
ms: the first break was cheaper than §6 assumed. Shaping, the line index
and the two intrinsic fits stay in the first pass (the table needs their
answer), the word cache made the second shaping cheap already, and what is
saved is one fit, the line rows and the record. The per-page share is the
same at 250 and 500 pages (constant, as §6 classed it).

**Byte-identical.** The four-host inventory (1,833 inputs, 0 changed;
run 48759518617, and run 48764202530 rebased on D1637); the Rust and Go drivers on split60 250, the single table
250, both books and the 60 small documents (`cmp` of the PDFs); the Go
harness on the stress inputs at 250 and 500 pages, the 154 tracked inputs
that hold a table, and 21 scratch cases aimed at what the first pass's
writes could have fed: an inline-table in a paragraph, a table in a float,
in an inline-block, in a flex and a grid item, a nested table, an
inline-block, a float, an absolute box, a list, a line clamp, a percentage
height and an aspect ratio in a cell, `::first-line`, `hyphens: auto` and
`text-overflow: ellipsis` in a cell, a vertical cell, math in a cell, a
caption, a named page.

## 14. After D1644 (ST10: model reads without the head indirection)

**The change.** A box's table/grid/replaced slot (field 57 of its model
row) held either its plain base -- a pointer to a table, grid or replaced
record, -1 for none, a grid's -2 -- or, once `mm-create-at` had wrapped it
in a length-plan head (D1179), the head's address. `mm-head-at` told them
apart by loading the cell the value named and testing it for the header
tag, so every `td-at`, `td-base` and `bm-at` read of the slot paid a second
dependent load, almost always to learn there was no head. Now a value above
`mm-head-max` (-3) is the plain base, answered after one load and one
compare; `mm-create-at` stores a head at p as -p-2 (p >= 1: a head is
pushed after the slot), and a value at or below -3 is a head only when cell
-v-2 holds the tag with its six header cells inside the model -- otherwise
it reads as itself. The old reader's style/plan count and length tests are
gone: the one writer pushes a head whole, and the one tail cut
(`tl-drop-edges`) takes only edge records that are exactly the tail, so the
tests could not fail on a head a slot names. `fg-raw-head`, the packed raw
copy's reader (flowpage), decodes the same way.

**`bm-count` is not hoisted.** D1643 suggested taking it out of `bm-at`
(it reads box 0's head on every call). With the encoding it is one decode
and a tag test on a planned box 0; a `sample` of the Rust driver on split60
500 pages after the change puts `bm_at` (with `bm-count` inlined) at 0.9%
of samples and `td_base` at 2.5% (its record-tag load, `-17021`, is the
table vocabulary's own and stays). Hoisting would change every caller.

**CPU** (main 64962845 against the same tree with D1644; the four-host
drivers' Rust and Go arms, `--stage=render`, one process a document, 1
thread, interleaved, median of three rounds -- two at 500 pages -- load
7-14; CPU is user+sys s, instructions retired in G):

| driver | main | D1644 |
| --- | --- | --- |
| split60 250, Rust | 5.36 / 78.0 | 5.15 / 74.0 (-5.1%) |
| split60 250, Go | 9.12 / 133.0 | 8.82 / 127.0 (-4.5%) |
| split60 500, Rust | 11.68 / 155.9 | 10.33 / 147.9 (-5.2%) |
| split60 500, Go | 19.01 / 266.4 | 18.30 / 253.8 (-4.7%) |
| single table 250, Rust | 5.67 / 77.1 | 5.41 / 73.3 (-5.0%) |
| single table 250, Go | 9.36 / 131.3 | 9.23 / 125.2 (-4.6%) |
| single table 500, Rust | 11.50 / 158.0 | 11.05 / 150.4 (-4.8%) |
| single table 500, Go | 19.02 / 267.8 | 18.68 / 255.9 (-4.4%) |
| `benchbook.py 24`, Rust | 0.65 / 8.7 | 0.62 / 8.5 (-2.4%) |
| `benchbook.py 24`, Go | 1.06 / 14.2 | 1.03 / 13.9 (-2.3%) |
| `benchbook.py 96`, Rust | 2.84 / 34.9 | 2.75 / 34.1 (-2.2%) |
| `benchbook.py 96`, Go | 4.03 / 55.9 | 4.03 / 54.9 (-1.7%) |
| 60 `smalldoc.py` documents, Rust | 0.60 / 7.6 | 0.60 / 7.5 (-0.7%) |
| 60 `smalldoc.py` documents, Go | 1.08 / 13.2 | 1.14 / 13.1 (-0.8%) |

About 0.2 G instructions a page on the stress tables, the same share at 250
and 500 pages (constant a read, as §6 classed it). §6's estimate (4.4% of
Rust CPU) is about what came off; CPU moves with the instructions on the
stress inputs and is within noise on the small documents.

**Byte-identical.** The four-host inventory (1,833 inputs, 0 changed; run
48772741967, and runs 48779160825 and 48785807185 on the rebased tree,
`docs/research/data/d1644/inventory-summary.json`); the Rust and
Go drivers on split60 250, the single table 250, both books, the 60 small
documents and the two 300-row tables (`cmp` of the PDFs).

**Guard.** `kin/modelmetatest.kin` keeps D1179's reader and writers as the
reference and builds a twin model with them beside one built with
modelmeta's: 150 random models of 1-12 boxes, 14 random steps each (heads
with random row counts, flags, styles and plans; base writes; tail cells;
plain values -1, -2, pointers and negatives below -2 whose decoded cell is
not a header), comparing every slot's head, base, row count, flags, a style
and a plan, `bm-count`, and the packed copy's flags and count after every
step. Four mutants (the head stored as -p-1, the tag test dropped, the
head's base read from p, `fg-raw-head` decoding -v-1) all fail it.

## 15. After D1692 (ST6: a one-line cell skips the line machinery)

**The share, profiled on main 4b0391d4a** (`profile.py`, the single table at
250 pages, 278 pages out; Rust `sample` 1 ms, 3,726 samples; Go pprof, 4,534).
`tp-paragraph` is 26.6% of Rust CPU and 14.3% of Go's (Go's GC is 19% more,
none attributed). Its children, as shares of ALL CPU (Rust / Go):

| child | Rust | Go |
| --- | ---: | ---: |
| `cs-shape` (of which `ff-style-from` -> `ff-variant` 2.1 / `csConfigs` 2.3) | 8.7 | 3.8 |
| `tp-para-lines` (`tp-para-runs` 2.4 / 1.0) | 4.5 | 2.2 |
| `tp-para-intrinsic` (`in-para-min-x`'s room-0 fit 1.7 / 0.9) | 2.3 | 1.3 |
| `cb-index-ws` (`cb-opportunity-m` -> UAX #14 2.0 / 1.2, `lb-prepare` 0.2 / 0.6) | 2.3 | 1.8 |
| `tp-para-text` | 1.6 | 0.9 |
| `ln-index` (`lb-prepare` and the ASCII pair rules) | 1.1 | 1.7 |
| `ln-refine`, `hg-prepare`, `pa-lines-indent-x` | 0.7 | 0.3 |

So after D1628 (solo words), D1635 and D1643 (cells broken once) the line
machinery a one-line cell could skip is ~6% of Rust CPU and ~5% of Go's --
not ST6's estimated 10-15%: shaping (`cs-shape`) and the line records
(`tp-para-lines`) are the larger part of a cell, and both are output, not
breaking.

**What a cell paid for.** Every cell is `white-space: nowrap`, so
`cb-build` writes controls for every character and `cb-index-ws` writes the
whole opportunity column -- after `ln-index` had already filled it, so UAX #14
ran twice for every character of every cell, and its answers under `nowrap`
were all 0 but the end's. The fits (min-content at room 0, max-content, the
column's width) then scanned the text: the room-0 fit asks `ln-cluster-fit`
for an `overflow-wrap` cut at every grapheme boundary, each refused by the
`nowrap` column.

**The change (three exact shortcuts).**

1. `ln-index-o ... 0`: where the paragraph has white-space controls (now
   built before the index; `cb-build` reads no index), the opportunity column
   is n noughts -- `cb-index-ws` writes every cell of it, and `ib-index`,
   between them, reads widths only.
2. `cb-index-ws` asks UAX #14 only where its answer can show: the last
   position is LB3's mandatory break whatever the controls; a position whose
   white space does not wrap answers 0 unless the rules make it mandatory,
   which before the end only LB4/LB5 do, after a BK, CR, LF or NL
   (`lb-hard-cp`; `lb-class-t`'s tailorings rewrite only CJ, NU and AL). The
   rules' table (`lb-prepare`) is built only if some position asks.
3. `ln-one-line-x`: `ln-fit-ti-x` writes the one row (0, n, width) without
   the scans when the greedy fit provably ends the first line at the end at
   ANY room -- the index is built under the tailoring asked and offers no
   opportunity before the last character (so `ln-scan-line` answers n); the
   tailoring is not `keep-all` (whose relaxation rescans with opportunities
   the column does not hold); and no `overflow-wrap` cut can come before the
   end: `ln-cluster-fit` is never asked (`overflow-wrap: normal`, no
   white-space columns), or every position before the last has the columns
   and is `nowrap` (no-wrap flag) or `overflow-wrap: normal` there. Floats,
   hyphenation, `::first-line`, tabs, inline-box debts and bidi need no
   condition: floats and `hyphens` take other fits (`pa-lines-band-x`, the
   hyphen fits), `::first-line` and a retab call the general fit again on a
   rebuilt index, an inline box's debts are columns the width read
   (`ln-width-x`) already includes, and levels never enter the index.

The line records are those the general path writes, cell for cell; every
caller and every later stage is unchanged.

**Counts** (four-host drivers' Rust and Go arms, `--stage=render`, one
process a document, 1 thread, interleaved, median of three rounds, load
5-12; CPU user+sys s / instructions retired G; main 4b0391d4a against D1692):

| driver | main | D1692 |
| --- | --- | --- |
| single table 250, Rust | 5.11 / 73.5 | 4.95 / 69.5 (-5.4%) |
| single table 250, Go | 8.63 / 125.7 | 8.19 / 118.7 (-5.6%) |
| split60 250, Rust | 5.17 / 74.4 | 4.86 / 70.3 (-5.5%) |
| split60 250, Go | 9.22 / 127.6 | 8.36 / 120.4 (-5.6%) |
| `benchbook.py 24`, Rust | 0.62 / 8.5 | 0.61 / 8.5 (+0.1%) |
| `benchbook.py 24`, Go | 0.98 / 14.0 | 1.00 / 14.0 (-0.1%) |
| `benchbook.py 96`, Rust | 2.44 / 33.4 | 2.43 / 33.4 (+0.1%) |
| `benchbook.py 96`, Go | 4.29 / 54.8 | 3.99 / 54.8 (-0.2%) |
| 60 `smalldoc.py` documents, Rust | 0.60 / 7.50 | 0.60 / 7.49 (-0.1%) |
| 60 `smalldoc.py` documents, Go | 1.00 / 13.14 | 1.01 / 13.15 (+0.0%) |
| single table 1,000 (one round), Rust | 22.56 / 313.3 | 21.53 / 297.1 (-5.2%) |
| single table 1,000, Go | 36.77 / 531.5 | 34.86 / 503.1 (-5.3%) |
| split60 1,000, Rust | 21.54 / 297.4 | 20.77 / 281.1 (-5.5%) |
| split60 1,000, Go | 36.93 / 511.1 | 35.51 / 481.8 (-5.7%) |

About 16 M Rust instructions a page (28 M Go), the same share at 250 and
1,000 pages (constant a cell, as §6 classed it) -- the ~6% / ~5% the
profile put on the machinery, nearly all of it. NOT the 10% target: what is left of a cell's
text pass is shaping and its records. The next terms, by the same profile:
`ff-variant` re-tokenizes each cell's inherited `font-variant-numeric` text
for every paragraph (2.1% Rust, `csConfigs` 2.3% Go) -- a per-span memo of
the keywords would remove it; `tp-para-runs` (2.4% / 1.0%).

**Byte-identical.** Every render above, both arms, Rust and Go: equal
output streams (sha256 of the driver's `--stage=render` output), and the
four-host inventory (below, in the D row).

**Guard.** `kin/onelinetest.kin` keeps the general path as it was
(`cb-index-ws` asking UAX #14 everywhere, the greedy fit scanning every line)
and compares, over 600 generated cells (digits and separators, a CJK cell in
four, and the near misses: a soft hyphen, a `<br>`'s line feed, CR, LS, NEL,
VT, ZWSP, an atomic inline, Hebrew and Arabic letters, RLM, a combining mark,
ideographs and small kana, a tab; every white-space value, a boundary
between two, every tailoring, each `overflow-wrap`), the whole index cell for
cell and every fit at eight rooms around the text's width (one unit too
narrow, exact, one too wide, nought, unlimited) x three `overflow-wrap`s x
two indents x three measurement modes, with and without controls; tens of
thousands of the fits take each path (the law asserts both). A second law checks
`lb-hard-cp` against the class table under every tailoring for the first
70,000 code points. Eight mutants (keep-all check, the `overflow-wrap`
column test, the no-columns overflow test, the hard-character test, the end
not mandatory, the index's tailoring not compared, CR not hard, an
opportunity before the end ignored) all fail it.

## 16. After D1701 (a computed font-variant value read once a pass)

**The term** (§15's next one): `cs-configs` asked `ff-style-from` for every
paragraph's owner, and that asked each of the seven `font-variant-*` slots
(136-140, 142, 143) by a search of the sparse rows -- two searches a present
slot, start and end -- and tokenized the value it found, then `ft-keyword`
built a code-point list of each word to look it up. A financial table's
cells all inherit one `font-variant-numeric: tabular-nums`, so the same
twelve bytes were tokenized and looked up once a cell. Go pprof of the
single table (250 pages): `csConfigs` 3.6% inclusive, `FfStyleFrom` 1.5%
(`FfVariant` 1.2%, mostly `FtKeyword` and the tokenizer), `FfDefault` 0.9%
(the shaping defaults rebuilt and sorted a paragraph).

**The change** (kin/fontfeatures.kin, kin/wordcache.kin, kin/cssshape.kin;
no host change):

1. `ff-style-memo` walks `el`'s font-control rows from the one
   `ff-styled-first` found (the lower bound `ff-styled-owner` already made):
   the rows are sorted by (element, slot), so the walk meets them in
   `ff-style-from`'s order, and slot 141 (`font-feature-settings`) is kept
   for the low-level settings after -- no further search.
2. Each value's answer comes from the pass's word cache `wc`, keyed by the
   property (`ff-control`'s kind) and the value's trimmed bytes
   (`wc-memo-find`/`wc-memo-put`: a record keyed as a unit is, `followed` 4,
   the answer in its rows and its length as the trail; not counted as a
   unit, not kept past `wc-max-unit` bytes or a full arena). The answer is
   what `ff-control` sets on a map holding only its marker
   (`ff-variant-delta`), set again on `want` in that order: a tag `want`
   holds takes the last value set, a new one is appended where it was first
   set, exactly as the sets themselves leave it.
3. The shaping defaults (`ff-default` then `ff-canonical`) are kept the same
   way (kind 7, no bytes): the same cells every paragraph.

`ff-style-from` is unchanged and is the law's reference.

**Counts** (four-host drivers' Rust and Go arms, `--stage=render`, a process
a document, interleaved, median of three rounds; instructions retired, G;
main 7b25b19e2 against D1701):

| input | Rust | Go |
| --- | --- | --- |
| single table 250 | 51.49 -> 50.50 (-1.9%) | 99.17 -> 97.42 (-1.8%) |
| split60 250 | 70.13 -> 68.78 (-1.9%) | 135.43 -> 132.87 (-1.9%) |
| `benchbook.py 24` | 8.274 -> 8.269 (-0.1%) | 15.644 -> 15.631 (-0.1%) |
| 60 `smalldoc.py` documents | 6.573 -> 6.563 (-0.2%) | 12.667 -> 12.660 (-0.1%) |

CPU moved within the noise of a loaded machine (single table Go 6.72 s both,
split60 Go 9.23 -> 8.95 s). Every output stream equal (sha256 of the
driver's stream, both arms, every input above).

**Guard.** `fontfeaturestest` test-d1701-cached-font-variants-answer-as-the-fresh-read:
400 elements, each a pseudo-random subset of slots 130, 136-143 and 150, each
value one of 40 (valid and invalid keywords, repeats, case, white space only,
a value too long to keep, equal bytes at two offsets, feature settings),
under two scripts and letter spacing on and off; `ff-style-memo` with one
cache across all of them (hits) and with an empty cache each time (misses)
against `ff-style-from`, every cell; and the kept defaults against
`ff-default` + `ff-canonical`. Five mutants red (a kept answer replayed from
its second pair, slot 141 not taken from the walk, slot 143 left out of the
walk, the key without its kind, the kept defaults not sorted); one
equivalent (the walk's values untrimmed: a key with white space, the same
tokens).

**Next by the same profile:** `tp-para-runs` (2.4% Rust / 1.0% Go) -- not
taken here.
