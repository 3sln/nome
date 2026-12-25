# Scale hunt: one feature at a time, doubled until it bends (D1650, 2026-12)

Owner request (2026-12-10): "once we pass our current scaling checks, we can
come up with a few other interesting cases to exercise it at scale, and find
non-linear growth points." This is B21 ST17. Measurement only: no kin
change. Tooling: `bench/stress/scale.py` (the doubling harness) and
`bench/stress/scalegen.py` (19 generators). `bench/stress/profile.py` gained
`--setting` and `--limit` so a profile can carry a job setting (PDF/UA,
PDF/A) or a raised limit.

## 0. Result

**Since fixed (§6, D1652-D1655; §8, D1664-D1666; pictures and footnotes §7; §10, D1669-D1670):** the multicol (1.99 ->
1.02, 265 s -> 2.8 s), the absolute boxes (1.94 -> 1.00, 67 s -> 3.1 s),
alternating page geometry (1.99 -> 1.29 -> 1.03, 117 s -> 1.4 s), one long
paragraph (1.99 -> 1.11, 141 s -> 1.0 s at 200,000 words), the
shape-outside floats (2.01 -> 1.82 -> 1.56 -> 1.33, 173 s -> 25 s -> 5.3 s;
the last step's rest is two more rounds of the band loop, ST37), and one
picture used 64,000 times (1.43 -> 1.12 -> 1.00).

Of 19 features, **11 grow faster than linear** in at least one of CPU,
memory or output size. Seven are quadratic, with exponents 1.9-2.0 per
doubling at the largest step, so their cost per unit grows without bound:

| rank | finding | exponent (last step, Rust instr.) | cost at the largest size (Rust, 1 thread) | where (kin) |
| --- | --- | --- | --- | --- |
| 1 | a long multicol: every column lays its content out again from the multicol's first child | 1.99 | 265 s for 661 pages (16,000 paragraphs); Go 595 s | `bl-mc-run` -> `bl-cn-column` -> `bl-layout-body` (kin/blocklayout.kin) |
| 2 | pages that change width page to page (named pages of different sizes) re-lay the whole model each page | 1.99 | 117 s for 4,000 pages; Go 193 s | `fg-layout-model` -> `fg-rewidth` (`fg-restore` + `fg-content` from the root, kin/flowpage.kin) |
| 3 | floats with `shape-outside`: the band table is copied whole for every paragraph beside a float | 2.01 | 173 s for 238 pages (4,000 floats) | `pj-bands-put` via `pj-bands-replace` in `pj-page-local` (kin/projloop.kin:922) |
| 4 | one long paragraph: every line scans the paragraph's whole glyph buffer | 1.99 | 141 s for 200,000 words (182 pages) | `sh-slice-first`/`sh-slice-last` (kin/shape.kin:6789) through `pa-walk-first`/`pa-walk-last` (kin/para.kin) |
| 5 | many absolutely positioned boxes: each finds its parent fragment by scanning every fragment | 1.94 | 67 s for 32,000 boxes (299 pages); Go 121 s | `rd-parent-frag` (kin/round.kin:6988) from `rd-carry`/`rd-cb-origin` |
| 6 | images: every page's `/Resources` names every image of the document | PDF size 2.0 | 330 MB PDF for 64,000 uses of one 24x24 PNG (320 pages; 4.7 MB at 8,000) | `pd-pages-of` / `pd-resources-reg` (kin/pdfdl.kin) |
| 7 | many distinct images: each URL is checked against every pending one; one image used many times: each image element against every other | 1.84 / 1.43 | 5.9 s for 16,000 images (80 pages) | `rs-apply`'s pending scan with `rs-same` (kin/resolveloop.kin:512); `gn-picture-list`'s `seen` scan (kin/generated.kin:3155) |
| 8 | a big auto-placed grid: the occupancy array is (sum of every span) x rows, quadratic memory, and each page walks every item | 1.75 (memory 1.75) | 20 s and 1.67 GB for 48,000 items (573 pages); Go 2.2 GB at 24,000 | `gp-stride`/`gp-grow` (kin/gridplace.kin:59, :124); `bl-grid-run` per page (kin/blocklayout.kin) |
| 9 | footnotes: a pseudo-element's value is found by scanning the whole pseudo-style arena | 1.33, rising | 6.3 s for 16,000 footnotes (1,271 pages) | `su-pseudo-resolve`'s `sv-find` with an empty index (kin/substitute.kin:760) from `gn-footnote-pseudo` |
| 10 | many small tables (the PDF/A book): paint inputs per table scan every table's placements | 1.25 | 8.6 s for 1,247 pages (3,200 tables) | `tp-paint-inputs` (kin/tablepaint.kin) from `ep-table-paint-inputs`; `pm-id` (kin/pdfprofile.kin) |
| 11 | inline SVG: cascade matching and the SVG subtree scan grow per SVG | 1.31 | 15 s for 2,000 SVG pairs | `cw-sheet-match` (kin/cascadeloop.kin) and `sl-scan` (kin/svginline.kin), mechanism not pinned |
| 12 | deep nesting: each page lays out its resumed box's ancestors again | 1.59 in depth | 0.9 s at depth 120 (bounded by `tree-depth`) | `bl-layout-body` over the ancestor chain (kin/blocklayout.kin) |

Linear, as they should be: contents lists of `target-counter` entries,
headings with PDF/UA tagging (bookmarks, outline, structure tree), a
`string-set` and `running()` change on every row, forced page breaks
alone, a 500-column table, large stylesheets (10,000 rules; sub-linear on a
fixed document), mixed fonts and scripts, and links and cross-references.
`links` measured 1.19 at its first step and 1.07, 0.99 after it, so it is not
counted.

The seven quadratic cases cost more than the rest of the hunt together:
3,056 CPU-seconds were spent on 153 renders, and 1,879 of them on
`multicol`, `breaks` and `floats` at 4N and 8N.

## 1. Method

- **Generators** (`bench/stress/scalegen.py --kind K --n N`): one HTML
  document per kind, deterministic (one PRNG seeded by kind and seed, no
  clock). Images (24x24 PNG through zlib; 32x32 baseline JPEG from a DC-only
  encoder, decoded by `sips` to check it) and fonts (seven faces from
  `test/fonts`) are inlined as `data:` URLs, so every host renders the file
  with no resolver. Each kind takes one feature to scale and holds the rest
  of the page shape fixed; `--list` prints the kinds, units, default N and
  job settings (`headings` runs with `pdf-ua=yes`, `pdfa` with
  `conformance=PDF/A-2a`, `deep` with `tree-depth=256`).
- **Harness** (`bench/stress/scale.py`): `build` reuses `profile.py build`
  (the packaged Rust CLI with line tables and a dSYM, the Go module tree)
  and adds a 40-line Go CLI over `Engine.Render`. `run` renders each kind at
  N, 2N, 4N, 8N on both hosts, 1 thread, one process a render, under
  `/usr/bin/time -l`: CPU (user+sys), wall, max RSS, peak footprint,
  instructions retired, pages (`qpdf --show-npages`) and PDF size, one JSON
  line a render (resumable). Limits: `nodes=100000000` and
  `stage-ms=2000000000` as in D1613; a render the default `work` limit
  refuses is rendered again with `work` raised and noted (none was). A step
  is skipped when the footprint it projects passes `--cap-mb` (4,500 here:
  only Go `grid` at 48,000 items, projected 6.4 GB). `report` gives each
  step's exponent, log2(value at 2N / value at N), for instructions, CPU,
  footprint and PDF size, also net of an empty document's cost, and flags a
  step over 1.15 in instructions, footprint or PDF size. `profile --kind K`
  profiles N and 8N with `profile.py run` (Instruments, 1 kHz, Rust; pprof
  and the heap at its peak, Go) and `growth` ranks the kin functions by the
  time the large run spends beyond N's per-unit rate (`b - a x 8`), with
  their ms per 1,000 units at N and at 8N, inclusive and self.
- **Machine**: Apple M1 Pro (10 cores), 32 GB, macOS 14.6.1, rustc 1.92.0,
  Go 1.21.3, main 3fb98727. Load average 8.3-32.6 during the runs (other
  workers), swap 16 of 17 GB used. Two renders at a time (`--jobs 2`).
  Instructions decide the flags; CPU follows them within ~10% where the
  growth is real and wanders up to 0.3 in exponent at sub-second sizes.
- **Not a gate.** The numbers compare a feature with itself at 2x; nothing
  is compared against history.

## 2. Every case

`*` marks an exponent over 1.15. Baselines: an empty document costs 0.067 G
instructions and 6.6 MB in Rust, 0.138 G and 15.3 MB in Go.

| case | host | N (unit) | pages at N..8N | CPU s at N..8N | instr. exponents | CPU exponents | footprint MB at N..8N | footprint exponents | PDF exponents | flag |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| paragraph | go | 25,000 words | 23/46/91/182 | 1.8/7.7/33.7/139.8 | 1.96* 1.97* 1.99* | 2.12 2.13 2.05 | 78/162/222/377 | 1.06 0.45 0.76 | 0.98 0.98 0.99 | CPU |
| paragraph | rust | 25,000 words | 23/46/91/182 | 1.8/7.8/34.0/141.5 | 1.96* 1.98* 1.99* | 2.16 2.12 2.06 | 20/42/79/145 | 1.05 0.93 0.87 | 0.98 0.98 0.99 | CPU |
| footnotes | go | 2,000 footnotes | 159/318/636/1271 | 0.9/2.0/4.6/12.3 | 1.15* 1.28* 1.44* | 1.15 1.22 1.42 | 179/334/620/1201 | 0.90 0.89 0.95 | 0.99 1.00 1.00 | CPU |
| footnotes | rust | 2,000 footnotes | 159/318/636/1271 | 0.5/1.1/2.5/6.3 | 1.10 1.19* 1.33* | 1.10 1.16 1.31 | 71/137/256/464 | 0.95 0.90 0.86 | 0.99 1.00 1.00 | CPU |
| toc | go | 1,000 entries | 104/206/414/825 | 0.6/1.2/2.5/5.8 | 1.00 1.03 1.07 | 1.00 1.03 1.20 | 167/256/447/1001 | 0.62 0.80 1.16* | 0.98 1.01 1.00 | memory |
| toc | rust | 1,000 entries | 104/206/414/825 | 0.3/0.7/1.5/3.2 | 1.02 1.05 1.10 | 1.10 1.08 1.06 | 58/96/188/284 | 0.72 0.96 0.60 | 0.98 1.01 1.00 | - |
| headings | go | 1,000 headings | 72/143/286/571 | 0.2/0.5/1.1/2.2 | 0.95 1.00 1.03 | 0.97 1.21 1.02 | 98/134/223/416 | 0.46 0.73 0.90 | 0.98 0.97 0.99 | - |
| headings | rust | 1,000 headings | 72/143/286/571 | 0.1/0.3/0.6/1.2 | 0.97 1.01 1.06 | 0.95 1.05 1.08 | 34/51/84/170 | 0.61 0.72 1.01 | 0.98 0.97 0.99 | - |
| running | go | 8,000 rows | 167/334/667/1334 | 2.3/4.2/8.0/16.7 | 1.02 1.00 1.03 | 0.85 0.93 1.07 | 356/702/1344/2650 | 0.98 0.94 0.98 | 1.17* 0.86 1.00 | PDF size |
| running | rust | 8,000 rows | 167/334/667/1334 | 1.3/2.5/4.7/9.7 | 1.02 1.01 1.04 | 0.98 0.92 1.03 | 149/212/558/929 | 0.51 1.40* 0.74 | 1.17* 0.86 1.00 | memory, PDF size |
| breaks | go | 500 sections | 500/1000/2000/4000 | 3.3/13.3/49.4/192.6 | 1.93* 1.97* 1.98* | 2.02 1.89 1.96 | 69/94/142/248 | 0.44 0.60 0.80 | 0.96 1.00 0.99 | CPU |
| breaks | rust | 500 sections | 500/1000/2000/4000 | 1.6/6.8/29.4/116.7 | 1.93* 1.97* 1.99* | 2.05 2.10 1.99 | 24/30/50/85 | 0.34 0.71 0.78 | 0.96 1.00 0.99 | CPU |
| multicol | go | 2,000 paragraphs | 83/165/331/661 | 9.7/37.3/147.9/594.7 | 1.95* 1.98* 1.99* | 1.95 1.99 2.01 | 136/195/311/502 | 0.51 0.67 0.69 | 0.96 0.99 0.99 | CPU |
| multicol | rust | 2,000 paragraphs | 83/165/331/661 | 4.5/17.1/66.8/264.8 | 1.95* 1.97* 1.99* | 1.93 1.97 1.99 | 52/73/110/170 | 0.49 0.59 0.62 | 0.96 0.99 0.99 | CPU |
| floats | go | 500 floats | 30/60/119/238 | 4.1/12.3/43.1/155.4 | 1.59* 1.78* 1.99* | 1.58 1.81 1.85 | 152/444/432/798 | 1.55* -0.04 0.88 | 0.94 0.97 0.98 | CPU, memory |
| floats | rust | 500 floats | 30/60/119/238 | 2.9/9.7/45.7/172.7 | 1.63* 1.94* 2.01* | 1.73 2.24 1.92 | 40/73/186/265 | 0.88 1.35* 0.51 | 0.94 0.97 0.98 | CPU, memory |
| grid | go | 6,000 items | 70/141/286 | 0.9/2.8/9.6 | 1.50* 1.65* | 1.58 1.80 | 204/736/2172 | 1.85* 1.56* | 1.00 1.00 | CPU, memory (48,000: skipped, projected 6,412 MB > cap 4,500 MB) |
| grid | rust | 6,000 items | 70/141/286/573 | 0.5/1.4/4.5/20.4 | 1.44* 1.61* 1.75* | 1.43 1.67 2.17 | 85/178/498/1672 | 1.06 1.48* 1.75* | 1.00 1.00 1.00 | CPU, memory |
| widetable | go | 64 columns | 2/2/2/2 | 1.1/2.5/4.9/8.9 | 0.98 1.01 1.03 | 1.17 0.97 0.86 | 217/393/769/1250 | 0.85 0.97 0.70 | 1.05 1.14 1.04 | - |
| widetable | rust | 64 columns | 2/2/2/2 | 0.5/1.0/2.5/6.2 | 1.00 1.02 1.04 | 1.10 1.30 1.33 | 94/170/369/829 | 0.85 1.12 1.17* | 1.05 1.14 1.04 | memory |
| deep | go | 15 levels | 17/32/63/123 | 0.1/0.2/0.5/1.8 | 0.91 1.18* 1.64* | 0.94 1.12 1.86 | 53/81/122/184 | 0.63 0.58 0.59 | 0.79 0.92 1.06 | CPU |
| deep | rust | 15 levels | 17/32/63/123 | 0.1/0.1/0.3/0.9 | 0.91 1.16* 1.59* | 0.78 1.22 1.72 | 20/28/37/68 | 0.51 0.42 0.87 | 0.79 0.92 1.06 | CPU |
| selectors | go | 1,250 rules | 39/39/39/39 | 0.5/0.8/1.2/1.9 | 0.52 0.63 0.74 | 0.47 0.64 0.69 | 124/146/153/162 | 0.24 0.07 0.07 | 0.13 0.12 0.11 | - |
| selectors | rust | 1,250 rules | 39/39/39/39 | 0.3/0.5/0.7/1.2 | 0.53 0.64 0.75 | 0.52 0.63 0.72 | 48/41/57/66 | -0.21 0.46 0.22 | 0.13 0.12 0.11 | - |
| img-reused | go | 8,000 images | 40/80/160/320 | 0.6/1.2/3.2/9.7 | 1.31* 1.49* 1.66* | 1.04 1.41 1.62 | 112/191/532/1630 | 0.77 1.48* 1.61* | 2.02* 2.11* 2.01* | CPU, memory, PDF size |
| img-reused | rust | 8,000 images | 40/80/160/320 | 0.3/0.6/1.6/4.9 | 1.14 1.27* 1.43* | 1.22 1.33 1.63 | 40/67/105/216 | 0.74 0.66 1.04 | 2.02* 2.11* 2.01* | CPU, PDF size |
| img-distinct | go | 2,000 images | 10/20/40/80 | 0.3/0.6/1.9/6.6 | 1.50* 1.70* 1.83* | 1.22 1.62 1.78 | 70/96/150/258 | 0.47 0.64 0.78 | 1.38* 1.57* 1.77* | CPU, PDF size |
| img-distinct | rust | 2,000 images | 10/20/40/80 | 0.2/0.4/1.6/5.9 | 1.52* 1.71* 1.84* | 1.46 1.84 1.91 | 20/30/48/90 | 0.62 0.66 0.90 | 1.38* 1.57* 1.77* | CPU, PDF size |
| svg | go | 250 svg pairs | 2/5/9/17 | 2.2/4.7/10.2/25.7 | 1.09 1.19* 1.32* | 1.09 1.13 1.34 | 504/963/1871/3693 | 0.93 0.96 0.98 | 0.99 1.02 1.12 | CPU |
| svg | rust | 250 svg pairs | 2/5/9/17 | 1.3/2.8/6.2/14.9 | 1.10 1.18* 1.31* | 1.07 1.15 1.27 | 248/440/866/1661 | 0.83 0.98 0.94 | 0.99 1.02 1.12 | CPU |
| fonts | go | 300 paragraphs | 23/47/93/185 | 3.0/5.6/12.1/22.9 | 0.96 0.99 0.98 | 0.92 1.11 0.92 | 147/226/290/355 | 0.62 0.36 0.29 | 0.64 0.79 0.88 | - |
| fonts | rust | 300 paragraphs | 23/47/93/185 | 2.2/4.0/8.0/15.7 | 0.96 0.99 0.99 | 0.82 1.02 0.97 | 52/69/83/127 | 0.41 0.27 0.62 | 0.64 0.79 0.88 | - |
| links | go | 2,000 paragraphs | 111/223/445/895 | 1.4/3.4/7.3/14.2 | 1.19* 1.07 0.99 | 1.21 1.12 0.96 | 235/412/769/1491 | 0.81 0.90 0.96 | 1.00 1.00 1.01 | CPU |
| links | rust | 2,000 paragraphs | 111/223/445/895 | 0.9/2.0/4.3/9.6 | 1.19* 1.07 0.99 | 1.21 1.09 1.17 | 95/171/300/660 | 0.85 0.82 1.14 | 1.00 1.00 1.01 | CPU |
| positioned | go | 4,000 abs boxes | 38/75/150/299 | 2.3/7.9/31.5/121.2 | 1.84* 1.91* 1.95* | 1.79 1.99 1.95 | 238/403/617/1119 | 0.76 0.61 0.86 | 0.97 1.00 1.00 | CPU |
| positioned | rust | 4,000 abs boxes | 38/75/150/299 | 1.1/3.9/14.6/66.9 | 1.78* 1.88* 1.94* | 1.76 1.90 2.20 | 84/165/319/525 | 0.97 0.95 0.72 | 0.97 1.00 1.00 | CPU |
| pdfa | go | 400 sections | 156/312/624/1247 | 0.9/2.0/4.4/10.6 | 1.09 1.10 1.18* | 1.10 1.17 1.26 | 234/432/908/2452 | 0.89 1.07 1.43* | 1.41* 1.61* 1.84* | CPU, memory, PDF size |
| pdfa | rust | 400 sections | 156/312/624/1247 | 0.6/1.4/3.3/8.6 | 1.11 1.14 1.25* | 1.27 1.29 1.38 | 77/144/297/857 | 0.90 1.05 1.53* | 1.41* 1.61* 1.84* | CPU, memory, PDF size |

**Noise, not findings.** A single flagged footprint step with linear steps on
both sides and no match in the other host is macOS footprint under memory
pressure, not growth: `toc` (Go, last step), `running` (Rust, middle step),
`floats` (one step each host; its CPU growth is real, see ST23), `widetable`
(Rust, 1.17 at the last step). `running`'s PDF step 1.17 is followed by 0.86
(1.15, 2.58, 4.68, 9.35 MB). `deep`'s and `fonts`' PDF exponents under 1 are
fixed costs (the fonts) being amortised. The `selectors` document is fixed
(60 sections) and only the rule count doubles, so its exponents under 1 say
that 8x the rules cost 3.8x the instructions.

## 3. The flagged cases, profiled

Rust, Instruments at 1 kHz, N against 8N (`scale.py profile --kind K --n N`).
"Excess" is the large run's time beyond linear: 8 times the small run's.
The per-unit columns are inclusive ms per 1,000 units.

### 3.1 multicol (1,000 -> 8,000 paragraphs; 1.2 s -> 66.7 s, excess 57 s = 85%)

| function | excess ms | at N | at 8N |
| --- | ---: | ---: | ---: |
| `bl-multicol` -> `bl-mc-run` | 56,675 | 1,101 | 8,185 |
| `bl-cn-column` | 55,861 | 1,086 | 8,069 |
| `bm-at` | 12,145 | 251 | 1,769 |
| `mm-head-at` (self) | 8,020 | 168 | 1,171 |
| `lu-clamp` (self) | 6,604 | 122 | 948 |
| `bl-layout-body` (self) | 5,055 | 87 | 719 |

`bl-cn-column`'s time is 94.5% `bl-layout-body`, and the self time is spread
over cheap per-child work (`bm-at`, `lu-clamp`, `af-at`): each column walks
or re-measures the multicol's children from the first one, not from the
column's resume point. That is ST19's pattern (`bl-layout-body`'s `pend`
loop and `rd-deepest` walking children before the resume point) inside
`bl-mc-run`, where D1629's fix does not reach. The work is columns x
children: 3 x 661 columns x 16,000 paragraphs at 8N.

### 3.2 page breaks with named pages of different widths (250 -> 2,000 sections)

0.44 s -> 26.8 s, excess 23.3 s (87%): `fg-layout-model` 9,758 ms per 1,000
pages at 8N against 996 at N, of it `fg-rewidth` 9,754, `fg-adjust` 8,768,
`fg-content` -> `bl-content-inline` 7,432, `fg-restore` 3,431 (22.6x per
unit). Self: `mm-head-at`, `fg-restore` (27x), `fg-rcell` (17x), `fg-copy`.

Forced breaks are not the cause. Variants of the 500/1,000-section inputs
(Rust, instructions):

| variant | 500 | 1,000 | exponent |
| --- | ---: | ---: | ---: |
| three named pages, three geometries (the kind) | 28.8 G | 110.0 G | 1.93 |
| no named pages (same breaks) | 1.81 G | 3.61 G | 1.00 |
| one named page, every section | 2.35 G | 4.79 G | 1.03 |
| three names, one geometry | 2.28 G | 4.64 G | 1.03 |

So the cost is a page whose inline size differs from the one before: in
`fg-layout-model` a width other than the nominal one goes to `fg-rewidth`,
which restores the whole raw model (`fg-restore`) and lays out the whole
content from the root (`fg-content ... root width`) for that page. The
document's boxes x the pages that change width.

### 3.3 floats with shape-outside (250 -> 2,000 floats; 0.9 s -> 41.3 s, excess 34 s = 83%)

`pj-page-local` 19,667 per 1,000 floats at 8N against 2,836; inside it
`pj-bands-put` 15,183 against 640 (23.7x a unit), all self time. Each
paragraph whose float bands changed (`pj-bands-replace`) builds a new copy
of the whole band table (`out`, every other paragraph's rows appended) and
copies it back, so replacing k paragraphs' rows costs k x the table:
paragraphs beside floats x all band rows. The shape math itself
(`ex-rec-take`, `ex-ellipse-half`, `lu-root`) grows 1.3x a unit, i.e.
linearly with a little more per float. Memory: Go's footprint stepped
1.55 then -0.04, not a trend.

### 3.4 one paragraph (12,500 -> 100,000 words; 0.45 s -> 35.3 s, excess 31.7 s = 90%)

| function | excess ms | at N | at 8N |
| --- | ---: | ---: | ---: |
| `tp-para-lines` | 31,564 | 31 | 347 |
| `pa-layout-points` | 31,531 | 31 | 346 |
| `pa-place-atomics-v` | 16,536 | 15 | 181 |
| `pa-walk-first` -> `sh-slice-first` | 16,156 | 20 | 182 |
| `pa-walk-last` -> `sh-slice-last` | 15,375 | 11 | 164 |
| `pa-line-stretch` / `pa-line-offset` | ~15,800 each | 14-16 | 173 |

Self time is 98% `sh-slice-first`, `sh-slice-last` and `sh-cluster-at`.
`sh-slice-first`/`-last` (kin/shape.kin:6789) scan the whole buffer for the
glyphs of clusters `from`..`to`, with no early exit, and `pa-walk-first`/
`pa-walk-last` call them for a logical-order walk, once a line for each of
`pa-place-atomics-v`, `pa-line-stretch`, `pa-line-offset` and the runs:
lines x glyphs. D1103's `pa-line-slices` already finds every line's slice
in one walk for the visual path (`pa-visual-glyphs`); the logical walks do
not use it. Line breaking itself is linear. The paragraph is 200,000 words,
which is unusual, but a 300-page legal or data document set as one `<pre>`
or one `<p>` would see it at 0.35 ms a line already at 50,000 words.

### 3.5 absolutely positioned boxes (2,000 -> 16,000; 0.44 s -> 15.5 s, excess 12 s = 77%)

`rd-absolute-paged` -> `rd-absolute-range` 532 per 1,000 boxes at 8N
against 70; `rd-parent-frag` 665 against 83, its self time and `fr-at`/
`fr-child` 8-10x a unit. `rd-parent-frag` (kin/round.kin:6988) finds the
fragment whose child `f` is by scanning every fragment's children; it is
called for each absolute box from `rd-carry` and `rd-cb-origin`: boxes x
fragments. A parent link written when a fragment is pushed answers it in
O(1).

### 3.6 images in the PDF: every page names every image

`img-reused` writes one image XObject (the same PNG used 64,000 times) and
the PDF grows 4.7 -> 19 -> 82 -> 330 MB for 40 -> 320 pages. In the QDF of
the 16,000-image file every page's `/Resources /XObject` names all 16,000
uses (`/Im0` ... `/Im15999`, all `86 0 R`); the `pdfa` book at 800 sections
has 312 pages x 800 image names = 249,600 entries, and `img-distinct` at
4,000 images 20 x 4,000 = 80,000 names. So the page resource dictionary
lists the document's images, not the page's: PDF size, emission CPU
(`pd-pages-of` -> `pw-flush-over`, `pd-resources-reg`: 17 ms per 1,000
images at 8N against 2) and Go memory (`streamSink.put` 226 MB of the
peak heap at 64,000) all follow. A second, smaller point: a reused image
gets one name per use, not one per XObject.

### 3.7 images in resolve and emission (CPU)

`img-distinct` (2,000 -> 16,000; excess 4.2 s = 76%): `rs-apply` 281 per
1,000 images at 8N against 37, 92% of it `rs-same`'s self time.
`rs-apply`'s image lookup (kin/resolveloop.kin:512) compares the URL with
every pending one, byte by byte, to drop a duplicate; data URLs share a
long common prefix (`data:image/png;base64,iVBORw0KGgo...`), so each
comparison runs deep. URLs x pending URLs. A hash of the URL (or the
pending set keyed like the image cache) makes it linear.

`img-reused` (8,000 -> 64,000; excess 2.4 s = 50%): `gn-picture-list`
(kin/generated.kin:3155) 19.7 per 1,000 against 2.5, all self: for every
element with an image it scans `out`, the list of every image box so far,
for `seen`. It runs twice (`mg-pass`, `ef-picture-keys`). Elements x
images. Plus 3.6's resource names.

### 3.8 grid (6,000 -> 48,000 items; 0.5 s -> 18.3 s, excess 14.3 s = 78%; memory 1.75)

CPU: `rd-grid-widths` 178 per 1,000 items at 8N against 17 (`gp-place`,
`gp-fits`, `gp-occupied`: auto-placement with `grid-auto-flow: row dense`
searches from the grid's start for each item), and `bl-grid-run` 138
against 9 (`bl-grid-reach`, `bl-grid-cell`: every page's fragment walks
every item of the grid). Memory (Go, 3,000 -> 24,000 items, peak heap
49 -> 823 MB): `gp-grow` is 78% of the peak at 24,000. `gp-stride`
(kin/gridplace.kin:124) makes the occupancy array as wide as the explicit
columns plus every item's span end to end (~27,600 at 24,000 items, for a
6-column grid), and `gp-grow` fills `stride x rows` cells: items x items/6.
Bounding the stride by what placement can reach (the explicit columns plus
the widest span, for auto-placed items) makes it items x columns. Dense
packing is quadratic by its definition only if every search starts at the
top; a first-free-cell cursor per row keeps it near linear.

### 3.9 footnotes (2,000 -> 16,000; 0.55 s -> 6.6 s, excess 2.2 s = 34%, exponent rising 1.10, 1.19, 1.33)

`gn-generate` -> `gn-footnote-pseudo` 112 per 1,000 footnotes at 8N
against 16.5; inside, `su-pseudo-value` -> `su-pseudo-resolve` -> `sv-find`
64 against 7.5, self `sv-packed`, `sv-at`, `sv-find`, `sv-step` 9-18x a
unit. `su-pseudo-resolve` (kin/substitute.kin:760) calls `sv-find pstyle
(new-cells) el row 0 1`: with an empty index `sv-first`/`sv-step` walk every
row of the pseudo-element arena, which holds every footnote's
`::footnote-call`/`::footnote-marker` rows. Footnotes x pseudo rows. The
arena's index (as the element arena has) makes it a bucket walk. Also
`fl-run`/`fl-layout` (footflow) grow 3.4x a unit: a second, smaller term.

### 3.10 many small tables (the PDF/A book; 400 -> 3,200 sections, excess 3.5 s = 42%)

`ep-table-paint-inputs` -> `tp-paint-inputs` 777 per 1,000 sections at 8N
against 108, self 693 against 7.5 (92x a unit): the per-page paint inputs
scan every table's records, though each page shows one or two tables
(ST16 made one table's inputs per page; with thousands of tables the scan
over tables is the term). `pm-id` (kin/pdfprofile.kin) grows 3.7x a unit.
Memory: Go's peak heap at 3,200 is 58% `pw-put` (the held PDF, which the
PDF/A claim keeps whole, D1623) and the PDF is quadratic by 3.6 -- the
memory exponent 1.43-1.53 is the PDF's.

### 3.11 inline SVG (250 -> 2,000 pairs; excess 3.2 s = 22%)

`cw-sheet` -> `cw-sheet-match` 1,601 per 1,000 pairs at 8N against 328,
spread over selector matching (`sel-member-spec-in`, `match-from`,
`simple-matches`); `sl-scan` (kin/svginline.kin) 401 against 32 (12.5x a
unit) under `rs-inline-asset` -> `sl-styled`. Mechanism not pinned: a
candidate is a scan that leaves the SVG's subtree, and a selector whose
match cost grows with the number of SVG elements. Footprint is linear but
large: ~0.8 MB per SVG pair (1.66 GB at 2,000 pairs Rust, 3.7 GB Go).

### 3.12 deep nesting (depth 15 -> 120; 0.08 s -> 0.84 s)

`bl-layout-body`/`bl-kid` per page 2,717 per 1,000 levels at 8N against
267: every page resumes inside a nest and lays out the resumed box's
ancestors again, so pages x depth. The work limit's per-page allowance
already assumes this (the tree-depth ceiling); at the 256 ceiling it is at
most ~2x the depth-120 cost. Low.

## 4. Ranked findings and the plan

Ranked by the CPU (or bytes) they cost at the sizes measured and how
plausible the document is. Each is a new B21 item (ST21-ST31).

1. **ST21 multicol columns re-walk the multicol's children** -- quadratic,
   265 s Rust / 595 s Go at 661 pages; any long multicol book. Size M.
2. **ST22 a page width change re-lays the whole model** -- quadratic in
   pages when named pages alternate geometry (landscape tables in a
   portrait book, A5 inserts). 117 s at 4,000 pages. Size M.
3. **ST23 `pj-bands-put` copies the band table per replaced paragraph** --
   quadratic, 173 s at 238 pages of floats. Size S.
4. **ST24 per-line full-buffer slice scans in a paragraph** -- quadratic in
   paragraph length, 141 s at 200,000 words. Size S (use the line slices
   `pa-line-slices` already computes, or an early exit plus a cursor).
5. **ST25 `rd-parent-frag` scans every fragment** -- quadratic in
   absolutely positioned boxes, 67 s at 32,000. Size S.
6. **ST26 page resources list every image of the document** (done, D1651; §7) -- PDF size
   quadratic: 330 MB for 320 pages of one reused icon; any catalogue or
   report with a logo or icons on every page. Size S-M (pdfdl).
7. **ST27 image dedupe and picture-list scans** (done, D1653; §7) -- `rs-apply`'s pending URL
   scan, `gn-picture-list`'s `seen` scan. 1.84 / 1.43. Size S.
8. **ST28 grid occupancy array and per-page item walks** -- quadratic
   memory (1.67 GB at 48,000 items) and CPU 1.75. Size M.
9. **ST29 footnote pseudo-elements resolved by an unindexed arena scan** (done, D1653; §7) --
   1.33 and rising, 6.3 s at 16,000 footnotes. Size S.
10. **ST30 paint inputs scan every table** -- 1.25 on a book of 3,200 small
    tables (and `pm-id`). Size S.
11. **ST31 inline SVG cascade and `sl-scan`** -- 1.31; mechanism to pin
    first. Size S (investigation) + fix.

Not an item: deep nesting (bounded by `tree-depth`, the `work` limit's
allowance already models it).

## 5. Reproduce

    W=/tmp/scale; python3 bench/stress/scale.py build --work $W
    python3 bench/stress/scale.py run --work $W --out $W/hunt.jsonl --jobs 2 --cap-mb 4500
    python3 bench/stress/scale.py report $W/hunt.jsonl --md
    python3 bench/stress/scale.py profile --work $W --kind multicol --n 1000      # N and 8N, then growth
    python3 bench/stress/scale.py profile --work $W --kind grid --host go --n 3000
    python3 bench/stress/scale.py growth $W/prof-grid-go-3000.peakheap.folded \
        $W/prof-grid-go-24000.peakheap.folded --units-a 3000 --units-b 24000   # heap growth

The fixes' runs (§6): `scale.py run --kinds empty,multicol,breaks,positioned
--hosts rust,go` and `--kinds floats --hosts rust` on a build of the fixed
tree, `docs/research/data/d1652/scale-fix.jsonl`.

The hunt took ~3,060 CPU-seconds and ~1.5 hours wall at load 8-33; the
inputs at 8N are up to 12 MB (`img-distinct`), and the work directory
(Rust target, profiles) ~0.5 GB: delete it afterwards. The raw results are
`docs/research/data/d1650/scale-hunt.jsonl`.

## 6. Fixes: ST21, ST22, ST25, ST23 in part (D1652, D1654, D1655)

Rust instruction exponents per doubling (`scale.py run`, the same kinds and
sizes as §2; after: main ac78a033 plus these changes (rebased onto 23bb38b1 for the gates), M1 Pro, load 9-22,
`docs/research/data/d1652/scale-fix.jsonl`):

| case | before (§2) | after | Rust CPU at 8N before -> after | Go CPU at 8N |
| --- | --- | --- | --- | --- |
| multicol (2,000 -> 16,000 paragraphs) | 1.95 1.97 1.99 | 1.03 1.00 1.02 | 264.8 s -> 2.8 s | 594.7 s -> 5.0 s |
| breaks (500 -> 4,000 sections) | 1.93 1.97 1.99 | 1.07 1.17 1.29 | 116.7 s -> 2.1 s | 192.6 s -> 3.7 s |
| positioned (4,000 -> 32,000 boxes) | 1.78 1.88 1.94 | 0.98 1.00 1.00 | 66.9 s -> 3.1 s | 121.2 s -> 5.2 s |
| floats (500 -> 4,000 floats) | 1.63 1.94 2.01 | 1.35 1.53 1.82 | 172.7 s -> 44.7 s | (not run) |

**ST21, the multicol (D1652).** The term was not the columns' walk: each
column starts at its resume point. It was the MEASURE. A parent lays a
child out with no room first and compares it with the room (D1064), and a
multicol container's measure with no room balanced everything left in it --
one column of all of it for the height, then a run of every column for
each of the search's ~20 heights -- once or twice a page (`bl-multicol`'s
`NO ROOM AT ALL`; the Go trace at 1,000 paragraphs: 1.23 M fragments made
by the first page's two measures, 2,928 by the page's real columns). The
D1064 cap did not reach it: a formatting-context root got none. Now:

- `bl-kid-cap-in` hands a cap to a multicol container and to a container of
  column sets (`bl-mc-capped`) where no float is in the walk's arena (the
  band beside floats a context takes reads its whole measure) and it has no
  `clear`.
- `bl-multicol` with no room and a cap calls `bl-mc-cut`: one unbounded
  column of the content laid out to a cap of its own, `2 x ncol x` what the
  box needs to pass its cap (the column walk takes a cap now, `bl-own-cap`,
  and only `bl-mc-cut` hands one). Its children's last border edge `tp` is a
  lower bound of that one column's height (D1064's argument), and the
  columns the measure would balance hold that prefix less at most one
  truncated margin a column break (css-break-3 5.2; lines break at the same
  width, a sliced box draws its edges once, `widows` and `avoid` move
  content to a later column, never out of it), each no more than `mp`, the
  largest block margin among the prefix's boxes. So the balanced column
  height `hi` has `ncol x hi >= tp - (ncol - 1) x mp`, and where that passes
  the cap the measure is a cut fragment of it (`bl-cut-mark`, the start edge
  plus the bound, the box's own margins), laid out again against the room
  or in full (`bl-cut-keeps`) as any cut measure. Not taken: a float placed
  in the prefix (clearance, and a float's column, could shorten the
  columns), page floats (`bl-pf-metadata`), over 64 columns, and a bound
  short of the cap.

**ST22, page geometry (D1654).** Two places laid the whole model out again
for a page whose width, height or inset side differed from the page
before: `fg-adjust` (the line windows) and `fl-run` (the named-page flow's
page loop). Both are functions of the geometry alone. `fg-adjust` keeps the
three cells a box it reads (inline and block start edge, content width) for
the first 16 geometries (`fg-geo-keep`); `fl-run` keeps the last three
models besides the page's (`fl-geo-slots`, each with its geometry and its
`rd-margins-safe-count`) and swaps a page's back in with a new port form,
`cells-swap` (two arenas' contents exchanged, nothing copied; Go, Rust,
Java, C# ports -- a copy would have been the whole model a page again). A
document of one geometry keeps none. LEFT (1.17, 1.29; new item ST32): a
page whose geometry differs from the accepted one still copies the token
arena and carries progress over every box (`fl-copy`, `fl-progress-carry`,
8.9x and 11.4x a unit at 8N), `rd-deepest` asked by `rd-table-blank-before`
walks a spanning box's children in the named-page flow (D1629's path
summary is the page loop's, not `fl-run`'s), and emission's
`db-page-area-owned`/`db-ix-next` grow 7.8x and 12.9x a unit.

**ST25, absolute boxes (D1655).** Four scans a box, each of the whole
document: `rd-parent-frag` (every fragment's children, a few times up the
tree in `rd-carry`, `rd-cb-origin`, `rd-abs-move`, `rd-abs-inflow`,
`rd-static-later`), `fr-first-of` (every fragment, for the containing
block and the static parent), the flow placements of the containing block
(`rd-abs-tall`, `rd-abs-move`, `rd-abs-inflow`, `rd-static-later`'s three
loops), and `rd-first-placement` in `rd-abs-pages`. Each is an index now,
built in the order the scan answers in and grown with the arena, since
those passes only append: `rd-pix-ensure`/`rd-parent-ix` (the lowest
fragment that has `f` as a child), `rd-first-ix` (a box's lowest fragment
that is not a cut or a marker), `rd-flow-chain` (each box's flow rows in
row order), `rd-first-row-ix` (a box's first placement).

**ST23, float bands (D1655, in part).** `pj-bands-replace` put a page's
paragraphs into the band table one at a time, `pj-bands-put` copying the
whole table row by row for each; now one pass copies the runs between them
whole (each paragraph's run found by halving, the table being in paragraph
order) and swaps the result in. 2.01 -> 1.82 at the last step, 173 s ->
45 s at 4,000 floats; the table is still copied once a page. LEFT (ST33):
`tp-refit-in` rebuilds the band index over the whole table each page
(`tp-band-index-sorted`), `tp-paragraph` filters the whole table for each
paragraph's floats (`rd-para-flts`, a linear scan the index it is handed
would answer), and `rd-bands-at`/`rd-para-bands-of` grow 1.3-5.5x a unit.

**Not done: ST24** (one long paragraph's slice scans): every logical-order
walk passes its own `from`..`to`, and the per-line slices (`pa-line-slices`)
answer only a line's; threading them through `pa-place-atomics-v`,
`pa-line-stretch`, `pa-line-offset` and the run walks is its own change.

**Byte identity.** Four-host inventory (`remote-gates --inventory --base
main --expect-identical`): VERDICT PASS, 1,833 inputs, 0 changed, the four hosts agree (run 48816636901 on the final tree, main 23bb38b1; 48810304170 on d405e633; 48799571760 before the last index; `docs/research/data/d1652/inventory-summary.json`). The stress inputs of §2 (multicol,
breaks, positioned, floats at N..4N) and the guard inputs `cmp`-identical
against main on the Rust CLI.

**Small documents and the book.** 60 `smalldoc.py` documents and benchbook
24, Rust CLI, interleaved base/after, two rounds: instructions 7,257 ->
7,245 M (small documents, -0.2%) and 7,953 -> 7,961 M (book, +0.1%); CPU at
the 10 ms clock's resolution, equal (book 0.58-0.65 s both).

## 7. ST26, ST27, ST29 fixed (D1651, D1653)

D1651 (ST26): a page's `/Resources /XObject` names the pictures that page
draws, one name an XObject (`pd-pics-name`, `pd-resources-reg`, kin/pdfdl.kin);
the file changes, what each page draws does not (the D1651 row's evidence).
D1653 (ST27, ST29): `rs-apply`'s pending URLs are a hash index (`dx`, a host
arena), `gn-picture-list` marks what it listed and maps the generated chains'
owners once, `gn-generate` keeps one note's pseudo-element rows at a time,
and `pd-same-picture`'s question and `pd-xobject-of` are answered by index and
halving in the writer; byte-identical. Same harness, both hosts, main
f3da16d7a against the D1651+D1653 tree, interleaved on a load of 17-25
(`docs/research/data/d1651/scale-{before,after}.jsonl`, `.txt`):

| case | host | instr. exponents before | after | CPU s at 8N before -> after | PDF at 8N before -> after |
| --- | --- | --- | --- | --- | --- |
| img-reused (8,000 -> 64,000 uses of one PNG) | rust | 1.14 1.27 1.43 | 1.02 1.05 1.12 | 4.95 -> 2.48 | 329.9 -> 1.21 MB (PDF exponent 2.01 -> 0.99) |
| img-reused | go | 1.31 1.50 1.65 | 1.06 1.05 1.15 | 10.0 -> 4.35 | same file |
| img-distinct (2,000 -> 16,000 PNG/JPEG) | rust | 1.52 1.71 1.84 | 0.96 0.99 1.02 | 5.45 -> 0.75 | 27.2 -> 5.97 MB (1.77 -> 1.00) |
| img-distinct | go | 1.50 1.70 1.83 | 0.96 1.00 1.02 | 6.53 -> 1.37 | same file |
| footnotes (2,000 -> 16,000) | rust | 1.10 1.20 1.33 | 1.01 1.04 1.09 | 6.71 -> 5.08 | unchanged |
| footnotes | go | 1.15 1.29 1.43 | 1.02 1.06 1.11 | 12.44 -> 9.07 | unchanged |
| pdfa (400 -> 3,200 sections) | rust | 1.11 1.14 1.23 | 1.09 1.11 1.21 | 9.27 -> 7.51 | 77.5 -> 14.1 MB (1.84 -> 1.00) |
| pdfa | go | 1.09 1.10 1.17 | 1.08 1.08 1.11 | 11.42 -> 9.6 | same file |

Every PDF exponent is now 0.95-1.00. What is left above 1.10: `img-reused`'s
last step (1.12 Rust, 1.15 Go) is layout, not pictures -- the 8,000 -> 64,000
profile (Rust) puts 8.4% of the large run beyond linear, all in projection:
`rd-place-atomics-wm` (kin/round.kin) 0.50 -> 4.05 ms per 1,000 images, its
`rd-fp-at` self time 10x a unit, each atomic inline scanning the placed rows
from its window's first owner for its line box (logged as ST34). `pdfa`'s is
ST30 (`tp-paint-inputs`, `pm-id`), unchanged here.

Guards: `bb engine` "D1651 D1653 picture and footnote work scales linearly"
-- bytes and emission CPU of one picture at n and 4n, a page's names read
back from the file, resolve CPU of distinct pictures at n and 8n, generated
content CPU of footnotes at n and 4n.

## 8. Fixes: ST32, ST33 in part, ST24 (D1664, D1665, D1666)

Rust instruction exponents per doubling (`scale.py`'s kinds and sizes, Rust
CLI, 1 thread; base main ed0286c5, after the final tree; numbers in
`docs/research/data/d1664/scale-fix.json`):

| case | before (§6) | after | Rust instructions at 8N before -> after | Rust CPU at 8N |
| --- | --- | --- | --- | --- |
| breaks (500 -> 4,000 sections) | 1.05 1.17 1.29 | 0.98 1.01 1.03 | 32.8 G -> 21.9 G | 2.1 s -> 1.4 s |
| paragraph (25,000 -> 200,000 words) | 1.96 1.98 1.99 | 0.97 1.04 1.11 | 1,104 G -> 9.0 G | 112 s -> 1.0 s |
| floats (500 -> 4,000 floats) | 1.35 1.53 1.82 | 1.11 1.18 1.56 | 492 G -> 220 G | 46 s -> 25 s |

**ST32, page geometry's rest (D1664).** Four terms, each a page times the
document:

- `fl-run` (the named-page flow) made `current-tokens` the accepted tokens
  again with `fl-copy` (the whole arena) twice a page whose geometry moved,
  and carried progress over every box (`fl-progress-carry`). Now
  `fl-tok-sync` writes back only the cells that can differ: those the
  carry wrote, those `rd-tokens-in` wrote into the accepted arena (its log,
  D1490's `rd-tok-put`), and the three page cells the layout rewrites (its
  overlays are undone before it answers); a length that differs, or grid
  tracks (`fl-size-continuation` moves item cells), copies the lot. The
  carry (`fl-progress-carry-rows`) visits the boxes of the last accepted
  page's rows, once each: a box's cell is a resume point only where
  `rd-tokens` set it from those rows.
- `rd-deepest` (asked by `rd-table-blank-before`) and the layout's pending
  walk read every child after the resumed one, since `fl-run` never wrote
  D1629's path summary. It writes it now after each accepted page
  (`rd-pend-summary`, both arenas), where no grid track moves a cell.
- `db-ix-next` scanned a box's placements from its first for each page, and
  the root and a long section have one a page. `db-index` notes (cell 5)
  when every box's placements are in page order, as a projection writes
  them, and the next placement is then found by halving: both tests
  (placement past `after`, page at least `page`) are monotone along the
  list, so the answer is the later of the two first members, if it is on
  the page.

**ST33, shape-outside floats, in part (D1665).** A paragraph's float rows
were filtered out of the whole band table (`rd-para-flts`); the text pass
held an index of it (`tc-band-index`, or `tp-band-index-sorted`) and now
reads it (`rd-para-flts-ix`, threaded into `tp-paragraph`; a path with none
scans as before). The refit built that index over every row and box each
refit; `pj-page-local` now keeps it across refits (`pj-ix-replace`): in a
table in paragraph order the index is each box's first row and count, the
replace rewrites only from the run of its smallest paragraph, each
paragraph put in takes its run's place and every other run there moves
whole, so the runs past the page's are walked (not their rows -- a
shape-outside paragraph has a few hundred), and the row list, the rows
themselves, is cut or grown at its end. `pj-bands-replace` copies from that
first run, not from the table's start, and writes in place where each
paragraph keeps its count of rows. LEFT (ST35): the band table is
document-wide and a page's refit still moves everything after its first
paragraph (`pj-bands-replace`, memmove-speed, 1.6 s of excess at 4,000);
`rd-para-bands-of`'s strips grow 1.5x a unit (a paragraph banded by more
floats as the document grows, `ex-rec-take`), `ex-rec-find` scans every
shape record for each float (5x), `in-fill-changed` folds the body's every
child a refit (5x), and the pins table is put one paragraph at a time
(`pj-bands-put`, 5.7x).

**ST24, one long paragraph (D1666).** Two terms. Each line's stretch and
offset (`pa-line-stretch`, `pa-line-offset` -> `pa-line-target` ->
`pa-layout-points`/`pa-shaped-points-way`) found its slice by scanning the
whole glyph buffer (`sh-slice-first`/`-last`); `pa-line-stretch-s` and
`pa-line-offset-s` take the slice `pa-line-slices` (D1103) already computes
in one walk, and the two callers that run once a line and box
(`tp-para-runs`, `pa-place-atomics-v`) hand it over (-2: scan, where the
slices overlap). Then emission drew a text box's whole run on every page
its paragraph is on, showing only the window's lines
(`db-feature-text`); it now steps over a line before the window by its
glyphs' metadata alone and stops at the window's end. The step-over is what
is left (1.11 at the last doubling): a line's metadata has no index, so
reaching the window costs the glyphs before it, a few instructions each.

**Guards.** `bb engine` "D1664 scale hunt": alternating geometry at 1,500 and
6,000 one-line pages, 4n under 4.7x n (before 5.9x, after 3.5x, Go render
CLI, min of three), and a justified paragraph of 3,000 and 12,000 words,
under 5x (before 10.4x, after 2.6x). ST33 has no CPU row: at a size the
gate can afford the two forms differ by under 15% (scalegen floats at 125
and 500 in Go: 6.3x, 5.7x). Laws: `dlindextest` (placements in page order,
halved, against the scan), `pagelocaltest` (random tables in paragraph
order and random refits: the kept index cell for cell the one built again,
the table the one each paragraph put in alone gives, each paragraph's floats
through the index the scan's; refits in place and refits that move rows
both). And D1652's open risk, its bound from above: "D1664 multicol
measure" -- six one-line paragraphs, 40px margins, the first's top margin
none, two columns: `tp` = 6 x 14 + 5 x 40 = 284, balanced 3 x 14 + 2 x 40 =
122 a column, exactly (284 - 40) / 2; a `break-inside: avoid` multicol stays
in 126px and moves in 121px. A bound of `tp / ncol` (142) moves it.

**Byte identity.** The scale inputs above (breaks, paragraph, floats at every
size) `cmp`-identical against main on the Rust CLI; 60 small documents and
book 24 identical; four-host inventory: see the D rows.

**Small documents and the book.** 60 `smalldoc.py` documents and benchbook
24, Rust CLI, interleaved base/after, two rounds: instructions 7,257/7,258 ->
7,240/7,280 M (small documents, within 0.3%), 7,960/7,958 -> 7,961/7,966 M
(book, +0.1%); CPU equal at the clock's resolution (small 0.60-0.65 s, book
0.57-0.64 s both).

## 9. Fixed since: grid, cut tables, inline SVG (D1656-D1658, 2026-12-11)

Same harness, same N, Rust CLI and Go render, 1 thread; "before" is §2
(main 3fb98727), "after" the three changes on main ac78a033 (`svg`,
`pdfa`) and d405e633 (`grid`, with the index's last loop); instruction
exponent per doubling, last step's cost. Every render byte-identical to
main (remote inventory vs 2f4e6df0, 1,833 inputs, four hosts).

| case | host | e(ins) before | e(ins) after | footprint at 8N before -> after | CPU at 8N before -> after |
| --- | --- | --- | --- | --- | --- |
| grid (ST28) | rust | 1.44 1.61 1.75 | 1.02 1.07 1.12 | 1,672 -> 328 MB (e(fp) 1.75 -> 1.14) | 20.4 -> 3.6 s |
| grid (ST28) | go | 1.50 1.65 (8N skipped, 6.4 GB projected) | 1.03 1.10 1.17 | 2,172 MB at 4N -> 342 MB; 654 MB at 8N | 9.6 s at 4N -> 3.1 s; 6.3 s at 8N |
| pdfa (ST30) | rust | 1.11 1.14 1.25 | 1.10 1.08 1.14 | 857 -> 776 MB | 8.6 -> 5.3 s |
| pdfa (ST30) | go | 1.09 1.10 1.18 | 1.06 1.08 1.15 | 2,452 -> 2,400 MB | 10.6 -> 9.1 s |
| svg (ST31) | rust | 1.10 1.18 1.31 | 1.00 1.01 1.02 | 1,661 -> 1,794 MB (linear) | 14.9 -> 11.2 s |
| svg (ST31) | go | 1.09 1.19 1.32 | 0.99 1.01 1.01 | 3,693 -> 3,693 MB | 25.7 -> 17.2 s |

**Grid (D1656).** Three terms. (1) `gp-stride` bounds the occupancy array
by what placement can reach -- the explicit columns, the definite column
ends plus the spans of the items locked to a row (step 2 places each past
every cell taken so far), and the widest span of an item with no column --
not every span end to end: an auto-placed grid's array is its rows x
columns, not items x items / columns. (2) Dense packing searches from the first free cell, not the
first cell: nothing fits on a taken one (`gp-free-from`, a cursor that only
moves forward). (3) `rd-grid-widths` found each item with `rd-flex-kid`
(the i-th in-flow child, a walk from the first: items^2), and each page's
fragment walked every item several times (`bl-grid-reach`,
`bl-grid-carries`, `bl-grid-rest`, `bl-grid-split`, the sizing walk and
the window's re-layout). The children are listed once, and `rd-grid-widths`
writes an item index after the grid's row table (`bl-gx-build`): prefix
maxima of the items' end lines (the window's first item by bisection),
suffix minima of their starts and maxima of their ends (`bl-grid-rest`),
the furthest end above each row (`bl-grid-reach`, `bl-grid-carries`), and
the items by start row (`bl-grid-split`). At 8N the excess over linear is 7%
(was 78%); what is left is the per-page row arrays (`cands`, five cells a
row of the whole grid, and the loops over them), O(rows) a page.

**Cut tables (D1657).** The profile pinned it: `tp-paint-inputs`' time was
`cells-append` (and its `drop`) of the whole table model into `whole` -- a
fresh copy for every collapsed table a page cuts (D1591), table x boxes.
`whole` is now copied once a document; the next cut table drops the last
one's edges and restores its grid row, the only cells `te-build-objects`
writes (a dev check comparing the restored copy with `model` on every reuse
ran over the table corpus and the 3,200-table book without a difference).
`pm-id`'s four passes over the held PDF are one. What grew after that was
`pm-id` and `pd-pages-of` over a PDF quadratic in pages (ST26); on main with
D1651 the case is linear: Rust 1.08/1.06/1.09 (4.6 s at 3,200 sections), Go
1.07/1.06/1.09 (7.4 s), PDF size 0.99/1.00/1.00; Rust footprint 1.19 at the
last step is the whole file the PDF/A claim holds (D1623).

**Inline SVG (D1658).** Two mechanisms, both pinned. (1) SVG presentation
attributes enter the cascade as one rule a distinct pair,
`:where(svghint|*[fill="#c0ffee"])` (D1202); D1395 bucketed such a rule by
the attribute's NAME, so every element with a `fill` was matched against
every distinct fill of the document. `sel-subject-hint` now keys `[a=v]`
(also inside a `:where()`/`:is()` of one compound) by name and value,
ASCII-folded both (kind 7), and an element looks up each of its attributes'
name-and-value keys where the sheet has any. (2) Each inline copy walked the
whole document for the SVG roots of its tree, every root's subtree for an
SVG `<style>`, and every root not yet kept for an id its references named
(`sl-scan`, `sl-id-named`) -- three document walks a copy. A memo per
resolve (`sl-memo-build`, held by the host across the copies) holds the
roots, each tree's count and `<style>`, and the short ASCII ids by the hash
slot a reference sets; the reference table records the slots it sets, and
`sl-keep` follows only those. The footprint is linear but large: ~0.8 MB a
pair is the `<use>` copies, each of which carries the whole 20-symbol sprite
root with its per-element style records (`sr-link`/`sa-context-set`, 436 KB
a copy, and `sa-encode` again at emission); copying only the referenced
symbols would change what a copy holds (a structural selector in the SVG
cascade sees the siblings), so it is left. A third, smaller term remains:
`si-variants-budget`/`si-parent`/`si-prepared` (kin/svgimage.kin) scan every
image row for each picture a page draws -- pictures x distinct SVGs -- which
shows on thousands of single-shape SVGs (the engine row's 4.8x for 4x) but
not on the hunt's `svg` kind.

Guards: `bb engine` "scale linearly" rows (n and 4n of a generated grid, cut
tables and inline SVGs, CPU min of three, the grid's Go allocation too, six
the line); `bb gridplace` places 3,000 seeded grids as its second
implementation does and bounds an auto-placed grid's array by its columns x
rows; a kin law (`blocklayouttest`) answers every page question from the
index and from the walks on 150 random grids; `cascadelooptest` keys a
value selector and an element alike. Data: `docs/research/data/d1656/`.

## 10. Fixes: ST35 and ST33's rest, ST34 (D1669, D1670)

Instructions retired per doubling (`scale.py run`, the same kinds and sizes,
1 thread; base main 2f4e6df0, after the final tree; one process a render,
M1 Pro, load 16-37; `docs/research/data/d1669/scale-{base,after}.jsonl`):

| case | host | before (§8) | after | instructions at 8N before -> after | CPU at 8N |
| --- | --- | --- | --- | --- | --- |
| floats (500 -> 4,000 floats) | rust | 1.11 1.18 1.55 | 1.00 1.10 1.33 | 220 G -> 70 G | 24.3 s -> 5.3 s |
| floats | go | 1.09 1.18 1.57 | 0.98 1.11 1.38 | 350 G -> 129 G | 34.8 s -> 9.2 s |
| img-reused (8,000 -> 64,000 uses) | rust | 1.02 1.06 1.12 | 0.99 0.99 1.00 | 38.5 G -> 32.1 G | 2.47 s -> 2.04 s |
| img-reused | go | 1.02 1.08 1.16 | 0.98 0.99 1.00 | 63.4 G -> 50.2 G | 4.18 s -> 3.18 s |

**ST35 (D1669), shape-outside floats.** Five terms, the first three named
by §8, the last two found once those were gone:

- *The band table and the pins, page-local.* Inside the page loop every
  reader of the two document-wide tables reads a box's rows through the
  index `tp-band-index-sorted` makes (the text pass through `bix`/`blist`
  since D1665; `pj-page-cands` now through `pj-xt-rows`), so a box put in has
  its new rows appended at the table's end and its index pointed at them, its
  old rows marked no one's (paragraph -1, which the scanning readers skip),
  and `pj-xt-close` writes the table back in paragraph order when the loop
  ends -- the table `pj-bands-replace` and `pj-bands-put` leave, since a box's
  rows were one run and every put replaced the run whole. A refit moved every
  row after the page's first paragraph (memmove-speed) and each pin copied
  the whole pins table; now a refit costs its own rows. A table not in
  paragraph order going in, or rows not all their box's, take the old path.
- *`ex-rec-find`'s scan*: `ex-rec-index` writes (box, record) pairs once, the
  first record of a box found by halving (`ex-rec-ord-ix`); an arena whose
  boxes do not ascend is scanned as before.
- *The strips.* `rd-shape-strips` -- a one-pixel strip a bisection or a root
  -- was three quarters of the run, and the same float is cut against the
  same paragraphs again and again: each refit bands its page's paragraphs,
  a page laid out again bands them again, every round bands the document.
  Its rows are a function of what it reads: the record (fixed for the
  projection), twelve geometry arguments, the float's eight border and edge
  cells and its direction. `rd-strips-memo` keeps each float's last four cuts
  keyed by all 22 (`pj-run` holds the cache across pages and rounds, in the
  same arena as the record index); a hit gives the kept rows with the
  paragraph's number. One entry a float was not enough: a float bands the
  paragraph after it and the one after that, and one entry thrashed (3% of
  the instructions at 2,000 floats saved; four entries, 54%).
- *`in-fill-changed`* folded the body's every child each refit (the chain of
  a changed paragraph ends at the body). The fold over a box's children is
  two folds, min the largest outer min and max a run of floats summed and
  reset by an in-flow child or a `clear`; written as what a run of children
  does to (wmax, run) -- no break: `run += S`; a break: `(max(w, r + P, B),
  S)` -- both compose, so a box of 64 or more children keeps a tree of run
  summaries (`in-fill-changed-x`) and a refit puts in its changed children's
  leaves and reads the root. Exact where the sums are: `lu-add` saturates, so
  the tree answers only while the children's contributions sum, in
  magnitude, to the limit or less (the root keeps that sum), and the box is
  folded child by child past it. Children not changed are not read again:
  their rows are the last fold's (only this pass writes them in the page
  loop) and their inline margins, edges and flow are the cascade's. Under the
  BG oracle (`rn-bg-oracle`) `pj-page-local` folds the whole box too and
  panics on a difference: an oracle Go build rendered all 1,526 tracked test
  inputs and the floats inputs at 500 and 1,000 with no difference.
  `in-replace-changed-x` clears the last call's marks through its list
  rather than the whole arena.
- `rd-page-order`'s last-page table started at box 0, so a refit's
  placements (late boxes in a long document) filled the document's width;
  it spans the placed boxes now.

**What is left (ST37).** The last step's 1.33 is mostly two more rounds of
the band loop: 500-2,000 floats settle in three rounds, 4,000 in five
(`--limit rounds=3` refuses it, and 4), and each round bands and lays out
the whole document; and per refit `tp-refit-in` still clears five box-sized
arenas, the layout's page walk 1.4x a unit. Memory grows by the kept cuts and
the appended tables (each written back once its dead rows pass its live
ones): Rust footprint 280 -> 313 MB at 4,000 floats (38 -> 50 MB at 500),
still linear.

**ST34 (D1670), one picture 64,000 times.** `rd-place-atomics-wm` scanned the
placements from its window's first owner for each atomic row's owner: 64,000
pictures in 3,200 paragraphs, each reading every paragraph's placement.
`rd-owner-chain` chains the placements of `first-owner`..`n0` by box once a
call (the loop only appends past `n0`), and each row walks its owner's
placements in the scan's order (`rd-owner-first`, `rd-owner-next`; a negative
owner walks them all, as the scan matched).

**Byte identity.** The floats inputs at 500-4,000 and img-reused at
8,000-64,000 `cmp`-identical against main on the Rust CLI; 60 small documents
and book 24 identical; the four-host inventory: see the D rows.

**Small documents and the book** (60 `smalldoc.py` documents, benchbook 24;
Rust CLI, interleaved base/after, two rounds): instructions 7,314/7,318 ->
7,362/7,326 M (small documents, +0.4%, within the run-to-run spread of the
same binary, 0.5%), 7,971/7,976 -> 7,998/7,972 M (book, +0.1%); CPU equal at
the clock's resolution (small 0.60-0.61 s, book 0.59-0.61 s).

**Guards.** No `bb engine` CPU row: at sizes the gate affords the two forms
differ by 12% (floats 500 -> 2,000: 4.9x before, 4.3x after; img-reused
8,000 -> 32,000: 4.25x, 3.94x), which is load noise. Laws instead, each the
indexed answer against the scan it replaces: `pagelocaltest`
test-an-appended-table-is-the-table-put-in (40 random tables x 6 random puts:
each box's rows through the index, the text pass's two readers, the closed
table, a refused put), test-the-shape-record-index-answers-the-scan,
test-the-owner-chain-is-the-scan; `roundtest`
test-a-kept-shape-cache-answers-as-a-fresh-one (one cache across 36
geometries, each asked twice); `intrinsictest`
test-the-kept-fold-is-the-whole-fold (100 paragraphs, 42 refits, the last two
past the saturation guard); `bgpagetest`'s late boxes for `rd-page-order`;
and the oracle above.

## 11. ST37: one changed paragraph a refit, and what a refit clears (D1676, D1677)

**D1676, the band rounds (owner decision 2026-12-14, variant ONE).** The
page-local fit (`pj-page-local`, BA10c') refitted every paragraph of a page
whose rows moved, all at once, each at most four times a round. A page
settles front to back: refitting the first changed paragraph moves every
line after it, so the later paragraphs of the page had been refitted
against rows that the earlier refits made stale, spent their four refits on
them, and were left for the round loop -- and D1069's cycle-breaker, which
pins a paragraph whose new rows it was broken with before, pinned them to
the union of those stale rows (rows no float gives them). `pj-page-cands-x`
now answers the page's FIRST changed paragraph only, in paragraph order;
the pages are laid out again and the rest are banded from that layout.
Go probe (`Engine.Project`, A4; `Projection.BandPins`, new, internal: the
distinct paragraphs of the pins table at the end; data/d1676/probe-*.txt):

| floats | rounds before | after | pinned before | after | pages before | after | Chrome |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 100 | 3 | 3 | 18 | 0 | 6 | 6 | |
| 400 | 4 | 3 | 91 | 0 | 25 | 23 | |
| 500 | 4 | 3 | 116 | 0 | 30 | 29 | 29 |
| 1,000 | 4 | 3 | 213 | 0 | 60 | 57 | |
| 2,000 | 4 | 3 | 427 | 1 | 119 | 114 | |
| 4,000 | 6 | 3 | 897 | 2 | 238 | 226 | |
| 8,000 | 7 | 3 | 1,951 | 4 | 475 | 452 | |

(`Rounds()` counts the settling round; three is two band rounds.) THE BYTE
CHANGE IS THE PIN ARTEFACT GOING AWAY. At 500 floats local headless Chrome
prints 29 pages and 1,097 text lines (`pdftotext -raw`, footers dropped);
nome before 30 pages and 1,179 lines, of which 611 (51.8%) are lines Chrome
broke the same way; after 29 pages and 1,098 lines, 781 (71.1%) as Chrome
breaks them (data/d1676/lines-500.txt). The 81 extra lines before were
paragraphs wrapped short beside floats that were not there -- page 10
(r-base-10.png, r-one-10.png, r-chrome-10.png): "Did he said ledger more
these would liability in how made / balance between." wrapped at a stale
row with nothing beside it; after, "Could hyphenation still deferral us much
long see much from he entity what those / he." breaks where Chrome's does.
The four-host inventory is byte-identical (no tracked input, small doc,
book or invoice has a paragraph that refits twice on one page). Instructions
fall with the rounds: 336 G -> 253 G at 8,000 floats, 128 G -> 94 G at
4,000 (Go, data/d1676/scale-base-one.txt).

**D1677, what a refit clears.** `tp-refit-in` filled five box-sized arenas
(`bface`, `seen`, `owidths`, `touched`, `mark`) per call, O(boxes) a refit;
one refit a paragraph made that O(paragraphs x boxes). They are now filled
once (a call's first) and each call puts back what it wrote
(`tp-refit-unwrite`): the broken paragraphs' boxes and those below them
(the characters' owners `tp-para-faces`, `tp-object-width` and the text rows
write at), the boxes the walk touched (`tp-inline-block-metrics`'s
`owidths`), `order`'s marks. The page loop's line windows did the same per
page: `rd-line-windows` filled `next` one a box and `rd-page-order` a box
span from the body (placed on every page) to the last box;
`rd-line-windows-x` and `rd-page-order-x` put to nought only the
placements' boxes of caller-kept arenas. Under the BG oracle every refit
checks every cell is back and every page's windows equal a fresh call's; an
oracle Go build rendered all 1,526 tracked test inputs and floats
100-2,000 with no panic (data/d1677/oracle-sweep.txt). Byte-identical
(floats 500-8,000 `cmp`, 60 small docs, book 24).

The exponents did not move: instructions per doubling 500 -> 8,000 floats,
Go, interleaved (data/d1677/scale-one-after.txt):

| | 1k/500 | 2k/1k | 4k/2k | 8k/4k | at 8,000 |
| --- | --- | --- | --- | --- | --- |
| before D1676 | 0.98 | 1.11 | 1.38 | 1.39 | 336 G, 23.9 s |
| D1676 | 1.06 | 1.14 | 1.26 | 1.42 | 252 G, 19.0 s |
| D1677 | 1.07 | 1.14 | 1.25 | 1.41 | 247 G, 17.5 s |

The clears were memory traffic more than instructions (pprof: `CellsFill`
2.0 s of 19.9 at 8,000 floats, mostly page faults; 247 G against 252 G).
What grows now (pprof, 1,000 against 8,000 floats, time beyond 8x):
`bl-layout-body`'s resumed walk scans every child before the one the body
resumes at for a deferred float or pending paragraph whenever the path
summary is not clear (`bl-pend-clear` 0, D1629) -- the body of a float
document has a child a paragraph or float, so each page laid out again
costs the children before it (2.1 s, and `rd-deepest`'s scan 0.7 s); the
refit walk asks `pa-context` of every ancestor up to the body, which scans
the body's children for an inline one (0.6 s); `tc-record`'s copies
(0.6 s); `ex-rec-take`'s strips (1.0 s). The first two are the layout's
page walk ST37 named; they are left as ST38.

## 12. ST38: the page walk reads the live children (D1682)

**What grew.** D1629's path summary lets a resumed page skip the pending
walk (`bl-layout-body`, every child before the resume point) and
`rd-deepest`'s scan (every child after it) only when nothing beside the
resume path is live. A float document's pages almost never are clear: a
float that does not fit is deferred (`fr-deferred`) to the next page, so on
1,000 floats 10,593 of 10,910 summary reads were "unknown" and both walks read
the body's children again (Go probe, data/d1682/probe.txt). And the refit walk's
`pa-context` of the body, one a refit, read every child too.

**The fix.** (1) Past the summary cell the page loop (`rd-pend-summary`)
writes a LIVE LIST: every box of the page's rows whose cell is `fr-deferred`
or a resume point (the only cells either walk acts on), up to
`bl-pend-slots` (64), none listed by two parents; and, once an arena
(`bl-pend-open`), each box's parent and slot among that parent's children.
`rd-tokens-in` sets the list's count to -1 with the tag, and an overlay over a
box's cell hides it, as D1629's summary. The pending walk visits only the
listed children of the box before its resume point, in slot order
(`bl-pend-hits`); `rd-deepest` descends to the listed child with the highest
slot that spans. (2) `tp-refit-in` keeps each box's `pa-context` answer in an
arena the page-local fit holds across its refits (`tp-context-kept`). Under
the BG oracle the walk's children, the deepest box and every kept context are
checked against the full scans; an oracle Go build rendered all 1,526 tracked
test inputs and floats 100-2,000 with no panic (data/d1682/oracle-sweep.txt).

**Numbers** (Go render CLI, instructions, base and D1682 interleaved,
data/d1682/scale-after.txt):

| | 1k/500 | 2k/1k | 4k/2k | 8k/4k | at 8,000 |
| --- | --- | --- | --- | --- | --- |
| D1677 | 1.06 | 1.14 | 1.25 | 1.41 | 247 G, 17.8 s |
| D1682 | 1.00 | 1.00 | 1.03 | 1.06 | 137 G, 10.7 s |

The generated flat book (a page a chapter, a running head and a chapter
string; D1618/D1629's shape) stays linear, 0.97/0.99/1.00 from 250 to 2,000
chapters, the same instructions either way. What is left beyond linear at
8,000 floats (pprof against 2,000 x 4): the shape strips (`rd-strips-memo`,
`ex-rec-take`, 0.55 s) and the intrinsic fold's `pa-context` of the body
(`in-fill-pre`, 0.37 s), 1.3 s of 7.9 in all.

## 13. Fixes: picture variants and natural sizes (ST36), grid row arrays (ST28's rest) (D1671, D1672)

A new kind, `svg-shapes` (`scalegen.py`: n inline `<svg>` of one rectangle,
each its own fill, twenty a paragraph -- the engine row's shape, n distinct
pictures), showed §9's third term plainly: Rust 1.31/1.48/1.64, Go
1.31/1.49/1.66, 155.6 G instructions and 14.8 s at 16,000. Profiled 2,000 ->
16,000 (Rust): `si-prepared` 31% of the large run beyond linear, `si-parent`
32%, `pf-natural` 10%, `si-variants-budget` 2%.

Same harness, 1 thread, one process a render; base main 452bb3fa2, after
the rebased tree (main 1c0a88bd1 with D1671/D1672; D1669/D1670's ST34 is in
it, which is img-reused's change); `docs/research/data/d1671/scale-{base,after}.{jsonl,txt}`:

| case | host | e(ins) before | e(ins) after | instructions at 8N | CPU at 8N |
| --- | --- | --- | --- | --- | --- |
| svg-shapes (2,000 -> 16,000) | rust | 1.31 1.48 1.64 | 0.99 1.00 0.99 | 155.6 G -> 43.5 G | 14.8 -> 3.2 s |
| svg-shapes | go | 1.31 1.49 1.66 | 1.00 1.01 1.02 | 259.4 G -> 71.0 G | 20.1 -> 5.7 s |
| grid (6,000 -> 48,000) | rust | 1.03 1.07 1.12 | 1.02 1.05 1.09 | 48.0 G -> 45.8 G | 3.55 -> 3.34 s |
| grid | go | 1.03 1.10 1.17 | 1.02 1.07 1.14 | 86.9 G -> 82.0 G | 6.26 -> 5.65 s |
| img-reused (8,000 -> 64,000) | rust | 1.03 1.06 1.12 | 0.99 0.99 1.00 | 38.4 G -> 32.1 G | (D1670) |
| img-reused | go | 1.03 1.08 1.16 | 0.98 0.99 1.00 | 63.4 G -> 50.2 G | (D1670) |
| img-distinct (2,000 -> 16,000) | rust | 0.96 0.99 1.02 | 0.96 0.98 0.99 | 11.1 G -> 10.7 G | 0.75 -> 0.71 s |
| img-distinct | go | 0.96 1.00 1.03 | 0.95 0.98 0.99 | 17.4 G -> 16.6 G | 1.26 -> 1.20 s |

Footprint exponents stay at or under ~1.1 except single noisy steps
(img-distinct Rust 45 -> 98 MB, svg-shapes Go 662 -> 1,391 MB, both of which
were 0.8-1.0 in a second run of the same binaries); PDF exponents unchanged.

**Picture variants (D1671).** Three walks, each the arena's length a
question. `si-prepared` (an image's projected tape, by picture, width and
height) walked every prepared entry, both in projection (`si-project`, every
picture drawn) and in emission (each variant not made yet); `si-variants`
walked every image row for a vector row of the picture's source at the size
drawn, and `si-parent` every row again for one with the same commands before
appending one. The page loops now keep two hash arenas across their pages
(`pidx` over the prepared entries, `vidx` over the image rows;
`ep-pages-fields`' loop, `ef-raster-pages`, `ef-svg-pages`,
`ef-svg-project`), and each lookup first indexes what was appended since --
by any path, since nested scopes (masks, filters, groups) append rows through
the walks they keep -- so the index is a cache of the arena, not a second
writer. Each answer is the walk's: a chain holds every entry or row the walk
could match (keys are cells that do not change in the page loop; a row's kind
moves from vector to vector pattern at most, which the variant key does not
read and the content chain re-checks), and each candidate is checked against
the walk's whole question; the walk's FIRST answer is the smallest offset or
id on the chain, its LAST the newest. `si-prepared`'s stop at a malformed
entry is kept (the index stops there too).

**Natural sizes (D1671).** With the variants gone `pf-natural` was 30% of
the large run: a vector picture's natural size is a sparse row after the
dense per-element pairs, appended in the order the host walks its pictures
(a hash map's), and every replaced element's question walked them all.
`rp-natural-end`, called by the four hosts once the table is written, puts
the rows in element order keeping each element's first (the only one a walk
answers) and marks the footer -17654320; `pf-vector-row` halves such a table
and walks any other (a test's, one `rp-natural` reopened).

**Grid rows (D1672).** `bl-grid-run`'s per-page arrays count the rows above
the window too. Made cheaper, not proportional: the five runs are cleared in
one growth (`cells-fill`), a grid with no row table skips the minimum loop
(it sets nothing), the stretch and offset loops are skipped where there is no
definite size to fill (`own` none: `ca-stretch-lines` and `ca-content-offset`
answer 0 for every row; the offsets are one fill), and the copy of the rows is
one append. Making the arrays the window's own would renumber every row a
dozen helpers read (`bl-grid-stop`, the band and split paths, the tokens);
it was not done. Go's last step is still 1.14: of what grows, `bl-grid-run`'s
self time is now 5% of the large Go run (3.9x a unit; the read loops `rsum`,
`bl-grid-span-apply` and `vis` remain), and the larger part is the text pass
(`tp-para-runs` 3.6x a unit, `tc-copy`, `tc-at`), not the grid.

Byte-identity: the four kinds at 4N, `svg` at N and `grid` at N rendered by
main and the change are `cmp`-identical on Rust and Go; the remote inventory
(D1671 row). Guards: `bb engine` "D1671 distinct pictures' variants and
natural sizes scale linearly" (4,000 -> 16,000 distinct inline SVGs, CPU:
4.3x, the walks 8.5x, bound 6x) and "D1671 vector natural sizes are found by
halving" (3,000 -> 12,000 rows, the same 500,000 questions at both: 1.3x, the
walk 4.0x, bound 2.5x -- log n against n a question, each a factor of two from
the bound, which a shared runner's noise did not cross where the first forms,
3,000 SVGs and n questions at n, sat within 1.4x of it); "D1672 grid align-content" (a definite
height's rows centred and spread, which the skipped loops must not touch);
`svgconsumertest` test-picture-indexes-answer-as-the-walks-do (40 random
documents, six pages each through both paths, tapes, rows and data compared
after every page, `si-px-find` against `si-prepared` as the arena grows,
some with a malformed entry) and
test-vector-rows-by-element-answer-as-the-walk-does (60 random tables, rows
in any order and repeated).

## 14. ST28's and ST16's last terms: an item's offset off a row prefix, a page's table records read from its page (D1722)

D1700's table left two fixed paths worse than linear: the grid's projection
(`grid`, six columns, dense: 10.4x at 8x the items, 54x at 32x) and one long
collapsed table's emission (`single`, a row a page: 9.7x at 8x). Probed with a
scratch Go harness over the engine rows' own fixtures (each stage alone, min
of 1-3 runs, this machine). macOS `pprof` put 50% of the table's emission in
`syscall.RawSyscall` under `tagged.StEnabled` -- three setting reads a page --
which cumulative timers on the generated functions showed to be sampling bias
(SIGPROF lands on syscall return): `StEnabled` was 3.7 ms of 4,000 pages. The
timers found the terms instead.

**The table (ST16's rest).** `db-page-draw` (kin/dlbuild.kin) grew 43 -> 129
-> 260 us a page from 1,000 to 8,000 pages. Two of its callees grew per call:
`db-table-borders` (1.5 -> 5.0 us, 16,000 -> 64,000 calls) and
`db-table-background` (2.0 -> 5.7 us); the other ~50 `db-*` functions held
4x for 4x. Both walk a table box's record list -- the edge segments
`tablepaint` writes after a table's borders (nine cells, `tp-page-edges`) and
a row group's clip records (five cells, `tp-clips`) -- for the records of the
page being drawn, and the lists hold every page the box is on: pages x pages.
Fix: the writer seals each list (`db-pages-sealed`): the count as it was when
the pages never fall, `-1 - count` otherwise (placements are listed in page
order, so the walk form has not been needed yet), and a sealed list is read
from its first record on the page (`db-pages-first`, a binary search) to the
first past it (`db-pages-past`) -- the same records in the same order.

**The grid (ST28's rest).** `bl-grid-run` (kin/blocklayout.kin) placed each
item on a page at the sum of the gaps and sizes of every row above its own
(`for j < row`), and `bl-grid-items-reach` (D1527, a grid of definite height)
did the same: the page's items x the grid's rows. Fix: `bl-grid-prefix` sums
the rows once a page, in the walk's order (cell j is what the walk had added
before row j), and an item reads its row's cell; a row past the page's rows
walks on from the last cell as before.

Go projection/emission CPU, min of 1-3 runs; exponents are log2 of each
doubling (1.0 linear):

| case | before | after | at the largest N |
| --- | --- | --- | --- |
| grid 2,000 -> 64,000 items (projection) | 0.97 1.04 1.11 1.24 1.28 | 0.98 1.04 1.03 1.06 1.02 | 3.25 -> 2.22 s |
| one zero-height column, one page, 2,000 -> 16,000 (projection) | 22.9x at 8x | 8.1x at 8x | 0.67 -> 0.16 s |
| collapsed table 500 -> 8,000 rows, a row a page (emission) | 1.11 1.24 1.37 1.62 | 0.92 1.02 1.00 1.01 | 3.12 -> 1.14 s |

The grid's per-page arrays still hold every row above the window (§13), so a
one-column grid (rows = items) is 9.5x at 8x after (11x before); the six-column
grid's last steps are 1.03-1.06.

Byte identity: the engine fixtures (grid 4,000 and 16,000, the table 300 and
2,000 rows, 400 cut tables) `cmp`-identical against main; 60 small documents
and benchbook 24 the same md5 (Go CPU min of 5 interleaved: 0.643 -> 0.652 s,
1.056 -> 1.072 s, within noise); the remote inventory (the D1722 row).

**Left, not fixed: a separated-border table broken over pages draws O(rows) a
page.** The same table without `border-collapse` (`border-spacing` 2px,
1.5 pages a row) emitted 0.13 / 0.55 / 2.4 s at 50 / 100 / 200 rows (4.2x a
doubling), and its PDF grew 4x a doubling: every later page carries an empty
clip group (`q ... re W n Q`, a rectangle of +-1,572,864) for each row placed
before it. The output is quadratic, so the fix changes bytes; ST43.

Guards (`bb engine`, kin/scripts/engine.go; Go, this machine, min of three,
each bound the geometric mean of the fixed code's ratio and its mutant's):
"D1611 D1612 ... collapsed paint inputs of one long table (ST16)" now
emission at 250 -> 16,000 rows (64x): 52.7x, the records read from the first
302.7x, D1612's `tp-page-begin` every page 3,912x, bound 126; "D1656 ...
projection CPU (ST28)" 31.0x, D1656's dense search from the first cell
147.9x, bound 68 (D1722's own mutant is 52.2x there, too near); new "D1722
grid items placed off a prefix of the rows" (one page, one column of 2,000
-> 32,000 zero-height items): 15.3x, both walks back 86.9x, `bl-grid-run`'s
alone 73.2x, bound 36.

## 15. ST43: a separated table's ghost, and the grid's implicit rows (D1737, D1738)

**ST43 was not an emission term.** §14's table without `border-collapse`
(four cells a row, a repeated header, `border-spacing` 2px, 200x40px pages)
paints a header and a row of 1,272 units each plus three spacings: 2,928
units against a 2,560-unit page, so no page holds the header and a row. Each
page took the header and its row, cut at the page's end (a row no page would
hold is not moved). The LAST page's fragment of the table, a complete
continuation too tall for its room, was then taken for a monolith and sliced
(B1, D1296), and a slice's next page lays the child out again WHOLE -- for a
table, from its first row. So after the n pages of rows came n/2 more pages
of the whole table again (pages 77 / 155 / 309 / 619 for 50 / 100 / 200 / 400
rows), each placing every row inside a band clip: the empty `q ... W n Q`
groups were the steps of rows outside the band that drew nothing there (their
lines culled by D1518), and the rows' borders were drawn there too, clipped
away. D1543 had stopped this ghost for block and flex continuations
(`bl-slice-cont`) and kept it for tables and grids; a table's continuation is
no longer sliced either (kin/blocklayout.kin). Probed with a scratch harness
dumping each page's placements (page, box, offset, band): the table box on
the ghost pages at offsets -2,560, -5,120, ... with bands 2,560 tall.

Go, min of three interleaved runs, this machine; exponents are log2 of each
doubling, 50 -> 100 -> 200 -> 400 rows:

| | before | after | at 400 rows |
| --- | --- | --- | --- |
| pages | 77 155 309 619 | 50 100 200 400 | |
| PDF bytes | 1.86 1.91 1.97 | 0.77 0.87 0.93 | 24.7 MB -> 0.40 MB |
| emission | 2.06 2.12 2.30 | 0.68 0.70 1.03 | 11.98 -> 0.053 s |
| projection | 1.54 1.71 1.90 | 0.95 0.97 0.99 | 1.17 -> 0.105 s |

The bytes change only where a table continuation was sliced: the four-host
inventory against main found 0 of 1,834 inputs changed (run 49687504491).
Two engine rows moved: D1296's "an oversized repeated frame still takes a
body row" (a 70px header and 50px footer with 35px rows on 100px pages) was
3 pages, the third the ghost's foot -- the first row's last 5px, the second
row again (already whole on page two) and a footer at 40px; it is 2 pages
now, the frame cut at each page's end on both pages (page one's always was),
so that footer never shows. That is (81) in B25's leftovers: a repeated
frame no page holds with a row should either not repeat or be sliced from
the continuation's own token, not the table's first row.

An emission-side cut was tried first and set aside: dropping a band step
that drew nothing, and a background or border step whose fragment's band
misses its border box, made the bytes linear (pixel-identical: only empty
groups and fully clipped fills go) but left the ghost's projection (the
table laid out whole on every ghost page) and `tp-clips` (each row's
placement on a ghost page walks the page's placements: rows x rows a page)
growing, 5-7x a doubling at 200 -> 400 rows.

Guards (`bb engine`): "D1611 D1612 table work scales linearly: D1737 a
separated table's continuation ... PDF bytes (ST43)", the emitted PDF's
length at 50 and 400 rows (a function of the input, no noise): fixed 5.92x,
the continuation sliced again 53.6x, bound 18 (3x from each); "D1737 a
table's continuation is not sliced again from its first row: each row on one
page" (a 120px header and three 100px one-line rows on 200px pages: three
pages, each the header and its row cut at 200px; main drew five).

**D1738: the grid's implicit rows, and the copies a page.** §14 left a
one-column grid (rows = items) at 10.4x for 8x the items (10.1x after D1733): `bl-grid-run`'s
per-page arrays hold every row of the grid (`nrows` is the furthest row line
the rest reach, `bl-grid-rest`, so the rows below the window too), and its
row loops walked them all on every page. Timers and pprof on the scratch
harness (64,000 items, 388 pages): `bl-grid-run` 0.12 s at 16,000 -> 1.10 s
at 64,000 (9x for 4x). Exact cuts, byte-identical by construction:

- every row past the explicit ones is the IMPLICIT track
  (`bl-grid-track-at`): loops that act only on a row whose minimum is a
  length or whose maximum is a length or flexible (the minimum loop,
  `bl-grid-row-clamp`, `bl-grid-fr-rows`, `bl-grid-fr-apply`'s setting pass,
  `bl-grid-any-flex`, the explicit-track caps) stop at the explicit rows
  when that track is none of these (`bl-grid-sized-rows`; `auto` in a
  plain grid);
- `bl-grid-span-apply` walks the rows the laid items span (a span group
  gives to no other row; since D1733 inside `bl-grid-rows-every`, over its
  entries but a subgrid's own);
- the window's re-layout sets the row sizes aside and back in one copy each
  (`cells-append`), not a cell at a time;
- the items' offsets prefix (`bl-grid-prefix`, D1722) runs as far as the
  page's items start, not to the grid's last row; a row past it walks on
  from the last cell as before.

What is left is O(rows) a page of plain cell work: the five runs cleared
(`cells-fill`), the row sum for `min-height` (`rsum`), `gorig`'s copy, and
the sum of the rows above the window (`shift`, the prefix to the window's
first row). Renumbering the arrays to the window needs every helper that
reads `cands` to take a base row; the rows below the window are counted in
`nrows` for the stop logic (`stop < nrows`), so cutting them needs a
separate total.

Go projection, min of three interleaved runs (main 4ceb780df, after D1733's
grid summary, vs this; same bytes; the six-column row measured before that
rebase):

| case | before | after | at the largest N |
| --- | --- | --- | --- |
| one column, 4,000 -> 64,000 items | 1.03 1.10 1.21 1.28 | 0.97 1.06 1.09 1.07 | 3.27 -> 2.37 s |
| six columns, dense, 2,000 -> 64,000 | 1.00 1.03 1.00 1.09 0.95 | 1.04 0.97 1.04 0.97 1.04 | 2.16 -> 2.16 s |

The engine's grid rows re-measured on this code (Go, the projection alone,
min of three): "D1656 ... projection CPU (ST28)" 33.6x at 32x the items
(bound 68; D1722's 31.0x), "D1722 grid items placed off a prefix of the
rows" 16.3x at 16x (bound 36; D1722's 15.3x) -- those fixtures are the
six-column grid and the one-page column, whose terms D1722 fixed; the
geometric means with their recorded mutants (147.9x, 86.9x) are 70 and 38,
so the bounds stand. D1738's own gain is 1.2x at 8x the items (one column:
10.1x -> 8.7x for 8x), inside any bound 2x from both sides, so no timing row
holds it: its mutants are held by byte identity (`bb gridtrack`, `bb
engine`'s grid rows).
## 16. ST40 (b) and (c): a footnote area's computed text, a CSS mask's SVG cascade (D1739, D1740)

Two passes copied a table of the whole document once a call, sized by the
document's nodes, not by what the call reads (ST40; D1691 named both by their
`arena-ceiling` refusals).

**(b) A footnote area laid out as its own flow.** Every inline or compact
note (`footnote-display: inline | compact`, `fl-run`'s `shared`) is laid out
by `fp-layout` (kin/footpara.kin), several times a page (`fp-costs` asks one
call per prefix of the page's notes, and the trial layouts ask again). Each
call made a DENSE copy of the document's computed-text table (`ut-legacy`:
125 slots x 4 cells = 500 cells a node), so that it could add the area node
and rewrite a few slots (each note's `float`, a finished note's content
`display: none`). D1616 had made the table one block a style; the copy undid
that per call. Refused at 4,294,968 nodes (2,147,483,591 / 500), and 2 KB a
node of allocation per call.

Fix: `ut-local` (kin/usedtext.kin) copies the table AS INDEXED -- its index
(two cells a node: the node's block, its parent as indexed), its blocks as
they are (one a style class, not a node) and its sparse rows with their
trailer -- and gives each node the call writes (the area, every node of a
finished note's content, each note on the page) a block of its own, a copy
of the one it read, so a write reaches no node sharing the block. A node
past the filled ones and below the area reads the empty row (start 0, length
0, writer -1, no keyword), as the dense copy's padding did; a writer held as
a distance walks up the same index parents. `fp-root-row` writes the area's
rows into its block instead of pushing them. A dense table handed in (a
hand-built one) becomes a block a node.

**(c) A CSS `mask`/`clip-path`/`filter` naming SVG.** `sg-css-mask`,
`sc-css-clip`, `hl-build` and `fv-*`'s `url()` compile build the SVG cascade
(`ss-build`, kin/svgstyle.kin) over the HTML document -- `sg-css-mask` and
`sc-css-clip` once a masked or clipped box -- and the table held 69 six-cell
candidates for EVERY node (414 cells, 1.6 KB), though only an SVG-namespace
element can hold one. Refused at 5,187,159 nodes.

Fix: `ss-build` writes the SPARSE form, `[magic n] [row] x n [zero row]
[SVG element rows]`: a node's cell names its row (an SVG element its own, in
node order; every other node one ZERO ROW, which holds no candidate, as the
dense table's zeros did). Every reader goes through `ss-at` (svgstyle,
svgpaint, svgtext, svgimage, svginline; `ss-set-at`/`ss-clear` where Rust
would borrow the table twice), which answers either form, so the dense
tables kept -- a packed SVG asset's (`ss-build-dense`: `sa-unpack` checks
its length, and an SVG document's nodes are all SVG anyway), a resolve
plan's `use` variants (`ss-shadow-dense`: its size bound counts their
cells) and every hand-built test table -- read as before. `gr-find` reuses
one buffer for every node's id instead of a new one a node.

**Byte identity.** The remote inventory (run 49711263643 on the final tree, and 49704508197 before the last rebase: 1,834 inputs, 0
changed, the four hosts agree; `data/d1739/inventory-summary.json`); before it, Go and Rust
drivers of main and the change over the 280 tracked inputs naming a
footnote, a mask, a clip path, a filter or inline SVG, all identical (an
earlier draft that started the finished-note walk at the wrong node changed
`footnote-report.html`'s notes -- the "Return to" links vanished -- and `bb
footnote` stayed green; the spot check and the inventory are what catch that
class). Laws: `ut-local` against `ut-legacy` cell by cell on a shared-block
table (substitutetest), and the sparse cascade against `ss-build-dense` on
every node and slot of a mixed HTML/SVG document (svgtexttest).

**What a call still costs, and the ceilings.** Each pass still reads the
whole document a call -- `ut-local` copies the index (two cells a node),
`ss-build` writes a cell a node and walks the nodes twice -- so the scaling
rows count what they write BEYOND that (below). An instrumented Go driver
(`data/d1739/buildprobe.sh`, D1691's: each arena's largest length and the
functions that grew it) over one inline note, or one masked / filtered /
clipped box, before 50,000 and 200,000 empty `<i>` elements (about 204,000
nodes; `data/d1739/arenas.txt`):

| input | widest arena before | after |
| --- | --- | --- |
| one inline note | `ut-legacy`'s copy, ~485 cells a node (98.9M cells) | `ul-fill`'s evaluated text in the area's length pass, 193 a node (39.3M) |
| one masked / filtered / clipped box | `ss-build`, 414 a node (84.5M) | the layout model (`bm-push-bounded`), 68 a node (13.8M) |

So a document with an inline or compact note is refused at ~11.1M nodes on
this input (was 4.29M) -- now by the footnote area's own length pass, which
evaluates every node of the document unshared (`uf-used-fill` with an empty
style-share table; ST40 (d)) -- and one with a CSS mask, clip path or filter
naming SVG by the `nodes` clamp itself, 31,122,950 (the layout model's 69
cells a box), where it was 5.19M.

**The rest, sized (ST40 (d), (e)).** Go allocation of the stage, 100 -> 800
pages, a note or a masked box a page (the engine row's first form, data in
`data/d1739/rows.txt`): inline notes, projection, main 6.45 -> 391 GB
(60.6x), after 2.43 -> 149 GB (61.2x): 2.65x less, still quadratic; a
200-page profile puts 75% in `uf-used-fill`'s `ul-fill` over every node of the
document, 9% in `ut-local` (the index), 6% in `fp-copy` (the nodes, text and
generated-content arenas). Masked boxes, emission, main 0.27 -> 16.4 GB
(59.8x), after 0.058 -> 2.62 GB (45.2x): 78% of a 200-page document's is
`pa-group-marks` (kin/paint.kin), which copies every paint step once a
grouped box (opacity, blend, filter, clip, mask): groups x steps, for any
document of many grouped boxes, not only SVG masks; the rest is `gr-find`'s
and `sg-loops`' walks (a cell a node a call) and `ss-build`'s index. CPU
(Rust driver, user+sys, five interleaved rounds, min): 60 small documents
0.992x, book 24 1.009x (median 1.02, noise: no path of a book changed),
`footnote-report.html` 0.960x, 200 pages of inline notes 0.806x, 200 masked
pages 0.390x, 2,000 inline SVGs 1.013x, one masked box before 50,000 nodes
0.983x (`data/d1739/perf.txt`).

Guards (`bb engine`, "D1739 D1740 footnote areas and SVG masks copy no whole
table"; counted, so no noise): n pages of a document of about 14n nodes, a
call a page, n = 50 -> 400. D1739: an indexed table of two styles and each
page's area table (`ut-local`): the cells beyond the document's own, fixed
8.00x, every node owning a block (the dense copy) 63.8x, bound 22. D1740:
the document's SVG cascade once a masked box (`ss-build` over the expanded
document): its cells beyond a cell a node, fixed 8.00x, the dense table
(D1740's mutant) 63.2x, a row for every element 63.3x, bound 22. Laws hold
the rest: an owned block not copied, the empty row's writer, the zero row
(the sparse cascade's equivalence law), each RED.

## 17. ST40 (e) and (d): a grouped box's paint steps, a footnote area's lengths (D1748, D1749)

Two more passes read the whole document once a box or a call (section 16
sized them; data in `data/d1748/`).

**(e) A grouped box.** Every box that opacity, a blend, a filter, a clip
path or a mask groups was bracketed by `pa-group-marks` (kin/paint.kin): a
copy of every paint step of the document into a new arena, then back, for
each such box, and each step's box walked up to the root to ask whether it
is in the group -- groups x steps x depth, for any document of many grouped
boxes (78% of a 200-page masked document's emission allocation, D1740).

Fix: `ep-tagged-paint-inputs` (kin/emitloop.kin) marks the groups in its
box loop and brackets them all at once (`pa-group-all`): each box's first
and last step, folded into its parent from the last box up (a parent's
index is below its children's), then a list a step of the groups opening
before it (in index order, outermost first) and of those closing after it
(in reverse), one pass over the steps. The same tape as the groups in turn:
a mark an earlier group left is inside a later group only when the earlier
box is a descendant, and then so are its steps, so no mark moves a range;
the groups opening before one step all hold its box, a chain of ancestors,
and each later one opened before the first descendant already there. A law
(dlbuildtest `test-every-group-at-once-is-every-group-in-turn`: 60 random
trees in tree order, steps in an order not the tree's, groups nested,
sharing ends and holding no step) holds it to `pa-group-marks` called for
each group in turn, cell by cell. And a CSS mask or clip path's SVG cascade
(`sg-css-mask`, `sc-css-clip`) is the caller's: `hm-build` and `hc-build`
hold one a document, built by the first box that asks, the reference row a
box pushes dropped before it answers (it was `ss-build` once a box).

Measured (Go allocation and CPU of a stage, `data/d1748/scaling.txt`), 100
-> 800 pages, a box a page: opacity, emission 46.1x -> 5.1x (CPU 27.6x ->
6.8x); masks, projection 39.6x -> 8.8x, emission 45.2x -> 32.1x; a masked
and a clipped box a page with the resources after the content, projection
52.7x -> 8.9x.

LEFT, sized: (1) the PDF is quadratic in masked or clipped boxes -- every
page's and every form's `/ExtGState` lists every mask state of the document
(`pd-resources-reg`, `pd-page-mask-state`; "the same dictionary goes on
every page"), 1.16 MB at 100 masked pages -> 67.8 MB at 800, and one tall
page of 50 -> 400 masked and clipped boxes 0.70 -> 41.9 MB; a byte change,
so not here. (2) `gr-find` walks the nodes to the first element of the id,
so a resource defined after the content costs every masked or clipped box
the document: a CSS mask and clip asked n times on a document of ~14n
nodes, 50 -> 400, 19.2x the CPU with the resources last, 8.3x with them
first. An id index once a document needs one threaded through `sg-effects`'
callers to `sm-key` and `sc-resource`'s lookups. `sg-loops` runs only for
a filter with an feImage.

**(d) A footnote area's lengths.** `fp-layout` (kin/footpara.kin) filled
every node's used lengths again each call (`uf-used-fill`, no style
sharing, 193 cells a node, several calls a page) to add one node, the area.
A node's lengths are a function of its own rows, its writers' and
ancestors' and of the fill's font metrics (`um`); a call changes no
length-bearing row of a document node (a note's `float`, a finished note's
`display`, a text's span), but the area's rows do reach `um` -- whether the
table spells `lh` (then every element is asked and every node's `lh` record
written), the writers its `ch`/`ex` measure in, whether the area itself is
asked. An earlier draft that ignored this differed cell for cell on every
inline-note document (the `lh` records: the area's bytes spell `lh`).

Fix: the run (`fl-run`) holds the document's fill and `fp-area-lengths`
keys it by those three (`uf-metrics-base`: the metrics `uf-metrics` builds
over n + 1 nodes, the area's own entry left to `uf-metrics-last`); a call
asks the area's metrics, extends the fill to the area (`ul-fill-lhs`, the
`lh` memo kept with the base) and puts it back (`fp-base-restore`: the
blocks and plans footer the call wrote dropped, the base's footer appended
again); a new key fills again. The run also holds the node arena (copied
once; a call appends the area, links its notes and empties finished texts'
spans, then undoes them), the text arena is read in place, and a finished
note's content is handled within the call's notes only (`fp-finished`: the
area's DOM subtree is all `bt-build` reaches; every finished element of the
document had been given a block, a `display: none` and a span each call).
Checked cell for cell against the whole fill on every call of eight note
documents (576 calls: compact, `ex`/`ch`, `lh` and per-page `@footnote`
rules, split, nested notes, `footnote-report.html`), and by an engine law
on six calls of a synthetic table.

Measured: 200 pages of inline notes, projection CPU 18.9 s -> 0.66 s
(0.035x), allocation 14.3 -> 1.74 GB; per doubling 50 -> 800 after:
allocation 2.95, 3.24, 3.63, 3.79, CPU 2.17, 2.64, 2.98, 3.24 (main 3.9 at
100 -> 200). STILL QUADRATIC: what a call still reads of the whole
document, by allocation at 200 pages -- the text pass's face memo and line
metrics (`tf-line-metrics`, `tf-memo-init`, a node each: D1743/D1744's
module, left to them), `lo-display` (seven cells a node), `ut-local` (the
index and the sparse rows), the generated-content copy and the cursor and
state arrays (`fp-copy`, `fp-states`, `fp-anchors`, a cell a node each), and
the owner loop over the document's boxes for each owner command of the
area's tape. The ceiling stands at ~11.1M nodes on one inline note: the
run's fill is the same unshared length pass, once.

Guards (`bb engine "read their own"`): D1748, the projection's allocation
of n pages each a masked and a clipped box (resources last), 50 -> 400:
fixed 8.2x, a copy of every step once a group back 37.7x, bound 17; D1748,
a CSS mask and clip asked once a box of a document of ~100 nodes a box
(resources first), CPU min of three: fixed 8.3x, the cascade built again a
box 33.2x (mask) and 32.6x (clip), bound 16; D1749, the area's lengths n calls on a document of
~14n nodes, CPU min of three (a refill in place allocates nothing new):
fixed 7.7-7.8x, the document refilled each call 64.0x, bound 22; and the
law, each call's lengths the whole fill's. Byte identity: remote inventory run 49752077753, 1,834 inputs, 0 changed, four hosts agree (data/d1748/inventory-summary.json); gates on the change (unit, limits, identity, driver, check, harnesses, wpt, reftest, fuzz-replay, repeat, paint, bg-stream, bglazy, cascade, computed, shape) green in the same run.

## 18. ST40 (e)'s rest: a stream's resources, a resource's id (D1756, D1757)

Section 17 left two terms of a masked or clipped box (data in `data/d1756/`).

**D1756: the file.** Every page's and every group form's `/Resources`
named every alpha and every mask state of the document and every face
(`pd-resources-reg`: "the same dictionary goes on every page"), and a form
took its page's dictionary, so it also named the page's pictures, forms and
patterns. A mask state is one a masked (or SVG-clipped: the clip is drawn
through a luminosity mask of its shape) box, so the file was boxes x
(pages + forms): 100 -> 800 masked pages 1.16 -> 67.8 MB (58.5x), one tall
page of 50 -> 400 masked and clipped boxes 0.71 -> 41.9 MB.

Fix (kin/pdfdl.kin): ISO 32000-1 7.8.3's dictionary, the named resources the
stream uses. `pd-stream-uses` reads a content stream's tokens (7.2: comments,
literal strings with nesting and escapes, hex strings, dictionaries, arrays,
names, numbers, operators; nome writes no inline image) and keeps the last
name operand of `gs` (`/A<alpha>`, `/H<state>`, `/B<blend>`), `Tf` (`/F<face>`),
`Do` (`/Im<picture>`, `/Fm<form>`), `scn`/`SCN` (`/P<pattern>`) and `cs`/`CS`
(`/ICC<slot>`) as (kind, number) pairs, sorted and deduplicated (a merge, n
log n); a marked-content tag such as `/H1 <</MCID 0>> BDC` is no operand of
those and is not read. The names are the writer's own, so each keeps its
meaning; `pd-resources-listed` writes a dictionary of the pairs, each kind in
number order. A PAGE's stream is deflated and may be written before its
dictionary (D1230, D1630), so its pairs are read off its finished operators
in the page loop (`pd-pics-uses`, kin/emitloop.kin) and kept in D1651's
picture recording as rows (page, -2 - kind, number) on no chain (the rehash
keeps their number); `pd-resources-reg` reads the page's rows by halving
(`pd-pics-first`). A GROUP FORM's and a WIDGET APPEARANCE STREAM's are read
off their own bytes where they are written (`pd-resources-of`); an SVG or
MathML picture's form names the faces its stream sets (it named every face
when it had text). An imposed job's page form is its page's stream, so its
page's rows; a sheet and the callers with no recording (the tests, a vector
form's own tape) write what they did.

Evidence (`data/d1756/pdfres.py`, D1651's `pdfdraws.py` over every kind: each
file walked from the trailer with every `/Resources` taken out and each
named operand resolved, through its stream's own dictionary, to the
canonical walk of what it names, so two files are equal when every content
stream uses the same objects and states in the same order; a name the
dictionary lacks is MISSING, an entry the stream never uses is UNUSED;
`equiv.py` adds page counts, `qpdf --check`, `pdftotext -layout` and pdftoppm
rasters at 72 dpi of EVERY changed PDF): all 1,527 tracked test inputs, main
against the change, Go: 1,272 byte-identical, 255 equivalent with 0 unused
entries, 0 missing, every raster and text identical (`equiv-all.txt`); all
255 smaller, 43.4 -> 42.2 MB over them (largest:
test/acceptance/maskinput/values.html 418 -> 201 KB). A first run found ten
inputs whose SVG/MathML picture forms still named every face; that form was
then made to name its own (the second run above). And `bb engine`'s "svg b19
... fetched for the attribute alone" found a picture form painting in a
profile space (`/ICC0 cs`) that only its page's dictionary had named: the
form now names the profile spaces its stream uses. Remote inventory run
49793666587 (final tree, base main 95b3d847f): 1,834 inputs, 255 changed (248
test inputs and books 3-192), the four hosts agree, VERDICT PASS, and all 255
equivalent from the runners' Linux PDFs (`equiv-pdfs.py`,
`inventory-equiv.txt`). No pinned digest or corpus file held the changed
bytes (fuzz-replay, the imposition oracle, `docs --check` unmoved).

Measured (`scaling.txt`; D1748's prof harness, main against the change, min
of three): 100 -> 800 masked pages, PDF 58.5x -> 7.41x (67.8 -> 1.04 MB at
800), emission allocation 32.1x -> 6.07x, emission CPU 23.8x -> 7.3x; a
masked and a clipped box a page, resources last, PDF 62.1x -> 7.65x (193.9 ->
1.69 MB), allocation 51.8x -> 6.61x, CPU 38.0x -> 8.6x (1.67 -> 0.21 s); one
tall page, 50 -> 400 boxes, PDF 58.7x -> 7.11x (41.9 -> 0.71 MB). Projection
unchanged.

**D1757: the lookup.** `gr-find` (kin/svggradient.kin) walked the nodes to
the first element whose id is the reference's, so a mask or clip resource
defined after the content cost each masked or clipped box the document.
Fix: `gr-index` reads every node's id once into chains a bucket keyed by the
id's bytes, each chain in node order (built last element first), and
`gr-find-in` cuts the reference as `gr-find` does and answers the first
match of its chain -- `gr-find`'s answer, the first element in node order
with that id; an empty name (`url(#)`) and an empty index are `gr-find`'s own.
`hm-build`/`hc-build` hold one a document beside the cascade (built by the
first box that asks, in `sg-css-mask`/`sc-css-clip`), passed through
`sg-effects` to `sm-key` and through `sc-wrap-text`/`sc-resource`/`sc-node`
to the clip and `<use>` lookups. Inline SVG painting (its own small trees)
passes no index and walks as before. Byte-identical by construction (the
same element), and the remote inventory's 255 changes are D1756's, all
equivalent.

Measured: n masked and n clipped boxes asking `sg-css-mask` and
`sc-css-clip` on ~100n nodes, resources last, 100 -> 800, CPU min of three:
8.74x (50.1x walking).

Guards (`bb engine "D1756"`): the file of n pages each a masked and a
clipped box, 50 -> 400: fixed 7.28x, every page naming every state again
47.3x, bound 18; the law, read back from the 50-page file: every `/Hn` and
`/Fmn` entry of the file against every `/Hn gs` and `/Fmn Do` of the
inflated streams, 100 and 100 (red with a form taking its page's dictionary:
300 named for 100 used); the lookups above, bound 21; the law, the index
answers the walk's for duplicate, nested, missing, empty and fallback
references (red with the chains in reverse order). D1651's "every name a page
draws is defined" turns red when the recording's rehash loses a use row's
number.

LEFT: the mask-state list `ep-pages-file` builds (`alphas`) is searched
linearly a mask push (states x states, about 640,000 comparisons at 800
states -- small, not measured above noise); a CSS filter's `url(#f)`
(`fv-target`, kin/filtervalue.kin) and an SVG asset's own paint-server lookups
still walk (`gr-find`).

## 19. ST40 (d) — Shared footnote areas read their own content (D1779, D1780)

The D1748–D1749 inline-note fixture still had a document-wide term after
used lengths moved out of the ordinary candidate path. A Go profile at
400 pages attributed 79% of sampled CPU to `fp-layout`. The face and line
metrics, display and layout-facts initialization, style and generated-content
copies, cursor filtering and tracing, and owner translation each read or
wrote document-sized arenas inside the call. The projected document and each
footnote candidate use the same source node IDs.

| Previous work inside a candidate | Work after D1779 |
| --- | --- |
| Computed text index, blocks, sparse rows and bytes copied | The run owns the index and bytes. A candidate appends its own blocks and CSS, restores the altered index entries and drops its suffix. The original sparse rows and presence table keep their offsets. Document-wide sparse paint predicates are evaluated during preparation. |
| Generated content copied and every footnote call removed | The run prepares one generated-content arena with its footnote calls removed. Generated markers and images retain their source IDs. |
| Display and box-presence rows initialized for all nodes | Display visits the selected notes and their content, including shadow content and SVG foreign objects, then restores the rows it wrote. Layout facts mark and clear the current tree's source nodes. |
| Text faces, font sizes and line metrics initialized over the document | The run retains those arenas with the used-length fill. A candidate invalidates the area's own row and memo entries for its reused style offsets and source ID. |
| Source cursor copied into text statistics and back, paragraph counts filled over the document, and all candidate cursors, states and anchors copied or cleared | The text pass reads the accepted cursor directly. Counts and marks are cleared on the source nodes used by the paragraph or candidate. An accepted layout copies back its touched entries. A rejected trial restores those entries from the accepted cursor and state. |
| Every tape owner searched the document's boxes in rank order | Preparation records the first box of each node in rank order. Rewriting a tape owner reads the recorded box. |
| A candidate detached and reattached the document's deferred length plans | The candidate's plans follow the base arena. A footer gives readers both segments, and truncation restores the document's plans. |

Java and C# expose the backing byte array to this internal path so reading
the candidate CSS does not copy the document on those hosts. The spelling
scan takes the exact written range. A terminating byte prevents the
mixed-writer delimiter check from reading stale suffix bytes.

D1749's used-length key still accounts for the area's reach into document
font metrics. A changed key can refill the unshared document used lengths.
The steady-state fixture uses one key. The unshared base also determines
the arena ceiling on the large single-note fixture.

### CPU, allocation and node ceiling

Five interleaved Go runs alternated the baseline and change. CPU is user plus
system time. The inline-note HTML is the D1748 fixture. The other workloads
use the 24-chapter book generator and the first 40 invoices and letters from
`bench/path10x/smalldoc.py`, rendered with the benchmark page box and the
test font resolver. The minima are below. [Raw runs](data/d1779/perf.txt)

| Workload | Project CPU (s) | Project allocation | Whole-render CPU (s) | Allocation across stages |
| --- | ---: | ---: | ---: | ---: |
| 200 inline-note pages | 0.846 → 0.347 | 1.709 GB → 325 MB | 0.903 → 0.416 | 1.748 GB → 364 MB |
| 800 inline-note pages | 7.294 → 1.404 | 23.524 GB → 1.329 GB | 7.459 → 1.571 | 23.642 GB → 1.447 GB |
| Footnote report | 0.082 → 0.068 | 96.4 MB → 50.1 MB | 0.109 → 0.094 | 111.1 MB → 64.8 MB |
| Book, 24 chapters | 0.811 → 0.811 | 414.8 MB → 414.8 MB | 1.274 → 1.246 | 736.9 MB → 736.9 MB |
| 40 small documents | 0.185 → 0.191 | 101.5 MB → 101.5 MB | 1.138 → 1.153 | 641.0 MB → 641.0 MB |

The whole-render CPU medians for the book were 1.280 and 1.309 seconds, and
for the 40 small documents 1.191 and 1.194 seconds. Allocation for both
workloads stayed within 0.2% in the raw runs.

For 50 → 100 → 200 → 400 → 800 inline-note pages, the measured projection CPU
ratios per doubling were **2.47, 2.81, 2.90, 2.98 → 2.01, 1.99, 1.99, 2.03**.
The corresponding base-2 exponents were **1.30, 1.49, 1.53, 1.57 → 1.01, 1.00,
0.99, 1.02**. Allocation ratios fell from 2.96, 3.24, 3.63, 3.79 to 2.03, 2.02,
2.01, 2.03.

The D1739 instrumented single-note render still reaches 9,841,007 and
39,302,431 cells at 50,000 and 200,000 empty elements. Its widest arena is
the unshared used-length fill at about 193 cells per node, giving a projected
ceiling of **about 11.1 million nodes** at the arena limit.
[Arena measurements](data/d1779/arenas.txt)

### End-to-end work guard

The engine gate expands, resolves, projects and emits the four-page and
16-page inline-note documents. The latter has 460,000 unrelated hidden
elements and the former has 100. They also declare a sparse `transform: none`
on those elements. The test-only Go instrumentation counts arena reads and
writes, bulk spans, and loop iterations inside `fp-layout`. The first call
includes the run's length preparation and is excluded. The row measured
1,701,170 and 7,631,071 operations, **4.49×** against a **9×** bound. The two
projections made eight and 32 calls. [Counted run](data/d1779/guard-fixed.txt)

Loop counting matters because Kin emits direct Go slice views. The original
port-call counter missed `ut-sparse-any` scanning every sparse row for
later slots such as `order` and `text-emphasis-style`. The run now builds
presence counts for all supported sparse slots in one pass. The candidate
footer refers to those counts and the original sorted rows. This lets
the area read its own sparse properties without walking unrelated rows.

The restored `uf-used-fill` exceeded 18× and stopped at 149,274,882 counted
operations. A single scan of all cursor states reached 12.87×. Restoring the
fallback scan for the later sparse properties exceeded 18× and stopped at
30,824,802 operations. Each mutant emitted and compiled before the work row
failed. [Mutation output](data/d1779/guard-mutations.txt)

### Byte identity

The final-tree inventory rendered all 1,834 inputs locally on Go, Rust,
Java and C#. The hosts agreed on every PDF and every PDF matched the
baseline at `345ec3e7f`. The run rendered 141 baseline inputs locally on
all four hosts and verified their hashes against the archived results. It
reused the remaining baseline hashes from the after arm of D1764 run
`49873363304`. The archived implementation digest, fixture hashes and
resolver root matched the baseline. The local run rendered 7,900 PDFs and
reported zero changed inputs. [Local verdict](data/d1779/inventory-summary.json)
[Baseline run](https://github.com/3sln/nome/actions/runs/49873363304)

### Gate verification

All 57 gates passed locally on the implementation rebased onto D1770
(`259801891`). D1770 changed one fuzz-replay oracle and documentation.
The engine sources and inventory inputs match the measured tree. The
original `bb ci reach --base main` report and the report against the pinned
rebase parent were byte-identical. `bb fuzz-replay` passed all 94 fixtures
and 376 host runs, including `crashers/Render-row-finished-item.bin`.
The gate ledger records the larger-cap retries and binding receipts.
[Gate results](data/d1779/gates.txt)
## 20. ST40 (e)'s last walks: a filter's id, an asset's own ids, a mask state (D1766, D1767)

Section 18 left three terms (data in `data/d1766/`).

**D1766: the lookups.** A CSS filter's `url(#f)` (`fv-target`,
kin/filtervalue.kin) and every lookup an SVG painter makes by id -- a paint
server (`gr-resolve`, `pn-key`, `sg-server`), its `href` chain (`gr-chain`),
a marker, a mask or clip path inside an asset (`sm-key`, `sc-resource` were
handed no index there), a filter (`sg-filter`, `sg-filter-urls`), a
feImage's element (`sg-fe-target`, `sg-fe-image`) and a textPath's path
(`st-by-id`) -- walked the nodes to the first element of the id, so a
resource defined after the content cost each reference the whole document
or asset. Fix: D1757's index (`gr-index`/`gr-find-in`, the first element in
node order with the id) is now everywhere a lookup is made. `sg-root` builds
one for the asset it unpacks (once a paint, beside the unpack: both linear in
the asset) and a `<use>` of another source builds one for the source it
unpacks; an `ids` parameter is threaded through the SVG walk (`sg-walk`,
`sg-children`, `sg-body`, `sg-use`, `sg-image`, `sg-pattern`, `sg-markers`,
`sg-text-patterns`, `sg-filter*`, `sg-fe-*`, `sg-loop*`, `sg-loops`,
`sg-server*`, `sg-html-fe-image`), the text painter (`st-layout`,
`st-layout-mode`, `st-render`, `st-paint-glyph`, `st-path-table`), the paint
servers (`gr-resolve`, `gr-chain`, `pn-resolve`, `pn-key`) and the HTML
filter pass (`hl-build` builds the document's, `hl-box`, `hl-graph`);
`fv-build` holds the document's beside its SVG cascade (`sids`, built by the
first box with a `url()`), as `hm-build`/`hc-build` do. A textPath's `#id` is
an exact name, not a cut reference, so it reads the chain of that id
(`gr-exact-in`: the first ELEMENT whose id is the bytes, `st-by-id`'s
answer). An empty index still walks (the tests' callers). Byte-identical by
construction.

Measured (`scaling.txt`, D1748's prof harness, main 929840041 against the
change, min of three): `filt` (n pages, a box with sixteen `url(#f)` and a
hidden block of a hundred elements a page, the filter last) 100 -> 800,
projection 34.6x (exponent 1.70) -> 7.66x (0.98), 4.35 -> 0.61 s at 800;
`filt1` (one `url(#f)`, ten elements a page, the plain filtered page) 800 ->
6400, projection 15.7x (1.32) -> 9.23x (1.07), 3.84 -> 1.95 s at 6,400;
`svg` (one inline SVG of n shapes each filled and stroked with a gradient,
masked and clipped, the resources last) 100 -> 800, projection 6.73x ->
4.14x, 0.35 -> 0.20 s. An SVG asset is bounded by its packing ceiling
(4,194,304 cells, about 7,000 nodes in this shape), so the asset's own walk
was at most ~7,000 x references; the document's was not bounded.

**D1767: the mask states.** The emission loop (since D1768 its page scan,
`ep-scan-page`) noted a mask push's state in `alphas` by searching every
state noted so far (states x states). Now
`ep-note-mask` (kin/emitloop.kin) marks a key in `mseen`, a table indexed by
-1 - key (the mask's group row times two plus its mode, dense rows of the
image table), as `ep-note-alpha` marks an alpha: the same first-seen order,
so the same `/Hn` names and state objects; a key outside the table's range
(none is written) is searched for as before. 800 states were about 320,000
comparisons, under the noise of a document's emission (`masks` 100 -> 800
emission 7.82x before, 7.76x after); the row measures the noting itself.

**The documents again.** `masks` (data/d1748) 800 -> 6400: projection 9.21x
(exponent 1.07), emission 10.2x (1.12) with allocation 8.74x and 8.06x;
`filt1` 800 -> 6400 after: projection 9.23x (1.07), emission 8.24x (1.01),
allocation 8.84x and 8.02x. No work term above linear is left in either:
the CPU exponents over 1 come with linear allocation and no function whose
share grows (Go's CPU profile on macOS over-samples system calls -- each
setting or limit read asks the thread's id, 161 ns a call, about 300,000
calls at 6,400 masked pages, 50 ms, which the profile showed as 0.9 s -- so
the shares were read off allocation and call counts). What remains is a
constant: a filtered box costs emission about 1.9 MB of allocation and
0.85 ms (`filt1` 800 pages, 1.54 GB): the graph's run (`fq-run`, 0.82 MB a
box: its primitives' buffers, copies and alpha planes) and its result as an
RGBA image (`fc-rgba-image`, 0.85 MB: 0.34 MB of pixels and 0.51 MB
compressing them, nearly all a fresh deflate state, `dz-reset`); sixteen
chained graphs a box are 36 MB a box (`filt` 800, 28.6 GB, 15 s).
Linear, so not ST40's; the deflate state is D1762/D1763's (`nome.deflate`).

Guards (`bb engine "D1766"`, `bb engine "D1767"`): the CSS filter's lookup,
`filt` 100 -> 800 projection, fixed 8.1-8.9x, `fv-build-box` without the
index (M1) 32.8-36x, bound 18; the asset's, `svg` 100 -> 800 `sg-paint`
(min of seven), fixed 5.7-9.4x (9.4 under a load of ~130), `sg-root`
without the asset's index (M2) 21.5-27.9x, bound 15; the law, `gr-exact-in` answers the walk's for
duplicate, nested, prefixed and missing ids; the noting, 2,000 -> 16,000
states (forty passes over the same arenas -- a pass allocating its own
measured the collector, 14-22x), fixed 7.5-7.7x, the search (M3) 62x, bound
19; the law, each key once in first-seen order with a page's alphas between,
RED when a key is never marked seen (M5: 6,255 noted, 3,255 distinct). M4,
`st-by-id` asking the index with the `#`, turns 23 of D1711's `svg b28`
textPath rows red (the glyphs on a path are not drawn).

## 21. ST40 (e) and R4. Deflate scratch and filter surfaces (D1793, D1794)

**D1793.** Section 20's 800 filtered pages allocated 1,538 MB in Go
emission. Sharing the compressor alone brought that to 1,105 MB. With
the filter changes below it takes about 491 MB.

The PDF emission owns seven arenas. Input pictures, shadows, nested
filter scopes, the serial page and font loops and the file writer
(including forms) can all use them in turn. A plane goes into the image
data before the next plane takes the output buffer. PNG decoding already
shares its inflater's scratch with the compressor. When both PNG streams
must be live, the mask keeps a separate output. Parallel font jobs borrow
the same worker scratch as page jobs through the existing four executor
ports. Each job still owns its result record. The held-page oracle has
independent storage for its comparison.

Every zlib call truncates the outputs, starts a new bit accumulator,
clears the hash heads and match result, and computes Adler-32 from the
current input. Each block starts with an empty token list. A previous
link is readable only through a head, and insertion writes that link
before the head. The ring slot cannot be overwritten until the old
position is out of range for the next search. Thus a full-sized ring
needs no fill. The 64-stream kin law compares all output bytes against
fresh arenas, mixing seeded random streams, repeated windows, multi-block
inputs and lengths 0–2. Retaining one previous output byte on short
streams failed nine comparisons in the Go suite.

**Port compatibility.** The four font-job callbacks now accept the
worker's output, temporary bytes, bit state, heads, links, best match and
tokens after the result record. The Go port ships under `internal`, Java's
is package-private and C#'s is internal. Rust exposes a doc-hidden
`port::FontJobFn`. Code using that type directly must accept the seven
additional mutable arenas. The documented engine and executor APIs
are unchanged. The declaration change is recorded in `api/surface.json`
for a minor release.

**The next constant.** Go allocation profiles after scratch reuse
(`pprof -alloc_space`, 32 KiB sample rate, cumulative MiB) showed
677 MiB in `fq-run` and 296 MiB in `fc-rgba-image` across the filtered
pages. On the masks `si-page-effects-budget` used 14 MiB, on the book
`ep-page-window` used 61 MiB, and on the small documents
`pd-font-prepare` used 110 MiB including 70 MiB in subsetting.

`fq-input` now reads SourceGraphic after the surface's two-cell header
and constructs SourceAlpha in the destination only when requested.
`fq-primitive` uses the same input count as the raster route. The last
primitive has no consumer in the graph, so its masked result can be
converted to sRGB directly, saving a trip through the results arena and
a copy out again. Earlier results keep their original indices and colour
spaces. The image builder reserves three colour cells and one alpha
cell per pixel. The two profile entries fell to 304 and 80 MiB.

**D1794.** The engine row measures incremental Go allocation in Emit
from 32 to 128 filtered pages (three runs, minimum). It checks the page
counts and 128 soft masks. The 2 px boxes keep the pixel work small.
Two planes times two 32,768-cell int32 tables cost 512 KiB per page if
allocated afresh. The measured slope was 62,676 bytes per page, against
a limit of 160 KiB. Restoring fresh scratch at `sr-zlib-scratch` gave
588,142 bytes per page and failed the row.

**Measurement.** Baseline 84bd9e377 and the change on the same Mac,
five alternating before/after pairs per workload and host. The table
gives independent minima in CPU seconds (user + system) and allocated
MB (decimal). Whole-process CPU uses child resource usage. Emit uses
process CPU around the API call. Go counts TotalAlloc and Rust counts
requested allocation sizes including the new size on reallocation.
These totals measure allocation over time. Rust uses the driver's
release flags. Raw samples and the first pair's PDF hashes are in
`data/d1793/perf.txt`. All four hashes match on each workload.

The inputs are `data/d1766/mkdocs.py`'s filt1-800 and
`data/d1748/mkdocs.py`'s masks-800 at 200 × 300 px (800 filtered pages,
801 pages including the leading SVG for masks), `benchbook.py 24`
(192 pages), the one-process arm of `bench/path10x/smalldocs.sh`
(seeds 0–99, 104 pages), and `financial.py --variant single --pages 2000`
(1,977 pages). The last three use the small-doc harness medium and
resource resolver.

