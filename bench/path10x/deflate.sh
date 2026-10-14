#!/bin/sh
# bench/path10x/deflate.sh <pdf> [reps]
# kin's generated deflate (gen/rust/nome/deflate.rs, as pdfdl calls it) against
# the SAME algorithm hand-written in idiomatic Rust (deflate/hand.rs, checked
# byte-identical first) and against miniz_oxide levels 1 and 6, on the content
# streams inflated out of a nome PDF. Needs cargo with miniz_oxide/fdeflate in
# the local registry (offline). Research harness, not a gate.
set -e
cd "$(dirname "$0")/../.."
pdf=$1; reps=${2:-3}
w=$(mktemp -d "${TMPDIR:-/tmp}/nome-dz.XXXXXX"); trap 'rm -rf "$w"' EXIT
mkdir -p "$w/src/nome"
cp bench/path10x/deflate/Cargo.toml "$w/"; cp bench/path10x/deflate/*.rs "$w/src/"
cp gen/rust/nome/deflate.rs "$w/src/nome/"; echo 'pub mod deflate;' > "$w/src/nome/mod.rs"
python3 - "$pdf" "$w/streams.bin" <<'PY'
import re, zlib, struct, sys
b = open(sys.argv[1], 'rb').read(); out = open(sys.argv[2], 'wb')
for m in re.finditer(rb'stream\r?\n', b):
    e = b.find(b'endstream', m.end())
    try: d = zlib.decompress(b[m.end():e].rstrip(b'\r\n'))
    except Exception: continue
    out.write(struct.pack('<I', len(d))); out.write(d)
PY
(cd "$w" && cargo build --release --offline -q 2> /dev/null)
"$w/target/release/dz" "$w/streams.bin" "$reps"
