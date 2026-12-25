#!/bin/sh
# invbuild.sh ARM: ARM's Rust tree + D1758's counting allocator + D1866's marks and arena inventory (inv2.py) -> bin/inv-ARM
S=/private/tmp/claude-501/s/268018980778/scratchpad/d1882; R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-aa38fbb8911f147c4
a=$1; T=$S/inv-$a.src; rm -rf "$T"; cp -R "$S/$a/build/rust" "$T"
python3 - "$T/main.rs" "$R/docs/research/data/d1758/peakphase.rs" <<'PY'
import sys
p, pk = sys.argv[1], sys.argv[2]
s = open(p).read(); k = open(pk).read()
i = s.index('fn main() {') + len('fn main() {')
open(p, 'w').write(s[:i] + '\n    peak_alloc::install();' + s[i:] + '\n' + k)
PY
python3 "$S/bin/inv2.py" "$T" || exit 1
(cd "$T" && rustc --edition 2021 -C opt-level=3 -C codegen-units=1 -o "$S/bin/inv-$a" main.rs 2> "$T.log") || { grep -A8 '^error' "$T.log" | head -30; exit 1; }
rm -rf "$T" "$T.log"; echo built inv-$a
