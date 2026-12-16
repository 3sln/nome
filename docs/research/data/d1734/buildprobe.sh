#!/bin/sh
# buildprobe.sh REPO OUT [patch.py]: D1715 heap harness over REPO's Go, optionally patched.
set -e
R=$1; O=$2; P=$3; T="${O:?}.src"
case "$T" in /private/tmp/claude-501/*) ;; *) echo "bad tree $T"; exit 1;; esac
rm -rf "${T:?}"; mkdir -p "$T"
for m in $(ls "$R/gen/go"); do if [ -f "$R/gen/go/$m/$m.go" ]; then mkdir -p "$T/$m"; cp "$R/gen/go/$m/$m.go" "$T/$m/"; fi; done
for h in "$R"/host/go/*/; do m=$(basename "$h"); mkdir -p "$T/$m"; cp -R "$h". "$T/$m/"; find "${T:?}/${m:?}" -maxdepth 1 -name '*_test.go' -delete; done
printf 'module nome\n\ngo 1.21\n' > "$T/go.mod"
cp "$R/docs/research/data/d1715/heapmain.go" "$T/main.go"
python3 "$R/docs/research/data/d1715/marks.py" "$T"
if [ -n "$P" ]; then python3 "$P" "$T"; fi
cd "$T"
GOCACHE=${GOCACHE:-$R/.cache/go-build} go build -o "$O" .
cd /
rm -rf "${T:?}"
echo built "$O"
