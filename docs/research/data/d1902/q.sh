#!/bin/bash
# D1902 measurements, one at a time: TAG LABEL HOST FORM INPUT a line.
S=/private/tmp/claude-501/s/268018980778/scratchpad/d1902/meas; export S
while read tag label host form in; do
  [ -f $S/stop ] && break
  free=$(df -k / | awk 'NR==2{print int($4/1048576)}')
  [ "$free" -lt 8 ] && { echo "disk $free GiB: stop" >> $S/queue.log; break; }
  TAG=$tag $S/src/run.sh $label $host $form $S/in/$in
  echo "$(date +%H:%M:%S) done $tag $label $host $form" >> $S/queue.log
done < $S/queue.txt
echo end >> $S/queue.log
