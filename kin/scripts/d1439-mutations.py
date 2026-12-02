#!/usr/bin/env python3
"""D1439 mutants: each baked into the tree, `bb engine D1439` run, the file restored.

    kin/scripts/d1439-mutations.py [NAME-PREFIX]

RED = the engine exits non-zero with a failing `D1439` row. Results go to
docs/research/data/d1439/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

ENGINE = (['kin/scripts/cap', '1800', 'kin/scripts/engine', 'D1439', '-v'], '    D1439')

# (name, file, old, new, gate)
MUTANTS = [
  ('M1 a sized BFC box is not moved into the band', 'kin/blocklayout.kin',
   '                              (if (or (or (> bfs 0) (< bfw inner-avail))',
   '                              (if (or (or (> bfs 0) (< bfw -1))', ENGINE),
  ('M2 the band is the first line only', 'kin/blocklayout.kin',
   '(let [^I32 bfreach (+ bfat (lu-max ksize 1))',
   '(let [^I32 bfreach (+ bfat 1)', ENGINE),
  ('M3 a sized box never moves on', 'kin/blocklayout.kin',
   '                                          (if (> bfneed bfw)\n                                            (set bfstep 2)))',
   '                                          (if (> bfneed bfw)\n                                            (set bfstep 0)))', ENGINE),
  ('M4 a table wrapper is no formatting context', 'kin/layoutfill.kin',
   '(af-push facts 1 1 (lo-table-wrapper boxes kids b) 0 0 1 0 1 0 0 isroot 0)',
   '(af-push facts 1 1 0 0 0 1 0 1 0 0 isroot 0)', ENGINE),
  ('M5 the room pass forgets the band', 'kin/blocklayout.kin',
   '                                             intr heights kid kavail\n                                             left -1 kind mode dir qin qtop))',
   '                                             intr heights kid inner-avail\n                                             left -1 kind mode dir qin qtop))', ENGINE),
  ('M6 a negative margin pulls it over the float', 'kin/blocklayout.kin',
   '    (if (> bs 0)\n      (if (< off 0)\n        (set off 0)))',
   '    (if (> bs 0)\n      (if (< off -999999)\n        (set off 0)))', ENGINE),
  ('M7 contain: size is not size containment', 'kin/stacking.kin',
   '    (if (!= (bit-and bits (sk-size)) 0) (return 2))',
   '    (if (!= (bit-and bits (sk-size)) 0) (return 0))', ENGINE),
  ('M9 a paragraph box keeps its lines height', 'kin/textpass.kin',
   '          (if (== (ar-size-contained model b) 1) (set held 0))',
   '          (if (== (ar-size-contained model b) 7) (set held 0))', ENGINE),
  ('M11 a size-contained flex row keeps its content height', 'kin/blocklayout.kin',
   '      (if (== (ar-size-contained model box) 1)\n        (if (== own (ca-none))',
   '      (if (== (ar-size-contained model box) 7)\n        (if (== own (ca-none))', ENGINE),
  ('M12 a size-contained grid keeps its rows height', 'kin/blocklayout.kin',
   '                (if (== (ar-size-contained model box) 1)\n                  (set content 0))',
   '                (if (== (ar-size-contained model box) 7)\n                  (set content 0))', ENGINE),
  ('M13 an inline relative offset moves no glyph across', 'kin/textpass.kin',
   '(do (set tdx (tp-inline-rel nodes t rows lens tel el 0))',
   '(do (set tdx 0)', ENGINE),
  ('M14 an inline relative offset moves no glyph down', 'kin/layoutfill.kin',
   '  (return (rd-rel-offset (lo-inset t rows lens el (px-top))\n                         (lo-inset t rows lens el (px-bottom)) 0)))',
   '  (return 0))', ENGINE),
  ('M15 only the nearest relative inline counts', 'kin/textpass.kin',
   '          (set at (node-at nodes at (nf-parent)))\n          (set hops (+ hops 1))))',
   '          (set at el)\n          (set hops (+ hops 1))))', ENGINE),
  ('M16 a sized root solves its margins in the band', 'kin/blocklayout.kin',
   '        ^:mut ^I32 off (- normal bs)]\n    (if (== fills 1)',
   '        ^:mut ^I32 off (- normal bs)]\n    (if (== fills fills)', ENGINE),
]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/d1439'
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
