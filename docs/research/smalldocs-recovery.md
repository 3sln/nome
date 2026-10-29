# Small-document CPU recovery, 2026-10-28 (D1188)

> **Superseded by D1189 and D1190** ([ROADMAP](../../ROADMAP.md)), for the UTF-8-locale workaround and final proposed next step: [locale determinism](locale-determinism.md) fixes the boundary issue; [selector-bucket measurements](selector-bucket-cache.md) show that matching, rather than rebuilding buckets, dominates `cw-sheet-match`. The proposed bucket cache was not adopted; the D1188 sheet cache remains.

SPEC §1.3 makes small and medium documents the primary workload. This change
keeps the D1187 PDFs and all host sources unchanged. The frozen versions are
D1159 `70d7a38f`, D1186 `c8cd1c33`, and D1187/initial HEAD `4dfaefe1`.
Raw evidence is in [data/d1188](data/d1188/).

## Baseline verification and range attribution

Before runtime edits: engine 3347/3347, unit 1399 laws per Go/Rust/C#,
identity, driver and acceptance-check 72/72 pass. Identity first failed
because the inherited `LC_ALL=C` makes Java's diagnostic stdout replace
non-ASCII characters. The original failure is retained; installed
`en_US.UTF-8` passes. Subsequent gates use that locale.

`workloads.py` prepares the existing deterministic `smalldocs.sh` inputs:
mixed seeds 0–199, and invoices from the 100 even seeds 0–198. `compare.py`
runs fresh Config/Engine instances through Expand/Resolve/Project/Emit,
one process per batch, with one warm-up and ten alternating forward/reverse
rounds across all six version/host combinations. CPU is high-resolution
reaped child user+system; build time is excluded. Wall, CPU, page/byte totals
and machine load are retained for every sample in `ranges.json`.

CPU seconds, min / median:

| Workload | Host | D1159 | D1186 | Initial HEAD |
|---|---|---:|---:|---:|
| mixed 200 | Go | 2.380402 / 2.423508 | 2.502284 / 2.588465 | 2.580075 / 2.644474 |
| mixed 200 | Rust | 1.187627 / 1.238804 | 1.248422 / 1.295361 | 1.317767 / 1.350845 |
| invoices 100 | Go | 1.494242 / 1.557756 | 1.600860 / 1.624993 | 1.628714 / 1.698325 |
| invoices 100 | Rust | 0.745466 / 0.780506 | 0.793393 / 0.815095 | 0.838723 / 0.850737 |

Mixed medians increase 6.8% Go / 4.6% Rust over D1160–D1186, then 2.2% /
4.3% at D1187, or 9.1% / 9.0% cumulatively. Invoice medians increase
4.3% / 4.4%, then 4.5% / 4.4%, or 9.0% / 9.0% cumulatively. These are
same-sitting range comparisons, not subtraction of historical measurements
made under different load. The original D1187 +3.97% / +8.26% result remains
recorded; this sitting independently reproduces the direction.

## Named Kin functions and the fixes

`feature-profile.py` follows D1084: timers surround named generated Kin
functions in disposable source copies, time only the outermost recursive
activation, and retain inclusive process CPU and monotonic wall. Go uses
`getrusage`; Rust uses macOS process CPU clock 12. Counts are diagnostic;
nested timings must not be summed, and instrumentation inhibits inlining
and adds clock-call overhead. Uninstrumented interleaved batches establish
the performance claim. The first exploratory three-sample profiles per
version remain in `profiles-{head,d1159,d1186}.json`.

The dominant avoidable fixed work is repeated canonical stylesheet
preparation and declaration retokenization. The mixed batch performs
153,320 full-tokenizer calls at D1159, 158,920 at D1186, and 208,520 at HEAD.
The form supplement adds typed rules, so ordinary elements do not match
every form selector. Its `fp-build` and `fl-resolve` absence scans are tiny
in these profiles; filter lowering has zero calls on both text-only batches.
Counter registry construction is also negligible. Computed-text extension
fields are already sparse, rather than new dense slots on every node.

Two changes stay entirely in Kin:

* `sheetcache` loads pre-parsed canonical UA, hint, quirks and encoding
  tables only after checking every source byte and every destination's
  empty state. The tables include retained source/synthetic bytes, tokens,
  rule records, pruned declaration records and expanded selectors. Arbitrary
  or modified stylesheets use the original generic parser (`rb-parse`).
  Canonical sheets register no custom names. Conditions, imported media
  and layer ownership still run per document after loading the tables.
* `cw-sheet-texts` skips copying and retokenizing a value without a literal
  `(`. Every CSS function token, including an escaped function name and
  `url`, requires that delimiter. Parentheses in strings/comments cause
  harmless false positives. Values that might contain functions retain the
  eager path, including pending shorthand and gradient/resource flags.

