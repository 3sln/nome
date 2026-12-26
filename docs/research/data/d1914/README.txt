# D1914 / D1915 probe data (docs/research/eager-windows-plan-2026-12.md §21)

Inputs: `bench/stress/financial.py --pages 10000 --widths auto` (10,724 pages,
60,236,071 bytes), `--pages 20000` (30,312 pages, 120,640,993 bytes),
`--pages 50000` (75,758 pages, 301,838,519 bytes).

* `build.sh TREE NAME` -- D1910's Rust probe (data/d1895/rprobe.rs +
  data/d1758/peakphase.rs + data/d1895/sampler2.rs) over a tree's gen/ and
  host/, phase marks in `render_eager`, a sampler line at each window start;
  with `TRACE=1` a `grow` line at every growth of a mapped arena of 32 MiB or
  more (old and new room, the cells kept, mapped bytes live and at most at
  the step): the trace of §21.1. `rtrace` is main b1c1a6dc0 traced,
  `rnew-trace` D1914's held store alone, `rnew2-trace` D1914 with the margin
  tape's single growths.
* `gobuild.sh TREE NAME` -- D1894's Go probe (data/d1894/gpeak.go);
  `gpeak-main` from a `git archive main` tree (b1c1a6dc0), `gpeak-new` D1914.
* `run.sh LABEL HOST FORM INPUT` -- D1910's run.sh (one render, the PDF
  streamed into pdfsum.py through a FIFO), keeping the grow lines.
* `queue.sh` -- the Go and 75,758-page runs, one after another.
* `measurements.txt` -- one line a run (`*-main` = main b1c1a6dc0, `*-new` =
  the held store alone, `*-new2` / `g*-new` = D1914), the mark, sample and
  grow lines under it.
* `inventory-summary.json` -- the remote four-host inventory, expect
  identical.
