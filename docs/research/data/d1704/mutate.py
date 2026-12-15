#!/usr/bin/env python3
"""mutate.py N: apply mutant N to the worktree's kin sources (exactly one site each). mutate.py list."""
import sys
W='/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-addee558b8ca0218e/'
M=[
 # m0: no truncation at the room
 ('kin/blocklayout.kin','''  (if (and (> (+ boxend bot) room) (<= boxend room))
    (return room))
  (return (+ boxend bot)))''','''  (if (and (> (+ boxend bot) room) (> boxend (+ room 1000000)))
    (return room))
  (return (+ boxend bot)))'''),
 # m1: flex row item room less its end margin again
 ('kin/blocklayout.kin','''^I32 froom (bl-room-less frowroom (+ fy fcut))''','''^I32 froom (bl-room-less frowroom (+ (+ fy fbot) fcut))'''),
 # m2: grid split item room less its end margin again
 ('kin/blocklayout.kin','''^I32 groom (bl-room-less room gtop)''','''^I32 groom (bl-room-less room (+ gtop gbot))'''),
 # m3: grid window room with the raw block-start margin
 ('kin/blocklayout.kin','''                                                        (bl-grid-top model tokens boxes wkid wrow r0 ginside))]''','''                                                        (+ (bl-margin (bm-at model wkid (bm-margin-block-start))) (bl-margin (bm-at model wkid (bm-margin-block-end)))))]'''),
 # m4: finished items keep their margin on the continuation
 ('kin/blocklayout.kin','''  (if (== (bl-row-finished tokens kid) 0) (return 0))
  (if (> (bl-row-slice-in tokens boxes kid) 0) (return 0))
  (return 1))''','''  (if (== (bl-row-finished tokens kid) 0) (return 0))
  (if (> (bl-row-slice-in tokens boxes kid) 0) (return 0))
  (return 0))'''),
 # m5: a sliced item counts as spent
 ('kin/blocklayout.kin','''  (if (> (bl-row-slice-in tokens boxes kid) 0) (return 0))
  (return 1))''','''  (if (> (bl-row-slice-in tokens boxes kid) -1000000) (return 1))
  (return 1))'''),
 # m6: a broken stretched grid item keeps its end margin
 ('kin/blocklayout.kin','''  (if (== (fr-at frags f (ff-break)) (fr-complete))
    (return bot))
  (return 0))''','''  (if (== (fr-at frags f (ff-break)) (fr-complete))
    (return bot))
  (return bot))'''),
 # m7: the group walk does not enter a resumed table
 ('kin/flowpage.kin','''                (if (>= trow 0)
                  (let [^I32 tgroup''','''                (if (>= trow 1000000)
                  (let [^I32 tgroup'''),
 # m8: the row's group is not visited
 ('kin/flowpage.kin','''                    (if (and (>= tgroup 0) (!= tgroup trow))''','''                    (if (and (>= tgroup 1000000) (!= tgroup trow))'''),
 # m9: line split: item room less its end margin again
 ('kin/blocklayout.kin','''                    ^I32 sroom (bl-room-less rowroom sy)''','''                    ^I32 sroom (bl-room-less rowroom (+ sy sbot))'''),
]
if sys.argv[1]=='list':
    for i,(f,a,b) in enumerate(M): print(i,f,a.strip()[:60])
    sys.exit()
f,a,b=M[int(sys.argv[1])]
s=open(W+f).read()
assert s.count(a)==1,(sys.argv[1],s.count(a))
open(W+f,'w').write(s.replace(a,b))
print('applied',sys.argv[1])
