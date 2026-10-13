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
