#!/bin/sh
# buildlim.sh TREE OUT: the limits gate's Rust harness, as kin/scripts/limits builds it.
set -e
S=/private/tmp/claude-501/s/268018980778/scratchpad/d1895; R=$1; W=$S/lw; rm -rf $W; mkdir -p $W/nome
cp $R/gen/rust/nome/*.rs $W/nome/; cp $R/host/rust/src/port.rs $R/host/rust/src/resources.rs $R/host/rust/src/fontbytes.inc $W/
(cd $R && ./kin/scripts/font-assets $W/fonts); cp $R/host/rust/src/nome.rs $W/nome_api.rs
(for m in $(ls $R/gen/go); do echo "pub mod $m;"; done) > $W/nome.rs
cp $R/kin/scripts/limits.rs $W/main.rs
(cd $W && rustc -O -o $S/bin/$2 main.rs 2> $W/rustc.log) || { grep -A8 '^error' $W/rustc.log | head -30; exit 1; }
rm -rf $W; echo built
