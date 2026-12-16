D1768/D1769 (research note bulk-generators-spike-2026-12.md section 23). Scratch scripts as run; paths
inside them are the worker's scratch directory and worktree.

buildgo.sh REPO OUT ORACLE   the Go driver (kin/scripts/driver.go) from REPO's gen/go + host/go, with
                             `rn-bg-oracle` flipped to 1 when ORACLE=1 (as kin/scripts/bg-stream does);
                             PATCH/PATCHF/PATCHMARK apply a perl probe to one emitted file.
sweep.sh / sweepfn.sh        every tracked test input (git ls-files test, *.html: 1,527) through
                             base-plain (main 4468d4fd3), new-plain and new-oracle: rc and output sha16
                             each, same/DIFF, the first panic.  -> sweep.txt (1,527 same, 0 panics)
sweepx.sh / sweepfnx.sh      the same with $EXTRA (--setting=pdf-ua=yes), new-plain and new-oracle.
                             -> sweep-tagged.txt (238 rendered, 1,289 refused both ways, all same, 0 panics)
cls1.sh / classes.sh         per input, the page classes from the probe build: new-oracle with
                               PATCHF=emitloop/emitloop.go PATCHMARK=D1768probe
                               PATCH='s/(\t+)(var split int32 = EpMarginSplit\(tape, mlen, msuf\)\n)/$1$2$1if split < 0 { println("D1768probe refused", mlen) }\n/;
                                      s/(\t+)(EpLowerParts\(tape, split, lbody[^\n]*\n)/$1$2$1println("D1768probe split", split, mlen, lst.V[4], len(held.V))\n/'
                             margin = pages split at margin boxes they have, nomargin = pages with none
                             (split at the end), refused = margin boxes rewritten (one part), open = a
                             group open at the cut, held = bodies held and finished.
                             -> classes.txt (4,052 pages: 119 margin, 3,933 none, 0 refused, 0 open, 4,052
                             held), classes-tagged.txt (3,843 pages, 119 margin, 0 refused, 0 open)
split.html                   the split-parts input kin/scripts/bg-stream carries.
mutants.py / runmut.sh       the nine mutants (kin, emitted with the stamp deleted, confirmed in gen/go,
                             restored by git checkout) and their runner. -> mutants.txt (9 of 9 RED)
bench.sh                     base vs new Go drivers interleaved, CPU user+sys. -> bench.txt
