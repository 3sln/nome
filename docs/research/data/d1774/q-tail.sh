#!/bin/sh
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1774
out=$S/q-tail.txt
$S/bin/mem2.sh "single10000 rust new" $S/bin/peak-new $S/in/single10000.html $S/m-t.txt >> $out; rm -f $S/m-t.txt
$S/bin/mem2.sh "single20000 rust base" $S/bin/peak-base $S/in/single20000.html $S/m-t.txt >> $out; rm -f $S/m-t.txt
echo TAIL-DONE >> $out
