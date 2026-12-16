#!/bin/sh
# small.sh: 40 small documents, base and new Rust drivers, three interleaved rounds; CPU and identity.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1750
cd $S
for r in 1 2 3; do
  for a in base new; do
    /usr/bin/time -p sh -c "for f in $S/in/small/*.html; do NOME_RENDER_LAZY=1 $S/$a/build/driver-rust --stage=render \$f > $S/sd-$a-\$(basename \$f).txt; done" 2> $S/sd-time.txt
    echo "r$r $a cpu=$(awk '/user|sys/{s+=$2} END{print s}' $S/sd-time.txt)"
  done
done
n=0
for f in $S/in/small/*.html; do b=$(basename $f); cmp -s sd-base-$b.txt sd-new-$b.txt || n=$((n+1)); done
echo "differ=$n"
rm -f sd-*.txt sd-time.txt
