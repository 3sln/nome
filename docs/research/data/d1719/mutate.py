#!/usr/bin/env python3
"""mutate.py N: apply mutant N to the worktree's kin sources (exactly one site each). mutate.py list."""
import sys
W='/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-aa9bc352028e77134/'
M=[
 # m0: (77) f12 -- an avoided root never laid out again for its truncated margin
 ('kin/blocklayout.kin','''  (if (> (bl-trunc-end frags links boxes lines facts model kidfrag) left) (return 0))
  (return 1))''','''  (if (> (bl-trunc-end frags links boxes lines facts model kidfrag) left) (return 0))
  (return 0))'''),
 # m1: (77) f12 -- a box with its own block-end edge truncated too
 ('kin/blocklayout.kin','''    (if (!= (bm-at model b (bm-edges-block-end)) 0) (return size))''',
  '''    (if (< (bm-at model b (bm-edges-block-end)) -1000000) (return size))'''),
 # m2: (77) f12 -- children not truncated in turn (one level only)
 ('kin/blocklayout.kin','''                               (bl-trunc-end frags links boxes lines facts model c))]''',
  '''                               (fr-at frags c (ff-block-size)))]'''),
 # m3: (77) f14 -- no end edge alone for a box at a fragmentainer's top
 ('kin/blocklayout.kin','''    (if (>= room pageroom) (return 1))
    (if (== (bl-top-box tokens boxes) box) (return 1))''','''    (if (>= room (+ pageroom 1000000)) (return 1))
    (if (== (bl-top-box tokens boxes) box) (return 1))'''),
 # m4: (77) f14 -- below its ancestors' start edges not asked
 ('kin/blocklayout.kin','''    (if (== (bl-top-box tokens boxes) box) (return 1))
    (return 0)))''','''    (if (== (bl-top-box tokens boxes) (- -5 box)) (return 1))
    (return 0)))'''),
 # m5: (19) an rtl parent's offset not mirrored (ppw kept used: Go refuses an unused local)
 ('kin/round.kin','''                                    (do (set lline (- (+ pci ppw) psi))
                                        (set ebit 2)))''','''                                    (do (set lline (+ (- pci ppw) (+ ppw psi)))
                                        (set ebit 2)))'''),
 # m6: (19) the containing block's border not taken off
 ('kin/round.kin','''                                        (set fpb (- fpb (bm-at model cb (bm-border-block-start))))''',
  '''                                        (set fpb (- fpb 0))'''),
 # m7: (19) a vertical page's frame extents not swapped
 ('kin/round.kin','''                                    (do (set fpis fhigh) (set fpbs fwide)))''',
  '''                                    (do (set fpis fwide) (set fpbs fhigh)))'''),
 # m8: (19) a containing block between not taken (the D1615 form only)
 ('kin/round.kin','''                                   (and (>= top 0) (< (rd-ortho-root model parents cb) 0))))''',
  '''                                   (and (>= top 0) (< (rd-ortho-root model parents cb) -1000000))))'''),
 # m9: (19) the far-side flip of the block-axis bit
 ('kin/round.kin','''                                        (set ebit (- 2 ebit))))''','''                                        (set ebit ebit)))'''),
 # m10: (19) the parent's extent read logically (the frame root's own fragment is the page's)
 ('kin/round.kin','''                                  (if (!= (wm-vertical vfm) 0)
                                    (set ppw (gm-height''','''                                  (if (< (wm-vertical vfm) -1000000)
                                    (set ppw (gm-height'''),
]
if sys.argv[1]=='list':
    for i,(f,a,b) in enumerate(M): print(i,f,a.strip()[:70])
    sys.exit()
f,a,b=M[int(sys.argv[1])]
s=open(W+f).read()
assert s.count(a)==1,(sys.argv[1],s.count(a))
open(W+f,'w').write(s.replace(a,b))
print('applied',sys.argv[1])
