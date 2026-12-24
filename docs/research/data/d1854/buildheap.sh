#!/bin/sh
# buildheap.sh ARM: ARM's driver trees with a live-heap probe: bin/heap-go-ARM
# (5 ms runtime/metrics sampler) and bin/heap-rust-ARM (D1751's counting allocator).
S=${D1854_SCRATCH:?}
R=${NOME_REPO:?}
a=$1
G=$S/hg-$a.src; rm -rf "$G"; cp -R "$S/$a/build/go" "$G"
sed -i '' 's/^func main() {/func realMain() {/' "$G/main.go"
cp "$S/bin/heapsample.go" "$G/heapsample.go"
(cd "$G" && GOCACHE=$R/.cache/go-build go build -trimpath -o "$S/bin/heap-go-$a" .) || exit 1
rm -rf "$G"
T=$S/hr-$a.src; rm -rf "$T"; cp -R "$S/$a/build/rust" "$T"
python3 - "$T/main.rs" "$R/docs/research/data/d1758/peakphase.rs" <<'PY'
import sys
p, pk = sys.argv[1], sys.argv[2]
s = open(p).read(); k = open(pk).read()
i = s.index('fn main() {') + len('fn main() {')
s = s[:i] + '\n    peak_alloc::install();' + s[i:] + '\n' + k
open(p, 'w').write(s)
PY
(cd "$T" && rustc --edition 2021 -C opt-level=3 -C codegen-units=1 -o "$S/bin/heap-rust-$a" main.rs 2> "$T.log") || { grep -A8 '^error' "$T.log" | head -30; exit 1; }
rm -rf "$T" "$T.log"; echo built heap-$a
