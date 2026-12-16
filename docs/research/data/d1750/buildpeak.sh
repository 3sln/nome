#!/bin/sh
# buildpeak.sh ARM: ARM's Rust driver tree with peakphase.rs (live-heap peak + phase marks) into bin/peak-ARM.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1750
a=$1; T=$S/peak-$a.src
rm -rf "$T"; cp -R "$S/$a/build/build/rust" "$T"
cat "$S/bin/peakphase.rs" >> "$T/main.rs"
perl -0pi -e 's/fn main\(\) \{\n/fn main() {\n    peak_alloc::install();\n/' "$T/main.rs"
grep -q 'peak_alloc::install' "$T/main.rs" || { echo "no install"; exit 1; }
python3 "$S/bin/rmarks.py" "$T" || exit 1
(cd "$T" && rustc --edition 2021 -C opt-level=3 -C codegen-units=1 -o "$S/bin/peak-$a" main.rs 2> "$T.log") || { tail -20 "$T.log"; exit 1; }
rm -rf "$T" "$T.log"; echo built peak-$a
