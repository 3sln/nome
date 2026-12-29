#!/bin/bash
# D1950: the 10,000-page declared ledger -- the decline probe before/after, then D1942's run.sh measurement after.
S=${S:-/private/tmp/claude-501/s/268018980778/scratchpad/d1950}; export S
cd $S
floor() { [ "$(df -g / | tail -1 | awk '{print $4}')" -ge 10 ] || { echo "disk under 10 GiB, stop" >> $S/queue.log; exit 1; }; }
floor; $S/probe.sh b10000 rust win $S/in/b10000.html >> $S/queue.log 2>&1
floor; $S/probe.sh a10000 rust win $S/in/a10000.html >> $S/queue.log 2>&1
floor; $S/probe.sh a10000 go win $S/in/a10000.html >> $S/queue.log 2>&1
for r in "rust win" "rust whole" "go win" "go whole"; do floor; RBIN=rdiag GBIN=gdiag ./run.sh l10000-declared $r $S/in/a10000.html; echo "done $r" >> $S/queue.log; done
echo queue-done >> $S/queue.log
