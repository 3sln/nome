#!/bin/sh
# mem2.sh LABEL DRIVER INPUT OUT: one render (lazy path), /usr/bin/time -l; one line:
# footprint, CPU (user+sys), instructions, sha, the live-heap peak and the phase it fell in
# (a peak-* driver's marks), pages (qpdf).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1774
label=$1; d=$2; in=$3; out=$4
export NOME_LIMIT_STAGE_MS=3000000
t=$(mktemp $S/t.XXXXXX)
l0=$(sysctl -n vm.loadavg | awk '{print $2}')
NOME_RENDER_LAZY=1 /usr/bin/time -l sh -c 'exec "$0" --stage=render "$1" > "$2"' "$d" "$in" "$out" 2> "$t"; rc=$?
pages=$(python3 $S/bin/pages.py "$out" 2>/dev/null)
sum=$(shasum "$out" | cut -c1-12)
ph=$(grep -a '^peak_heap_mb' "$t" | awk '{print $2}')
at=$(grep -a '^mark ' "$t" | awk 'BEGIN{m=0} { if ($4+0 > m) { m = $4+0; w = $2 } } END { if (m > 0) printf "%s:%.0f", w, m }')
awk -v label="$label" -v pages="$pages" -v rc="$rc" -v sum="$sum" -v l0="$l0" -v ph="$ph" -v at="$at" '
  / real / { wall = $1; user = $3; sys = $5 }
  /peak memory footprint/ { fp = $1 / 1048576 }
  /instructions retired/ { ins = $1 / 1e9 }
  END { printf "%s\trc=%d\tpages=%s\tfp=%.0fMB\tcpu=%.2f\twall=%.1f\tins=%.2fG\tsha=%s\tload=%s\theap=%sMB\tpeak-before=%s\n", label, rc, pages, fp, user+sys, wall, ins, sum, l0, ph, at }' "$t"
grep -a -i 'panic\|oracle' "$t" | head -3
cp "$t" "$S/last-$(echo $label | tr ' /' '__').err"
rm -f "$t"
