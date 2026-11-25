# The book-architecture track: design spike (D1337)

*Track CP's PERF REVISIT (b): the spike before the slices. Measured
2026-11-25 at `6cac2f45` (D1336) on the repo's M1 Pro under the usual shared
load (1-minute load 15–40). Every figure is from a scratch build of the
committed `gen/` and hosts; no instrumentation is committed.*

**The answer in one paragraph.** Two findings come before everything the
track was planned around. A book with ordinary cross-references
(`target-counter()` in running text) costs **4.4×** the bench book, and a
book with footnotes costs **9.4× at 12 chapters and grows about as n^2.5**:
both are missing indexes (BA1, BA2), not architecture. On the bench book
itself the profile is no longer flat once it is counted by instructions:
the round loop beyond round one is **~24%** of the run, the feature-shaping
path **~9%**, and the first text pass costs **~10.5k Go instructions a code
point** in a dozen walks over row arenas. Shaping is solved (99.6% word-cache
hits; shaping proper is 0.1% of a book). The ranked slices below take Rust
books from **0.66× to a credible ~1.2–1.5× Chrome** per CPU-second, and Go
from 0.39× to ~0.8–1.1×. **2× is not reachable from these slices.** It needs
a rewrite of the text stage's data representation (§7), and even then the
projection is ~1.8–2.1×. 4× is not credible.

## 1. Method

