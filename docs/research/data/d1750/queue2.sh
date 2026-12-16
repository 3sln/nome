#!/bin/sh
# queue2.sh OUT SPEC...: SPEC is input:hosts (rust = the peak-* driver, go = driver-go);
# base and new interleaved, one run each, outputs compared, deleted.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1750
out=$1; shift
for spec in "$@"; do
  i=${spec%%:*}; hosts=${spec#*:}
  for h in $(echo $hosts | tr , ' '); do
    for arm in base new; do
      free=$(df -g / | awk 'NR==2{print $4}')
      if [ "$free" -lt 10 ]; then echo "STOP disk $free GB before $i $h $arm" >> "$out"; echo QUEUE-DONE >> "$out"; exit 1; fi
      if [ "$h" = rust ]; then d=$S/bin/peak-$arm; else d=$S/$arm/build/driver-$h; fi
      "$S/bin/mem2.sh" "$i $h $arm" "$d" "$S/in/$i.html" "$S/m-$arm.txt" >> "$out"
    done
    if cmp -s "$S/m-base.txt" "$S/m-new.txt"; then echo "  same $i $h" >> "$out"; else echo "  DIFF $i $h" >> "$out"; fi
    rm -f "$S/m-base.txt" "$S/m-new.txt"
  done
done
echo QUEUE-DONE >> "$out"
