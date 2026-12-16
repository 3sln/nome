#!/usr/bin/env python3
"""mutate.py N: apply mutant N to the worktree's kin sources (exactly one site each). mutate.py list."""
import sys
W='/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ac4d15abba0d16836/'
M=[
 # m0: (80) a broken minimum's fragment not filled
 ('kin/blocklayout.kin','''  (if (== fills 1)
    (if (!= room (lu-none))
      (return room)))''','''  (if (== fills 7)
    (if (!= room (lu-none))
      (return room)))'''),
 # m1: (80) a minimum box's pending finish never ends past its end
 ('kin/blocklayout.kin','''    (if (<= (+ reach edge) room) (return 0))
    (return 1)))''','''    (if (<= (+ reach edge) room) (return 0))
    (return 0)))'''),
 # m2: (80) nothing consumed at a pending finish AT the end
 ('kin/blocklayout.kin','''    (if (<= took 0) (return 0))
    (return (+ carried took))))''','''    (if (<= took 0) (return 0))
    (return 0)))'''),
 # m3: (80) the continuation's floats not held
 ('kin/blocklayout.kin','''    (if (> held sized) (return held))
    (return sized)))''','''    (if (> held (+ sized 100000000)) (return held))
    (return sized)))'''),
 # m4: (79) a float never carries its definite size
 ('kin/blocklayout.kin','''  (if (== (bx-at boxes box (bf-inner)) (it-flow)) (return 1))
  (if (== (bx-at boxes box (bf-inner)) (it-flow-root)) (return 1))
  (return 0))''','''  (if (== (bx-at boxes box (bf-inner)) (it-flow)) (return 0))
  (if (== (bx-at boxes box (bf-inner)) (it-flow-root)) (return 1))
  (return 0))'''),
 # m5: (79) the float's carry never asked by the size path
 ('kin/blocklayout.kin','''      (if (or (== (bl-float-carries boxes facts model box) 0)
              (!= kind (bk-type-page)))
        (return 0))))''','''      (if (or (== (bl-float-carries boxes facts model box) 7)
              (!= kind (bk-type-page)))
        (return 0))))'''),
 # m6: (79) a root holding a broken float ends under its first part
 ('kin/blocklayout.kin','''  (if (<= (bl-edge-end model brk box (fr-complete)) 0) (return 0))
  (return 1))

;; D1746''','''  (if (<= (bl-edge-end model brk box (fr-complete)) 0) (return 0))
  (return 0))

;; D1746'''),
 # m7: (82) the inline-block placed with the first slice only
 ('kin/round.kin','''                      (if (< psize 0)
                        (set p n0))''','''                      (if (< psize 999999999)
                        (set p n0))'''),
 # m8: (82) no band for a slice's inline-block
 ('kin/round.kin','''                      (if (>= psize 0)
                        (let [^I32 off''','''                      (if (>= psize 999999999)
                        (let [^I32 off'''),
]
if sys.argv[1]=='list':
    for i,m in enumerate(M): print(i, m[1].splitlines()[0][:70])
    sys.exit()
f,a,b=M[int(sys.argv[1])]
s=open(W+f).read()
assert s.count(a)==1, ('sites', s.count(a))
open(W+f,'w').write(s.replace(a,b))
print('applied', sys.argv[1])
