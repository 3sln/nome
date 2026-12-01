# Performance checkpoint 5 (B21, 2026-11-28)

Checkpoint 5 covers D1348–D1387, the forty-odd feature commits since
[checkpoint 4](perf-checkpoint-2026-11.md#17-ba9ba4ba5-together-against-frozen-d1344-2026-11-26)
(frozen D1347 against D1344). It is required before 0.1.0. It reruns
checkpoint 4's method on the same workloads, attributes the regression it
found, fixes the one regression above 3%, and lands B21's first cheap win
(per-face pending fills).

## 1. Method

Checkpoint 4's method, unchanged:

- Two `kin/scripts/driver build` trees: the frozen checkpoint-4 commit
  `53e77ab3` (D1347's code; `kin/scripts/emit` stubbed to `exit 0`, so the
  committed `gen/` is what is built) and HEAD `c8a21c7c` (D1387).
- `bench/path10x/rebaseline.py`. One warm-up, then three alternating
  forward/reverse rounds for mixed (200 documents), invoices (100) and
  chromediff (73), and for books 12 and 48. Three rounds also for book192 and
  for realistic 12 and 48.
- Chrome 158.0.8127.38 headless, warm, over CDP, run offline. macOS 14.6.1,
  Go 1.21.3, Rust 1.92.0.
- **Primary metric: median retired instructions** (`/usr/bin/time -l`), since
  they do not depend on load. Paired CPU medians are secondary.
- The 1-minute load was 7–17 throughout. A shared GH runner is no substitute
  for this machine, so CPU cells move with load and with the other sessions
  on the laptop. Two runs of the small batches stopped at the harness's
  10 GiB free-disk guard. The mixed and invoices rows come from the run that
  completed them, and the rest from a resumed run.
- Go's instruction counts vary by about ±1–1.5% between runs because of
  garbage-collector timing. The per-commit bisection below therefore uses
  `GOGC=off` on book12/48, which reproduces to about 0.1%. Rust's counts are
  deterministic to about 0.5% without it.

## 2. Checkpoint 5 against checkpoint 4

Each cell reads D1347 → D1387. "× Chrome" is docs per CPU-second over
Chrome's, and pages/s is pages per median CPU-second.

| Workload | Pages (nome/Chrome) | Go instr (G) | Go CPU (s) | Go × Chrome | Go pages/s | Rust instr (G) | Rust CPU (s) | Rust × Chrome | Rust pages/s | Chrome pages/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| mixed | 208/215 | 23.285→23.533 (+1.1%) | 1.811→1.852 | 9.48×→9.27× | 112 | 13.847→13.957 (+0.8%) | 1.173→1.249 | 14.64×→13.74× | 166 | 13 |
| invoices | 108/115 | 16.537→16.787 (+1.5%) | 1.331→1.358 | 6.91×→6.77× | 80 | 9.618→9.728 (+1.1%) | 0.814→0.825 | 11.30×→11.15× | 131 | 13 |
| chromediff | 93/93 | 23.099→23.226 (+0.5%) | 1.904→1.848 | 3.21×→3.31× | 50 | 13.937→13.952 (+0.1%) | 1.136→1.166 | 5.38×→5.24× | 80 | 15 |
| book12 | 96/96 | 8.620→8.882 (+3.0%) | 0.652→0.691 | 0.58×→0.55× | 139 | 5.090→5.202 (+2.2%) | 0.398→0.404 | 0.95×→0.94× | 238 | 253 |
| book48 | 384/384 | 33.924→35.064 (+3.4%) | 2.583→2.732 | 0.53×→0.50× | 141 | 20.077→20.736 (+3.3%) | 1.584→1.626 | 0.86×→0.84× | 236 | 280 |
| book192 | 1536/1536 | 139.542→145.238 (+4.1%) | 12.523→11.778 | 0.49×→0.52× | 130 | 80.791→86.670 (+7.3%) | 6.188→6.478 | 0.98×→0.94× | 237 | 252 |
| realistic12 | 101/98 | 16.083→16.442 (+2.2%) | 1.133→1.148 | 0.28×→0.28× | 88 | 9.339→9.546 (+2.2%) | 0.647→0.653 | 0.49×→0.49× | 155 | 306 |
| realistic48 | 394/387 | 67.170→69.043 (+2.8%) | 4.683→4.876 | 0.27×→0.26× | 81 | 39.368→40.664 (+3.3%) | 2.794→2.995 | 0.45×→0.42× | 132 | 305 |

Every build kept the same page count and byte total on every workload.

- **Small documents** (mixed, invoices, chromediff) grew by 0.1–1.5%. That
  is within the 3% bar, and is the cost of forty commits' features: vertical
  text, the Universal Shaping Engine, ruby, emphasis, hanging punctuation,
  CJK spacing, the CMYK path and imposition.
- **The stock books regressed above 3%**, and the regression grows with the
  book: +2.2–3.0% at 12 chapters, +3.3–3.4% at 48, +4.1% (Go) and +7.3% (Rust)
  at 192. A cost that grows with the number of paragraphs times the size of
  the document is the signature of a document-wide walk run once per
  paragraph.
- **The realistic books** grew by 2.2–3.3%.
- Rust's book192 at 0.94× Chrome is back below checkpoint 4's 1.00×.

## 3. Attribution

### 3.1 Bisection by commit

Go `smalldocsgo` batch harnesses were built from each commit's committed
`gen/go` and `host/go` (no driver build). Instructions were retired on the
same book.

book192, with the default GOGC (±1.5%):

| Commit | Instructions (G) |
|---|---:|
| 53e77ab3 (D1347) | 137.1 |
| 1afdbccd (D1358) | 138.6 |
| bc6dcfb3 (D1364) | 140.5 |
| 23723e18 (D1365) | 141.5 |
| 9059592b (D1367) | 141.4 |
| 5b17ce5e (D1368) | 138.2 |
| e37e0287 (D1369) | 140.9 |
| fb69d705 (D1370) | 140.1 |
| **0fd27164 (D1371)** | **146.2** |
| 26ab50e1 (D1372) | 146.6 |
| 91209432 (D1373) | 146.8 |
| f55dfefe (D1376) | 144.8 |
| c8a21c7c (D1387) | 145.4 |

book12 and book48 with `GOGC=off` (about 0.1%):

| Commit | book12 (G) | book48 (G) |
|---|---:|---:|
| 53e77ab3 (D1347) | 8.759 | 34.339 |
| 1afdbccd (D1358) | 8.802 (+0.5%) | 34.583 (+0.7%) |
| bc6dcfb3 (D1364) | 8.827 (+0.3%) | 34.697 (+0.3%) |
| fb69d705 (D1370) | 8.879 (+0.6%) | 34.859 (+0.5%) |
| 0fd27164 (D1371) | 8.918 (+0.4%) | 35.224 (+1.0%) |
| c8a21c7c (D1387) | 8.950 (+0.4%) | 35.335 (+0.3%) |

- The single step is **D1371** (emphasis marks, hanging punctuation, Thai
  dictionary segmentation): +4.3% of book192, +1.0% of book48.
- The rest is spread evenly: about +0.3–0.7% per group of commits. Each
  feature adds a per-paragraph or per-glyph check (vertical orientation,
  USE/Indic shaping dispatch, ruby, CJK spacing and justification, the
  hyphenation registry), and none is above 1% alone.
- D1371's Go projection diagnostics (`Projection.TextCache`, `LayoutWork`) are
  unchanged on book192: 8 rounds, 58,380 paragraph breaks, 320,916 replays,
  4,600 page layouts, 6,152 reused. So no reuse was lost; the extra cost is
  inside the work itself.

### 3.2 The D1371 regression: a document-wide walk per broken paragraph

Merged CPU profiles of three book192 runs on each side of D1371 placed the
growth under `tp-paragraph`, in `HgPrepare` and `UtSparseAny`.
`hg-prepare` (kin/hang.kin) runs once per broken paragraph. It starts with
`ut-sparse-any rows (us-hanging-punctuation)`, a document-wide "does any
element set this property".

`ut-sparse-any` answers from the presence table only for slots 128–191. The
B14 slots (emphasis 200–202, hanging punctuation 203) lie past the table, so
it walks every sparse row of the document. Its own comment says it is meant
to run "once a pass, not once a paragraph". `tf-line-metrics` does call it
once a pass; `hg-prepare` calls it once a paragraph. Book192 breaks 58,380
paragraphs, so the cost is quadratic in document size.

The other suspects named for this checkpoint did not show:

- Thai dictionary path: `sg-has-thai` scans only the paragraph's own
  characters, and `sg-break-tailor` runs only for Thai.
- Emphasis: `tp-emphasis-plan` walks the paragraph's owners, and the line
  metrics read the per-pass flag.
- CJK justification (D1367) and ruby (D1369): inside the ±0.5% steps.
- Segmentation (D1373), the CMYK path (D1376/D1377), trie hyphenation
  (D1364/D1368/D1370) and the PDF/A checks: no step at D1373, at D1376/D1377
  or across D1364–D1370. These books neither hyphenate nor use CMYK.

### 3.3 Fix (B21, kin only, byte-identical)

`hg-prepare` no longer asks the document-wide question. Each inline's
`hanging-punctuation` is one binary search (`ut-at`'s sparse lookup), and a
box whose value is `none` skips the per-character `hg-kind`. The answer is
the same by construction: an empty `out` and 0 when no character may hang.

Go `GOGC=off` instructions, HEAD → fix:

- book12: 8.950 → 8.936
- book48: 35.335 → 35.156 (−0.5%)
- book192: 144.76 → 140.26 (−3.1%, default GOGC)

The paired four-host measurement of HEAD against the candidate is in §5.

## 4. Per-face pending fills (B21)

- **Before:** R1 (D1287) leaves a bundled or pack face pending until layout
  asks for it. A single ask filled every pending face, including other
  registered packs (16 MB each for CJK), and reran the stage. The parking
  lot recorded this ("Filling a pending face fills them all").
- **Recording the asks:** `face-pending(face)` now records, per face index,
  the want count at which it was last asked. There are 4,096 slots, raised by
  compare-and-swap so a slower writer never lowers a later want; an index
  past the table wants every face. The table is process-wide, like the
  counter, so another document's want can only cause a spurious fill, never
  a missed one.
- **Filling and rerunning:** a stage that asked fills every pending
  *bundled* face, plus only the optional *pack* faces (`Config.FontPack`) it
  asked for since it began, then runs again. It repeats until no face still
  pending is asked for, and each round fills at least one face, so it ends.
  A want that names no pending face fills them all, as before: a face whose
  fetch failed, or an index from another numbering.
- **Why bundled faces are filled anyway:** a first version filled only the
  asked faces of every kind. Chromediff then cost +14% instructions on Go and
  Rust: a fallback walk that finds its face one rerun at a time pays a whole
  projection per rerun. A bundled face is linked into the binary and
  verified once a process, so filling it is cheaper than another run of the
  stage. A pack face can be 16 MB (CJK) and counts against the resource
  byte grant.
- **Unchanged:** `FaceAt`, `FaceBytes`, bundles (Marshal) and the derived-face
  plan still fill everything. WebAssembly, whose faces arrive deferred one SDK
  round at a time, also still fills every pending face. With per-face fills
  there, the bundled-font binding suite's face table gained two derived faces
  and its PDF changed, which `bb wasm`'s binding render caught.
- **Code:** in each of the four hosts: Go `port.FaceWantedSince` and
  `Document.fillWanted`/`withFaces`; Rust `face_wanted_since`, `fill_wanted`
  and `refill_faces`; Java and C# `fillWanted`/`refillFaces`.
- **Why the bytes cannot change:** every read of a pending face calls
  `face-pending`. When the loop stops, every face the stage read has been
  filled, so the stage read the same faces it would read with all of them
  filled.
- **Guard (`bb fonts`, operation counts):** register the Devanagari and
  Bengali packs and render Devanagari text. The Bengali face stays pending:
  15 pending before, 1 after, and its 200,048 bytes are not charged. The PDF
  equals the all-faces one. On HEAD the same document fills all 15.
- **Mutants:** four mutants, all RED. Wanting every face, no rerun after a
  fill, and packs treated as bundled each fail `bb fonts` on that guard row or
  on "faces on demand change no byte". `hg-prepare` computing kinds only for
  `none` drops `bb engine "B14 hanging"` to 5 of 14.

## 5. Byte identity and instruction deltas of the change

**Inventory.** I rendered all 1,195 tracked `test/**/*.html` plus 10 mixed
small documents, book12 and realistic12 (1,207 inputs). Each input went
through `--stage=render` with all four hosts of the HEAD build and of the
candidate, 9,656 renders. The two builds produced identical bytes on every
input and host, the four candidate hosts agree on every input, and every
exit was 0. The only non-native byte question, wasm, is settled by `bb wasm`
(§4).

**Instructions, HEAD → candidate** (paired, three rounds):

| Workload | Go instructions (G) | Go CPU (s) | Rust instructions (G) | Rust CPU (s) |
|---|---:|---:|---:|---:|
| mixed | 23.901→24.035 (+0.6%) | 2.234→2.301 | 13.985→13.982 (−0.0%) | 1.385→1.391 |
| invoices | 16.921→16.925 (+0.0%) | 1.556→1.582 | 9.729→9.760 (+0.3%) | 0.926→0.925 |
| chromediff | 23.343→23.387 (+0.2%) | 2.271→2.317 | 14.021→13.993 (−0.2%) | 1.428→1.358 |
| book12 | 8.855→8.858 (+0.0%) | 0.831→0.792 | 5.216→5.224 (+0.2%) | 0.491→0.472 |
| book48 | 35.355→35.028 (−0.9%) | 3.625→3.433 | 20.900→20.561 (−1.6%) | 2.040→1.919 |
| book192 | 145.874→141.358 (−3.1%) | 13.070→12.621 | 87.065→83.186 (−4.5%) | 7.144→7.682 |
| realistic12 | 16.492→16.476 (−0.1%) | 1.300→1.253 | 9.609→9.579 (−0.3%) | 0.762→0.726 |
| realistic48 | 68.934→68.803 (−0.2%) | 5.148→5.140 | 40.662→40.362 (−0.7%) | 3.189→3.175 |

Page and byte totals are identical on every row. Gates ran concurrently,
with the load at 10–20, so the CPU cells are noisy.

**Net against checkpoint 4**, with D1347 → D1389 composed from the two
sittings' instruction ratios: book192 is about +0.8% on Go and +2.5% on
Rust, book48 +2.5% and +1.6%, and the small documents +0.6–1.5%. Every
workload is within the 3% bar.

## 6. Left for later B21 slices (plan)

- **The precompiled pack trie.** A NOMEPACK v1 `trie` dictionary format whose
  data is `hr-pack`'s registry blob for one dictionary. `hr-register` would
  copy its units instead of parsing TeX/pattern sources, removing the slim
  build's 0.15 s per-process parse (D1370). It needs a kin validator for
  untrusted trie units before the hyphenator walks them (bounds and node
  references), a `tools/resource_packs.py` writer and new pack digests in
  `release/packs.json`. Kin, about M.
- **S2 integer compares in `match-from`'s ancestor walk.** Thread each
  element's integer keys (`sel-el-keys`) into `match-compound`, so `.chapter p`
  rejects an ancestor by integer before comparing bytes. On book192 the
  cascade's `SelMemberSpec`/`matchFrom` is about 1% of CPU, so this is small.
- **R4 tagged-content cost** (5–7% of a book). Emit's tagged marked content
  re-reads structure per run, and deflate is 14–18%. This is BA8 together
  with S-E's K1/K3 codegen, which needs the kin repo and the owner's say-so.
- **A presence table wide enough for B14's slots.** `ut-sparse-any` still
  walks every sparse row for slots 192–205. It now runs once a pass, but a
  wider table (one cell per extra slot) would make it O(1). The arena's
  footer width is read by `ut-sparse-count`, `footpara` and `substitute`, so
  widening it needs those readers moved together.
- **Wasm per-face fills.** The SDK's deferred rounds must want only the asked
  faces, and the derived-face plan must not run between partial fills.
- **The remaining ~2% of book growth.** It is spread across D1353–D1385's
  per-paragraph feature checks. BA6 (per-pass constants once) is the slice
  that reclaims it: hoist each feature's "does this document use it" to once
  a pass, as `tf-line-metrics` already does for emphasis.
- **BA6–BA8, BA10 and S-E codegen** stay as planned in
  [book-architecture.md](book-architecture.md), now behind this checkpoint.

## 7. Slice 2 (D1393)

HEAD D1391 `f493331b` against D1393, `bench/path10x/compare.py`'s native
arms only (three alternating rounds after a warm-up, median retired
instructions; Chrome not rerun). Load 15–28 throughout.

**What landed.**

- *Precompiled pack tries.* NOMEPACK v3's kind 5 carries the ten bundled
  dictionaries as trie units; `hr-trie-check` validates them (bounds,
  termination by an exact preorder extent check, alphabet size and order,
  depth 64, root addresses, entry bounds, points) and `hr-register-trie`
  copies them. A slim build registering `hyphenation-bundled` and rendering
  test/hyphen/bundled.html: Go 1.96G → 0.23G instructions, Rust 1.08G →
  0.14G, the same PDF. The pack shrinks from 1.55 MB to 0.71 MB.
- *Inline SVG.* `sl-styled` copied every SVG root into each inline root's
  copy: n SVGs, n² root copies, each restyled, packed, hashed and projected.
  It now carries only the roots the copy references (every root when one
  holds a `<style>`). 120 inline SVGs: Go 392.5G → 8.9G instructions,
  31.5 s → 0.73 s user (0.26 s → 6 ms an SVG). The same bytes.
- *Small host and kin cleanups* that the profile pointed at but whose
  effect is within noise: the Go port's frame lookup (0.51 → 0.28 µs a
  setting or limit read, 620,000 reads a book192) and `lb-prepare`'s table
  reservation.

**What was measured and set aside.**

| Item | Measurement (book192, Go) | Verdict |
|---|---|---|
| S2 ancestor-walk integer compares | 158,594 of 5,528,788 compound matches come from the ancestor walk | < 0.1%; not landed |
| Presence table for slots 192–205 | `ut-sparse-any` called 8 times, 84,416 rows walked in all | not worth the arena change |
| R4 deflate | ≈ 4% of CPU (pprof), `dz-tokens` 75% of it | no host deflate proposed |
| R4 tagged content | `st-enabled` read 1,539 times; Darwin pprof's 8.7% in the thread-id syscall is sampling bias | port lookup made cheaper |

The cascade's real cost is its member checks: 2,824,244 `sel-member-spec`
calls and 1,660,444 `:is()`/`:not()` argument matches a book192. That is
the next cascade lever, not S2.

**Instructions, HEAD → D1393** (pages identical on every row):

| Workload | Go (G) | Rust (G) |
|---|---:|---:|
| mixed | 24.035→23.868 (−0.7%) | 14.073→14.059 (−0.1%) |
| invoices | 16.920→16.904 (−0.1%) | 9.773→9.770 (−0.0%) |
| chromediff | 23.659→23.749 (+0.4%) | 14.041→14.056 (+0.1%) |
| book12 | 9.098→9.037 (−0.7%) | 5.328→5.349 (+0.4%) |
| book48 | 35.559→35.544 (−0.0%) | 21.086→21.031 (−0.3%) |
| book192 | 147.048→147.654 (+0.4%) | 85.947→85.862 (−0.1%) |
| realistic12 | 16.913→16.829 (−0.5%) | 9.813→9.824 (+0.1%) |
| realistic48 | 70.721→70.523 (−0.3%) | 41.556→41.496 (−0.1%) |

None of these workloads registers a pack or has an inline SVG. The rows
are within Go's ±1% run-to-run noise and Rust's ±0.5%.

**Byte identity.** 1,208 inputs × four hosts × both builds (9,664 renders):
identical, the hosts agree, every exit 0.

**Owner decision.** Packs carry compiled tries only for the ten bundled
dictionaries, which a default build already ships compiled. Whether the
other hyph-utf8 files (GPL, LPPL variants and others) may ship compiled in
packs is a licence question.


## 8. Slice 3 (D1395)

Main D1394 `a8470c0c` against D1395, measured with `bench/path10x/compare.py`'s
native arms only: a warm-up, then three alternating rounds, median retired
instructions; Chrome was not rerun. Load was 15–30 throughout, so the CPU
cells are secondary.

**1. The cascade's member checks.** A subject compound with no `#id`,
`.class` or type went in the any-element bucket, so every element asked
every such member. The user-agent sheet has about twenty of them: `[dir=ltr
i]`, `[hidden]`, `[popover]`, `:link`, `:visited`, `:heading(1)` and others.
Members whose ancestors needed an attribute that no element carried were
asked too (`table[rules=all i] > tr > td`, the presentational hints'
`:where(p[align=left i], ...)`). A Go counter build found 37.4 member checks
an element on book48 (708,214 for 18,922 elements). Two pre-filters, both
over-inclusive by construction:

- *Keys for an any-element subject* (`sel-subject-hint`, kin/selectors.kin).
  The first attribute's name goes in kinds 4 and 5: folded for an HTML
  element and as written for another, the way `simple-matches` folds.
  `:link` and `:any-link` need `href`. `:heading` and `:heading()` need an
  HTML `h1`-`h6`, so they go in those six type buckets. `ns|*` needs its
  namespace (kind 6). A compound with `:visited`, `:target`, `:hover`,
  `:focus` or `:active` goes in no bucket, because `pseudo-matches` answers
  0 for them. The element side pushes the heads of its attribute names'
  buckets (`sel-el-attr-keys`; `cel` gains a fifth cell per position) and of
  its namespace's.
- *The document's key set* (`sel-keyset-add`, `sel-may-match`). `cw-begin`
  hashes each element's name, `id`, class words and attribute names into a
  4,096-cell set. A member one of whose compounds needs a key the set lacks,
  or holds a never-true pseudo-class, is in no bucket. An `:is()` or
  `:where()` there is dead only when every alternative is dead, and `:not()`
  needs nothing.

Member checks on book48 fell from 708,214 to 112,298, and `:is()`/`:not()`
argument matches from 67,348 to 3,792. Of what is left, 37,844 are the two
`::footnote-call` and `::footnote-marker` members, which hold of every
element; the rest are checks that match.

**2. BA6 and BA8 (part).**

- *Line metrics a projection.* `tf-line-metrics` measured every element's
  face, line height and alignment once a pass, and a book makes eight
  passes. The nine cells an element (`em`) read only the rows, sizes,
  lengths, faces and face memo, which are constant for a projection, and
  not the model. So `pj-run` keeps them in `tlmemo` across its passes. The
  per-box half, which reads the model, still runs every pass.
- *A zero radius.* `pf-radii` tokenized and evaluated every box's eight
  `border-*-radius` halves. On the books every one is the interned `0`.
  `ul-radius-half` answers a bare `0` as a length of nought, which is what
  the tokenizing path answers for it.

A Go ablation on book48 put each at about 2% of instructions.

**3. BA10.** The design is in [break-in-layout.md](break-in-layout.md). It
did not land: every stock book cycles today, so breaking text inside layout
changes its bytes, and this slice must keep them. The byte-identical first
step (splitting `tp-paragraph`) is an L of its own.

**Instructions, main → D1395** (pages and bytes identical on every row;
pages/s is pages per median CPU-second):

| Workload | Go (G) | Go pages/s | Rust (G) | Rust pages/s |
|---|---:|---:|---:|---:|
| mixed | 23.862→20.819 (−12.8%) | 102→116 | 14.143→12.377 (−12.5%) | 155→159 |
| invoices | 16.889→13.952 (−17.4%) | 72→86 | 9.831→8.088 (−17.7%) | 119→137 |
| chromediff | 23.697→22.576 (−4.7%) | 42→40 | 14.113→13.614 (−3.5%) | 68→64 |
| book12 | 9.067→8.285 (−8.6%) | 128→134 | 5.345→4.866 (−9.0%) | 222→225 |
| book48 | 35.804→32.502 (−9.2%) | 121→133 | 21.143→19.139 (−9.5%) | 203→223 |
| book192 | 149.038→137.303 (−7.9%) | 92→104 | 85.867→80.071 (−6.7%) | 186→185 |
| realistic12 | 16.999→16.198 (−4.7%) | 65→71 | 9.825→9.383 (−4.5%) | 126→120 |
| realistic48 | 71.705→68.222 (−4.9%) | 57→61 | 41.799→39.745 (−4.9%) | 104→108 |

**Byte identity.** `kin/scripts/overflow-inventory`, four cohorts: 1,502
inputs (every tracked test/ HTML file, 200 small documents, books of 3 to
192 chapters, 100 SVG invoices) x four hosts x both builds, 12,016
renders. Every PDF is identical, and the four hosts agree on every one.

**Mutants.** Six mutants, all RED. An HTML element pushing its attribute
keys unfolded, the key set lacking attribute names, and the namespace bucket
ignoring the element side each fail `bb cascade` on its new D1395 cases
(fourteen cases: folded and unfolded attribute names, `:link`, `:heading`,
`:visited`, `svg|*`, `:where()` and an ancestor's attribute). A dead first
`:is()` alternative killing the list, `:heading` missing `h6`, and a wrong
`href` key each fail the new cascadelooptest laws. The radius fast path and
the line-metrics memo are equal to the code they replace by construction
(same inputs, same answer). The inventory is their evidence.

**Left.** The two footnote pseudo-element members (2 of the 5.9 checks an
element now makes) and their two match rows an element. The rest of BA6
(`cs-configs` per style class, the ASCII UAX #14 pair table, the per-pass
feature questions). BA7. BA8's other paint inputs and R4. BA10's four
slices.

## 9. Slice 4 (D1398)

Main D1395 `bab1a882` against D1398, measured with `bench/path10x/compare.py`'s
native arms only: a warm-up, then three alternating rounds, median retired
instructions. Load was 15–30 throughout, so the CPU cells are secondary.
Data: [data/d1398/perf.txt](data/d1398/perf.txt).

**1. The footnote pseudo-elements.** The user-agent sheet's
`::footnote-call` and `::footnote-marker` hold of every HTML element. The
match itself is cheap: an ablation that dropped both members from the
buckets saved 0.3% of book48. They stay matched for every element, because
`PseudoWinner` and `PseudoValue` answer them for any element, as they do
for `::before`. Which element is a footnote (`float: footnote`) is known
only after every sheet has been matched, so a bucket cannot use it.

The cost was downstream. Once a document had one active note,
`gn-generate` cascaded both pseudo-elements for every element
(`cw-pseudo`). Each note then scanned the whole arena for its own rows,
which made the work grow as notes times elements. Now `cw-pseudo-at`
cascades the two pseudo-elements for each note's position alone. The rows
are the same ones, in the same order, so the bytes cannot change. The
stock books have no notes. On realistic48 (footnotes on every page) this
saves 7.2% of instructions in Go and in Rust.

**2. BA6: ASCII line breaking without the rule chain.** `lb-prepare`'s
table and the UAX #14 rule chain were 2.4% of book48's instructions (a
doubling ablation). Most of that work was between two characters whose
answer the chain reads from their two classes alone.

- `ln-ascii-break` answers any pair of printable ASCII characters. It
  returns -1, so that the chain decides, wherever a rule reads further:
  - LB15c: a space before IS.
  - LB20a and LB21a: a hyphen whose preceding character is not ASCII.
  - LB25's walks: SY, IS or a closer before PR, PO or NU, and PR or PO
    before OP.
- A space's answer also reads the last character before its run of spaces
  (`pre`), for LB8, LB14 and LB15a.
- `ln-index` builds the chain's table only when the chain is asked. A
  paragraph of plain ASCII prose never builds it.

The laws (`lineindextest`, three targets) check two things:

- `ln-ascii-class` equals `lb-class` on all 95 printable characters.
- Every fast answer equals `lb-break-between-t`'s, for every printable pair
  in 28 contexts before × 11 contexts after (2.8 million positions). The
  contexts are chosen so that each rule reading beyond the pair has
  something to read: ZW, an initial quote, an opener, a closer, a number
  with separators, a Hebrew letter, a mark, a space, a final quote, an
  ideographic full stop.

Three mutants each turn the laws red: no LB14 opener check, no guard for a
non-ASCII character before the run, and no LB25 walk after SY.

- *Per-style-class `cs-configs`*: measured, not landed. It is 0.57% of
  book48's CPU samples, 37% of that in `ut-primary-lang`. A memo keyed by
  style class would also have to key on `lang`, which is an attribute and
  not part of the style.
- *Per-pass feature questions*: none is left that walks the document.
  Every per-paragraph presence check in `tp-paragraph` (`ff-style-active`,
  the `hyphenate-*` and `initial-letter` counts, `vt-active`) reads the
  presence table in constant time. `ut-sparse-any`, the one that walks the
  sparse rows, runs once a pass.

**3. BA7: not attempted.** Glyph rows by reference changes every run
reader: `tp-para-runs`, the text cache's record and replay (`tcCopy` and
`TcRecord`, 4% and 3% of book48's CPU samples), round's fragment copies and
dlbuild. Keeping that byte-identical in four hosts is more than this slice
had room for. `tp-para-runs` is 4.9% of samples, 66% of it in
`cells-push` and `cells-append`, which is what BA7 would remove.

**4. BA8: measured, not landed.** `pf-paint-boxes`, `pf-backgrounds`,
`pf-borders` and `pf-radii` together cost 2.4% of book48's instructions (a
doubling ablation). Since D1395 no tokenizing is left in them. The cost is
spread over each box's slot reads:

