#!/bin/sh
# D1942 build (D1914's build.sh): D1910's Rust probe (rprobe.rs + peakphase.rs + sampler2.rs) over a tree's gen/ and
# host/, with phase marks in render_eager and, with TRACE=1, a line at every mapped arena growth of
# 32 MiB or more (old cap, new cap, mapped live after) -- the trace of the held store's 2x.
# build.sh TREE OUTNAME
set -e
S=${S:-/private/tmp/claude-501/s/268018980778/scratchpad/d1942}; R=$1; out=$2
W=$S/work-$out; rm -rf "$W"; mkdir -p "$W/rust/nome"
cp "$R"/gen/rust/nome/*.rs "$W/rust/nome/"
cp "$R"/host/rust/src/port.rs "$R"/host/rust/src/resources.rs "$R"/host/rust/src/fontbytes.inc "$W/rust/"
(cd "$R" && ./kin/scripts/font-assets "$W/rust/fonts")
python3 - "$R/host/rust/src/nome.rs" "$W/rust/nome_api.rs" "$W/rust/port.rs" <<'PY'
import sys, os
s = open(sys.argv[1]).read()
a = "        let mut span = port::Cells::new();\n        let mut ends = port::Cells::new();\n"
assert s.count(a) == 1
s = s.replace(a, a + '        crate::peak_alloc::mark("eager-start");\n')
b = "        let rows = pull::pl_resident(&mut ends);\n        if pull::pl_over(rows) == 0 { return false; }\n"
assert s.count(b) == 1
s = s.replace(b, '        crate::peak_alloc::mark("screened");\n' + b)
c = "let cut = pull::pl_advance(&mut win.st);"
s = s.replace(c, 'crate::memsample::line("win"); ' + c)
s = s.replace("return (win.eager_decline(), false);", "{ eprintln!(\"decline at L{} reason={} phase={} known={} kind={}\", line!(), pull::pl_reason(&mut win.st), pull::pl_phase(&mut win.st), pull::pl_known(&mut win.st), pull::pl_kind(&mut win.st)); return (win.eager_decline(), false); }")
open(sys.argv[2], "w").write(s)
if os.environ.get("TRACE") == "1":
    p = open(sys.argv[3]).read()
    g = "        let mut b = Buf::fresh(cap);\n        unsafe { std::ptr::copy_nonoverlapping(self.ptr.as_ptr(), b.ptr.as_ptr(), self.len); }\n        b.len = self.len;\n        self.release();\n        self.set(b);\n    }\n\n    pub(crate) fn reserve_exact"
    assert p.count(g) == 1, "grow_to"
    p = p.replace(g, g.replace("        self.release();\n", "        if self.cap * 4 >= (32 << 20) { let (l, pk) = mapped_bytes(); eprintln!(\"grow old_cap_mb={:.1} new_cap_mb={:.1} len_mb={:.1} mapped_live_mb={:.1} mapped_peak_mb={:.1}\", self.cap as f64 * 4.0 / 1048576.0, b.cap as f64 * 4.0 / 1048576.0, self.len as f64 * 4.0 / 1048576.0, l as f64 / 1048576.0, pk as f64 / 1048576.0); }\n        self.release();\n"))
    open(sys.argv[3], 'w').write(p)
PY
(for f in "$W"/rust/nome/*.rs; do echo "pub mod $(basename "$f" .rs);"; done) > "$W/rust/nome.rs"
cat "$S/src/rprobe.rs" "$S/src/peakphase.rs" "$S/src/sampler2.rs" > "$W/rust/main.rs"
(cd "$W/rust" && rustc --edition 2021 -C opt-level=3 -C codegen-units=1 -o "$S/bin/$out" main.rs 2> "$W/rustc.log") || { grep -A8 '^error' "$W/rustc.log" | head -30; exit 1; }
rm -rf "$W"; echo built
