#!/bin/sh
# D1914 measurement queue, one render at a time (run.sh's watcher).
S=/private/tmp/claude-501/s/268018980778/scratchpad/d1914; export S; cd $S
GBIN=gpeak-main ./run.sh g10000-main go win $S/l10000.html
GBIN=gpeak-new ./run.sh g10000-new go win $S/l10000.html
RBIN=rnew2-trace ./run.sh t10000-new2 rust win $S/l10000.html
RBIN=rnew2-trace ./run.sh t50000-new2 rust win $S/l50000.html
echo queue-done >> $S/measurements.txt