- `ul-alpha`, `ul-line-width` and `ul-box-edge` read the used-length arena.
  On CPU they mostly cost cache misses, not instructions.
- Each box also makes about fifteen `ut-word` keyword matches.

A memo keyed by a text's interned offset would remove the keyword matches,
the way `pf-colour-memo` does for colours. That is the next BA8 step.

**5. BA10a: not attempted** (an L, as section 8 says).

**Instructions, main → D1398** (pages and bytes identical on every row):

| Workload | Go (G) | Go pages/s | Rust (G) | Rust pages/s |
|---|---:|---:|---:|---:|
| mixed | 20.773→20.650 (−0.6%) | 115→117 | 12.326→12.275 (−0.4%) | 176→175 |
| invoices | 13.942→13.834 (−0.8%) | 86→88 | 8.082→8.051 (−0.4%) | 135→137 |
| chromediff | 22.540→22.364 (−0.8%) | 44→46 | 13.488→13.507 (+0.1%) | 70→73 |
| book12 | 8.292→8.191 (−1.2%) | 134→138 | 4.859→4.798 (−1.2%) | 225→242 |
| book48 | 32.406→32.093 (−1.0%) | 137→137 | 19.128→18.963 (−0.9%) | 226→226 |
| book192 | 137.556→136.038 (−1.1%)* | 110→96 | 78.747→78.087 (−0.8%) | 214→209 |
| realistic12 | 16.094→15.800 (−1.8%) | 77→78 | 9.336→9.079 (−2.7%) | 136→129 |
| realistic48 | 68.066→63.160 (−7.2%) | 65→70 | 39.700→36.843 (−7.2%) | 114→120 |

