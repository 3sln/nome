# How fast is headless Chrome at the same job?

*Research note, measured 2026-10-13 on the machine the repo lives on, which
was shared with another session doing performance work throughout (load
averages are reported per measurement below — treat any single number as
noisy, not a lab result). Produced with the new `kin/scripts/chromebench`,
alongside `bb bench-doc` (D1056) and `kin/scripts/driver --stage=render` for
nome's own numbers.*

**The question track CP exists to answer, bluntly put by the person who
asked for this note: if nome cannot beat a mature browser engine at HTML to
paginated PDF by a very wide margin, the project is pointless — there is no
reason to hand-write a layout engine to come in second to `--print-to-pdf`.**

**Short answer: today, nome does not beat headless Chrome. Chrome is
running roughly 2-8x more pages per second, and the gap widens with document
size, not shrinks.** Track CP's own target — ~1,000 pages/s single-threaded,
then per-page parallelism on top — would flip that into a 7-15x nome
advantage over Chrome's measured throughput (7.4x at the largest document
measured, 15.3x at the smallest), which is the wide margin the question
asked about. But that is the target, not where the gates are now:
the honest reading of this note is "not there yet, and the deficit is
currently visible, not just theoretical."

---

## 1. Documents compared

Both engines render the exact same bytes: `kin/scripts/benchbook.py`'s
generated book (D1056) — a fixed LCG, no randomness — at 3, 6, 12, 24, 48, 96
and 192 chapters, with its inline stylesheet and its one `@font-face`
(`test/fonts/LiberationSansBold.ttf`) loaded over `file://` for Chrome exactly
as nome's driver loads it over its own resolver, so neither engine is reading
a font the other didn't get.

