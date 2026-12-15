#!/bin/sh
# mutant.sh REPO NAME FILE PERLEXPR GREP: apply, emit, build oracle, sweep the table inputs, restore
R=$1; N=$2; F=$3; E=$4; G=$5
S=${S:-$(cd "$(dirname "$0")" && pwd)}  # the scratch directory
cd "$R"; export GOCACHE=$R/.cache/go-build
touch .mutation-lock
perl -0pi -e "$E" "$F"
git diff --stat -- "$F" | tail -1
rm -f .emit-stamp; kin/scripts/emit > /dev/null 2>&1
grep -c "$G" gen/go/tablemeasure/tablemeasure.go gen/go/tablelayout/tablelayout.go
$S/buildoracle.sh "$R" "$S/m-$N" > /dev/null 2>&1 || echo BUILD FAILED
$S/gotest.sh "$R" tablemeasuretest 2>&1 | tail -1
$S/sweep.sh "$R" "$S/m-$N/driver-oracle" "$S/m-$N.txt" "$S/tables.txt"
echo "panics: $(grep -c 'oracle' $S/m-$N.txt) of $(wc -l < $S/tables.txt)"
grep 'oracle' $S/m-$N.txt | head -3
git checkout -- gen kin
rm -f .mutation-lock .emit-stamp
git status --short | head
