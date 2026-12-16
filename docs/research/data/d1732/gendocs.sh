#!/bin/sh
# gendocs.sh REPO BASEDRIVER OUTDIR: generated flex/grid documents, seeds 1-40
# (20 containers each); keeps those main's driver renders (a few seeds hit
# main's own panics, logged to OUTDIR/main-fails.txt), lists them in OUTDIR/ok.txt
R=$1; D=$2; O=$3
mkdir -p "$O"; : > "$O/ok.txt"; : > "$O/main-fails.txt"
cd "$R"
for k in $(seq 1 40); do python3 bench/stress/measureflexgrid.py $k 20 "$O/fg$k.html"; done
export R D O
seq 1 40 | xargs -P 4 -n 1 sh -c 'f="$O/fg$1.html"; err=$(kin/scripts/cap 180 "$D" --base=https://example.org/d/ --root="$R/test" --stage=render "$f" 2>&1 >/dev/null); rc=$?; if [ $rc = 0 ]; then echo "$f" >> "$O/ok.txt"; else echo "fg$1 rc=$rc $(printf "%s\n" "$err" | grep -a panic | head -1 | cut -c1-120)" >> "$O/main-fails.txt"; fi' _
