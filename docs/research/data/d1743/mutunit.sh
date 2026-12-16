#!/bin/sh
# mutunit.sh NAME FILE PERL: textcachetest's Go laws over gen/go with one generated file patched.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1743
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a983839effd545cc1
export GOCACHE=$R/.cache/go-build
n=$1; f=$2; m=$3; T=$S/mu-$n
rm -rf "$T"; mkdir -p "$T"
for d in $(ls "$R/gen/go"); do mkdir -p "$T/$d"; cp "$R/gen/go/$d/$d.go" "$T/$d/"; done
mkdir -p "$T/port"; cp "$R"/host/go/port/*.go "$T/port/"
printf 'module nome\n\ngo 1.21\n' > "$T/go.mod"
mv "$T/textcachetest/textcachetest.go" "$T/textcachetest/textcachetest_test.go"
perl -0pi -e "$m" "$T/$f"
echo "$n marks=$(grep -c MUTMARK "$T/$f")"
(cd "$T" && go test ./textcachetest 2>&1 | grep -E '^(--- FAIL|ok|FAIL)' | head -5)
rm -rf "$T"
