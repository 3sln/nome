# D1942 measurement data (docs/research/stress-financial-2026-12.md §19)

Main db425ff00. Inputs from `bench/stress/financial.py --pages P --widths W`
(generated in the scratch folder, deleted after their runs): 30,312 pages
(`--pages 20000`), 75,758 (`--pages 50000`, 301,838,519 bytes), 151,503
(`--pages 100000`, 603,845,707 bytes, 1,933,996 `<tr>`), and the known-width
forms at `--pages 10000` (fixed 8,752 pages, declared 12,810).

* `build.sh TREE NAME` -- D1914's build.sh (D1910's Rust probe: data/d1895/
  rprobe.rs + data/d1758/peakphase.rs + data/d1895/sampler2.rs, phase marks in
  `render_eager`, a sampler line at each window start), S defaulting to this
  worker's scratch folder.
* `gobuild.sh TREE NAME` -- D1894's Go probe (data/d1894/gpeak.go).
* `run.sh LABEL HOST FORM INPUT` -- D1914's run.sh (D1901's): one render, the
  PDF streamed into data/d1894/pdfsum.py through a FIFO, RSS stops 12 GB whole
  / 20 GB windowed (none reached).
* `queue.sh` -- D1901's queue with a 10 GiB disk floor; `queue-run.txt` is the
  queue as it ran (the second `run l100000-auto rust win` line was the
  error-printing rerun, stopped), `queue2.txt` the 151,503-page reruns under
  `NOME_LIMIT_PAGES=1000000`; `queue.log` both logs.
* `rprobe-err.rs` -- rprobe.rs printing the render's error (D1895's prints only
  `ok=`); the 151,503-page Rust row is this binary, otherwise identical.
* `builddiag.sh` -- build.sh with an `eprintln!` of `pl-reason`, `pl-phase`,
  `pl-known`, `pl-kind` at every `eager_decline` return: the declared form's
  decline (§19.3).
* `measurements.txt` -- one line a run, the mark and sample lines under it.
  `x-limit-` lines are the first 151,503-page attempts, refused by the default
  `pages` limit (100,000) at 100,053 pages; not in the table.
* `table.py measurements.txt` -- the §19.1 table.
