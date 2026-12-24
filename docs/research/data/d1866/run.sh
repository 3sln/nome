#!/bin/sh
# run.sh SCRATCH: D1866's measurement. Builds main's drivers, adds D1758's
# counting allocator and inventory.py's marks/inventories to the Rust tree,
# renders the 2,000-page ledger and book96 once each (one run at a time).
S=${1:?scratch dir}; R=$(git rev-parse --show-toplevel); D=$R/docs/research/data
kin/scripts/driver build "$S/main" || exit 1
T=$S/src; rm -rf "$T"; cp -R "$S/main/build/rust" "$T"
python3 - "$T/main.rs" "$D/d1758/peakphase.rs" <<'PY'
import sys
p, pk = sys.argv[1], sys.argv[2]
s = open(p).read(); k = open(pk).read()
i = s.index('fn main() {') + len('fn main() {')
open(p, 'w').write(s[:i] + '\n    peak_alloc::install();' + s[i:] + '\n' + k)
PY
python3 "$D/d1866/inventory.py" "$T" || exit 1
(cd "$T" && rustc --edition 2021 -C opt-level=3 -C codegen-units=1 -o "$S/inv-rust" main.rs 2> "$S/rustc.log") || exit 1
mkdir -p "$S/in"
python3 bench/stress/financial.py --variant single --pages 2000 > "$S/in/ledger.html"
python3 kin/scripts/benchbook.py 96 > "$S/in/book96.html"
for n in ledger book96; do
  NOME_LIMIT_STAGE_MS=7200000 NOME_RENDER_LAZY=1 "$S/inv-rust" --stage=render "$S/in/$n.html" 2> "$S/$n.inv" | shasum | cut -c1-16
done
