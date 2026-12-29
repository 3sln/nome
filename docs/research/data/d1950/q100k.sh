#!/bin/bash
S=${S:-/private/tmp/claude-501/s/268018980778/scratchpad/d1950}; export S; cd "${REPO:?the nome tree}"
python3 bench/stress/financial.py --pages 100000 --widths declared -o $S/in/a100000.html 2> $S/gen100k.err
[ "$(df -g / | tail -1 | awk '{print $4}')" -ge 10 ] || { echo "disk floor" >> $S/queue.log; exit 1; }
NOME_LIMIT_PAGES=1000000 $S/probe.sh a100000 rust win $S/in/a100000.html >> $S/queue.log 2>&1
rm -f $S/in/a100000.html; echo q100k-done >> $S/queue.log
