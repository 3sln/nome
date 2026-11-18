# Fuzzing nome's own parsers (PR.C4: D1202–D1204)

C4 asks what a hostile document or resource can do to nome's own parsers,
decoders and layout. Native Go fuzzing (`go test -fuzz`) runs over the
generated Go (`gen/go`). A fuzzer finding becomes a committed, minimal
fixture, gets a root cause and a fix in kin (so all four hosts get it), and is
replayed in Go, Rust, Java and C# by `bb fuzz-replay` under a peak-RSS bound.

## Targets

`kin/fuzzprobe.kin` holds one adapter per target. Each adapter drives the
**production** entry point, and the hosts only supply bytes and limits.
`fuzzprobe` matches `package.py`'s `(test|probe)$` exclusion, so it never ships.

| kind | target | what it drives |
| ---: | --- | --- |
| 0 | HTMLTokenizer | `tokens/tokenize` |
| 1 | HTMLTree | `tree/build` (tree-builder, node and depth limits) |
| 2 | CSSTokenizer | `css-tokenize` |
| 3 | CSSParser | `css-tokenize` + `parse-stylesheet` |
| 4 | SFNT | `rp-font` admission (sfnt/WOFF/WOFF2), then metrics, cmap, 64 glyph outlines and the TrueType subsetter |
| 5 | CFF | `cz-open` + 16 charstrings |
| 6 | GSUB | admission, then the production shaper (`sh-shape-logical-x`, Latin, default features + `dlig`, `sh-cut-free`) |
| 7 | GPOS | the same shaper over the Arabic tail, right to left (joining plan, mark attachment, cursive) |
| 8/9 | WOFF / WOFF2 | `wo-unwrap` / `w2-unwrap` |
| 10/11 | Brotli / Inflate | `br-decode`, `iz-zlib-limit` (64 KiB output caps) |
| 12–16 | PNG, GIF, WebP, JPEG, JP2 | `pr-read`, `gf-decode`, `wp-decode`, `jg-status`+`jg-icc`, JP2 header readers |
| 17 | SVG | `sa-read` + `sp-parse` |
| 18 | DataURL | `sp-data` (resolver policy, forgiving base64) |
| 19 | Render | the full public `Render` of the input as HTML |
| 20 | FontRender | the input font as an `@font-face` data URL on a fixed page (Latin ligatures, bold-italic synthesis, Arabic): admission, matching, shaping, outlines, subsetting and embedding |

Codex's partial (kept with changes) sent the GSUB/GPOS targets to the
`gsub`/`gpos` spikes. No production code uses those spikes, so I re-targeted
them at the shaper. The SFNT target skipped admission. Its three empty-input
"crashers" were spike or preconditioned failures, so I dropped them. I kept
its JPEG `jg-icc` crasher.

**Lowered limits** (`fz-limit`, the same in every host): rounds 8, depth 8,
nodes 4096, bytes 8 MiB, pages 16, resource 2 MiB, expansions 64,
pixels 1 Mpx, pixels-total 4 Mpx, fetches 8, tree-depth 32, import-depth 4.
`stage-ms` keeps its default so that a replayed answer never depends on how
fast the machine is; the per-process cap catches hangs. In `bb fuzz-replay`
that cap is CPU time, not wall time (D1297): `RLIMIT_CPU` kills a case at 15 s
of CPU (all threads, JIT and GC included; the slowest case uses 7.1 s) and the
measured user+sys is asserted under it, so a loaded machine cannot fail a case
that does no more work, while a spinning hang or a superlinear blowup still
does. A 300 s wall backstop catches a hang that blocks without spinning. Codex's original
values (resource 65 536, bytes 131 072) refused even the bundled fonts, so the
render targets never rendered anything. Inputs are at most 64 KiB.

