#!/usr/bin/env python3
"""D1603/D1604 mutants of kin/blocklayout.kin.  mutate.py <n> applies mutant n
in place (run from the repository root); mutate.py lists them."""
import sys
M = [
 ('m1 bl-row-item-at never lays out at the stretched size',
  '''  (if (== (bl-flex-fits frags links results struts kidbuf boxes kids facts cands
                        model flts brk lines tokens intr heights kid avail room
                        forced mode dir)
          1)''',
  '''  (if (== (bl-flex-fits frags links results struts kidbuf boxes kids facts cands
                        model flts brk lines tokens intr heights kid avail room
                        forced mode dir)
          2)'''),
 ('m2 the stretched layout not clamped to the room',
  '''          (cells-set frags (+ (* f (fr-stride)) (ff-block-size)) room)))''',
  '''          (cells-set frags (+ (* f (fr-stride)) (ff-block-size)) (fr-at frags f (ff-block-size)))))'''),
 ('m3 bl-flex-fits ignores where the content ends',
  '''        ^I32 ok (bl-content-within frags links f room)]''',
  '''        ^I32 ok (bl-content-within frags links f (lu-none))]'''),
 ('m4 bl-flex-fits takes an item holding a forced break',
  '''  (if (== (bl-inner-forced boxes kids facts brk kid 0) 1) (return 0))''',
  '''  (if (== (bl-inner-forced boxes kids facts brk kid 0) 2) (return 0))'''),
 ('m5 a flex row past its last line not answered empty',
  '''      (if (and (== resumed 1) (and (== finside 0) (and (> l0 0) (>= l0 nlines))))''',
  '''      (if (and (== resumed 2) (and (== finside 0) (and (> l0 0) (>= l0 nlines))))'''),
 ('m6 a grid item not given its area size',
  '''                                (if (<= (+ wrow wr1) (cells-len gorig))''',
  '''                                (if (< (+ wrow wr1) 0)'''),
 ('m7 no band split between rows',
  '''                  (if (> gbl r0)''',
  '''                  (if (> gbl 100000)'''),
 ('m8 a forced line a spanning item crosses ignored',
  '''                (if (> gfl r0)''',
  '''                (if (> gfl 100000)'''),
 ('m9 the items spanning a forced line not cut at it',
  '''                            (if (>= gcutroom 0)''',
  '''                            (if (>= gcutroom 100000)'''),
 ('m10 a split line forgets the stretched size',
  '''                (if (!= sforced (lu-none))''',
  '''                (if (== sforced 1)'''),
 ('m11 the wrapping-line guard dropped',
  '''                          (set tok 0)))
                      (if (== tv 2) (set tbroke 1)))))))))''',
  '''                          (set tbroke tbroke)))
                      (if (== tv 2) (set tbroke 1)))))))))'''),
 ('m12 the wrapping window lays it out at its content size',
  '''                                      (set wfx wforced))''',
  '''                                      (set wfx (lu-none)))'''),
]
if len(sys.argv) < 2:
    for i, m in enumerate(M): print(i + 1, m[0])
    sys.exit(0)
n = int(sys.argv[1]); name, old, new = M[n - 1]
p = 'kin/blocklayout.kin'; s = open(p).read()
assert s.count(old) == 1, name
open(p, 'w').write(s.replace(old, new)); print('applied', name)
