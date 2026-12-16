#!/bin/sh
# x1756.sh BASE OVERLAYREF OUTDIR : BASE's tree with D1754's kin files from OVERLAYREF, emitted
set -e
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ab047e3e13c9248a0
base=$1; ov=$2; X=$3
rm -rf $X; mkdir -p $X
cd $R
git archive $base bb.edn kin host gen test/fuzz | tar -x -C $X
for f in kin/blocklayout.kin kin/round.kin kin/roundtest.kin; do git show $ov:$f > $X/$f; done
git show $ov:test/fuzz/crashers/Render-row-finished-item.bin > $X/rf.bin
cd $X
kin/scripts/emit > emit.txt 2>&1
echo emitted
