#!/usr/bin/env python3
"""mutate.py NAME: bake one D1777 mutant into kin/blocklayout.kin (run from the repo)."""
import sys
p = 'kin/blocklayout.kin'
s = open(p).read()
M = {
  # m1: the rests stay where the flex line stacked them
  'm1': ("""            (bl-col-box-size frags results (cells-at kidbuf at) 0)
            (cells-set kidbuf (+ at 2) ebs))""",
         """            (bl-col-box-size frags results (cells-at kidbuf at) 0))"""),
  # m2: a rest keeps the size the flex line gave it
  'm2': ("""            (bl-col-box-size frags results (cells-at kidbuf at) 0)
            (cells-set kidbuf (+ at 2) ebs))""",
         """            (cells-set kidbuf (+ at 2) ebs))"""),
  # m3: the cut item keeps the fragment its trial against the room gave
  'm3': ("""                          (if (== (bl-inner-forced boxes kids facts brk kb 0) 0)
                            (bl-col-box-size frags results ig sz))""",
         """                          (if (== (bl-inner-forced boxes kids facts brk kb 0) 2)
                            (bl-col-box-size frags results ig sz))"""),
  # m4: no mixed cut: a later item that does not fit keeps D1523's order
  'm4': ("""                              (if (and (and (> jn i) (< jn count))""",
         """                              (if (and (and (> jn i) (< jn 0))"""),
  # m5: the in-flow rows are not moved up to the continuation's top
  # (a first form left `d` unused: Go refused it, compile-only)
  'm5': ("""            ^I32 d (+ (- (cells-at kidbuf (+ at0 2)) ebs) yin)]""",
         """            ^I32 d yin]"""),
  # m6: an earlier slice of the first in-flow item is not shown from its end
  'm6': ("""            ^I32 d (+ (- (cells-at kidbuf (+ at0 2)) ebs) yin)]""",
         """            ^I32 d (- (cells-at kidbuf (+ at0 2)) ebs)]"""),
  # D1778 n1: an item never ends at its size (it fills the room again)
  'n1': ("""  (if (< stopped 0) (return 0))
  (if (== pending 1) (return 0))
  (if (!= kind (bk-type-page))
    (if (!= kind (bk-type-column)) (return 0)))
  (if (== room (lu-none)) (return 0))
  (if (== (bl-page-room tokens boxes) (lu-none)) (return 0))
  (if (== walking 1) (return 0))""",
         """  (if (< stopped 0) (return 0))
  (if (>= stopped 0) (return 0))
  (if (== pending 1) (return 0))
  (if (!= kind (bk-type-page))
    (if (!= kind (bk-type-column)) (return 0)))
  (if (== room (lu-none)) (return 0))
  (if (== (bl-page-room tokens boxes) (lu-none)) (return 0))
  (if (== walking 1) (return 0))"""),
  # D1778 n2: a consumed item's continuation is not spent
  'n2': ("""  (if (< carried (lu-clamp (bm-at model box (bm-block-size)))) (return 0))
  (return 1))""",
         """  (if (< carried (lu-clamp (bm-at model box (bm-block-size)))) (return 0))
  (return 0))"""),
  # D1778 n3: an item that ends here is not given its whole end edge
  'n3': ("""          ^I32 ends (lu-max ends0 iends)""",
         """          ^I32 ends (lu-max ends0 0)"""),
}
a, b = M[sys.argv[1]]
assert s.count(a) == 1, sys.argv[1]
open(p, 'w').write(s.replace(a, b))
print('applied', sys.argv[1])
