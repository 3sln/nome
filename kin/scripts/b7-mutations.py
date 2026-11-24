#!/usr/bin/env python3
"""B7 mutants (D1321 onwards), one item at a time.

    kin/scripts/b7-mutations.py ITEM

Each mutant is baked into the tree, `bb engine FILTER -v` runs (it re-emits),
and the file is restored in `finally`. RED = a non-zero exit with a failing row
whose name starts with the item's filter.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)
ITEMS = {
  'line-clamp': ('d1321', 'line-clamp', [
    ('M1 -webkit-box-orient is not asked', 'kin/usedtext.kin',
     '    (if (!= (ut-word t rows el (us-webkit-box-orient) (kwt-box-orient)) 1)\n      (return 0))\n', ''),
    ('M2 a paragraph must be three times too long to clamp', 'kin/textpass.kin',
     '                  (if (> count clamp-at)', '                  (if (> count (* clamp-at 3))'),
    ('M3 the ellipsis only where the line overflows (no marker on a line that fits)', 'kin/textpass.kin',
     '(el-plan-at cps buf lastvis line-origin left (+ left room) rtl mark-width 1 ellipsis-plan)',
     '(el-plan-at cps buf lastvis line-origin left (+ left room) rtl mark-width 0 ellipsis-plan)'),
    ('M4 the marker is on the first line', 'kin/textpass.kin',
     '          (do (set ellipsis-glyph font)\n              (set ellipsis-line last)',
     '          (do (set ellipsis-glyph font)\n              (set ellipsis-line 0)'),
    ('M5 -webkit-inline-box is not a display word', 'kin/display.kin',
     '                                  (if (== (word-is b toks j 23) 1)', '                                  (if (== (word-is b toks j 99) 1)'),
    ('M6 the legacy rows are never looked up', 'kin/propname.kin',
     '      (if (== (name-cp b at end) 45)\n        (let [^:mut ^I32 legacy-row', '      (if (== (name-cp b at end) -45)\n        (let [^:mut ^I32 legacy-row'),
  ]),
'subgrid': ('d1322', 'subgrid', [
    ('M1 a subgrid contributes itself, not its items', 'kin/round.kin',
     '                          (if (== (rd-col-subgrid gridcols boxes kid) 1)\n                            (rd-subgrid-items',
     '                          (if (== (rd-col-subgrid gridcols boxes kid) 9)\n                            (rd-subgrid-items'),
    ('M2 the leading edge is not taken off the first track', 'kin/round.kin',
     '            (if (== j 0)\n              (set w (- w lead)))', '            (if (== j 0)\n              (set w (- w (- lead lead))))'),
    ('M3 a normal gap is the subgrid\'s own nought', 'kin/round.kin',
     '    (if (== own 0)\n      (return pgap))', '    (if (== own -77)\n      (return pgap))'),
    ('M4 subgrid is never read', 'kin/gridtemplate.kin',
     '          (return (tg-word b (tg-at toks i) (tg-span toks i) 7 115 117 98 103)))',
     '          (return (tg-word b (tg-at toks i) (tg-span toks i) 7 115 117 98 104)))'),
    ('M5 a subgrid keeps no tracks of its parent', 'kin/round.kin',
     '                (set explicit (rd-subgrid-tracks subcols b tracks gscratch)))',
     '                (rd-subgrid-tracks subcols b tracks gscratch))'),
  ]),
  'container': ('d1323', '@container', [
    ('M1 every container rule applies', 'kin/conds.kin',
     '                    (set ok 2)', '                    (set ok 1)'),
    ('M2 a name is not asked', 'kin/cq.kin',
     '                (do (if (== named 0)\n                      (return a))', '                (do (if (>= named 0)\n                      (return a))'),
    ('M3 the padding is in the width', 'kin/cq.kin',
     '^I32 across (+ (+ (cq-edge frags pad 1) (cq-edge frags pad 3))', '^I32 across (+ (+ 0 0)'),
    ('M4 the table never moves', 'kin/cq.kin',
     '      (if (== same 1)\n        (return 0))', '      (if (>= same 0)\n        (return 0))'),
    ('M5 no inline-size containment', 'kin/intrinsic.kin',
     '        (if (> (cq-type-of t rows el) 0)', '        (if (> (cq-type-of t rows el) 9)'),
    ('M6 an inline-size container answers a height', 'kin/cq.kin',
     '        (if (== (cells-at cq row) 2)\n          (set h (cells-at cq (+ row 2))))', '        (if (>= (cells-at cq row) 1)\n          (set h (cells-at cq (+ row 2))))'),
    ('M7 one round only', 'kin/cq.kin',
     '  (return 4))', '  (return 1))'),
  ]),
}
key = sys.argv[1]
tag, filt, mutants = ITEMS[key]
out = repo / 'docs/research/data' / tag
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for name, path, old, new in mutants:
        p = Path(path)
        orig = p.read_bytes()
        text = orig.decode()
        assert text.count(old) == 1, name
        try:
            p.write_text(text.replace(old, new, 1))
            r = subprocess.run(['kin/scripts/cap', '1800', 'bb', 'engine', filt, '-v'],
                               stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            o = r.stdout.decode(errors='replace').splitlines()
            bad = [l.strip() for l in o if l.startswith('    ' + filt)]
            red = r.returncode != 0 and bad
            tail = ' | '.join(bad[:4]) or ' | '.join(o[-4:])
            results.append('%s: %s -- rc=%d; %s' % (name, 'RED' if red else 'SURVIVED', r.returncode, tail))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
(out / 'mutations.txt').write_text('\n'.join(results) + '\n')
