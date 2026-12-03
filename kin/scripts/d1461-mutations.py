#!/usr/bin/env python3
"""D1461 mutants: baked into the tree in groups whose rows do not overlap
(or whose row reports each case in its own position), the `svg d1461` engine
rows run, every file restored.

    kin/scripts/d1461-mutations.py [GROUP]

RED = `kin/scripts/engine "svg d1461" -v` exits non-zero and the row the
mutant aims at fails (the attribution column). Results go to
docs/research/data/d1461/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

# (group, name, file, old, new, the row it must turn RED)
MUTANTS = [
  ('A', 'M1 a display:none ancestor no longer hides it', 'kin/svgforeign.kin',
   '(do (if (== (cells-at disp (+ (* up (dp-size)) (dp-outer))) (ot-none)) (set ok 0))',
   '(do (if (== (cells-at disp (+ (* up (dp-size)) (dp-outer))) -999) (set ok 0))',
   'draws nothing (4th: under a display:none group)'),
  ('A', 'M2 the ancestors\' transforms are skipped', 'kin/svgforeignbox.kin',
   '(if (== (sd-attr nodes attrs text (cells-at chain k) (sn-transform) 0 own) 1)',
   '(if (== (sd-attr nodes attrs text (cells-at chain k) (sn-transform) 0 own) 7)',
   'viewBox fit and the group\'s translate; a rotated group'),
  ('A', 'M3 a link keeps its untransformed rectangle', 'kin/svgforeignlink.kin',
   '    (if (< at 0)\n      (do (cells-push out x)',
   '    (if (< at 2147483647)\n      (do (cells-push out x)',
   'its link\'s annotation'),
  ('A', 'M4 a nought-size foreignObject renders', 'kin/svgforeign.kin',
   '    (if (== (sd-attr nodes attrs text el word 0 value) 0) (return 0))\n    (cells-push cursor 0)\n    (let [^I32 v (sp-number (bytes-blob value) cursor 1024 0)]\n      (if (== v (vp-error)) (return 0))\n      (if (<= v 0) (return 0))))',
   '    (if (== (sd-attr nodes attrs text el word 0 value) 0) (return 1))\n    (cells-push cursor 0)\n    (let [^I32 v (sp-number (bytes-blob value) cursor 1024 0)]\n      (if (== v (vp-error)) (return 0))\n      (if (<= v 0) (return 0))))',
   'draws nothing (2nd: of nought size)'),
  ('C', 'M2b the ancestors\' transforms are skipped (rotation row strengthened)', 'kin/svgforeignbox.kin',
   '(if (== (sd-attr nodes attrs text (cells-at chain k) (sn-transform) 0 own) 1)',
   '(if (== (sd-attr nodes attrs text (cells-at chain k) (sn-transform) 0 own) 7)',
   'a rotated group (the picture\'s own Form turns its empty group too, so the row reads the page-level wrapper)'),
  ('B', 'M5 one inside <defs> renders', 'kin/svgforeign.kin',
   '(if (and (== (fo-named nodes text p (sn-g)) 0) (== (fo-named nodes text p (sn-a)) 0))',
   '(if (and (== (fo-named nodes text p (sn-g)) 0) (== (fo-named nodes text p (sn-a)) 7))',
   'draws nothing (1st: in <defs>)'),
  ('B', 'M6 the viewBox fit is not applied', 'kin/svgforeignbox.kin',
   '      (if (== (vp-compose local viewport total) 0) (return 0))',
   '      (if (== (vp-compose local local total) 0) (return 0))',
   'viewBox fit and the group\'s translate'),
  ('B', 'M7 a switch\'s unpicked child renders', 'kin/svgforeign.kin',
   '            (if (!= (sg-switch-pick nodes attrs text p) child) (return -1))',
   '            (if (== (sg-switch-pick nodes attrs text p) (- -7 child)) (return -1))',
   'draws nothing (5th: a switch\'s unpicked child)'),
  ('B', 'M8 the root is no containing block', 'kin/svgforeignbox.kin',
   '            (do (cells-set posn b (- -2 (cells-at parents b))) (set count (+ count 1))))',
   '            (set count (+ count 1)))',
   'its box clips (the box is placed against the page, not the SVG)'),
]

group = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/d1461'
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for g in sorted({m[0] for m in MUTANTS}):
        if group and g != group:
            continue
        batch = [m for m in MUTANTS if m[0] == g]
        originals = {}
        try:
            for _, name, path, old, new, _ in batch:
                p = Path(path)
                if p not in originals:
                    originals[p] = p.read_bytes()
                text = p.read_text()
                assert text.count(old) == 1, name
                p.write_text(text.replace(old, new, 1))
            r = subprocess.run(['kin/scripts/cap', '2400', 'kin/scripts/engine', 'svg d1461', '-v'],
                               stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            o = r.stdout.decode(errors='replace').splitlines()
            report = []
            for i, l in enumerate(o):
                if l.startswith('    svg d1461'):
                    report.append(' / '.join(x.strip() for x in o[i:i + 3]))
            results.append('group %s (%s): rc=%d' % (g, ', '.join(m[1] for m in batch), r.returncode))
            for _, name, _, _, _, row in batch:
                results.append('  %s -- aims at: %s' % (name, row))
            results.extend('  FAIL ' + x[:600] for x in report)
            if not report:
                results.extend('  tail ' + x for x in o[-5:])
            print('\n'.join(results), flush=True)
        finally:
            for p, b in originals.items():
                p.write_bytes(b)
finally:
    lock.rmdir()
(out / ('mutations%s.txt' % ('-' + group if group else ''))).write_text('\n'.join(results) + '\n')
