#!/bin/sh
# mutant.sh REPO NAME FILE PERLEXPR GENFILE GREP LAWS: apply, emit (stamp deleted),
# confirm the mutant reached gen/, run the laws (Go arm), build the oracle
# driver, sweep the flex/grid inputs (subset.txt), restore gen/ and kin/.
R=$1; N=$2; F=$3; E=$4; GF=$5; G=$6; L=$7
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1732
cd "$R"; export GOCACHE=$R/.cache/go-build
touch .mutation-lock
perl -0pi -e "$E" "$F"
git diff --stat -- "$F" | tail -1
rm -f .emit-stamp; kin/scripts/emit > /dev/null 2>&1
echo "in gen: $(grep -c "$G" "$GF")"
sh $S/gotest.sh "$R" $L 2>&1 | grep -a "^ok\|^FAIL\|assert.go" | head -6
sh docs/research/data/d1732/buildoracle.sh "$R" "$S/m-$N" > /dev/null 2>&1 || echo BUILD FAILED
sh docs/research/data/d1732/sweep.sh "$R" "$S/m-$N/driver-oracle" "$S/m-$N.txt" "$S/subset.txt"
echo "panics: $(grep -c 'oracle' $S/m-$N.txt) of $(wc -l < $S/subset.txt)"
grep 'oracle' $S/m-$N.txt | head -3
git checkout -- gen kin
rm -f .mutation-lock .emit-stamp
rm -rf "$S/m-$N"
git status --short gen kin | head
