#!/bin/sh
# D1977 step queue: the step probe before (fresh memo a range) and after, whole and windowed.
cd /private/tmp/claude-501/s/268018980778/scratchpad/d1977/meas
for p in 2000 10000; do for f in win whole; do for b in before after; do
  if [ $f = whole ]; then wp=1000000; else wp=128; fi
  [ $p = 2000 ] && [ $f = whole ] && continue
  NOME_SETTING_EAGER_WINDOW_PAGES=$wp GOGC=50 /usr/bin/time -l ./bin/gstep-$b in/d$p.html /dev/null > /dev/null 2> t-step-$p-$f-$b.err
  awk -v l="d$p $f $b" '/memo-steps/{s+=$2; e+=$4; c++; if($2>m)m=$2} END{print l, "cascades", c, "steps", s, "els", e, "max-steps", m}' t-step-$p-$f-$b.err >> steps.txt
  grep -a "sha256\|instructions retired\|user" t-step-$p-$f-$b.err | tr '\n' ' ' >> steps.txt; echo >> steps.txt
done; done; done
echo done >> steps.txt
