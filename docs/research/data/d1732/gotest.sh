#!/bin/sh
# gotest.sh REPO PKG...: the Go arm of bb unit for the named law packages only
R=$1; shift
W=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1732/gotest
rm -rf "$W"; mkdir -p "$W"
cd "$R"
for m in $(ls gen/go); do mkdir -p "$W/$m"; cp "gen/go/$m/$m.go" "$W/$m/"; done
mkdir -p "$W/port"; cp host/go/port/*.go "$W/port/"
printf 'module nome\n\ngo 1.21\n' > "$W/go.mod"
pk=""
for t in "$@"; do mv "$W/$t/$t.go" "$W/$t/${t}_test.go"; pk="$pk ./$t"; done
cd "$W" && GOCACHE=$R/.cache/go-build go test -count=1 $pk 2>&1 | tail -15
