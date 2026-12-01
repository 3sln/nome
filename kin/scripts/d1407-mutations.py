#!/usr/bin/env python3
"""D1407 (B24's leftovers) mutants: each baked into the tree, the engine's
D1407 rows run, the file restored.

    kin/scripts/d1407-mutations.py [NAME-PREFIX]

RED = the engine exits non-zero with a failing D1407 row. Results go to
docs/research/data/d1407/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

ENGINE = (['kin/scripts/cap', '3000', 'kin/scripts/engine', 'D1407', '-v'], '    D1407')

# (name, file, old, new, gate)
MUTANTS = [
  ('M1 a value with two writers is never reported', 'kin/substitute.kin',
   '        (return (- -2 writer)))',
   '        (return -1))', ENGINE),
  ('M2 the used lengths ignore the suffix', 'kin/usedlen.kin',
   '                          (if (and (>= mx 0)',
   '                          (if (and (>= mx 1000000000)', ENGINE),
  ('M3 the marked var() is evaluated at the reader', 'kin/usedlen.kin',
   '        (do (set w (node-at nodes w (nf-parent)))',
   '        (do (set w w)', ENGINE),
  ('M4 a registered percentage is dropped', 'kin/usedlen.kin',
   '                  (if (!= pct 0)',
   '                  (if (== pct 7)', ENGINE),
  ('M5 a shorthand\'s marked text is not cut to the longhand', 'kin/substitute.kin',
   '        (if (>= tag 2)\n          (let [^Bytes cut (new-bytes)]',
   '        (if (>= tag 2000)\n          (let [^Bytes cut (new-bytes)]', ENGINE),
  ('M6 no first layout with the collapsed row item visible', 'kin/round.kin',
   '                (if (> struts 0)\n                  (rd-flex-restart',
   '                (if (> struts 1000)\n                  (rd-flex-restart', ENGINE),
  ('M7 the row strut keeps the nought width', 'kin/round.kin',
   '                      (if (> struts 0)\n                        (rd-flex-strut-widths',
   '                      (if (> struts 1000)\n                        (rd-flex-strut-widths', ENGINE),
  ('M8 the row strut takes its width along the line', 'kin/blocklayout.kin',
   '                        (let [^I32 shown (- 1 (ar-collapsed model kb))]',
   '                        (let [^I32 shown 1]', ENGINE),
  ('M9 no first layout in a wrapping column', 'kin/blocklayout.kin',
   '  (if (or (== wrap 0) (== definite 0)) (return 0))\n  (let [^:mut ^I32 any 0',
   '  (if (or (== wrap 0) (== definite 0)) (return 0))\n  (if (== wrap wrap) (return 0))\n  (let [^:mut ^I32 any 0', ENGINE),
  ('M10 the column strut is its own width, not its line\'s', 'kin/blocklayout.kin',
   '                  (if (> o w) (set w o)))',
   '                  (if (and (> o w) (== (ar-collapsed model kc) 1)) (set w o)))', ENGINE),
  ('M11 a row subgrid is never marked', 'kin/round.kin',
   '                            (mm-set-base-at model (+ (* kid (bm-stride)) (bm-grid-rowtab)) -2))',
   '                            (mm-set-base-at model (+ (* kid (bm-stride)) (bm-grid-rowtab)) -1))', ENGINE),
  ('M12 a row subgrid\'s items do not size the parent\'s rows', 'kin/blocklayout.kin',
   '                      (if (== sub 1)\n                        (bl-sub-contribute',
   '                      (if (== sub 7)\n                        (bl-sub-contribute', ENGINE),
  ('M13 a row subgrid\'s items stay where its own rows put them', 'kin/blocklayout.kin',
   '                (if (== (bl-sub-rows model sk) 1)',
   '                (if (== (bl-sub-rows model sk) 7)', ENGINE),
  ('M14 a row subgrid\'s edges are no margin on its first row', 'kin/blocklayout.kin',
   '                    (set rtop (bm-at model kb (bm-edges-block-start))))',
   '                    (set rtop 0))', ENGINE),
  ('M15 a row subgrid\'s stretched item keeps its own height', 'kin/blocklayout.kin',
   '                    (if (== al (ca-stretch))\n                      (if (== (af-at facts kc (af-height-auto)) 1)',
   '                    (if (== al 77777)\n                      (if (== (af-at facts kc (af-height-auto)) 1)', ENGINE),
]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/d1407'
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
    subprocess.run(['kin/scripts/emit'], stdout=subprocess.DEVNULL)
(out / ('mutations%s.txt' % ('-' + only.split()[0] if only else ''))).write_text('\n'.join(results) + '\n')
