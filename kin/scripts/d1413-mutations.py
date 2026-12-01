#!/usr/bin/env python3
"""D1413: mutants of clip-path's round radii, the shared shape() reader,
polygon() round, image shapes, four-value positions and the capsule's long
side, each of which must turn its gate red (`bb exclusion`, or `bb engine`
where only a rendered document reaches the code). Results go to
docs/research/data/d1413/mutations.txt."""
import subprocess
import sys
from pathlib import Path

ONLY = sys.argv[1] if len(sys.argv) > 1 else ''
repo = Path(__file__).resolve().parents[2]
X = 'kin/exclusion.kin'
H = 'kin/htmlclip.kin'
P = 'kin/projloop.kin'
EX, EN = 'exclusion', 'engine'
MUTANTS = [
    ('smooth cubic reflects a quadratic', X, EX,
     '''(if (and (== cubic 1) (== last 2)) (set was 1))''',
     '''(if (and (== cubic 1) (>= last 1)) (set was 1))'''),
    ('from end read as from start', X, EX,
     '''        (if (== (ex-word b toks w 3 101 110 100 0) 1)
          (set frame (sc-from-end)))''',
     '''        (if (== (ex-word b toks w 3 101 110 100 0) 1)
          (set frame (sc-from-start)))'''),
    ('cw drawn as ccw', X, EX,
     '''                (do (set bit 2) (set slot 7) (set v 1)))''',
     '''                (do (set bit 2) (set slot 7) (set v 0)))'''),
    ('a pixel row closed at its top', X, EX,
     '''(if (and (< from y1) (or (> to y0) (and (== to from) (== to y0))))''',
     '''(if (and (< from y1) (>= to y0))'''),
    ('image columns scaled by the height', X, EX,
     '''          (do (cells-push out (lu-add rx (ex-scale-floor lo rw w)))''',
     '''          (do (cells-push out (lu-add rx (ex-scale-floor lo rh w)))'''),
    ('polygon round unclamped', X, EX,
     '''                      (if (< want (i64 half))
                        (set t (i32 want)))))''',
     '''                      (set t (i32 want))))'''),
    ('polygon round turns the wrong way', X, EX,
     '''                  (if (> (- (* ux wy) (* uy wx)) (i64 0))
                    (set sweep 0)
                    (set sweep 1))))))''',
     '''                  (if (> (- (* ux wy) (* uy wx)) (i64 0))
                    (set sweep 1)
                    (set sweep 0))))))'''),
    ('long side foot not tested', X, EX,
     '''                  (if (or (<= dx dy)
                          (and (>= foot (- (lu-min x0 x1) 2))''',
     '''                  (if (or (<= dx (+ dy 100000000))
                          (and (>= foot (- (lu-min x0 x1) 2))'''),
    ('m len from a ceiled length', X, EX,
     '''              (set ml (i64 (ex-ceil-root (* mm l2))))))''',
     '''              (set ml (* (i64 m) (i64 seglen)))))'''),
    ('far-side offset added', X, EX,
     '''                  (do (cells-set pairs at (- (cells-at pairs at) (cells-at v 0)))''',
     '''                  (do (cells-set pairs at (+ (cells-at pairs at) (cells-at v 0)))'''),
    ('clip round radii of the rectangle again', H, EN,
     '''     (cells-push raw 0) (cells-push raw (hc-pair args (* ix 2) rw))''',
     '''     (cells-push raw 0) (cells-push raw (hc-pair args (* ix 2) w))'''),
    ('threshold met counts', P, EN,
     '''                    (if (> (* (i64 a) (i64 1000000)) (* (i64 threshold) (i64 255)))''',
     '''                    (if (>= (* (i64 a) (i64 1000000)) (* (i64 threshold) (i64 255)))'''),
]
out = repo / 'docs/research/data/d1413'
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for name, path, gate, old, new in MUTANTS:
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
            r = subprocess.run(['kin/scripts/cap', '1800', 'bb', gate, '', '-v'], cwd=repo,
                               stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            o = r.stdout.decode(errors='replace').splitlines()
            score = [l.strip() for l in o if (gate + ':') in l]
            bad = [l.strip() for l in o if l.startswith('    ') and l.strip()]
            red = r.returncode != 0
            results.append('%s (bb %s): %s -- %s; %s' % (name, gate, 'RED' if red else 'SURVIVED',
                                                        ' '.join(score), (bad[:1] or [''])[0][:300]))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
    subprocess.run(['kin/scripts/emit'], cwd=repo, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
(out / ('mutations%s.txt' % ('-' + ONLY.replace(' ', '-') if ONLY else ''))).write_text('\n'.join(results) + '\n')
