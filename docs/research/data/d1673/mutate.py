#!/usr/bin/env python3
"""D1673/D1674 mutants: apply <name> to the tree (kin file text replaced once), or restore <name>.
usage: mutate.py apply NAME | mutate.py restore NAME | mutate.py list"""
import sys, os
W = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ac21a6f11355815c9'
M = {
 # (70): the table's min-height ignored again
 'm1-no-min': ('kin/blocklayout.kin',
   "    (if (<= lo 0) (return h))\n    (if (== (sz-is-auto h) 1) (return lo))\n",
   "    (if (<= lo 1000000000) (return h))\n    (if (== (sz-is-auto h) 1) (return lo))\n"),
 # (70): a definite height not lowered to its max-height
 'm2-no-max': ('kin/blocklayout.kin',
   "      (set h hi))\n    (if (<= lo 0) (return h))",
   "      (set h h))\n    (if (<= lo 0) (return h))"),
 # (4): a column's overlay does not carry a slice's continuation
 'm3-no-band': ('kin/blocklayout.kin',
   "                            ^I32 bv (fr-band-out frags r)]",
   "                            ^I32 bv 0]"),
 # (4): a pushed item's break written raw into the column overlay
 'm4-no-pushed': ('kin/blocklayout.kin',
   "                        (if (== rw (bl-pushed)) (set rw (bl-frame-unstarted)))\n",
   "                        (if (== rw -1000000) (set rw (bl-frame-unstarted)))\n"),
 # (4): a sized line item sized by its lines again (bl-para-whole)
 'm5-no-whole': ('kin/blocklayout.kin',
   "      (if (== (bl-item-para boxes lines heights facts model box room) 1)\n        (return 1))))\n",
   "      (if (== (bl-item-para boxes lines heights facts model box room) 2)\n        (return 1))))\n"),
 # (4): a line item never breaks in its slack (bl-slack-item)
 'm6-no-slack': ('kin/blocklayout.kin',
   "    (if (== (bl-item-para boxes lines heights facts model kb left) 0) (return 0)))\n",
   "    (if (== kb kb) (return 0)))\n"),
 # (4): room-bound items laid out for pages in a column walk again
 'm7-page-kind': ('kin/blocklayout.kin',
   "    (return (bk-type-column))))\n",
   "    (return (bk-type-page))))\n"),
 # (4): an item's lines not checked against the room (bl-item-para)
 'm8-no-fit': ('kin/blocklayout.kin',
   "         left)\n    (return 0))\n  (return 1))\n",
   "         1000000000)\n    (return 0))\n  (return 1))\n"),
 # (4): an auto item sized by its min-height counted a sized line item
 'm9-min-item': ('kin/blocklayout.kin',
   "  (if (== (bl-para-auto facts model box) 1) (return 0))\n  (if (== left (lu-none)) (return 1))\n",
   "  (if (== (bl-para-auto facts model box) 2) (return 0))\n  (if (== left (lu-none)) (return 1))\n"),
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
