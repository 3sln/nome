# Projection arena lifetime

C3 / P8.8, D1201, measured locally on 2026-10-29. The reset boundary is
specified in SPEC §2.2. This experiment changes temporary build copies only;
the production kin and all four host implementations are unchanged.

## Workload and method

`bb bench-doc --arena --projection-only --pages 50000 --runs 3 --output DIR`
generates `benchbook.py --pages 50000`: one preformatted line per 256px-square
page in 500 paragraphs of 100 lines, with a first-page reference to the final page. The reference forces a
second actual pagination pass (the settling counter alone can include a
synthetic repeated state). The bounded paragraph size isolates fragment lifetime from DOM
size and avoids quadratic scanning of one paragraph over 50,000 pages. This is a page/fragment stress test, not a representative 50,000-page
book's DOM or a claim that every document of that length fits the defaults.
The usual chapter-based `bench-doc` remains unchanged.

Each run is a fresh process. `/usr/bin/time -l` measures process peak RSS,
wall time, user CPU and system CPU on macOS; the recorder uses `-v` on Linux.
The three pairs alternate reset/retain order. RSS includes expansion,
resolution, projection and serialization of the winning projection transcript;
it excludes compilation, PDF emission and the Python recorder. The transcript
contains lengths and every cell of fragments, links, page roots, winning state,
text, glyph runs and Unicode mappings. Every host/mode/repetition must agree.

The experiment retains the previous backing buffers of nine round-owned
arenas at `rd-printed-break` entry: fragments, links, results, struts, child
scratch, page fragments, continuation tokens, fragment-page indices and state.
The reset arm reuses their existing buffers. The retain arm moves nonempty
buffers to a process-owned retention list and starts fresh buffers before the
usual logical resets. Thus it models withholding round-end reclamation without
making stale indices address previous-round data. Merely deleting `cells-drop`
corrupts the model and is not a valid comparison. This comparison covers these
nine arenas, not every temporary allocation within a round.

Counters record `Cells` creation and backing-buffer allocation/growth through
the port, from process start through the last projection round. They are actual
arena events, not estimates from RSS, GC counts, page faults, or total runtime
object/malloc counts. Java/C# start each arena with a 16-cell array; Go starts
empty, and Rust also reuses its bounded existing small-buffer pool. Counts are
therefore comparable between modes within a host, not between runtimes as an
allocator ranking. Instrumentation is identical in both modes.

`bb arena-check` repeats the experiment at 64 pages and emits PDFs. It requires
both PDF `/Count` and the projection's count to be 64, repeated round activity,
nonzero allocation measurements, active retention, extra replacement-buffer
allocations, identical PDF bytes in all eight host/mode arms and RSS below
8 GiB. Three mutations disable those independent controls in turn; receipts
and restoration evidence accompany the final gate results.

## Results

| Host | RSS MiB reset min / median | RSS MiB retained min / median | Buffer allocations reset / retained | Arena objects | CPU s reset / retained median |
|---|---:|---:|---:|---:|---:|
| go | 129.0 / 135.1 | 159.9 / 161.0 | 200,144 / 200,323 | 51,255 | 1.63 / 1.65 |
| rust | 83.4 / 88.8 | 100.6 / 106.5 | 1,658 / 1,766 | 51,259 | 0.92 / 0.94 |
| java | 487.3 / 556.8 | 474.9 / 494.7 | 139,067 / 139,161 | 51,240 | 5.75 / 5.61 |
| csharp | 198.7 / 204.9 | 212.2 / 223.5 | 139,067 / 139,161 | 51,240 | 2.87 / 2.87 |

All 24 projection transcripts have SHA-256
`53a7e737e9e46b1c3df22fb17ae6ff0cd1030659e85dfce49db5f424e5d8b0ab`.
Retaining previous rounds keeps **3,803,056 extra cells** live (14.5 MiB of
logical integer payload, plus spare capacity). Allocation counts are stable
across all three repetitions. Java RSS is noisier than the arena payload;
collector/heap commitment and transcript I/O remain part of process RSS. These
three samples support retaining the existing reset policy, not a cross-runtime
performance ranking or a new allocator abstraction.

The complete document is also measured end-to-end with the same command
without `--projection-only`. It includes expansion, resolution, projection,
PDF emission and the existing driver's decimal byte transport. Its peak RSS
therefore includes the writer and output buffering as well as live arenas.
The allocation counters above deliberately stop at the projection boundary.

| Host | Full-render RSS MiB reset min / median | Retained min / median | User CPU s reset / retained median |
|---|---:|---:|---:|
| go | 315.9 / 317.4 | 263.7 / 270.5 | 17.13 / 17.45 |
| rust | 186.6 / 211.4 | 170.9 / 246.5 | 15.88 / 15.77 |
| java | 377.0 / 397.4 | 437.6 / 519.5 | 20.58 / 20.90 |
| csharp | 270.2 / 276.2 | 286.0 / 360.1 | 24.21 / 24.18 |

