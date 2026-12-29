#!/bin/bash
# D1942 (D1901's, D1894's) sequential queue: one job a line of $S/queue.txt, read as it is reached (append to extend).
#   gen PAGES WIDTHS   -> $S/in/lPAGES-WIDTHS.html (bench/stress/financial.py)
#   run LABEL HOST FORM INPUT (run.sh)
#   del FILE
# Stops before a run when / has under 10 GiB free, or when $S/stop exists.
S=${S:?}; R=${R:?}; n=0
while :; do
  n=$((n+1)); line=$(sed -n "${n}p" $S/queue.txt)
  [ -z "$line" ] && break
  [ -f $S/stop ] && { echo "stopped at $n" >> $S/queue.log; break; }
  set -- $line
  case $1 in
    gen) python3 $R/bench/stress/financial.py --pages $2 --widths $3 -o $S/in/l$2-$3.html ;;
    del) rm -f "$2" ;;
    run)
      free=$(df -k / | awk 'NR==2{print int($4/1048576)}')
      if [ "$free" -lt 10 ]; then echo "disk ${free} GiB free at job $n: stop" >> $S/queue.log; break; fi
      $S/src/run.sh $2 $3 $4 $5 ;;
  esac
  echo "$(date +%H:%M:%S) job $n done: $line" >> $S/queue.log
done
echo "queue end at $n" >> $S/queue.log
