#!/bin/sh
# buildgo.sh REPO OUTBIN ORACLE(0|1): the Go driver (kin/scripts/driver.go) from REPO's gen/go + host/go,
# with rn-bg-oracle flipped to 1 when ORACLE=1 (as kin/scripts/bg-stream does).
set -e
R=$1; out=$2; oracle=$3
t=$(mktemp -d /private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1768/tree.XXXXXX)
cd "$R"
for m in $(ls gen/go); do
  if [ -f "gen/go/$m/$m.go" ]; then mkdir -p "$t/$m"; cp "gen/go/$m/$m.go" "$t/$m/"; fi
done
for h in host/go/*/; do n=$(basename "$h"); mkdir -p "$t/$n"; cp -R "$h". "$t/$n/"; done
rm -f "$t"/*/*_test.go
printf 'module nome\n\ngo 1.21\n' > "$t/go.mod"
cp kin/scripts/driver.go "$t/main.go"
if [ "$oracle" = 1 ]; then
  perl -0pi -e 's/func RnBgOracle\(\) int32 \{\n\treturn 0/func RnBgOracle() int32 {\n\treturn 1/' "$t/running/running.go"
  grep -q 'return 1' "$t/running/running.go" || { echo "oracle switch not found"; exit 1; }
fi
if [ -n "$PATCH" ]; then perl -0pi -e "$PATCH" "$t/$PATCHF"; grep -q "$PATCHMARK" "$t/$PATCHF" || { echo "patch not applied"; exit 1; }; fi
(cd "$t" && GOCACHE="${GOCACHE:-$R/.cache/go-build}" go build -o "$out" .)
rm -rf "$t"
echo built "$out"
