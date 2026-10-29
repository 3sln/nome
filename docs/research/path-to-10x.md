# Is there a path to 10x Chrome per CPU-second?

> **Superseded by D1101, D1159, D1188 and D1190** ([ROADMAP](../../ROADMAP.md)), for treating the opening throughput estimates as current measurements: later feature work and recovery were rebaselined in [Chrome baseline §§9–11](chrome-baseline.md#9-2026-10-23-post-feature-baseline-and-table-recovery-d1159). D1101 also rejects the proposed shallower compression match depth: depth 32 is retained. D1088’s workload positioning still stands; the staged plan and earlier numbers retain their historical context.

*Research spike, 2026-10-14, at `bd00c317`. Nothing in `kin/`, `gen/` or `host/`
was changed. Every experiment ran on throwaway copies of the generated Rust and
Go in the scratchpad. Measured on the repo's machine, an M1 Pro (8P+2E). Load
was mostly 3-10 and spiked to 90 in the middle of the sitting. Spiky runs were
re-run interleaved and are marked. The scripts that can be reused are in
`bench/path10x/`.*

**Verdict: NO-GO for 10x Chrome per CPU-second on the bench book. The
evidence follows, and nome could credibly be the following instead:** about
**2x Chrome per CPU-second on long, text-dense documents** (an optimistic
ceiling of about 4x), and **already about 10x Chrome on short documents**,
where Chrome's fixed per-job cost dominates. The path below gets nome there.
It also gets a 5-8x gain over today with no change of language, compiler or
determinism story. The "10x Chrome per CPU-second at book size" bar asks for
about 0.28 ms of CPU per 2,150-glyph page, covering parsing, styling, shaping,
breaking, layout, painting and writing the PDF. No engine this note could
find or measure comes within 5x of that.

---

## 0. The baseline, re-measured (and two corrections to the checkpoint)

Rust host, in-process **thread CPU** per stage (`bench/path10x/stages.sh`).
These are interleaved runs, medians, at load 3-8:

| book | pages | rounds | expand | resolve | project | emit | **total CPU-s** | pages/CPU-s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| 12 ch | 109 | 7 | 0.055 | 0.030 | 0.53 | 0.28 | **0.90** | 121 |
| 48 ch | 433 | 8 | 0.22 | 0.115 | 2.30 | 1.05 | **3.69** | 117 |
| 192 ch | 1729 | 8 | 0.87 | 0.48 | 11.2 | 4.66 | **17.2** | 100 |

`chromebench interleave "12 48" 5` at load 8-10 gave the following. Chrome:
356 / 417 pages per CPU-s. nome Rust: 114 / 107. nome Go: 78 / 74. The
checkpoint's Rust figures of 41-82 came from load 8-200.

**Correction 1: chromebench undercounts Chrome.** Its CPU window opens *after*
`Page.navigate` and the load event, so Chrome's HTML parse, style and screen
layout fall outside it. nome's time includes its parse and cascade.
`bench/path10x/chromefull.mjs` measures both windows on the whole process tree:

| book | Chrome navigate CPU | Chrome print CPU | **Chrome full job** | Chrome pages | Chrome pages/CPU-s (full) |
|---|---:|---:|---:|---:|---:|
| 12 ch | 0.11-0.16 | 0.26-0.39 | **0.38-0.52** | 96 | ~250 |
| 48 ch | 0.18-0.20 | 0.95-1.02 | **1.13-1.22** | 384 | ~320 |
| 192 ch | 1.15-1.22 | 4.30-4.87 | **5.5-6.0** | 1536 | ~270 |

**Correction 2: pages flatter nome.** nome lays the same book out on 1.13x more
pages than Chrome (433 vs 384), so the fair unit is **documents per CPU-second**.
At 48 chapters that is Chrome 1.18 s against nome Rust 3.69 s, **3.1x**. At
192 chapters it is 5.7 s against 17.2 s, **3.0x**. So 10x Chrome means the
48-chapter book in **~0.12 CPU-s**: 30x less than today's Rust host and 47x
less than Go's (5.8 s).

**Short documents are a different picture** (same harness, 8 reps, medians):

| document | nome Rust (CPU) | Chrome full job (CPU) | ratio |
|---|---:|---:|---:|
| 6 paragraphs, 2 pages | 0.009-0.011 s | 0.09-0.10 s | **~10x nome** |
| 1 chapter, 10 pages | 0.067 s | 0.12-0.22 s | 2-3x nome |
| 48 chapters | 3.69 s | 1.18 s | 3.1x Chrome |

The short-document gap is Chrome's per-job fixed cost (a new target, renderer
work and IPC): about 80-90 ms of CPU. The `ps` TIME column has 10 ms
resolution, so the small rows are approximate.

## 1. What kin's generated code costs (constant factors)

Four experiments, each against the same tree.

**(a) Deflate, generated against hand-written, same algorithm**
(`bench/path10x/deflate.sh`). `deflate/hand.rs` is `nome.deflate`'s exact
algorithm: greedy matching, chain depth 32, fixed Huffman or stored per
65,535-byte block, and the zlib wrapper. It is written the way a Rust
programmer would write it: `&[u8]`, `usize`, a `u64` bit buffer, shifts, and
state in locals. Its output is asserted byte-identical before any timing. The
input is the 428 content streams inflated out of the 48-chapter PDF, 43.2 MB.

| implementation | CPU | MB/s | output |
|---|---:|---:|---:|
| kin-generated Rust (as `pdfdl` calls it) | 0.62 s | 70 | 7.90 MB |
| hand-written, same algorithm | 0.41 s | 105 | 7.90 MB (identical) |
| miniz_oxide level 1 | 0.12 s | 355 | 8.30 MB |
| miniz_oxide level 6 | 0.57 s | 76 | 6.21 MB |

**Codegen: 1.5x on a tight byte loop. Algorithm choice: a further 3.4x.**
The 1.5x is mostly what kin cannot spell. It has no shifts (D1076) and no byte
arena, so the input is one `i32` per byte, 4x the cache footprint. Its bit
writer keeps state in a `Cells`, not in registers. It has no
`reverse_bits`/`leading_zeros`.

**(b) Bounds checks, whole program.** Rust `cells_at`/`cells_set`/`blob_u8` were
switched to `get_unchecked` plus `#[inline(always)]`, and the output is still
byte-identical. Over three interleaved runs at 48 chapters this gave
3.66/3.68/3.93 to 3.33/3.50/3.49 s, **5-12%, ~8%**. Go with `-gcflags=all=-B`
gave 5.78 to 5.34 s, **7.5%**.

**(c) rustc flags.** The driver builds with `-O`. Adding `-C opt-level=3
codegen-units=1 target-cpu=native panic=abort` gave 3.69 to 3.55 s (three
interleaved pairs), **~4%**.

**(d) The profile's runtime share** (`sample`, 48 chapters, Rust):

- **Allocation and growth (~6%):** `finish_grow` and `realloc`, from arenas grown
  a cell at a time and per-call `new-cells` scratch.
- **SipHash in the host's `HashMap`s (~2%).**
- **Go `GOGC=400`:** no effect (<1%).

**Conclusion: kin's constant factor over idiomatic code is ~1.15-1.25x at
program level and ~1.5x in the tightest byte loops.** Go is a further 1.5x
behind Rust (5.8 s vs 3.7-3.8 s). Read plainly, the generated code is
straight-line C-like loops over `Vec<i32>`, with no trait dispatch, no
hidden copies and no boxing. **Codegen is not where the 30x is.** Recovering
all of it buys ~1.2x.

Proposals for kin, recorded and not implemented:

- **K1.** Shift and bit operators (`shl`/`shr`/`bit-xor`, plus `clz`/`bit-reverse`
  forms) in `kin.lang`.
