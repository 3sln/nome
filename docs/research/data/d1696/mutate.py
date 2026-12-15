#!/usr/bin/env python3
"""mutate.py apply|restore NAME: bake one D1696/D1697 mutant into its kin file (from the worktree root).
restore: `git checkout -- kin/blocklayout.kin kin/flowpage.kin gen` (the work is committed first)."""
import sys, subprocess
BL = 'kin/blocklayout.kin'
FP = 'kin/flowpage.kin'
M = {
    # (73) an item whose lines broke is sized by its lines again
    'm1': (BL, '''  (if (<= (bl-line-count lines box) 0) (return 0))
  (return 1))

(defn ^I32 bl-size-splits [''', '''  (if (<= (bl-line-count lines box) 0) (return 0))
  (return 0))

(defn ^I32 bl-size-splits ['''),
    # margin: a resumed flex-row item keeps its margin
    'm2': (BL, '''  (if (== (bl-resumed tokens kid) 1) (return 0))''', '''  (if (== (bl-resumed tokens kid) 2) (return 0))'''),
    # margin: a sliced flex-row item keeps its margin
    'm3': (BL, '''  (if (> (bl-row-slice-in tokens boxes kid) 0) (return 0))
  (return y))''', '''  (return y))'''),
    # margin: a resumed grid item keeps its margin
    'm4': (BL, '''    (if (or (== (bl-resumed tokens kb) 1)
            (> (bl-row-slice-in tokens boxes kb) 0))''', '''    (if (or (== (bl-resumed tokens kb) 2)
            (> (bl-row-slice-in tokens boxes kb) 0))'''),
    # margin: a wrapping row's first line keeps it
    'm5': (BL, '''        (if (and (== finside 1) (== single 0))
          (if (< l0 nlines)''', '''        (if (and (== finside 1) (== single 2))
          (if (< l0 nlines)'''),
    # margin: a flex column's resumed item keeps it
    'm6': (BL, '''      (if (<= mar 0) (return 0))''', '''      (if (<= mar mar) (return 0))'''),
    # (4)(c) a resumed row item does not name the page
    'm7': (FP, '''              (if (== (np-applies pages c) 1)
                (return c))))''', '''              (if (== (np-applies pages c) 1)
                (return -1))))'''),
    # (4)(c) an item never starts a group
    'm8': (FP, '''            (if (and (or (== applies 1) (== applies (fg-item-wait)))''', '''            (if (and (or (== applies 1) (== applies 9))'''),
    # (4)(c) the group walk stops at a row container
    'm9': (FP, '''  (let [^I32 r (fg-row-resumed boxes kids pages tokens at)]
    (if (>= r 0) (return r)))
  (return (fg-edge-start boxes kids pages tokens at)))''', '''  (return -1))'''),
}
op, name = sys.argv[1], sys.argv[2]
if op == 'apply' and name == 'm0':
    # main's layout and page code (the rows RED at main)
    subprocess.run(['git', 'checkout', 'main', '--', BL, FP, 'gen'], check=True)
elif op == 'apply':
    p, o, n = M[name]
    s = open(p).read()
    assert s.count(o) == 1, name
    open(p, 'w').write(s.replace(o, n))
else:
    subprocess.run(['git', 'checkout', 'HEAD', '--', BL, FP, 'gen'], check=True)
