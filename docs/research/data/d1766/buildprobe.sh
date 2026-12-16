#!/bin/sh
# buildprobe.sh REPO MAIN.GO OUTBIN WORK : a Go program (D1748's prof harness, data/d1748/prof.go.txt,
# or a probe) over REPO's gen/go and host/go, built in WORK (removed after), with this worktree's
# Go cache (GOCACHE as given, else REPO/.cache/go-build).
set -e
R=$1; MAIN=$2; OUT=$3; W=$4
: "${GOCACHE:=$R/.cache/go-build}"; export GOCACHE
rm -rf $W; mkdir -p $W
for m in $(ls $R/gen/go); do mkdir -p $W/$m; cp $R/gen/go/$m/$m.go $W/$m/; done
for h in $R/host/go/*/; do m=$(basename $h); mkdir -p $W/$m; cp -R $h. $W/$m/; done
printf 'module nome\n\ngo 1.21\n' > $W/go.mod
cp $MAIN $W/main.go
cd $W && go build -o $OUT .
rm -rf $W
echo built $OUT
