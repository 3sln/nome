#!/bin/sh
# D1942 (D1914's gobuild.sh): D1894's Go probe (gpeak.go) over a tree's gen/ and host/. gobuild.sh TREE OUTNAME
set -e
S=${S:-/private/tmp/claude-501/s/268018980778/scratchpad/d1972/meas}; R=$1; out=$2
W=$S/gowork-$out; rm -rf "$W"; mkdir -p "$W/go"
cd "$R"
for m in $(ls gen/go); do mkdir -p "$W/go/$m"; cp "gen/go/$m/$m.go" "$W/go/$m/"; done
for h in host/go/*/; do m=$(basename "$h"); mkdir -p "$W/go/$m"; cp -R "$h". "$W/go/$m/"; done
printf 'module nome\n\ngo 1.21\n' > "$W/go/go.mod"
printf 'package nome\n\nfunc ObserveDecline(f func(int32, int32)) { declineProbe = f }\n' > "$W/go/nome/zz_decline.go"
mkdir -p "$W/go/gpeak"; cp "$S/src/gpeak.go" "$W/go/gpeak/main.go"
(cd "$W/go" && GOCACHE=$R/.cache/go-build go build -o "$S/bin/$out" ./gpeak)
rm -rf "$W"; echo built
