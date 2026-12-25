#!/bin/bash
# D1897 one measurement (D1894's run.sh): run.sh LABEL HOST FORM INPUT
#   HOST rust|go (the probes here)
#   FORM win (default eager-window-pages, 128: EW2's byte route for a ledger),
#        whole (eager-window-pages=1000000) or loop (EW5's window loop forced,
#        production windows, NOME_PROBE_LOOP=1)
# Output streamed through a FIFO into pdfsum.py (sha256, bytes, page objects) for the probes;
# the CLI writes a file (it renames a part file), summed then deleted. A watcher kills the
# run (its own PID only) past RSS_CAP_KB resident. Appends one line to $S/measurements.txt.
S=${S:?}; label=$1; host=$2; form=$3; in=$4
cap=${RSS_CAP_KB:-12000000}
if [ "$form" = whole ]; then wp=1000000; else wp=128; fi
if [ "$form" = loop ]; then export NOME_PROBE_LOOP=1; fi
t=$S/t-$label-$host-$form; rm -f $t.*
export NOME_LIMIT_STAGE_MS=14400000
if [ "$host" = cli ]; then
  out=$S/out-$label.pdf
  if [ "$form" = whole ]; then extra="--setting eager-window-pages=1000000"; else extra=""; fi
  /usr/bin/time -l "$S/bin/nome" --offline $extra "$in" -o "$out" > $t.out 2> $t.err &
else
  mkfifo $t.fifo
  python3 $S/src/pdfsum.py $t.fifo > $t.sum &
  sumpid=$!
  if [ "$host" = go ]; then
    GOGC=20 GOMEMLIMIT=${GOMEMLIMIT:-12500MiB} NOME_SETTING_EAGER_WINDOW_PAGES=$wp /usr/bin/time -l $S/bin/gpeak$TAG "$in" $t.fifo > $t.out 2> $t.err &
  else
    NOME_SETTING_EAGER_WINDOW_PAGES=$wp /usr/bin/time -l $S/bin/rpeak$TAG "$in" $t.fifo > $t.out 2> $t.err &
  fi
fi
tpid=$!
echo "$tpid" > $t.pid
maxrss=0; killed=0
for i in $(seq 1 30000); do
  kill -0 $tpid 2>/dev/null || break
  c=$(pgrep -P $tpid | head -1)
  if [ -n "$c" ]; then
    r=$(ps -o rss= -p $c 2>/dev/null | tr -d ' ')
    [ -n "$r" ] && [ "$r" -gt "$maxrss" ] && maxrss=$r
    if [ -n "$r" ] && [ "$r" -gt "$cap" ]; then kill $c; killed=1; fi
  fi
  sleep 2
done
wait $tpid; rc=$?
if [ "$host" = cli ]; then
  if [ -f "$out" ]; then python3 $S/src/pdfsum.py "$out" > $t.sum; rm -f "$out"; else echo "sha256=none bytes=0 pages=0" > $t.sum; fi
else
  wait $sumpid; rm -f $t.fifo
fi
user=$(awk '/ user /{print $3}' $t.err | tail -1); sys=$(awk '/ sys/{print $5}' $t.err | tail -1)
real=$(awk '/ real /{print $1}' $t.err | tail -1)
rss=$(awk '/maximum resident set size/{print $1}' $t.err)
fp=$(awk '/peak memory footprint/{print $1}' $t.err)
ins=$(awk '/instructions retired/{print $1}' $t.err)
heap=$(grep -aio 'peak_heap_m[a-zA-Z]*[ =][0-9.]*' $t.err | tr '=' ' ' | awk '{print $2}' | tail -1)
mapped=$(awk '/mapped_peak_mb/{print $2}' $t.err)
wins=$(grep -ao 'windows=[^ ]*' $t.err | head -1)
err=$(grep -a '^err=\|^ok=' $t.err | head -1 | cut -c1-120)
echo "$label $host $form rc=$rc killed=$killed $(cat $t.sum) cpu_s=$(echo "$user + $sys" | bc) real_s=$real peak_heap_MiB=${heap:-na} mapped_MiB=${mapped:-na} ${wins:-windows=na} maxrss_MiB=$(echo "scale=1; $rss/1048576" | bc) footprint_MiB=$(echo "scale=1; $fp/1048576" | bc) instr_G=$(echo "scale=1; $ins/1000000000" | bc) load=$(uptime | sed 's/.*averages: //' | cut -d' ' -f1) $err" >> $S/measurements.txt
grep -a -i 'error\|panic\|refus' $t.err | head -3 >> $S/errors.txt
rm -f $t.out $t.pid
[ "$rc" = 0 ] && rm -f $t.err
