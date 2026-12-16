#!/bin/sh
# D1741/D1742: run remotely as kin/scripts/d1741-sweep SHARD through a temporary bb task (not committed): bench/stress/measureflexgrid.py seeds 1..504
# (20 containers each), shard SHARD of 8 (seed k where (k-1) % 8 == SHARD), every
# seed through all four hosts' drivers; FAIL on any non-zero exit or any host
# disagreement on the PDF bytes.
shard=${1:-0}
cd "$(dirname "$0")/../.."
R=$(pwd)
D=$(mktemp -d "${TMPDIR:-/tmp}/d1741-drv.XXXXXX")
kin/scripts/cap 1500 kin/scripts/driver build "$D" > "$D.build.txt" 2>&1 || { echo "FAIL driver build"; tail -40 "$D.build.txt"; exit 1; }
W=$(mktemp -d "${TMPDIR:-/tmp}/d1741-docs.XXXXXX")
export R D W
# B30 documents paginate without end: fail them at 2,000 pages, not 100,000
export NOME_LIMIT_PAGES=2000
seq 1 504 | awk -v s="$shard" '($1-1)%8==s' | xargs -P 2 -n 1 sh -c '
  k=$1; f="$W/s$k.html"; python3 "$R/bench/stress/measureflexgrid.py" $k 20 "$f"
  line="seed $k"; sums=""
  for h in driver-go driver-rust driver-csharp render-java; do
    "$R/kin/scripts/cap" 900 "$D/$h" --base=https://example.org/d/ --root="$R/test" --stage=render "$f" > "$f.$h.out" 2> "$f.$h.err"; rc=$?
    s=$(md5sum < "$f.$h.out" | cut -c1-12); sums="$sums $s"
    if [ $rc != 0 ]; then echo "  FAIL seed $k $h rc=$rc $(grep -a -i -m1 "panic\|exception\|error\|limit" "$f.$h.err" | cut -c1-160)"; fi
    line="$line $h=$rc:$s"
    rm -f "$f.$h.out" "$f.$h.err"
  done
  n=$(echo $sums | tr " " "\n" | sort -u | wc -l)
  [ "$n" = 1 ] || echo "  FAIL seed $k hosts disagree:$sums"
  echo "  $line"
  rm -f "$f"' _
echo "  done shard $shard"
