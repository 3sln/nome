#!/bin/sh
# Run the fg-content probe over every tracked test input plus the stress inputs.
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a5d75d022276ada4f
D=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1702
out=$D/fgprobe.tsv
: > $out
cd $R
{ git ls-files 'test/*.html' 'test/**/*.html'; ls $D/in/*.html; } | sort -u | while read f; do
  d=$(dirname "$f")
  r=$("$R/kin/scripts/cap" 120 "$D/driver-fgprobe" --stage=render --base=https://example.org/d/ --root="$d" "$f" 2>&1 >/dev/null | grep FGPROBE | sort | uniq -c | tr '\n' ' ')
  printf '%s\t%s\n' "$f" "$r" >> $out
done
echo done >> $out
