#!/bin/sh
# D1755: D1741's sweep (data/d1741/sweep.sh), parametrised, run remotely as
# kin/scripts/d1755-sweep through a temporary bb task (not committed), one
# matrix job per shard (`remote-gates d1755-sweep:SHARD:NSHARDS:FROM:TO:COUNT`):
# bench/stress/measureflexgrid.py seeds FROM..TO (COUNT containers each),
# shard SHARD of NSHARDS (seed k where (k-FROM) % NSHARDS == SHARD), every
# seed through all four hosts' drivers; FAIL on any non-zero exit or any host
# disagreement on the PDF bytes. NOME_LIMIT_PAGES=2000 so a document that
# paginates without end fails fast. PAR renders at once (default 4).
shard=${1:-0}; nsh=${2:-8}; from=${3:-1}; to=${4:-504}; count=${5:-20}; par=${PAR:-4}
cd "$(dirname "$0")/../.."
R=$(pwd)
D=$(mktemp -d "${TMPDIR:-/tmp}/d1755-drv.XXXXXX")
kin/scripts/cap 1500 kin/scripts/driver build "$D" > "$D.build.txt" 2>&1 || { echo "FAIL driver build"; tail -40 "$D.build.txt"; exit 1; }
W=$(mktemp -d "${TMPDIR:-/tmp}/d1755-docs.XXXXXX")
export R D W count
export NOME_LIMIT_PAGES=2000
seq "$from" "$to" | awk -v s="$shard" -v n="$nsh" -v f="$from" '($1-f)%n==s' | xargs -P "$par" -n 1 sh -c '
  k=$1; f="$W/s$k.html"; python3 "$R/bench/stress/measureflexgrid.py" $k $count "$f"
  line="seed $k/$count"; sums=""; t0=$(date +%s)
  for h in driver-go driver-rust driver-csharp render-java; do
    "$R/kin/scripts/cap" 1200 "$D/$h" --base=https://example.org/d/ --root="$R/test" --stage=render "$f" > "$f.$h.out" 2> "$f.$h.err"; rc=$?
    s=$(md5sum < "$f.$h.out" | cut -c1-12); sums="$sums $s"
    if [ $rc != 0 ]; then echo "  FAIL seed $k/$count $h rc=$rc $(grep -a -i -m1 "panic\|exception\|error\|limit\|refused" "$f.$h.err" | cut -c1-200)"; fi
    line="$line $h=$rc:$s"
    rm -f "$f.$h.out" "$f.$h.err"
  done
  n=$(echo $sums | tr " " "\n" | sort -u | wc -l)
  [ "$n" = 1 ] || echo "  FAIL seed $k/$count hosts disagree:$sums"
  echo "  $line $(( $(date +%s) - t0 ))s"
  rm -f "$f"' _
echo "  done shard $shard of $nsh ($from..$to x $count)"
