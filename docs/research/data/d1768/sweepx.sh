#!/bin/sh
# sweep.sh OUT LIST DRIVER... : every input of LIST through each driver; see sweepfnx.sh.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1768
out=$1; list=$2; shift 2
cd "$S"
xargs -P 6 -I{} sh -c '. '"$S"'/sweepfnx.sh; f=$1; shift; one "$f" "$@"' _ {} "$@" < "$list" > "$out" 2>&1
echo SWEEP-DONE >> "$out"
