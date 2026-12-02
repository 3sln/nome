#!/usr/bin/env python3
"""D1438 (collapsed table columns; page-orientation on sheets) mutants: each
baked into the tree, the D1438 engine rows run, the file restored.

    kin/scripts/d1438-mutations.py [ID...]      (M1 M4 ...; none: all)

RED = the gate exits non-zero with a failing D1438 row. Results go to
docs/research/data/d1438/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

ENGINE = (['kin/scripts/cap', '1800', 'kin/scripts/engine', 'D1438', '-v'], '    D1438')

# (name, file, old, new, gate)
MUTANTS = [
  ('M1 a collapsed column takes its spacing with it no longer', 'kin/tablelayout.kin',
   '            (set w (- w (+ (cells-at result c) sx))))',
   '            (set w (- w (+ (cells-at result c) 0))))', ENGINE),
  ('M2 a cell in collapsed columns only is drawn', 'kin/blocklayout.kin',
   '                    (if (!= (td-visible-span model cell) 0)',
   '                    (if (!= (td-visible-span model cell) -1)', ENGINE),
  ('M3 a visible column in a collapsed group is a visible track', 'kin/tablegrid.kin',
   '      (if (== (td-at model group (td-vcollapse)) 1)\n        (td-set model b (td-vcollapse) 1)))',
   '      (if (== (td-at model group (td-vcollapse)) 7)\n        (td-set model b (td-vcollapse) 1)))', ENGINE),
  ('M4 a spanning cell\'s content is not clipped', 'kin/overflowpaint.kin',
   '              (if (== (rem (quot flags axis) 2) 0) (return (+ flags axis)))',
   '              (if (== (rem (quot flags axis) 2) 7) (return (+ flags axis)))', ENGINE),
  ('M5 a spanning cell keeps its full width', 'kin/tablelayout.kin',
   '    (tl-set model cell (bm-grid-x) x) (tl-set model cell (bm-grid-w) w))',
   '    (tl-set model cell (bm-grid-x) x) (tl-set model cell (bm-grid-w) full))', ENGINE),
  ('M6 the boxes after a collapsed column do not move up', 'kin/tablelayout.kin',
   '              (if (== seen 1) (set x (+ x (+ (cells-at result j) sx))))',
   '              (set x (+ x (+ (cells-at result j) sx)))', ENGINE),
  ('M7 rotate-left and rotate-right are swapped one-up', 'kin/sheetplan.kin',
   '  (if (== orient (pz-rotate-left)) (return 16))',
   '  (if (== orient (pz-rotate-left)) (return 32))', ENGINE),
  ('M8 a left-turned page is not moved by its placed width', 'kin/sheetplan.kin',
   '                     (do (set sign 2) (set x (lu-add lx w)) (set y ly))',
   '                     (do (set sign 2) (set x lx) (set y ly))', ENGINE),
  ('M9 page-orientation falls in the dead bucket', 'kin/pagectx.kin',
   '                  (if (== (pcx-word-is b at end 17) 1) (set code (pcx-orient-prop)))\n',
   '', ENGINE),
  ('M10 the quarter-turn matrix is written the wrong way round', 'kin/pdfdl.kin',
   '                  (pw-int physical (quot sign 2)) (pw-space physical)',
   '                  (pw-int physical (- 0 (quot sign 2))) (pw-space physical)', ENGINE),
  ('M11 the cell is the unturned page\'s', 'kin/pdfdl.kin',
   '    (if (== (ip-turn-flag o) 0)\n     (do (cells-push placed pw0) (cells-push placed ph0))',
   '    (if (>= (ip-turn-flag o) 0)\n     (do (cells-push placed pw0) (cells-push placed ph0))', ENGINE),
  ('M12 an invalid orientation word is taken as rotate-right', 'kin/pagectx.kin',
   '                (if (< got 0) (return -1)))',
   '                (if (< got 0) (set got (pz-rotate-right))))', ENGINE),
]

only = sys.argv[1:]
out = repo / 'docs/research/data/d1438'
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for name, path, old, new, (cmd, mark) in MUTANTS:
        if only and name.split()[0] not in only:
            continue
        p = Path(path)
        orig = p.read_bytes()
        text = orig.decode()
        assert text.count(old) == 1, name
        try:
            p.write_text(text.replace(old, new, 1))
            r = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            o = r.stdout.decode(errors='replace').splitlines()
            bad = [l.strip() for l in o if l.startswith(mark)]
            red = r.returncode != 0 and bool(bad)
            tail = ' | '.join(bad[:3]) or ' | '.join(o[-3:])
            results.append('%s: %s -- rc=%d; %s' % (name, 'RED' if red else 'SURVIVED', r.returncode, tail[:400]))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
    subprocess.run(['kin/scripts/emit'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
with open(out / 'mutations.txt', 'a') as f:
    for line in results:
        f.write(line + '\n')
print('%d of %d RED' % (sum('RED' in x for x in results), len(results)))
