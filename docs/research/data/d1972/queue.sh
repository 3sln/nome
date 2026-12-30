#!/bin/sh
# D1972 queue: the declared ledger (a = this tree's financial.py, b = main's) at 200 / 2,000 / 10,000 pages,
# windowed (128-page windows) and whole, Rust and Go, one render at a time.
S=/private/tmp/claude-501/s/268018980778/scratchpad/d1972/meas; export S
for p in 10000 200 2000; do
  for h in rust go; do
    for f in win whole; do
      echo "start a$p $h $f $(date +%T)" >> $S/queue-run.txt
      bash $S/run.sh a$p $h $f $S/in/a$p.html
    done
  done


done
echo "done $(date +%T)" >> $S/queue-run.txt
