#!/bin/sh
# seeds.sh OUT seed... : every seed through drv-main and drv-72, four hosts, CPU user+sys and md5
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1771
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ab047e3e13c9248a0
out=$1; shift
export NOME_LIMIT_PAGES=2000 NOME_LIMIT_STAGE_MS=3000000
for k in "$@"; do
  f=$S/seeds/s$k.html
  [ -f $f ] || python3 $R/bench/stress/measureflexgrid.py $k 60 $f
  for d in drv-main drv-72; do
    for h in driver-go driver-rust driver-csharp render-java; do
      /usr/bin/time -p $S/$d/$h --base=https://example.org/d/ --root=$R/test --stage=render $f > $S/seeds/o.out 2> $S/seeds/o.err
      rc=$?
      t=$(awk '/^user/{u=$2} /^sys/{s=$2} END{printf "%.2f", u+s}' $S/seeds/o.err)
      m=$(md5 -q $S/seeds/o.out | cut -c1-12)
      echo "seed $k $d $h rc=$rc cpu=$t md5=$m" >> $out
    done
  done
done
echo done >> $out
