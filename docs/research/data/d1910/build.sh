#!/bin/sh
# D1910 build: D1895's Rust probe (rprobe.rs + D1758's peakphase.rs + sampler2.rs) over a tree's
# gen/ and host/, with phase marks in render_eager (sed on the copied host): the heap's most live
# bytes in each phase (before the screen, the screen, the window loop) -- the trace.
# build.sh TREE OUTNAME
set -e
S=/private/tmp/claude-501/s/268018980778/scratchpad/d1910; R=$1; out=$2
W=$S/work; rm -rf "$W"; mkdir -p "$W/rust/nome"
cp "$R"/gen/rust/nome/*.rs "$W/rust/nome/"
cp "$R"/host/rust/src/port.rs "$R"/host/rust/src/resources.rs "$R"/host/rust/src/fontbytes.inc "$W/rust/"
(cd "$R" && ./kin/scripts/font-assets "$W/rust/fonts")
python3 - "$R/host/rust/src/nome.rs" "$W/rust/nome_api.rs" <<'PY'
import sys
s = open(sys.argv[1]).read()
a = "        let mut span = port::Cells::new();\n        let mut ends = port::Cells::new();\n"
assert s.count(a) == 1
s = s.replace(a, a + '        crate::peak_alloc::mark("eager-start");\n')
b = "        let rows = pull::pl_resident(&mut ends);\n        if pull::pl_over(rows) == 0 { return false; }\n"
assert s.count(b) == 1
s = s.replace(b, '        crate::peak_alloc::mark("screened");\n' + b)
c = "let cut = pull::pl_advance(&mut win.st);"
s = s.replace(c, 'crate::memsample::line("win"); ' + c)
open(sys.argv[2], 'w').write(s)
PY
(for f in "$W"/rust/nome/*.rs; do echo "pub mod $(basename "$f" .rs);"; done) > "$W/rust/nome.rs"
cat "$S/src/rprobe.rs" "$S/src/peakphase.rs" "$S/src/sampler2.rs" > "$W/rust/main.rs"
(cd "$W/rust" && rustc --edition 2021 -C opt-level=3 -C codegen-units=1 -o "$S/bin/$out" main.rs 2> "$W/rustc.log") || { grep -A8 '^error' "$W/rustc.log" | head -30; exit 1; }
rm -rf "$W"; echo built
