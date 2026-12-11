#!/usr/bin/env python3
"""D1639/D1640 mutants: apply <name> to the tree (kin file text replaced once), or restore <name>.
usage: mutate.py apply NAME | mutate.py restore NAME | mutate.py list"""
import sys, os
W = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-aa98ddbe9f9bf5e4a'
M = {
 # (66): the shares over every row again
 'm1-shares-all-rows': ('kin/blocklayout.kin',
   "      (if (> body-end head) (do (set lo head) (set hi body-end)))\n",
   "      (if (> body-end 1000000000) (do (set lo head) (set hi body-end)))\n"),
 # (65): the split row counted by its rest
 'm2-no-whole-row': ('kin/blocklayout.kin',
   "      (if (>= whole 0) (set have (+ (- have (bl-rh rh wrow)) whole)))\n",
   "      (if (>= whole 1000000000) (set have (+ (- have (bl-rh rh wrow)) whole)))\n"),
 # (65): the split row takes a share again
 'm3-split-row-shared': ('kin/blocklayout.kin',
   "            (do (if (or (< whole 0) (!= r wrow))\n",
   "            (do (if (or (< whole 1000000000) (!= r wrow))\n"),
 # (65) column form: a row breaks in its slack on a page only
 'm4-no-column-slack': ('kin/blocklayout.kin',
   "    (if (or (== kind (bk-type-page)) (== kind (bk-type-column))) (set tslack 1))\n",
   "    (if (== kind (bk-type-page)) (set tslack 1))\n"),
 # the table spanner's wrapper a multicol box again
 'm5-spanner-set': ('kin/layoutfill.kin',
   "                                     (== (cells-at spans k) 0))",
   "                                     (>= (cells-at spans k) 0))"),
 # (8): no parallel flow past a spent maximum
 'm6-no-max-over': ('kin/blocklayout.kin',
   "    (if (> (+ maxcarried (- (- sized top) end)) hi) (return 1)))\n",
   "    (if (> (+ maxcarried (- (- sized top) end)) (+ hi 1000000000)) (return 1)))\n"),
 # (8): a spent maximum keeps its extent
 'm7-no-max-spent': ('kin/blocklayout.kin',
   "    (if (and (> maxcarried 0) (>= maxcarried hi)) (return 2))\n",
   "    (if (and (> maxcarried 1000000000) (>= maxcarried hi)) (return 2))\n"),
 # (8): the parent breaks at the box rather than carrying on
 'm8-no-max-past': ('kin/blocklayout.kin',
   "          (return (bl-max-past facts model frags kid f))))",
   "          (return (* 0 (bl-max-past facts model frags kid f)))))"),
 # (8): the clamped content is no overflow a page breaks
 'm9-no-max-reach': ('kin/blocklayout.kin',
   "                              (bl-max-only facts model box))\n",
   "                              (* 0 (bl-max-only facts model box)))\n"),
 # (8): the over-size fragment filled to the room
 'm10-max-filled': ('kin/blocklayout.kin',
   "                                     (+ (+ (+ splits broken) spent) mfixed)\n",
   "                                     (+ (+ splits broken) spent)\n"),
 # (4): a flex column does not fragment in a multicol column
 'm11-no-col-split': ('kin/blocklayout.kin',
   "  (if (and (== kind (bk-type-column))\n           (and (!= room (lu-none)) (!= (bl-page-room tokens boxes) (lu-none))))\n    (return 1))\n",
   "  (if (and (== kind 1000000000)\n           (and (!= room (lu-none)) (!= (bl-page-room tokens boxes) (lu-none))))\n    (return 1))\n"),
 # (4): its items laid out for pages
 'm12-items-page-kind': ('kin/blocklayout.kin',
   "                                             inner (- room y) -1 kind\n                                             mode dir)]\n                    (if (!= (fr-at frags ig (ff-break)) (fr-complete))",
   "                                             inner (- room y) -1 (bk-type-page)\n                                             mode dir)]\n                    (if (!= (fr-at frags ig (ff-break)) (fr-complete))"),
}

def main():
    if sys.argv[1] == 'list':
        print(' '.join(M)); return
    op, name = sys.argv[1], sys.argv[2]
    f, a, b = M[name]
    p = os.path.join(W, f)
    s = open(p).read()
    if op == 'apply':
        assert s.count(a) == 1, (name, s.count(a))
        s = s.replace(a, b)
    else:
        assert s.count(b) == 1, (name, s.count(b))
        s = s.replace(b, a)
    open(p, 'w').write(s)

if __name__ == '__main__': main()