\* Seven further alternating rounds. The three-round median was +1.6%,
inside Go's ±2% spread on book192: its eight samples ran from 132.99G to
138.65G.

**Byte identity.** `kin/scripts/overflow-inventory --expect-after-identical`
ran in four cohorts over the same 1,502 inputs as D1395: every tracked
test/ HTML file, 200 small documents, books of 3 to 192 chapters and 100
SVG invoices. Each ran on four hosts with both builds, 12,016 renders in
all. Every PDF is identical, and the four hosts agree on every one
([data/d1398/inventory-summary.json](data/d1398/inventory-summary.json)).

**Mutants.** Six, all red ([data/d1398/mutations.txt](data/d1398/mutations.txt)):

- `bb engine footnote` fails for each of three footnote mutants: the call
  cascaded at the first element instead of the note, no marker rows, and
  the marker cascaded as the call.
- `lineindextest` fails for each of the three ASCII mutants listed in
  part 2.

**Left.**

- BA8's keyword memo for the paint inputs, then R4.
- BA7.
- BA10a–d.
- `cs-configs` per style class, if `lang` can join its key.
- S-E.

## 10. Slice 5 (D1403)

HEAD D1401 `43f848e9` against D1403, measured as in section 9:
`bench/path10x/compare.py`'s native arms, a warm-up, then three alternating
rounds, median retired instructions (load 15–25). Data:
[data/d1403/perf.txt](data/d1403/perf.txt).

