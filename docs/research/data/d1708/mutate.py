#!/usr/bin/env python3
"""mutate.py N: apply mutant N to the worktree's kin sources (exactly one site each). mutate.py list."""
import sys
W='/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a22288be3c7cb6bfc/'
M=[
 # m0: (75) the edge-only split asked of items that pass the room again
 ('kin/blocklayout.kin','''  (if (and (!= room (lu-none)) (> need (- room frame))) (return 0))''',
  '''  (if (and (!= room (lu-none)) (> need (+ room 1000000))) (return 0))'''),
 # m1: (76) no truncation of a formatting context root's last margin
 ('kin/blocklayout.kin','''  (if (<= lastbottom kidroom) (return lastbottom))
  (return kidroom))''','''  (if (<= lastbottom kidroom) (return lastbottom))
  (return lastbottom))'''),
 # m3: (76) truncated where the child's own border box passes the room
 ('kin/blocklayout.kin','''  (if (> lastborder kidroom) (return lastbottom))''',
  '''  (if (> lastborder (+ kidroom 1000000)) (return lastbottom))'''),
 # m4: (4)(b) the carried root value not applied
 ('kin/projloop.kin','''    (cells-set brk at carry)''','''    (cells-set brk at (cells-at brk at))'''),
 # m5: (4)(b) no second projection
 ('kin/projloop.kin','''                       (!= (rd-projection-progression brk broot mode dir) gprog))''',
  '''                       (< gprog -1000000))'''),
 # m6: (4)(b) the second projection without the facts refilled
 ('kin/projloop.kin','''                  (> tries 0))''','''                  (> tries 5))'''),
 # m6: (76) not in a multicol column
 ('kin/blocklayout.kin','''    (if (!= kind (bk-type-column)) (return lastbottom)))
  (if (== kidroom (lu-none)) (return lastbottom))''','''    (return lastbottom))
  (if (== kidroom (lu-none)) (return lastbottom))'''),
]
if sys.argv[1]=='list':
    for i,(f,a,b) in enumerate(M): print(i,f,a.strip()[:70])
    sys.exit()
f,a,b=M[int(sys.argv[1])]
s=open(W+f).read()
assert s.count(a)==1,(sys.argv[1],s.count(a))
open(W+f,'w').write(s.replace(a,b))
print('applied',sys.argv[1])
