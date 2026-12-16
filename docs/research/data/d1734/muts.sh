#!/bin/sh
# muts.sh: D1734/D1735 mutants, each baked into a Go oracle driver, run on three flow inputs.
S=${SCRATCH:?set SCRATCH to a scratch dir holding in/ and the oracle build scripts}
R=${REPO:?set REPO to the nome checkout}
export GOCACHE=$R/.cache/go-build
run() {
  name=$1
  MUTF=$2 MUT=$3 "$R/kin/scripts/cap" 400 "$S/buildmut.sh" "$R" "$S/mut-$name" > "$S/mut-$name.build" 2>&1
  for f in "$S/in/split200.html" "$S/in/single500.html" "$R/test/driver/render/page-groups.html"; do
    "$R/kin/scripts/cap" 300 "$S/mut-$name" --stage=render "$f" > "$S/mut-out.txt" 2> "$S/mut-err.txt"
    rc=$?
    echo "$name $(basename "$f") rc=$rc $(grep -a -m1 'D173[45]\|panic:' "$S/mut-err.txt" | cut -c1-120) marks=$(head -1 "$S/mut-$name.build")"
  done
}
run return flowpage/flowpage.go 's|^\treturn fgFrameApply\(model, log\)|\treturn 0 /*MUTMARK*/|'
run content flowpage/flowpage.go 's|^\tfgContent\(out, boxes, kids, root, width, dir, widths\)|\t/*MUTMARK*/| if $.==1645'
run facts footflow/footflow.go 's|^\t\tport.CellsSwap\(facts, mainFacts\)|\t\t/*MUTMARK*/| if $.==1530'
echo MUTS-DONE
