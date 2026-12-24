#!/bin/sh
S=${D1854_SCRATCH:?}; R=${NOME_REPO:?}
export NOME_LIMIT_STAGE_MS=3000000
for n in book96 book24; do NOME_RENDER_LAZY=1 $S/bin/census-base --stage=render --base=file:///book/ --root=$R/test $S/in/$n.html 2> $S/cen/$n.err >/dev/null; grep -a '^census ' $S/cen/$n.err > $S/cen/$n.txt; rm $S/cen/$n.err; done
i=0; for f in $S/small/*.html; do i=$((i+1)); NOME_RENDER_LAZY=1 $S/bin/census-base --stage=render --base=file:///book/ --root=$R/test $f 2> $S/cen/s.err > /dev/null; grep -a '^census ' $S/cen/s.err > $S/cen/small-$i.txt; done; rm -f $S/cen/s.err
NOME_RENDER_LAZY=1 $S/bin/census-base --stage=render $S/in/single2000.html 2> $S/cen/single.err > /dev/null; grep -a '^census ' $S/cen/single.err > $S/cen/single2000.txt; rm $S/cen/single.err
echo DONE
