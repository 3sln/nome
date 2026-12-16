#!/bin/sh
# runmut.sh NAME...: each mutant applied to kin, emitted (stamp deleted, confirmed in gen/go), the oracle
# Go driver built, kin and gen restored by git checkout; then the driver over split.html (plain, tagged)
# and the sample list. One line a mutant: RED (with the first oracle panic) or SURVIVED.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1768
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a13e8d70c7f6e2e1a
export GOCACHE=$R/.cache/go-build
cd "$R"
for name in "$@"; do
  python3 "$S/mutants.py" apply "$name" > /dev/null || { echo "$name APPLY-FAILED"; continue; }
  rm -f .emit-stamp
  kin/scripts/cap 600 kin/scripts/emit > "$S/mut-$name.emit" 2>&1
  changed=$(git diff --stat -- gen/go | tail -1)
  kin/scripts/cap 300 "$S/buildgo.sh" "$R" "$S/mut-$name" 1 > "$S/mut-$name.build" 2>&1
  built=$?
  git checkout -- kin gen
  rm -f .emit-stamp
  if [ $built != 0 ]; then echo "$name BUILD-FAILED ($changed)"; continue; fi
  hit=""
  for x in "" "--setting=pdf-ua=yes"; do
    kin/scripts/cap 300 "$S/mut-$name" --base=https://example.org/d/ --root="$R/test" --stage=render $x "$S/split.html" > /dev/null 2> "$S/mut-$name.err"
    m=$(grep -a -m1 'D176[89] oracle' "$S/mut-$name.err" | cut -c1-140)
    [ -n "$m" ] && [ -z "$hit" ] && hit="split.html$x: $m"
  done
  n=0
  while read -r f; do
    [ -n "$hit" ] && break
    kin/scripts/cap 300 "$S/mut-$name" --base=https://example.org/d/ --root="$R/test" --stage=render "$R/$f" > /dev/null 2> "$S/mut-$name.err"
    n=$((n+1))
    m=$(grep -a -m1 'D176[89] oracle' "$S/mut-$name.err" | cut -c1-140)
    [ -n "$m" ] && hit="$f (after $n sample inputs): $m"
  done < "$S/sample.txt"
  if [ -n "$hit" ]; then echo "$name RED [$changed] $hit"; else echo "$name SURVIVED [$changed]"; fi
  rm -f "$S/mut-$name" "$S/mut-$name.err"
done
echo MUT-DONE
