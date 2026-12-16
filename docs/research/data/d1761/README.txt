D1761 spike probes (throwaway; not product code). Rebuild: copy gen/go + host/go + kin/scripts/driver.go
into a scratch module as kin/scripts/driver does, run patch.py on it, copy emitprobe.go to
emitloop/d1761probe.go, heldprefix.go to deflate/d1761.go, arenaprobe.go to nome/d1761probe.go, go build.
Run: D1761_PROBE=out.txt NOME_RENDER_LAZY=1 driver --stage=render single2000.html
(financial.py --pages 2000: 1,977 pages). D1761_NOPAGES=1 skips the per-page probe (arenas + heap profiles only).
pages-single2000.txt: one line a page (tape cells, margin-suffix cells, operator bytes whole/body/margin,
prefix/concat checks, zlib sizes whole/body, held-prefix bytes, cut tail, heldsame = the stitched stream
equals dz-zlib of the whole, timings in microseconds). Both runs' PDFs: the same bytes (sha 3803f3cde494).