| Input | Host | Whole CPU s | Whole MB | Emit CPU s | Emit MB |
|---|---|---:|---:|---:|---:|
| Filtered | Go | 0.923 → 0.814 | 1,735.7 → 688.6 | 0.658 → 0.551 | 1,537.8 → 490.8 |
| Filtered | Rust | 0.506 → 0.489 | 1,513.2 → 531.9 | 0.371 → 0.352 | 1,413.7 → 432.4 |
| Masked | Go | 0.414 → 0.388 | 346.1 → 345.8 | 0.134 → 0.113 | 120.9 → 120.6 |
| Masked | Rust | 0.199 → 0.195 | 163.8 → 163.6 | 0.054 → 0.050 | 54.9 → 54.6 |
| Book | Go | 1.046 → 1.054 | 762.3 → 758.2 | 0.283 → 0.286 | 257.2 → 253.0 |
| Book | Rust | 0.560 → 0.561 | 504.2 → 501.3 | 0.163 → 0.164 | 176.4 → 173.5 |
| Small | Go | 0.898 → 0.923 | 1,435.8 → 1,301.1 | 0.306 → 0.299 | 835.5 → 700.8 |
| Small | Rust | 0.501 → 0.493 | 1,204.9 → 1,093.9 | 0.191 → 0.184 | 738.3 → 626.4 |
| Financial | Go | 43.922 → 43.861 | 27,367.1 → 27,362.1 | 10.633 → 10.522 | 7,599.1 → 7,594.1 |
| Financial | Rust | 22.914 → 22.911 | 21,378.3 → 21,376.1 | 6.007 → 5.997 | 6,518.2 → 6,516.0 |