**1. The SVG filter raster island.** D1401 made a filter-heavy document
about four times slower. The new workload `filters` is
[data/d1403/filterset.py](data/d1403/filterset.py)'s 40 documents. Each has
one inline SVG with five filtered elements: an feImage graph (an element and
a data: PNG), a pattern fill and a stroked path under hueRotate and a blur,
a FillPaint gradient blur, and a drop shadow through offset, composite,
morphology and blend.

Darwin's `pprof` was no guide here. It put 60–67% of the samples in the
port's thread-id syscall, which a counter showed ran 97,110 times for the
whole set. The steps below were found with `sample` and with instruction
counts of ablated builds.

Go instructions on the set, step by step (each step the same bytes):

| Step | Go (G) |
|---|---:|
| HEAD | 151.1 |
| fills, appends, the group skip, pinned tables, indexed blur | 33.6 |
| a Form picture joins only its border's device box | 23.5 |
| the colour matrix in locals | 22.4 |
| the blur's taps read by pixel offset | 22.0 |

- **The pattern source was most of it.** `rdl-pattern-form` draws the
  pattern's Form once a cell. Each cell was an `rdl-picture` with a group
  the size of the island (zeroed by a push a channel) and a join over every
  pixel of it, through `su-composite`. One document charged 12 million
  pixels this way. Three changes, each the same arithmetic:
  - `su-new-budget` fills its zeros at once (`cells-fill`).
  - `su-group` skips a transparent source pixel when the operator keeps the
    backdrop there (`su-fb` of nothing is 255). Then `fa` is nought and each
    channel is su-mul(255, cb), which is cb. The source is read by index.
  - A Form picture's paint is all under its border clip. `rdl-shape` writes
    that clip's coverage only inside `rdl-bounds` of the same edges, so the
    group is transparent outside them, and `rdl-join-within` joins that box
    alone.