- **K2.** A byte arena (`Bytes`, already HK.0's open item) that kin code can read
  and write, so byte streams are not `i32` cells.
- **K3.** Bounds-check elimination: emit slice-bounded loops (`for x in
  &v[a..b]`) where a `while i < n` is over `cells-len`, or a hoisted
  `assert!(hi <= len)` before the loop. Never unchecked access, because that
  is UB on a kin bug and breaks the "error not crash" contract.
- **K4.** Arena capacity hints (`new-cells` with a capacity) and a per-pass scratch
  pool so scratch is reused, not allocated per call.
- **K5.** `-C opt-level=3 -C codegen-units=1 -C panic=abort` in the Rust
  build. Leave `target-cpu=native` out of distributed builds.
- **K6.** FxHash (or a kin-side open-addressed table) for host maps.

Together these are about **1.15-1.2x**.

## 2. Work per page against a minimum

Counted with an instrumented copy (call counters, `bench-cnt`) and per-function
thread-CPU timers (`bench-tim`, ~5% overhead). 48 chapters, Rust:

| quantity | count | per page |
|---|---:|---:|
| elements / DOM nodes / boxes | 18,922 / 49,461 / 112,820 | 44 / 114 / 260 |
| code points shaped | 1,090,532 | 2,519 |
| glyphs drawn (`Tj`) | 914,488 | 2,152 |
| paragraph breaks (11.9k first pass + replays) | 14,753 | 34 |
| projection rounds / text passes / `rd_break`s | 8 / 8 / 7 | |
| full cascade passes / `cc-collect-ix` calls | 4 / 227,064 | 12 per element |
| computed-text cells (`resolved()`) | 5,970,814 | 13,790 |
| **distinct computed-text vectors among those 49,461 nodes** | **57** (41 among elements) | |
| content-stream bytes before deflate | 43.8 MB | **101 KB (47 B a glyph)** |
| peak RSS | 0.55-0.62 GB (192 ch: 2.0-2.3 GB) | ~1.3 MB |

Three findings stand out.

- **Every glyph is its own text object:** `1 0 0 1 x y Tm\n<gid> Tj\n`. The
  same book written as one `TJ` array per line, with an adjustment per word
  (a Python rewrite of the actual streams), is **5.2x fewer bytes**: 43.2 to
  8.2 MB. On those bytes kin's own deflate takes **0.11 s instead of 0.62 s**,
  and the compressed content falls from 7.9 to 1.29 MB, so the PDF shrinks
  about 6x. Chrome's PDF of the same book is 7.8 MB.
- **The computed-text table resolves 116 slots for every node, text nodes
  included,** through a `String` and a SipHash map. That is ~99 ns a cell and
  ~0.59 s, 16% of the run, to produce 57 distinct answers. Style sharing, as
  every browser does it (Stylo's sharing cache, Blink's
  MatchedPropertiesCache), makes it near-free.
- **The book uses 54 distinct words** (153,831 tokens). Shaping costs ~300 ns a
  code point (0.33 s). HarfBuzz on the same text and font, uncached, takes
  **41 ns** a code point (`hb-shape -n`, 37 ms an iteration). A word-shape
  cache, as in Blink's `ShapeCache`, costs a lookup a word.

**Per-stage budget, 48 chapters, Rust.** "Now" comes from the timers and
profile shares (they sum to ~3.7 s). "Achievable" is what a lean engine of
nome's own shape could spend, with the evidence named:

| stage | now (CPU-s) | per unit now | achievable | how | evidence |
|---|---:|---|---:|---|---|
| parse and DOM | ~0.15 | | 0.05 | | estimate |
| cascade (4 passes) | 0.27 | 3.6 us per element-pass | 0.03 | one pass, rule hash, style sharing | 41 distinct element vectors (measured) |
| computed-text table | 0.59 | 99 ns per cell, 5.97M cells | 0.02 | typed computed style shared per vector | 57 distinct (measured) |
| shaping | 0.33 | 300 ns/cp | 0.03 | word-shape cache | 54 distinct words; HarfBuzz uncached 41 ns/cp (measured) |
| rest of text pass (fits, runs, bidi, metrics, 8 passes of replays) | 0.97 | 0.9 us/cp | 0.25 | one break pass, LTR/Latin-1 fast paths (no bidi run for an all-L paragraph), no replay rounds | estimate, 3-4x |
| layout rounds (`rd-break` x7 + band digests) | 0.30 | | 0.05 | 1-2 rounds where bands are page-independent; linear digests | §3 |
| paint inputs, page walk, content writing | 0.43 | 200 ns a glyph | 0.10 | `TJ` runs (5.2x fewer bytes, measured); typed style reads | measured byte count |
| deflate | 0.56 | 13 ns/byte on 43.8 MB | 0.03 | `TJ` input plus a miniz-1-class matcher | 0.029 s measured (miniz-1 on `TJ` input) |
| other (allocation, subsetting, xref, resolve) | ~0.2 | | 0.1 | K4 | |
| **total** | **3.7** | **8.5 ms a page** | **~0.65** | | **5-6x** |

Add kin's ~1.2x from §1 and this lands at **~0.55 s**: 790 nome pages per
CPU-s, or 2.1x Chrome per document. An optimistic ceiling puts every stage
at a known floor: the text pass at HarfBuzz-and-ICU class, ~100 ns a code
point in all, which is ~0.11 s, with the rest halved. That gives **~0.3 s,
about 4x Chrome**. Reaching 10x would take the whole job in 0.12 s: **~110 ns
a code point for everything.**

## 3. The super-linearity at 192 chapters: two quadratic loops, found

At low load, Rust per page falls from 117 to 100 pages per CPU-s between 48
and 192 chapters. The checkpoint's "halves" is mostly load: Go at 48 chapters
went 57 to 74 pages/CPU-s between load 40 and load 9. **Every counted operation
grows exactly 4.0x** (boxes, collects, paragraphs, shaped code points,
deflate bytes, `bl_layout` calls, and 8 rounds at both sizes). The timers
show where the growth is not 4x:

| function | 48 ch | 192 ch | growth |
|---|---:|---:|---:|
| `rd-push-band-digests` | 0.097 | 1.51 | **15.6x** |
| `rd-tokens` (inside `rd-page-frags`) | 0.065 | 1.03 | **15.8x** |
| `rd-break` excluding `rd-tokens` | 0.14 | 0.60 | 4.3x |
| everything else | | | 3.9-4.2x |

- **`rd-push-band-digests`** (`kin/round.kin:3319`) calls `rd-bands-digest` for
  every box. That call scans **every band row** for rows whose paragraph is
  this box, so the cost is O(boxes x band rows) every round. The rows are
  already in paragraph order (§D1069's comment), so a single walk that folds
  each row into its paragraph's digest gives the same cells in O(boxes +
  rows).
- **`rd-tokens`** (`kin/round.kin`, called once a page by `rd-page-frags`)
  rebuilds a **box-count-long** token array (`fr-complete` for every box)
  before writing the boxes the page's fragments touched. That is O(pages x
  boxes) a round. The array only needs resetting at the cells the previous
  page set, or a generation stamp.

Together they are **2.2 of the 2.6 s** by which 192 chapters exceeds 4x the
48-chapter time. Both fixes are byte-identical by construction. What is
left (~0.4 s, about 3%) fits the memory footprint (2.2 GB RSS), not an
algorithm.

## 4. Other engines, for a realistic per-page budget

