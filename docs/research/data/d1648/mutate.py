#!/usr/bin/env python3
"""D1648/D1649 mutants: apply <name> to the tree (kin file text replaced once), or restore <name>.
usage: mutate.py apply NAME | mutate.py restore NAME | mutate.py list"""
import sys, os
W = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-aa38530d1abc6e0c3'
M = {
 # (67): every body row a taker again (no row is sized)
 'm1-no-sized-rows': ('kin/blocklayout.kin',
   "    (if (== (af-at facts rb (af-height-auto)) 0) (return 1))\n    (while (< q nc)",
   "    (if (== (af-at facts rb (af-height-auto)) 0) (return 0))\n    (return 0)\n    (while (< q nc)"),
 # (67): a cell's height does not make its row sized (only the row's own)
 'm2-row-height-only': ('kin/blocklayout.kin',
   "              (if (== (af-at facts cell (af-height-auto)) 0)\n                (return 1))))",
   "              (if (== (af-at facts cell (af-height-auto)) 2)\n                (return 1))))"),
 # a cell's height not a minimum
 'm3-no-cell-minimum': ('kin/blocklayout.kin',
   "              (if (> cext h)\n",
   "              (if (> cext (+ h 1000000000))\n"),
 # the cell minimum blind to its lines
 'm4-no-cell-lines': ('kin/blocklayout.kin',
   "    (if (> nl 0)\n      (set far",
   "    (if (> nl 1000000000)\n      (set far"),
 # (68): a column-fill:auto container measured on a page balanced again
 'm5-auto-measure-balanced': ('kin/blocklayout.kin',
   "      (if (and (!= pageroom (lu-none)) (< hbind 0))\n",
   "      (if (and (== pageroom (lu-none)) (< hbind 0))\n"),
 # (68): its last column bound by the page (not taking the rest)
 'm6-auto-lastfree-off': ('kin/blocklayout.kin',
   "        (do (set colroom (bl-fragment-room (- pageroom ebs)))\n            (set lastfree 1))))",
   "        (do (set colroom (bl-fragment-room (- pageroom ebs)))\n            (set lastfree 0))))"),
}
cmd, name = sys.argv[1], (sys.argv[2] if len(sys.argv) > 2 else None)
if cmd == 'list':
    print('\n'.join(M)); sys.exit(0)
f, old, new = M[name]
p = os.path.join(W, f); s = open(p).read()
if cmd == 'apply':
    assert s.count(old) == 1, (name, s.count(old)); s = s.replace(old, new)
else:
    assert s.count(new) == 1, (name, s.count(new)); s = s.replace(new, old)
open(p, 'w').write(s)
print(cmd, name)
