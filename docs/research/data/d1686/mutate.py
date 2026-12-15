#!/usr/bin/env python3
"""mutate.py apply|restore NAME: bake one D1686 mutant into kin/blocklayout.kin (from the worktree root)."""
import sys, shutil
P = 'kin/blocklayout.kin'
BAK = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1686/blocklayout.kin.bak'
M = {
    # (72) a pushed flex item placed at its full offset again
    'm1': ('''  (if (<= left 0) (return y))
  (return (- left 1)))''', '''  (if (<= left 0) (return y))
  (return y))'''),
    # (71) an item whose size ends above the break carried anyway (its overflow's rest lost)
    'm7': ('''  (if (<= (- (lu-clamp (bm-at model box (bm-block-size))) carried)
          (- room (lu-clamp (bm-at model box (bm-edges-block-start)))))
    (return 0))''', ''),
    # (71) a size-contained item carried
    'm8': ('''  (if (== (ar-size-contained model box) 1) (return 0))
  (return 1))''', '''  (return 1))'''),
    # (72) a grid item below the room no longer pushed
    'm2': ('''  (if (> rowroom (+ off mtop)) (return 0))
  (return 1))''', '''  (if (> rowroom (+ off mtop)) (return 0))
  (return 0))'''),
    # (71) a broken item does not carry its size
    'm3': ('''  (if (< stopped 0) (return 0))
  (return (bl-size-box-of boxes lines heights facts model tokens box room
                          walking cut kind 1)))''', '''  (if (< stopped 0) (return 0))
  (return (bl-size-box-of boxes lines heights facts model tokens box room
                          walking cut kind 0)))'''),
    # (4) grid rows' forced check for pages only again
    'm4': ('''                                           (bl-walk-kind tokens boxes room)))
            (comment "D1603 (B25 leftovers (51))''', '''                                           (bk-type-page)))
            (comment "D1603 (B25 leftovers (51))'''),
    # (71) the pushed grid item's margin not truncated
    'm5': ('''  (if (and (== ginside 1) (== row r0))
    (if (== (bl-row-unstarted tokens kb) 1)
      (return 0)))''', '''  (if (and (== ginside 1) (== row r0))
    (if (== (bl-row-unstarted tokens kb) 2)
      (return 0)))'''),
    # (71) the middle fragment of a resumed item not carried (slack split)
    'm6': ('''  (let [^I32 sresumed (bl-resumed tokens box)]''', '''  (let [^I32 sresumed 0]'''),
}
op, name = sys.argv[1], sys.argv[2]
if op == 'apply':
    shutil.copy(P, BAK)
    s = open(P).read()
    o, n = M[name]
    assert s.count(o) == 1, name
    open(P, 'w').write(s.replace(o, n))
else:
    shutil.copy(BAK, P)
