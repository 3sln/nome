#!/bin/bash
# run.sh out.txt label=dir ... -- every fixture through chrome (cached) and the given drivers
S=$(cd "$(dirname "$0")" && pwd)
out=$1; shift
: > $out
for f in $(ls $S/fx/*.html | sort -V); do
  python3 -I $S/boxes.py $f "$@" >> $out
done
python3 -I $S/cmp.py $out
