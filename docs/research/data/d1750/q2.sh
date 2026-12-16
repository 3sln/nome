#!/bin/sh
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1750
out=$S/q2.txt
$S/bin/queue2.sh $out single10000:rust dsd10000:rust
free=$(df -g / | awk 'NR==2{print $4}')
if [ "$free" -ge 12 ]; then
  $S/bin/mem2.sh "single20000 rust new" $S/bin/peak-new $S/in/single20000.html $S/m-big.txt >> $out
  rm -f $S/m-big.txt
fi
for a in base new; do
  GOGC=10 NOME_RENDER_LAZY=1 $S/bin/heap-$a $S/in/single2000.html $S/h-$a.pdf $S/h-$a > $S/phases-$a.txt 2>&1
  shasum $S/h-$a.pdf | cut -c1-12 >> $S/phases-$a.txt
  rm -f $S/h-$a.pdf $S/h-$a.*.pprof
done
echo Q2-DONE >> $out