**Hangs are failures.** Each run has a watchdog: 5 s for a probe target or
30 s for a render target, under coverage. It panics on its own goroutine, and
the fuzzing engine keeps the running input as a crasher. Without the watchdog,
an input that never returns is dropped silently when `-fuzztime` ends.
`kin/scripts/fuzz-minimize` then delta-reduces each crasher while it fails the
same way (same first kin frame, or slow).

## The campaign (`docs/research/data/d1202/campaign/`)

The budget was 120 s per target and 300 s for Render and FontRender, with
`GOMAXPROCS=2` and `-parallel=1` on a loaded M-series laptop. The table gives
executions in the final clean run:

HTMLTokenizer 429 622 · HTMLTree 237 300 · CSSTokenizer 270 214 · CSSParser
260 122 · SFNT 222 316 · CFF 373 947 · GSUB 162 424 · GPOS 197 017 · WOFF
180 264 · WOFF2 136 447 · Brotli 331 221 · Inflate 369 798 · PNG 427 321 ·
GIF 317 326 · WebP 188 729 · JPEG 402 373 · JP2 424 235 · SVG 447 133 ·
DataURL 438 931 · Render 12 534 · FontRender 3 885.

`results.json` records each target's last run with the source hash it ran
against. Fixes landed mid-campaign, so the targets those fixes touch (SFNT,
GSUB, GPOS, Render, FontRender and the parsers) were run again after them.

## What was found and fixed

Every fixture is listed in `test/fuzz/corpus.json` with its origin and a note.
`native-fuzz-crasher` fixtures came from `go test -fuzz`.
`review-crasher` fixtures came from timing the seed corpus, from a hand-written
battery of hostile documents (deep nesting, huge counts, long runs), or from
reading code next to a fuzzer finding. Before and after each fix, Go replay
gave:

