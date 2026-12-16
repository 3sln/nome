#!/bin/sh
# fuzzdir.sh TREE OUTBIN : build the Go fuzz-replay driver from TREE's gen/go, host/go, test/fuzz
set -e
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ab047e3e13c9248a0
w=$1/b; out=$2
rm -rf $w; mkdir -p $w
for m in $(ls $1/gen/go); do mkdir -p $w/$m; cp $1/gen/go/$m/$m.go $w/$m/; done
for h in $1/host/go/*/; do m=$(basename $h); mkdir -p $w/$m; cp -R $h. $w/$m/; done
mkdir -p $w/fuzzharness; cp $1/test/fuzz/shared/*.go $w/fuzzharness/
cp $1/test/fuzz/drivers/main.go $w/main.go
printf 'module nome\n\ngo 1.21\n' > $w/go.mod
cd $w && GOCACHE=$R/.cache/go-build go build -o $out .
echo built $out
