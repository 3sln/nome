#!/bin/sh
# D1895 build: Rust probe (counting allocator + sampler + per-window line) over a tree's gen/ and host/.
# build.sh TREE OUTNAME
set -e
S=/private/tmp/claude-501/s/268018980778/scratchpad/d1895; R=$1; out=$2
W=$S/work; rm -rf "$W"; mkdir -p "$W/rust/nome"
cp "$R"/gen/rust/nome/*.rs "$W/rust/nome/"
cp "$R"/host/rust/src/port.rs "$R"/host/rust/src/resources.rs "$R"/host/rust/src/fontbytes.inc "$W/rust/"
(cd "$R" && ./kin/scripts/font-assets "$W/rust/fonts")
sed 's/let cut = pull::pl_advance(&mut win.st);/crate::memsample::line("win"); let cut = pull::pl_advance(\&mut win.st);/' "$R"/host/rust/src/nome.rs > "$W/rust/nome_api.rs"
grep -c 'memsample::line("win")' "$W/rust/nome_api.rs"
(for f in "$W"/rust/nome/*.rs; do echo "pub mod $(basename "$f" .rs);"; done) > "$W/rust/nome.rs"
cat "$S/src/rprobe.rs" "${PEAK:-$R/docs/research/data/d1758/peakphase.rs}" "${SAMPLER:-$S/src/sampler.rs}" > "$W/rust/main.rs"
(cd "$W/rust" && rustc --edition 2021 -C opt-level=3 -C codegen-units=1 -o "$S/bin/$out" main.rs 2> "$W/rustc.log") || { grep -A8 '^error' "$W/rustc.log" | head -30; exit 1; }
rm -rf "$W"; echo built
