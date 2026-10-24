# D1169 inline-box evidence

The frozen baseline is D1168, commit
`3dc67d5a`. Production code changes are kin and its generated targets;
native host source files remain unchanged.

- `before-engine.txt` records the first fourteen production assertions: thirteen
  original failures and one hidden-decoration control.
- `before-engine-complete.txt` runs the final harness against the frozen D1168
  Go modules: twenty-two failures in twenty-six new rows, with four controls.
  `frozen-engine.json` records the baseline and exact harness SHA.
- `outset-before-engine.txt` and `baseline-alignment-before-engine.txt` retain
  intermediate integration failures. Existing border-image outsets use their
  outset-aware clip; font geometry follows text metric aliases and ancestor rows.
- `fragment-probe.json` isolates the one schema hash change in all four targets:
  two strip-coordinate cells grow fragment records from17 to19 cells. The
  historical engine expectations are unchanged; the stride law follows the schema.
- `reference.json` checks preservation of all51 prior manifest contracts,
  primary browser records and prior result records, and nine manual references.
- `acceptance-initial.json` retains the original whole-page and RGB failures.
  `letter-print-overflow-reference.json` and `initial-word-origins.json` retain
  Chrome's original print shrink-to-fit observation. Its first word's width is
  0.977349 times nome's. The original source is kept as the supplementary
  `inlineboxinput/print-overflow.html`; the primary letter leaves16px of room
  for cloned end decoration.
- `chrome-geometry-initial.json` retains Chrome's two-fragment clone observation
  for the60px three-word probe; `font-arithmetic.json` independently reads its
  font's cmap/hmtx advances. The original both-edges-fit assumption is corrected
  in the new tests, without changing a historical expectation.
- `acceptance-print-control.json` records the letter after containing its
  overflow, before its measured new-document raster allowance. The badge's
  initial bottom-border crop also remains visible in the initial result.
- `acceptance-control.json` runs the frozen old driver under the final
  references and bounds: all three new documents fail, including their RGB regions.
- `inlinebox.json` checks all twelve new PDFs for four-host byte identity,
  qpdf validity, vector-only paint, exact word sequences/pages and independently
  stored Chrome printed origins. The new documents have four text-free RGB regions.

`kin/scripts/inlinebox-reference --regenerate` explicitly appends only the new
Chrome156 references and checks all prior records. Its supplemental geometry
asserts slice/clone wraps, empty-inline spacing and a6px vertical alignment.
`bb inlinebox` consumes those printed word coordinates through the acceptance
harness's resource and render paths. No runtime code participates in the browser
oracle. Prior raster limits and references are never widened or regenerated.

Mutation experiments run sequentially under `.mutation-lock`, require compiled
assertion failures, verify byte-exact source restoration in finally, and re-emit.
Full unit and engine gates then run against the restored tree. The complete
history includes fixture/compile errors separately from counted assertion-RED
mutants; `gates.json` selects the final green foreground matrix, with900-second
caps on each gate. Drift runs after committing and before pushing.
The completed matrix has64 green commands, including both document-driver
kinds, acceptance-check and acceptance verify54/54. The argument-free
driverdocs invocation is an invocation error retained in the history, not a
counted production assertion failure.

PDF identity starts from the previous decision's source-checked753-input
four-host hash map, adds both D1168 palette documents frozen in all four hosts,
and repeats every frozen Go witness. It hashes the raw, injective PDF integer
stream without normalization in all four current hosts. Four sequential cohorts
keep each foreground job bounded. Intended changes are enumerated in the
ROADMAP decision and research note; every unaffected input must keep its hash.
The completed sweep has755 inputs/3020 comparisons,735 unaffected PDFs,
20 intended changed inputs and zero host differences. `pdf-identity.json`
combines the four disjoint cohort records without dropping any input.

Performance uses the checked-in native API smalldocs harnesses,100 identical
mixed documents per batch, a warmup and alternating before/after CPU samples.
The initial eleven-pair Go median increase of6.5% is retained; a17-pair repeat
measured Go-0.8% and Rust-1.7% with identical107-page /2,210,652-byte batches.
The final eleven-pair exact-tree CPU medians are Go1.197328→1.199671s (+0.20%)
and Rust0.609006→0.607409s (-0.26%), with identical107-page/2,210,652-byte
batches. No regression is detected. The standard benchmark entry points are
recorded separately. No speedup is claimed. Setup was once interrupted to remove
an accidental overlap with baseline compilation; that note is retained, and
no interrupted sample contributes to performance conclusions.

All task-owned driver snapshots, PDFs, browser profiles, helper scripts and
logs are temporary and removed after push. Nome's regular bounded caches remain
under their existing policy. Disk space is checked throughout against the10GiB
floor. Numerical JSON retains raw samples; text logs may trim trailing whitespace.
