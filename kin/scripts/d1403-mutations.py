#!/usr/bin/env python3
"""D1403 mutants: each must turn its gate RED. Restores sources in finally.

ONLY=<name> runs one. Unit mutants run `bb unit`'s Go arm through
kin/scripts/unit (the laws are the same in four hosts); the blur mutant runs
`bb blur`. The window mutant survived D1401's `svg b19` engine rows (their
pattern cells sample away from the border's last column), so the law
`test-form-picture-joins-its-whole-border` was written for it."""
import os, subprocess, sys
from pathlib import Path
R = Path(__file__).resolve().parents[2]
UNIT = ['kin/scripts/cap', '1800', 'kin/scripts/unit', 'go']
BLUR = ['kin/scripts/cap', '1800', 'kin/scripts/blur', '', '']
M = [
 ('group skips a transparent pixel under every operator', 'kin/surface.kin',
  '(if (or (> sa 0) (!= keeps (su-opaque)))', '(if (or (> sa 0) (!= keeps keeps))', UNIT),
 ('form join window a pixel short', 'kin/rasterdl.kin',
  '(cells-at border-box 2) (cells-at border-box 3))', '(- (cells-at border-box 2) 1) (cells-at border-box 3))', UNIT),
 ('to-linear table read as from-linear', 'kin/filtergraph.kin',
  '(cells-push tolin (fq-tolin-at 0 i))', '(cells-push tolin (fq-fromlin-at 0 i))', UNIT),
 ('word memo ignores the table', 'kin/usedtext.kin',
  '(== (cells-at memo (+ key 1)) (+ table 1))', '(> (cells-at memo (+ key 1)) 0)', UNIT),
 ('blur tap reads one past the line', 'kin/blur.kin',
  '  (if (>= s steps) (return -1))\n  (return (+ base (* s stride))))',
  '  (if (> s steps) (return -1))\n  (return (+ base (* s stride))))', BLUR),
]
M = [m for m in M if not os.environ.get('ONLY') or m[0] == os.environ['ONLY']]
env = dict(os.environ, GOCACHE=str(R / '.cache/go-build'), NOME_REQUIRE_TOOLS='1')
lock = R / '.mutation-lock'
lock.write_text('d1403\n')
(R / 'docs/research/data/d1403').mkdir(parents=True, exist_ok=True)
out = open(R / 'docs/research/data/d1403/mutations.txt', 'a')
try:
    for name, f, old, new, gate in M:
        p = R / f; orig = p.read_text()
        assert orig.count(old) == 1, name
        try:
            p.write_text(orig.replace(old, new))
            r = subprocess.run(gate, cwd=R, env=env, capture_output=True, text=True)
            text = r.stdout + r.stderr
            fails = [l.strip() for l in text.splitlines() if '--- FAIL' in l or 'build failed' in l]
            fails += [l.strip() for l in text.splitlines() if 'FAIL' in l and l.strip() not in fails]
            line = '%s: %s rc=%d %s' % (name, 'RED' if (r.returncode != 0 or fails) else 'SURVIVED', r.returncode, ' | '.join(fails[:3])[:400])
        finally:
            p.write_text(orig)
        print(line, flush=True); out.write(line + '\n'); out.flush()
finally:
    lock.unlink()
