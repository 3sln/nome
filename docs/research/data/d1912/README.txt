D1912/D1913 (EW10, the cascade a batch of elements at a time; the footnote
pseudo-elements' matches kept only where a footnote can be): probes and
measurements.

measurements.txt -- the runs, one at a time, main ae1813cca ("main") against
this tree ("new"), on a loaded machine (instructions are the comparable
figure; peaks are the allocator's and the sampler's, not the clock's):
  l2000   the 2,000-page ledger (bench/stress/financial.py --pages 2000,
          1,977 pages); l10000 the same at 10,000 (10,724 pages).
  book96  kin/scripts/benchbook.py 96 (the census refuses it).
  -loop   EW5's window loop forced (NOME_PROBE_LOOP=1: EwLoopRenderTo /
          ew_loop_render_to); otherwise the whole render
          (eager-window-pages 1,000,000).

build.sh   -- builds rpeak-TAG (rprobe.rs + D1758's peakphase.rs + D1895's
              sampler2.rs, patched by patch.py with marks and an arena line
              around the first cascade) and gpeak-TAG (D1897's gpeak.go)
              from tree R.
patch.py   -- the marks: "mark cascade-begin/-end" (the heap peak of the
              phase before), "inv cascade-end" (the capacities of the
              working arenas still held, the batch stat: batches, the most
              cells a batch's working arenas held, footnote rows dropped).
run1.sh    -- one run under /usr/bin/time -l, the PDF's SHA-256 kept.
ident.py   -- the driver's render stage under NOME_CASCADE_BATCH 2^30,
              unset (4,096), 7 and 1: every arm the same bytes a document.
