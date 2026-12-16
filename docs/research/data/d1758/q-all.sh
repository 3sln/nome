#!/bin/sh
# q-all.sh: D1759's measurement queue, base and new interleaved (queue2.sh), then the
# new-only large runs, then books, small documents and the Go phase harness.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1758
out=$S/q-all.txt
ln -sf $S/bin/inv-base $S/bin/peak-base
ln -sf $S/bin/inv-new $S/bin/peak-new
$S/bin/queue2.sh $out single2000:rust,go dsd2000:rust split2000:rust book24:rust,go book96:rust,go single5000:rust dsd5000:rust split5000:rust single10000:rust dsd10000:rust
for spec in split10000 single20000; do
  free=$(df -g / | awk 'NR==2{print $4}')
  if [ "$free" -lt 12 ]; then echo "STOP disk $free GB before $spec" >> $out; break; fi
  $S/bin/mem2.sh "$spec rust new" $S/bin/peak-new $S/in/$spec.html $S/m-big.txt >> $out
  rm -f $S/m-big.txt
done
$S/bin/small.sh >> $out 2>&1
echo ALL-DONE >> $out
