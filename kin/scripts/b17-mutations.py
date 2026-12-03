#!/usr/bin/env python3
"""B17 mutants: each baked into the tree, the B17 engine rows run, the file restored.

    kin/scripts/b17-mutations.py [NAME-PREFIX]

RED = `kin/scripts/engine "svg b17" -v` exits non-zero with a failing `svg b17`
row. Results go to docs/research/data/b17/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

# (name, file, old, new)
MUTANTS = [
  ('M1 a refused arc is not retried', 'kin/svggeom.kin',
   '          (set budget (* budget 2))))',
   '          (set budget (* budget 65537))))'),
  ('M2 a paint fallback is ignored', 'kin/svgpaint.kin',
   '      (if (or (== v (vp-error)) (>= v 0)) (return 0))\n      (return v))))',
   '      (if (or (== v (vp-error)) (>= v 0)) (return 0))\n      (return 0))))'),
  ('M3 a colour is tested by its length again', 'kin/svgstyle.kin',
   '          (if (< (cells-len rgba) 4) (return (vp-error)))',
   '          (if (!= (cells-len rgba) 4) (return (vp-error)))'),
  ('M4 paint-order is read as normal', 'kin/svgpaint.kin',
   '              (let [^I32 order (cells-at computed 58) ^:mut ^I32 step 0]',
   '              (let [^I32 order 123 ^:mut ^I32 step 0]'),
  ('M5 any language matches', 'kin/svgcondition.kin',
   '            (if (or (== (- end from) 2) (== (blob-u8 b (+ from 2)) 45)) (return 1)))))))',
   '            (return 1))))))'),
  ('M6 a switch renders its first child unconditionally', 'kin/svgcondition.kin',
   '              (if (== (sg-conditions nodes attrs text child) 1) (return child))))',
   '              (return child)))'),
  ('M7 transform-origin is not applied', 'kin/svgpaint.kin',
   '          (if (== (sg-about origin local) 0) (return 0)))))',
   '          (if (== (sg-about origin origin) 0) (return 0)))))'),
  ('M8 a used tree gets no context paint', 'kin/svgpaint.kin',
   '          (cells-set used 48 own-fill) (cells-set used 49 own-stroke)))',
   '          (cells-set used 48 0) (cells-set used 49 0)))'),
  ('M9 a non-scaling stroke scales', 'kin/svgpaint.kin',
   '                          (if (== (cells-at computed 59) 1)',
   '                          (if (== (cells-at computed 59) 7)'),
  ('M10 a clip cycle is not broken', 'kin/svgclip.kin',
   '   (if (== (sc-inside nodes el clip) 1) (do (sa-copy content 0 (cells-len content) out) (return 1)))',
   '   (if (== (sc-inside nodes el clip) 7) (do (sa-copy content 0 (cells-len content) out) (return 1)))'),
  ('M11 linearRGB is ignored', 'kin/svggradient.kin',
   '      (if (and (> (cells-len own) 53) (== (cells-at own 53) 1)) (gr-linear-rgb stops dense))',
   '      (if (and (> (cells-len own) 53) (== (cells-at own 53) 7)) (gr-linear-rgb stops dense))'),
  ('M12 an <a> is a shape again', 'kin/svgpaint.kin',
   '(if (or (== (sg-name nodes text el (sn-g)) 1) (== (sg-name nodes text el (sn-a)) 1))',
   '(if (or (== (sg-name nodes text el (sn-g)) 1) (== (sg-name nodes text el (sn-a)) 7))'),
]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/b17'
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for name, path, old, new in MUTANTS:
        if not name.startswith(only):
            continue
        p = Path(path)
        orig = p.read_bytes()
        text = orig.decode()
        assert text.count(old) == 1, name
        try:
            p.write_text(text.replace(old, new, 1))
            r = subprocess.run(['kin/scripts/cap', '1800', 'kin/scripts/engine', 'svg b17', '-v'],
                               stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            o = r.stdout.decode(errors='replace').splitlines()
            bad = [l.strip() for l in o if l.startswith('    svg b17')]
            red = r.returncode != 0 and bool(bad)
            tail = ' | '.join(bad[:3]) or ' | '.join(o[-3:])
            results.append('%s: %s -- rc=%d; %s' % (name, 'RED' if red else 'SURVIVED', r.returncode, tail[:400]))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
(out / ('mutations%s.txt' % ('-' + only.split()[0] if only else ''))).write_text('\n'.join(results) + '\n')
