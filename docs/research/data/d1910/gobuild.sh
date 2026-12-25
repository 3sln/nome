#!/bin/sh
# D1910: D1894's Go probe (gpeak.go) over a tree's gen/ and host/. gobuild.sh TREE OUTNAME
set -e
S=/private/tmp/claude-501/s/268018980778/scratchpad/d1910; R=$1; out=$2
W=$S/gowork; rm -rf "$W"; mkdir -p "$W/go"
cd "$R"
for m in $(ls gen/go); do mkdir -p "$W/go/$m"; cp "gen/go/$m/$m.go" "$W/go/$m/"; done
for h in host/go/*/; do m=$(basename "$h"); mkdir -p "$W/go/$m"; cp -R "$h". "$W/go/$m/"; done
printf 'module nome\n\ngo 1.21\n' > "$W/go/go.mod"
mkdir -p "$W/go/gpeak"; cp "$S/src/gpeak.go" "$W/go/gpeak/main.go"
(cd "$W/go" && GOCACHE=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-aa498f008fe2f5061/.cache/go-build go build -o "$S/bin/$out" ./gpeak)
rm -rf "$W"; echo built