Five new laws compare every canonical table cell against generic parsing,
reject first/middle/last-byte changes and length changes, preserve occupied
destinations, check dynamic media/layers, and compare declaration facts
against eager tokenization with escaped functions and prefixed arenas.
`bb sheetcache` regenerates the data through `rb-parse` without the cache.

Three compiling assertion-RED mutants disable source-byte validation,
destination-state validation and function-presence validation. Sources
restore in `finally` under `.mutation-lock`; re-emission and full unit
1404-per-host/engine 3347 verification follow. A first classifier trial
expected a final `--- FAIL` marker that the unit script's 80-line excerpt
omits for many assertion failures. Its actual wanted/observed failures are
preserved under `mutation-trial`; the corrected classification requires
the Go assertion location and wanted/observed values.

## Interleaved timers including the fix

`profiles-interleaved.json`: the four diagnostic builds (D1159, D1186,
D1187, after) interleaved through `compare.py` with `profile=true`, one
warm-up and three rounds. Median inclusive CPU seconds, Rust mixed 200
(Go moves the same way at about twice the cost):

| Named Kin function | D1159 | D1186 | D1187 | After |
|---|---:|---:|---:|---:|
| whole batch | 1.363 | 1.427 | 1.553 | 1.169 |
| `rb-build` | 0.212 | 0.214 | 0.281 | 0.045 |
| — `sheet.build` | 0.050 | 0.050 | 0.056 | 0.005 |
| — `check-sheet` | 0.085 | 0.086 | 0.117 | 0.013 |
| — `sh-expand` | 0.034 | 0.035 | 0.061 | 0.012 |
| `cw-sheet-texts` | 0.102 | 0.107 | 0.147 | 0.015 |
| `css-tokenize` | 0.084 | 0.087 | 0.108 | 0.012 |
| `cw-sheet-match` | 0.109 | 0.107 | 0.109 | 0.109 |
| `pj-project` | 0.168 | 0.192 | 0.193 | 0.189 |
| `tp-text-pass-inc` | 0.139 | 0.155 | 0.154 | 0.152 |
| `su-fill` | 0.066 | 0.082 | 0.083 | 0.083 |

Attribution: **D1187** is sheet preparation — `rb-build` +67 ms,
`cw-sheet-texts` +40 ms — from re-tokenizing and re-checking a larger UA
sheet for every document; form layout/paint absence scans cost under 1 ms.
**D1160–D1186** is diffuse: `pj-project` +24 ms (of which the text pass
+16 ms), `su-fill` +16 ms, table paint inputs +4 ms. A finer diagnostic
(transform/sticky/image-place/fragment-edge passes, `su-value`,
`su-wide`, `su-token-append`, border-image and extension fields) found every
new absent-feature pass at or under 1 ms per batch with D1159's call counts
unchanged (`su-value` 734,520 calls in both); the remaining cost is per-call
growth in existing paths, not a skippable pass. The fix removes 236 ms of
fixed sheet work against a 64 ms D1160–D1186 range cost.

Uninstrumented, ten rounds against Chrome (`chrome/batches.json`,
`chrome-baseline.md` §10): mixed Rust 1.3957 → 1.1644 median CPU-s
(−16.6%), Go 2.7990 → 2.4944 (−10.9%); invoices −14.3% / −9.0%; SVG
invoices −13.7% / −7.5%. Mixed Rust is 13.9× Chrome per CPU-second.

## Byte identity

`inventory-summary.json`: all 1,088 prior inputs (781 `test/` documents
including the acceptance inputs, 200 small documents, 100 SVG invoices and
7 bench books) render byte-identically in all
four hosts before and after — 4,352 host comparisons, no changes.
`bb bench-doc 3 3` and `smalldocs.sh 20` run green with the after drivers.
Acceptance self-check and stored verification are 72/72.

## Kept and discarded

This work was begun by a Codex agent that stopped on capacity errors and
was completed by Claude. Everything in the working tree was kept: the
cache is generated only through `rb-parse`, guarded byte-for-byte and by
empty destinations, and its staleness turns `bb unit` and `bb sheetcache`
red rather than silently slowing. A UA, hints, quirks or encoding sheet
change therefore needs `python3 kin/scripts/sheetcache.py --write`. One log
pair was mislabelled and is renamed: `baseline-identity-c-locale-fail` is
the inherited `LC_ALL=C` failure, `baseline-identity` the UTF-8 pass.

Left: `cw-sheet-match` rebuilds the UA sheet's selector buckets for every
document (109 ms of Rust's 1,164 ms). Caching them is the next fixed cost.
