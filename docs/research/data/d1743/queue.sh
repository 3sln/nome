#!/bin/sh
# queue.sh OUT SPEC...: SPEC is input:hosts:arms (hosts rust,go; arms base,new); one run each, interleaved per host.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1743
out=$1; shift
for spec in "$@"; do
  i=${spec%%:*}; rest=${spec#*:}; hosts=${rest%%:*}; arms=${rest#*:}
  for h in $(echo $hosts | tr , ' '); do
    for arm in $(echo $arms | tr , ' '); do
      free=$(df -g / | awk 'NR==2{print $4}')
      if [ "$free" -lt 2 ]; then echo "STOP disk $free GB before $i $h $arm" >> "$out"; echo QUEUE-DONE >> "$out"; exit 1; fi
      "$S/mem.sh" "$i $h $arm" "$S/$arm/driver-$h" "$S/in/$i.html" "$S/m-$arm.txt" >> "$out"
    done
    if [ -f "$S/m-base.txt" ] && [ -f "$S/m-new.txt" ]; then
      if cmp -s "$S/m-base.txt" "$S/m-new.txt"; then echo "  same $i $h" >> "$out"; else echo "  DIFF $i $h" >> "$out"; fi
    fi
    rm -f "$S/m-base.txt" "$S/m-new.txt"
  done
done
echo QUEUE-DONE >> "$out"
