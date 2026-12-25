# D1895 / D1896 probe data

The financial ledger (`bench/stress/financial.py --pages 2000` = 1,977 pages,
`--pages 10000` = 10,724) on the default eager route (windowed), Rust, one
render a process, the PDF streamed through a FIFO into D1894's `pdfsum.py`.

* `build.sh TREE NAME` -- D1876's probe (`rprobe.rs` = D1894's `rpeak.rs`
  with a sampler started) over a tree's gen/ and host/, with a sampler line
  after every window (`sed` on the copied host). `PEAK=` swaps the counting
  allocator (D1758's `peakphase.rs`, or `peakhist.rs`: the same with a count
  and bytes of the allocations of 32 KiB to 8 MiB by alignment), `SAMPLER=` the sampler: `sampler.rs` (RSS, footprint, reusable,
  malloc zone statistics; base and recycler runs), `sampler2.rs` (heap live
  plus `port::mapped_bytes`, sampled every 5-20 ms for their joint peak;
  D1895 runs).
* `m.sh LABEL BIN INPUT [ENV=V...]` -- one line of `measurements.txt`:
  SHA-256, pages, CPU (user+sys), the heap's peak (`live_MiB`), the mapped
  arenas' peak and the joint peak (D1895 only), maximum RSS, peak footprint
  and instructions from `/usr/bin/time -l`.
* `buildlim.sh TREE NAME` -- `kin/scripts/limits`' Rust harness, for the
  `window-rss` row's sizing (fixed tree and a tree whose `mapped_arenas`
  never maps).

Rows: `base` = main (02c630786); `mag1`, `nomedium`, `medmag1`, `medeff` =
main under libmalloc's `MallocMaxMagazines=1`, `MallocMediumZone=0`,
`MallocMaxMediumMagazines=1`, `MallocMediumSpaceEfficient=1`; `new1`,
`stat1`-`stat7` = size-class recyclers tried and dropped (live heap up to
1,126 MiB, RSS not lowered); `map1`, `map2k`, `map10k` = D1895.