- **The colour-space tables are data.** `fq-luts` computed 512 sRGB powers
  for every island. `fq-tolin-table` and `fq-fromlin-table` hold the
  answers, and the law `test-fq-luts-pinned` holds them equal to
  `fq-luts-compute`, the arithmetic kept.
- **Copies and zeros in bulk.** `fq-zero`, `fq-copy` and the result arenas
  use `cells-fill` and `cells-append` instead of a push a cell.
- **`fq-matrix`** made two arenas a pixel. It now keeps the four rows in
  locals.
- **The blur** (`bu-pass`) reads a line by its base and stride. `bu-off`
  finds where a tap's pixel starts, or -1 off the line, once for all four
  channels. `bu-put` writes the pixel `su-set` would, without reading the
  header again.

Measured, not landed: the mean by a reciprocal (m = ceil(2^54/span), exact
for every span a window has). It cost Go 5.5% more instructions, because a
division is one instruction on arm64. Rendering each pattern cell on a
surface the size of its box would remove the last full-island zeroing, but
the device points round half away from zero, so a shifted origin can round
a point differently. It needs the origin carried past the rounding through
every `rdl-*` reader.

**2. BA8: a keyword once a text.** `ut-word-memo` (kin/usedtext.kin) keeps
`kw-index`'s answer for each interned text start, with its length and the
table asked. Two texts start at one offset only when the first is empty,
which is never kept. A start asked of another table is asked again. The
four paint-input passes go through it: `pf-hidden-memo`,
`ut-border-style-memo`, and `position` and `float` read once a box in
`pf-paint-boxes`. `pf-borders` passes the style it has read to
`ul-line-width-styled`, so it does not read it again. This removes 858,000
of book48's 4,986,461 `kw-index` calls. The paint inputs' share was mostly
slot reads, not keyword matches, so book48 moves 0.6–0.7%. The rest of the
calls are layout's: `lo-facts-row` 527,000, `ul-box-edge` 491,000,
`ut-border-style` from table and box painting 279,000, and `lo-flex-cells`
256,000.

