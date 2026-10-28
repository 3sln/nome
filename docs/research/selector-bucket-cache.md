# Selector buckets across documents (D1190): built, verified, not adopted

D1188 ([smalldocs-recovery.md](smalldocs-recovery.md)) left `cw-sheet-match`
at 109 ms of Rust's 1,164 ms mixed-200 batch and said it "rebuilds the UA
sheet's selector buckets for every document". D1190 built the cache that note
asked for, verified it fully, and measured it. **The premise was wrong:
`cw-sheet-match` is almost all matching, not bucket building**, so the cache
moves end-to-end CPU by less than the noise. It is not committed. The
complete verified change is kept as
[data/d1190/bucket-cache-candidate.patch](data/d1190/bucket-cache-candidate.patch)
(`git apply` on `4898aaf9`, then `kin/scripts/emit`).

## What the candidate did

- `cw-bucket-build`: the eager reference. It builds the sheet index, the
  ordinals and the bucket table from the sheet and `act`, one cell a rule
  (1 when the document's `rd` lets the rule contribute: media, kind,
  declarations). It is a pure function of those inputs.
- `cw-buckets`: a lookup in `nome.bucketcache`, else build and store.
  Storage comes from Kin's `kin.memo/arena-cache` (Kin `173d687`, `21e8ab9`):
  Go mutex, Rust `OnceLock<Mutex>`, JVM monitor, CLR lock; stores copy into
  private arrays, loads copy out, FIFO within a budget of 1,048,576 cells.
  Nothing in a host changes.
- The key is every stylesheet byte (native byte compare), every cell of the
  parsed rules, selectors and tokens, and the `act` mask. No hashes. A
  changed byte, length, parsed cell or media verdict is a miss.
- Only the index's static prefix is shared. Name-verdict rows became private
  and lazy: `cc-name-empty` makes empty slots and `cc-name-slot` allocates a
  row on a name's first use, clearing it on a collision. Before this,
  `cc-sheet-index` filled 64 × (members + 1) cells per sheet per document.

The Codex draft I took over had included every rule with declarations in the
cached ordinals and filtered on `rd` while matching. That put inactive rules
in the merge loop, and its own timers showed `cw-sheet-match` getting slower.
The candidate keys on `act` and builds exactly what the old code built.

## Verification (all green on the candidate)

- Unit 1409 per Go/Rust/C#. Five laws: every cell matches eager
  preparation cold and warm for the four canonical sheets and a layered
  author sheet; caller edits don't reach the snapshot; first, middle and
  last byte changes and length changes miss; changes to rules, selectors,
  tokens or the mask miss; a rule excluded in one document has no ordinal
  there and comes back in tree order in the next; private verdict rows
  allocate once and clear on a collision.
- Engine 3357: ten cross-document rows vary media width, author bytes and
  element names in one process.
- Six mutants, each assertion-RED in `bb unit go` without a panic
  ([data/d1190/mutations](data/d1190/mutations)): stale sheet bytes (the
  key ignores the source), the key ignoring parsed rules, the key ignoring the
  mask, no admission, sharing verdict rows, and not clearing a stale
  verdict. Sources were restored byte-exact in `finally`, then re-emitted.
- 1,088 prior inputs (781 `test/` documents, 200 small, 100 SVG invoices,
  7 books) in long-lived batch processes of all four frozen drivers, before
  and after, forward and reversed: 4,352 comparisons, all byte-identical
  ([inventory-summary.json](data/d1190/inventory-summary.json)).
- limits, identity (UTF-8/C/tr_TR locale matrix), driver, check, harnesses,
  ua, cascade, sheetcache, computed, values, selectors, taskport, repeat,
  embedders and settings; acceptance-check and `acceptance --verify` 72/72.
  Logs are in `data/d1190/gate-*.txt.gz`.

## Why it doesn't pay

Go named-function timers (`bench/path10x/profile.py` with cascade functions
added), mixed 200, two runs each, CPU seconds:

| Function | Before (D1189) | Candidate |
|---|---:|---:|
| `CwSheet` (600 calls) | 0.330 / 0.328 | 0.299 / 0.288 |
| `cwSheetMatch` | 0.263 / 0.260 | 0.265 / 0.256 |
| — `CcSheetIndex` | 0.032 (600 calls) | 0.0001 (3 calls) |
| — `CwBuckets` (load and unpack) | — | 0.024 / 0.022 |
| — `CwMerge` | 0.026 / 0.025 | 0.025 / 0.024 |

A full build of the three sheets costs about 0.06 ms each. Loading the
snapshot costs a third to a half of that, because it compares the key and
copies about the same number of cells the build writes. About 225 ms Go
(about 100 ms Rust) of `cw-sheet-match` is matching itself: bucket heads,
merges and `cc-sel-spec` for every element against every sheet. The cache
saves about 30–40 ms Go of `cw-sheet`, about 1.5% of the batch.

End to end it does not show. In 20 interleaved native rounds
([native-20.json](data/d1190/native-20.json)) the median CPU change was
mixed Go −0.5%, Rust −0.6%, and invoices Go +0.3%, Rust −0.3%. In ten
rounds against Chrome (`chrome-baseline.md` §11) every delta is inside the
spread. A process-global cache, 4 MiB of retained cells and a new Kin
emitter in the build are not worth a change below the noise.

## Next

The fixed cost is in matching. Candidates, unmeasured:
- Memoize match rows per (sheet, element signature) across documents. This
  generalizes D1108's per-sheet stamp.
- Skip UA rules whose subject keys no element in the document has. The
  document's key set is known before matching.
- Make the 64-slot name-verdict table lazy on its own (the candidate's
  `cc-name-empty` / `cc-name-slot` change, without the cache). It saves the
  `CcSheetIndex` fill, about 30 ms Go, and needs its own interleaved
  measurement.
