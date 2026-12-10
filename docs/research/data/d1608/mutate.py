#!/usr/bin/env python3
"""D1608/D1609 mutants of kin/blocklayout.kin.  mutate.py <n> applies mutant n
in place (run from the repository root); mutate.py lists them."""
import sys
M = [
 ('m1 a stretched item of a row that goes on never goes on',
  """  (if (!= (fr-at frags f (ff-break)) (fr-complete)) (return 0))
  (if (>= (fr-at frags f (ff-band-size)) 0) (return 0))""",
  """  (if (!= (fr-at frags f (ff-break)) 99) (return 0))
  (if (>= (fr-at frags f (ff-band-size)) 0) (return 0))"""),
 ('m2 a flex or grid container item never goes on',
  """    (if (or (== inner (it-flex)) (== inner (it-grid)))
      (do (cells-set""",
  """    (if (or (== inner 999) (== inner 998))
      (do (cells-set"""),
 ('m3 its consumed extent not recorded',
  """    (fr-consumed-set frags f (+ (bl-size-carried tokens boxes kb) (lu-max 0 took))))""",
  """    (fr-consumed-set frags f (* 0 took)))"""),
 ('m4 the one-line row does not ask',
  """                                    (if (== fstopped 1)
                                      (bl-item-goes-on""",
  """                                    (if (== fstopped 2)
                                      (bl-item-goes-on"""),
 ('m5 the wrapping row does not ask',
  """                                      (if (and (== fstopped 1) (== wline fsl3))""",
  """                                      (if (and (== fstopped 2) (== wline fsl3))"""),
 ('m6 the grid asks only where the area passes the cut row',
  """                      (if (and (== gocut 0) (> rend (- stop gstopped)))""",
  """                      (if (and (== gocut 0) (> rend stop))"""),
 ('m8 a band item stopped at a refused line still breaks it',
  """                    (if (== tv 2)
                      (if (== (bl-illegal-within""",
  """                    (if (== tv 3)
                      (if (== (bl-illegal-within"""),
 ('m9 a slice goes on too',
  """  (if (>= (fr-at frags f (ff-band-size)) 0) (return 0))
  (if (== (af-at facts kb (af-replaced)) 1) (return 0))""",
  """  (if (>= (fr-at frags f (ff-band-size)) 99999999) (return 0))
  (if (== (af-at facts kb (af-replaced)) 1) (return 0))"""),
]
if len(sys.argv) < 2:
    for i, m in enumerate(M): print(i + 1, m[0])
    sys.exit(0)
n = int(sys.argv[1]); name, old, new = M[n - 1]
p = 'kin/blocklayout.kin'; s = open(p).read()
assert s.count(old) == 1, name
open(p, 'w').write(s.replace(old, new)); print('applied', name)
