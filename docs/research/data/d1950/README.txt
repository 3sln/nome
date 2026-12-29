# D1950 data (docs/research/stress-financial-2026-12.md §19.6)

Main a163fbbee plus D1950's bench/stress/financial.py. "b" inputs are the
generator before D1950 (a163fbbee's financial.py), "a" after; all are
`financial.py --pages P --widths declared` (generated in the scratch folder,
deleted after their runs).

* `fit.py BENCH_DIR P...` -- what `declared_css` computes for the single A4
  ledger at each size: each amount column's widest figure, the totals, the
  table's declared width (mm), the CSS it adds.
* `probe.sh LABEL go|rust win|whole INPUT` -- the decline probe: D1942's
  builddiag.sh (Rust; an `eprintln!` at each `eager_decline` with pl-reason,
  pl-phase, pl-known, pl-kind, and a `sample win` line at each window
  start) or `gobuilddiag.sh` (Go: D1894's gpeak.go with a line at each
  `eagerDecline` return and one at each write window's emit). The PDF is
  hashed and deleted. `probe.txt` is every probe run.
* `queue10k.sh` -- the 10,000-page runs: the probe before/after, then
  D1942's run.sh (RBIN=rdiag, GBIN=gdiag: the diag builds, whose extra lines
  are a few hundred stderr writes) windowed and whole on both hosts.
  `measurements.txt` is run.sh's output; D1942's table.py reads it.
* `q100k.sh` -- the 100,000-page declared ledger, the Rust probe windowed
  under `NOME_LIMIT_PAGES=1000000`. In `probe.txt`, `a100000 ... rc=143` is
  the first version of the rule (Var % its own `td:nth-child(11)` width):
  the eager screen refuses `:nth`, so it rendered whole (no `screened` mark),
  stopped at 646 s CPU / 6.4 GB RSS; `nth500` is a500.html with an inert
  `td:nth-child(11)` rule added -- whole, no window, the same bytes.
  `bl500`/`al500` are `--size letter` at 500 pages, before and after.
* `inventory-summary.json` -- remote run 52624535218 (1,915 inputs
  byte-identical against a163fbbee).
