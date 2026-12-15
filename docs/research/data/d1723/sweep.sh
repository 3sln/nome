#!/bin/sh
# sweep.sh REPO DRIVER OUT LIST: the oracle driver over every listed input, 4 at a time
R=$1; D=$2; O=$3; L=$4
cd "$R"
export R D
xargs -P 4 -n 1 sh -c 'err=$(kin/scripts/cap 180 "$D" --base=https://example.org/d/ --root="$R/test" --stage=render "$1" 2>&1 >/dev/null); rc=$?; pn=$(printf "%s\n" "$err" | grep -a "oracle\|panic" | head -1 | cut -c1-200); echo "$1 rc=$rc $pn"' _ < "$L" > "$O"
echo done >> "$O"
