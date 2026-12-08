#!/bin/sh
# mkdrv.sh <srcdir> <outdir>: assemble build/go and build/rust like kin/scripts/driver
set -e
src=$(cd "$1" && pwd); mkdir -p "$2"; out=$(cd "$2" && pwd)
cd "$src"
w=$out/build; rm -rf $w; mkdir -p $w/go $w/rust/nome
for m in $(ls gen/go); do mkdir -p $w/go/$m; cp gen/go/$m/$m.go $w/go/$m/; done
for h in host/go/*/; do m=$(basename $h); mkdir -p $w/go/$m; cp -R "$h". $w/go/$m/; done
printf 'module nome\n\ngo 1.21\n' > $w/go/go.mod
cp gen/rust/nome/*.rs $w/rust/nome/
cp host/rust/src/port.rs host/rust/src/resources.rs host/rust/src/fontbytes.inc $w/rust/
./kin/scripts/font-assets $w/rust/fonts
cp host/rust/src/nome.rs $w/rust/nome_api.rs
( for f in $w/rust/nome/*.rs; do echo "pub mod $(basename $f .rs);"; done ) > $w/rust/nome.rs
