#!/bin/sh
# buildprof.sh REPO OUTBIN WORK : D1748's prof harness (data/d1748/prof.go.txt) over REPO's gen/go and
# host/go, built in WORK (a scratch directory, removed after).
set -e
R=$1; OUT=$2; W=$3
HERE=$(cd "$(dirname "$0")" && pwd)
export GOCACHE=$R/.cache/go-build
rm -rf $W; mkdir -p $W
for m in $(ls $R/gen/go); do mkdir -p $W/$m; cp $R/gen/go/$m/$m.go $W/$m/; done
for h in $R/host/go/*/; do m=$(basename $h); mkdir -p $W/$m; cp -R $h. $W/$m/; done
printf 'module nome\n\ngo 1.21\n' > $W/go.mod
cp $HERE/../d1748/prof.go.txt $W/main.go
cd $W && go build -o $OUT .
rm -rf $W
echo built $OUT
