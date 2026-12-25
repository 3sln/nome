#!/bin/bash
# m.sh LABEL BIN INPUT [ENV=V ...] -> one line in $S/m.txt: rss, footprint, cpu, instr, peak live, sha
S=/private/tmp/claude-501/s/268018980778/scratchpad/d1895; label=$1; bin=$2; in=$3; shift 3
t=$S/t-$label; rm -f $t.*; mkfifo $t.fifo
python3 $S/src/pdfsum.py $t.fifo > $t.sum & sp=$!
env NOME_LIMIT_STAGE_MS=14400000 SAMPLE_MS=${SAMPLE_MS:-5} "$@" /usr/bin/time -l $S/bin/$bin $S/in/$in $t.fifo > /dev/null 2> $t.err
rc=$?; wait $sp; rm -f $t.fifo
u=$(awk '/ user /{print $3}' $t.err|tail -1); s=$(awk '/ sys/{print $5}' $t.err|tail -1)
rss=$(awk '/maximum resident set size/{print $1}' $t.err); fp=$(awk '/peak memory footprint/{print $1}' $t.err)
ins=$(awk '/instructions retired/{print $1}' $t.err); heap=$(awk '/peak_heap_mb/{print $2}' $t.err); mp=$(awk '/mapped_peak_mb/{print $2}' $t.err); bp=$(awk '/both_peak_mb/{print $2}' $t.err)
echo "$label $bin $in $* rc=$rc $(cat $t.sum) cpu_s=$(echo "$u + $s"|bc) live_MiB=$heap mapped_MiB=${mp:-na} both_MiB=${bp:-na} rss_MiB=$(echo "scale=1;$rss/1048576"|bc) fp_MiB=$(echo "scale=1;$fp/1048576"|bc) instr_G=$(echo "scale=1;$ins/1000000000"|bc) load=$(uptime|sed 's/.*averages: //'|cut -d' ' -f1)" >> $S/m.txt
