#!/bin/sh
# ident.sh: base vs new driver integer streams (Rust and Go) on the 40 small docs and both books.
S=${D1854_SCRATCH:?}; R=${NOME_REPO:?}
n=0; d=0
for f in $S/small/*.html $S/in/book24.html $S/in/book96.html; do
  for h in go rust; do
    a=$(NOME_RENDER_LAZY=1 $S/base/driver-$h --stage=render --base=file:///book/ --root=$R/test $f 2>/dev/null | shasum | cut -c1-16)
    b=$(NOME_RENDER_LAZY=1 $S/new/driver-$h --stage=render --base=file:///book/ --root=$R/test $f 2>/dev/null | shasum | cut -c1-16)
    n=$((n+1)); if [ "$a" != "$b" ]; then d=$((d+1)); echo "DIFF $h $f $a $b"; fi
  done
done
echo "compared $n, differ $d"