The largest change is filtered emission, down 68% in Go and 69% in
Rust by allocation. The small documents save 16% and 15% in emission.
Go's small-document minimum rose 2.8% for the whole process even as
Emit fell 2.2%. Book and financial whole-process CPU moved under 1%.

## 22. ST40 revisited at the 100 million node target (D1795, D1796)

### What the limit measures

The configured grant is 100 million. On the D1793/D1794 baseline the
effective grant was 29,826,160. D1774 had counted a 44-cell cold record
for every 28-cell layout row. The largest dense address now determines
the clamp, giving **76,695,842**. A cold record has no box-number product.
It is appended on demand and its offset is stored in the row. As with a
table record, the port checks growth against 2,147,483,591 cells and can
refuse an arena earlier. A distinct style per node, many declarations,
extra boxes and per-page content all change the result.

[Go probe](data/d1795/buildprobe.sh) and [measurements](data/d1795/arenas.tsv)
follow D1691. The probe keeps the exact high water of each Cells object
across pushes, fills and appends. The producer is sampled at 65,536-cell
intervals after 100,000 cells. It identifies a growth site, which can be
one of several in the same arena. The node denominator is the peak DOM
arena divided by its stride. The runs use the Go driver's render stage
with `NOME_RENDER_LAZY=1`, `financial.py --variant single --rows` 5,000
and 20,000 and [D1739's generator](data/d1739/probe-inputs.py) with
50,000 and 200,000 empty elements. The table gained 418,404 nodes in
15,000 rows. Each other pair gained 153,000 nodes.

For a slope of *s* cells per node, divide the arena limit by *s* and
apply the grant. These are extrapolations for these input families.
They do not establish that RAM, the 100,000-page default, stage deadlines
or other limits would permit a render that large. In particular the
emission copy varies with page grouping. It reached 11,377,042 cells on
the smaller table and 9,222,957 on the larger one, so the table estimate
uses the growing model and cascade.

### D1795 changes

* The cascade writes winners in batches of up to 512 elements. It keeps
  one dictionary of runs across batches. Each entry is verified against
  the entire sequence of seven payload fields. Element order and the
  order in which blocks first appear stay the same. The directory grows
  with block-relative offsets. After the checked append of the blocks,
  one pass makes those offsets absolute and builds the usual chain index.
  The packed representation still supports appended pseudo-elements.
* Layout keeps twelve fields plus a tag for rows, groups, columns and
  cells. The grid retains all 26 fields. The shorter records answer the
  grid defaults (including −1 for the wrapper). The painter's slotted
  model keeps full records for its fixed-width page save and restore.
  A kin law compares every field with the full form after writes to
  adjacent records.
* Projection passes the document's style representatives through the
  ordinary and replay flows and prefix trials. A footnote candidate
  changes no length-bearing document property. Each new font-metrics
  key still rebuilds the base with the appropriate metrics. The base
  now shares blocks by style, and the area is evaluated separately.
  A workload alternating keys can still pay for repeated base fills.

### D1796 measurements and remaining work

The `before` arm is 6a5c13e81. The intermediate `after` arm includes
cascade batching, the new clamp and length sharing. The `final` arm also
shortens the layout records. Figures in millions of nodes are rounded.

| Family | Baseline growing arena | Final growing arena | Arena ceiling before → after | Effective ceiling before → after |
| --- | --- | --- | --- | --- |
| Financial single | Cascade scratch, 1,522.7 cells/row | Model and frame, 964.0/row | 39.34M → 62.14M | 29.83M → 62.14M |
| Inline note | Used lengths, 196/node | Layout, 28/node | 10.96M → 76.70M | 10.96M → 76.70M |
| CSS mask naming SVG | Background and mask lattices, 40/node | Same | 53.69M → 53.69M | 29.83M → 53.69M |

* **(a)** At 20,000 rows the dense cascade hit 30,453,016 cells.
  The packed directory and payload together take 7,616,233. The
  live model and its frame now reach 19,283,286 cells each, down from
  23,203,720. For the model alone that moves 1.85M rows (51.64M nodes)
  to 2.23M rows. The effective baseline was only 1.07M rows.
* **(b) and (d)** D1739's indexed text remains shared. The base
  length arena reached 9,999,335 and 39,987,335 cells before the change.
  Exact growth gives a slightly lower ceiling than the sampled 11.1M.
  The largest model now has 1,428,280 and 5,712,280 cells.
* **(c) and (e)** D1740's sparse SVG cascade and the grouped-paint
  work in §§17–21 stand. The two 20-cell lattices combined by
  `pf-lattices` grew from 2,040,204 to 8,160,204 cells in both arms.
  These figures apply to one mask on a growing HTML document, not an
  arbitrarily large embedded SVG asset.

At 100M nodes the allowance is **21.47 cells/node per arena**, or
599 cells per financial row (3.59M rows). The dense model needs to
lose at least seven cells per box or use windows. The 26-cell text
cache must also be addressed before raising the clamp again. For this
table, window or segment the model and frame (964/row), paragraph
runs (~798), dense frame scratch (~781) and paint inputs (~685).
A masked document needs separate or sparse lattices. Unusual inputs
with many distinct styles or cold records can still hit the named
arena refusal. Memory and the page grant remain independent constraints.

### Verification

[Engine samples and compiled mutants](data/d1795/guards.txt). A real
projection of 2,048 and 16,384 repeated elements holds cascade scratch
at 40,960 cells. A single batch grows 8× (bound 3×). The base length
slope is 1 cell per added node, 196 without sharing (bound 16).
The same projection derives the maximum grant from the measured dense
model slope and rejects the previous clamp. For 64 and 512 rows of
three cells the table adds 53 cells per row. After the row pointer
and the eleven common cells per object the extra cost is 2, rising
to 16 with full records (bound 6).

[Go render CPU](data/d1795/perf.txt), user plus system seconds. Five
interleaved pairs, alternating which build goes first, one driver process
per document as in `bench/path10x/smalldocs.sh`, resolver rooted at
`test`. The driver output matched on every pair. The first small-doc
median rose 3.1%, so ten additional pairs checked that case (0.06%).

| Input | Minimum before → after | Median before → after |
| --- | --- | --- |
| Small docs 0–39 | 0.934 → 0.971 | 0.972 → 1.003 |
| Small docs repeat | 0.984 → 0.993 | 0.998 → 0.998 |
| Book 24 | 1.091 → 1.083 | 1.094 → 1.092 |
| D1748 inline notes 200 | 0.341 → 0.298 | 0.346 → 0.302 |
| Financial 2,000 rows | 2.050 → 2.027 | 2.057 → 2.056 |
| Inline note plus 50,000 elements | 1.249 → 0.848 | 1.262 → 0.854 |
| Mask plus 50,000 elements | 0.914 → 0.910 | 0.919 → 0.918 |

[Inventory run 51007012777](https://github.com/3sln/nome/actions/runs/51007012777)
compared the rebased implementation with 6a5c13e81 in 32 shards. All
1,834 PDFs matched before and after and the four hosts agreed on every
input. [Archived verdict](data/d1795/inventory-summary.json)
[Local and remote gates](data/d1795/gates.txt)

## 23. ST42 again: the four clamps cold, the layout row 28 cells to 24 (D1854, D1855)

### What was counted

D1774 (bulk-generators note §25) left the layout model at 27 hot cells
and a cold-record pointer. To pick the next fields to move, a patched Rust
driver counted every read and write of the model arena by address, per
cell. It also counted the boxes whose cell differs from its initial value
at three points: pj-run entry, prelude end and run end. The inputs were
the financial single table at 2,000 pages (1,199,305 boxes), book96
(112,726) and the 40 small docs (4,160). The data are
[census-agg.txt](data/d1854/census-agg.txt) and the scripts next to it.

* **min/max-inline-size and min/max-block-size** (cells 14-17) were not
  their initial value on any box of any input, apart from one box of the
  ledger. They are read 13-19 times a box, against about 7 for the
  whole-row walks. They moved.
* **grid-row and grid-rows** were never set outside grid. They stay hot,
  because a cold record costs 56 cells, so every CSS grid item would pay
  2x its row.
* **border-inline** is set on 28% of small-doc boxes, so it stays hot.
* **margin-inline** is 0 on the ledger and the small docs and 0.5% on
  the book. Many loops index cells 0-7 as margins and edges (flowpage's
  restore, layoutfill, tl-part, round, para), so moving it needs a side
  map and its own poison check. Deferred.
* **justify** is a constant 6 on 91-100% of boxes. It could become a
  cold field with default 6. A follow-up.
* **border-box** has the text cache read its cell, so it was not packed.

### D1854 changes

* `td-model-stride` goes from 28 to 24. The slot moves to cell 22 and
  the record pointer to 23. The record grows from 50 fields to 54. D1856
  and D1857 had taken places 46-49, with 49 a spare that keeps the count
  even for `tc-hash-box`'s pairs. The new places are 50 min-inline (0),
  51 max-inline (`sz-no-max`), 52 min-block (0) and 53 max-block
  (`sz-no-max`). `td-old-field` maps the 69-cell plan keys onto them.
* Every direct clamp access in blocklayout, aspectratio, footarea,
  footpara, round and the fixtures now goes through
  `td-cold-get`/`td-cold-put`. A default write makes no record, so a box
  with no clamp still costs 24 cells. Nested read-modify-writes bind the
  read to a local (Rust E0499).
* `bm-push-bounded` writes the inline clamps at push time, so a clamped
  fixture row now owns a record at once. A row pushed after that record
  would sit past it, which breaks the rule that no record lies between
  two rows. `td-cold-trail` finds the whole records at the model's end
  (tag, then the owner check) at one compare when there are none.
  `td-cold-detach` and `td-cold-attach` lift them off, push the row, put
  them back and re-point each owner. Production is not affected, because
  it fills each box in a one-row scratch (`lo-facts-commit`).
* `lk-node-ceiling` is now bounded by the widest dense row any box has.
  That is the text cache's 26 cells, so the ceiling rises from 76,695,842
  to **82,595,522**. The model alone would allow 89,478,482.

### D1855 measurements

The base is e448707f8. Both arms use the same inputs and the driver
render stage with `NOME_RENDER_LAZY=1`. The inputs are
`financial.py --variant single --pages N`, rendered eager. Peaks are the
live heap: Rust uses D1758's counting allocator, and Go uses GOGC=20 with
a 5 ms `runtime/metrics` sampler ([heap.txt](data/d1854/heap.txt)). Both
arms produced the same output hash.

| Input | Model cells/box (pj entry) | Rust live peak MB (MB/page) | Go GOGC=20 peak MB (MB/page) |
| --- | --- | --- | --- |
| 2,000 pages | 28.00 → 24.00 | 1,013.9 → 991.1 (0.507 → 0.496) | 1,227.6 → 1,156.5 (0.614 → 0.578) |
| 10,000 pages | 28 → 24 | 4,582.8 → 4,479.9 (0.458 → 0.448) | 5,441.5 → 5,363.3 (0.544 → 0.536) |
| book96 | 28.29 → 24.31 | | |

At 2,000 pages the model holds 4.80M fewer cells (19.2 MB), both at pj
entry and at prelude end. The Rust peak falls by 2.2-2.3%. The Go peak
falls by 1.4-5.8%, which includes GC timing.

CPU ([cpu.txt](data/d1854/cpu.txt)) was measured as user plus system
seconds over five interleaved pairs, alternating which arm ran first.
The machine was shared, with load 10-30. Retired instructions are less
noisy, so they were counted on top of the five pairs
([ins.txt](data/d1854/ins.txt)).

| Input | Min of 5 | Median of 5 | Instructions |
| --- | --- | --- | --- |
| Go small docs 0-39 | 0.69 → 0.60 | 0.75 → 0.75 | |
| Go book24 | 1.14 → 1.15 | 1.17 → 1.19 | 16.00 → 16.03 G (mean of 2) |
| Go book96 | 4.54 → 4.62 | 4.89 → 4.87 | 63.88 → 63.78 G |
| Rust book96 | 2.39 → 2.40 | 2.44 → 2.44 | 33.45 → 33.37 G (−0.25%) |
| Rust book24 | | | 8.41 → 8.39 G (−0.29%) |
| Rust 2,000 pages | 25.57 → 25.81 | 30.60 → 30.08 | 365.52 → 364.09 G (−0.39%) |

All the timing differences are within this machine's noise (±2%). By
instructions, Rust is 0.25-0.39% lower: a clamp read is now one compare on
the record pointer, which is cheaper than loading four cells of every row
on every walk. Go is within its GC noise.

### Guards and mutants

* `bb limits memory` (D1855) lays out prose documents of 100 and 400
  sections and takes the model's added cells over the added boxes. That
  figure must not exceed the widest other per-box dense arena: DOM node
  stride, box stride or text cache stride, which is 26 today. The fixed
  code adds 24. Mutant A runs the guard on the pre-D1854 tree, with the
  clamps hot: RED at 28. Mutant B gives every box a cold record in
  `lo-facts-commit`: RED at 76, about 2.9x the bound. The figure is an
  exact cell count, so the margin cannot flake.
* `memory-peak` (D1703) budgeted three model rows a box. The third row
  holds the text cache records and per-box scratch, and those did not
  shrink with the model: 313 bytes at 28 cells and 297 at 24, against a
  new 3 × 24 × 4 = 288. The unit is now the widest dense row a box has,
  the same unit as the node clamp, giving 312.
* `engine D1795` checked that the grant was tight against the model's
  slope. It now checks against the wider of that slope and the text
  cache stride. A model that grows past 26 still fails the first half.
* A new kin law, `test-a-row-pushed-after-a-record-moves-it-past-the-rows`,
  interleaves clamped pushes with cold writes. Two mutants turn it RED:
  attach not re-pointing an owner, and `td-cold-trail` always answering 0.

### What is left

The text cache's 26 cells now set the node clamp. Further work on the
model row (margin-inline, justify) only lowers memory until the cache
shrinks too. Windowing the model and frame (§22, BG2b-4b) remains the
lever for the 100M-node target.

### Verification

[Inventory run 51526697937](https://github.com/3sln/nome/actions/runs/51526697937)
compared the rebased change with a5da6ad1c in 32 shards. All 1,834 PDFs
matched and the four hosts agreed on every input.
[Archived verdict](data/d1854/inventory-summary.json).
[Local and remote gates and mutants](data/d1854/gates.txt).

## 24. ST42 for the cascade's output: what the class gives back (D1882, D1883)

### What was counted

ST42's method from §23, applied to the per-node cascade arenas instead
of the layout row. A patched Rust driver
([census.py](data/d1882/census.py)) printed every per-node cascade arena
of the Document at `project-doc` and `emit-doc`. For each it gave bytes
a node, distinct rows, and whether each node's row is a function of its
style class (`nome.styleshare`). On the 2,000-page ledger (1,199,311
nodes, 65 classes), every per-node arena is a function of the class. So
it is on 40 small documents (4,260 nodes, 1,140 classes) and on book96
(103,037 nodes, 171 classes), except book96's generated content in pgen.
The full table is in eager-windows-plan §12.1.

### What moved

Three arenas had no reader after their phase. They are freed, not
packed:

* the classification's rows by element (31 B a node), once `su-fill`
  has the whole table;
* `su-fill`'s footer key's copy of the sparse rows (20 B a node). It is
  kept only when a text holds the mixed mark, which is the only case
  `ul-settle` rewrites a footer row in place;
* the display arena (28 B a node), after a box tree that is not lazy.

Rust also stops cloning disp, the dense pgen and the writing modes into
the box tree and `pj-step`. One index changed form (D1883): the style
index is now a start per element plus chained tail rows, 34 to 5.7 B a
node on the ledger.

On the 2,000-page ledger the Rust peak goes from 991.1 to 855.5 MiB, and
every phase drops by 126-207 MiB. Go goes from 1,246.8 to 1,092.3. At
10,000 pages Rust goes from 4,479.9 to 3,878.2. `lk-node-ceiling` is not
moved: no dense per-box stride changed.

### What is left

The style rows (54.6 B a node) and the computed-text sparse footer
(19 B a node) are class functions with readers to the end of the render.
Packing them needs an accessor in front of every raw reader. EW3's rest
(ROADMAP) names them.

## 25. The two class functions with readers to the end (D1888, D1889)

§24 left the style rows (54.6 B a node) and the computed-text sparse
footer (19 B a node). Both are functions of the style class and are read
to the end of the render, so packing them meant moving their readers
behind an accessor first.

* **Style rows.** The packed arena now holds two cells an element (the
  element's first row and its class's run) instead of two a row. Row
  numbers do not change, so nothing that holds a row by number moves.
  Readers that know the element, or walk the rows in order, read without
  a search.
* **Sparse footer.** Its records are keyed by block (one block a class)
  instead of by node, when every node of a block has the same rows. Its
  eight raw readers now share one set of accessors.

On the 2,000-page ledger the Rust peak goes from 855.5 to 774.8 MiB
(0.433 -> 0.392 a page), and Go goes from 1,051.7 to 956.8. At 10,000
pages Rust goes from 3,878.2 to 3,515.2. No PDF changed, and retired
instructions are below main's (eager-windows-plan §12.8).

What is left is about 23 MiB of small per-node arenas (cw6, slot_of,
ut_sizes and the packed pgen), each with 1-4 distinct rows on the
ledger. ut_sizes is read across the text modules. There is also the
element directory's second cell (9.2 MiB). It goes only if rows are
numbered by run, which every cascade order would have to follow.
