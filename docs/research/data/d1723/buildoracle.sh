#!/bin/sh
# buildoracle.sh REPO OUTDIR: the Go driver with rn-bg-oracle answering 1
set -e
R=$1; T=$2/tree; rm -rf "$T"; mkdir -p "$T"
cd "$R"
for m in $(ls gen/go); do
  if [ -f "gen/go/$m/$m.go" ]; then mkdir -p "$T/$m"; cp "gen/go/$m/$m.go" "$T/$m/"; fi
done
for h in host/go/*/; do n=$(basename "$h"); mkdir -p "$T/$n"; cp -R "$h". "$T/$n/"; done
rm -f "$T"/*/*_test.go
printf 'module nome\n\ngo 1.21\n' > "$T/go.mod"
cp kin/scripts/driver.go "$T/main.go"
cp kin/scripts/bgstream_probe.go "$T/nome/"
[ "$3" = plain ] || perl -0pi -e 's/func RnBgOracle\(\) int32 \{\n\treturn 0/func RnBgOracle() int32 {\n\treturn 1/' "$T/running/running.go"
[ "$3" = plain ] || grep -q "return 1" "$T/running/running.go"
cd "$T" && go build -o "$2/driver-oracle" .
echo built "$2/driver-oracle"
