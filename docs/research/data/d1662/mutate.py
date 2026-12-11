#!/usr/bin/env python3
"""D1662/D1663 mutants: apply <name> to the tree (kin file text replaced once), or restore <name>.
usage: mutate.py apply NAME | mutate.py restore NAME | mutate.py list"""
import sys, os
W = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a02c5fd0d851d362e'
M = {
 # (69): a percentage row not kept for the table (stays auto as at main)
 'm1-no-keep': ('kin/blocklayout.kin',
   "        (do (td-set model box (td-bpct) pct)\n",
   "        (do (td-set model box (td-bpct) 0)\n"),
 # (69): a percentage row not sized: the auto rows do not take the rest alone
 'm2-not-sized': ('kin/blocklayout.kin',
   "    (if (> (td-at model rb (td-bpct)) 0) (return 1))\n",
   "    (if (> (td-at model rb (td-bpct)) 1000000000) (return 1))\n"),
 # (69): resolved against the table without taking off its outer spacings
 'm3-no-spacing': ('kin/blocklayout.kin',
   "            ^I32 pc-room (- want (* sy 2))",
   "            ^I32 pc-room (- want (* sy 0))"),
 # (69): over-subscribed rows take the whole reference (no weighted mean)
 'm4-no-cap': ('kin/blocklayout.kin',
   "            (if (> pc-give pc-more) (set pc-give pc-more))\n",
   "            (set pc-give pc-more)\n"),
 # D1663: the table box reads its wrapper's auto again
 'm5-wrapper': ('kin/blocklayout.kin',
   "                    (set kcb cblock)))\n",
   "                    (set kcb inner)))\n"),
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
