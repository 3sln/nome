#!/bin/sh
# q-rest.sh: D1775's queue -- base and new interleaved for the rest,
# the two largest inputs new only (their base is D1759's run of the same table path),
# small documents, the Go phase harness at 1,977 pages.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1774
out=$S/q-all.txt
$S/bin/queue2.sh $out single2000:rust,go dsd2000:rust split2000:rust book24:rust,go book96:rust,go single5000:rust dsd5000:rust split5000:rust single10000:rust dsd10000:rust
for spec in split10000 single20000; do
  free=$(df -g / | awk 'NR==2{print $4}')
  if [ "$free" -lt 12 ]; then echo "STOP disk $free GB before $spec" >> $out; break; fi
  $S/bin/mem2.sh "$spec rust new" $S/bin/peak-new $S/in/$spec.html $S/m-big.txt >> $out
  rm -f $S/m-big.txt
done
$S/bin/small.sh >> $out 2>&1
for a in base new; do
  GOGC=10 NOME_RENDER_LAZY=1 $S/bin/heap-$a $S/in/single2000.html $S/h-$a.pdf $S/h-$a > $S/phases-$a.txt 2>&1
  echo "go phases $a rc=$? sha=$(shasum $S/h-$a.pdf | cut -c1-12)" >> $out
  rm -f $S/h-$a.pdf $S/h-$a.*.pprof
done
echo ALL-DONE >> $out
