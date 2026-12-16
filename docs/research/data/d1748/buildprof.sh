#!/bin/sh
# buildprof.sh REPO OUTBIN : the prof harness over REPO's gen/go and host/go.
set -e
R=$1; OUT=$2
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1748
W=$S/prof-src-$(basename $OUT)
export GOCACHE=$R/.cache/go-build
rm -rf $W; mkdir -p $W
for m in $(ls $R/gen/go); do mkdir -p $W/$m; cp $R/gen/go/$m/$m.go $W/$m/; done
for h in $R/host/go/*/; do m=$(basename $h); mkdir -p $W/$m; cp -R $h. $W/$m/; done
printf 'module nome\n\ngo 1.21\n' > $W/go.mod
cp $S/prof/main.go $W/main.go
cd $W && go build -o $OUT .
rm -rf $W
echo built $OUT
