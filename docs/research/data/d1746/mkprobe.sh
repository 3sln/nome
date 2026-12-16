#!/bin/bash
# mkprobe.sh outdir [main|work]: build probe binary against gen/go of the worktree (work) or main
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1746
W=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ac4d15abba0d16836
out=$1; which=${2:-work}
export GOCACHE=$W/.cache/go-build
work=$S/pw-$which
rm -rf $work; mkdir -p $work
cd $W
for m in $(ls gen/go); do mkdir -p $work/$m; cp gen/go/$m/$m.go $work/$m/; done
if [ "$which" = main ]; then
  for m in $(git diff --name-only main -- gen/go | cut -d/ -f3 | sort -u); do git show main:gen/go/$m/$m.go > $work/$m/$m.go; done
fi
for h in host/go/*/; do m=$(basename $h); mkdir -p $work/$m; cp -R $h. $work/$m/; done
printf 'module nome\n\ngo 1.21\n' > $work/go.mod
mkdir -p $work/probe; cp $S/probe-main.go.txt $work/main.go
cd $work && go build -o $out . && echo built $out
rm -rf $work