| fixture | before (HEAD ac60d847) | root cause → fix |
| --- | --- | --- |
| SFNT-otto, Render-otto-face | index panic (whole render) | `rp-font` admitted a font on its first four bytes → **`fa-admit`** (D1202): a directory that fits, every table inside the file, head/hhea/maxp/hmtx/cmap present and sane (unitsPerEm 16..16384, ≥1 glyph and metric), glyf+loca or CFF by flavour |
| GSUB-/GPOS-scriptlist (from 26/17 KB native crashers) | index panic | offsets inside GSUB/GPOS/cmap/metrics/subset tables read unchecked → **`nome.fontbytes`**: `fb-u8/u16/i16` answer 0 outside the file (the rule `cz-u8`/`og-u8` already kept) |
| GSUB-/GPOS-nested-seq | index panic | a nested lookup record's sequence index went past the buffer → `sh-apply-at`/`sh-pos-at` apply nothing there |
| GSUB-/GPOS-/FontRender-selfnest | `fatal error: stack overflow` | a chained context that names its own lookup → nesting depth 64 and 1024 nested applications per position (HarfBuzz's `max_nesting`/`max_ops` shape) |
| GSUB-overlap-visits | worker hang under coverage | overlapping lookups re-tried at every glyph → a budget of 8192 subtable visits per glyph, with a floor of 65 536 per pass |
| GSUB-plan-pairs | 17 s | the plan deduplicated rows by linear scan and sorted by insertion → map plus merge sort, and a budget of one million (feature, lookup) pairs |
| FontRender-cff-index | index panic in PDF deflate | the CFF subsetter copied INDEX/charset/Private spans the font only claims to have (14 M cells, one negative) → `cf-index-ok`/`cf-span-ok`; otherwise the whole `CFF ` table is embedded |
| JPEG-icc-walk (Codex) | index panic | `jg-icc` read a marker that `jg-next` had placed one byte past the end, and segments longer than the file → fits checks |
| DataURL-base64 | 5 s (quadratic) | forgiving-base64 rescanned the input for every sextet → one pass (D1203) |
| Render-bidi-controls | > 22 s (cubic) | UAX #14 LB9 base, `lb-back`, SP*, (SY\|IS)* and RI runs re-walked at every position → `lb-prepare` table, built once per text |
| Render-flags | > 22 s | GB12/13 counted regional indicators from the start of the text → `gr-break-from` counts from a known boundary |
| Render-marks | > 22 s | mark-to-base looked back over the whole run of marks → cached base search (HarfBuzz's `last_base`) |
| Render-pre-lines | 14 s | atomics placement, trim spacing and retab each scanned the whole buffer once per line → one slice table (`pa-line-slices`) |
| Render-grid-span | integer divide by zero | the "infinitely growable" set was the bits of one I32 (track 32 overflowed) → one cell per track |
| Render-media-nest | 5.5 GB within 30 s | each nested block re-read its body and kept every event → depth is charged to `tree-depth`; events dropped per job |
| Render-svg-hints | 16 s (cubic) | one identical presentation-hint rule was written per element → one rule per distinct (attribute, value), at its last occurrence (every cascade winner is unchanged) |
| Render-svg-use, -svg-use-big | 14 s / 290 s | every `<use>` copied the packed SVG and its computed styles → a per-walk instancing charge: cells copied + 256 Ki per instance, against 1 Gi |

Fixture counts: 10 from native fuzzing (Render-otto-face is SFNT-otto's
production form, and 2 were reduced by hand from 26 KB and 17 KB fonts) and
13 from review. All 86 corpus cases (63 seeds and 23 crashers) agree in four
hosts. The bound is 768 MiB peak RSS per host run. Replay caps the managed
heaps at 384 MiB (Java `-Xmx384m`, C# `DOTNET_GCHeapHardLimit`), so the bound
measures nome's working set rather than how lazily a collector hands memory
back. An uncapped C# run once reached 928 MiB. The heaviest fixture is
`svg-use-big`: Java 574–610 MiB, C# 438, Go 345–385, Rust 306.

### Limits of the fixes

* `fb-*` reads keep a malformed table from crashing, but they do not make it
  meaningful. A font that passes `fa-admit` with garbage lookups shapes into
  garbage, inside the bounds above. This is the same behaviour as OTS + HarfBuzz.
* The instancing charge applies per SVG walk, not per document. A document of
  many SVG images each near the bound costs proportionally more. Sharing a
  same-source referent instead of copying it is a follow-up.
* Not every remaining slow path is gone. 30 000 combining marks still take
  about 1 s in Go (`sh-mark-unsafe` per mark), and `counter()` × 5000 in
  `content` takes about 2 s and 0.5 GB. Both are linear-ish and bounded by
  `bytes`/`nodes`.

## Running it

```sh
bb fuzz-native --output /tmp/c4                       # 60 s per target, 180 s render
bb fuzz-native --seconds 600 --render-seconds 1800 --targets GSUB GPOS FontRender --output /tmp/c4
bb fuzz-replay                                         # the gate: 86 fixtures x 4 hosts, RSS bound
bb fuzz-replay --record                                # after a deliberate answer change only
python3 kin/scripts/fuzz-minimize <go-replay> <kind> <file> --out min.bin
python3 kin/scripts/fuzz-seeds                         # regenerate seeds (rewrites corpus.json)
```

Longer campaigns: budgets go up to 3600 s per target per invocation. Run the
targets one invocation at a time, because the corpus Go learns persists in
the bounded `.cache/go-build/fuzz`, so successive runs resume it. A failure
adds a fixture under `test/fuzz/crashers/` and a corpus row
(`native-fuzz-crasher`). Then:

1. root-cause it;
2. fix it in kin;
3. confirm that `bb engine fuzz-input` replays it in Go;
4. `bb fuzz-replay --record`, then `bb fuzz-replay`.

`fuzz-native` is a measurement, not a gate: `bb gates` and CI skip it.
`fuzz-replay` is in `ci/gate-map.edn`. The mutation record for the fixes is
`kin/scripts/fuzz-mutations.py` → `data/d1202/mutations/`: 18 mutants, all RED.
