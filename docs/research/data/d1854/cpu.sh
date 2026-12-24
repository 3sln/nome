#!/bin/sh
# cpu.sh HOST INPUT PAIRS: interleaved render CPU (user+sys, /usr/bin/time), base and new drivers,
# alternating which goes first; INPUT "small" is the 40 small docs, one process each, summed.
S=${D1854_SCRATCH:?}; R=${NOME_REPO:?}
h=$1; n=$2; p=$3
export NOME_RENDER_LAZY=1 NOME_LIMIT_STAGE_MS=7200000
one() {
  if [ "$2" = small ]; then set -- "$1" $S/small/*.html; else set -- "$1" $S/in/$2.html; fi
  d=$1; shift; t=0
  for f in "$@"; do
    c=$(/usr/bin/time -p sh -c 'exec "$0" --stage=render --base=file:///book/ --root="$1" "$2" > /dev/null 2> /dev/null' $S/$d/driver-$h $R/test "$f" 2>&1 | awk '/^user|^sys/ {s += $2} END {print s}')
    t=$(echo "$t + $c" | bc)
  done
  echo $t
}
i=0
while [ $i -lt $p ]; do
  if [ $((i % 2)) -eq 0 ]; then a=$(one base $n); b=$(one new $n); else b=$(one new $n); a=$(one base $n); fi
  echo "$h $n pair $i base $a new $b"
  i=$((i+1))
done
