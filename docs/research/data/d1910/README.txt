# D1910 / D1911 probe data (docs/research/stress-financial-2026-12.md §18)

Inputs: `bench/stress/financial.py --pages 20000 --widths auto` (30,312 pages,
120,640,993 bytes), `--pages 50000` (75,758 pages), `--pages 10000` (10,724).

* `build.sh TREE NAME` -- D1895's Rust probe (data/d1895/rprobe.rs +
  data/d1758/peakphase.rs + data/d1895/sampler2.rs) over a tree's gen/ and
  host/, with phase marks in `render_eager` (`mark eager-start`, `mark
  screened`; the exit mark closes the window loop's phase) and a sampler line
  at each window start. Each mark prints the heap's most live bytes since
  the mark before (`phase_peak_before`): that is the trace of §18.1.
* `gobuild.sh TREE NAME` -- D1894's Go probe (data/d1894/gpeak.go).
* `buildclis.sh` / `buildcli.py` -- the packaged CLI as `bb cli` builds it,
  for main (a `git archive main` tree) and the change.
* `run.sh LABEL HOST FORM INPUT` -- D1901's run.sh, the binary chosen by
  `RBIN`, `GBIN`, `CLI`; keeps the mark lines.
* `measurements.txt` -- one line a run (`base`/`*base` = main ae1813cca,
  `new` = D1910/D1911), the mark lines under it.
* `inventory-summary.json` -- the remote four-host inventory, expect
  identical (run 51856939969).
