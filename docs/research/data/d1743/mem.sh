#!/bin/sh
# mem.sh LABEL DRIVER INPUT OUTPDF [LAZY]: one render, /usr/bin/time -l; one line.
label=$1; d=$2; in=$3; out=$4; lazy=${5:-1}
t=$(mktemp /private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1743/t.XXXXXX)
l0=$(sysctl -n vm.loadavg | awk '{print $2}')
NOME_RENDER_LAZY=$lazy /usr/bin/time -l sh -c 'exec "$0" --stage=render "$1" > "$2"' "$d" "$in" "$out" 2> "$t"; rc=$?
pages=$(python3 /private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1743/bin/pages.py "$out" 2>/dev/null)
sum=$(shasum "$out" | cut -c1-12)
ph=$(grep -a 'peak_heap_mb' "$t" | awk '{print $2}')
awk -v label="$label" -v pages="$pages" -v rc="$rc" -v sum="$sum" -v l0="$l0" -v ph="$ph" '
  / real / { wall = $1; user = $3; sys = $5 }
  /peak memory footprint/ { fp = $1 / 1048576 }
  /instructions retired/ { ins = $1 / 1e9 }
  END { printf "%s\trc=%d\tpages=%d\tfp=%.0fMB\tcpu=%.2f\twall=%.1f\tins=%.2fG\tsha=%s\tload=%s\theap=%sMB\n", label, rc, pages, fp, user+sys, wall, ins, sum, l0, ph }' "$t"
grep -a -i 'panic\|oracle' "$t" | head -3
rm -f "$t"
