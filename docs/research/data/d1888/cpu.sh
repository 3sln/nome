#!/bin/sh
# cpu2.sh HOST INPUT PAIRS A B: interleaved render CPU (user+sys) and retired instructions
# (/usr/bin/time -l), arms A and B alternating which goes first.
S=/private/tmp/claude-501/s/268018980778/scratchpad/d1888
h=$1; n=$2; p=$3; A=$4; B=$5
export NOME_RENDER_LAZY=1 NOME_LIMIT_STAGE_MS=7200000 NOME_SETTING_EAGER_WINDOW_PAGES=1000000
one() {
  /usr/bin/time -lp $S/$1/driver-$h --stage=render $S/in/$n.html 2>&1 >/dev/null |
    awk '/^user|^sys/ {s += $2} /instructions retired/ {i = $1} END {printf "%.2f %.3fG", s, i/1e9}'
}
i=0
while [ $i -lt $p ]; do
  if [ $((i % 2)) -eq 0 ]; then a=$(one $A); b=$(one $B); else b=$(one $B); a=$(one $A); fi
  echo "$h $n pair $i $A $a $B $b"
  i=$((i+1))
done
