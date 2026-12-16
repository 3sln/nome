#!/bin/sh
# buildoracle.sh REPO OUT: the Go driver with rn-bg-oracle answering 1.
set -e
R=$1; O=$2; T="${O:?}.src"
case "$T" in /private/tmp/claude-501/*) ;; *) echo "bad tree $T"; exit 1;; esac
rm -rf "${T:?}"; mkdir -p "$T"
for m in $(ls "$R/gen/go"); do if [ -f "$R/gen/go/$m/$m.go" ]; then mkdir -p "$T/$m"; cp "$R/gen/go/$m/$m.go" "$T/$m/"; fi; done
for h in "$R"/host/go/*/; do m=$(basename "$h"); mkdir -p "$T/$m"; cp -R "$h". "$T/$m/"; find "${T:?}/${m:?}" -maxdepth 1 -name '*_test.go' -delete; done
printf 'module nome\n\ngo 1.21\n' > "$T/go.mod"
cp "$R/kin/scripts/driver.go" "$T/main.go"; if [ -n "$MUT" ]; then perl -pi -e "$MUT" "$T/$MUTF"; grep -c MUTMARK "$T/$MUTF" || true; fi
perl -0pi -e 's/func RnBgOracle\(\) int32 \{\n\treturn 0/func RnBgOracle() int32 {\n\treturn 1/' "$T/running/running.go"
grep -q 'return 1' "$T/running/running.go"
cd "$T"; GOCACHE=${GOCACHE:-$R/.cache/go-build} go build -o "$O" .; cd /; rm -rf "${T:?}"; echo built "$O"
