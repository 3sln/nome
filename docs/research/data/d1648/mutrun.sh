#!/bin/bash
# bake each mutant, run the local engine filtered to D164 and B10 tables, restore.
W=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-aa38530d1abc6e0c3
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1648
cd $W
export GOCACHE=$W/.cache/go-build
mkdir -p $S/mut
echo "d1648 mutants $$" > .mutation-lock
cur=""
restore() {
  if [ -n "$cur" ]; then python3 $S/mutate.py restore $cur; cur=""; fi
  kin/scripts/emit > /dev/null 2>&1
  rm -f $W/.mutation-lock
}
trap restore EXIT
for m in "$@"; do
  python3 $S/mutate.py apply $m || exit 1
  cur=$m
  kin/scripts/emit > $S/mut/$m.emit 2>&1 || { echo "emit failed $m"; tail -5 $S/mut/$m.emit; exit 1; }
  kin/scripts/cap 900 bb engine "D164" > $S/mut/$m.txt 2>&1; echo "rc=$?" >> $S/mut/$m.txt
  kin/scripts/cap 900 bb engine "B10 tables" >> $S/mut/$m.txt 2>&1; echo "rc=$?" >> $S/mut/$m.txt
  python3 $S/mutate.py restore $m; cur=""
  echo "$m $(grep -c '^rc=1' $S/mut/$m.txt) red-runs $(grep -E 'engine:' $S/mut/$m.txt | tr '\n' ' ')"
done
