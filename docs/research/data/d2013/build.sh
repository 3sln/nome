#!/bin/sh
# build.sh TREE OUT: the Rust and Go probes over TREE's gen/ and host/
set -e
M=/private/tmp/claude-501/s/268018980778/scratchpad/d2011/meas; R=$1; out=$2
W=$M/work-$out; rm -rf "$W"; mkdir -p "$W/rust/nome"
cp "$R"/gen/rust/nome/*.rs "$W/rust/nome/"
cp "$R"/host/rust/src/port.rs "$R"/host/rust/src/resources.rs "$R"/host/rust/src/fontbytes.inc "$W/rust/"
(cd "$R" && ./kin/scripts/font-assets "$W/rust/fonts")
cp "$R/host/rust/src/nome.rs" "$W/rust/nome_api.rs"
(for f in "$W"/rust/nome/*.rs; do echo "pub mod $(basename "$f" .rs);"; done) > "$W/rust/nome.rs"
cp $M/src/rprobe.rs "$W/rust/main.rs"
(cd "$W/rust" && rustc --edition 2021 -C opt-level=3 -C codegen-units=1 -A warnings -o "$M/bin/r-$out" main.rs 2> "$W/rustc.log") || { grep -A8 '^error' "$W/rustc.log" | head -30; exit 1; }
mkdir -p "$W/go"; cd "$R"
for m in $(ls gen/go); do mkdir -p "$W/go/$m"; cp "gen/go/$m/$m.go" "$W/go/$m/"; done
for h in host/go/*/; do m=$(basename "$h"); mkdir -p "$W/go/$m"; cp -R "$h". "$W/go/$m/"; done
printf 'module nome\n\ngo 1.21\n' > "$W/go/go.mod"
printf 'package nome\n\nfunc ObserveDecline(f func(int32, int32)) { declineProbe = f }\n' > "$W/go/nome/zz_decline.go"
mkdir -p "$W/go/gpeak"; cp "$M/src/gpeak.go" "$W/go/gpeak/main.go"
(cd "$W/go" && go build -o "$M/bin/g-$out" ./gpeak)
rm -rf "$W"; echo built $out
