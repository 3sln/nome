#!/usr/bin/env python3
"""D1400 (B24 leftovers) mutants: each baked into the tree, its gate run, the
file restored.

    kin/scripts/d1400-mutations.py [NAME-PREFIX]

RED = the gate exits non-zero with a failing B24 row (engine) or a failed
colour row (color). Results go to docs/research/data/d1400/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

ENGINE = (['kin/scripts/cap', '1800', 'kin/scripts/engine', 'B24', '-v'], '    B24')
COLOR = (['kin/scripts/cap', '1800', 'kin/scripts/color', 'cqw', ''], '  colour:')

# (name, file, old, new, gate)
MUTANTS = [
  ('M1 a style feature never equals its value', 'kin/cq.kin',
   '            (if (== have (cq-norm-hash b vfrom vto fold))',
   '            (if (== have (+ (cq-norm-hash b vfrom vto fold) 1))', ENGINE),
  ('M2 a style query\'s name is not asked', 'kin/cq.kin',
   '                (do (if (== named 0)\n                      (return a))\n                    (let [^I32 nf',
   '                (do (if (>= named 0)\n                      (return a))\n                    (let [^I32 nf', ENGINE),
  ('M3 the style section never moves once written', 'kin/cqstyle.kin',
   '            (if (== same 1)\n              (return 0)))))',
   '            (if (>= same 0)\n              (return 0)))))', ENGINE),
  ('M4 scroll-state() is unknown, not never', 'kin/cq.kin',
   '      (if (== (bit-and kinds 2) 2)',
   '      (if (== (bit-and kinds 2) 7)', ENGINE),
  ('M5 a size feature does not pick a size container', 'kin/cq.kin',
   '                  (set kinds (bit-or kinds 4))))))',
   '                  (set kinds (bit-or kinds 0))))))', ENGINE),
  ('M6 a collapsed column item keeps its flex item cells', 'kin/blocklayout.kin',
   '    (if (== (ar-collapsed model kb) 1)\n      (do (if (== push 1)',
   '    (if (== (ar-collapsed model kb) 7)\n      (do (if (== push 1)', ENGINE),
  ('M7 a collapsed column item keeps its outer height', 'kin/blocklayout.kin',
   '    (if (== (ar-collapsed model kb) 1)\n      (return 0))',
   '    (if (== (ar-collapsed model kb) 7)\n      (return 0))', ENGINE),
  ('M8 a var() inside calc() keeps the declaration\'s writer', 'kin/substitute.kin',
   '      (return writer))))',
   '      (return -1))))', ENGINE),
  ('M9 the colour gate gives no container', 'kin/scripts/color.go',
   '	if cq > 0 {\n		port.CellsSet(mc',
   '	if cq > 1e9 {\n		port.CellsSet(mc', COLOR),
  ('M10 one style query is never asked again', 'host/go/nome/document.go',
   '	for round := int32(0); round < cq.CqRounds(); round++ {\n		want := port.NewCells()',
   '	for round := int32(0); round < 0; round++ {\n		want := port.NewCells()', ENGINE),
  ('M11 a subgrid\'s own line names are filed under no box', 'kin/gridtemplate.kin',
   '              (cells-push out snk)',
   '              (cells-push out (- snk 1))', ENGINE),
]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/d1400'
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
            if mark == '  colour:':
                bad = [l.strip() for l in o if l.startswith(mark) and '100.0%' not in l]
            else:
                bad = [l.strip() for l in o if l.startswith(mark)]
            red = r.returncode != 0 and bool(bad)
            tail = ' | '.join(bad[:3]) or ' | '.join(o[-3:])
            results.append('%s: %s -- rc=%d; %s' % (name, 'RED' if red else 'SURVIVED', r.returncode, tail[:400]))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
(out / ('mutations%s.txt' % ('-' + only.split()[0] if only else ''))).write_text('\n'.join(results) + '\n')
