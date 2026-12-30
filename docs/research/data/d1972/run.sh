#!/bin/bash
# D1972: D1963's run.sh plus a line of window samples and declines.
# D1942 (D1914's run.sh; D1901's) one measurement (D1894's run.sh): run.sh LABEL HOST FORM INPUT
#   HOST rust|go (the probes) or cli (the packaged Rust CLI, --offline)
#   FORM win (default eager-window-pages, 128) or whole (eager-window-pages=1000000)
# Probe PDFs stream through a FIFO into pdfsum.py; the CLI's file is summed then deleted.
# A watcher kills the run (its own child PID only) past 12 GB RSS (whole) or 20 GB (windowed).
# Rust adds mapped_peak (port::mapped_bytes) and both_peak (heap + mapped, 20 ms sampler; D1895).
S=${S:?}; label=$1; host=$2; form=$3; in=$4
if [ "$form" = whole ]; then wp=1000000; cap=11718750; else wp=128; cap=19531250; fi
t=$S/t-$label-$host-$form; rm -f $t.*
export NOME_LIMIT_STAGE_MS=28800000 SAMPLE_MS=20
if [ "$host" = cli ]; then
  out=$S/out-$label.pdf
  if [ "$form" = whole ]; then extra="--setting eager-window-pages=1000000"; else extra=""; fi
  /usr/bin/time -l "$S/bin/${CLI:-nome}" --offline $extra "$in" -o "$out" > $t.out 2> $t.err &
else
  mkfifo $t.fifo
  python3 $S/src/pdfsum.py $t.fifo > $t.sum &
  sumpid=$!
  if [ "$host" = go ]; then
    GOGC=20 GOMEMLIMIT=${GOMEMLIMIT:-12500MiB} NOME_SETTING_EAGER_WINDOW_PAGES=$wp /usr/bin/time -l $S/bin/${GBIN:-gpeak} "$in" $t.fifo > $t.out 2> $t.err &
  else
    NOME_SETTING_EAGER_WINDOW_PAGES=$wp /usr/bin/time -l $S/bin/${RBIN:-rpeak} "$in" $t.fifo > $t.out 2> $t.err &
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
mp=$(awk '/^mapped_peak_mb/{print $2}' $t.err); bp=$(awk '/^both_peak_mb/{print $2}' $t.err)
err=$(grep -a '^err=\|^ok=' $t.err | head -1 | cut -c1-120)
echo "$label $host $form rc=$rc killed=$killed watch_rss_MiB=$((maxrss/1024)) $(cat $t.sum) cpu_s=$(echo "$user + $sys" | bc) real_s=$real peak_heap_MiB=${heap:-na} mapped_MiB=${mp:-na} both_MiB=${bp:-na} maxrss_MiB=$(echo "scale=1; ${rss:-0}/1048576" | bc) footprint_MiB=$(echo "scale=1; ${fp:-0}/1048576" | bc) instr_G=$(echo "scale=1; ${ins:-0}/1000000000" | bc) load=$(uptime | sed 's/.*averages: //' | cut -d' ' -f1) $err" >> $S/measurements.txt
grep -a -i 'error\|panic\|refus' $t.err | head -3 >> $S/errors.txt
echo "  $label $host $form windows=$(grep -ac '^sample win' $t.err) $(grep -a '^decline' $t.err | sort | uniq -c | tr '\n' ';')" >> $S/measurements.txt
rm -f $t.out $t.pid
grep -a "^mark" $t.err | sed "s|^|  $label $host $form |" >> $S/measurements.txt; grep -a "^sample win" $t.err | head -3 >> $S/measurements.txt; grep -a "^grow" $t.err | sed "s|^|  $label $host $form |" >> $S/measurements.txt; grep -a "^sample win" $t.err | tail -2 | sed "s|^|  $label $host $form |" >> $S/measurements.txt
