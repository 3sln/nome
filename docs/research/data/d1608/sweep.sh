#!/bin/sh
# render every research fixture with base and cur, list those whose PDF bytes differ
W=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a0c8e8640e6e77374
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1608
out=$S/sweep.txt; : > $out
for fx in $W/docs/research/data/d1*/fixtures/*.html $S/fx/*.html; do
  d=$(dirname $fx)
  a=$($S/base/driver-go --stage=render --base=file://$d/ --root=$d $fx 2>&1 | cksum)
  b=$($S/cur/driver-go --stage=render --base=file://$d/ --root=$d $fx 2>&1 | cksum)
  [ "$a" = "$b" ] || echo "$fx" >> $out
done
wc -l $out
