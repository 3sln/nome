#!/bin/sh
# bench/path10x/stages.sh <chapters> [reps] [variant-rustc-flags...]
# Per-stage THREAD CPU time (Engine/Expand/Resolve/Project/Emit) of the Rust
# host, in process, on benchbook.py's book. Builds from a `kin/scripts/driver
# build` tree. Research harness for docs/research/path-to-10x.md; not a gate.
set -e
cd "$(dirname "$0")/../.."
n=${1:-48}; reps=${2:-3}; shift 2 2>/dev/null || true
w=$(mktemp -d "${TMPDIR:-/tmp}/nome-stages.XXXXXX"); trap 'rm -rf "$w"' EXIT
kin/scripts/driver build "$w/drv" > /dev/null
rflags=$(kin/scripts/driver rustflags)
mkdir -p "$w/rs"; cp -r "$w/drv/build/rust/nome" "$w/drv/build/rust/"*.rs "$w/rs/"; rm -f "$w/rs/main.rs"
cp bench/path10x/stages.rs "$w/rs/main.rs"
(cd "$w/rs" && rustc --edition 2021 $rflags "$@" -o "$w/stages" main.rs 2> "$w/rustc.log") || { tail -30 "$w/rustc.log"; exit 1; }
python3 kin/scripts/benchbook.py "$n" > "$w/book.html"
"$w/stages" "$w/book.html" "$(pwd)/test" "$reps"
