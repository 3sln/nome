#!/bin/bash
# run.sh LABEL BIN INPUT: one render, its PDF through a FIFO into shasum; /usr/bin/time -l's counts.
# A watcher kills the run (its own child only) past 20 GB RSS.
M=/private/tmp/claude-501/s/268018980778/scratchpad/d2011/meas; label=$1; bin=$2; in=$3
t=$M/t-$label; rm -f $t.*
mkfifo $t.fifo
shasum -a 256 < $t.fifo > $t.sum &
sumpid=$!
export NOME_LIMIT_STAGE_MS=28800000
case "$bin" in *g-*) export GOGC=20 GOMEMLIMIT=12500MiB ;; esac
/usr/bin/time -l "$bin" "$in" $t.fifo > $t.out 2> $t.err &
tpid=$!
maxrss=0
while kill -0 $tpid 2>/dev/null; do
  c=$(pgrep -P $tpid | head -1)
  if [ -n "$c" ]; then
    r=$(ps -o rss= -p $c 2>/dev/null | tr -d ' ')
    [ -n "$r" ] && [ "$r" -gt "$maxrss" ] && maxrss=$r
    if [ -n "$r" ] && [ "$r" -gt 19531250 ]; then kill $c; echo killed >> $t.err; fi
  fi
  sleep 2
done
wait $tpid; rc=$?
wait $sumpid; rm -f $t.fifo
user=$(awk '/ user /{print $3}' $t.err | tail -1); sys=$(awk '/ sys/{print $5}' $t.err | tail -1)
real=$(awk '/ real /{print $1}' $t.err | tail -1)
rss=$(awk '/maximum resident set size/{print $1}' $t.err)
fp=$(awk '/peak memory footprint/{print $1}' $t.err)
ins=$(awk '/instructions retired/{print $1}' $t.err)
dec=$(grep -a "decline=" $t.err | tail -1 | tr '\n' ' ')
heap=$(grep -ao 'peak_heap_MiB=[0-9.]*' $t.err | tail -1)
echo "$label rc=$rc real=$real user=$user sys=$sys maxrss_b=$rss footprint_b=$fp instr=$ins $dec $heap sha=$(cut -c1-16 $t.sum) load=$(uptime | sed 's/.*averages: //')" | tee -a $M/results.txt
