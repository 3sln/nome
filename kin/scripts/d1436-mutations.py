#!/usr/bin/env python3
"""D1436 mutants: each baked into the tree, `bb engine D1436` run, the file restored.

    kin/scripts/d1436-mutations.py [NAME-PREFIX]

RED = the engine exits non-zero with a failing `D1436` row. Results go to
docs/research/data/d1436/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

ENGINE = (['kin/scripts/cap', '1800', 'kin/scripts/engine', 'D1436', '-v'], '    D1436')

# (name, file, old, new, gate)
MUTANTS = [
  ('M1 a non-atomic inline is a containment box', 'kin/stacking.kin',
   '  (if (and (== outer (ot-inline)) (== inner (it-flow))) (return 0))\n  (return 1))',
   '  (return 1))', ENGINE),
  ('M2 paint containment does not clip', 'kin/overflowpaint.kin',
   '      (if (== contained 1)\n        (do (if (== x 0) (set x 1))',
   '      (if (== contained 2)\n        (do (if (== x 0) (set x 1))', ENGINE),
  ('M3 nothing is a flex or grid item', 'kin/paintfill.kin',
   '(if (or (== pinner (it-flex)) (== pinner (it-grid))) (set item 1))',
   '(if (or (== pinner (it-flex)) (== pinner (it-grid))) (set item 0))', ENGINE),
  ('M4 will-change: z-index fires where z-index does not apply', 'kin/stacking.kin',
   '        (if (== z-applies 1) (set fires 1)))',
   '        (set fires 1))', ENGINE),
  ('M5 will-change: position contains no absolute box', 'kin/stacking.kin',
   '    (if (!= (bit-and (sk-will t rows el) (sk-wc-position)) 0) (return 1)))',
   '    (if (!= (bit-and (sk-will t rows el) (sk-wc-position)) 0) (return 0)))', ENGINE),
  ('M6 containment makes no flow root', 'kin/layoutfill.kin',
   '        (if (== (sk-independent t rows el) 1)',
   '        (if (== (sk-independent t rows el) 7)', ENGINE),
  ('M7 a static box keeps its z-index', 'kin/paintfill.kin',
   '                      (do (set zauto 1) (set z 0))',
   '                      (do (set z z))', ENGINE),
  ('M8 the later triggers never fire in layout', 'kin/transformlayout.kin',
   '                  (and (== later 1) (== (sk-contains-fixed boxes nodes t rows cb) 1)))',
   '                  (and (== later 7) (== (sk-contains-fixed boxes nodes t rows cb) 1)))', ENGINE),
  ('M9 fixed is not a stacking context', 'kin/paintfill.kin',
   '(if (or (== position 2) (== position 3)) (set bits (bit-or bits (pa-tr-position))))',
   '(if (== position 3) (set bits (bit-or bits (pa-tr-position))))', ENGINE),
  ('M10 a size container is no layout containment box', 'kin/stacking.kin',
   '    (if (== kind 1) (set bits (bit-or bits 14)))',
   '    (if (== kind 1) (set bits (bit-or bits 2)))', ENGINE),
]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/d1436'
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for name, path, old, new, (cmd, mark) in MUTANTS:
        if not name.startswith(only):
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
    subprocess.run(['./kin/scripts/emit'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    (out / 'mutations.txt').write_text('\n'.join(results) + '\n')
