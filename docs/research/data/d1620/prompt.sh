#!/bin/sh
# D1620 promptness: the default work budget against a linear table and the
# same table with a height of its own (every page measures every row).
cd "$(dirname "$0")"
M=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a8af19933e0913499/bench/stress/measure.sh
L="--limit nodes=4000000 --limit stage-ms=100000000"
for f in sep-s2000 h-s2000 sep-s20000 h-s20000; do
  sh $M $f-default o.pdf ./nome-after stress/$f.html -o o.pdf $L 2>&1 | tail -2
done
sh $M h-s2000-nobudget o.pdf ./nome-after stress/h-s2000.html -o o.pdf $L --limit work=1000000 2>&1 | tail -2
sh $M h-s20000-work32 o.pdf ./nome-after stress/h-s20000.html -o o.pdf $L --limit work=32 2>&1 | tail -2
echo DONE
