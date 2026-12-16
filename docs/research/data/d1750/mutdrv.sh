#!/bin/sh
# mutdrv.sh NAME FILE PERL INPUT...: the new Go driver with one generated file patched
# (FILE relative to the Go tree, PERL a substitution that must mark MUTMARK), each INPUT
# rendered by it and by the unpatched new driver; prints same/DIFF/panic per input.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1750
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-aaa04f71ad93b34d3
export GOCACHE=$R/.cache/go-build
n=$1; f=$2; m=$3; shift 3
T=$S/mu-$n
rm -rf "$T"; cp -R "$S/new/build/build/go" "$T"
perl -0pi -e "$m" "$T/$f"
echo "$n marks=$(grep -c MUTMARK "$T/$f")"
(cd "$T" && go build -o "$T.bin" . 2> "$T.log") || { echo "$n BUILD FAILED"; tail -5 "$T.log"; rm -rf "$T" "$T.log"; exit 1; }
rm -rf "$T" "$T.log"
for i in "$@"; do
  NOME_RENDER_LAZY=1 "$S/new/build/driver-go" --stage=render "$i" > "$S/mu-$n.a" 2>/dev/null
  NOME_RENDER_LAZY=1 "$T.bin" --stage=render "$i" > "$S/mu-$n.b" 2> "$S/mu-$n.e"; rc=$?
  if [ $rc -ne 0 ]; then echo "  RED (rc=$rc) $(basename $i): $(grep -a -m1 -i 'panic\|oracle' $S/mu-$n.e | cut -c1-120)";
  elif cmp -s "$S/mu-$n.a" "$S/mu-$n.b"; then echo "  same $(basename $i)"; else echo "  RED (bytes) $(basename $i)"; fi
done
rm -f "$T.bin" "$S/mu-$n.a" "$S/mu-$n.b" "$S/mu-$n.e"
