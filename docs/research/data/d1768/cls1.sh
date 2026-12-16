#!/bin/sh
# cls1.sh INPUT: one input's page classes through probe-oracle ($EXTRA settings).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1768
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a13e8d70c7f6e2e1a
"$R/kin/scripts/cap" 300 "$S/probe-oracle" --base=https://example.org/d/ --root="$R/test" --stage=render $EXTRA "$R/$1" 2>&1 >/dev/null |
  awk -v f="$1" '/^D1768probe split/{ if ($4>0) m++; else z++; if ($5==1) o++; if ($6>0) h++ } /^D1768probe refused/{ r++ } /D176[89] oracle/{ p++ } END { printf "%s margin=%d nomargin=%d refused=%d open=%d held=%d panics=%d\n", f, m, z, r, o, h, p }'
