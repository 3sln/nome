#!/bin/bash
M=/private/tmp/claude-501/s/268018980778/scratchpad/d2011/meas
cd $M
while read label bin in; do
  [ -z "$label" ] && continue
  echo "$(date +%T) start $label" >> $M/queue.log
  bash $M/run.sh $label $M/bin/$bin $M/$in
  echo "$(date +%T) done $label" >> $M/queue.log
done <<'Q'
sd2k-rust-new r-new sd2k.html
l2k-rust-new r-new l2k.html
sd2k-rust-main r-main sd2k.html
sd2k-go-new g-new sd2k.html
s50k-rust-new r-new s50k.html
l50k-rust-new r-new l50k.html
s50k-go-new g-new s50k.html
l50k-go-new g-new l50k.html
Q
echo "$(date +%T) queue end" >> $M/queue.log
