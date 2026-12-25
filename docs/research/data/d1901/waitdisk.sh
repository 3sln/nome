#!/bin/bash
# D1901 (D1894's): wait (bounded, 3 h) for / to have >= 8 GiB free, then run the queue.
for i in $(seq 1 180); do
  free=$(df -k / | awk 'NR==2{print int($4/1048576)}')
  [ "$free" -ge 8 ] && { echo "$(date +%H:%M) disk ${free} GiB: start" >> $S/queue.log; exec $S/src/queue.sh; }
  [ -f $S/stop ] && exit 0
  sleep 60
done
echo "gave up waiting for disk" >> $S/queue.log