**Page geometry was matched, not left at each engine's default.** nome's
`Medium` (`benchdoc.go`/`driver.go`, SPEC.md's LayoutUnit = 1/64 CSS px):
`Inline` 40800 and `FirstRoom`/`NextRoom` 52800 → a content box of
**637.5 x 825 CSS px**. Chrome's copy of the book gets one extra
`<style>@page { size: 637.5px 825px; margin: 0 }</style>` so its print
pagination uses the identical box instead of US Letter at Chrome's own
default margins — without this, a page-count or pages/s comparison would be
about two different page sizes, not two engines on the same job. This is the
*only* difference between the bytes nome renders and the bytes fed to Chrome.

**Page counts still differ** — Chrome packs noticeably more content per page
than nome does, consistently, at every size (see §3): nome produces about
1.13-1.17x Chrome's page count for the same chapters. Both engines load the
same font file, so this isn't a font-metrics mismatch; it's some combination
of line-breaking/justification granularity and default fragmentation rules
(orphans/widows, float placement around `.aside`) that this note did not dig
into further. Treat the per-document numbers as the primary comparison
(§4) and the per-page figures as directional, not exact, for that reason —
exactly the caveat the task asked to carry.

**Feature note.** The book uses `::before`/`::after`/`::marker`,
`:nth-child`, floats, tables, block quotes, `break-before: page`, and one
`@font-face` — all CSS that both a modern Chromium and nome's gates
(`paint`, `tables`, `floats`, `fragmentainer`, `pagecol`, `multicol` in
`bb.edn`) claim to implement. Nothing in the book exercises a feature either
engine is known not to support; the gap below is throughput, not capability.

## 2. Methodology

**Headless Chrome**, measured two ways (`kin/scripts/chromebench`):

- **Process-per-document** — `chrome --headless --disable-gpu --no-sandbox
  --print-to-pdf=out.pdf --no-pdf-header-footer file://.../book.html`, a
  fresh `--user-data-dir` each run so no run benefits from another's
  profile. 5 runs per size (3 for 96/192, to keep total time down): run 1 is
  "cold", the median of the rest is "warm". CPU (user+sys, via
  `/usr/bin/time -l`, which rolls up reaped children, so it includes the
  short-lived renderer/GPU/utility helper processes a print job spawns) and
  peak RSS (same tool) are also medianed over the warm runs. **Peak RSS here
  is the main browser process only** — `time -l` doesn't sum a process
  group, and a full process-group poll was judged not worth the added script
  complexity for this note; the real peak (browser + renderer + GPU helper +
  2 utility processes, all visible in `ps` during a run) is higher than the
  number in the table.
- **An empty page**, timed the same way, to subtract Chrome's fixed
  per-process startup cost back out (SPEC 10's own rule: measure the thing,
  not the harness around it) — both raw and startup-subtracted pages/s are
  reported.
- **One already-running Chrome over the DevTools protocol**
  (`--remote-debugging-port`, a plain WebSocket via Node's built-in
  `WebSocket`/`fetch`, no package install) — `Page.navigate` +
  `Page.printToPDF`, 3 runs/size, median — because that is how a production
  PDF service actually runs Chrome: one browser, many jobs, no process
  start per document. This isolates the per-document cost from Chrome's
  ~1s process startup, which the per-process numbers above cannot.

**nome**, single-threaded, two tools on the identical generated bytes:

- `bb bench-doc <chapters> <runs>` — best-of-`runs` wall-clock for the
  public API's `Expand`/`Resolve`/`Project`/`Emit`, "total" being the sum
  used below (D1056; not a gate, exits 0 regardless).
- `kin/scripts/driver build` + `driver-go --stage=render` on the same
  generated book (same `Project`/`Emit` path `bench-doc` exercises) to get
  an actual PDF file for a page count, since `bench-doc` itself only prints
  byte length.

**Chrome version:** `Google Chrome 155.0.8059.40` (`/Applications/Google
Chrome.app`). No Chromium or `chrome-headless-shell` found on this machine.

## 3. Results

Chrome's process-per-document path, nome, and the ratio between them:

| Chapters | Chrome pages | nome pages | Chrome cold (s) | Chrome warm (s) | Chrome CPU u+s (s) | Chrome peak RSS (MB, browser proc) | nome wall (s) | Chrome pages/s (raw, warm) | nome pages/s | Chrome CDP pages/s (warm, print only) | Ratio: Chrome CDP ÷ nome |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 3   | 24   | 28   | 1.49  | 1.5  | 3.00  | 216  | 1.32   | 16.0 | 21.1 | 65.2  | 3.1x |
| 6   | 48   | 55   | 1.47  | 1.7  | 3.40  | 222  | 1.56   | 28.2 | 35.3 | 76.8  | 2.2x |
| 12  | 96   | 109  | 2.10  | 2.3  | 4.60  | 249  | 3.08   | 41.7 | 35.4 | 88.2  | 2.5x |
| 24  | 192  | 217  | 2.77  | 3.2  | 6.40  | 366  | 7.17   | 60.0 | 30.3 | 96.8  | 3.2x |
| 48  | 384  | 433  | 4.65  | 6.3  | 12.60 | 524  | 17.23  | 61.0 | 25.1 | 132.0 | 5.3x |
| 96  | 768  | 865  | 8.94  | 8.9  | 17.80 | 923  | 56.99* | 86.3 | 15.2 | 106.4 | 7.0x |
| 192 | 1536 | 1729 | 16.05 | 16.4 | 32.80 | 1665 | 100.31 | 93.7 | 17.2 | 135.3 | 7.8x |

`*` measured at this session's highest observed load (~19.6, see §4) —
likely inflated; 96→192 should show roughly the same ~2.3-2.4x step as
48→96 does elsewhere in the series, and instead shows 1.76x, which is the
tell that the 96-chapter figure is the noisy one, not that nome sped up.

Chrome's fixed per-process cost (an empty page, same geometry): warm
**~1.1-1.4s**, ~2.2-2.8s CPU, ~206 MB peak. Startup-subtracted Chrome
pages/s (process path): 60.0 / 80.0 / 80.0 / 91.4 / 73.8 / 102.4 / 102.4 for
the same seven sizes — close to the CDP column, which is the cross-check
this note hoped for: two different ways of removing Chrome's process-start
cost land in the same ballpark.

## 4. Machine load during these runs

The machine was shared with another session's performance work the entire
time. Load averages (`uptime`, 1-minute figure) at points during this note's
measurements: 7.4 (start), 7.45-10.9 (3/6/12/24-chapter nome and the first
Chrome batch), 19.6 (just before the 96-chapter nome run — its own number,
hence the flag above), 10.8-16.6 (192-chapter nome run), 18.9→13.2 (the
96/192-chapter Chrome batch). Nothing here is a clean-room number; where a
step in the table looked wrong against its neighbors (the 96-chapter nome
figure) this note says so rather than smoothing it over, per the house norm
on a survivor-shaped result: a number that doesn't fit a trend usually means
the measurement can't be trusted, not that the trend broke. A rerun once the
other session's work is quieter would be worth doing before using the
96/192 rows for anything more than "yes, Chrome copes fine at this size."

## 5. Assessment

**Current ratio.** Using the fairest comparison available — Chrome kept
warm and driven over DevTools, which is how a real PDF service would run it,
against nome's own best-of-N single-threaded wall-clock — **Chrome is
running 2.2x to 7.8x more pages per second than nome, and the ratio grows
with document size** rather than shrinking. The process-per-document numbers
tell the same story once Chrome's ~1.1-1.4s process-start cost is subtracted
out; only at the smallest size (3 chapters, where Chrome's raw/cold number
is still dominated by that fixed cost and hasn't been subtracted) does an
unsubtracted Chrome number look slower than nome.

**What track CP's target would mean.** The target on record is ~1,000
pages/s single-threaded (then per-page parallelism multiplying further).
Against Chrome's measured CDP throughput in this note (65-135 pages/s
depending on document size), 1,000 pages/s is **7.4x to 15.3x faster than
Chrome**, which is the "very wide margin" the question asked for — in the
other direction. So the target, if reached, answers the question the
project was asked; the gates between here and there (the rest of track CP,
S1 onward — rule buckets, the Bloom filter, HK.6's range API, the parked
parallel runner) are what stand between today's 2-8x behind and that
7-15x ahead. This note doesn't change what's next on the track; it puts a
number on why the track matters.

## 6. Reproducing this

```
kin/scripts/chromebench                     # sizes "3 6 12 24 48", 5 runs
kin/scripts/chromebench "96 192" 3          # larger sizes, fewer runs
bb bench-doc <chapters> <runs>              # nome's own number
kin/scripts/driver build <dir>; <dir>/driver-go <book.html> --stage=render \
  --base=https://example.org/d/ --root=$(pwd)/test   # a PDF, for a page count
```

`chromebench` finds Chrome at its usual macOS path, or `Chromium`/
`chrome-headless-shell`/`chromium` on `PATH`, or `NOME_CHROME=/path/to/chrome`.
It needs `python3` (required, same as `bench-doc`) and, for the DevTools
section only, `node` (optional — skipped with a message if absent). Not a
gate, not wired into `bb.edn`.

---

## 7. 2026-10-13, later the same day: interleaved A/B/C, CPU-seconds as the
headline, and a parsing bug found in the process

*This is a second measurement, not a rewrite of §1-6 above (left as written,
per the house rule against rewriting a decision after the fact — this
section corrects it instead, see "a bug found" below). Two things changed
since the morning's note: D1081-D1087 (`docs/research/scaling.md`) moved
nome's own in-process number to ~81-90 pages/s best-of-3 (`bb bench-doc`),
track CP's S1 point fixes; and the project owner asked for a steadier
method — alternate engines BACK TO BACK, one rep at a time, rather than run
one engine's whole batch and then the next's, so a load spike lands on all
three about equally instead of on whichever engine happened to be running
when it hit. "The machine is never quiet" remained true throughout (`uptime`
8 to 204 across this sitting) — if anything, noisier than the morning's.*

### A bug found and fixed first

`/usr/bin/time -l` prints real, user and sys on ONE line
(`4.23 real  8.45 user  0.23 sys`), and the awk that read it — both §2's
`run_proc_once`, which built the table in §3 above, and the new per-rep
timer added for this section — matched all three words against that SAME
line and took field 1 (the real/wall value) for every match, so `user` and
`sys` were silently both set to the WALL time. "CPU u+s" was therefore
`2 x` the adjacent wall-clock number, everywhere it was computed this way,
not an independent measurement. Checked against §3's own table: every
"Chrome CPU u+s" entry there is exactly 2.00x its "Chrome warm" entry
(3.40/1.7, 4.60/2.3, 6.40/3.2, 12.60/6.3, 17.80/8.9, 32.80/16.4 — all 2.00).
**§3's CPU column should be read as "2x warm wall-clock", not real CPU
time** — left uncorrected there on purpose (the numbers as originally
computed and reported), corrected here. Fixed in `kin/scripts/chromebench`
(`run_proc_once` and the new `render_once`): the awk now reads real/user/sys
by FIELD POSITION, pairing each value with the label that follows it, right
whether all three land on one line or several. Every CPU number in this
section was measured with the fix in place; a first attempt at this same
table, run before the fix, showed CPU exactly double wall for all four
hosts (Go, Rust, C#, Java alike) — which is what gave the bug away: no
single-threaded engine should burn 2 CPU-seconds a wall-second as a house
style, independent of language.

### Method

**Interleaved, not batched.** For each document size, 10 reps, each rep in
the order Chrome (CDP, warm) -> nome Go -> nome Rust, back to back — so a
load spike during rep 4 touches all three engines' rep 4, not one engine's
whole run. C# and Java run ONCE per size, before the interleaved loop, as a
reference point — they are not the comparison this track is about, just a
fourth and fifth data point on the record.

**Full job, every engine.** Every engine goes from the HTML+CSS+fonts on
disk to PDF BYTES WRITTEN TO DISK — not an API return value. nome's four
hosts are built ONCE up front (`kin/scripts/driver build`: Rust at `-O`, C#
at `-c Release`, the usual Go/Java build — no compile cost inside the timed
loop), then each rep runs `driver-go`/`driver-rust`/`driver-csharp`/
`render-java --stage=render` as a fresh process under `/usr/bin/time -l`
(`--root`/`--base` turned on so the resolver actually loads the
`@font-face`, i.e. `Resolve` runs — the "full job", not the cascade alone),
and the stage's SPEC 9.1 integer stream (`<len> <byte> <byte> ...`) is
converted straight to the PDF's own bytes on disk (`ints_to_pdf`), the same
shape `page_count` and a byte count work on for every engine. Chrome writes
its own PDF bytes natively, as before (`Page.printToPDF`'s base64 payload,
decoded straight to disk).

**CPU time.** For nome and the C#/Java reference, `/usr/bin/time -l`'s
user+sys on the one process (now correctly parsed, see above). For Chrome,
kept warm across all reps, there is no single process `time` can wrap, so
the new per-rep CDP driver (`write_interleave_cdp` in `chromebench`)
snapshots the WHOLE PROCESS TREE rooted at the browser's own pid — browser,
renderer, GPU, any utility helper, everything `ps` shows under it — via
`ps`'s own cumulative TIME column, once right before `Page.printToPDF` and
once right after, and reports the delta. Because `ps` TIME is itself
cumulative since each process started, the delta is this rep's CPU
regardless of exactly when within the window a helper was spawned, as long
as it is still alive at the second snapshot (true here: `Target.closeTarget`
runs after, not before). Caveat kept on the record: `ps` TIME resolution is
whole-or-hundredth-second, so a very fast rep can read near enough to the
rounding boundary to add visible noise — a real limit of the instrument, not
a sign anything is wrong.

**Documents, geometry, fonts**: unchanged from §1 — the same
`benchbook.py` book at 12, 48 and 192 chapters (24 optional, not run this
time; the task's required three), the same matched page box
(637.5 x 825 CSS px) via the one extra `@page` rule in Chrome's copy only,
the same `test/fonts/LiberationSansBold.ttf` loaded by every engine's own
resolver.

### Results

MIN and MEDIAN of wall-clock and CPU (user+sys) over 10 interleaved reps,
seconds; pages/s and pages per CPU-second from the MEDIAN (the steadier of
the two, per the task's own framing):

**12 chapters** (load average 1-min across these reps: 67.70 - 123.38 —
heavier than the two sizes below; another session's gates were still
running):

| engine | wall min | wall med | cpu min | cpu med | pages | pages/s | pages/cpu-s |
|---|---:|---:|---:|---:|---:|---:|---:|
| Chrome (CDP, warm) | 0.439 | 0.701 | 0.280 | 0.425 | 96 | 136.9 | 225.9 |
| nome Go | 1.560 | 2.015 | 1.570 | 2.035 | 109 | 54.1 | 53.6 |
| nome Rust | 1.030 | 1.640 | 1.020 | 1.550 | 109 | 66.5 | 70.3 |

reference (once, not interleaved): C# wall 21.38s cpu 9.27s (109 pages) —
the wall figure here is itself the heavy-load artifact flagged above, out of
line with C#'s own 48- and 192-chapter rows below; Java wall 33.71s cpu
30.97s (109 pages).

**48 chapters** (load average 7.88 - 43.69 — the other session's gates had
finished):

| engine | wall min | wall med | cpu min | cpu med | pages | pages/s | pages/cpu-s |
|---|---:|---:|---:|---:|---:|---:|---:|
| Chrome (CDP, warm) | 1.699 | 1.831 | 1.160 | 1.305 | 384 | 209.7 | 294.3 |
| nome Go | 7.200 | 7.530 | 7.290 | 7.625 | 433 | 57.5 | 56.8 |
| nome Rust | 4.910 | 5.320 | 4.900 | 5.305 | 433 | 81.4 | 81.6 |

reference (once): C# wall 10.82s cpu 12.35s (433 pages); Java wall 13.64s
cpu 44.55s (433 pages).

**192 chapters** (load average 8.25 - 22.82):

| engine | wall min | wall med | cpu min | cpu med | pages | pages/s | pages/cpu-s |
|---|---:|---:|---:|---:|---:|---:|---:|
| Chrome (CDP, warm) | 9.105 | 12.564 | 7.190 | 9.660 | 1536 | 122.3 | 159.0 |
| nome Go | 37.940 | 57.305 | 37.880 | 54.125 | 1729 | 30.2 | 31.9 |
| nome Rust | 37.880 | 44.040 | 35.050 | 41.750 | 1729 | 39.3 | 41.4 |

reference (once): C# wall 48.97s cpu 48.98s (1729 pages); Java wall 58.64s
cpu 99.97s (1729 pages).

**Page counts** match §1's own finding: nome produces 109/433/1729 pages
against Chrome's 96/384/1536 at the same three sizes — nome 1.13-1.14x
Chrome's count, consistent with §1's 1.13-1.17x and not a new mismatch.

**A sanity check worth recording.** nome's cpu/wall ratio sits at 0.94-1.01
across every row above (e.g. 48-chapter Go: 7.625/7.530 = 1.01; Rust:
5.305/5.320 = 1.00) — almost exactly what a genuinely single-threaded
computation should show on a contended box (CPU time at or just under wall,
never far above it). Chrome's own ratio is lower, 0.61-0.77, plausible for a
pipeline with real async waits (IPC, compositor) that do not charge CPU.
Neither looks like an artifact the way the pre-fix 2.00x everywhere did.

### Bottom line

**Per CPU-second — the headline the task asked for.** Chrome is running
**4.2x-5.2x more pages per CPU-second than nome's Go host** (4.22, 5.18,
4.98 at 12/48/192 chapters) and **3.2x-3.8x more than nome's Rust host**
(3.21, 3.61, 3.84) — a tighter, steadier spread across document sizes than
anything in §1's table, which is itself a point in favor of CPU-seconds
being the "least load-sensitive" metric the task called it.

**Per wall-second**, the gap is somewhat narrower — 2.5x-4.1x (Go) and
2.1x-3.1x (Rust) — which tracks §1's original 2.2x-7.8x finding landing on
the better end of that range, consistent with D1081-D1087's single-threaded
work since the morning's note, even though this afternoon's full-process,
full-job, far-noisier-machine measurement is a harder test than §1's.

**How far from the wide margin.** The question track CP exists to answer
is whether nome can beat Chrome by "a very wide margin" — this note's bar
for that, agreed with the task, is 10x Chrome per CPU-second. Today nome is
on the OTHER side of parity by 3.2x-5.2x, so reaching 10x-ahead needs
roughly a **32x-38x gain in pages-per-CPU-second for the Rust host and a
42x-52x gain for the Go host** from where they stand in this note (10x
the measured gap each way). That is a large number restated plainly rather
than a small one dressed up — track CP's own target of ~1,000 pages/s
single-threaded (`docs/research/scaling.md`) is roughly in that range
against today's nome numbers, so the target, if reached, is what closes
this gap; nothing in this note moves that target, it just measures today's
distance from it with a method (interleaved, full job, CPU-seconds, bug
fixed) worth reusing next time.

### Reproducing this

```
kin/scripts/chromebench interleave                     # sizes "12 48 192", 10 reps
kin/scripts/chromebench interleave "3 12 24" 6          # custom sizes/reps
```

Builds all four nome drivers once (`kin/scripts/driver build`), keeps one
Chrome warm over the DevTools protocol for the whole run, and prints a
table per size plus the load-average range seen during that size's reps.
Same requirements as §6 (`python3`, `node` for the Chrome arm — this mode
needs it, unlike §6's sizes/runs mode where it is optional), plus whichever
of `rustc`/`dotnet`/a JDK are on `PATH` for the Rust/C#/Java arms (each
skipped by name, not fatal, if absent). Not a gate, not wired into `bb.edn`.

---

## 8. 2026-10-14: the many-small-documents workload, and a second bug in
`chromebench`'s own CPU window

*Follows the research spike `docs/research/path-to-10x.md` and D1088's
repositioning (SPEC §1.3): nome's case is throughput on many small and
medium documents, not 1,000 book pages a second. This section measures that
case directly, on the same machine, the same day, still shared with other
work (`uptime` 3.5-7 across this sitting — quieter than §7's).*

### A second bug, found the same way the first one was

`chromebench`'s own `interleave` mode (§7) opened its CPU window AFTER
`Page.navigate` and the load event — `cpu0 = cpuTreeSeconds(...)` was read
once `loaded` resolved, so Chrome's HTML parse, style and initial layout
fell outside the window entirely and only the PRINT step was charged to
Chrome. `path-to-10x.md`'s own `chromefull.mjs` (written for that spike,
never wired into a gate) measures both windows on the same job and was the
check that caught it: its `nav_cpu` column is never zero. **Fixed at the
source**, `kin/scripts/chromebench`'s `write_interleave_cdp`: the window now
opens before `Page.navigate`, so `cpu_s` is the FULL JOB (navigate, load,
parse, style, layout, print) — the same job nome is timed on. `print_cpu_s`
is kept alongside it for anyone comparing against a number from §7, which is
left as written there (the house rule against rewriting a decision after
the fact) — read `§7`'s `cpu_s` as print-only CPU, now undercounting Chrome
by its own parse/style/layout time on top of §7's already-corrected
wall/CPU mixup.

### The workload

`bench/path10x/smalldoc.py <seed>`: one deterministic one- or two-page
document, an invoice or a one-page letter picked by `seed % 2`, the shape
SPEC §1.3 names as nome's case — a letterhead and a line-item table, or an
address block and four to seven paragraphs — under the bench book's own
font and page box (637.5 × 825 CSS px, `chromebench`'s `@page` rule for
Chrome's copy only). 1,000 documents (`bench/path10x/smalldocs.sh 1000`),
mixed invoices and letters, 1,964 pages total (1.964 pages/doc).

Four measurements, the same machine, the same 1,000 documents:

1. **nome, one process, back to back** (`bench/path10x/smalldocs.rs`,
   `smalldocsgo.go`): every document through `Expand`/`Resolve`/`Project`/
   `Emit` in one long-lived process, no process start between documents.
   Rust's CPU is `clock_gettime(CLOCK_THREAD_CPUTIME_ID)` (as
   `stages.rs`); Go's is wall-clock, which `chrome-baseline.md` §7 already
   found tracks CPU to within 1% for these single-threaded hosts.
2. **nome, one OS process a document** (`driver-go`/`driver-rust
   --stage=render`, `/usr/bin/time -l`, interleaved with Chrome below, one
   document at a time — `chromebench interleave`'s own discipline so a load
   spike lands on all three about equally).
3. **Headless Chrome, kept warm, over CDP, full job** (navigate, load,
   print; `bench/path10x/smalldocscdp.mjs`, the same `ps` whole-process-tree
   CPU delta `chromebench` uses, with this section's fix already applied).

### Results

| engine | measurement | total CPU-s / 1,000 docs | docs/CPU-s | pages/CPU-s |
|---|---|---:|---:|---:|
| Chrome (CDP, warm, full job) | interleaved, 1 doc/rep | 78.84 | 12.7 | not measured* |
| nome Rust | one process | 8.52 | 117.3 | 230.4 |
| nome Rust | one OS process/doc (interleaved) | 4.08 | 245.1** | — |
| nome Go | one process | 15.41*** | 64.9 | 127.5 |
| nome Go | one OS process/doc (interleaved) | 12.43 | 80.5 | — |

`*` this run did not write Chrome's PDFs to disk (only the CPU delta), so
there is no Chrome page count to divide by — unlike §0/§3/§7, which did.
Nome's own 1,964 pages / 1,000 docs is not substituted in: §1/§3 already
established nome produces 1.13-1.17x Chrome's page count for the same
content, so using nome's count for Chrome's denominator would be a wrong
number dressed as a measured one. `docs/CPU-s` is this section's honest
unit for Chrome.

`**` **Read with the caveat §1/§7 already carry**: `/usr/bin/time -l`'s TIME
resolution is 10 ms, and most of these documents render in 1-4 ms of CPU —
below that floor — so a fraction of reps round down to `0.00s` and the
per-process Rust total is very likely an UNDERCOUNT (`245.1` docs/CPU-s
exceeds the one-process number measured with a nanosecond clock, which is
the more trustworthy of the two for exactly this reason). The one-process
figures, `clock_gettime`-timed or wall-clock in a dedicated single-threaded
process, are the ones this section treats as the headline; the per-process
row is kept because the brief asked for both shapes, not because it is the
better instrument at this document size. `***` `/usr/bin/time -l`'s own
total for the Go one-process run (user+sys); the harness's internal
wall-clock read 14.23 s for the same run (70.3 docs/wall-s) — the ~1.2 s gap
is Go's own runtime start-up, outside the harness's internal timer but
inside `/usr/bin/time`'s.

**Chrome's own per-document number, 80 ms CPU median, lands almost
exactly on `path-to-10x.md` §0's estimate from a different method** (an
empty page, process-per-document, startup subtracted: "about 80-90 ms of
CPU") — two independent measurements of the same fixed per-job cost, a
useful cross-check that the full-job fix is measuring the right thing.

**The headline ratio, one process, the reliable instrument on both sides:**
nome Rust is **9.2x Chrome per CPU-second** on this workload (117.3 vs
12.7), nome Go is **5.1x**. Both are short of SPEC §1.3's "~10x" on the
nose, within the range `path-to-10x.md` §0 already flagged as a 10 ms-
resolution estimate ("about 10x") rather than a precise figure — this
section's is the more precise one, built from 1,000 reps rather than 8,
and it confirms the shape of the claim: Rust is within 10% of it, Go at
roughly half, both because Chrome's fixed per-job cost (a renderer
process, IPC, a paint-ready compositor) dominates a short job in a way it
never dominates a book, and because neither nome host is paying a book's
cost per document here — the opposite regime from `path-to-10x.md` §0's
48-chapter book, where Chrome leads by 3-5x.

### Reproducing this

```
bench/path10x/smalldocs.sh 1000    # the full workload, this section's table
bench/path10x/smalldocs.sh 20      # a quick smoke run
```

Needs `python3`, `node` (the Chrome/per-process arm — skipped by name if
absent) and whichever of `rustc`/`go` are on `PATH` (each arm skipped if its
toolchain is absent). Builds nome's drivers once (`kin/scripts/driver
build`) and the two one-process harnesses, generates `n` documents into a
scratch directory, and keeps one Chrome warm over CDP for the per-document
interleave. Not a gate, not wired into `bb.edn`.
