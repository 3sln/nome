#!/bin/sh
# buildexp.sh ARM NAME OPTS: ARM's Rust tree + harness (marks, inventories) + exp1.py OPTS into bin/NAME.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1758
a=$1; name=$2; opts=$3; T=$S/src-$name
rm -rf "$S/src-$name"; cp -R "$S/$a/build/build/rust" "$T"
cat "$S/bin/peakphase.rs" >> "$T/main.rs"
perl -0pi -e 's/fn main\(\) \{\n/fn main() {\n    peak_alloc::install();\n/' "$T/main.rs"
python3 "$S/bin/rmarks.py" "$T" || exit 1
python3 "$S/bin/rinv.py" "$T" || exit 1
if [ -n "$opts" ]; then python3 "$S/bin/exp1.py" "$T" "$opts" || exit 1; fi
(cd "$T" && rustc --edition 2021 -C opt-level=3 -C codegen-units=1 -o "$S/bin/$name" main.rs 2> "$T.log") || { grep -A8 '^error' "$T.log" | cut -c1-200 | head -40; exit 1; }
rm -rf "$S/src-$name" "$S/src-$name.log"; echo built $name
