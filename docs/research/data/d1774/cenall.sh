#!/bin/sh
# cenall.sh DRIVER LIST OUTDIR: census lines of every input in LIST into OUTDIR/<n>.txt
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1774
d=$1; list=$2; out=$3
mkdir -p "$out"
n=0
while read -r f; do
  n=$((n+1))
  NOME_RENDER_LAZY=1 "$S/bin/cap" 120 "$d" --stage=render "$f" 2> "$out/$n.err" > /dev/null
  echo "$n $? $f" >> "$out/index.txt"
  grep -a '^census ' "$out/$n.err" > "$out/$n.txt"
  rm -f "$out/$n.err"
done < "$list"
echo DONE >> "$out/index.txt"
