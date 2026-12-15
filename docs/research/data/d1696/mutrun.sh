#!/bin/bash
# mutrun.sh m1 m2 ...: each mutant baked in, `bb engine D169` run, restored (the work committed first).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1696
W=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ace7140eb2e88b4df
cd $W
export GOCACHE=$W/.cache/go-build
echo $$ > .mutation-lock
trap 'python3 $S/mutate.py restore x; rm -f .mutation-lock' EXIT
for m in "$@"; do
  python3 $S/mutate.py apply $m || { echo "$m APPLY-FAILED"; continue; }
  kin/scripts/cap 900 bb engine "${F:-D169}" -v > $S/mut-$m.txt 2>&1
  echo "$m $(grep 'engine:' $S/mut-$m.txt) $(grep -c 'got ' $S/mut-$m.txt) rows differ"
  python3 $S/mutate.py restore $m
done
