#!/bin/sh
# buildcensus.sh ARM: ARM's Rust driver tree patched with census.py into bin/census-ARM.
S=${D1854_SCRATCH:?}
a=$1; T=$S/cen-$a.src
rm -rf "$T"; cp -R "$S/$a/build/rust" "$T"
python3 "$S/bin/census.py" "$T" || exit 1
(cd "$T" && rustc --edition 2021 -C opt-level=3 -C codegen-units=1 -o "$S/bin/census-$a" main.rs 2> "$T.log") || { grep -A8 '^error' "$T.log" | head -40; exit 1; }
rm -rf "$T" "$T.log"; echo built census-$a
