#!/bin/sh
# buildheap2.sh ARM: the D1715 Go phase harness (data/d1715/heapmain.go, marks.py) over
# ARM's driver build tree (its gen/go and host/go copies) into bin/heap-ARM.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1750
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-aaa04f71ad93b34d3
a=$1; T=$S/heap-$a.src
rm -rf "$T"; cp -R "$S/$a/build/build/go" "$T"
rm -f "$T"/*.go
cp "$R/docs/research/data/d1715/heapmain.go" "$T/main.go"
python3 "$R/docs/research/data/d1715/marks.py" "$T" || exit 1
(cd "$T" && GOCACHE=$R/.cache/go-build go build -o "$S/bin/heap-$a" . 2> "$T.log") || { tail -5 "$T.log"; exit 1; }
rm -rf "$T" "$T.log"; echo built heap-$a
