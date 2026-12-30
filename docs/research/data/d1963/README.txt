# D1963 measurement data (docs/research/stress-financial-2026-12.md §20)

Main 1a2b5db56 plus D1962. Inputs from `bench/stress/financial.py --pages P`
and `--pages P --shadow dsd` (P = 500, 10,000, 50,000; generated in the
scratch folder, deleted after their runs).

* `build.sh TREE NAME` -- D1942's build.sh (D1910's Rust probe: data/d1895/
  rprobe.rs + data/d1758/peakphase.rs + data/d1895/sampler2.rs); `rprobe.rs`
  here is D1895's with the render's last decline printed (`ew_take_decline`).
* `gobuild.sh TREE NAME` -- D1942's, writing a `zz_decline.go` beside the host
  (`ObserveDecline`); `gpeak.go` is D1894's printing each decline.
* `run.sh LABEL HOST FORM INPUT` -- D1942's run.sh, unchanged.
* `queue.sh`, `queue-run.txt` -- the queue as it ran, one render at a time.
* `measurements.txt` -- one line a run, the mark and sample lines under it.
