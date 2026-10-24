# D1171 evidence

Baseline is D1170 (`cadbebb570c7dde0941a00d451302c0f123d79bc`).
Original observations are retained, including compile/admission failures;
only compiled assertion failures count as mutation evidence. The independent
HarfBuzz sfnt/rounding oracle is `test/fontfeatures/cases.json`; raw Chrome
observations are `test/acceptance/fontinput/reference.json`.

* `before-engine*.txt`, `frozen-before-engine.txt`: incremental frozen-driver
  observations, with the initial counter mistake explicitly retained.
* `cluster-before-engine.txt`, `source-copy-before.txt`: correct geometry but
  incorrect split logical extraction, protected by a grouped-cluster assertion
  and an exact independent PDF word sequence.
* `combining-math-before-engine.txt`: three compiled assertion failures before
  grapheme-preserving synthesis and numeric math admission.
* `legacy-class-initial-oracle.json`, `chrome-initial*.json`,
  `chrome-spacing-initialprediction.json`, `probes-initial82.html`: original
  oracle trials. Raw browser rectangles are not changed to match nome.
* `schema-proof.json`: independently folds the old/new generated property
  shape tables. Only FontVariant's shorthand shape and seven children change.
* `module-closure.json`: four shell harnesses need the newly imported parser
  and keyword table in their isolated module sets.

Final gate/mutation history, source and compiled artifact hashes, four
complete inventory cohorts, 56/56 acceptance results, independent invoice/source
proof, standard benchmark output and 21 interleaved CPU pairs are retained. All prior acceptance
contracts and primary references remain present; Chrome version provenance
for the new invoice is stored on its own reference record.

An initial preflight hash collection accidentally sampled the active alternate
mutant. `preflight-gates-initial-hash-collection.json` retains that snapshot;
reapplying exactly that single mutant reproduces its hash. The corrected
preflight records use the restored source hash after validating all four
byte-exact restoration hashes. This is an evidence-collection correction,
not a test expectation change.

`pdf-summary.json` lists all seven intended book changes and 755 unchanged
prior PDFs, with 3,048 host comparisons and zero host differences. The frozen
D1170 harness passes 30/114 controls and fails 84 assertions.

`source-cleanup-equivalence.json` records removing exactly one extra EOF
newline after the inventory. Every emitted file and rebuilt host artifact is
byte-identical. This explicitly connects the original raw inventory/performance
source hash to the final source, whose sixty-command gate matrix is recorded
separately. Original source snapshots/hashes remain preserved.

Compiler and benchmark logs with original trailing whitespace are archived
losslessly as `.txt.gz`; `archived-logs.json` records original byte counts
and hashes. `gzip -dc FILE.txt.gz` reproduces the exact original output.