**3. R4: measured, not landed.** A first probe in `dz-find` (with no match
yet, a candidate that differs at its third byte is not compared) removed
12,123 of book48's 3,184,195 `dz-same` calls (0.4%). A chain's candidates
almost all share their first three bytes. `st-enabled` is read once a page
(D1393). What R4 has left is S-E's K1/K3 codegen in the kin repository.

**4. `cs-configs` per style class: not landed.** `lang` is an attribute
inherited through an ancestor walk (`ut-primary-lang`, `ut-ot-language`).
It is not part of the computed rows. To key on it, a pass would have to
give every element a language id first, and that is not clean enough for
0.57% of book48.

**Instructions, HEAD → D1403** (pages and bytes identical on every row):

| Workload | Go (G) | Rust (G) |
|---|---:|---:|
| mixed | 20.632→20.598 (−0.2%) | 12.265→12.245 (−0.2%) |
| invoices | 13.840→13.747 (−0.7%) | 8.032→7.962 (−0.9%) |
| chromediff | 22.457→20.790 (−7.4%) | 13.519→12.830 (−5.1%) |
| book12 | 8.254→8.167 (−1.1%) | 4.806→4.784 (−0.4%) |
| book48 | 32.124→31.901 (−0.7%) | 18.970→18.859 (−0.6%) |
| book192 | 135.341→135.563 (+0.2%)* | 78.263→78.483 (+0.3%)* |
| realistic12 | 15.597→15.568 (−0.2%) | 9.054→9.029 (−0.3%) |
| realistic48 | 62.877→62.989 (+0.2%)* | 36.808→36.763 (−0.1%) |
| filters | 151.332→22.168 (−85.4%) | 89.933→13.799 (−84.7%) |

\* Inside the run's spread. Rust's book192 samples run from 77.35G to 78.86G
across both arms, and nothing in this change runs more often on a book.

Filters at pages per median CPU-second: Go 3 → 21, Rust 7 → 31.
Chromediff's shadows and filters go through the same surfaces.

**Byte identity.** `kin/scripts/overflow-inventory --expect-after-identical`
ran in four cohorts over D1395's input set, now 1,503 inputs with one more
tracked test file (HEAD against this build, four hosts each, 12,024
renders). Every PDF is identical, and the hosts agree on every one
([data/d1403/inventory-summary.json](data/d1403/inventory-summary.json)).
The 40 filter documents ran through the same four hosts and both builds:
320 renders, all identical.

**Mutants** ([data/d1403/mutations.txt](data/d1403/mutations.txt),
`kin/scripts/d1403-mutations.py`): see the D1403 row.

**Left.**

- BA7.
- BA10a–d.
- A keyword memo for layout's `ut-word` readers. That means threading a memo
  through `lo-facts-row`, `ul-box-edge` and the flex cells, about 0.5% of a
  book.
- The pattern cell on its own surface, if the origin can be carried past the
  rounding.
- S-E.
