#!/bin/sh
# D1901 build: D1895's Rust probe (rprobe.rs + D1758's counting allocator + sampler2.rs: joint
# heap + mapped-arena peak) and D1894's Go probe (gpeak.go) over main's gen/ and host/ trees.
set -e
S=${S:?}; R=${R:?}
cd "$R"; ./kin/scripts/emit > /dev/null
W=$S/work; rm -rf "$W"; mkdir -p "$W/go" "$W/rust/nome"
for m in $(ls gen/go); do mkdir -p "$W/go/$m"; cp "gen/go/$m/$m.go" "$W/go/$m/"; done
for h in host/go/*/; do m=$(basename "$h"); mkdir -p "$W/go/$m"; cp -R "$h". "$W/go/$m/"; done
printf 'module nome\n\ngo 1.21\n' > "$W/go/go.mod"
mkdir -p "$W/go/gpeak"; cp "$S/src/gpeak.go" "$W/go/gpeak/main.go"
(cd "$W/go" && GOCACHE=$R/.cache/go-build go build -o "$S/bin/gpeak" ./gpeak)
cp gen/rust/nome/*.rs "$W/rust/nome/"
cp host/rust/src/port.rs host/rust/src/resources.rs host/rust/src/fontbytes.inc "$W/rust/"
./kin/scripts/font-assets "$W/rust/fonts"
cp host/rust/src/nome.rs "$W/rust/nome_api.rs"
(for f in "$W"/rust/nome/*.rs; do echo "pub mod $(basename "$f" .rs);"; done) > "$W/rust/nome.rs"
cat "$S/src/rprobe.rs" "$R/docs/research/data/d1758/peakphase.rs" "$S/src/sampler2.rs" > "$W/rust/main.rs"
(cd "$W/rust" && rustc --edition 2021 -C opt-level=3 -C codegen-units=1 -o "$S/bin/rpeak" main.rs 2> "$W/rustc.log") || { grep -A8 '^error' "$W/rustc.log" | head -30; exit 1; }
rm -rf "$W"; echo built
