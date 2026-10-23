#!/bin/sh
# Build untimed API batch harnesses against a frozen `bb driver build` tree.
# native.sh <drivers> <output-directory> -- compare.py times the executables.
set -eu
cd "$(dirname "$0")/../.."
repo=$(pwd)
drivers=$1
mkdir -p "$2"
output=$(cd "$2" && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/nome-native.XXXXXX")
trap 'python3 -c "import shutil,sys; shutil.rmtree(sys.argv[1])" "$work"' EXIT
export GOCACHE="${NOME_GOCACHE:-$repo/.cache/go-build}"
export GOFLAGS="-trimpath${GOFLAGS:+ $GOFLAGS}"
cp -R "$drivers/build/go" "$work/go"
cp bench/path10x/smalldocsgo.go "$work/go/main.go"
(cd "$work/go" && go build -o "$output/go-batch" .)
cp -R "$drivers/build/rust" "$work/rust"
cp bench/path10x/smalldocs.rs "$work/rust/main.rs"
rflags=$(kin/scripts/driver rustflags)
(cd "$work/rust" && rustc --edition 2021 $rflags -o "$output/rust-batch" main.rs 2> "$work/rust.log") || {
  tail -30 "$work/rust.log"; exit 1;
}
