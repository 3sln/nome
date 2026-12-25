#!/bin/sh
# heaprun.sh ARM INPUT...: one render each (NOME_RENDER_LAZY=1, the integer stream hashed and
# discarded), Rust then Go (GOGC=20): label, live-heap peak MB, pages-free sha, CPU, footprint.
S=${D1888_SCRATCH:?}
a=$1; shift
export NOME_LIMIT_STAGE_MS=7200000 NOME_RENDER_LAZY=1 NOME_SETTING_EAGER_WINDOW_PAGES=1000000
for n in "$@"; do
  for h in rust go; do
    t=$(mktemp $S/t.XXXXXX)
    if [ $h = go ]; then g=20; else g=; fi
    GOGC=${g:-100} /usr/bin/time -l sh -c 'exec "$0" --stage=render "$1" | shasum | cut -c1-16 > "$2.sha"' "$S/bin/heap-$h-$a" "$S/in/$n.html" "$t" 2> "$t.err"
    rc=$?
    ph=$(grep -a '^peak_heap_mb' "$t.err" | tail -1 | awk '{print $2}')
    awk -v l="$n $h $a" -v rc=$rc -v ph="$ph" -v sha="$(cat $t.sha)" '
      / real / { user = $3; sys = $5 } /peak memory footprint/ { fp = $1 / 1048576 } /instructions retired/ { ins = $1 / 1e9 }
      END { printf "%s\trc=%d\theap=%sMB\tfp=%.0fMB\tcpu=%.2f\tins=%.2fG\tsha=%s\n", l, rc, ph, fp, user + sys, ins, sha }' "$t.err"
    rm -f "$t" "$t.err" "$t.sha"
  done
done
