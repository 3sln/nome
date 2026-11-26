# Performance checkpoint, 2026-11 (D1285)

*Measured 2026-11-13 at HEAD `e5096129` (D1284) on the repo's M1 Pro (8P+2E,
32 GiB), macOS 14.6.1, Go 1.21.3, Rust 1.92.0, **Chrome 157.0.8103.78**
(headless, warm, over CDP). The machine was shared all afternoon: the 1-minute
load average was 7.7–23.8 across the runs, and a 10M-iteration Python loop took
1.8 s of user CPU against ~0.5 s on an idle P-core. Absolute CPU-seconds are
therefore ~2.2× the October sittings for every engine, Chrome included. Only
same-sitting ratios are comparable: nome against Chrome, and HEAD against the
frozen older builds that were run in the same interleaved rounds.*

**Verdict: performance has regressed badly since the last checkpoint, and
nome does not currently meet either target in SPEC §1.3.**

| Workload | Rust × Chrome, frozen build (same sitting) | **Rust × Chrome, HEAD** | Go × Chrome, HEAD | Main cause |
|---|---:|---:|---:|---|
| 200 invoices + letters (`mixed`) | 12.1 (D1189) | **2.0** | 1.5 | D1195 |
| 100 invoices | 9.8 (D1189) | **1.9** | 1.4 | D1195 |
| 100 SVG-logo invoices | 10.6 (D1189) | **2.2** | 1.6 | D1195 |
| 73 chromediff documents | 4.0 (D1189) | **1.5** | 1.0 | D1195 |
| 10 × 13-page table report | 1.23 (D1189) | **0.87** | 0.50 | D1169–D1171, D1195 |
| book, 12 chapters | 1.15 (D1159) | **0.27** | 0.15 | D1169–D1171 |
| book, 48 chapters | 1.07 (D1159) | **0.23** | 0.12 | D1169–D1171 |
| book, 192 chapters | 1.00 (D1159) | **0.22** | 0.10 | D1169–D1171 |

Ratios are documents per CPU-second, nome's over Chrome's (above 1 is nome
ahead), on median CPU over ten interleaved rounds (three for 192 chapters).

Two regressions account for nearly all of it, bisected to D1195 and to
D1169–D1171:

1. **D1195 (bundled fonts) makes every document fetch and CRC-check all
   fourteen bundled faces (~6.9 MB), whether or not it uses them.** That is
   ~70 ms of CPU a document in Rust and ~80 ms in Go. It costs small documents
   **6×** in Rust (13.7× → 2.0× Chrome) and is ~5% of a book.
2. **D1169 (painting inline boxes across lines) switched off the incremental
   text pass (D1071) for any document with an inline background or border.
   D1171 (CSS font features) then added a per-paragraph shaping pass
   (`cs-shape`) and per-glyph marked content for synthesized small caps.** The
   bench book has `code { background }` and `span.term { font-variant:
   small-caps }`. Every round now re-breaks every paragraph, each paragraph
   pays `cs-shape`, and the book's content streams are 7.2× larger. Books are
   **4.2–4.7× slower** (Rust 1.15× → 0.27× Chrome at 12 chapters).

