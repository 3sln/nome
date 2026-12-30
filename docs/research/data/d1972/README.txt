# D1972 / D1973 measurement data (docs/research/stress-financial-2026-12.md §22)

Main e0eaf9088 plus D1972 and D1973. Inputs are `bench/stress/financial.py
--pages P --widths declared` at P = 200, 2,000 and 10,000. They are this
tree's generator, with a `th:nth-child(N), td:nth-child(N)` width for every
amount column. Main's generator is the "b" inputs in
measurements-before-d1973.txt. The inputs were generated in the scratch
folder and deleted after their runs.

* `build.sh TREE NAME`: D1963's Rust probe build, unchanged except for its
  scratch path. It uses data/d1963/rprobe.rs, data/d1758/peakphase.rs and
  data/d1895/sampler2.rs.
* `gobuild.sh TREE NAME`: D1963's Go probe build (data/d1963/gpeak.go).
* `run.sh LABEL HOST FORM INPUT`: D1963's run.sh. It adds one line per run:
  Rust's window samples, and the decline the render reported.
* `queue.sh`: the queue, one render at a time, windowed (128-page windows)
  and whole, on Rust and Go.
* `measurements.txt`: the final tree (D1972 + D1973).
* `measurements-before-d1973.txt`: D1972 alone (dc4a13951's gen). Its
  `a10000 rust whole` took 3,296 s of CPU in the sibling memo (§22.2). Its
  "b" lines are main's generator on the same tree.
* `inventory-summary.json`: remote run 52716537140, 1,915 inputs byte-identical against e0eaf9088, the four hosts agreeing.
