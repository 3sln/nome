#!/bin/bash
# D1962 queue: one render at a time (run.sh), 10 GiB disk floor.
export S=/private/tmp/claude-501/s/268018980778/scratchpad/d1962/meas
cd $S
while read label host form in; do
  [ -z "$label" ] && continue
  free=$(df -g / | awk 'NR==2{print $4}')
  if [ "$free" -lt 10 ]; then echo "stop: disk $free GiB" >> $S/queue.log; break; fi
  echo "$(date +%T) start $label $host $form" >> $S/queue.log
  bash $S/run.sh $label $host $form $S/$in
  echo "$(date +%T) done $label $host $form" >> $S/queue.log
done < $S/queue-run.txt
echo "$(date +%T) queue end" >> $S/queue.log
