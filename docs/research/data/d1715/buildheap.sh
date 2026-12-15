#!/bin/sh
# buildheap.sh REPO OUT: the D1715 peak-heap Go harness over REPO's gen/go + host/go.
set -e
R=$1; O=$2; T=$O.src
case "$T" in /private/tmp/claude-501/*) ;; *) echo "bad tree $T"; exit 1;; esac
rm -rf "${T:?}"; mkdir -p "$T"
for m in $(ls $R/gen/go); do if [ -f $R/gen/go/$m/$m.go ]; then mkdir -p $T/$m; cp $R/gen/go/$m/$m.go $T/$m/; fi; done
for h in $R/host/go/*/; do m=$(basename $h); mkdir -p $T/$m; cp -R $h. $T/$m/; rm -f $T/$m/*_test.go; done
printf 'module nome\n\ngo 1.21\n' > $T/go.mod
cp $(dirname $0)/heapmain.go $T/main.go
python3 $(dirname $0)/marks.py $T
cd "$T"
GOCACHE=$R/.cache/go-build go build -o $O .
cd /
rm -rf "${T:?}"
echo built $O
