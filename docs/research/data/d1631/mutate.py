#!/usr/bin/env python3
"""D1631/D1632 mutants: apply <name> to the tree (kin file text replaced once), or restore with --restore <name>.
usage: mutate.py apply NAME | mutate.py restore NAME | mutate.py list"""
import sys, os
W = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-abf3483b838942042'
M = {
 'm1-empty-worth': ('kin/blocklayout.kin',
   "            (if (== found 0) (return 0))\n",
   "            (if (== found 0) (return 1))\n"),
 'm2-sized-worth': ('kin/blocklayout.kin',
   "          (if (== (sz-is-auto (bm-at model b (bm-block-size))) 0)\n            (if (== (af-at facts b (af-height-auto)) 0) (return 0)))\n          (if (and (!= (bx-at boxes b (bf-inner)) (it-flow))",
   "          (if (== (sz-is-auto (bm-at model b (bm-block-size))) 2)\n            (if (== (af-at facts b (af-height-auto)) 0) (return 0)))\n          (if (and (!= (bx-at boxes b (bf-inner)) (it-flow))"),
 'm3-one-child-worth': ('kin/blocklayout.kin',
   "            (if (>= found 2) (return 1))\n",
   "            (if (>= found 1) (return 1))\n"),
 'm4-inside-not-end-pass': ('kin/blocklayout.kin',
   "                                (if (== (bl-inside-target upto) k)\n                                  (if (< (+ (bx-count boxes) 2) (cells-len tokens))\n                                    (let [^I32 endflags",
   "                                (if (and (== (bl-inside-target upto) k) (== (bl-inside-end upto) 1))\n                                  (if (< (+ (bx-count boxes) 2) (cells-len tokens))\n                                    (let [^I32 endflags"),
 'm5-no-share-own': ('kin/blocklayout.kin',
   "    (if (> stretch 0)\n      (let [^I32 shared (bl-rh rh row)]",
   "    (if (> stretch 1000000000)\n      (let [^I32 shared (bl-rh rh row)]"),
 'm6-height-no-extra': ('kin/blocklayout.kin',
   "          (return extra)))))\n  (return 0))",
   "          (return 0)))))\n  (return 0))"),
 'm7-no-inline-stretch': ('kin/tablelayout.kin',
   "    (if (< want 0) (set want (tl-stretch-want boxes model parents grid wrap cb)))\n",
   "    (if (< want -1) (set want (tl-stretch-want boxes model parents grid wrap cb)))\n"),
 'm8-no-max-width': ('kin/tablelayout.kin',
   "            (if (< wcap w) (set w wcap)))))",
   "            (if (< wcap 0) (set w wcap)))))"),
 'm9-no-atomic-walk': ('kin/round.kin',
   "                    (if (>= atom 0)\n                      (let [^I32 af (bl-layout",
   "                    (if (>= atom 1000000000)\n                      (let [^I32 af (bl-layout"),
 'm10-no-max-left': ('kin/blocklayout.kin',
   "    (if (> sized most) (return most))\n    (return sized)))",
   "    (if (> sized (+ most 1000000)) (return most))\n    (return sized)))"),
 'm11-no-max-carry': ('kin/blocklayout.kin',
   "  (if (== maxonly 0) (return 0))\n  (if (== stopped (fr-complete)) (return 0))\n  (return 1))",
   "  (if (== maxonly 0) (return 0))\n  (if (== stopped (fr-complete)) (return 0))\n  (return 0))"),
 'm12-max-carried-as-size': ('kin/blocklayout.kin',
   "          ^I32 carried (* carried0 (- 1 maxonly))\n",
   "          ^I32 carried carried0\n"),
 'm13-no-margin-check': ('kin/tablelayout.kin',
   "    (if (== (sz-is-auto (bm-at model wrap (bm-margin-inline-start))) 1) (return (ta-auto)))\n",
   "    (if (== (sz-is-auto (bm-at model wrap (bm-margin-inline-start))) 7) (return (ta-auto)))\n"),
}
def main():
    if sys.argv[1] == 'list':
        print('\n'.join(M)); return
    name = sys.argv[2]
    f, old, new = M[name]
    p = os.path.join(W, f)
    s = open(p).read()
    if sys.argv[1] == 'apply':
        assert s.count(old) == 1, (name, s.count(old))
        open(p, 'w').write(s.replace(old, new))
    else:
        assert s.count(new) >= 1, name
        if new == '':
            raise SystemExit('restore by git for deletion mutants')
        assert s.count(new) == 1, name
        open(p, 'w').write(s.replace(new, old))
    print(sys.argv[1], name)
main()
