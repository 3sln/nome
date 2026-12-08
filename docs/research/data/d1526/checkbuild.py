#!/usr/bin/env python3
# checkbuild.py <repo>: D1526's check build. Every read of a dense row's keyword
# id (`ut-row-word`, `ut-row-kw`) also asks `kw-index` / `kw-id` of the row's
# text and, on any disagreement, reads cell -1000000 of an empty arena: a
# panic in Go and Rust, an index exception in Java and C#. A render that
# reaches a disagreeing read fails, so an inventory of this build that is
# byte-identical to main says no read disagreed on the corpus.
import sys
p = sys.argv[1] + '/kin/usedtext.kin'
s = open(p).read()
old = """  (return (kw-of-id table (cells-at rows (+ i 3)))))"""
new = """  (let [^I32 cka (kw-of-id table (cells-at rows (+ i 3)))
        ^I32 ckat (cells-at rows i)
        ^I32 ckb (kw-index t ckat (+ ckat (cells-at rows (+ i 1))) table)]
    (if (!= cka ckb) (return (cells-at (new-cells) -1000000)))
    (return cka)))"""
assert s.count(old) == 1
s = s.replace(old, new)
old = """  (if (>= slot 125) (return -1))
  (return (cells-at rows (+ i 3))))"""
new = """  (if (>= slot 125) (return -1))
  (let [^I32 ckat (cells-at rows i)]
    (if (!= (cells-at rows (+ i 3)) (kw-id t ckat (+ ckat (cells-at rows (+ i 1)))))
      (return (cells-at (new-cells) -1000000))))
  (return (cells-at rows (+ i 3))))"""
assert s.count(old) == 1
s = s.replace(old, new)
open(p, 'w').write(s)
print('check build applied')
