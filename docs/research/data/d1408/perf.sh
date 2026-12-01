#!/bin/sh
D=$(cd "$(dirname "$0")" && pwd); R=$(cd "$D/../.." && pwd)
mkdir -p $D/perfin
for i in $(seq 0 59); do python3 $R/bench/path10x/smalldoc.py $i > $D/perfin/s$i.html; done
python3 $R/kin/scripts/benchbook.py 12 > $D/perfin/book12.html
one() { { /usr/bin/time -l "$D/$1/driver-go" --stage=render --base=https://example.org/d/ --root=$R/test "$2" > /dev/null; } 2>&1 | awk '/instructions retired/{print $1}'; }
for r in 1 2 3 4 5; do for arm in before after; do
  si=0
  for i in $(seq 0 59); do n=$(one $arm $D/perfin/s$i.html); si=$((si+n)); done
  bi=$(one $arm $D/perfin/book12.html)
  echo "round $r $arm small $si book12 $bi"
done; done
echo DONE
