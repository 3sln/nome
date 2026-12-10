#!/bin/sh
# D1610 curve: interleaved before/after where both run.
cd "$(dirname "$0")"
M=../../../../bench/stress/measure.sh  # binaries and financial.py inputs beside this script
L="--limit nodes=100000000 --limit stage-ms=100000000"
# single collapsed (the owner's table)
for s in s250 s500 s1000 s2000; do
  sh $M rust-before-$s o.pdf ./nome-before $s.html -o o.pdf $L 2>/dev/null
  sh $M rust-after-$s o.pdf ./nome-after $s.html -o o.pdf $L 2>/dev/null
  sh $M go-before-$s o.pdf ./go-before $s.html o.pdf 2>/dev/null
  sh $M go-after-$s o.pdf ./go-after $s.html o.pdf 2>/dev/null
done
sh $M rust-after-s4000 o.pdf ./nome-after s4000.html -o o.pdf $L 2>/dev/null
# separate borders: the table layout alone (tl-cell-borders is ST2's)
for s in s250 s500 s1000 s2000; do
  sh $M rust-before-sep-$s o.pdf ./nome-before sep-$s.html -o o.pdf $L 2>/dev/null
  sh $M rust-after-sep-$s o.pdf ./nome-after sep-$s.html -o o.pdf $L 2>/dev/null
  sh $M go-before-sep-$s o.pdf ./go-before sep-$s.html o.pdf 2>/dev/null
  sh $M go-after-sep-$s o.pdf ./go-after sep-$s.html o.pdf 2>/dev/null
done
for p in p100 p250 p500 p1000 p2000; do
  sh $M rust-after-sep-$p o.pdf ./nome-after sep-$p.html -o o.pdf $L 2>/dev/null
done
for p in p100 p250 p500 p1000; do
  sh $M go-after-sep-$p o.pdf ./go-after sep-$p.html o.pdf 2>/dev/null
done
rm -f o.pdf
echo DONE
