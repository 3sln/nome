#!/usr/bin/env python3
"""D1320 mutants: implicit tracks before line 1, and grid-auto-* cycling.

Each mutant is baked into kin, `bb engine` runs (it re-emits), the file is
restored in `finally`. RED = exit non-zero with a `grid before line 1` or
`grid implicit tracks` row failing.
"""
import os, subprocess
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)
out = repo / 'docs/research/data/d1320'
out.mkdir(parents=True, exist_ok=True)
mutants = [
    ('M1 tracks before the grid cycle forwards, not backwards', 'kin/round.kin',
     '(set idx (- (- have 1) (rem (- (- n 1) j) have))))', '(set idx (rem j have)))'),
    ('M2 no axis ever needs a track in front', 'kin/round.kin',
     '    (let [^I32 before (- (+ base 1) low)]', '    (let [^I32 before (* 0 (- (+ base 1) low))]'),
    ('M3 a placement is not moved by the base', 'kin/gridtemplate.kin',
     '      (do (set line (+ line shift))\n', '      (do (set line (+ line 0))\n'),
    ('M4 tracks after the grid do not cycle', 'kin/round.kin',
     '              (set idx (rem j have)))\n            (rd-grid-auto-push tmp have idx tracks))\n          (set j (+ j 1))))\n    (return n)))',
     '              (set idx (* 0 (rem j have))))\n            (rd-grid-auto-push tmp have idx tracks))\n          (set j (+ j 1))))\n    (return n)))'),
    ('M5 a named span before line 1 is clamped to it', 'kin/gridtemplate.kin',
     '          ^:mut ^I32 line (+ first shift)]', '          ^:mut ^I32 line (+ (+ first shift) (- 1 (+ first shift)))]'),
]
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for name, path, old, new in mutants:
        p = Path(path)
        orig = p.read_bytes()
        text = orig.decode()
        assert text.count(old) == 1, name
        try:
            p.write_text(text.replace(old, new, 1))
            r = subprocess.run(['kin/scripts/cap', '1800', 'bb', 'engine', '', '-v'],
                               stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            o = r.stdout.decode(errors='replace').splitlines()
            bad = [l.strip() for l in o if l.startswith('    grid before line 1') or l.startswith('    grid implicit tracks')]
            others = [l.strip() for l in o if l.startswith('    ') and not l.startswith('      ') and l not in bad]
            red = r.returncode != 0 and bad
            results.append('%s: %s -- rc=%d; %s' % (name, 'RED' if red else 'SURVIVED', r.returncode, ' | '.join(bad[:4] or others[:3])))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
(out / 'mutations.txt').write_text('\n'.join(results) + '\n')