| engine | document | time | per page | source |
|---|---|---|---|---|
| Chrome 155 (this note) | bench book, 384 pp | 1.18 CPU-s (full job) | 3.1 ms | §0 |
| nome Rust (this note) | bench book, 433 pp | 3.69 CPU-s | 8.5 ms | §0 |
| Typst 0.14 | 300 pp, 2,596 paragraphs, M4 | 754 ms cold (wall) | 2.5 ms | [texlode/luatex-benchmark#1](https://github.com/texlode/luatex-benchmark/issues/1) |
| Typst | 500 one-page letters, M4 | 157 ms | 0.3 ms | [speedata benchmark](https://news.speedata.de/2026/02/10/typesetting-benchmark/) ([repo](https://github.com/speedata/typesetting-benchmark)) |
| pdfTeX | same letters | 712 ms | 1.4 ms | same |
| Apache FOP / LuaLaTeX / WeasyPrint | same letters | 1.6 / 2.4 / 8.7 s | 3.2 / 4.7 / 17.3 ms | same |
| Prince / WeasyPrint / Chromium warm | small fixtures, median per document | 33 / 236 / 556 ms | | [docweave benchmark](https://docweave.dev/benchmarks/html-to-pdf) |

The bench book has ~27 paragraph breaks and ~2,150 glyphs a page. Typst's
300-page document has ~9 paragraphs a page. Typst's 0.3 ms is for sparse
letters (an address block and some body text) and is wall time, which Typst
can parallelize.

The fastest engines on dense text cluster at **1.4-3 ms a page**, Chrome
included. **10x Chrome on this book is 0.28 ms a dense page,** below
anything published. Typst reaches that only on near-empty pages, and that is
the regime where nome already beats Chrome by ~10x (§0).

## 5. Options, ranked by multiplier

All CPU-s figures are for the 48-chapter book with the Rust host.

| # | option | est. gain (whole run) | cost | determinism / four-target parity / wasm |
|---|---|---|---|---|
| 1 | **Typed computed style with style sharing** instead of the 116-slot text table (HK.6's shape), plus one cascade pass | 3.69 to ~2.85 s (**1.3x**) | large: HK.5/HK.6 work, every `ut-*` reader | in kin, so parity holds by construction; wasm fine; bytes unchanged if the values are equal |
| 2 | **Text pass: word-shape cache, LTR/Latin-1 fast paths, one break pass, no replays** | ~1.3 to ~0.3 s (**~1.5x** on top of 1) | large; the cache key must carry everything shaping reads (face, size, features, script, language, the word's context) | deterministic if keyed exactly; parity in kin |
| 3 | **`TJ` runs instead of a `Tm` per glyph, and a cheaper matcher** (chain depth 4-8, or miniz-1's scheme), optionally a "no compression" medium switch | emit 1.05 to ~0.25 s (**1.25x**); PDF about 6x smaller | small to medium: `pdfdl`/`dlbuild` | **output bytes change** (identity and driver expectations re-baselined); deterministic as long as the parameters are fixed; all in kin |
| 4 | **Linearize `rd-push-band-digests` and `rd-tokens`** | 192 ch: 17.2 to ~15.0 s (**1.15x**); 48 ch: 1.04x | **small, byte-identical** | none |
| 5 | **Rounds to 1-2** where no band depends on a page break: only round 2 re-breaks paragraphs beside floats; P6c step 2 breaks inside layout | ~1.1x | medium to large (fixpoint.md §6) | SPEC §2.2.1's rule unchanged |
| 6 | **kin codegen K1-K6** | **1.15-1.2x** across everything, Go included | kin-side, medium | K3 must stay checked (no UB); K5 is build-only |
| 7 | Caches kept across documents (parsed UA sheet, faces, shape cache) | ~0 on books; small-document fixed cost only (the 2-page doc is 9 ms all-in) | small | a cache must not change bytes; keyed caches only |
| 8 | Per-page parallel emit / per-chapter layout (`Task`, SPEC §6) | **0 on CPU-s** (slightly negative); 4-8x on wall-clock | medium | serial and parallel byte compare already specified; wasm stays serial |

**Combined, realistic:** 1 x 2 x 3 x 4/5 x 6 is about 3.7 s to ~0.55 s, **6-7x
today**. That is ~790 nome pages per CPU-s, or **~2x Chrome per document**.
The optimistic ceiling is ~0.3 s, **~4x Chrome**. Neither is 10x. The gap to
10x (0.12 s) is not in any one stage: it requires *every* stage at or below
the best published engines' floor at the same time, on a bigger page count.

## 6. What nome could credibly be, and a staged plan with checkpoints

**The claim nome can make:** a deterministic, embeddable (wasm/C/four
languages) HTML-to-PDF engine that is **~10x Chrome per CPU-second on short
documents today** (invoices, letters, receipts: the bulk of a PDF service's
jobs) and **~2x (ceiling ~4x) Chrome per CPU-second on books**. On a desktop
it can also be ~10x Chrome's **wall-clock** on books, through option 8. It
needs no browser process. That is a wide margin where a PDF service spends its CPU. It is not
a 10x margin on 400-page books.

The plan. Every checkpoint is measured with `bench/path10x/stages.sh` and
`chromefull.mjs`, interleaved, by documents per CPU-second.

1. **S-A, byte-identical (days).** Option 4, then K5 and K4 where they are
   host-only. *Checkpoint: Rust at 192 chapters within 5% of 48 chapters per
   page; 48 chapters at ≤3.4 CPU-s.*
2. **S-B, emit (1-2 weeks, bytes change once).** Option 3. *Checkpoint: emit
   ≤10% of the run; content streams ≤20 B a glyph; 48 chapters at ≤2.9 s.*
3. **S-C, style (HK.6).** Option 1, with an element-range cascade API that
   writes typed arenas. *Checkpoint: computed style and cascade together
   ≤5% of the run; 48 chapters at ≤2.0 s.*
4. **S-D, text pass.** Option 2, then option 5. *Checkpoint: text pass ≤250 ns
   a code point all-in; 48 chapters at ≤0.8 s (≥1.5x Chrome per document).*
5. **S-E, kin K1-K3, K6.** *Checkpoint: Go within 1.3x of Rust; 48 chapters at
   ≤0.6 s Rust (≈2x Chrome).*
6. **Then decide** whether option 8 (wall-clock) is the headline. Past S-E,
   per-CPU-second gains come from tuning individual stages toward the
   HarfBuzz-and-ICU floor, at 1.1-1.3x a step.

**A stop rule worth adopting:** if S-D lands above 1.0 s for 48 chapters,
stop chasing CPU-seconds and make option 8 and the small-document story the
product claim.

## 7. Method notes

- **Thread CPU** comes from `clock_gettime(CLOCK_THREAD_CPUTIME_ID)` around
  each public stage of a fresh `Engine`/`Document` in one process
  (`stages.rs`). This excludes process start and the driver's SPEC 9.1
  integer printing. That printing is ~0.1 s at 48 chapters, about 3%.
- **Timers** wrap named generated functions in a scratch copy (rename to
  `__t`, wrapper accumulates thread CPU). Counters and timers are not
  committed, because they are copies of `gen/`.
- **Profiles** come from macOS `sample` at 1 ms. Inclusive shares are
  computed from its call tree. Shares agree with the timers within a few
  percent where both exist.
- **Chrome** is 155.0.8059.80, headless, kept warm over CDP. CPU is the
  process tree's `ps` TIME delta, so the small-document rows carry 10 ms
  resolution.
- **Scripts in `bench/path10x/`:** `stages.sh` (per-stage CPU, Rust),
  `deflate.sh` with `deflate/` (generated against hand-written against
  miniz, identity asserted), `chromefull.mjs` (Chrome full-job CPU). None of
  them is a gate.

## 8. Progress against the checkpoints

Measured after each step with the stages harness (`bench/path10x/stages.rs`,
Rust thread CPU, built with the driver's release flags) interleaved round by
round with Chrome's full job (`chromefull.mjs`, whole-tree CPU over CDP), on
the same sitting; medians. "nome/Chrome" is documents per CPU-second, nome's
over Chrome's (above 1 is nome ahead). Small documents: 200 invoices and
letters (`smalldoc.py`), the one-process Rust harness, against Chrome's full
job from `smalldocs.sh` in the same sitting.

| step | 12 ch CPU-s | 48 ch CPU-s | 192 ch CPU-s | 48 ch pages/CPU-s | nome/Chrome 12 / 48 / 192 | small docs/CPU-s (x Chrome) | checkpoint |
|---|---:|---:|---:|---:|---|---:|---|
| before S-A's K4/K5 (`1a7dc880`, D1089) | 0.841 | 3.421 | 14.245 | 126.6 | 0.44 / 0.32 / 0.41 | 122.1 (9.8x) | |
| **S-A done** (D1090: scratch pool, one codegen unit) | 0.784 | **3.236** | 13.499 | 133.8 | 0.47 / 0.34 / 0.43 | 127.4 (10.3x) | **met**: 48 ch ≤3.4 s; 192 ch 4.3% above 48 per page (≤5%) |
| style sharing (D1091; the plan's S-C, taken first) -- before / after, one sitting | 0.821 / 0.705 | 3.357 / **2.894** | 13.883 / 12.101 | 129.0 / 149.6 | 0.54 / 0.33 / 0.43 to 0.62 / 0.39 / 0.49 | 119.9 / 129.1 (10.4x) | S-C's (≤2.0 s) not yet met |
| a colour parsed once a text (D1092) -- same sitting, D1091's binary before | 0.705 / 0.681 | 2.894 / **2.796** | 12.101 / 11.543 | 149.6 / 154.9 | 0.62 / 0.39 / 0.49 to 0.65 / 0.40 / 0.52 | 129.1 / 131.2 (10.6x) | S-C's not yet met |
| S-C: background layers read in kin (D1095) -- one sitting, D1094's binary before | 0.653 / 0.641 | 2.692 / **2.638** | 11.370 / 11.043 | 160.8 / 164.1 | 0.55 / 0.41 / 0.50 to 0.56 / 0.41 / 0.52 | 142.2 / 142.6 (11.6x) | S-C's not yet met |
| S-D: the word cache (D1097) -- one sitting, D1096's binary before | 0.660 / 0.589 | 2.680 / **2.363** | 11.254 / 10.007 | 161.6 / 183.2 | 0.58 / 0.42 / 0.53 to 0.65 / 0.48 / 0.60 | 144.8 / 141.1 (11.4x) | S-D's not yet met: text pass ~760 ns a code point (bar 250) |
| S-D: fast paths, one fit, no per-line-and-box repeats (D1098) -- one sitting, D1097's binary before | 0.561 / 0.492 | 2.397 / **2.104** | 10.012 / 8.863 | 180.6 / 205.8 | 0.64 / 0.48 / 0.60 to 0.73 / 0.55 / 0.68 | 146.9 / 151.1 (12.2x) | S-D's not yet met: text pass ~490 ns a code point (bar 250) |
| S-B: `TJ` segments (D1099) -- one sitting, D1098's binary before | 0.494 / 0.380 | 2.081 / **1.628** | 8.866 / 7.067 | 208.1 / 266.0 | 0.71 / 0.55 / 0.66 to 0.92 / 0.70 / 0.83 | 144.3 / 151.6 (12.2x) | S-B's: ≤20 B a glyph **met** (16.9), ≤2.9 s **met**; emit ≤10% not yet (23%) |
| S-B: the cheaper matcher (D1100) -- one sitting, D1099's binary before | 0.378 / 0.372 | 1.614 / **1.577** | 7.077 / 6.788 | 268.3 / 274.6 | 0.98 / 0.72 / 0.85 to 0.99 / 0.74 / 0.88 | 146.3 / 155.3 (12.5x) | S-B's emit ≤10% **out of reach from the writer** (23%; see below) |
| depth back to 32 (D1101, the owner's call: the smaller PDF) -- one sitting, D1100's binary before | 0.358 / 0.366 | 1.515 / **1.552** | 6.517 / 6.665 | 285.8 / 279.0 | 1.23 / 0.75 / 0.87 to 1.20 / 0.73 / 0.85 | 166.4 / 158.1 (12.7x) | the hashing, pricing and table speedups kept; 48 ch +2.4%, PDF 3.32 to 2.96 MB |
| S-D: the first pass cut (D1103) -- one sitting, D1102's binary before | 0.379 / 0.363 | 1.626 / **1.548** | 6.930 / 6.543 | 266.3 / 279.7 | 1.37 / 0.74 / 0.87 to 1.43 / 0.78 / 0.93 | 155.7 / 155.3 (12.5x) | S-D's text-pass bar **met for the first pass**: ~294 to ~214 ns a code point (≤250); 48 ch ≤0.8 s not |
| S-C: the cascade's loop in kin (D1104, HK.6) -- one sitting, D1103's binary before | 0.359 / 0.317 | 1.508 / **1.340** | 6.601 / 5.825 | 287.1 / 323.1 | 1.20 / 0.80 / 0.90 to 1.36 / 0.90 / 1.02 | 160.1 / 174.1 (14.0x) | S-C's not yet met: the cascade ~13.5% of the run (bar: style ≤5%) |
| S-C: rule buckets and integer keys (D1105, CP S1/S2) -- one sitting, D1104's binary before | 0.305 / 0.294 | 1.329 / **1.283** | 5.869 / 5.736 | 325.8 / 337.5 | 1.77 / 0.81 / 1.01 to 1.84 / 0.84 / 1.03 | 171.8 / 176.0 (14.2x) | the expand stage 0.124 to 0.088 s; S-C's ≤5% style share needs the computed-text fill (HK.6's next slices) |
| S-C: substitution and the computed value in kin (D1106, HK.6) -- one sitting, D1105's binary before | 0.294 / 0.290 | 1.271 / **1.264** | 5.649 / 5.550 | 340.7 / 342.6 | 1.91 / 0.90 / 1.02 to 1.93 / 0.90 / 1.04 | 176.6 / 183.5 (14.8x) | host-shrinking more than speed: the fill's cost is style sharing's classing and `nome.usedlen`, not the substitution |
| `@page`'s geometry in kin (D1107, HK.6) -- one sitting, D1106's binary before | 0.304 / 0.299 | 1.284 / **1.297** | 5.597 / 5.610 | 337.2 / 333.8 | 1.68 / 0.90 / 1.06 to 1.71 / 0.89 / 1.06 | 173.2 / 175.1 (14.1x) | neutral (noise): a host-shrinking slice |
| kept matches replayed by the resolve phase's re-cascade (D1108, CP S4) -- one sitting at load 6-48, D1107's binary before | 0.398 / 0.395 | 1.785 / **1.708** | 6.710 / 6.986 | 242.6 / 253.5 | under load: not comparable | 153.0 / 150.9 | inline-sheet books do not re-cascade; a linked author sheet's resolve stage 0.09-0.11 to 0.03 s |
| the kept-match stamp's cheaper hash (D1109; D1108 with it) -- one sitting at load 4-6, D1107's binary before | 0.294 / 0.291 | 1.302 / **1.286** | 5.724 / 5.735 | 332.6 / 336.7 | 1.74 / 0.89 / 1.04 to 1.75 / 0.90 / 1.04 | 179.5 / 186.8 (15.1x) | a linked author sheet's 48-chapter book 1.328 to 1.266 s (resolve 0.078 to 0.026 s) |
| the page-margin boxes drawn (D1110) -- no work for a document without one; one sitting at load 4-5, D1109's binary before | -- | Go `bench-doc 48` totals 2.130, 2.119 / 2.118, 2.139 s (noise) | -- | -- | not re-measured | 182.0 / 181.0 (median of 7, noise) | correctness slice; a document with margin boxes pays one small layout after the loop |
| running elements, named strings, page references (D1111-D1113) -- one sitting at load 3-5, HEAD's binary before | -- | Go `bench-doc 48` medians of five 2.173 / 2.173 s | -- | -- | not re-measured | 177.4 / 177.6 (median of 7) | the `string-set` slot and the placeholder scan cost nothing measurable |

**S-C's whole-run bar (48 chapters ≤2.0 s) is out of reach from style work
alone while S-B is not done** (measured after D1095, `sample` at 1 ms, Rust,
48 chapters, inclusive shares): the host's `cascade_as` (element, resolve and
pseudo-element passes) is ~10% of the run, the table fill (`used`) ~2%,
`kw-index` keyword decoding ~3% and by-name `value` reads ~2% -- about 0.4 s
of 2.64 s together. Removing ALL of it leaves ~2.2 s. The text pass
(`tp-paragraph`, ~33%) and emission's deflate (`dz-zlib`, ~19%) are where
the rest is; the plan put S-B's ~0.8 s ahead of this checkpoint, and it was
taken second. S-C's own bar -- computed style and cascade ≤5% of the run --
still stands, and needs the cascade itself in kin (HK.6: one match an
element reused by the pseudo-element and resolve passes) more than typed
keyword fields (the ~3%).

Rows from D1095 on label the style stage S-C, the plan's own letter
(D1091 and D1092 were committed as "S-B: style"). D1095's "before" (2.692 s)
is below D1092's "after" (2.796 s) with no hot-path change between them
(D1093 and D1094 touch a gate script and the outline): that is the sitting.

**S-D's first step, the word cache (D1097).** Shaping was ~12% of the run
(`sh-shape-native`, inclusive) and is now ~1.5%: a run is cut in front of each
run of spaces after a word and each unit shaped once a document, where
`sh-cut-free` proves no lookup of the plan reaches across the space (pair
kerning against the space is allowed and put back exactly: the unit is shaped
with a trailing space whose row is dropped, and that space's unsafe flag is
carried over). The text pass (`tp-text-pass-inc`, inclusive `sample` share
times the run) went from ~1.15 s to ~0.83 s at 48 chapters, ~1,056 to ~760 ns
a code point over 1.09M. What leads it now (`sample` with the text modules'
inlining off): the glyph-run rows (`tp-para-runs`, ~15% of the pass, half of
it `sh-slice-first`/`-last` scanning the paragraph's whole buffer once a line
and box), UAX #14 (`ln-index`, ~13%), UAX #9 for all-left-to-right text
(`pa-bidi-levels-inline`, ~11%), the per-pass line metrics
(`tf-line-metrics`, ~10%) and the script itemizer (`sc-runs`, ~8%).
Chrome in this sitting (load 4-7): 0.380 / 1.130 / 5.97 CPU-s and 12.7 small
documents per CPU-second.

**The fast paths (D1098)** take each of those where its answer is proven
for the input: UAX #9 is not run for a paragraph with nothing right-to-left
in it and no `unicode-bidi` that adds a control, the itemizer not for an
all-ASCII paragraph, UAX #14's rule chain not between two ASCII letters; the
plain fit not where the bands or `hyphens` break the paragraph anyway; and
three loops that redid per line AND box what is per line (the slice scan,
the line tops) or per element (the line metrics) now do it once. The text
pass is ~0.54 s of 2.03 s at 48 chapters, ~490 ns a code point, 26% of the
run -- now level with deflate (`dz-zlib`, also ~26%). What is left of it is
spread thin: the glyph-run rows and the line boxes they ask for (~20% of the
pass), the per-pass line metrics (~9%), the paragraph's own walks (gather,
faces, spacing, ~15%), and the pass's per-box setup (~15% outside any
paragraph). The checkpoint's ≤250 ns needs the 8 passes cut (option 5, the
rounds): a replayed paragraph still costs its row copies and the pass its
per-box loops, eight times. Chrome in this sitting (load 5-7): 0.360 / 1.160
/ 5.98 CPU-s; 10.9 small documents per CPU-second.

**S-B's first step, `TJ` segments (D1099).** A run is cut into segments,
each `1 0 0 1 x y Tm` (its first glyph's own matrix, byte for byte) and one
`TJ` array; a glyph joins when it shares the baseline, the glyph before it
has a known `/W` width, and it is not on a quarter pixel. Inside a segment
the number between two strings moves the reader's pen (`/W` width less the
number, in thousandths of the size) to nome's x, rounded in millionths of
the size against the exact offset, so the error is one rounding and never a
sum. The quarter-pixel rule is what makes rasters identical: a reader's pen
is summed in floating point, and a glyph exactly on a rasteriser's
quarter-pixel bin edge (at 72-600 dpi, the x's that are multiples of 16
units) fell either side of it when anything but its own `Tm` placed it --
6-10 of the render document's 10 pages differed by a glyph at 96 dpi until
those glyphs kept their matrix; none does now, at any of six resolutions.
Content streams at 48 chapters went from 43.8 MB (47.2 B a glyph) to 15.7
MB (16.9 B); the plan's 5.2x was a rewrite with an adjustment a WORD, and
nome's per-glyph advances are rounded to layout units, so nearly every
glyph carries a small number (`0.323`, `-0.328`) -- that, the four hex
digits and the segment restarts (about one in ten glyphs) are the 16.9.
Deflate went 0.62 to ~0.23 s on the smaller input, the PDF 8.46 to 2.96 MB.
Emit (0.382 s of 1.628 s, `sample`, inclusive): deflate ~42%, the paint
inputs ~27%, `pd-ops` ~10%. Chrome in this sitting (load 5-7): 0.350 /
1.140 / 5.83 CPU-s.

**S-B's second step, the cheaper matcher (D1100).** Measured before
choosing: on the content streams D1099 writes, kin's deflate spent its time
hashing every position twice, pricing the tokens in a walk of their own and
writing codes a bit-reversal at a time -- not walking chains. Depth alone
(32 to 8) bought ~15% of the deflate for +14% compressed size, and depth 4
or 1 nothing more. So the position's hash is rolled and kept, the price is
summed as the tokens are found, and codes come from two reversed tables
(all byte-identical at depth 32, checked so), and then the depth went to
8, the plan's range. 48 chapters: 1.614 to 1.577 s; the PDF 2.96 to 3.32 MB.
**S-B's emit ≤10% bar is not reachable from the PDF writer**: emit is 0.355
s of 1.577 (23%), and of it deflate is now under half -- the paint inputs
(`ep-paint-inputs`, ~0.1 s) and `pd-ops`' page walk are as much again, and
they are display-list work, not the writer's. The other two S-B bars are
met (16.9 B a glyph; 1.577 s against 2.9). Chrome in this sitting (load
4-6): 0.370 / 1.160 / 6.00 CPU-s; its small-document arm was not
re-measured (load 80-90 from another process at the time), so the 12.5x
uses D1098's 12.4.

**The depth back to 32 (D1101).** The owner's call on D1100: 14% larger
PDFs were not worth ~2% of the run. `dz-depth` is 32 again; the rolled hash,
the price kept as tokens are found and the reversed-code tables stay, and
since they are byte-identical at depth 32 every PDF is D1099's byte for byte
again (checked on 58 documents with a D1099 Go driver; decompressed streams
equal to D1100's; four hosts byte-equal). 48 chapters 1.515 to 1.552 s in
one sitting (load 5-6); the PDF 3.32 to 2.96 MB. Chrome in this sitting:
0.440 / 1.130 / 5.67 CPU-s; its small-document arm not re-measured (12.4
used).

**Option 5 (the rounds) cannot reach S-D's checkpoint, measured before
starting it (D1102).** A round census (an instrumented copy of
`pj-project`'s generated Rust, after D1101; paragraphs whose bands the next
round reads differently from the last):

| book | runs | paragraphs whose bands move, by round | cycling (pinned) |
|---|---:|---|---:|
| 12 ch | 6 (+1 pushed) | 109 / 30 / 7 / 4 / 4 / 0 | 4 |
| 48 ch | 7 (+1) | 375 / 100 / 27 / 8 / 6 / 6 / 0 | 6 |
| 192 ch | 7 (+1) | 1412 / 426 / 60 / 12 / 9 / 9 / 0 | 9 |

What forces each round: the first banding (round 1); then the knock-on
(rounds 2-3), a narrowed paragraph's new height moving the next paragraph
against the same float and moving page breaks; then D1066's self-break class
(rounds 4-6): a handful of paragraphs whose bands depend on where they
themselves break across a page, a period-2 cycle the rule needs two rounds to
see and a third to settle after the pins. Nothing else feeds a round today --
forced breaks already propagate (D1068), so the chapters are independent, and
nothing reads a page number (no counters, running heads or page references
cross rounds yet).

What a round past the first costs at 48 chapters: `rd-break` ~0.020 s, the
bands ~0.002 s and the incremental text pass ~0.022-0.054 s (a replay still
visits every paragraph: it re-widens every row, re-measures the line metrics
and copies each paragraph's rows back) -- **~0.27 s for all six, ~17% of the
run.** The floor, measured: the same build stopped after its FIRST round
(unbanded text, wrong output, a bound only) runs 48 chapters in 1.32-1.40 s
against 1.66-1.69 s for the full loop. So even a loop of ONE round leaves 48
chapters at ~1.3 s against S-D's ≤0.8 s, and the text pass at its first
pass's 0.347 s -- ~320 ns a code point against the ≤250 bar. Breaking text
inside layout (the browser's order, `fixpoint.md` §6 step 2) would remove the
knock-on rounds but not the cycle's three, so its realistic yield is 7 runs
to ~4: ~0.13 s, ~8%. **The S-D checkpoint needs the first text pass itself
cut (~0.35 s at 48 chapters, the rest of option 2), not the rounds;** option
5 was the plan's ~1.1x and measures as at most ~1.2x.

**S-D's first pass, cut (D1103).** Measured first, with cntvct timers
around named functions of an instrumented copy of the generated Rust
(outermost call only; the first pass kept apart from the replays -- D1084
found `pprof`'s per-line attribution misleading), 48 chapters: of ~337 ms,
the glyph-run rows were 96 ms -- every text box walked EVERY line, building
the line's boxes again for its baseline (`pa-box-baseline-of`, 101,698
calls) and each line's slice found by two scans of the whole buffer -- then
shaping's double copy of a word's rows (38 ms: out of the cache into the
run, out of the run into the paragraph), per-character coverage through the
cmap (25 ms), the gather (23), the per-pass line metrics (21), UAX #14's
index (20) and the bidi class looked up for every character (16). Five
changes take the first five: each line's owners, slices, height and
baselines once a line, a box skipping the lines it owns nothing on; ASCII
coverage kept per face in the face memo; a unit's rows copied once,
straight into the paragraph; nought not scaled; no class lookup below
U+0590. Byte-identical by proof and by check (358 documents, the corpus,
the render document, books 3..192, four hosts). **The first text pass went
320.7 to 232.7 ms at 48 chapters -- ~294 to ~214 ns a code point over the
book's 1.09M, 341 to 248 over the 939k code points the pass itself gathers
-- so S-D's ≤250 ns bar is met for the first pass** (12 chapters 80.7 to
58.9 ms, 192 chapters 1,296 to 937 ms, the same ~27%). The whole run moved
less (1.626 to 1.548 s): the first pass is ~15% of it now, and what is left
of the pass is spread thin -- the gather and white space (~25 ms), the line
metrics (~21), UAX #14's index (~20), the glyph walks (~17), the line
tables (~14). Chrome in this sitting (load 5-7): 0.520 / 1.210 / 6.050
CPU-s; its small-document arm not re-measured (12.4 used).

**S-C: the cascade's loop in kin (D1104, HK.6).** The four hosts' `cascadeAs`
is `nome.cascadeloop` now: the host hands each sheet in with one call, every
element is matched ONCE for the element and every pseudo-element (track CP's
S4 -- the `::before`, `::after` and `::marker` passes each walked every sheet
again), and the winners are found per property group (S3) rather than by a
walk of every candidate for every declared property. Byte-identical (358
documents, both stages, the books, the small documents, four hosts). 12
chapters 0.359 to 0.317 s, 48 chapters 1.508 to 1.340 s, 192 chapters 6.601
to 5.825 s -- **192 chapters is level with Chrome per document for the first
time (1.02)**. The cascade is still ~13.5% of the 48-chapter run (`sample`,
`Engine::cascade` inclusive): ~39% of it `match_from`, most of the rest the
walk of every rule of every sheet for every element -- which S1's buckets
remove. Chrome in this sitting (load 5-9): 0.430 / 1.210 / 5.920 CPU-s; its
small-document arm not re-measured (12.4 used).

**S-C: rule buckets and integer keys (D1105, track CP's S1 and S2).** Each
sheet's selector members are bucketed by their subject's `#id`, `.class` or
type (the D1084 alternatives for a typed `:where()`), keyed by an integer of
the text the match compares, and an element merges only the buckets its own
keys reach, in the full walk's order. The expand stage (parse and the element
cascade) went 0.124 to 0.088 s at 48 chapters (D1103's was 0.197 s, and its
resolve stage's 0.116 s of pseudo-element passes is 0.025 s since D1104). The
whole run moved 3.5%: what is left of style is the computed-text table's fill
and the by-name `value` reads, which are HK.6's next slices, not the cascade.
Chrome in this sitting (load 5-9): 0.540 (noisy) / 1.080 / 5.920 CPU-s.

**S-C: substitution and the computed value in kin (D1106, HK.6).** Every
declaration's text is kept as its sheet is handed in, and `nome.substitute`
does the `var()` surgery over HK.0's new `Bytes`; the four hosts' resolvers
and the computed-text table's fill loop are gone. Byte-identical, and 514,902
values agree with the Go resolver in `bb computed`. The run moved little (48
chapters 1.271 to 1.264 s; small documents +4%): what the fill costs is style
sharing's classing (`sy-fill`) and `nome.usedlen`'s per-node lengths, not the
substitution. Chrome in this sitting (load 2-5): 0.560 (noisy) / 1.140 /
5.770 CPU-s.

Chrome in the S-A sitting: 0.370 / 1.100 / 5.86 CPU-s at 12 / 48 / 192
chapters; 12.1 small documents per CPU-second. In the D1091 sitting (load
6-10): 0.440 / 1.120 / 5.95. In D1095's (load 3-5): 0.360 / 1.090 / 5.73,
and 12.3 small documents per CPU-second (`smalldocs.sh 200`). Rows that say "before / after" were measured
in one interleaved sitting, the before binary rebuilt from the previous
commit; compare across rows with care.


## 9. Tagged PDF correctness workload (D1117–D1120)

Measured 2026-10-20 against a preserved pre-change `28d0c465` driver and Go
API harness. Default output remains untagged; `pdf-ua: yes` (port environment
`NOME_SETTING_PROFILE_UA=1`) or PDF/A level `a` requests structure. Tagging
keeps D1099's line-level TJ segments: owner BDC/EMC surrounds the existing
runs, with page MCIDs and separate opacity-form stream scopes.

The primary comparison below is **whole-process user+system CPU**, measured
with `getrusage(RUSAGE_CHILDREN)`, not the driver's integer printing. Five
samples per mode follow one warm-up round, in rotating before/plain/tagged
order. The book is `benchbook.py 48` (433 pages); small documents are 200
invoices/letters from `smalldoc.py`, back to back in one Go process (394 pages).
Both current modes use the same final binary; only the profile environment
changes. Min/median, seconds:

| workload / mode | CPU min / median | wall min / median |
|---|---:|---:|
| 48 chapters, before `28d0c465` | 2.3832 / 2.3876 | 2.3278 / 2.3423 |
| 48 chapters, current untagged | 2.3642 / 2.3910 | 2.3069 / 2.3316 |
| 48 chapters, current tagged | 2.4501 / 2.4900 | 2.3932 / 2.4339 |
| 200 small documents, before `28d0c465` | 2.3997 / 2.4874 | 2.1568 / 2.2093 |
| 200 small documents, current untagged | 2.2754 / 2.3138 | 2.0296 / 2.0630 |
| 200 small documents, current tagged | 2.2759 / 2.3291 | 2.0577 / 2.0675 |

Untagged book CPU is +0.1% at the median and −0.8% at the minimum: noise,
with no measurable regression. Untagged small-document median CPU is −7.0%.
Tagging costs **4.1% book CPU** and **0.7% small-document CPU** at the median.
Book PDF size is 2,964,711 → 14,267,396 bytes (+381.2%); the 200 small PDFs
sum to 4,654,925 → 7,597,416 bytes (+63.2%). The uncompressed logical tree,
MCR/OBJR dictionaries and UTF-16 ActualText are part of that space cost.

The requested scripts were also run directly in both modes:

- `bb bench-doc 48 3`: best total/emit wall time was 7114.7/1300.2 ms
  untagged and 2239.9/657.3 ms tagged. The load fell sharply between these
  runs, so these wall times are recorded, not used to infer a speedup.
  CPU profiles sampled 6.55/6.40 CPU seconds over the three renders.
- `bench/path10x/smalldocs.sh 200`: Rust one-process CPU 1.1626/1.1659 s;
  Go whole-process CPU 2.240/2.480 s, untagged/tagged. Chrome's full-job CPU
  was 15.760/16.270 s (80 ms median in both). Load averages moved from
  151.79 at the first per-document arm to 14.45 at the last. Per-process
  nome times have 10 ms resolution and often round below one tick,
  particularly Rust; use the one-process and interleaved CPU measurements.

Compatibility is exact, not a timing inference: **568 untagged PDFs**
(all tracked HTML/render fixtures, books 3/6/12/24/48/96/192 and 200 small
documents) match the pre-change driver byte for byte. Tagged invoice,
report and semantic fixtures agree in Go, Rust, Java and C#.

Validation uses qpdf 12.4.2 `--check` and `kin/scripts/tagged.py`, an
independent qpdf-JSON graph/decoded-stream checker. It checks parent links,
standard roles and list/table child types, page/form ParentTree↔MCID
inverses, complete painting coverage, artifact pagination subtypes, and
OBJR/StructParent/source-page consistency for every link annotation.
`--complete` additionally checks author language and Figure alternatives;
`--structure` checks all structural/paint obligations on the unchanged
benchmark book, whose caption-only figures have no authored alternatives.
The 48-chapter book passes with 51,851 elements, 34,584 MCIDs, 11,177
artifacts and 1,392 OBJRs. Four small documents also pass complete checks.
veraPDF is unavailable; no validation profiles were fetched under the
licensing restriction recorded in P6.7. This does not certify full PDF/UA:
XMP/OutputIntent and the remaining metadata/profile enforcement stay open.


## 10. Compressed tagged structure storage (D1121)

The D1120 433-page book has 51,851 StructElem objects. Their indirect-object
wrappers and dictionaries occupy **9,697,158 bytes**, including **3,855,916
bytes** of ActualText hexadecimal payload. Page painting already uses Flate;
per-line BDC/EMC spelling is not the main cause of the 381% expansion.

Kin now preserves those object numbers and packs the structure root,
ParentTree and elements into Flate-compressed ObjStm batches of at most 200,
then writes a compressed cross-reference stream with type-2 entries. There
are no shared mutable dictionaries or host decisions. Untagged output takes
its original table/trailer path. Adopting object streams for untagged output
is a separate proposal, not part of this change.

| Workload | Untagged bytes | D1120 tagged bytes | Packed tagged bytes |
| --- | ---: | ---: | ---: |
| 48 chapters, 433 pages | 2,964,711 | 14,267,396 | 5,103,150 |
| 200 small documents, 394 pages | 4,654,925 | 7,597,416 | 5,319,498 |

Book tagging overhead falls from 381.2% to **72.1%**; small-document overhead
falls from 63.2% to **14.3%**. Tagged files shrink **64.2% / 30.0%**.

Five rotating, interleaved samples after a warm-up round, measured with
`getrusage(RUSAGE_CHILDREN)` around the native Go API benchmark executables
(no integer PDF serialization, no CPU profiler). Each small-document sample
renders 200 distinct inputs in one process. Old and new binaries use the
same source inputs and font resolver. CPU seconds, minimum / median:

| Workload | D1120 tagged | Current untagged | Packed tagged |
| --- | ---: | ---: | ---: |
| 48 chapters | 2.4640 / 2.4926 | 2.3663 / 2.4291 | 2.7303 / 2.7709 |
| 200 small documents | 2.3541 / 2.4869 | 2.3502 / 2.4173 | 2.4339 / 2.4795 |

Compression trades book CPU for disk space: **+11.2% median CPU against the
old tagged writer**, +14.1% against current untagged. Small-document CPU is
−0.3% against the old tagged writer, +2.6% against current untagged. The
packing pass currently copies the uncompressed structure suffix into a
scratch arena before replacing it; a future direct batched writer can avoid
that transient memory. It is not a claim of a CPU speedup.

The full book passes qpdf `--check` and the independent decoded graph/paint
checker with the same 51,851 elements, 34,584 MCIDs, 11,177 artifacts and
1,392 annotation OBJRs. Invoice, report and the semantic fixture agree in all
four hosts. No host source changed.

All **568 untagged PDFs** match the pre-change D1120 driver byte for byte.
Direct `bb bench-doc 48 3` runs produced 2,964,711 / 5,103,150 bytes; best
total/emit wall times were 6157.0/949.9 ms plain and 2496.7/927.3 ms tagged.
Load changed substantially, so the interleaved CPU table above is the
performance evidence, not these script wall-clock times.


## 11. Profile writer obligations and final tagged overhead (D1122)

The profile writer now supplies XMP/Info agreement, authored dates and a
licensed sRGB OutputIntent for PDF/A-2/3, plus the PDF/UA identifier, title
preference and tab order. Missing dates stay absent. The 3024-byte unmodified
ICC profile and its SHA-256/redistribution terms are under `test/icc/`;
[ICC profile terms](https://registry.color.org/profile-library/) explicitly
permit embedding and redistribution.

The benchmark generator now labels each caption-only Figure with its existing
caption, consuming no additional random words and changing no visible text.
This allows the unchanged visual book to pass complete profile checks, rather
than using the old structure-only check. The default PDF still has exactly
2,964,711 bytes. All **570 compatibility cases** (568 original corpus,
render/book/small cases plus both current metadata-bearing invoice/report
inputs) match the D1120 unprofiled driver byte for byte.

Five rotating, interleaved samples after a warm-up round use native Go API
executables, no integer PDF formatting and no profiler. The baseline is the
D1121 executable; all modes receive the same labelled book or the same 200
small documents. CPU is `getrusage(RUSAGE_CHILDREN)` user+system seconds,
minimum / median. Concurrent machine load varied substantially.

| Mode | Book bytes (433 pages) | Book CPU s min / median | 200 small PDF bytes (394 pages) | Small CPU s min / median |
| --- | ---: | ---: | ---: | ---: |
| D1121 unprofiled baseline | 2,964,711 | 2.4583 / 2.5500 | 4,654,925 | 2.7238 / 3.2358 |
| Current unprofiled | 2,964,711 | 2.3311 / 2.4986 | 4,654,925 | 2.6373 / 3.1320 |
| PDF/UA-1 tagged | 5,109,425 | 2.8394 / 2.9418 | 5,522,828 | 3.3146 / 3.4637 |
| PDF/A-2a | 5,116,110 | 2.8319 / 2.9605 | 6,106,636 | 3.2139 / 3.3651 |
| PDF/A-2b | 2,936,636 | 2.5484 / 2.5826 | 5,418,438 | 2.9222 / 3.3071 |

There is no measured default regression: current unprofiled CPU is lower at
both minimum and median (median −2.0% book / −3.2% small), consistent with
load noise. Relative to current unprofiled median CPU, tagged costs
**17.7% / 10.6%**, PDF/A-2a **18.5% / 7.4%**, PDF/A-2b **3.4% / 5.6%**.
These are observations on a loaded machine, not a ranking between profiles.
The final tagged book remains **64.2% smaller** than D1120's 14,267,396-byte
file; small tagged PDFs are **27.3% smaller** than its 7,597,416-byte total.
Tagged size overhead against unprofiled is now **72.3% book / 18.6% small**.
The isolated compression comparison with identical pre-profile inputs remains
section 10. PDF/A-2b uses a compressed cross-reference stream and is slightly
smaller on the many-object book despite its metadata/ICC. Unprofiled output
keeps its original cross-reference table and bytes.

The 48-chapter book is byte-identical across **Go, Rust, Java and C# in all
four current modes** above. qpdf and the independent checker pass the book's
51,851 elements, 34,584 MCIDs, 11,177 artifacts and 1,392 OBJRs, now with
complete language/Figure alternatives. Four small inputs (0, 1, 42, 199)
pass complete checks in both tagged and PDF/A-2a modes. A supplied year-0001
creation date also passes XMP/Info agreement, retaining its four-digit year.
Eight in-memory corruption checks are rejected independently: malformed XML,
Info mismatch, language mismatch, ICC signature, missing font program,
encryption, missing OutputIntent and a missing mapping for a drawn CID.

PDF/A-1 remains a named refusal: the existing font subset writer lacks its
CIDSet inventory. Transparency is independently refused by its existing rule.
PDF/A-2/3 make CIDSet optional; see
[PDF Association TechNote 0010, A016](https://pdfa.org/wp-content/uploads/2017/07/TechNote0010.pdf).
Homebrew now advertises veraPDF CLI 1.30.3 with GPL/MPL application licensing,
but the separate validation-profile repository still has no clear license;
only formula metadata was inspected and no validator/profile bundle fetched.
[Formula](https://formulae.brew.sh/formula/verapdf),
[profiles](https://github.com/veraPDF/veraPDF-validation-profiles).
Full certification, remaining standard rules and human accessibility review
remain open.

The direct small-document script exposed two harness limits while collecting
these measurements: per-process CPU can round every Rust document to zero,
and closing a Chrome target through its own WebSocket can lose the reply
and leave an unresolved await. The script now reports below-resolution CPU,
closes targets through Chrome's HTTP endpoint after the measured window, and
cleans up its own browser on exit. The C# driver harness also catches named
profile argument refusals and returns exit 1 instead of leaving them unhandled.


Both requested scripts completed in all three modes (each exit 0):
`bb bench-doc 48 3` and `bench/path10x/smalldocs.sh 200`. The direct scripts
are measurements under changing load; the interleaved table above is the
CPU comparison. Direct script observations:

| Mode | bench-doc best total / Emit wall ms | Small Rust one-process CPU s | Small Go process CPU s | Chrome full-job CPU s |
| --- | ---: | ---: | ---: | ---: |
| Unprofiled | 2085.5 / 568.0 | 1.1275 | 2.300 | 16.980 |
| Tagged PDF/UA-1 | 2794.8 / 1088.2 | 1.2534 | 2.510 | 16.710 |
| PDF/A-2a | 2893.2 / 1041.4 | 1.3147 | 2.490 | 16.930 |

The scripts report the same PDF byte totals as the table above. Chrome's
per-document CPU median was 80 ms in every mode. Rust per-process medians
round to zero at the timer's 10 ms resolution; use its one-process CPU
measurements. The final book/profile checks and CPU experiments use the same
restored, emitted source as the committed implementation.


## 12. 2026-10-23: table regression recovery without changing a PDF (D1159)

The re-baseline at D1158 (`057828f8`) found Rust at **2.555 / 31.040
CPU seconds** for 48 / 192 chapters through the complete driver. D1109's
API figures were 1.286 / 5.735 seconds. Production tables intentionally
changed the layout since then, but unrelated-document scans and copying
were not necessary costs of those features. The contemporary Chrome
comparison and both measurement windows are in
[chrome-baseline.md §9](chrome-baseline.md#9-2026-10-23-post-feature-baseline-and-table-recovery-d1159).

### Named-function timers and the causes

`bench/path10x/profile.py` inserts timers around named generated kin
functions in a throwaway Go source copy. CPU is process user+system via
`getrusage`, wall is monotonic; recursive functions time only their outermost
activation. Counts and inclusive seconds locate work; they cannot be summed,
and the uninstrumented interleaved runs establish the speedup. This follows
D1084's measuring rule, rather than relying on inlined arena-read attribution.

48-chapter book, same 385 pages / 2,901,953 bytes, diagnostic CPU seconds:

| Function | Before | Final | Removed work |
|---|---:|---:|---|
| `tp-paint-inputs` | 1.637400 | 0.030782 | per-fragment model copies and unrelated table/placement scans |
| `tp-page-model` | 1.098951 | 0.007108 | copy the full model once, restore only this grid's records, truncate scratch tails |
| `tp-order` | 0.315652 | 0.002353 | seven full-document scans per grid become stable member lists |
| `tl-widths` | 0.469922 | 0.005541 | refresh only the solved table/wrapper subtree; index its hints and column objects |
| `tl-prepare` | 0.044021 | 0.009334 | collect table membership once and index edge incidences |
| `te-build` / final `te-build-objects` | 0.143752 | 0.009555 | resolve only objects incident to each edge, retaining original source order |

The large-book probe after the first changes exposed more scans: at 192
chapters `tp-clips` still cost 2.948272 CPU seconds, `tl-one-width` 2.992678,
and `te-objects` 1.344084. The final indexes reduce `tp-clips` to **0.003243**
and `tl-one-width` to **0.003158**; production no longer calls the global
`te-objects` scan. `tp-paint-inputs` is now **0.137946** and `tl-widths`
**0.023881** CPU seconds, respectively 4.48× and 4.31× their 48-chapter
figures for 4× the input, rather than a document-wide quadratic multiplier.

For 100 distinct invoices, edge construction falls **0.058177 → 0.019445**
CPU seconds and table painting **0.054509 → 0.033799**. This is a smaller
whole-job gain than on books; ordinary text/style/font work already dominates
this batch. Raw counts/timers are in
[data/d1159/profiles.json](data/d1159/profiles.json).

### What is indexed and why the bytes stay identical

`tableindex.kin` builds stable counting lists: every list is exactly the
old filtered scan, in input order. Callers derive keys for table objects,
box placements and table placements. `tableedges` builds separate horizontal
and vertical edge incidences; spanning cells enter their interior edges too,
so suppression and source/direction tie breaks remain unchanged. The old
full-scan collector and single-edge entrypoint remain available as references.

A scratch fragment model starts as one copy of the source model. Before each
page, only that grid's 24-field records are restored and previous appended
rows/edges are dropped. Repeated groups still meet the actual visible body
rows on each page. Width refresh retains each subtree's incoming containing
width, including multicol ancestors, and visits descendants before solving
later nested tables. Percentage-edge consumption retains its previous
first-walk semantics; it is not reinterpreted as part of this optimization.

Five new laws cover stable lists against brute-force scans (empty/invalid
keys and rebuilds), all six border origins and spanning interiors, fresh versus
reused fragment models, local versus full width walks with multicol and
percentages, and production object/placement indexes with unrelated boxes.
Existing **34 production-table engine assertions** passed before changing
runtime code and retain their original expectations.

Five compiled Go mutants are assertion RED: overwrite stable members with
zero; omit record restoration; omit spanning interiors; replace incoming
width with zero; omit a placement's grid membership. Every run takes
`.mutation-lock`, restores bytes in `finally`, and the final source is
re-emitted. Full unit and engine checks run afterward on the exact tree.

All **726 inputs** produce complete byte-identical PDFs in Go, Rust, Java and
C#, each compared with the frozen pre-change Go driver: 419 tracked HTML
files (including acceptance/render/manual-reference sources), 200 deterministic
small documents, seven books (3/6/12/24/48/96/192), and 100 distinct invoices
with the acceptance logo embedded as SVG. Java's temporary read-only batch
adapter calls the production `Render.main` with a fresh Config/Engine per
input and hashes its complete native integer stream as PDF bytes. No runtime
host source changes. The inventory and PDF hashes are in
[data/d1159/pdf-identity.json](data/d1159/pdf-identity.json).

### Uninstrumented progress

Full-driver ten-repetition medians, same sitting:

| Host | 12 chapters before / after | 48 chapters before / after | 192 chapters before / after | 48 / 192 CPU reduction |
|---|---:|---:|---:|---:|
| Rust | 0.350 / 0.315 | 2.555 / 1.325 | 31.040 / 5.810 | 48.1% / 81.3% |
| Go | 0.650 / 0.560 | 4.150 / 2.230 | 48.710 / 9.690 | 46.3% / 80.1% |

`bb bench-doc 12/48/192 3` and `smalldocs.sh 200` also complete before and
after. The 192-chapter Go best total drops **50.8567 → 9.2007 seconds**;
projection **15.8887 → 5.7482**, emission **34.1429 → 2.6278**. These
best-of-three wall figures are entrypoint observations, not substitutes for
paired CPU evidence. Raw entrypoint output is in
[data/d1159/entrypoints.json](data/d1159/entrypoints.json).

The remaining table-local limits are explicit: very large single tables can
still make clipping and `tl-cell-borders` width reductions quadratic within
that table; dense edge storage depends on rows×columns for wide sparse grids.
These changes remove unrelated-document multipliers, not every pathological
table bound. At book size, the normal text pass, shaping/style/font preparation,
and non-table emission now dominate again. The staged path's historical
0.8-second book target is not met, and no new 10×-on-books claim is made.


### Final local validation

The restored final tree passes **43 sequential foreground checks**, each under
`kin/scripts/cap 900` with exit zero and no `FAIL`: engine, unit, limits,
identity, driver, check, harnesses, tablefix, tableauto, tableborder, tablepage,
tables, boxtree, linebox, positioned, floats, exclusion, pagecol, multicol,
fragmentainer, paint, background, border, computed, values, ua, cascade, bidi,
shape, script, embedders, hosts, repeat, taskport, logical, absolute, footnote,
conform, roles, pdfwrite, pdfpage, acceptance-check and acceptance --verify.
Engine is **1733/1733**; unit is **1095 laws in each Go/Rust/C#**; acceptance
self and stored verification are **36/36**, with every reference and threshold
unchanged. The first identity attempt used an ASCII shell locale and Java
replaced non-ASCII diagnostic text; the installed `en_US.UTF-8` locale passes
without a host or expectation change. Final gates use that locale.

[Gate outcomes](data/d1159/gates.json) and
[assertion-RED mutation names](data/d1159/mutations.json) retain the evidence.
Post-commit drift and another native measurement precede push. Only task-owned
temporary artifacts are removed, and the disk floor remains above 10 GiB.


The ten-round paired API control confirms 48-chapter median CPU
**2.522769 → 1.282751 Rust / 4.171168 → 2.207507 Go**. The 200-document
mixed batch is +1.6% Rust / −1.0% Go (overlapping ranges); invoice-only is
−0.9% / −3.3%, SVG invoices −3.1% / −4.5%, and the report essentially
unchanged. Rust's current mixed rate is 158.1 docs/CPU-s, **12.6× Chrome**;
it does not recover D1109's historical 15.1×. The report is only 1.84× in
Rust and 0.91× in Go. Full min/median wall+CPU, page/document rates and load
ranges are retained in [chrome-baseline.md §9](chrome-baseline.md#9-2026-10-23-post-feature-baseline-and-table-recovery-d1159)
and [api-batches.json](data/d1159/api-batches.json). The useful win here is
removing the book regression while retaining real tables and every later
feature, with a much smaller invoice gain.


The supplementary 192-chapter API control (three measured alternating rounds
after warm-up; the driver comparison remains ten) records **30.980790 →
5.388342 Rust CPU seconds**, Go **48.212712 → 9.164264**.
Contemporaneous Chrome is 5.690000, so Rust is 1.06× per document in this
API window. Rust is -6.0% against D1109's historical 5.735-second
API figure; its baseline book regression is recovered at this size too.
See [api-book192.json](data/d1159/api-book192.json) for every sample and load.
