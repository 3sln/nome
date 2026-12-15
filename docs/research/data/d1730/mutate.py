#!/usr/bin/env python3
"""mutate.py N: apply mutant N to the worktree's kin sources (exactly one site each). mutate.py list."""
import sys
W='/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ab8a5091f6bd87e5c/'
M=[
 # m0: (78) the pending-float edge-alone stop never taken
 ('kin/blocklayout.kin','''    (if (< retreat 0)
      (if (== pending 1)
        (if (and (>= endk 0) (<= (bm-at model box (bm-min-block)) 0))''','''    (if (< retreat 0)
      (if (== pending 7)
        (if (and (>= endk 0) (<= (bm-at model box (bm-min-block)) 0))'''),
 # m1: (78) the stop taken AT the end (a pending float's token) not past it
 ('kin/blocklayout.kin','''                (set stopped (+ (bl-end-token boxes lines box) 1))
                (set pending 0))))))''','''                (set stopped (+ (bl-end-token boxes lines box) 0))
                (set pending 0))))))'''),
 # m2: (78) the margin not truncated at the stop
 ('kin/blocklayout.kin','''            (do (st-reset struts oend)
                (set lastbottom lastborder)
                (set stopped (+ (bl-end-token boxes lines box) 1))
                (set pending 0))''','''            (do (st-reset struts oend)
                (set lastbottom lastbottom)
                (set stopped (+ (bl-end-token boxes lines box) 1))
                (set pending 0))'''),
 # m3: (78) a cloned box's edge dropped on a pending float's continuation
 ('kin/blocklayout.kin','''  (if (== (bl-break-at brk box (bl-decoration)) (bk-clone))
    (return edge))
  (if (== (bl-at-end boxes lines box (bl-token-at tokens box)) 1)''','''  (if (== (bl-break-at brk box (bl-decoration)) -99)
    (return edge))
  (if (== (bl-at-end boxes lines box (bl-token-at tokens box)) 1)'''),
 # m4: (13) the reach never refused
 ('kin/blocklayout.kin','''            (if (> (quot oreach (lu-max 1 (- ncol col))) croom)
              (set oofover 1)))''','''            (if (> (quot oreach (lu-max 1 (- ncol col))) (+ croom 100000000))
              (set oofover 1)))'''),
 # m5: (13) the reach refused past its own column, not past the columns
 ('kin/blocklayout.kin','''            (if (> (quot oreach (lu-max 1 (- ncol col))) croom)''','''            (if (> (quot oreach (lu-max 1 (- col col))) croom)'''),
 # m6: (13) the unbounded measure not as tall as the reach
 ('kin/blocklayout.kin','''          (if (== croom (lu-none))
            (if (> oreach tallest)
              (set tallest oreach)))''','''          (if (== croom (lu-none))
            (if (> oreach (+ tallest 100000000))
              (set tallest oreach)))'''),
 # m7: (13) the box's block-start margin not counted
 ('kin/blocklayout.kin','''              (set end (+ (+ pbtop (af-at facts kid (af-oof-top)))
                          (+ (bl-margin (bm-at model kid (bm-margin-block-start)))''','''              (set end (+ (+ pbtop (af-at facts kid (af-oof-top)))
                          (+ (* 0 (bl-margin (bm-at model kid (bm-margin-block-start))))'''),
 # m8: (13) the containing block's border not counted (its padding box is the containing block)
 ('kin/blocklayout.kin','''            ^:mut ^I32 pbtop (+ y bstart)''','''            ^:mut ^I32 pbtop (+ y 0)'''),
 # m9: (13) a bottom inset not counted
 ('kin/blocklayout.kin','''              (if (and (== (bit-and bits 2) 2) (!= pbend (lu-none)))''','''              (if (and (== (bit-and bits 2) 99) (!= pbend (lu-none)))'''),
 # m13: (13) a resumed containing block's top taken where it resumed, not where it started
 ('kin/blocklayout.kin','''            (set pbtop (- (- y used) pstart))''','''            (set pbtop (- (- y (* 0 used)) pstart))'''),
 # m10: (13) a containing block's descendants not walked (only the column's own children)
 ('kin/blocklayout.kin','''      (while (< j last)
        ;; Bound to locals''','''      (while (< j (- last 100000000))
        ;; Bound to locals'''),
 # m11: (13) layoutfill's containing-block bit not set on the parent
 ('kin/layoutfill.kin','''                        (let [^I32 pbits (bit-or (af-at facts p (af-oof)) 4)''','''                        (let [^I32 pbits (bit-or (af-at facts p (af-oof)) 0)'''),
 # m12: (13) an auto-height box with only top counted with its auto size (the definite guard)
 ('kin/blocklayout.kin','''                     (and (== (sz-is-auto h) 0) (>= h 0)))''','''                     (and (>= (sz-is-auto h) 0) (>= h -1000000000)))'''),
]
if sys.argv[1]=='list':
    for i,(f,a,b) in enumerate(M): print(i,f,a.strip()[:70])
    sys.exit()
f,a,b=M[int(sys.argv[1])]
s=open(W+f).read()
assert s.count(a)==1,(sys.argv[1],s.count(a))
open(W+f,'w').write(s.replace(a,b))
print('applied',sys.argv[1])
