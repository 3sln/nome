#!/bin/sh
# q-exp.sh INPUT NAME:OPTS...: build each experiment, run it on INPUT, print its phases.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1758
in=$1; shift
for spec in "$@"; do
  name=${spec%%:*}; opts=${spec#*:}
  "$S/bin/buildexp.sh" base "$name" "$opts" | tail -1
  /usr/bin/time -p true 2>/dev/null
  t0=$(date +%s)
  r=$("$S/bin/inv.sh" "$S/bin/$name" "$S/in/$in.html" "$S/r-$name-$in.txt")
  echo "$name $in $r wall=$(( $(date +%s) - t0 ))s"
  grep -a '^mark' "$S/r-$name-$in.txt" | grep -v 'e-ranks\|e-box-rows\|e-groups-done\|e-images\|e-lattices\|e-ellipsis\|e-index\|e-paint-boxes' | awk '{printf "%s:%.0f/%.0f ", $2, $4, $6} END {print ""}'
  grep -a 'peak_heap\|footprint\|user\|sys' "$S/r-$name-$in.txt" | tr -s ' ' | tr '\n' ' '; echo
done
echo QDONE