- **Instructions retired, not CPU-seconds, for attribution.** The machine's
  load swings CPU-seconds 2× between P- and E-cores (D1314's lesson). A cgo
  hook in a scratch copy of the Go port reads `proc_pid_rusage`'s
  `ri_instructions`. Named-function timers (outermost call only) are
  corrected for the instructions of the timers nested inside them, which were
  calibrated at ~16k a timer pair. Whole-process totals come from
  `/usr/bin/time -l` on uninstrumented builds, in Go and Rust.
- **The round census** is a scratch patch to `pj-run`'s generated Go. After
  each round it compares the bands the next round would read with the bands
  this round read (`rd-push-band-digests` of both). It maps each paragraph
  whose digest moved to its page (`state`), and it maps pages to chapters at
  the forced page breaks (`brk` before = `bk-page`). It also counts the boxes
  that moved page and the text pass's broken and replayed paragraphs.
- **Word-cache statistics** come from `wc-shape-append-x`'s generated Go.
  Every unit lookup is counted as a hit or a miss. Every miss is also keyed by
  face bytes (length + FNV of the ends), script, language, cut, features,
  follower and code points into a process-wide set, so a later document's
  miss is counted as a **cross-document hit** if an earlier document shaped
  the same key.
- **Ablations** are the bench book with one rule removed: `book48-nocaps`
  without `span.term { font-variant: small-caps }`, and `book48-nofloat`
  without `.aside`'s float. They are upper bounds on what a slice can remove.
- **Realistic books** add one feature each to `benchbook.py`'s output. The
  `refs` variant has a 48-entry table of contents with `leader(".")
  target-counter()` and turns `a.ref::after` into `" (p. " target-counter()
  ")"` (1,382 references). The `heads` variant adds `string-set` running
  heads plus `counter(page)` / `counter(pages)` margin boxes. The `notes`
  variant has `float: footnote` on every fifth paragraph (444 notes at 48
  chapters).
- Rust per-stage CPU is `bench/path10x/stages.rs`, built with the driver's
  flags; Rust profiles are `sample` call trees; Go profiles are pprof (its
  `RawSyscall` rows are the known `executionThreadID` artifact, §8.4 of
  the checkpoint note).

## 2. Where a book's instructions go

book/48 (384 pages), Go 41.2 G instructions uninstrumented (Rust 23.6 G,
1.82–1.97 CPU-s; Rust's stage split, expand 8% / project 67% / emit 24%,
matches Go's within 4 points).

| Part | Go G instr | Share |
|---|---:|---:|
| Expand (parse, cascade) | 3.55 | 8.6% |
| Resolve | 0.23 | 0.6% |
| Project, outside the loop and text passes (box tree, generated content, layout facts, positioned boxes, placements, margin boxes) | ~7.0 | ~17% |
| **First text pass** (every paragraph broken once) | 9.93 | **24%** |
| Shrink pass (inline-block and absolute widths) | 1.06 | 2.6% |
| Round text passes (6, mostly replays) | 3.09 | 7.5% |
| Round layouts (7 × `rd-printed-break`, ~0.98 G each) | 6.87 | **16.7%** |
| `in-fill-c` (8), bands, digests | 1.33 | 3.2% |
| Emit: deflate | 3.40 | 8.2% |
| Emit: everything else (paint inputs, display list, PDF operators, font subsets) | 4.83 | 11.7% |

Inside the **first text pass** (corrected inclusive G instructions over
939k code points):

| Function | G | | Function | G |
|---|---:|---|---|---:|
| `tp-para-lines` | 3.20 | | `tf-line-metrics` (per box, once a pass) | 0.80 |
| — `tp-para-runs` (glyph-run rows) | 2.01 | | `ir-build` | 0.54 |
| `cs-shape` (feature path) | 2.45 | | `tp-para-intrinsic` | 0.42 |
| — `cs-run` / `cs-emit` | 1.67 / 1.18 | | `tp-line-table` | 0.38 |
| — `wc-shape-append-x` (cache hits) | 1.01 | | `pa-white-space` | 0.33 |
| — `cs-configs` (per owner) | 0.83 | | `tc-record` | 0.19 |
| `tp-para-text` (gather) | 0.86 | | `tp-para-faces` | 0.18 |
| `ln-index` (UAX #14) | 0.85 | | `sh-shape-logical-x` (shaping proper) | **0.05** |

`tp-para-runs` is 57% `cells-push`/`cells-append` (pprof): per-glyph rows
copied out of the paragraph buffer. In `tf-line-metrics`, 46% is
`tf-face-of`, which resolves each box's face again every pass.

## 3. Rounds: why a book needs 7, and what each one dirties

### 3.1 The census

book/48, per round: paragraphs whose bands the next round reads differently,
the pages and chapters they are on, and the text pass that follows.

| After round | Paragraphs re-banded | Pages holding them | First such page | Chapters holding them (pages) | Boxes that moved page | Next pass broken / replayed |
|---:|---:|---:|---:|---|---:|---|
| 1 | 303 | 173 | 1 | 48 of 48 (385) | — | 303 / 11,569 |
| 2 | 89 | 72 | 9 | 34 (273) | 739 | 89 / 11,783 |
| 3 | 14 | 12 | 56 | 8 (64) | 106 | 14 / 11,858 |
| 4 | 3 | 3 | 56 | 3 (24) | 4 | 3 / 11,869 |
| 5 | 2 | 2 | 56 | 2 (16) | 2 | 2 / 11,870 |
| 6 | 2 | 2 | 56 | 2 (16) | 2 | 2 / 11,870 |
| 7 | 0 | — | — | — | 0 | settled |

book/192 (1,536 pages) has the same shape: 1,158 / 328 / 53 / 14 / 7 / 7
paragraphs, in chapters holding 1,505 / 1,137 / 241 / 88 / 48 / 48 pages.
Its round count stays 7 (+1 free), so the loop is linear in the book.

**What forces each round.** Nothing in the bench book reads a page number;
the only feedback is float bands (fixpoint.md §1).

- Round 2 bands the 303 paragraphs beside the 48-chapter book's floats, which
  round 1 broke unbanded.
- Rounds 3–4 are the knock-on: a narrowed paragraph's new height moves the
  next one against the same float and moves page breaks (739 then 106 boxes
  change page).
- Rounds 5–7 are D1066's self-break class: 2–3 paragraphs whose bands depend
  on their own page break, a period-2 cycle pinned and then chased. **Each of
  those three rounds re-lays out all 384 pages and replays all 11,870
  paragraphs for two paragraphs.**

**Which rounds the spec needs.** None of the float rounds. CSS defines float
placement in a single pass: a browser breaks a paragraph's lines inside
block layout against the exclusion space placed so far, so a paragraph is
banded by the floats before it in the same pass. That is LayoutNG's order,
and fixpoint.md §3 explains why nome's text-before-layout order needs rounds.
Every round past the first on this book is convergence slack. **The
ablation bounds it:** without the float, the book settles in 2 rounds
(1 + the free one) and costs **−24% Go / −22% Rust** instructions (41.2 →
31.3 G; 23.6 → 18.4 G). That is the whole price of the loop on a book.

**Page-dependent content** is the feedback any paged engine needs a second
pass for. Prince, AH and WeasyPrint all lay out again when a reference's
digits change.

- **`refs` (1,382 page references)**: round 1 changes all 1,382 placeholders
  (`xchanged`) and the next pass re-breaks those paragraphs (1,382 broken,
  5.1 G Go). After that the float rounds run as before. The total is still 7
  rounds, one more pass's worth of work, as expected.
- **`heads`**: running heads and page counters cost **no round** (the margin
  boxes are laid out after the loop, D1110): +6% Rust instructions,
  +5% CPU.
- **`notes`**: footnotes cost no extra round (6 rounds at 12 chapters).
  Each round is now ~100× more expensive (§3.3).

Widths per frame (B10) and page floats were not exercised; the bench book has
neither.

### 3.2 Incremental re-layout: what the dirty sets allow

**Prefix reuse buys almost nothing.** Reusing the pages before the first
changed page would save 10% of rounds 2–7's layout: the first dirty page is
1, 9, 56, 56, 56, 56, because every round's dirt is spread through the book.

**Segment reuse buys two thirds.** A *segment* is the run of pages between
two forced page breaks in the root flow, the bench book's chapters. A segment
can be reused when all of these hold:

- none of its paragraphs is re-banded or tainted (`tdirty`, page references);
- it starts on the same page side and geometry signature (named page,
  `:left`/`:right`, the page-frame width, B10);
- it receives no carried float, footnote or table continuation.

Its fragments are then copied with their page numbers shifted. The measured
dirty segments make rounds 2–7 lay out **778 page-segments instead of 2,304
(−66%)** at 48 chapters, and **3,067 instead of 9,216 (−67%)** at 192.

The text pass has to become O(dirty) as well. A round's pass replays every
paragraph: it copies each paragraph's rows into arenas `pj-clear-text`
emptied, recomputes `tf-line-metrics` for every box (0.108 G a pass),
re-snapshots the model (`tc-snap-taint`, 0.08 G a pass) and walks
`tp-inline-block-metrics` 56k times. That is a **~0.37 G floor a pass when
only 2 paragraphs change**. Keeping the arenas across passes, patching only
the re-broken paragraphs' rows and compacting occasionally, makes a pass cost
what moved. `in-fill-c` (0.125 G a call) needs the same: re-fold only the
dirty paragraphs' ancestors.

**Estimate (BA5, byte-identical by construction, since the same rounds
compute the same function):**

- layout −3.9 G (66% of rounds 2–7's 5.9 G);
- text passes −2.5 G;
- `in-fill-c` −0.75 G.

That is **~−17% of book/48**.

**Breaking inside layout (BA10, fixpoint.md §6 step 2)** removes the
transient instead of making it cheap. It reaches the ablation's −22–24%, and
it removes the cycle class, because a paragraph's continuation lines are
broken against the page they land on. It is the L slice, and it changes the
bytes of every document that cycles today (pinned unions become browser
order).

### 3.3 Two super-linear paths in real books (the first slices)

**Page references are quadratic.** `xp-apply-registry` runs once a round,
and for each placeholder it re-tokenizes the content value, finds the target
id by scanning every node (`xr-resolve` → `xr-by-id`) and finds its page by
scanning boxes up to it (`mg-assigned`).

| Book | refs | `xp-apply-registry` per round (Go G instr) |
|---|---:|---:|
| book/12 + refs | ~345 | 0.37 |
| book/48 + refs | 1,382 | **3.6** |

The 48-chapter book spends **60 G of its 153 G** there. A `target-counter()`
inside running text also makes the host run the whole projection twice. That
is R1's pending-face refill (`withFaces`). It is reproduced by a bare
`a.ref::after { content: target-counter(attr(href), page) }`, not by a
counter, plain text or the TOC's 49 references; the suspected cause is the
placeholder's U+FFFF sentinel reaching a face-coverage question.

Whole runs:

| Book | Go | Rust |
|---|---|---|
| bench book/48 | 41.2 G | 1.97 s, 23.6 G |
| + refs | 152.6 G, 7 rounds, projected twice | **8.64 s, 81.4 G (4.4×)** |

**The footnote flow is ~n^2.5.** `fl-run` (the flow used whenever a document
has footnotes or named-page frames) does three things on every page:

- `fl-costs` lays out **every** footnote body in the document;
- each `fl-layout` call copies the whole token arena and allocates a
  `results` arena sized to every fragment so far;
- each trial re-places every fragment (`rd-placements`, `rd-line-windows`).

| Chapters | Notes | `fl-run` per round (Go CPU-s) | Whole run (Go G instr) |
|---:|---:|---:|---:|
| 3 | ~28 | 0.097 | 7.8 (bench 2.7) |
| 6 | ~55 | 0.40 | 33.3 (bench 5.2) |
| 12 | ~111 | 2.0 | 135.8 (bench 11.3) |
| 48 | 444 | **82** | killed after 2 rounds (~8 min projected) |

In Rust, book/12 + notes is **4.44 s against 0.47 s (9.4×)**. pprof:
`fl-copy` 43% and `bl-layout` 35% under `fl-layout`.

Neither path is visible to the checkpoints, because the bench book has no
references and no footnotes. **A realistic-book workload (BA3) belongs in
`rebaseline.py`**, with a scaling law, so this class is caught the way D1314
caught D1307.

## 4. Per-word shaping cache: hit rates

The cache (`nome.wordcache`, D1097) already lives for a whole projection, so
**across rounds is done**. Every later pass hits 100%. Measured:

| Workload | Runs | Units | Hit (units / code points) | Cross-document hit of the misses (units / cps) | Shaping proper (G) |
|---|---:|---:|---|---|---:|
| book/48, first pass | 17,904 | 166,845 | 99.6% / 99.7% | — | 0.05 of 41.2 |
| book/48, round passes | 1,796 | 18,115 | 100% | — | 0 |
| mixed (200 small documents) | 7,099 | 27,779 | 35% / 35% | **78% / 75%** | 1.66 of 23.9 |
| chromediff (73) | 3,251 | 48 | cache bypassed | — | 1.55 of 24.3 |

- **Books: nothing left to cache.** The per-word cost that remains is not
  shaping. It is the feature path around the cache: `cs-run` and `cs-emit`
  copy each character into seven arenas and each glyph's rows twice. That
  runs for every paragraph of a document once any element sets a feature
  property (`ff-style-active` is document-wide). The `nocaps` ablation prices
  it at **−9.4% Go / −8.7% Rust** whole-run (first pass 9.9 → 8.1 G).
  ~42% of the bench book's paragraphs hold a small-caps span, so gating has
  to be per run, not per paragraph (BA4).
- **Small documents: a process-wide cache would turn 75% of today's misses
  into hits**, about **−5%** of the mixed batch. The key must carry the face's
  identity (content, not index), script, language, cut, features and
  follower. It is exact, so bytes cannot change. In kin it is an arena the
  Engine owns, handed into the projection; wasm keeps one per module
  instance.
- **chromediff: 98.7% of runs are shaped whole.** All 5,823 uncached calls
  have an explicit feature list (`sh-feature-marker`) and a face with a
  legacy `kern` table, and `sh-cut-free` refuses that combination outright
  (`shape.kin`, the first test). Treating legacy `kern` pairs with the space
  the way GPOS pairs already are (shape the unit with a trailing space and
  drop its row) restores caching. That is ~4–6% of chromediff.

## 5. The first text pass

At ~10.5k Go instructions a code point (Rust ~5.6k), no single function
dominates. In order of what a change can take:

1. **The feature path for featureless runs** (§4): −1.8 G (BA4).
2. **Glyph rows by reference.**
   - `tp-para-runs` (2.0 G) builds per-glyph run rows by push.
   - `wc-emit-into` (part of 1.0 G) copies cached rows into the run.
   - `cs-emit` copies them again.

   A line's run row naming a slice of the paragraph's shaped buffer, with
   emit reading the buffer, takes most of the three (BA7, ~−5%).
3. **Once a projection, not once a pass.** `tf-line-metrics` (0.80 G first,
   0.108 G each later pass; `tf-face-of` is half) is a function of styles and
   faces. So is `cs-configs`' per-owner style read (0.83 G): memoize it per
   style-share class (BA6).
4. **UAX #14 for ASCII** (`ln-index`, 0.85 G, ~900 instructions a code point
   in Go): a 128×128 pair table for runs of ASCII text, with the rule chain
   kept for the rest (BA6). P3.9's fast path skips the chain only between two
   letters.
5. A **one-walk gather** (`tp-para-text` 0.86 G, `pa-white-space` 0.33 G) is
   part of the rewrite in §7, not a slice on its own.

A Latin line-breaking fast path inside the fitter (`pa-lines-indent-x` is
0.17 G) buys little: fitting is already cheap. The cost is everything
around it.

## 6. Parallelism (wall-clock only)

- **R5, per-page emit:** emit is 20% of the run (24% in Rust). Pages are
  independent once the glyph-use order (subset bytes) is collected serially.
- **Per-paragraph first text pass:** 24%. A paragraph's band-free half is a
  pure function of the paragraph and the widths. Merge in paragraph order;
  the word cache is either per worker with a deterministic merge or
  read-only after a serial warm-up.
- **Per-segment layout:** once BA5 makes segments explicit, the first
  round's segments are independent.

With 8 P-cores, the first two give **~1.6× wall** today (Amdahl, p ≈ 0.44),
and **~2×** once the serial parts shrink (p ≈ 0.6). Adding segment layout
gives ~2.5–3×. CPU-seconds are unchanged or slightly worse, so none of this
moves the per-CPU-second target. Wasm stays serial; the `Task` port's
serial/parallel byte compare (SPEC §6, `bb taskport`, `bb repeat`) is the
guard.

## 7. Go's gap

Go uses 41.2 G instructions against Rust's 23.6 G (1.75×) and 1.8× the CPU,
so the gap is instruction count, not IPC.

- **Bounds checks** (`-gcflags=all=-B`): **−17% instructions, −3% CPU**
  (predicted branches). int (not int32) indices and BCE-friendly loops would
  win at most that −3%. Kin's indices are I32 on purpose; the Go emitter could
  widen at the access (`cV[int(i)]`) without changing the language. That is a
  measure-first item, not a slice.
- **GC:** 16 collections, 0% of CPU (D1289's heap floor works). `GOGC=off`
  changes nothing.
- **Allocation and growth:**
  - pprof (artifact excluded) puts **~25–30% of Go's book in arena growth**:
    `memclrNoHeapPointers` 7.6%, `memmove` 8.4% (half `growslice`, half
    `cells-append`), `cells-push` flat 5.1%, `mallocgc` 5.5%, `madvise` 2.7%.
  - Callers are diffuse (`tp-para-runs` 11%, `wc-emit-into` 7%,
    `bm-push-bounded` 6%, `cs-run` 5%, …).
  - Rust pays little for the same pushes: its K4 pool reuses dropped
    scratch buffers.
  - **BA9:** kin knows which `let`-bound `(new-cells)` never escape. The Go
    emitter can release them at scope exit into a size-classed free list that
    `new-cells` draws from without zeroing; this is K4 for Go, as a codegen
    change in `~/Projects/@3sln/kin`. Add `cells-reserve` hints where sizes
    are known (the per-pass `texts` rows, `tp-para-runs`).
  - Expected: **−15–20% Go CPU**, Go/Rust 1.8 → ~1.45, inside the track's
    1.5× bar.

## 8. The slices, ranked

Gains are of today's run, in instructions, from the measurements above.
"Bytes" is whether the inventory must stay byte-identical (the perf norm) or
changes once.

| # | Slice | Size | Gain (measured basis) | Risk | Placement | Tests |
|---|---|---|---|---|---|---|
| BA1 | **Page references indexed**: an id → element map and an element → first-box map once a projection; each placeholder's content value tokenized once. Find and fix the U+FFFF sentinel's pending-face refill. | S | x-ref book/48: 4.4× → ~1.2× of the bench book (removes 60 G of 153 G plus the second projection); bench book 0 | low | kin (`pageref`, `xref`, `margin`) | byte-identical inventory; an operation-count law (lookups linear in references); book/12 vs book/48 refs scaling within 5% a page |
| BA2 | **The footnote flow made linear**: note costs memoized per (note, width, room) across pages and rounds; only `from`..candidate notes costed; `fl-layout` without the whole-token copy and the all-fragment `results` arena; trial placements page-local | M | notes book/12: 9.4× → ~1.1–1.3× of the bench book (n^2.5 → n) | medium (footnote policies, D1298 flows) | kin (`footflow`) | byte-identical inventory and `bb footnote`; scaling law (3/6/12/24 chapters within 10% a page); mutants on the memo key |
| BA3 | **A realistic-book workload** (refs + heads + notes) in `workloads.py`/`rebaseline.py`, and a per-page linearity check across 12/48 chapters | S | 0 (a guard) | none | bench scripts | report, not a gate |
| BA4 | **Feature shaping per run**: `cs-shape` only for runs whose owners carry caps, variant, feature, letter-spacing or initial-letter slots; other runs take the plain word-cache path | S–M | −5…−8.7% Rust book (ablation bound); small documents with one feature rule gain the same share | low–medium (plain and feature paths must give equal rows for featureless runs) | kin (`textpass`, `cssshape`) | byte-identical inventory; a `bb shaping` law that a featureless run in a feature document is shaped once through `wc-shape-append-x` |
| BA5 | **Incremental rounds**: segment reuse at forced breaks; a text pass that patches only re-broken paragraphs; `in-fill-c` and the snapshot over dirty ancestors | M–L | **−15…−17%** (66% of round layout, the replay floor) | medium (segment start conditions; deferred floats crossing a break) | kin (`projloop`, `round`, `textpass`) | byte-identical inventory (same rounds, same state); a law counting `bl-layout` calls to dirty segments; mutants on each start condition |
| BA6 | **Per-pass constants once**: `tf-line-metrics` and `tf-face-of` memoized a projection; `cs-configs` per style class; ASCII UAX #14 pair table | S | −3…−4% | low | kin | byte-identical; a `bb lines` law holding the pair table to the rule chain on every ASCII pair |
| BA7 | **Glyph rows by reference**: a line's run is a slice of the paragraph's shaped buffer; emit reads it there | M | −4…−6% | medium (every run reader) | kin (`textpass`, `wordcache`, `dlbuild`) | byte-identical inventory; four hosts |
| BA8 | **Emit**: paint inputs parsed once per style class (`ul-radius-half` tokenizes CSS per box at emit), then R4's deflate and K1/K3 codegen | M | −6…−9% | low (bytes fixed) | kin, then `~/Projects/@3sln/kin` | byte-identical; kin repo tests |
| BA9 | **Go scratch recycling** (§7) and reserve hints | M | Go −15…−20% CPU; Rust 0 | medium (a released arena must not be aliased: kin's escape analysis is the proof) | kin codegen + Go port | kin repo tests; Go/Rust byte-identity; Go allocation counter law |
| BA10 | **Break text inside layout** (fixpoint.md §6 step 2): band-free text once, line fitting at the paragraph's place against the floats placed so far | L | a further −7…−9% over BA5 (the ablation's −22–24% in all); ends the cycle class | high: bytes change for cycling documents; SPEC §2.2.1 amended | kin (`blocklayout`, `round`, `textpass`) | engine rows for each fixpoint.md §3 case; the inventory re-baselined once with raster equality where bands agree |
| BA11 | **Profile what is outside the loop** (box tree, `gn-generate`, layout facts: ~17%) and fix what is found | S spike, then S–M | −3…−6% (guess, not measured) | low | kin | as found |
| BA12 | **R5 parallel emit, then the parallel first pass** | M–L | wall ×1.6 → ×2 (8 cores); CPU 0 | medium (subset order) | host `Task` plumbing over kin units | `bb taskport`, `bb repeat`; serial = parallel bytes |
| BA13 | **Small documents: a process-wide word cache and legacy-`kern` cuts** | S–M | mixed −5%, chromediff −4…−6% | low (exact keys) | kin arena owned by the Engine; thin host | byte-identical; a law that a second document's repeated word is not shaped |

**Order:** BA1 → BA2 → BA3 (realistic books stop being broken, and the
checkpoints can see them), then BA4, BA6, BA5, BA7, BA8, BA9, and only then
BA10. BA10 is the only slice that changes bytes, so it lands alone, and BA5's
segments and O(dirty) passes are its scaffolding. BA12 goes last, when the
serial share has shrunk.

### Projection: Rust book/48 against Chrome per CPU-second

Today **0.66×** (D1336). Removals are additive shares of today's run; the
ranges are the slices' own.

| After | Remaining | Rust × Chrome | Go × Chrome |
|---|---:|---:|---:|
| today | 1.00 | 0.66 | 0.39 |
| BA1–BA3 | 1.00 (the bench book; real books 4–10× faster) | 0.66 | 0.39 |
| + BA4, BA6 | 0.88–0.91 | 0.73–0.75 | 0.43–0.44 |
| + BA5 | 0.72–0.76 | 0.87–0.92 | 0.51–0.54 |
| + BA7, BA8 | 0.57–0.66 | 1.00–1.16 | 0.59–0.68 |
| + BA9 (Go only) | | | 0.69–0.85 |
| + BA10, BA11 | 0.42–0.56 | **1.18–1.57** | **0.82–1.16** |
| + the rewrite below | ~0.32–0.37 | ~1.8–2.1 | ~1.2–1.4 |

**Why 2× needs more.** 2× Chrome is ~1.85 ms a dense page, below Typst's
published ~2.5 ms (path-to-10x.md §4). After BA1–BA11 the run is still about
one third first text pass and one third emit. Their cost is per code point
and per glyph: ~5.6k Rust instructions a code point through a dozen walks
over row arenas. HarfBuzz-and-LayoutNG-class engines spend a few hundred.

**The rewrite** is the text stage's data representation:

- a paragraph is gathered, segmented, itemized and shaped in **one walk**
  into a compact shaped buffer;
- lines and runs are spans into that buffer;
- style reaches it as typed per-class values, not text-table slot reads;
- line fitting happens in layout (BA10);
- emit streams glyph runs straight from the spans into content operators.

That is HK.6's direction carried through the text pass and emit: L–XL,
several months, and every text gate re-proved. It is worth deciding on after
BA5 and BA7 land and are re-measured, because both build pieces of it.
**4× Chrome on books is not credible** for this design or that one.

## 9. What this spike did not settle

- Whether BA4's plain and feature paths give byte-equal rows for every
  featureless run (expected; the slice must prove it on the inventory).
- The U+FFFF sentinel as the second projection's cause (reproduced, not
  traced).
- Page floats and B10's per-frame widths in the round census: no fixture in
  the bench book. BA3's workload should add a named-page variant.
- The 17% outside the loop (BA11) was only located, not broken down.
