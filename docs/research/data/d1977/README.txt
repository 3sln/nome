# D1977 measurement data (docs/research/stress-financial-2026-12.md §23)

Inputs: `bench/stress/financial.py --pages P --widths declared` at P = 2,000,
10,000 and 50,000; the "l" (nth-last) inputs add `--css 'tbody
tr:nth-last-child(3n) td:nth-last-child(2) { color: #000001 }'`. Generated in
the scratch folder and deleted after their runs.

* `stepbuild.sh TREE NAME`: D1963's Go probe (data/d1963/gpeak.go) with
  `cascadeBatched` printing each batched cascade's `cw-memo-steps` summed over
  the sheets. `gstep-before` was built from this tree with `cw-memo-in`'s test
  `(> lo 0)` mutated to `(< lo 0)` (never carries: main's fresh memo a range).
* `stepq.sh`: the step queue; `steps.txt`: its lines (and the l2000 / l10000
  probes run by hand; l10000 hit the 300 s stage limit after its cascade).
* `build.sh`, `gobuild.sh`, `run.sh`: D1972's Rust and Go probes and run
  script, scratch path changed. `qr.sh`, `qg.sh`: main 6258fe139 ("base")
  against D1977 ("after"), interleaved, one render at a time per host.
* `measurements.txt`: their lines.
* `inventory-summary.json`: the remote inventory on the rebased tree.
