#!/bin/bash
# D1950 decline probe: probe.sh LABEL go|rust win|whole INPUT -- the diag binary (gdiag / rdiag), the PDF hashed then
# deleted; one line in $S/probe.txt: declines (reason/phase/known), write windows, sha256, pages, CPU, instructions.
S=${S:-/private/tmp/claude-501/s/268018980778/scratchpad/d1950}; label=$1; host=$2; form=$3; in=$4
if [ "$form" = whole ]; then wp=1000000; else wp=128; fi
if [ "$host" = go ]; then bin=$S/bin/gdiag; else bin=$S/bin/rdiag; fi
t=$S/p-$label-$host-$form; out=$t.pdf
GOGC=20 NOME_SETTING_EAGER_WINDOW_PAGES=$wp /usr/bin/time -l $bin "$in" "$out" > $t.out 2> $t.err
rc=$?
sha=$(shasum -a 256 "$out" | cut -c1-64); bytes=$(stat -f %z "$out"); pages=$(grep -ac '/Type /Page\b' "$out" 2>/dev/null)
rm -f "$out"
dec=$(grep -a '^decline' $t.err | sort | uniq -c | sed 's/^ *//' | tr '\n' ';')
emits=$(grep -ac '^win-emit' $t.err); wins=$(grep -ac '^sample win' $t.err)
user=$(awk '/ user /{print $3}' $t.err | tail -1); sys=$(awk '/ sys/{print $5}' $t.err | tail -1)
ins=$(awk '/instructions retired/{print $1}' $t.err); rss=$(awk '/maximum resident set size/{print $1}' $t.err)
echo "$label $host $form rc=$rc declines=[${dec:-none}] go_write_windows=$emits rust_window_samples=$wins sha256=$sha bytes=$bytes pages=$pages cpu_s=$(echo "$user + $sys" | bc) instr_G=$(echo "scale=1; ${ins:-0}/1000000000" | bc) maxrss_MiB=$(echo "scale=1; ${rss:-0}/1048576" | bc) $(grep -a '^err=\|^ok=' $t.err | head -1)" | tee -a $S/probe.txt
