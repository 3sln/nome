#!/usr/bin/env python3
"""D1410: mutants of the shape-outside corners, swept margins and path(),
each of which must turn `bb exclusion` red. Results go to
docs/research/data/d1410/mutations.txt."""
import subprocess
from pathlib import Path

import sys
ONLY = sys.argv[1] if len(sys.argv) > 1 else ''
repo = Path(__file__).resolve().parents[2]
K = 'kin/exclusion.kin'
MUTANTS = [
    ('capsule side dropped', K,
     '''                                                           ml)
                                                        dy)))))))
          (if (< dx 0)''',
     '''                                                           (i64 0))
                                                        dy)))))))
          (if (< dx 0)'''),
    ('slope sign flipped', K,
     '''                  (* (* (i64 a) (i64 w)) (i64 s1)))
               (i64 0))''',
     '''                  (* (* (i64 a) (i64 w)) (i64 s1)))
               (i64 -1000000000000))'''),
    ('peak read at its row only', K,
     '''                          (- 0 (ex-reach-inset y0 y1 na nb fa fb (+ u 1))))''',
     '''                          (- 0 (ex-reach-inset y0 y1 na nb fa fb u)))'''),
    ('margin-box top-right across grows by the left margin', K,
     '''  (if (== j 2) (return 2))
  (if (== j 3) (return 1))''',
     '''  (if (== j 2) (return 0))
  (if (== j 3) (return 1))'''),
    ('xywh right forgets the width', K,
     '''          (cells-push out (- (- 6400 (cells-at v 0)) (cells-at v 4)))''',
     '''          (cells-push out (- 6400 (cells-at v 0)))'''),
    ('path slack ignored', K,
     '''  (let [^I32 s (cells-at geo 0)
        ^I32 f (lu-sub from s)''',
     '''  (let [^I32 s 0
        ^I32 f (lu-sub from s)'''),
    ('round radii percentages of the rectangle', K,
     '''            (if (== (rem j 2) 1)
              (set basis rh))''',
     '''            (if (== (rem j 2) 1)
              (set basis ih))'''),
]
out = repo / 'docs/research/data/d1410'
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for name, path, old, new in MUTANTS:
        if not name.startswith(ONLY):
            continue
        p = repo / path
        orig = p.read_bytes()
        text = orig.decode()
        assert text.count(old) == 1, name
        try:
            p.write_text(text.replace(old, new, 1))
            subprocess.run(['kin/scripts/emit'], cwd=repo, stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL, check=True)
            r = subprocess.run(['kin/scripts/cap', '900', 'bb', 'exclusion', '', '-v'], cwd=repo,
                               stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            o = r.stdout.decode(errors='replace').splitlines()
            score = [l.strip() for l in o if 'exclusion:' in l]
            bad = [l.strip() for l in o if l.startswith('    ')]
            red = r.returncode != 0
            results.append('%s: %s -- %s; %s' % (name, 'RED' if red else 'SURVIVED',
                                                 ' '.join(score), (bad[:1] or [''])[0][:300]))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
    subprocess.run(['kin/scripts/emit'], cwd=repo, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
(out / ('mutations%s.txt' % ('-round' if ONLY else ''))).write_text('\n'.join(results) + '\n')