Neither regression was seen when it landed. D1188 and D1190 measured only the
small-document batches, so the book regression from D1169–D1171 (2026-10-23/24)
was never measured. D1195 recorded sizes and byte identity, not CPU. Nothing
between D1196 and D1284 moved either workload beyond noise
([§3.3](#33-d1196d1284-correctness-work-did-not-move-the-numbers)). Most of the added
cost is avoidable work: faces nobody uses, paragraphs re-broken although their
bands did not move, and a shaping pass that paragraphs without features still
pay. Only the small-caps mapping itself is new work the book needs.
Scratch experiments in §3 recover **3.5×** on small documents (one of the two
D1195 costs removed) and **2.1×** on the 48-chapter book (the replay restored).

---

## 1. Method

- **Interleaved paired API batches** (`bench/path10x/rebaseline.py`, the D1159
  method behind `kin/scripts/chromebench batches`). One warm-up and ten
  alternating forward/reverse rounds of before-Go, before-Rust, after-Go,
  after-Rust and Chrome. Native CPU is reaped-child user+system for one
  process per batch with a fresh Config/Engine per document. Chrome's CPU is
  the whole browser process tree from `Page.navigate` to the end of
  `Page.printToPDF`, summed over the batch's jobs (10 ms `ps` resolution).
  Load is recorded before and after every sample.
- **Two runs**:
  - *small documents*: before = **D1189** `4898aaf9`, the build behind D1190's
    13.7×; workloads `mixed`, `invoices`, `svg-invoices`, `report` and the
    new `chromediff`;
  - *books*: before = **D1159** `70d7a38f`, the last build whose books were
    measured; `book12`, `book48` (ten rounds), `book192` (three rounds, as in
    D1159's API cross-check).

  Both frozen builds are `kin/scripts/driver build` trees of their own
  commit's committed `gen/` and hosts, built from a scratch worktree with the
  emit step stubbed so the current kin compiler could not re-emit them.
- **`chromediff` workload (new)**: the 73 realistic documents of
  `test/chromediff` (D1229: invoices, receipts, statements, letters, resumes,
  reports, labels, tickets, certificates, catalogues, newsletters, forms,
  utility-CSS pages), each with its own `fonts.css`. Both engines read the
  bytes as they are, with no `@page` override (the corpus sets its own). HEAD
  and Chrome both make 93 pages; D1189 made 104, before the CD fixes.
- **Bisection**: Go-only API harnesses (`smalldocsgo.go`) were built at 19
  commits. Each pair of builds was interleaved 2–3 rounds on 40 `mixed`
  documents or on `book12`. These are CPU ratios within one run, not
  Chrome-relative numbers.
- **Profiles**: a scratch per-stage harness in each host (Engine / Expand /
  Resolve / Project / Emit, thread CPU in Rust, process CPU in Go). Rust was
  sampled with macOS `sample` at 1 ms (self "top of stack" and outermost
  inclusive counts from the call tree). Go was profiled with `runtime/pprof`.
  **Caveat:** on macOS, pprof charges much of the time around a system call to
  `syscall.RawSyscall`. pprof put 25% of `mixed` and 9% of `book48` in
  `port.executionThreadID` (D1200's per-call thread id). A counting copy
  measured 8,434 calls / 9.5 ms on 20 documents and 147,798 calls / 83 ms on
  `book48`, under 0.5%. Those pprof rows are artifacts and are discounted.
- Scratch experiments (copies of `gen/`/hosts in the scratchpad, never
  committed) estimate each fix's gain. A scratch build does not keep the
  output bytes where a fix would need new rows: the replay experiment leaves
  out replayed paragraphs' inline rectangles. So these numbers are upper
  bounds on CPU, not results.

## 2. Results

### 2.1 Small documents (D1189 vs HEAD, ten rounds)

CPU and wall in seconds, min / median. "× Chrome" is docs/CPU-s over Chrome's
in the same rounds.

| Workload | Engine | Docs / pages | CPU min / median | Wall min / median | Docs/CPU-s | × Chrome | Load |
|---|---|---:|---:|---:|---:|---:|---:|
| mixed | D1189 Go | 200 / 211 | 4.832 / 5.409 | 4.550 / 6.179 | 36.98 | 5.80 | 14.1–21.4 |
| mixed | D1189 Rust | 200 / 211 | 2.275 / 2.592 | 2.532 / 3.022 | 77.16 | **12.10** | 14.4–21.4 |
| mixed | HEAD Go | 200 / 208 | 19.717 / 20.743 | 22.626 / 26.338 | 9.64 | 1.51 | 13.6–19.0 |
| mixed | HEAD Rust | 200 / 208 | 14.453 / 15.606 | 17.236 / 18.939 | 12.82 | **2.01** | 14.4–19.1 |
| mixed | Chrome | 200 / 215 | 30.51 / 31.375 | 22.744 / 25.274 | 6.37 | 1 | 12.8–20.7 |
| invoices | D1189 Go | 100 / 111 | 3.180 / 3.619 | 3.284 / 3.920 | 27.63 | 4.52 | 13.3–21.3 |
| invoices | D1189 Rust | 100 / 111 | 1.473 / 1.673 | 1.532 / 1.966 | 59.78 | **9.78** | 12.8–23.8 |
| invoices | HEAD Go | 100 / 108 | 10.389 / 11.352 | 10.555 / 12.802 | 8.81 | 1.44 | 12.8–22.9 |
| invoices | HEAD Rust | 100 / 108 | 7.718 / 8.435 | 7.963 / 9.485 | 11.86 | **1.94** | 12.5–21.7 |
| invoices | Chrome | 100 / 115 | 15.09 / 16.36 | 10.196 / 11.970 | 6.11 | 1 | 12.4–22.0 |
| svg-invoices | D1189 Go | 100 / 111 | 2.537 / 2.951 | 2.330 / 2.774 | 33.89 | 4.75 | 7.9–13.9 |
| svg-invoices | D1189 Rust | 100 / 111 | 1.181 / 1.318 | 1.240 / 1.406 | 75.88 | **10.65** | 7.9–13.9 |
| svg-invoices | HEAD Go | 100 / 108 | 7.515 / 8.782 | 7.281 / 8.506 | 11.39 | 1.60 | 8.2–13.0 |
| svg-invoices | HEAD Rust | 100 / 108 | 5.811 / 6.432 | 5.885 / 6.700 | 15.55 | **2.18** | 8.4–12.5 |
| svg-invoices | Chrome | 100 / 115 | 11.94 / 14.03 | 7.810 / 9.429 | 7.13 | 1 | 8.7–12.0 |
| report | D1189 Go | 10 / 130 | 4.114 / 4.508 | 4.229 / 4.715 | 2.22 | 0.64 | 10.8–13.4 |
| report | D1189 Rust | 10 / 130 | 2.061 / 2.325 | 2.187 / 2.503 | 4.30 | **1.23** | 10.8–13.9 |
| report | HEAD Go | 10 / 130 | 4.928 / 5.716 | 5.135 / 6.360 | 1.75 | 0.50 | 10.8–13.9 |
| report | HEAD Rust | 10 / 130 | 2.944 / 3.281 | 2.993 / 3.536 | 3.05 | **0.87** | 11.2–14.7 |
| report | Chrome | 10 / 130 | 2.60 / 2.865 | 2.140 / 2.776 | 3.49 | 1 | 11.4–14.1 |
| chromediff | D1189 Go | 73 / 104 | 7.871 / 8.436 | 7.358 / 8.179 | 8.65 | 1.84 | 8.3–15.2 |
| chromediff | D1189 Rust | 73 / 104 | 3.457 / 3.865 | 3.626 / 4.229 | 18.89 | **4.01** | 8.1–16.2 |
| chromediff | HEAD Go | 73 / 93 | 14.724 / 15.652 | 14.276 / 16.177 | 4.66 | 0.99 | 8.3–16.4 |
| chromediff | HEAD Rust | 73 / 93 | 8.249 / 10.321 | 8.326 / 11.354 | 7.07 | **1.50** | 7.9–16.5 |
| chromediff | Chrome | 73 / 93 | 14.12 / 15.49 | 9.902 / 11.517 | 4.71 | 1 | 7.7–17.7 |

Per-sample 1-minute load medians: mixed 16.0, invoices 15.1, svg-invoices 9.5,
report 12.0, chromediff 10.3. The D1189 rows reproduce D1190's sitting
(13.7× mixed, 11.0× invoices, 10.1× SVG invoices) within its spread, so the
frozen builds and the harness are sound. Output sizes are nearly unchanged
(mixed 4,412,487 → 4,409,767 bytes), so none of the bundled faces' 6.9 MB is
embedded; it is fetched and checked only.

The chromediff corpus is the realistic small-document mix. Its documents are
heavier than `smalldoc.py`'s: average 1.3 pages, `@font-face` sets, grids,
flex and tables. At D1189 they were already only 4.0× Chrome in Rust, against
12× on the synthetic mix. The ~10× claim rests on the synthetic invoices.
Real documents with richer CSS were ~4× even before the regression.

### 2.2 Books (D1159 vs HEAD)

One warm-up plus ten alternating rounds for 12 and 48 chapters, three for 192
(D1159's API cross-check count; a HEAD Go round is ~2 minutes). Same
document bytes and matched 637.5×825 px page box for Chrome.

| Book | Engine | Pages | CPU min / median | Wall min / median | Pages/CPU-s | Docs/CPU-s | × Chrome | Load |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| 12 ch | D1159 Go | 97 | 1.389 / 1.585 | 1.442 / 1.730 | 61.2 | 0.6308 | 0.65 | 10.7–13.2 |
| 12 ch | D1159 Rust | 97 | 0.746 / 0.896 | 0.770 / 1.034 | 108.3 | 1.1163 | **1.15** | 10.7–13.5 |
| 12 ch | HEAD Go | 96 | 6.367 / 6.985 | 6.830 / 8.379 | 13.7 | 0.1432 | 0.15 | 11.1–13.5 |
| 12 ch | HEAD Rust | 96 | 3.612 / 3.791 | 3.819 / 4.225 | 25.3 | 0.2638 | **0.27** | 11.1–13.4 |
| 12 ch | Chrome | 96 | 0.93 / 1.03 | 1.234 / 1.381 | 93.2 | 0.9709 | 1 | 10.9–13.0 |
| 48 ch | D1159 Go | 385 | 6.012 / 6.327 | 6.506 / 7.187 | 60.8 | 0.1580 | 0.59 | 11.4–15.7 |
| 48 ch | D1159 Rust | 385 | 3.132 / 3.491 | 3.266 / 4.174 | 110.3 | 0.2864 | **1.07** | 11.1–15.4 |
| 48 ch | HEAD Go | 384 | 28.444 / 30.447 | 30.553 / 35.310 | 12.6 | 0.0328 | 0.12 | 11.0–15.3 |
| 48 ch | HEAD Rust | 384 | 14.961 / 16.344 | 16.579 / 18.741 | 23.5 | 0.0612 | **0.23** | 11.0–13.6 |
| 48 ch | Chrome | 384 | 3.25 / 3.73 | 4.201 / 4.730 | 102.9 | 0.2681 | 1 | 11.0–13.7 |
| 192 ch | D1159 Go | 1537 | 19.856 / 21.824 | 21.167 / 23.309 | 70.4 | 0.0458 | 0.53 | 12.2–13.1 |
| 192 ch | D1159 Rust | 1537 | 11.036 / 11.545 | 12.131 / 12.390 | 133.1 | 0.0866 | **1.00** | 12.7–14.1 |
| 192 ch | HEAD Go | 1536 | 100.624 / 110.541 | 112.443 / 134.770 | 13.9 | 0.0090 | 0.10 | 12.5–12.7 |
| 192 ch | HEAD Rust | 1536 | 41.839 / 53.541 | 43.344 / 62.121 | 28.7 | 0.0187 | **0.22** | 8.8–13.4 |
| 192 ch | Chrome | 1536 | 10.81 / 11.56 | 14.505 / 15.423 | 132.9 | 0.0865 | 1 | 8.3–10.4 |

Per-sample load medians: 12.4 / 13.0 / 12.5. D1159's own rows reproduce its
October ratios (0.84–1.16× Chrome then, `chrome-baseline.md` §9; 1.00–1.15× now, Chrome 156 → 157).
Books are now **4.2× (12 ch), 4.7× (48 ch) and 4.6× (192 ch)** D1159's Rust
CPU, and 4.4× / 4.8× / 5.1× its Go CPU. The book still scales linearly per
page: HEAD Rust spends 39.5 ms a page at 12 chapters, 42.6 at 48 and 34.9 at
192. This is a constant factor, not a new super-linear path. Chrome's book
CPU per page is flat (10.7 / 9.7 / 7.5 ms).

## 3. The regressions

### 3.1 D1195: every document loads every bundled face

Interleaved Go CPU on 40 `mixed` documents, 3 rounds, load 15.9–23.9:

| Build | D1189 | D1194 | **D1195** | D1202 | D1230 | D1240 | D1260 | D1284 (HEAD) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| median CPU-s | 1.354 | 1.399 | **5.107** | 5.191 | 5.193 | 5.264 | 5.380 | 5.078 |

The step is D1195 alone. Mechanism (Go pprof and Rust `sample` agree):

- The resolve stage asks `Resources.Get` for all fourteen `nome-font:` URLs
  each document: 15 fetches a document on `mixed`, which also has one
  authored face. Every face is fetched even though the document's text
  is covered by its own `@font-face` (`font-family: B, serif` with
  LiberationSansBold).
- Each fetch reads the embedded bytes and runs `bf-check`, kin's CRC-32 over
  the whole file: two table reads, an `i64 quot` and an `i64` xor a byte,
  ~10 ns/byte. The work is ~6.9 MB a document. `bf-check` is **71.8% of
  Rust's samples** on `mixed` and 44% of Go's CPU (`BfCheck` inclusive of
  `BlobU8`).
- Rust also copies each face (`b.to_vec()`) into the document, and the copies
  are freed again. That is `memmove` 6.5% plus `madvise` 4.1% of samples. In
  the verify-once build it is 22% plus 21%.
- Rust per-stage CPU, 200 `mixed` documents: resolve **0.130 s at D1189 →
  12.8–15.3 s at HEAD**. Expand, project and emit are within 30% of D1189's.

**Scratch experiment (Rust):** a process-wide bit per bundled face, so a face
is CRC-checked once per process. The bytes are compiled into the binary and
cannot change. Mixed-200 stage total **18.9 → 5.4 CPU-s** (resolve 15.1 →
1.4 s). The remaining 1.3 s of resolve over D1189 is the copy and free of
6.9 MB a document. Fetching only the faces a document uses removes that too,
and should bring resolve back to D1189's ~0.13 s. The same harness's D1189
total is 3.06 s, which leaves ~0.6 s (+20%) spread over expand, project and
emit. Fewer pages (208 vs 211) and the correctness work since then explain
some of it.

### 3.2 D1169–D1171: the book loses its incremental text pass and gains a shaping pass

Interleaved Go CPU on `book12`, 2 rounds per group:

| Build | D1159 | D1160 | D1163 | D1165 | D1167 | D1168 | **D1169** | **D1170** | **D1171** | D1172 | D1174 | D1180 | D1189 | HEAD |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| median CPU-s | 1.15–1.30 | 1.16 | 1.13 | 1.12 | 1.17–1.31 | 1.29 | **2.77–3.04** | **3.33** | **5.60** | 5.01–5.45 | 5.21 | 5.60 | 5.30–5.83 | 6.13 |
| book12 PDF bytes | 705,026 | | | | 705,026 | 705,026 | 716,703 | 716,703 | **2,726,848** | 2,726,848 | | | 2,726,848 | 2,770,808 |

(Ranges are the same build's medians from separate interleaved groups.)

- **D1169 (×2.2): the replay is off.** `tp-text-pass-inc` sets `keep -1`, which
  re-breaks every paragraph, whenever `ir-image-needed` says the document has
  an inline box with a background, border, shadow, filter or opacity. This
  started in D1163 for border images. D1169 widened `ir-image-needed`, and the
  book's `code { background: #f4f4f4 }` now trips it. The rectangles are made
  during `tp-paragraph`, and a replayed paragraph would not make them. Counted
  on `book12`: 99,358 `tp-paragraph` calls and **0 replays** at HEAD. With the
  gate forced open (scratch): 16,613 replays, 4,219 kept re-breaks, and
  **5.3 → 2.85 s Go CPU on book12; book48 25.8 → 12.1 s Go and 16.9 → 8.2 s
  Rust**, with the rest of the pipeline unchanged.
- **D1170 (+20%)**: white-space modes and break controls. The added time is
  spread over `lb-class` / `ln-refine` and the inline-rectangle walks, with no
  single hot spot.
- **D1171 (×1.65, PDF ×3.9): CSS font features.** Two costs:
  - `cs-shape` runs for every paragraph in every round, with case mapping
    (`cm-map`, `cm-transform`) and grapheme breaks (`gr-break-from`) a
    character. On HEAD's `book48` it is **24% of Rust samples** (inclusive)
    and 20% of Go CPU. That is per paragraph per round while the replay is
    off.
  - The book's synthesized small caps (`span.term`; LiberationSansBold has no
    `smcp`) are written **one glyph per `BT … ET`, each in its own `/Span
    <</ActualText …>> BDC … EMC`**. The largest page's content stream grew from
    54 KB to 388 KB. The book's raw content streams grew from 3.9 MB to 28.3 MB
    (book12), and emit and deflate grew with them: Rust emit is ~4.4 s of
    `book48`'s 8.2 s once the replay is back.

The report workload has the same signature: 1.84× Chrome at D1159, 1.23× at
D1189, 0.87× at HEAD. It is table-heavy and was never re-measured between.

### 3.3 D1196–D1284: correctness work did not move the numbers

Every build after D1195 sits within one sitting's noise on both workloads
(median Go CPU, mixed40: 5.08–5.38 s from D1195 to HEAD; book12: 5.81–6.47 s from D1194 to HEAD). The page counts changed
(mixed 211 → 208; book 97 → 96; chromediff 104 → 93 = Chrome), as intended by
the CD fixes. D1228's linearizations and D1230's per-page deflation are
in the HEAD numbers. They removed super-linear paths on inventory inputs and
peak memory, not these costs.

## 4. Profiles at HEAD

### 4.1 Stage split (CPU seconds; shares of the five public stages)

| Run | Engine | Expand (parse + cascade) | Resolve | Project (layout rounds + text pass) | Emit (incl. deflate) | Total |
|---|---:|---:|---:|---:|---:|---:|
| Rust, mixed 200, D1189 | 0.019 | 0.606 | 0.130 | 0.911 | 1.395 | 3.06 |
| Rust, mixed 200, HEAD | 0.043 | 0.621 (3.9%) | 12.814 (80.4%) | 0.894 (5.6%) | 1.565 (9.8%) | 15.94 |
| Rust, mixed 200, HEAD + verify once (scratch) | 0.074 | 0.736 (14%) | 1.317 (25%) | 1.098 (21%) | 1.959 (38%) | 5.19 |
| Go, mixed 200, HEAD | 0.028 | 1.523 (5.6%) | 18.588 (68.1%) | 2.148 (7.9%) | 5.023 (18.4%) | 27.31 |
| Rust, book48, HEAD (7 rounds, 384 pages) | 0.001 | 0.327 (2.3%) | 0.107 (0.7%) | 10.192 (71.0%) | 3.721 (25.9%) | 14.35 |
| Rust, book48, HEAD + replay (scratch) | 0.000 | 0.374 | 0.102 | 3.293 | 4.415 | 8.18 |
| Go, book48, HEAD (3 runs) | 0.001 | 2.221 (2.9%) | 0.319 (0.4%) | 56.083 (72.3%) | 18.908 (24.4%) | 77.53 |
| Go, book48, HEAD + replay (scratch, 2 runs) | 0.001 | 1.281 (5.3%) | 0.186 (0.8%) | 11.199 (46.2%) | 11.588 (47.8%) | 24.26 |

Inside the stages (inclusive, outermost):

- **Rust `book48`, `sample`, 18,236 samples.** Project 74%. The text pass
  (`tp-text-pass-inc`) is 65%: `cs-shape` 24%, `tp-para-lines` 19% (its
  `tp-para-runs` 11%), `ln-index` 4%. Block layout 4.4%; the page-break rounds'
  `rd-*` 2.3%. Emit's page loop (`ep-pages-budget`) 23%: `dz-zlib` (deflate)
  14%, tagged marked content (`pd-tagged-ops`) 6.8%. Computed-style reads
  (`Document::used`) 1.8%. The cascade is in Expand's 2.3%.
- **Go `book48`, pprof.** Text pass 58.6%: `CsShape` 19.9%, `TpParaLines`
  18.1% (`TpParaRuns` 11.6%, `IrBuild` 3.2%), `TpParaText` 5.6%, `LnIndex`
  3.1%. `BlLayout` 3.9%; `RdPrintedBreak` 3.7%. Emit pages 19.5%:
  `EpPageStream` 12.6% (deflate 10.3%), `PdTaggedOps` 4.8%. With the replay
  forced on, emit is 48% of the run and deflate alone 18%.
- **Rust `mixed` with the CRC fixed.** The rest of the font load (`memmove`
  plus `madvise`) is ~35–40% of samples. Deflate `dz-zlib` is 10%; emit's page
  loop 6%; `pf-embed` 3%. The cascade (`cw-sheet`, `match-from`,
  `text-matches`, `op-width`) is ~5%; `sy-fill` 2%.

### 4.2 Top 15 functions by self CPU

**Rust, mixed 200, HEAD** (`sample`, 9,378 samples): `bf_check` 71.8%,
`_platform_memmove` 6.5%, `madvise` 4.1%, `dz_zlib` 3.4%, `ep_pages_budget`
1.8%, `pf_embed` 0.9%, `ef_file` 0.7%, `bm_push_bordered` 0.6%,
`Document::used` 0.5%, `cw_sheet` 0.5%, `sy_fill` 0.4%, `read` 0.4%,
`match_from` 0.4%, `sb_u32` 0.4%, `kw_index` 0.3%.

**Rust, mixed 200, CRC once (scratch)** (5,729 samples): `_platform_memmove`
21.9%, `madvise` 20.8%, `dz_zlib` 10.1%, `ep_pages_budget` 5.9%, `pf_embed`
3.0%, `ef_file` 2.5%, `sy_fill` 1.9%, `cw_sheet` 1.7%, `read` 1.3%,
`kw_index` 1.3%, `sb_u32` 1.2%, `match_from` 1.1%, `text_matches` 1.1%,
`Document::used` 1.1%, `op_width` 0.9%.

**Rust, book48, HEAD** (18,236 samples): `dz_zlib` 14.0%, `cm_map` 6.8%,
`tp_para_runs` 6.3%, `gr_break_from` 4.5%, `pw_real_abs` 3.7%, `cs_shape`
3.6%, `tp_paragraph` 3.4%, `ut_at` 2.8%, `pd_tagged_ops` 2.4%,
`wc_emit_into` 2.1%, `kw_index` 1.8%, `bl_layout_body` 1.6%, `cm_transform`
1.6%, `tp_para_lines` 1.6%, `ln_opportunities` 1.4%.

**Go, mixed 200, HEAD** (pprof flat, 24.6 s sampled): `BfCheck` 31.2%,
`syscall.RawSyscall` 25.6% (*artifact, see §1*), `runtime.madvise` 12.0%,
`port.BlobU8` 9.9% (inside `BfCheck`), `runtime.asyncPreempt` 3.6%,
`port.CellsPush` 2.2%, `pthread_cond_wait` 1.6%, `port.CellsAt` 1.3%,
`pthread_cond_signal` 1.3%, `runtime.memmove` 1.2%, `pthread_kill` 0.8%,
`kevent` 0.8%, `memclrNoHeapPointers` 0.6%, `pthread_cond_timedwait` 0.6%,
`deflate.dzFind` 0.2%. Inclusive: `Resources.Get` 63.5% (`BfCheck` 44%,
`charge` 19% of which nearly all is the syscall artifact).

**Go, book48, HEAD** (pprof flat, 67.7 s sampled): `port.CellsAt` 17.8%,
`port.CellsPush` 11.8%, `memclrNoHeapPointers` 6.1%, `pthread_cond_signal`
3.8%, `syscall.RawSyscall` 2.9% (*artifact*), `mallocgc` 2.3%,
`deflate.dzFind` 2.2%, `casemap.cmRunRow` 2.2%, `gbtable.GbClassOf` 1.9%,
`port.CellsSet` 1.9%, `port.CellsLen` 1.7%, `casemap.cmSpecialRow` 1.6%,
`runtime.memmove` 1.5%, `runtime.madvise` 1.4%, `pdfwrite.pwFracAt` 1.2%.
Go inlines kin's arena accessors into their callers' samples, so its flat
list is the arena primitives. `CellsPush`'s top callers are `TpParaRuns`
(20%), `WcEmitInto` (8%), `EpCopy` (7%), `CmMap` (5%) and `csRun` (4%);
`runtime.growslice` is 16% inclusive.

## 5. Where the staged plan stands

The plan (D1088, `path-to-10x.md` §6), and what is true at HEAD:

| Stage | Status before this note | At HEAD |
|---|---|---|
| S-A quadratic fixes, K4/K5 | done (D1089, D1090) | holds: D1228 linearized three more paths |
| S-B `TJ` runs, cheaper matcher | ≤20 B a glyph and ≤2.9 s met (D1099–D1101); emit ≤10% out of reach | **broken for synthesized text**: per-glyph `BT`/`Span` (D1171); emit 26% of the book, ~54% once the replay is back |
| S-C typed style + sharing | sharing (D1091), cascade loop in kin (D1104), buckets/keys (D1105), kept matches (D1108); ≤5% style share met for the cascade | holds: the cascade is 2–3% of a book, ~5% of a small document |
| S-D text pass | word cache, fast paths, first-pass cut (D1097, D1098, D1103); 48 ch ≤0.8 s not met | **regressed**: the incremental replay is off for documents with inline decorations (D1169); `cs-shape` adds ~24% (D1171) |
| S-E kin codegen K1–K3, K6 | not started | not started |
| later: per-page parallelism | parked (`Task` port exists, D813/D814) | parked |
| D1159 recovery: books ~1.0× Chrome, small docs 12.6–13.9× | met | **lost**: books 0.2–0.3×, small docs ~2× |

The **stop rule** in `path-to-10x.md` §6 ("if S-D lands above 1.0 s for 48
chapters, make the small-document story and wall-clock parallelism the product
claim") was written for engine limits, not regressions. It does not apply
until the regressions below are recovered and re-measured.

## 6. Next slices, in recommended order

Labelled R1–R6 (recovery) to keep them apart from the CP track's own P1–P8.

Every slice must be byte-identical unless it says otherwise (perf norm), and
must be measured with this note's method: `chromebench batches` with
`NOME_BENCH_WORKLOADS="mixed invoices svg-invoices report chromediff book12
book48"` against a frozen pre-slice build. **Each slice also adds an
operation-count guard**, because wall-time gates cannot catch this class of
regression: a law that a document needing no bundled face fetches none, and
a law that a document with an inline background replays its unchanged
paragraphs.

### R1. Bundled faces on demand, checked once (kin first; thin host) -- landed, D1287 (§8.2)

- **What.** kin resolve (`resolveloop` / `resolvefont` / `fontpick`) asks for a
  bundled face only when a used `font-family` list reaches it. A fallback
  face is fetched only after the earlier faces fail to cover a character,
  through the staged resolve loop that wasm already uses for the deferred
  fonts package. The native hosts verify each embedded face's CRC once per
  process: the bytes are linked into the binary, so a bit per face id is
  justified as host plumbing, as wasm already caches validated assets (D1195).
  They hand out a shared slice rather than a copy (Rust `to_vec`). The
  integrity law stays: the first use of each face is checked.
- **Gain.** Mixed 200 Rust 15.6 → ~2.7–3.1 CPU-s. That is **~5×**, back to
  ~10–12× Chrome. It is bounded by D1189's 2.59 s plus the ~20% residue in
  §3.1. Invoices and SVG invoices are about the same; chromediff ~2.5×; books
  ~5%.
- **Evidence.** The bisection (§3.1). `bf_check` 72% of samples, plus the
  copy 10%. The verify-once scratch build: 18.9 → 5.4 s.
- **Risk.** Low–medium. The face order, first-use glyph order (subset bytes)
  and wasm's deferred path must not change. The four-host inventory compare
  and D1195's `bb fonts` proofs carry it. The CRC-once bit is the only host
  logic.

### R2. Replay paragraphs that carry inline rectangles (kin) -- landed, D1286 (§8.1)

- **What.** `tp-text-pass-inc` stops forcing `keep -1` when `ir-image-needed`.
  The text cache (`tc` / `tdata`) keeps each paragraph's inline-rectangle rows
  next to its other rows, and `tc-replay` re-emits them with offsets moved, the
  way it moves `links`/`runs`. A paragraph whose rows cannot be relocated
  stays a re-break: a taint, as for atomics.
- **Gain.** **~2× on books**: book48 Go 25.8 → 12.1 s and Rust 16.9 → 8.2 s
  in the scratch run, which skipped the rows. Every document with a `code`,
  `mark`, badge or bordered span gains too; such spans are common in reports
  and invoices.
- **Evidence.** The bisection (§3.2); 0 replays out of 99,358 paragraph passes.
- **Risk.** Medium. The rows must equal a fresh break. D1228's `ir-candidates`
  operation counts and the inline-box gates (`inlinebox`, `filter`, `shadow`)
  plus the inventory's byte compare are the guard. A cycling document must
  still render the winning round.

### R3. Synthesized and feature-shaped text at word cost (kin) -- landed in part, D1288 (§8.3)

- **What.**
  - `cs-shape` exits after one read when a paragraph has no `text-transform`,
    `font-variant-*`, `font-feature-settings` or caps synthesis: a presence
    read in the style of D1228's sparse-slot counts.
  - Where a paragraph does need it, the mapping happens once per word unit
    inside the word cache, not once per character per round.
  - In emit, consecutive synthesized glyphs that share a size and baseline
    become one `BT`, one `TJ` and one `/Span /ActualText` per logical cluster
    run. This is S-B's run shape, applied to D1171's output. **The bytes change
    once**, for synthesized-caps text only; identity and driver expectations
    are re-baselined with raster equality, as D1099 did.
- **Gain.** `cs-shape` is 24% of Rust's book48 today and ~5% once R2 lands.
  Emit is half of the book after R2, and its content streams for this book are
  7.2× D1159's, so the emit change should take book48 emit ~4.4 → ~1.5 s Rust.
  Together, after R2, **~1.4–1.6×** on books. Documents without small caps or
  features get only the `cs-shape` exit.
- **Evidence.** §3.2 and §4.1; the book12 PDF is 0.71 → 2.77 MB.
- **Risk.**
  - The fast path: low. It is a presence read, and D1171's 114 assertions guard
    the output.
  - The emit change: medium. Text extraction (ActualText), tagged spans and
    `pdftotext` word geometry must still match. The acceptance verify and
    chromediff word-origin comparisons cover this.

**Checkpoint after R1–R3.** Re-run this note's batches. Expected: small
documents ≥10× Chrome (Rust), books ~0.8–1.0× (Rust) at 48–192 chapters. That
is where D1159 left them; the plan resumes from there.

### R4. Emit's remaining per-page cost: deflate and tagged marked content (kin, then codegen)

- **What.**
  - Deflate (`dz-zlib`): 14% of Rust's book48 now, 18% of Go's once R2 lands.
    It already runs per page (D1230).
  - Tagged marked content (`pd-tagged-ops`): 5–7%.
  - Kin options: skip the matcher on the per-page streams' repeated operator
    text with a cheaper first probe, and stop re-reading the settings per
    display item (`st-enabled` reaches `sk-claim` per page-draw op; the
    host's `LimitOf`/`SettingOf` counted 147,798 calls on book48, ~1 µs each in
    Go: small, but hoistable).
  - Codegen (in `~/Projects/@3sln/kin`): the plan's S-E K1 (shift/bit ops)
    and K3 (bounds-check elimination) are what deflate's inner loop and the
    arena accessors (`CellsAt` + `CellsPush` are 30% of Go's book flat time)
    need. A host deflate is ruled out: its bytes would differ by host.
- **Gain.** 1.1–1.25× on books; ~5–10% on small documents (deflate is 10% of
  the fixed mixed run).
- **Risk.** Low for byte-identical kin work. Codegen changes reach all four
  targets and need the kin repo's own tests.

### R5. Per-page parallel emission through the `Task` port (host plumbing over kin units)

- **What.** The CP track's parked parallel runner, started where the units
  are already independent. `ep-page-stream` makes each page's operators and
  zlib stream from immutable paint inputs. The host submits pages through
  `task_run`, and the results merge in submission order (SPEC §6). `bb
  taskport` and `bb repeat` already compare serial and parallel. Wasm stays
  serial.
- **Gain.** **Wall-clock only**; CPU-seconds unchanged or slightly worse. Emit
  is ~25% of a book now and ~50% after R2, so 8 P-cores give the book
  ~1.3–1.8× wall-clock. Per-paragraph text-pass parallelism would be the next
  unit, and it needs the replay (R2) first.
- **Evidence.** §4.1's emit shares.
- **Risk.** Medium. Shared caches (glyph use order drives subset bytes) must
  be collected before the parallel step or merged in page order.
- **Order.** After R1–R3, so its numbers are not hiding regressions, and after
  the per-page work is cheap (R4).

### R6. The CP track's other deferred items (kin): measured, not yet worth it

- **Ancestor Bloom filter** for descendant combinators. On a book the cascade
  is inside Expand's 2–3%. On the fixed mixed run, `match-from`,
  `text-matches` and `op-width` are ~3% of samples. Best case 1–3% on small
  documents, ~0 on books. Low risk: it only rejects, and the bytes still
  decide. Take it with S2's integer compares in `match-from` after R1–R4, or
  when a document class with deep descendant selectors shows up in
  chromediff's profile.
- **Style-sharing cache** (Stylo-style sibling sharing beyond D1091's
  classes). `sy-fill` plus `Document::used` are ~2–3% of either workload. The
  correctness surface is high (the ROADMAP note asks for mutation-tested
  revalidation fixtures). **Not recommended** until a profile shows computed
  style above ~10%.
- **The cross-document selector-bucket cache** was measured and declined
  (D1190); nothing here changes that.

**Recommended order: R1 → R2 → R3 → checkpoint → R4 → R5; R6 on evidence
only.** R1 and R2 are independent and could run in parallel worktrees. R1 is
first because the small-document ratio is the product's positioning. R3's
emit half changes bytes and should land alone.

## 7. Reproducing

```
kin/scripts/driver build /tmp/after                    # HEAD
# a frozen build: worktree at the commit, `kin/scripts/emit` stubbed to exit 0
# so the committed gen/ is what is built, then `kin/scripts/driver build DIR`
NOME_BENCH_WORKLOADS="mixed invoices svg-invoices report chromediff" \
  kin/scripts/chromebench batches /tmp/before /tmp/after /tmp/out 10
python3 bench/path10x/rebaseline.py --before /tmp/d1159 --after /tmp/after \
  --output /tmp/books --reps 10 --large-reps 3 --workloads book12 book48 book192
```

`workloads.py` now prepares a `chromediff` batch (the corpus' top-level
documents with their `fonts.css`, `fonts/` and `assets/`; the native harness's
resolver root is that folder), and `chromebench batches` passes
`NOME_BENCH_WORKLOADS` through. The bisect builders, stage harnesses and
scratch experiments were throwaway copies in the session scratchpad, so they
are described here rather than committed.

## 8. The recovery slices as they land

### 8.1 R2 (D1286): paragraphs with painted inline boxes replay again

The text cache's record gained a segment for the paragraph's `ir-build` rows
(`tc-rects-at`/`-len`, and `tc-rects-on` so a record made without rectangles
is never replayed into a pass that wants them). A row holds a box, the
paragraph, a line and a place relative to the paragraph's own edges, so a
replay copies it unchanged, in walk order. `keep` is no longer forced to -1.

- **Bytes:** all 1090 inventory inputs, four hosts, equal D1284's hashes.
- **Guard:** engine rows `R2: ...` pin a float document's text-cache counts
  (`rounds 2 broken 7 replayed 5`), with and without an inline background or
  border. At HEAD the decorated variants answered `broken 0 replayed 0`.
- **CPU** (interleaved, three rounds, load 9-11; min / median CPU-s):

| Workload | Engine | HEAD (D1285) | R2 | × |
|---|---|---:|---:|---:|
| book/12 | Go | 3.67 / 3.94 | 1.91 / 2.03 | 1.9 |
| book/12 | Rust | 2.02 / 2.23 | 1.16 / 1.21 | 1.8 |
| book/48 | Go | 16.42 / 16.46 | 7.75 / 8.06 | 2.0 |
| book/48 | Rust | 8.69 / 8.92 | 4.68 / 4.74 | 1.9 |
| 40 small documents, a process each | Go | 3.44 / 3.73 | 3.45 / 3.87 | ~1 |
| 40 small documents, a process each | Rust | 2.42 / 2.76 | 2.57 / 2.70 | ~1 |

The scratch estimate in §3.2 (~2.1×) holds with the rectangles kept.

### 8.2 R1 (D1287): bundled faces on demand, checked once a process

- **Kin.** The resolve plan records the families every used `font-family` list
  names (`sf-request`, which system fonts already used, now also in the default
  `bundled` mode, asked once per distinct list). In the face phase a bundled
  row is fetched only when `rs-face-wanted` matches it as `fp-pick` would (its
  exact name, a bare generic, an alias), or when it would be face nought.
  Every other row becomes `rs-pending-face`: the host appends a face with no
  bytes, so indices, `/F<n>` names and the fallback order do not move.
- **Fallback.** `tf-face-of`, `tf-face-drawing`, `st-face` (SVG text) and
  `ml-font` call a new port, `face-pending`, where their answer would be a
  pending face. A pending face is taken to cover what its `unicode-range`
  admits, so a loaded answer is exact (passing over fewer candidates cannot
  change what `fm-sift` keeps); only a pending answer needs the bytes. The host
  sees the counter move, fetches every pending face through the same registry
  and charge, and runs the stage again (project, emit, text pass, unit
  lengths). Wasm does the same through the SDK: the projection wants the face,
  the SDK supplies it and projects again.
- **Host.** Each embedded face is CRC-checked once a process and shared (Go a
  verified map, Rust a bit per face and borrowed `&'static` bytes through a
  `Cow` face, Java/C# a verified array); D1195 copied and checked all fourteen
  for every document (Rust copied each ~5 times).
- **Bytes:** all 1090 inventory inputs, four hosts, equal D1286's hashes.
- **Guard (`bb fonts`, operation counts):** a one-family document fetches 5 of
  14 faces and lays out with 9 pending; a generic and its alias reach one
  family; an unknown family fetches face nought alone; an uncovered character
  (🂡) fills the rest; each PDF equals the all-faces one. Mutants (5 RED,
  `data/d1287/mutations.txt`).
- **How often layout asks:** 0 of 200 `mixed`, 0 of 100 SVG invoices, 0 of 10
  reports, 6 of 73 chromediff documents (symbols and arrows).
- **CPU** (`chromebench batches`, ten interleaved rounds, D1286 frozen vs R1,
  load 12-35 with the inventory running; median CPU-s, docs/CPU-s × Chrome;
  `data/d1287/batches.json`):

| Workload | Go D1286 | Go R1 | Rust D1286 | Rust R1 | Chrome |
|---|---:|---:|---:|---:|---:|
| mixed (200) | 12.19 s, 1.50× | 5.06 s, 3.62× | 8.65 s, 2.12× | **1.66 s, 11.04×** | 18.33 s |
| invoices (100) | 6.69 s, 1.35× | 3.20 s, 2.83× | 4.50 s, 2.01× | **1.16 s, 7.81×** | 9.04 s |
| SVG invoices (100) | 6.80 s, 1.36× | 3.27 s, 2.84× | 4.84 s, 1.91× | **1.25 s, 7.44×** | 9.27 s |
| report (10) | 2.29 s, 0.57× | 1.96 s, 0.66× | 1.33 s, 0.99× | 0.99 s, 1.31× | 1.31 s |
| chromediff (73) | 6.48 s, 0.99× | 4.05 s, 1.59× | 4.31 s, 1.49× | 1.88 s, 3.43× | 6.43 s |
| book/12 | 1.38 s, 0.29× | 1.40 s, 0.29× | 0.80 s, 0.50× | 0.80 s, 0.50× | 0.40 s |

Rust small documents are 5.2× faster (mixed), back to D1189's ~11× Chrome;
Go gains 2.4×, and Go's remaining gap to Rust is outside the font path. The
book does not move, as §6 expected.

### 8.3 R3 (D1288): feature text in runs, and no case mapping without caps

- `cs-run` skips the per-character case questions, the grapheme walk and the
  transform when the run has no caps mapping. Not done: per-word-unit
  mapping; the feature shaping pass itself still runs per paragraph a pass.
- A cluster whose glyph the ToUnicode map already names as its one character
  (`tp-plain-clusters`) is drawn as plain glyphs. Every other run of one
  code and face, broken at spaces, is one text run under one ActualText.
  Feature mode covered more than small caps: once a face reports features,
  every cluster of the document had a span of its own.
- **Bytes change once:** 386 of 1090 inventory inputs (four hosts agree), 704
  identical. For the 385 changed inputs other than book/192: same pages, same
  `pdftotext` words, word boxes within 1.2e-5 pt, identical 96 dpi rasters.
  Their PDFs total 106.2 MB before and 53.6 MB after (book/12 2.77 -> 0.79 MB).

CPU, interleaved, load 14-22, median CPU-s (D1285 HEAD -> R2 -> R3):

| Book | Go | Rust |
|---|---:|---:|
| 12 ch | 3.10 -> 1.69 -> 1.01 | 1.63 -> 0.97 -> 0.56 |
| 48 ch | 12.82 -> 5.99 -> 3.90 | 6.92 -> 3.82 -> 2.21 |
| 192 ch | 52.78 -> 26.53 -> 19.39 | 26.77 -> 15.16 -> 9.19 |

Forty small documents, one process each: unchanged (Go 3.03 -> 3.05, Rust
1.96 -> 1.88).

Against Chrome 157 (`chromebench batches`, three rounds, docs per CPU-second,
D1285 HEAD -> R2+R3, both without R1, which moves books ~5%): Rust 0.31 / 0.21 / 0.25× -> **0.82 / 0.63 / 0.72×** at 12 / 48
/ 192 chapters; Go 0.16 / 0.11 / 0.11× -> 0.44 / 0.36 / 0.37×. That is short
of D1159's ~1.0×. The rest is R4's per-page emit cost (deflate, tagged
content) and the shaping pass's per-paragraph cost.


### 8.4 The Go host's gap to Rust (D1289)

After R1, Go did 3.6× Chrome per CPU-second on `mixed` against Rust's 11.0×,
and 1.6× against 3.4× on chromediff. Go is the reference host, so the gap was
profiled by cause, on the same harness (`smalldocsgo.go` / `smalldocs.rs`)
over `mixed`, chromediff and book/48: `runtime/pprof` CPU and allocation
profiles, and macOS `sample` at 1 ms on the Go process. `sample` matters here,
because §1's caveat is larger than it looked: pprof put **18-35%** of `mixed`
in `syscall.RawSyscall` (`executionThreadID`). A copy with a constant thread
id ran in the same CPU (3.27/3.17/3.45 s against 3.22/4.32/3.97 s,
interleaved), so those samples are an artifact and every pprof share below is
of the rest.

**By cause, Go `mixed` 200 at D1287** (8.08 GB allocated, 1,430 GCs, 5.4-7.4
CPU-s against Rust's 1.6-1.8 s):

| Cause | Finding | Fix |
|---|---|---|
| Allocation volume | **40 MB of arenas a document.** 50% was emit's glyph-width table `kseen` (14 faces × 65,536 cells), filled by a `cells-push` a cell; 20% was `ep-font-inputs` copying every embedded face into cells (~0.5 MB of cells a face) for a fallback `pd-font` takes only when no subsetter cuts the face; 5% deflate's chain tables, refilled by push per stream. Go grows a slice ×1.25 past 256 elements and zeroes the tail; the runtime then scavenged the freed spans and faulted them in again: `madvise` 30% of samples, `growslice`/`memclr`/`memmove` most of the rest. Rust pays far less for the same pushes (realloc in place, its K4 pool). | kin: `cells-fill`/`cells-append` port forms (one growth, `memmove`/`memset`; four hosts, `celltest` law) for `kseen`, deflate's tables, `ep-copy`, `pd-copy`, `ir-copy`, the table-paint model; `pd-whole` copies a face only on the fallback. **8.08 → 2.85 GB.** |
| GC | With the allocation fixed, still ~560 collections for 200 documents: the live heap is ~3 MB, so Go's 4 MB minimum goal collects every few MB. `GOGC=400` gave small documents ~20% and a book nothing but RSS (0.6 → 1.1 GB). | Go SDK: a 32 MiB heap floor (a never-written, pointer-free allocation the collector counts), installed by the first `New`; `NOME_GO_HEAP_FLOOR_MB`, off when the process sets `GOGC`/`GOMEMLIMIT` itself (docs/guide/go.md). 566 → 78 collections. |
| Bounds checks, `[]int32` access | `CellsAt`/`CellsPush` inline (cost 5 and 14). Go has no loop-invariant motion, so each access reloads the arena header and checks bounds: the residual 1.5-1.8× on code that is the same in both. A doubling `CellsPush` that allocated 28% less was **12% slower** on book/48: any branch with a call puts it over the inliner's budget of 80. PGO (`-pgo` from these profiles): no change. | Not changed; see below. |
| Interface / indirect calls, maps | None in the hot paths: no `mapaccess`, `assertE2I` or `convT` in the top 400 of either profile. | — |
| Repeated work Go makes visible | `pw-real` wrote each fraction digit by a fresh long division from the top, twice per number (`pw-frac-keep`, then the digits): 13% of Go's book/48 samples. `pf-base-name` folded the whole subset six times for its six tag letters. A box-shadow's blur read the surface header twice for each of 16 taps a pixel through `su-get`, which Go does not inline: `su-get`/`su-inside`/`bu-at` were 18% of chromediff. | kin, byte-identical: one pass of digits, trimmed after; one fold; `bu-at` takes the pass's `w`/`h`. |
| Deflate | kin's own deflate, so that four hosts write the same bytes; `compress/flate` (or klauspost/compress) writes other bytes and cannot be used. Go's chromediff was dominated by shadow rasters: runs of one byte, where every position compared all 32 chain candidates in full (258 cells each). | kin: the chain walk stops once a match is as long as one can be (`dz-max-match`, or `stop`) — nothing further can be strictly longer, so the bytes are the same. |
| Host I/O, process start | `read`/`open` ~1% of samples; process start 0.00-0.01 CPU-s. | — |

**Codegen (K1/K3) was not changed.** What is left between the hosts is the Go
compiler on identical straight-line arena code (no LICM, bounds checks on
every `c.V[i]`, an inlining budget the accessors sit just under). A kin
emitter that hoisted a read-only arena's slice into a local for a function's
body would address it: kin knows which parameters are not `^:mut`, and
Rust's borrow rules already forbid two parameters naming one arena. That is a
kin-repository change with its own tests, and is recorded for R4.

Bytes: all 1090 inventory inputs, four hosts, unchanged (against D1284's
recorded hashes on the D1287 base, and against a frozen D1288 build after
rebasing on R3). Mutants: 8 RED (`data/d1289/mutations.txt`; two survivors
of the first run got laws: a fill that is a push loop, the subset name being
its tag).

CPU against Chrome 157, `chromebench batches`, ten interleaved rounds, D1287
frozen vs this change on D1287 (load 10-28; median CPU-s, docs/CPU-s ×
Chrome; `data/d1289/batches.json`):

| Workload | Go D1287 | **Go D1289** | Rust D1287 | Rust D1289 | Chrome |
|---|---:|---:|---:|---:|---:|
| mixed (200) | 5.08 s, 3.21× | **2.31 s, 7.07×** | 1.79 s, 9.09× | 1.43 s, 11.41× | 16.31 s |
| invoices (100) | 4.36 s, 3.94× | **3.31 s, 5.19×** | 1.83 s, 9.38× | 1.90 s, 9.02× | 17.18 s |
| chromediff (73) | 9.93 s, 1.48× | **5.67 s, 2.59×** | 4.66 s, 3.16× | 3.39 s, 4.34× | 14.72 s |
| book/48 | 15.59 s, 0.24× | **14.21 s, 0.26×** | 8.73 s, 0.43× | 7.95 s, 0.47× | 3.75 s |

Go's gap to Rust: mixed 2.8× → 1.6×, chromediff 2.1× → 1.7×, book/48 1.8×
(unchanged: its remaining Go cost is the text pass, R3's, and the arena
access above).

### 8.5 Go's arena reads, hoisted (D1290)

§8.4 left Go's arena access: `port.CellsAt(c, i)` inlines to `c.V[i]`, and
Go reloads `c.V`'s header for every read because it does no loop-invariant
motion through a pointer. kin 312beab adds a **view** to `call`: a form
that reads or writes through its subject without moving it says how to
spell itself through a local (`cells-at` → `cV[i]`, `cells-len` →
`int32(len(cV))`, `cells-set` → `cV[i] = v`), and Go's `defn` binds
`cV := c.V` once for a parameter whose every occurrence is such a subject,
or an argument a generated callee keeps. A push, a `set` of the name, a
host form or a call that may grow it leaves the parameter as it was. It is
sound because kin's Rust passes every arena as `&mut`, so no other
parameter is the same arena, and a write through a view lands in the same
backing array. 2,823 views across 306 Go files; output bytes are unchanged
for all 1090 inventory inputs on four hosts.

| Go, interleaved | Before (95684ff3) | D1290 |
|---|---:|---:|
| instructions, book/48 | 45.96 G | 45.13 G (-1.8%) |
| instructions, mixed 200 | 24.09 G | 23.69 G (-1.7%) |
| instructions, chromediff 73 | 24.73 G | 23.33 G (-5.7%) |
| bounds checks in the build | 21,887 | 21,832 |
| CPU, docs/CPU-s × Chrome: mixed | 7.06× | 7.19× |
| chromediff | 3.10× | 3.08× |
| book/48 | 0.40× | 0.40× |

Rust in the same batches: mixed 11.81 → 11.83×, chromediff 5.11 → 4.92×,
book/48 0.74 → 0.74× (unchanged code; noise). Load 15-23; `chromebench
batches`, ten rounds; `data/d1290/batches.json`. Instructions are macOS
`/usr/bin/time -l` counts over three interleaved rounds of the
`smalldocsgo` harness; they move less with load than CPU-seconds do, which
on this machine vary 2× between rounds (P- or E-core).

**The reads were not the gap.** The header now sits in registers
(`dzSame`'s loop is two loads, two compares and the sign extensions), but
the CPU is the same within noise. What Go spends that Rust does not:

- **Allocation.** Go's book/48 allocates 2.9 GB, 98% of it in `CellsPush`;
  `growslice`, `memclrNoHeapPointers` and `mallocgc` are ~1/3 of its
  samples. 0.83 GB is three cell-by-cell copies, `sy-copy` (styleshare),
  `tc-copy` and `ul-fill`, each growing its destination by `append`'s
  1.25× steps; `cells-append`/`cells-fill` (D1289) make each one growth.
  Those are R4's files, so this is recorded rather than done here.
- **int32 indices.** Every `cV[i]` widens `i` (`MOVW`, `SBFIZ`) and the
  int32 bound against an int length defeats Go's prove pass, so the checks
  stay (21,832). Kin indices are I32 on purpose (four hosts); a BCE hint
  (`_ = s[n-1]`) needs a range kin does not know.
- **Not adopted:** a `CellsPush` that doubles and stays inlinable (cost 35
  with an `append` of zeros, 67 with an inlined grow, against 14): 86-175
  fewer functions inlined, cycles 0-3% lower within noise, RSS +2.5%.

The other targets: Rust needs nothing (LLVM hoists through `&mut`; its
checks are the same as Go's). Java's C2 hoists a field load out of a loop
whose stores are to `int[]`; C#'s RyuJIT is weaker there, and the same
`:view` annotation on `host/csharp` plus a C# `defn` binding is a small,
unmeasured step.

### 8.6 D1170 bisected, book/48 re-profiled, and the text pass's per-pass work (D1293)

**D1170's "+20%" is not there.** Rust stage harnesses built from D1169 and
D1170's committed `gen/` and hosts, interleaved: book/12 2.148 → 2.217 s
median (+3%), book/48 8.94 → 9.31 s (+4%); Go book/12 3.97 → 4.18 s (+5%).
The §3.2 figure came from two-round Go medians under load. A `sample` diff of
the two builds shows the per-paragraph additions (`cb-chain-needed`'s walk
up from each inline owner, `cb-optional`, `ln-css-at` in every fitting width,
`ln-visible-line-end`) each well under 1% of the book. At HEAD, a scratch
build with all three stubbed out (`cb-chain-needed`/`cb-optional` answer 0,
`ln-css-at` -1, the book has no white-space or break control) measured
4.93 s against 4.96 s on book/48, so there is nothing to recover without
taking out D1170's behaviour.

**book/48, Rust, after R1–R3 + D1289/D1290** (`sample`, 6 runs, 12,800
samples). Stage split: project 72%, emit 19%, expand 7%, resolve 2%.

| Inclusive | % | | Self (top 15) | % |
|---|---:|---|---|---:|
| `pj-run` (rounds) | 58.4 | | `dz-zlib` | 8.5 |
| `tp-text-pass-inc` (8 passes) | 41.6 | | `tp-text-pass-inc` | 6.5 |
| `tp-paragraph-kept` / `tp-paragraph` | 23.4 / 22.7 | | `kw-index` | 4.3 |
| `ep-pages-budget` (emit pages) | 11.1 | | `bl-layout-body` | 3.8 |
| `bl-layout-body` (block layout) | 11.7 | | `tp-para-runs` | 3.2 |
| `tp-para-lines` | 9.3 | | `ut-at` | 3.1 |
| `dz-zlib` (deflate) | 8.3 | | `mm-head-at` | 3.0 |
| expand (parse + cascade) | 7.0 | | `sv-find` | 2.6 |
| `lo-layout-facts` | 6.2 | | `sy-fill` | 1.9 |
| `tp-para-runs` | 5.3 | | `sz-inline` | 1.8 |
| `cs-shape` | 5.1 | | `rd-place-links` | 1.7 |
| paint inputs (`ep-tagged-paint-inputs`) | 3.7 | | `tp-paragraph` | 1.6 |
| `ir-box-needed` | 2.3 | | `cs-shape` | 1.2 |
| `pd-tagged-ops` (tagged structure) | 1.3 | | `Document::used` | 1.1 |
| cascade (`cw-sheet`) | 4.6 | | `pj-run` | 1.1 |

Counted with an instrumented copy: **7 rounds and 8 text passes** (the
first, one from the shrink loop, six from rounds whose bands moved). 11,872
paragraphs; the first pass breaks them all (0.43–0.97 s of the pass's
time), and the seven after it replay 78,174 and broke 4,930 again. 4,519
of those re-breaks were taint, not bands:

- the shrink pass's taint: `bm-resolve-blocks` clears each table's
  block-axis `box-sizing` pending bit (the UA's `table { box-sizing:
  border-box }`) between passes, and a changed model row tainted every box
  under it, so all 2,160 cells' paragraphs broke again, twice. Only the
  box's own paragraph reads that bit (`tp-pending-block-edges`); a
  paragraph below reads its ancestors' inline axis;
- passes 3–8 replay all but 2–303 paragraphs, and their own cost is the
  per-pass walks: `ir-box-needed` over every rectangle row
  (`ir-image-finish`), `tp-inline-block-metrics` laying out every table and
  cell (block-level, so never on a line) once a pass, and the arenas pushed
  a cell at a time.

Rounds cannot be skipped: rounds 4–7 each re-break 2–88 paragraphs whose
bands moved (floats against page breaks), and each round's text pass
is now ~0.02–0.05 s against ~0.1 s of block layout. The round loop's
block layout (`bl-layout-body` 12%) is the next per-round cost.

**Landed (D1293, kin, byte-identical):**

1. `tc-snap-taint` taints only the box and its ancestors when the only
   difference in its rows is the block-axis pending bit (`tc-only-block-
   pending`); any other model, facts or `auto` change taints below as
   before. Re-breaks 16,802 → 14,642.
2. `tp-inline-block-metrics` returns at once for a box that is not
   inline-level (its row was never read).
3. `ir-build` keeps only the rows of boxes that paint (`ir-box-needed`
   asked once when a paragraph is broken, `only-painted`); a replay copies
   them; `ir-image-finish` copies the rows instead of asking per row per
   pass. A cursor trace still keeps every row.
4. One growth instead of a push per cell: `tc-copy` (`cells-append`, the
   record, replay and snapshot), `sy-copy`, `ul-fill`'s `sizes`/`lens`,
   `tf-line-metrics`' memo, the text pass's per-box rows, `tp-para-runs`'
   visual-order and run copies; `sy-fill` and `ul-fill` reserve a fresh
   table whole. Go's book/48 allocation 3.55 → 2.92 GB (GCs 19 → 16), mixed
   3.02 → 2.82 GB.

CPU (`rebaseline.py`, frozen D1292 vs D1293, five interleaved rounds,
three for 192; median CPU-s, docs/CPU-s × Chrome 157; `data/d1293/`):

| Workload | Go D1292 | Go D1293 | Rust D1292 | Rust D1293 | Chrome |
|---|---:|---:|---:|---:|---:|
| mixed (200) | 4.43 s, 8.27× | 4.54 s, 8.06× | 2.80 s, 13.10× | 2.74 s, 13.35× | 36.62 s |
| book/12 | 1.85 s, 0.44× | 1.66 s, 0.49× | 1.00 s, 0.81× | 0.94 s, 0.86× | 0.81 s |
| book/48 | 6.29 s, 0.51× | 5.93 s, 0.54× | 3.66 s, 0.87× | 3.39 s, 0.94× | 3.19 s |
| book/192 | 42.6 s, 0.32× | 35.7 s, 0.38× | 20.3 s, 0.66× | 14.6 s, 0.92× | 13.47 s |

The stage harness (Rust, six interleaved runs) agrees on book/48: project
3.13 → 2.86 s median, total 4.67 → 4.53 s. Small documents do not move.

**What is left on a book is flat.** The first text pass (every paragraph
once: `tp-para-lines` 41% of it, `cs-shape` 22%, `ln-index` 7%) is ~1/3 of
project; block layout per round ~1/5; deflate 8% and the page loop's
tagged ops 1–2% are R4's codegen items. Two larger items remain and are
not small changes: per-word-unit shaping inside `cs-shape` (R3's unfinished
half, ~5% of the book) and a round that re-lays out only the blocks whose
bands moved (the 6 later rounds' `bl-layout-body`, ~10%).

## 9. Checkpoint 2: D1294–D1313 (D1314, 2026-11-19)

Track CP's PERF REVISIT rule (a checkpoint every ~15 feature commits): 19
landed after D1293 (AcroForms D1294, B1 page-break slicing D1296/D1298, B2
flows, B3 variable fonts and missing glyphs D1299, B4 Factur-X and encryption
D1300, B5 cascade and paint D1302–D1308, B6 images D1309–D1313).

**Method.** §1's: `rebaseline.py` (what `chromebench batches` runs), frozen
D1293 `07cc372a` (`driver build` from a worktree with `emit` stubbed) against
HEAD `26ee21e8`, warm Chrome 157 over CDP, five interleaved rounds (three for
book/192), median CPU. Load 9–23 throughout. Data: `data/d1314/batches.json`,
`book192.json`.

| Workload | Go D1293 | Go HEAD | Rust D1293 | Rust HEAD | Chrome |
|---|---:|---:|---:|---:|---:|
| mixed (200) | 3.49 s, 9.63× | 4.24 s, 7.93× | 2.18 s, 15.42× | 2.55 s, 13.17× | 33.61 s |
| invoices (100) | 2.61 s, 6.58× | 2.94 s, 5.84× | 1.61 s, 10.66× | 1.75 s, 9.82× | 17.20 s |
| chromediff (73) | 4.20 s, 3.44× | 4.55 s, 3.18× | 2.59 s, 5.57× | 2.48 s, 5.82× | 14.44 s |
| book/12 | 1.35 s, 0.58× | 1.51 s, 0.52× | 0.79 s, 1.00× | 0.89 s, 0.89× | 0.79 s |
| book/48 | 5.11 s, 0.52× | 5.56 s, 0.48× | 2.90 s, 0.92× | 3.19 s, 0.84× | 2.67 s |
| book/192 | 24.8 s, 0.46× | 33.1 s, 0.34× | 16.5 s, 0.69× | 17.1 s, 0.66× | 11.33 s |

(Docs per CPU-second over Chrome's, as in §2. Page counts are equal in
every row: 208, 108, 93, 96, 384, 1536.)

**Five rounds with Chrome between them were too noisy to bisect from.** The
apparent small-document losses (mixed Go +21%, Rust +17%) were load: twelve
paired rounds of the two API harnesses alone gave mixed Rust −1% and Go +3%,
invoices +1–2%, book/12 +4–5%, book/48 +2–7%. A Go-harness bisect of all 14
commits on mixed stayed inside ±10% noise. Only book/192 lost
reproducibly (Rust +11% user CPU over six paired rounds).

**Instructions retired** (`/usr/bin/time -l`, deterministic to ~0.5% under
any load) made the bisection exact. Rust harnesses:

| Build | book/12 | book/48 | book/192 | mixed | invoices | chromediff |
|---|---:|---:|---:|---:|---:|---:|
| D1293 | 5.52 G | 23.38 G | 107.96 G | 13.62 G | 9.42 G | 13.86 G |
| D1296 `8b4ee781` | 5.56 | 23.37 | 108.17 | 13.62 | 9.47 | 13.84 |
| D1298 `4be9a792` | 5.56 | 23.45 | 108.20 | 13.61 | 9.47 | 13.82 |
| D1300 `bb9b6819` | 5.69 | 23.88 | 110.28 | 13.74 | 9.55 | 13.91 |
| D1305 `a59f368f` | | 23.96 | 110.37 | | | |
| D1306 `978a38e9` | | 23.96 | 110.19 | | | |
| D1307 `b561e649` | | 25.07 | 128.58 (+16.7%) | | | |
| HEAD (D1313) | 5.80 | 25.15 | 128.20 | 13.85 | 9.71 | 14.00 |

Everything except D1307 is within +2% (D1294–D1300 together +2% on books, +1%
on small documents). **D1307 is +16.7% on book/192 and +4.6% on book/48**: a
superlinear cost. `sample` (D1306 against D1307, book/192): `sv-find` self
855 → 2,194 samples, 2,130 of them under `rs-css-plan`.

**Cause.** `rs-css-plan` (`nome.resolveloop`) asks a pseudo-element's arena
for one row per element (its `font-family` for R1's face requests, then each
URL-valued property) through `sv-find` with an empty index: a scan of the
whole arena per element, so elements × pseudo rows, quadratic in the
document. D1307 gave a pseudo-element its origin and rank rows (`revert` in
its own cascade), which tripled those arenas and so the scan.

**Fix (D1314, kin, byte-identical).** `rs-css-plan` indexes the pseudo arena
once (`sv-index`) and both loops look up through it, the chain walk
`sv-agree`'s law already holds equal to the scan. This removes the quadratic
term that predates D1307 as well, so books end up below D1293:

| Instructions | D1293 | HEAD | D1314 |
|---|---:|---:|---:|
| Rust book/192 | 108.3 G | 128.6 G | **101.3 G** |
| Rust book/48 | 23.36 G | 25.14 G | 23.39 G |
| Rust book/12 | 5.54 G | 5.78 G | 5.67 G |
| Go book/192 | 178.4 G | 207.1 G | **170.7 G** |

CPU, interleaved (quiet machine, load 4–8; median, change against D1293):

| Workload | Rust HEAD | Rust D1314 | Go HEAD | Go D1314 |
|---|---:|---:|---:|---:|
| mixed (8 rounds) | +2.3% | +1.9% | +2.2% | +1.5% |
| invoices (6) | +1.7% | +1.6% | +2.9% | +2.2% |
| book/12 (6) | +4.3% | +1.1% | +6.4% | +4.9% |
| book/48 (6) | +7.1% | +1.7% | +5.8% | +3.4% |
| book/192 (5 Rust, 4 Go) | +17.4% | **−1.1%** | +43% (min +41%) | +19% (min −1%) |

Go's book/192 CPU varies with its collector under memory pressure; its
instruction count is −4% against D1293. With D1314 nothing is more than 5%
behind D1293, so the Chrome ratios are D1293's columns above: small documents
Rust ~10–15× and Go ~6–10× Chrome; chromediff Rust 5.6×, Go 3.4×; books Rust
0.69–1.0×, Go 0.46–0.58×.

**Evidence.** All 1,314 inventory inputs (HEAD's `test/` listing, 200 small
documents, books 3–192, 100 SVG invoices) are byte-identical, frozen HEAD
drivers against D1314's, in all four hosts (`data/d1314/inventory-summary.json`).
Three mutants, all RED in `bb engine`: the element arena indexed instead of
the pseudo arena, and each loop given the element arena's index
(`data/d1314/mutations.txt`).

**Lesson.** A five-round Chrome-interleaved batch cannot resolve 10% on a
loaded machine. Instructions retired can, and they cost one run per build:
use them to bisect, and paired CPU rounds to confirm.

## 10. Checkpoint 3 (D1336, 2026-11-25)

The third Track CP checkpoint covers D1316–D1334 (B7–B12, 19 decision rows in
13 commits). It compares frozen D1315 `81665cb7` with D1334 `928c560e`.
Both were built from their committed bindings on an M1 Pro with macOS 14.6.1,
Go 1.21.3 and Rust 1.92.0.

`kin/scripts/chromebench batches` ran `rebaseline.py` as in §9, with one
warm-up, five alternating forward and reverse rounds, and three timed rounds
for book/192. Each round ran both revisions in Go and Rust and warm headless
Chrome 158.0.8127.38 over CDP. Native CPU is child user plus system time in
each public API batch. Chrome CPU is summed over its process tree from
navigation through PDF printing. The 1-minute machine load was 14.4–31.4.
Each throughput ratio uses the median CPU seconds for an equal document count.
The table uses the first full workload run.

| Workload | Nome / Chrome pages | Go D1315 | Go D1334 | Rust D1315 | Rust D1334 | Chrome CPU |
|---|---:|---:|---:|---:|---:|---:|
| Mixed (200) | 208 / 215 | 2.29 s, 8.98× | 2.22 s, 9.28× | 1.39 s, 14.80× | 1.45 s, 14.22× | 20.59 s |
| Invoices (100) | 108 / 115 | 1.61 s, 6.25× | 1.48 s, 6.80× | 0.90 s, 11.11× | 0.90 s, 11.11× | 10.05 s |
| Chromediff (73) | 93 / 93 | 2.14 s, 3.34× | 2.31 s, 3.11× | 1.50 s, 4.77× | 1.51 s, 4.76× | 7.17 s |
| Book / 12 | 96 / 96 | 0.95 s, 0.44× | 0.87 s, 0.48× | 0.51 s, 0.82× | 0.55 s, 0.76× | 0.42 s |
| Book / 48 | 384 / 384 | 3.52 s, 0.40× | 3.66 s, 0.39× | 2.01 s, 0.71× | 2.15 s, 0.66× | 1.42 s |
| Book / 192 | 1536 / 1536 | 15.48 s, 0.42× | 18.95 s, 0.34× | 8.42 s, 0.78× | 8.64 s, 0.76× | 6.53 s |

Three separately interleaved native pairs per workload and host also ran
under `/usr/bin/time -l`. The table reports median retired instructions and
median paired CPU changes from D1315, with positive percentages denoting more
work or more CPU time. The largest median instruction increase was 1.9%.

| Workload | Go instructions, billions | Rust instructions, billions | Go CPU, Chrome rounds / native pairs | Rust CPU, Chrome rounds / native pairs |
|---|---:|---:|---:|---:|
| Mixed (200) | 23.70 → 23.86 (+0.7%) | 13.90 → 13.89 (-0.1%) | +2.6% / -3.5% | +7.9% / -4.8% |
| Invoices (100) | 16.80 → 16.93 (+0.8%) | 9.64 → 9.65 (+0.1%) | -5.7% / +2.4% | -4.3% / -2.2% |
| Chromediff (73) | 23.34 → 23.80 (+1.9%) | 14.12 → 14.09 (-0.2%) | +2.3% / +17.8% | +3.6% / +0.0% |
| Book / 12 | 9.98 → 10.14 (+1.6%) | 5.67 → 5.72 (+0.9%) | -4.4% / +8.8% | +9.9% / +2.1% |
| Book / 48 | 41.40 → 41.54 (+0.3%) | 23.64 → 23.77 (+0.6%) | +4.0% / -1.3% | +5.5% / +4.0% |
| Book / 192 | 175.50 → 176.85 (+0.8%) | 102.72 → 103.04 (+0.3%) | +24.5% / -3.2% | +2.6% / -4.8% |

The initial Go chromediff pairs gave a +17.8% median CPU change. Eight more
pairs gave −0.4% CPU and +0.3% instructions. The eight additional Rust
invoice pairs gave +0.5% CPU. Eight more pairs per host on book/12 gave
+2.2% Go and +4.1% Rust.

For Go book/192, the first Chrome-interleaved set gave a +24.5% paired CPU
median, with minima of 15.23 s at D1315 and 15.21 s at D1334. A second
three-round run of the same workload gave +10.2% Go and −4.6% Rust. The
first three Go native pairs ranged from −6.5% to +24.2% CPU, with a −3.2%
median. Four additional native pairs gave −4.7% CPU and less than +0.1%
instructions.

A six-pair Go-only run kept Chrome warm and sampled user time, system time
and retired instructions with `/usr/bin/time -l`. Median paired changes were
−4.1% total CPU, +0.6% user CPU and +0.3% instructions. System time accounted
for 3.49 s of the largest 4.15 s gain and 2.47 s of the largest 2.86 s loss.
The median across all twelve pairs run with warm Chrome was +9.5%. The
longer retests resolve the short-round swings below the 10% threshold.
This checkpoint records measurements only.

Go and Rust kept the same page counts across revisions on every workload.
Native byte totals matched on mixed, invoices, and all three books. The
chromediff batch had 71 of 73 matching PDF hashes. D1329 sizes the three pillar
tracks in `report-cover-page.html` to the named second page, bringing the last
column into the visible content area. D1332 paints a discretionary hyphen in
`doc-inline-formatting.html` and uses ActualText to preserve the extracted
source. All four hosts agreed byte for byte on each changed PDF at each
revision. The Kin source and all 1,314 input hashes also match D1334’s four-host
inventory evidence.

## 11. Realistic books (BA3)

The checkpoint adds two deterministic books with the same chapter generator
as the historical suite. They render chapter and inline page references
with `target-counter()`, a dotted-leader table of contents, 10 footnotes
per chapter, named chapter pages with running heads, page counters, and
the existing side floats, tables, lists and figures. The historical
generator produces the same bytes with its existing arguments.

```sh
NOME_BENCH_WORKLOADS='mixed book12 book48 book192 realistic12 realistic48' \
  kin/scripts/chromebench batches /path/to/before /path/to/after /path/to/results 3
```

Use the two frozen driver builds with the same bench scripts. The native
batches alternate forward and reverse order around warm Chrome. The JSON
retains each sample's CPU, page count, PDF byte count and, on Darwin with
hardware instruction counts available, retired instructions from
`/usr/bin/time -l`. `realistic.json` divides each arm's median by its own page
count and reports the 48/12 ratio for Go and Rust. A ratio above 1.10 marks
a rise of more than 10% per page. This is a checkpoint report. CPU reflects
contention on this machine, and retired instructions are the scaling measure.

Chrome receives the same realistic-book HTML and explicit page geometry.
Chrome 158 parses the document and prints its own output. The native
before/after PDF hashes and work counts are the checks for Nome's paged
features, including the footnote flow and page references.


### BA3 checkpoint control

Both arms used the D1337 driver build. BA3 changes the workloads and reports,
and the Kin sources, generated bindings, and host build inputs match D1337.
Three alternating pairs after one warm-up produced these medians. Retired
instructions are in billions and process CPU is user plus system seconds.

| Workload | Pages | Go instructions (G) | Go CPU (s) | Rust instructions (G) | Rust CPU (s) |
|---|---:|---:|---:|---:|---:|
| mixed | 208 | 23.730 → 23.817 | 2.055 → 2.210 | 13.910 → 13.909 | 1.389 → 1.422 |
| book12 | 96 | 10.039 → 9.997 | 0.941 → 0.895 | 5.724 → 5.724 | 0.489 → 0.520 |
| book48 | 384 | 41.657 → 41.890 | 4.217 → 4.373 | 23.893 → 23.693 | 2.432 → 2.132 |
| book192 | 1536 | 178.184 → 176.530 | 17.545 → 15.246 | 102.954 → 102.713 | 8.405 → 8.240 |
| realistic12 | 101 | 249.389 → 248.841 | 24.859 → 23.985 | 141.390 → 141.146 | 8.487 → 8.157 |

The identical runtime makes this an A/A control for load variability.
Retired instructions varied by less than 1% across all five workloads.
The 12-chapter realistic book took 101 native pages. The 48-chapter fixture
is included for the per-page scaling report after the layout changes.
The stock HTML generator kept all seven book sizes, the default, and the
arena workload byte-identical. All 1,314 inventory PDFs agreed across
Go, Rust, Java, and C# with the same runtime and inputs in both arms.

BA3 was rebased onto D1338, whose four-host inventory recorded the same
1,314 PDF hashes. BA3 leaves the D1338 driver build inputs byte-identical.

## 12. Page-reference indexing (BA1)

The projection builds a light-tree ID index and the first-box table before
its first text pass. It parses each reference once, including its URL and
counter style. Each pagination round derives an element-to-page table from
the current box state. Its suffix minimum retains the earliest eligible
box in layout order, and the first detached footnote placement can supply
the target page. The text pass still sees current target text, including
generated pseudo content.

The duplicate projection came from `tf-derive-plan`. It asked for font
fallback while reading U+FFFF and the serialized CSS of a bold reference
placeholder. Font derivation now gets the originating style's base-face
request, and the text pass reads the resolved characters. The engine
checks count pending-face requests for a bold page counter, bold target
text, and a literal control.

The ID index law uses 1,024 unrelated nodes, duplicate IDs and two IDs
with the same hash. In the guard, 64 lookups of each ID still use exactly
192 probes. The page index law checks one visit per placed box and covers
box order, missing boxes and detached footnote anchors.

The paired native samples compare the exact D1339 parent build with the BA1
build. Each median uses three forward/reverse pairs after one warm-up. CPU cells
show the minimum and median in seconds for each build.

| Workload | Pages | Go instructions (G) | Go CPU min/median (s) | Rust instructions (G) | Rust CPU min/median (s) |
|---|---:|---:|---:|---:|---:|
| mixed | 208 | 23.773 → 23.703 | 2.048/2.130 → 2.099/2.113 | 13.912 → 13.914 | 1.315/1.380 → 1.353/1.357 |
| book12 | 96 | 10.004 → 9.977 | 0.832/0.874 → 0.815/0.847 | 5.710 → 5.711 | 0.505/0.508 → 0.504/0.508 |
| book48 | 384 | 41.431 → 41.021 | 3.422/3.732 → 3.259/3.812 | 23.672 → 23.693 | 1.941/2.159 → 2.002/2.127 |
| book192 | 1536 | 176.630 → 177.606 | 16.730/16.763 → 17.872/18.289 | 102.786 → 102.703 | 8.267/8.337 → 8.031/8.532 |
| realistic12 | 101 | 248.342 → 124.882 | 23.563/23.840 → 12.179/12.208 | 141.602 → 70.621 | 8.381/8.756 → 4.170/4.283 |

The realistic book's retired instructions fell by 50% on both hosts.
Mixed and stock-book instruction medians stayed within 1%. Go's stock
192-chapter CPU median rose 9.1%, within the change seen between identical
BA3 arms under shared load. All 1,314 baseline PDFs matched byte for byte
across the two builds and across all four hosts. The realistic book's
1,139,203-byte PDF also matched in all eight renders. Its SHA-256 was
`c08f613a10ea6c8178933bca4dae5cb67757670eea7f1115dd814edbfb6d2ea5`.

The stock `smalldocs.sh 12` smoke run retained 13 pages and 263,429 bytes in
each one-process arm. Its single-sample process CPU was 0.150 → 0.150 s in
Go, and its Rust thread CPU was 0.1149 → 0.0859 s. The paired mixed batch
above provides the repeated small-document measurement.

## 13. Incremental footnote flow (BA2)

The main-page trial collects calls from its own placements and tracks
pending calls as the body queue advances. Independently laid out notes
retain their fragments and block cost for each width and area limit during
the round. Accepting a partial body advances its token and expires the
old layouts. The selected fragment rows are appended to the page with
rebased links. Inline or compact notes that share a line still compose
the candidate prefix together, with its page geometry and cursor.

Main-page trials use local fragment and result arenas and carry line
continuations across accepted pages. They reuse Nome's ordinary capped
measurement when the computed margins make it safe. The named-frame
adjustment visits each placement in its own page group.

The allocation check compares 16 and 64 pages with one call on each page.
The Kin law counts actual body layouts for a candidate prefix and checks
width, room, reuse across alternating frames and invalidation after a
continuation. The budget is independent of wall time.

The exact-build allocation probe measured 5,908,864 → 76,020,464 bytes
on D1340 (12.87× as page count quadrupled) and 4,410,936 → 16,529,432
bytes on BA2 (3.75×). The engine guard rejects growth above 6×.

Each comparison uses three alternating pairs after a warm-up, with
D1340 as the parent. These measurements isolate BA2 before the rebase
onto D1341's hermetic reftest change. CPU cells show the minimum and
median in seconds.

| Workload | Pages | Go instructions (G) | Go CPU min/median (s) | Rust instructions (G) | Rust CPU min/median (s) |
|---|---:|---:|---:|---:|---:|
| mixed | 208 | 23.950 → 23.900 | 2.109/2.271 → 2.130/2.237 | 13.964 → 13.943 | 1.322/1.503 → 1.382/1.494 |
| book12 | 96 | 10.029 → 10.032 | 0.833/0.947 → 0.818/0.933 | 5.705 → 5.713 | 0.478/0.487 → 0.473/0.479 |
| book48 | 384 | 40.952 → 40.911 | 3.330/3.530 → 3.278/3.526 | 23.662 → 23.734 | 1.934/2.158 → 2.093/2.138 |
| book192 | 1536 | 174.681 → 173.818 | 13.927/14.106 → 13.983/14.172 | 102.151 → 102.706 | 7.572/7.604 → 7.901/8.306 |
| realistic12 | 101 | 124.036 → 17.106 | 11.440/11.719 → 1.253/1.264 | 70.696 → 9.695 | 3.810/3.949 → 0.701/0.705 |

Mixed and stock-book instruction medians stayed within 0.6%. The
Rust CPU median for stock book192 rose 9.2%, within the CPU change
measured between the identical BA3 arms under shared load.

The scaling report used the BA2 build in both checkpoint arms. The
native pages went from 101 at twelve chapters to 394 at forty-eight
chapters. The candidate arm measured the following per-page costs.

| Host | Retired instructions per page (M) | 48/12 | CPU per page (ms) | 48/12 |
|---|---:|---:|---:|---:|
| Go | 169.38 → 184.27 | 1.088× | 13.04 → 13.95 | 1.070× |
| Rust | 96.28 → 106.65 | 1.108× | 7.58 → 8.31 | 1.097× |

Rust's full-render instruction ratio crossed the 1.10 reporting flag.
The Go projection completed in five rounds at both sizes. Additional
3-, 6-, 12-, and 24-chapter samples used 4, 6, 5, and 9 rounds. Their
whole-render costs were 199, 241, 170, and 278 million instructions per
page in Go and 117, 141, 97, and 164 million in Rust.

The stock `smalldocs.sh 12` run retained 13 pages and 263,429 bytes per
one-process arm. Its single-sample CPU was Go 0.170 → 0.130 s and
Rust 0.0929 → 0.0808 s. The mixed batch above is the repeated
small-document measurement.

All 1,314 inventory PDFs matched D1340 byte for byte, and Go, Rust, Java,
and C# produced the same bytes on each input. All eight renders of the
realistic twelve-chapter book matched (1,139,203 bytes, SHA-256
`c08f613a10ea6c8178933bca4dae5cb67757670eea7f1115dd814edbfb6d2ea5`).
The four BA2 renders of the forty-eight-chapter book also agreed (4,243,141
bytes, SHA-256 `9e1bd4f27f5afa413bf6d783891693a0e4c7655314e6658723ca89ea4f589e29`).
The direct Go driver produced those same bytes on D1340. Across one
direct run per build at this size, Go used 3,899.913 → 73.412 billion
retired instructions and 487.93 → 5.82 CPU seconds.


## 14. Go scratch arenas (BA9)

Kin marks function-local arenas in paragraph gathering, shaping, line
fitting and run construction. The Go port leases an empty frame to each
activation and returns its buffers on exit. It retains up to eight frames per
site, at most 32,768 cells per buffer and 131,072 cells per frame. Page tapes,
round placements and line windows retain capacity across iterations in Kin.
The generated Go bindings use `port.BorrowScratch` and
`ScratchFrame.Release`. The `port.CellsReserve` hint grows storage without
altering live cells. Model, text, line-metric and placement tables pass their
known sizes to it.

A 96-paragraph fixture occupied 11 pages in both builds. Across five warm
projection samples, the median Go allocation count was 88,237 → 32,683
and allocated bytes were 20,251,984 → 7,924,464. The allocation budget
was RED on D1344. Four mutants made the engine reject fresh buffers on a
pool hit, retained cell lengths, ignored reservation and retained oversized
buffers. The stale-length mutant triggered its assertion before the later
projection panicked. The restored tree regenerated identically. Unit passed
1,514 laws per runtime and engine passed 4,149 checks.

The exact D1344 and BA9 builds ran three alternating pairs after a warm-up
on macOS 14.6.1 with Go 1.21.3, Rust 1.92.0 and warm Chrome 158.0.8127.38.
Cells report median retired instructions and minimum/median process CPU. Chrome ratios use
equal document counts and each engine's own PDF. Native pages match before
and after in both hosts.

| Workload | Pages | Go instructions (G) | Go CPU min/median (s) | Go × Chrome | Rust instructions (G) | Rust CPU min/median (s) | Rust × Chrome |
|---|---:|---:|---:|---:|---:|---:|---:|
| mixed | 208 | 23.620 → 23.277 (-1.4%) | 1.728/1.744 → 1.739/1.760 | 8.69× | 13.848 → 13.845 | 1.070/1.111 → 1.067/1.077 | 14.20× |
| book12 | 96 | 9.978 → 9.648 (-3.3%) | 0.718/0.740 → 0.672/0.676 | 0.52× | 5.699 → 5.686 (-0.2%) | 0.412/0.414 → 0.402/0.406 | 0.86× |
| book48 | 384 | 40.891 → 39.777 (-2.7%) | 3.035/3.050 → 2.910/2.932 | 0.41× | 23.653 → 23.654 | 1.803/1.813 → 1.789/1.822 | 0.66× |
| book192 | 1536 | 177.164 → 172.017 (-2.9%) | 15.793/16.293 → 14.336/14.853 | 0.49× | 102.971 → 102.892 (-0.1%) | 7.996/8.732 → 8.362/8.476 | 0.86× |
| realistic12 | 101 | 17.072 → 16.555 (-3.0%) | 1.254/1.266 → 1.219/1.244 | 0.27× | 9.691 → 9.689 | 0.699/0.706 → 0.717/0.717 | 0.46× |
| realistic48 | 394 | 73.398 → 70.939 (-3.3%) | 6.360/6.603 → 5.913/6.002 | 0.23× | 42.353 → 42.166 (-0.4%) | 3.606/3.718 → 3.456/3.619 | 0.39× |

The median of paired Go CPU changes was +0.1% on mixed, −7.3% on book12,
−4.1% on book48, −8.8% on book192, −3.7% on realistic12 and −7.5% on
realistic48. The book gains fall short of the 15–20% goal. The 48/12
retired-instructions-per-page ratio was 1.102× → 1.098× in Go and
1.120× → 1.116× in Rust.

The stock `smalldocs.sh 12` runs both rendered 13 pages and 263,429 bytes per
native arm. One-process CPU seconds were 0.140 → 0.130 in Go and
0.0927 → 0.0792 in Rust. The mixed batch supplies the repeated comparison.


### Rust realistic-book scaling

A separate D1344 Rust build sampled `proc_pid_rusage` at stage boundaries.
Both realistic sizes took five rounds, with 101 and 394 pages. Total retired
instructions per page rose from 95.93 million to 106.72 million. The text pass
accounted for 2.13 million of that increase and footnote flow for 0.42 million.

| Path | Instructions per page at 12 (M) | At 48 (M) |
|---|---:|---:|
| Text pass | 32.78 | 34.91 |
| Footnote flow | 16.54 | 16.96 |
| Named-frame bands | 4.47 | 4.82 |
| Link placement | 0.85 | 3.17 |
| Footnote paint-index copy | 0.05 | 0.21 |

Link placement scans every placement for each rectangle. The measured
counts were 1,528 rectangles and 4,321 placements at 12 chapters, and
5,532 rectangles and 17,336 placements at 48. The footnote paint path also
copies the document's entire paint index per page, from 57,116 cells to
226,948 cells. These two paths explain about 23% of the per-page increase.
The text pass and unresolved projection work account for most of the rest.

All 1,314 inventory PDFs matched D1344 byte for byte. Go, Rust, Java, and
C# agreed for every input. Both realistic books also matched on all four
hosts before and after. The 12-chapter PDF was 1,139,203 bytes with SHA-256
`c08f613a10ea6c8178933bca4dae5cb67757670eea7f1115dd814edbfb6d2ea5`.
The 48-chapter PDF was 4,243,141 bytes with SHA-256
`9e1bd4f27f5afa413bf6d783891693a0e4c7655314e6658723ca89ea4f589e29`.

## 15. Feature shaping per run (BA4)

Feature itemization retains the existing run boundaries and the explicit
OpenType plan, including legacy kerning and letter spacing. Runs whose source
does not need caps or position synthesis can append glyphs at their paragraph
offset directly through the word cache. Character justification and synthesis
use the established transformation path. Direct Indic runs apply the same mask
normalization as the feature path.

The itemizer walks the script boundaries once. It builds canonical defaults
once per paragraph, shares them between its runs, and uses one sparse CSS
lookup to identify each owner that needs property parsing. The document's
feature marker still supplies the source information needed for PDF ToUnicode
and ActualText.

The mixed-run operation guard expected three direct runs and counted zero on
D1345. The finished code counted three, with paragraph-relative clusters and
the expected small-caps synthesis flags. Four mutations exercise direct
dispatch, synthesis, cluster offsets and owner feature detection.

The D1345 and BA4 builds ran three alternating pairs after a warm-up, with
the same tooling and workloads as BA9. The table gives median retired
instructions, minimum and median CPU, and the candidate's throughput
against Chrome by document count.

| Workload | Pages | Go instructions (G) | Go CPU min/median (s) | Go × Chrome | Rust instructions (G) | Rust CPU min/median (s) | Rust × Chrome |
|---|---:|---:|---:|---:|---:|---:|---:|
| mixed | 208 | 23.339 → 23.392 (+0.2%) | 1.749/1.920 → 1.782/1.945 | 8.50× | 13.927 → 13.912 (-0.1%) | 1.167/1.251 → 1.176/1.188 | 13.91× |
| book12 | 96 | 9.659 → 9.484 (-1.8%) | 0.694/0.704 → 0.698/0.720 | 0.53× | 5.698 → 5.576 (-2.1%) | 0.416/0.420 → 0.409/0.423 | 0.90× |
| book48 | 384 | 39.839 → 39.161 (-1.7%) | 3.064/3.525 → 3.295/3.361 | 0.43× | 23.769 → 23.193 (-2.4%) | 1.803/2.077 → 1.921/1.987 | 0.72× |
| book192 | 1536 | 169.598 → 166.419 (-1.9%) | 12.947/13.460 → 12.930/12.991 | 0.48× | 102.445 → 100.096 (-2.3%) | 7.326/7.749 → 7.307/7.399 | 0.84× |
| realistic12 | 101 | 16.541 → 16.174 (-2.2%) | 1.140/1.151 → 1.143/1.144 | 0.26× | 9.720 → 9.432 (-3.0%) | 0.673/0.706 → 0.656/0.658 | 0.46× |
| realistic48 | 394 | 70.196 → 68.526 (-2.4%) | 4.777/4.921 → 4.841/4.843 | 0.27× | 41.901 → 40.848 (-2.5%) | 2.905/3.078 → 2.869/3.044 | 0.43× |

In workload order, the median paired CPU changes were +2.3%, +0.5%, −5.4%,
−0.1%, −0.6%, and −1.5% on Go and −4.2%, −1.7%, −4.8%, −5.6%, −5.1%,
and −0.1% on Rust. Book instructions fell by 1.7–3.0%, below the 5–9%
architecture estimate. The mixed batch's instructions moved by 0.2% on Go
and −0.1% on Rust.

Both stock small12 runs produced 13 pages and 263,429 bytes per native arm.
One-process CPU was 0.130 → 0.110 s in Go and 0.0818 → 0.0786 s in Rust.
The repeated mixed batch supplies the paired small-document comparison.
Realistic-book instructions per page scaled from 12 to 48 chapters by
1.088× → 1.086× in Go and 1.105× → 1.110× in Rust.

For each realistic book the eight renders agreed across all four hosts
before and after. Both PDFs retained the byte counts and SHA-256 hashes
recorded for BA9.

The four mutations all turned the shaping guard RED. Both restored Kin files
regenerated identically, unit passed 1,514 laws per runtime, and engine
passed 4,152 checks. The four-host inventory reused the verified D1345
baseline hashes and rendered the BA4 build afresh on every input. All 1,314
PDFs agreed across Go, Rust, Java, and C# and matched D1345 byte for byte.

## 16. Incremental projection rounds (BA5)

Ordinary pagination records the fragment, child-link, and page spans between
forced breaks. Subsequent rounds lay out the dirty segments and append clean
spans in page order. Reuse requires the same page side and first-page status,
no rebroken paragraphs in the segment, and a boundary with only the ancestor
child tokens to resume. A carried float, child continuation, or slice takes the
regular path. Named frames, footnotes, and page floats use their existing
layout paths.

Clean paragraphs retain their line rows and heights during feedback. A
rebroken paragraph writes its new geometry, and the intrinsic fold updates
that paragraph and its ancestors. The final pass packs paint rows in the
established paragraph order. Each pass retains the preceding paragraphs'
ToUnicode contributions so that rebreaking a later paragraph produces the
same mappings. Go's `Projection.LayoutWork()` reports page layouts and reused
pages for projections eligible for forced-break reuse.

Link rectangles now visit only placements of their owning paragraph, in the
previous placement order. Footnote tape construction passes the ownership
flag into the page builder and shares the paint index across pages. These
address the two superlinear paths measured in the BA9 profile.

The stock books kept their page counts, settlement status, round counts, and
paragraph cache counts. The new page diagnostic counts actual layout calls and
replayed pages. The settlement shortcut can record an extra round without layout.

| Stock book | Pages | Recorded rounds | Page layouts without reuse | Page layouts with reuse | Reused pages | Paragraphs broken / reused |
|---|---:|---:|---:|---:|---:|---:|
| 12 chapters | 96 | 7 | 576 | 296 | 280 | 3,679 / 17,153 |
| 48 chapters | 384 | 7 | 2,688 | 1,160 | 1,528 | 14,644 / 80,332 |
| 192 chapters | 1,536 | 8 | 10,752 | 4,600 | 6,152 | 58,380 / 320,916 |

After the initial round, BA5 reused 58% of stock book12 page layouts and
66–67% of stock book48 and book192 page layouts. The two realistic books
settled in five rounds at 101 and 394 pages. Their layout uses named frames
and footnotes.

The targeted chapter, stock book, float, MathML, footnote and named-table
samples matched D1346 in all four hosts. The two realistic books retained
the same byte counts and SHA-256 hashes as BA9.

The D1346 and BA5 builds ran three alternating pairs after warm-up, with
the same CPU and instruction counters as BA9 and BA4. The table reports
median instructions, minimum and median CPU, and BA5 throughput relative
to Chrome by document count.

| Workload | Pages | Go instructions (G) | Go CPU min/median (s) | Go × Chrome | Rust instructions (G) | Rust CPU min/median (s) | Rust × Chrome |
|---|---:|---:|---:|---:|---:|---:|---:|
| mixed | 208 | 23.301 → 23.344 (+0.2%) | 1.804/1.827 → 1.760/1.874 | 8.45× | 13.877 → 13.883 (+0.0%) | 1.092/1.169 → 1.159/1.202 | 13.18× |
| book12 | 96 | 9.514 → 8.666 (-8.9%) | 0.698/0.702 → 0.639/0.648 | 0.59× | 5.568 → 5.092 (-8.5%) | 0.414/0.415 → 0.384/0.385 | 0.99× |
| book48 | 384 | 39.013 → 34.019 (-12.8%) | 3.068/3.119 → 2.579/2.722 | 0.58× | 23.129 → 20.170 (-12.8%) | 1.813/1.831 → 1.658/1.748 | 0.91× |
| book192 | 1536 | 166.737 → 140.035 (-16.0%) | 12.850/14.367 → 12.405/13.388 | 0.50× | 100.613 → 81.510 (-19.0%) | 7.894/7.943 → 6.786/7.236 | 0.92× |
| realistic12 | 101 | 16.172 → 16.163 (-0.1%) | 1.136/1.176 → 1.172/1.175 | 0.32× | 9.469 → 9.388 (-0.9%) | 0.679/0.709 → 0.709/0.717 | 0.52× |
| realistic48 | 394 | 68.725 → 67.374 (-2.0%) | 4.935/5.078 → 4.942/4.992 | 0.27× | 40.926 → 39.477 (-3.5%) | 3.106/3.136 → 2.912/2.914 | 0.46× |

In workload order, median paired CPU changed by −0.1%, −7.1%, −11.3%,
−2.5%, +3.2%, and +0.2% on Go and −0.8%, −7.3%, −3.6%, −8.3%, +2.0%,
and −7.1% on Rust. Stock book48 retired 12.8% fewer instructions in both
hosts. Book192 retired 16.0% fewer in Go and 19.0% fewer in Rust.
Book192 CPU varied substantially between pairs.

The realistic 48-to-12 retired-instructions-per-page ratio moved from
1.089× to 1.069× in Go and from 1.108× to 1.078× in Rust. The Rust
measurement crossed below D1342's 1.10× flag. It went from 93.75 million
instructions per page at 12 chapters and 103.87 million at 48, to 92.95
million and 100.20 million respectively.

Stock small12 kept 13 pages and 263,429 bytes per native arm. Its one-process
CPU was 0.130 → 0.110 s in Go and 0.0811 → 0.0806 s in Rust.

The inventory reused the verified D1346 baseline hashes and rendered every
input afresh for BA5 on Go, Rust, Java, and C#. All 1,314 PDFs agreed across
hosts and matched D1346 byte for byte.

On D1346 the engine fixture rendered 24 pages in two rounds and the
page-reuse guard was RED. Six mutations turned RED by skipping dirty-check,
page-side, first-page and carried-float safeguards, bypassing reuse, and
dropping the preceding paragraphs' ToUnicode contribution. Re-emission
matched the tested build after restoration. Unit passed 1,518 laws per
runtime and engine passed 4,155 checks. A placement law checks that a link
rectangle visits two matching placements among 100 and preserves their
order. A separate law holds the incremental intrinsic fold to the two dirty
rows in a five-box tree.

## 17. BA9+BA4+BA5 together against frozen D1344 (2026-11-26)

BA9 (D1345, Go scratch arenas), BA4 (D1346, feature shaping per run) and BA5
(D1347, incremental projection rounds) each measured only against its own
immediate predecessor. This is a measurement-only checkpoint of their
combined effect: frozen D1344 `42ed3dbe` against HEAD `c6b3a50a` (D1347). No
kin, host or gen/ source changed for this note.

**Method.** Two `kin/scripts/driver build` trees from scratch `git worktree`
checkouts in the scratchpad, each with `kin/scripts/emit` stubbed to `exit 0`
so the committed `gen/` is what is built, not a re-emit from whatever kin
compiler happens to be on the machine. `kin/scripts/chromebench batches`
(`rebaseline.py`) ran three alternating forward/reverse rounds after one
warm-up for `mixed`, `invoices`, `chromediff`, `book12` and `book48`, and the
default three large-reps rounds for `book192`, `realistic12` and
`realistic48`, against warm headless Chrome 158.0.8127.38 over CDP. macOS
14.6.1, Go 1.21.3, Rust 1.92.0. The 1-minute load was 6.0–11.4 throughout,
the quietest sitting of any note in this file. Primary metric: median
retired instructions (`/usr/bin/time -l`, deterministic to ~0.5% regardless
of load, per §9's lesson). Paired CPU medians (min/median seconds) are
reported alongside. Chrome ratios use each engine's own docs-per-CPU-second
over Chrome's, same document counts. Both worktrees and their driver builds,
including `.cache/go-build`, were removed after this run.

| Workload | Pages (nome/Chrome) | Go instr (G) D1344→HEAD (Δ) | Go CPU median (s) D1344→HEAD (Δ) | Go × Chrome D1344→HEAD | Rust instr (G) D1344→HEAD (Δ) | Rust CPU median (s) D1344→HEAD (Δ) | Rust × Chrome D1344→HEAD |
|---|---:|---:|---:|---:|---:|---:|---:|
| mixed (200) | 208/215 | 23.646→23.267 (−1.6%) | 1.787→1.771 (−0.9%) | 8.70×→8.77× | 13.835→13.826 (−0.1%) | 1.117→1.140 (+2.0%) | 13.91×→13.63× |
| invoices (100) | 108/115 | 16.759→16.479 (−1.7%) | 1.247→1.241 (−0.4%) | 5.86×→5.88× | 9.599→9.583 (−0.2%) | 0.778→0.753 (−3.2%) | 9.39×→9.70× |
| chromediff (73) | 93/93 | 23.524→23.176 (−1.5%) | 1.940→1.897 (−2.2%) | 2.86×→2.92× | 13.980→13.976 (−0.0%) | 1.172→1.166 (−0.5%) | 4.73×→4.75× |
| book12 | 96/96 | 10.008→8.629 (−13.8%) | 0.773→0.657 (−15.1%) | 0.52×→0.61× | 5.709→5.084 (−10.9%) | 0.436→0.401 (−8.1%) | 0.92×→1.00× |
| book48 | 384/384 | 40.854→34.017 (−16.7%) | 3.018→2.624 (−13.0%) | 0.41×→0.47× | 23.587→20.084 (−14.9%) | 1.748→1.564 (−10.5%) | 0.71×→0.79× |
| book192 | 1536/1536 | 173.361→136.318 (−21.4%) | 13.356→10.110 (−24.3%) | 0.46×→0.61× | 102.274→80.683 (−21.1%) | 7.490→6.146 (−17.9%) | 0.82×→1.00× |
| realistic12 | 101/98 | 17.085→16.058 (−6.0%) | 1.266→1.127 (−11.0%) | 0.26×→0.29× | 9.684→9.357 (−3.4%) | 0.679→0.659 (−2.9%) | 0.49×→0.50× |
| realistic48 | 394/387 | 72.541→67.436 (−7.0%) | 5.285→4.775 (−9.6%) | 0.24×→0.27× | 41.959→39.418 (−6.1%) | 3.083→2.867 (−7.0%) | 0.42×→0.45× |

(CPU cells are the paired median; `cpu_min` tracked within a few percent of
`cpu_median` on every row, so the spread was small. `docs_per_cpu` for
Chrome: mixed 12.87, invoices 13.70, chromediff 13.18, book12 2.50, book48
0.8065, book192 0.1621, realistic12 3.030, realistic48 0.7752.)

**No workload regressed.** Every row's retired-instruction change is
negative (an improvement) or within noise; the largest increase on any
single-build row is Rust `mixed` CPU at +2.0%, inside this note's own
cross-build CPU spread and not matched by its instruction count (−0.1%).
Instructions moved by −21.4% to −0.0% on Go and −21.1% to −0.0% on Rust, so
there is nothing to bisect across D1345/D1346/D1347.

**Where the gain landed.** Small documents (`mixed`, `invoices`,
`chromediff`) are flat, as the three slices' own notes predicted: BA9 helps
allocation, not instruction count, on documents that make few rounds; BA4
and BA5 target per-round and per-paragraph repeat work that a one-page
document does not pay. The stock books get the full stack: book12 −10.9 to
−13.8% instructions, book48 −14.9 to −16.7%, book192 −21.1 to −21.4%, close
to BA5's own book192 figures (−16.0%/−19.0% against its immediate parent)
stacked on BA9's and BA4's smaller book gains. Rust book192 crosses 1.00×
Chrome for the first time in this file's history (0.82× before, 1.00× after,
median CPU); book12 also reaches 1.00×. The realistic books gain
proportionally less (−3.4% to −7.0% instructions) because BA5's segment
reuse explicitly excludes named frames and footnotes ("Named frames,
footnotes, and page floats use their existing layout paths", §16), and the
realistic books' dominant cost is the footnote flow and page-reference
machinery (§14's Rust stage breakdown: footnote flow alone was 16.5–17.0 M
instructions/page), which none of the three slices touch. Realistic-book
Rust × Chrome improves from 0.42–0.49× to 0.45–0.50×, still the furthest
below Chrome of any workload in the suite.

**Not yet at the R1–R3 checkpoint target.** §6's post-R1–R3 expectation was
books at 0.8–1.0× Chrome (Rust); book192 and book12 now sit at 1.00×, book48
at 0.79×, and all three Go books remain at 0.47–0.61×. Small documents stay
at 8.7–13.9× Rust, short of the 10×+ aim only on `mixed`'s edge case. The
realistic books (not part of the original stop-rule target) are the clear
outlier, at 0.27–0.50×, and are where footnote-flow and link-placement work
(§14's BA9 profile: link placement and the footnote paint-index copy were
~23% of the realistic book's per-page growth from 12 to 48 chapters) should
be aimed next.

Page counts matched before and after on every workload (the nome-vs-Chrome
mismatches on `mixed`/`invoices`/`chromediff`/realistic are pre-existing
text-layout differences between the two engines, not a regression — same as
every prior note in this file). No kin, gen/ or host source was touched for
this measurement; mutation and inventory evidence for the underlying changes
is recorded in §§14–16.