All 24 full renders produce **50,000 pages and 16,137,475 identical PDF bytes**,
SHA-256 `6e97f079b0d09d453b9779705091a17442b8c9bcaa5b05f262a7d1f2adb58358`.
Full-render RSS does not increase monotonically with retained arena payload:
collector scheduling and the writer's later peak can dominate the extra live
round buffers. This is why the projection-only matrix and the direct allocation
counters accompany the end-to-end measurements. Neither matrix measures total
runtime object allocation counts.

The raw measurements, toolchain/source receipts, complete host/mode matrix and
small-control gates are retained in [data/d1201](data/d1201/).

The 50,000-page generator does not breach NODES. Keep the default at
**1,000,000 DOM nodes**; page count and node count are independent dimensions.
This workload provides no evidence for increasing that grant. A chapter-based
book that breaches it should explicitly request a larger node grant after
budgeting its DOM/styles, rather than derive one from page count. PAGES stays
100,000. No default limit or production behavior changes in this slice.

## Ownership decision

Keep `Cells` plus `cells-drop`; no new `MemPool` abstraction is justified.
Document-owned inputs outlive the complete projection. Round scratch resets
before its next rebuild, and all indices into discarded logical contents
expire there. History/pins/text caches carry copied values across rounds.
The winner's fragments, text and placements remain projection-owned for
emission. Resetting logical length does not promise that capacity or process
RSS immediately falls, especially under a tracing collector.

The original P8.8 tracker note predates the existing round resets. The first
controls correctly rejected a tall empty block (one overflowing page) and a
text-only document whose second settling state was synthesized without a
second pagination pass. The final-page reference removes that vacuity.

A separate full-render diagnostic produced a valid 50,000-page Go PDF
(16,137,476 bytes, SHA-256
`0544675c31e4b8ccee34eaa9e33f22ca4788d9cb2cc4458142bf9d2a0d46c677`):
159.59 seconds wall, 156.70 seconds user CPU, 1.98 seconds system CPU and
350,846,976 bytes peak RSS. Sampling locates the cost in `dbGlyphs` and
`DbIxNext` during emission of one paragraph's 50,000 lines. The following retain
render was deliberately stopped; its partial timing is not a sample. This is
an emitter scaling limitation, not evidence of projection arena growth. The
projection matrix must not be presented as end-to-end rendering RSS.

A single-paragraph projection diagnostic also locates repeated line-span work
in `BlLinesSpan`. It is retained separately under
`single-paragraph-diagnostic/`; its completed sample is not pooled with the
final 500-paragraph matrix. Paragraph partitioning preserves the 50,000-page
count while separating this scaling issue from arena lifetime.

Final verification: three compiled assertion-RED mutants restore byte-exactly
before emit, unit1441 per Go/Rust/C# and engine3427/3427. Required/affected
gates, all bindings, fonts, acceptance-check/verification72/72 and nine clean
package consumers pass. All1090 prior inputs produce byte-identical PDFs in
all four hosts (4360 fresh comparisons); production sources and copied driver
sources remain unchanged. No acceptance contract, reference or threshold changes.

## D1230: the full render's peak was the writer's input, not the rounds

The 50,000-page workload above has one line a page; book/192 (1,536 pages of
real text, `benchbook.py 192`) has ~400 KB of content-stream operators a page,
and there the end-to-end peak was neither the document nor the round arenas
but `ep-pages-budget`'s `streams`: every page's operators, one cell a byte,
kept until the writer deflated them after the fonts. In Go that arena was
2.4 GB of a 7.4 GB peak heap. It now holds each page's zlib stream, made when
the page is finished (`ep-page-stream`; `pd-index-zlib` marks it in the page
index, and the writer copies it as it is), so a render holds the compressed
pages and one page's operators. Same bytes in four hosts over the 1,090-input
inventory.

Peak memory footprint, book/192, three interleaved repeats, median: Go 8270
-> 2054 MiB, Rust 2845 -> 1270, Java 7475 -> 3289, C# 3759 -> 1626 (with
the C# driver's `System.GC.ConserveMemory` 7; without it the CLR kept a
3.4 GB committed heap over 1.4 GB resident). The
ownership decision above stands: what remains is document-owned and read by
every round -- the computed-text rows (287 MB in Go at this size), the used
lengths (148 MB), the text pass, cascade and layout tables -- plus each
runtime's collector headroom. `docs/research/inventory-cpu.md` has the
breakdown and the next levers.
