#!/usr/bin/env python3
"""D1447 mutants: each baked into the tree, `bb engine D1447` run, the file restored.

    kin/scripts/d1447-mutations.py [NAME-PREFIX]

RED = the engine exits non-zero with a failing `D1447` row. Results go to
docs/research/data/d1447/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

ENGINE = (['kin/scripts/cap', '1800', 'kin/scripts/engine', 'D1447', '-v'], '    D1447')

# (name, file, old, new, gate)
MUTANTS = [
  ('M1 no inline rectangle reaches rd-absolute', 'kin/projloop.kin',
   '            (if (> (cells-len abs) 0)\n              (ir-cb-rects',
   '            (if (> (cells-len abs) 999999)\n              (ir-cb-rects', ENGINE),
  ('M2 the start edge is the padding edge', 'kin/inlinerect.kin',
   '                  (if (or (== q first) (== clone 1))\n                    (ir-shrink r o is',
   '                  (if (== q -5)\n                    (ir-shrink r o is', ENGINE),
  ('M3 the block end is the first fragment\'s', 'kin/inlinerect.kin',
   '                  (if (or (== be (px-bottom)) (== ie (px-bottom)))',
   '                  (if (== be 99)', ENGINE),
  ('M4 the box goes on the last fragment\'s page', 'kin/inlinerect.kin',
   '      (let [^I32 pg (cells-at fr (+ (* first 6) 1))',
   '      (let [^I32 pg (cells-at fr (+ (* last 6) 1))', ENGINE),
  ('M5 an rtl inline starts on the left', 'kin/inlinerect.kin',
   '    (if (== (ut-rtl t rows el) 1) (set dir (wm-rtl)))\n    (let [^I32 bs',
   '    (if (== (ut-rtl t rows el) 7) (set dir (wm-rtl)))\n    (let [^I32 bs', ENGINE),
  ('M6 a split-off inline is no containing block', 'kin/transformlayout.kin',
   '                      (return ab)))))',
   '                      (return -1)))))', ENGINE),
  ('M7 an atomic inline keeps the page-area origin', 'kin/round.kin',
   '                          (if (>= frow 0)\n                            (let [^I32 pw (gm-width avail room mode)',
   '                          (if (>= frow 999999)\n                            (let [^I32 pw (gm-width avail room mode)', ENGINE),
  ('M8 vertical-rl moves the glyphs the wrong way across', 'kin/textpass.kin',
   '                                (set tdy (- 0 px)))))))',
   '                                (set tdy px))))))', ENGINE),
  ('M9 an inline percentage reads as auto', 'kin/layoutfill.kin',
   '    (if (< size 0) (return v))',
   '    (if (< size 999999999) (return v))', ENGINE),
  ('M10 a nested span resolves against its parent span', 'kin/round.kin',
   '      (do (if (or (!= (bx-at boxes p (bf-outer)) (ot-inline))\n                  (!= (bx-at boxes p (bf-inner)) (it-flow)))\n            (return p))',
   '      (do (if (>= p 0)\n            (return p))', ENGINE),
  ('M11 a measured auto height is definite', 'kin/round.kin',
   '  (if (== (bm-content-block model box) 1) (return 0))',
   '  (if (== (bm-content-block model box) 7) (return 0))', ENGINE),
  ('M12 a negative percentage reads as auto', 'kin/sizing.kin',
   '    (if (and (< i n) (== (blob-u8 b i) 45))',
   '    (if (and (< i n) (== (blob-u8 b i) 999))', ENGINE),
  ('M13 the text pass reads a measured height as definite', 'kin/textpass.kin',
   '  (if (and (< b (cells-len auto)) (== (cells-at auto b) 1)) (return -1))',
   '  (if (and (< b (cells-len auto)) (== (cells-at auto b) 7)) (return -1))', ENGINE),
  ('M14 a vertical page reads top as of its block size', 'kin/round.kin',
   '                          (if (== vert 1)\n                            (do (set cw cb)',
   '                          (if (== vert 7)\n                            (do (set cw cb)', ENGINE),
]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/d1447'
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
    prev = (out / 'mutations.txt').read_text().splitlines() if (out / 'mutations.txt').exists() and only else []
    keep = [l for l in prev if not any(l.startswith(r.split(':')[0] + ':') for r in results)]
    (out / 'mutations.txt').write_text('\n'.join(keep + results) + '\n')
