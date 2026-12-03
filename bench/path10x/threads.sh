#!/bin/sh
# bench/path10x/threads.sh <driver-build-dir> <doc.html> <root> [rounds] [counts]
# PP1+ (D1479): the Rust host's render at several executor thread counts,
# interleaved (threads.rs). Prints one line per round and count and a summary
# of medians and minimums; every line's hash must agree. Research harness, not
# a gate. <driver-build-dir> is a `kin/scripts/driver build <dir>` output.
set -e
cd "$(dirname "$0")/../.."
drv=$1; doc=$2; root=$3; rounds=${4:-3}; counts=${5:-1,2,4,8}
w=$(mktemp -d "${TMPDIR:-/tmp}/nome-threads.XXXXXX"); trap 'rm -rf "$w"' EXIT
mkdir -p "$w/rs"
cp -R "$drv/build/rust/." "$w/rs/"
cp bench/path10x/threads.rs "$w/rs/main.rs"
(cd "$w/rs" && rustc --edition 2021 $(kin/scripts/driver rustflags 2>/dev/null || echo "-C opt-level=3 -C codegen-units=1") -o "$w/threads" main.rs 2> "$w/rustc.log") || { tail -30 "$w/rustc.log"; exit 1; }
"$w/threads" "$doc" "$root" "$rounds" "$counts" | tee "$w/out.txt"
python3 - "$w/out.txt" <<'PY'
import sys, statistics, collections
rows = collections.defaultdict(list); hashes = set()
for line in open(sys.argv[1]):
    f = line.split(); d = dict(zip(f[0::2], f[1::2])); hashes.add(d['hash'])
    rows[int(d['threads'])].append({k: float(d[k]) for k in ('emit-wall', 'emit-cpu', 'total-wall', 'total-cpu')})
print('hashes agree' if len(hashes) == 1 else 'FAIL hashes differ: %s' % sorted(hashes))
for k in sorted(rows):
    r = rows[k]
    print('threads %d: ' % k + ', '.join('%s median %.3f min %.3f' % (m, statistics.median(x[m] for x in r), min(x[m] for x in r))
                                       for m in ('emit-wall', 'emit-cpu', 'total-wall', 'total-cpu')))
PY
