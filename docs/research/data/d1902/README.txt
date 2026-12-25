D1902 (held pages for counter(pages)) measurements, one at a time, on this
machine (loaded, load 16-52, and D1901's stress runs overlapped some rows:
instructions are the comparable figure, CPU seconds are not).

measurements.txt -- one line a run (run.sh, D1897's with the probe binary's
TAG): l2k = bench/stress/financial.py --pages 2000 (1,977 pages), l10k =
--pages 10000 (10,724 pages), automatic widths. "-main" = main 5dc087cd3
(the count pass), "-new" = this change (held pages). win = the production
route (EW2's byte route for a ledger), loop = EW5's loop forced
(NOME_PROBE_LOOP=1). The probes are D1897's gpeak.go and rpeak.rs
(docs/research/data/d1897), built by build2.sh (D1897's build.sh without the
emit, binaries suffixed by TAG) over each tree; q.sh runs queue.txt.
