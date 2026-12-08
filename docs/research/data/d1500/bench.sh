#!/bin/sh
# bench.sh <workload> <rounds> <out>: base / mid (D1500 only) / after
# threads.rs at 1,2,4,8 interleaved round by round, then stages.rs (no
# executor, the serial default) interleaved.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1500
w=$1; rounds=$2; out=$3
: > $out
r=0
while [ $r -lt $rounds ]; do
  for v in base mid after; do
    $S/$v-threads $S/wl/$w/doc0.html $S/wl/$w 1 1,2,4,8 | sed "s/^/variant $v /" >> $out
    $S/$v-stages $S/wl/$w/doc0.html $S/wl/$w 1 2>&1 | grep '^rep' | sed "s/^/variant $v serial /" >> $out
  done
  r=$((r+1))
done
echo done >> $out
