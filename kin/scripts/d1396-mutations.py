#!/usr/bin/env python3
"""D1396 mutants: each must turn `bb engine` RED. Restores sources in finally."""
import os, subprocess, sys
from pathlib import Path
R = Path(__file__).resolve().parents[2]
M = [
 ('svg link not written', 'kin/svgpaint.kin', '    (return (sk-put tape bounds ordinal))))', '    (return 0)))'),
 ('baseline-shift ignored', 'kin/svgtext.kin', '        (set raise (st-shift nodes offsets computed root (cells-at who character) font)))', '        (set raise 0))'),
 ('textLength ignored', 'kin/svgtext.kin', '     (if (!= lengthened 0)\n', '     (if (== lengthened 12345678)\n'),
 ('textPath not turned', 'kin/svgtext.kin', '(set angle (+ angle (ag-degrees dx dy)))', '(set angle angle)'),
 ('fill ink dropped', 'kin/svgpaint.kin', '(dl-put-curve tape (cells-at computed 4) fill-ink fill path)', '(dl-put-curve tape (cells-at computed 4) 0 fill path)'),
 ('fr clamped below r', 'kin/svggradient.kin', '(if (== inner radius) (set inner (- radius 1)))', '(if (>= inner radius) (set inner (- radius 1)))'),
 ('kernel not turned', 'kin/filtergraph.kin', '(cells-at g (+ kernel (+ (* (- (- oy 1) i) ox) (- (- ox 1) j))))', '(cells-at g (+ kernel (+ (* i ox) j)))'),
 ('light elevation as azimuth', 'kin/filtergraph.kin', '(cells-push lv (quot (vg-sin el) 4096)))', '(cells-push lv (quot (vg-sin (cells-at g l)) 4096)))'),
]
M = [m for m in M if not os.environ.get('ONLY') or m[0] == os.environ['ONLY']]
env = dict(os.environ, GOCACHE=str(R / '.cache/go-build'), NOME_REQUIRE_TOOLS='1')
lock = R / '.mutation-lock'
lock.write_text('d1396\n')
out = open(R / 'docs/research/data/d1396/mutations.txt', 'a')
try:
    for name, f, old, new in M:
        p = R / f; orig = p.read_text()
        assert orig.count(old) == 1, name
        try:
            p.write_text(orig.replace(old, new))
            r = subprocess.run(['kin/scripts/cap', '1800', 'bb', 'engine'], cwd=R, env=env, capture_output=True, text=True)
            fails = [l for l in (r.stdout + r.stderr).splitlines() if 'FAIL' in l]
            line = '%s: %s rc=%d %s' % (name, 'RED' if (r.returncode != 0 or fails) else 'SURVIVED', r.returncode, ' | '.join(fails[:3])[:400])
        finally:
            p.write_text(orig)
        print(line, flush=True); out.write(line + '\n'); out.flush()
finally:
    lock.unlink()
