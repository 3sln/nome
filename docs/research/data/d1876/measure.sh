#!/bin/sh
# D1876 measurements, one render at a time: CASE HOST FORM; appends a line.
D=${D:?scratch dir holding l2000-auto.html, l10000-auto.html, gpeakbin and rmin-bin}
out=$D/measurements.txt
run() { # case host form
  c=$1; h=$2; f=$3
  in=$D/l$c-auto.html
  if [ "$f" = whole ]; then pages=1000000; else pages=128; fi
  if [ "$h" = go ]; then
    bin="$D/gpeakbin"; env="GOMEMLIMIT=12500MiB"
  else
    bin="$D/rmin-bin"; env=""
  fi
  /usr/bin/time -lp env $env NOME_LIMIT_STAGE_MS=7200000 NOME_SETTING_EAGER_WINDOW_PAGES=$pages "$bin" "$in" $D/out-$c-$h-$f.pdf > $D/time-$c-$h-$f.txt 2>&1
  rc=$?
  user=$(awk '/^user/ {print $2}' $D/time-$c-$h-$f.txt)
  sys=$(awk '/^sys/ {print $2}' $D/time-$c-$h-$f.txt)
  foot=$(awk '/peak memory footprint/ {print $1}' $D/time-$c-$h-$f.txt)
  peak=$(grep -o 'peak_heap_[mM][a-zA-Z]* [0-9.]*\|peak_heap_MiB=[0-9.]*' $D/time-$c-$h-$f.txt | tr '=' ' ' | awk '{print $2}' | tail -1)
  sha=$(shasum -a 256 $D/out-$c-$h-$f.pdf | cut -c1-16)
  pages_n=$(grep -c "/Type /Page$\|/Type /Page " $D/out-$c-$h-$f.pdf 2>/dev/null)
  echo "ledger-$c $h $f rc=$rc sha256=$sha cpu_s=$(echo "$user + $sys" | bc) peak_heap_MiB=$peak footprint_MB=$(echo "scale=1; $foot/1000000" | bc)" >> $out
  rm -f $D/out-$c-$h-$f.pdf.keep
}
for job in "$@"; do
  set -- $(echo $job | tr ':' ' ')
  run $1 $2 $3
done
echo done >> $D/measure.done
