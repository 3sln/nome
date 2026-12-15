#!/bin/bash
# mutrun.sh m1 m2 ...: each mutant baked in, `bb engine D168` run, restored.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1686
W=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-afced94a3f486b9e4
cd $W
export GOCACHE=$W/.cache/go-build
echo $$ > .mutation-lock
trap 'python3 $S/mutate.py restore x; rm -f .mutation-lock' EXIT
for m in "$@"; do
  python3 $S/mutate.py apply $m || { echo "$m APPLY-FAILED"; continue; }
  kin/scripts/cap 900 bb engine "${F:-D168}" -v > $S/mut-$m.txt 2>&1
  echo "$m $(grep 'engine:' $S/mut-$m.txt) $(grep -c 'got ' $S/mut-$m.txt) rows differ"
  python3 $S/mutate.py restore $m
done
