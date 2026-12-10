#!/bin/sh
# bench/stress/measure.sh <label> <out.pdf> <command...>
# One render under /usr/bin/time -l (D1607): prints one tab-separated line
#   label  user+sys-CPU-s  wall-s  peak-RSS-MB  pages  PDF-MB  load-start  load-end  rc
#   peak-footprint-MB  instructions-G
# CPU time is the headline (the machine is loaded); the load averages (1 min)
# bracket the run. On a machine under memory pressure macOS compresses and
# swaps pages, so the RSS undercounts; the footprint (phys_footprint, which
# counts compressed pages) does not. Instructions retired are the least
# load-dependent number. Research harness, not a gate.
label=$1; out=$2; shift 2
t=$(mktemp "${TMPDIR:-/tmp}/nome-measure.XXXXXX")
l0=$(sysctl -n vm.loadavg | awk '{print $2}')
/usr/bin/time -l "$@" > /dev/null 2> "$t"; rc=$?
l1=$(sysctl -n vm.loadavg | awk '{print $2}')
pages=$(qpdf --show-npages "$out" 2> /dev/null || echo 0)
awk -v label="$label" -v pages="$pages" -v l0="$l0" -v l1="$l1" -v rc="$rc" -v out="$out" '
  / real / { wall = $1; user = $3; sys = $5 }
  /maximum resident set size/ { rss = $1 / 1048576 }
  /peak memory footprint/ { fp = $1 / 1048576 }
  /instructions retired/ { ins = $1 / 1e9 }
  END { cmd = "wc -c < \"" out "\" 2>/dev/null"; cmd | getline bytes; close(cmd)
        printf "%s\t%.2f\t%.2f\t%.0f\t%d\t%.1f\t%s\t%s\t%d\t%.0f\t%.1f\n", label, user + sys, wall, rss, pages, bytes / 1048576, l0, l1, rc, fp, ins }' "$t"
grep -v -E '^ +[0-9]+ +[a-z]|real|^$' "$t" | head -5 >&2
rm -f "$t"
