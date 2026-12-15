#!/bin/sh
# sweep.sh REPO DRIVER OUT [LAZY]: the oracle driver over every tracked test input;
# one line an input: name rc and the window plan summary, or the panic.
R=$1; D=$2; O=$3; L=${4:-1}
cd "$R"
: > "$O"
for f in $(git ls-files 'test/*.html' 'test/**/*.html'); do
  err=$(NOME_RENDER_LAZY=$L PW_REPORT=1 kin/scripts/cap 180 "$D" --base=https://example.org/d/ --root="$R/test" --stage=render "$f" 2>&1 >/dev/null)
  rc=$?
  pw=$(printf '%s\n' "$err" | grep -a '^pw ' | tail -1)
  pn=$(printf '%s\n' "$err" | grep -a 'oracle\|panic' | head -1 | cut -c1-200)
  echo "$f rc=$rc $pw $pn" >> "$O"
done
echo done >> "$O"
