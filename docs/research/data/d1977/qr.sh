#!/bin/sh
# D1977 Rust queue: main (rbase) against D1977 (rafter), interleaved, one render at a time.
S=/private/tmp/claude-501/s/268018980778/scratchpad/d1977/meas; export S
for spec in "2000 whole" "10000 whole" "2000 whole" "10000 win" "50000 win"; do set -- $spec
  for b in base after; do RBIN=r$b bash $S/run.sh $b-d$1 rust $2 $S/in/d$1.html; done; done
echo "rust done $(date +%T)" >> $S/queue-run.txt
