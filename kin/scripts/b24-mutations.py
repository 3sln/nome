#!/usr/bin/env python3
"""B24 mutants: each baked into the tree, its gate run, the file restored.

    kin/scripts/b24-mutations.py [NAME-PREFIX]

RED = the gate exits non-zero with a failing B24 row (engine) or a failed law
(unit). Results go to docs/research/data/b24/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

ENGINE = (['kin/scripts/cap', '1800', 'kin/scripts/engine', 'B24', '-v'], '    B24')
UNIT = (['kin/scripts/cap', '1800', 'kin/scripts/unit', 'go'], 'FAIL')

# (name, file, old, new, gate)
MUTANTS = [
  ('M1 a percentage spacing is of the writer\'s font size', 'kin/usedlen.kin',
   '(cells-set ctx (cx-basis) (ul-font-size sizes el root)))))',
   '(cells-set ctx (cx-basis) (ul-font-size sizes lw root)))))', ENGINE),
  ('M2 word-spacing keeps no percentage', 'kin/usedlen.kin',
   '(if (or (== k (ul-letter-spacing)) (== k (ul-word-spacing)))',
   '(if (== k (ul-letter-spacing))', ENGINE),
  ('M3 cqw reads the block axis', 'kin/cssvalues.kin',
   '          (return (mul-one-signed p ci))))\n    (if (== kind (lk-cqh))',
   '          (return (mul-one-signed p cb))))\n    (if (== kind (lk-cqh))', ENGINE),
  ('M4 any container gives the block axis', 'kin/usedlen.kin',
   '(if (and (== kind 2) (== got-b 0))',
   '(if (and (> kind 0) (== got-b 0))', ENGINE),
  ('M5 the nearest container is not the first', 'kin/usedlen.kin',
   '(if (and (> kind 0) (== got-i 0))',
   '(if (> kind 0)', ENGINE),
  ('M6 a document with only cq units projects once', 'host/go/nome/document.go',
   '		any = cq.CqUnitsIn(t) == 1',
   '		any = cq.CqUnitsIn(t) == 7', ENGINE),
  ('M7 inline-size is not a container feature', 'kin/media.kin',
   '      (md-set out s 10 inl)',
   '      (md-set out s 9 inl)', ENGINE),
  ('M8 block-size containment is ignored', 'kin/blocklayout.kin',
   '(== (ar-size-contained model box) 1))',
   '(== (ar-size-contained model box) 7))', ENGINE),
  ('M9 a horizontal -webkit-box stays a flow-root', 'kin/layoutfill.kin',
   '        (cells-set disp (+ base (dp-inner)) (it-flex))))',
   '        (cells-set disp (+ base (dp-inner)) (it-flow-root))))', ENGINE),
  ('M10 a legacy box\'s items shrink', 'kin/layoutfill.kin',
   '(bm-set-flex-item model row 0 0 basis (ut-flex-align t rows nodes el))',
   '(bm-set-flex-item model row 0 1000 basis (ut-flex-align t rows nodes el))', ENGINE),
  ('M11 a collapsed flex item keeps its main size', 'kin/round.kin',
   '(do (set base 0) (set hyp 0) (set lo 0) (set hi 0) (set edges 0)))',
   '(do (set lo 0) (set edges 0)))', ENGINE),
  ('M12 a collapsed table row keeps its height', 'kin/blocklayout.kin',
   '              (cells-set rh cr 0))',
   '              (cells-set rh cr (cells-at rh cr)))', ENGINE),
  ('M13 a registered length keeps the declaration\'s writer', 'kin/substitute.kin',
   '              (return (su-answer info cw r)))))',
   '              (return (su-answer info at r)))))', ENGINE),
  ('M14 auto-phrase finds no phrase', 'kin/linebreak.kin',
   '  (return (lb-phrase-start (cells-at text (+ at 1)))))',
   '  (return 0))', UNIT),
  ('M15 auto-phrase is normal', 'kin/linebreak.kin',
   '            (and (== (lb-tailor-words tailor) (lb-wb-auto-phrase))',
   '            (and (== (lb-tailor-words tailor) 7)', UNIT),
]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/b24'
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
            bad = [l.strip() for l in o if l.startswith(mark) or (mark == 'FAIL' and 'FAIL' in l)]
            red = r.returncode != 0 and bool(bad)
            tail = ' | '.join(bad[:3]) or ' | '.join(o[-3:])
            results.append('%s: %s -- rc=%d; %s' % (name, 'RED' if red else 'SURVIVED', r.returncode, tail[:400]))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
(out / ('mutations%s.txt' % ('-' + only.split()[0] if only else ''))).write_text('\n'.join(results) + '\n')
