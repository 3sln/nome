#!/bin/sh
# mut1.sh NAME FILE PERL INPUT...: one Go oracle-driver mutant over inputs (lazy path).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1743
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a983839effd545cc1
export GOCACHE=$R/.cache/go-build
name=$1; f=$2; m=$3; shift 3
MUTF=$f MUT=$m "$R/kin/scripts/cap" 300 sh "$S/bin/buildmut.sh" "$R" "$S/bin/mut-$name" > "$S/bin/mut-$name.build" 2>&1
for i in "$@"; do
  NOME_RENDER_LAZY=1 "$R/kin/scripts/cap" 300 "$S/bin/mut-$name" --stage=render "$i" > "$S/bin/mut-out.txt" 2> "$S/bin/mut-err.txt"
  rc=$?
  echo "$name $(basename "$i") rc=$rc sha=$(shasum "$S/bin/mut-out.txt" | cut -c1-12) $(grep -a -m1 'D17[0-9][0-9]\|panic:' "$S/bin/mut-err.txt" | cut -c1-120) marks=$(head -1 "$S/bin/mut-$name.build")"
done
rm -f "$S/bin/mut-$name" "$S/bin/mut-out.txt"
