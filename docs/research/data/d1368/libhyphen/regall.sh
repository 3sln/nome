#!/bin/sh
# Build the dev harness against gen/go into .cache/hreg2/build and run it.
set -e
W=$(cd "$(dirname "$0")/../../../../.." && pwd)
B=$W/.cache/hreg2/build
rm -rf "$B"; mkdir -p "$B"
for m in $(ls "$W/gen/go"); do mkdir -p "$B/$m"; cp "$W/gen/go/$m/$m.go" "$B/$m/"; done
mkdir -p "$B/port"; cp "$W"/host/go/port/*.go "$B/port/"
printf 'module nome\n\ngo 1.21\n' > "$B/go.mod"
cp "$W/docs/research/data/d1368/libhyphen/regall.go" "$B/main.go"
cd "$B" && GOCACHE=$W/.cache/go-build go build -o "$W/.cache/hreg2/regall" . && echo built
