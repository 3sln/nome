#!/usr/bin/env python3
"""B19 mutants: each must turn a `svg b19` engine row RED (docs/research/data/b19/mutations.txt)."""
import os, subprocess, sys
from pathlib import Path
REPO = Path(__file__).resolve().parents[2]
MUTANTS = [
    ('offset ignores dy', 'kin/svgfilter.kin',
     '(do (cells-set params 0 (sf-scale (cells-at params 0) pu bw)) (cells-set params 1 (sf-scale (cells-at params 1) pu bh))))\n              (if (== kind 3)',
     '(do (cells-set params 0 (sf-scale (cells-at params 0) pu bw)) (cells-set params 1 0)))\n              (if (== kind 3)'),
    ('the default region is the box, not -10%/120%', 'kin/svgfilter.kin',
     '(if (== fw (sf-none)) (set fw (vp-div (* (i64 bw) (i64 6)) (i64 5)))',
     '(if (== fw (sf-none)) (set fw bw)'),
    ('linearRGB conversion skipped', 'kin/filtergraph.kin',
     '(defn ^I32 fq-space [^:mut ^Cells buf ^I32 from ^I32 to ^Cells tolin ^Cells fromlin]\n  (if (== from to) (return 0))',
     '(defn ^I32 fq-space [^:mut ^Cells buf ^I32 from ^I32 to ^Cells tolin ^Cells fromlin]\n  (if (>= from -1) (return 0))'),
    ('composite in ignores in2 alpha', 'kin/filtergraph.kin',
     '(if (== op 1) (set v (su-mul ca ab)))', '(if (== op 1) (set v ca))'),
    ('dilate is erode', 'kin/filtergraph.kin',
     '(return (fq-morph a w h (cells-at g p) (fq-round rx dpi) (fq-round ry dpi) out))',
     '(return (fq-morph a w h 0 (fq-round rx dpi) (fq-round ry dpi) out))'),
    ('a result name is never found', 'kin/svgfilter.kin',
     '(if (== same 1) (return j))', '(if (== same 2) (return j))'),
    ('an empty filter renders the element', 'kin/svgpaint.kin',
     '(cells-set program (+ q 1) 0) (cells-set program (+ q 2) 0)\n             (if (== compiled 1)',
     '(cells-set program (+ q 1) 0) (cells-set program (+ q 2) 0)\n             (if (== compiled 2) (return 0))\n             (if (== compiled 1)'),
    ('HTML url() is not compiled', 'kin/filtervalue.kin',
     '(if (> (fv-graphs program) 0)\n        (do (if (== field (us-backdrop-filter)) (return 0))',
     '(if (> (fv-graphs program) 0)\n        (do (if (>= field 0) (return 0))'),
]
if sys.argv[1:] == ['--check']:
    for name, path, old, new in MUTANTS: print((REPO / path).read_text().count(old), name)
    sys.exit(0)
lock = REPO / '.mutation-lock'
fd = os.open(lock, os.O_CREAT | os.O_EXCL | os.O_WRONLY)
os.write(fd, str(os.getpid()).encode()); os.close(fd)
results = []
try:
    for name, path, old, new in MUTANTS:
        p = REPO / path; original = p.read_text()
        assert original.count(old) == 1, (name, original.count(old))
        try:
            p.write_text(original.replace(old, new))
            r = subprocess.run(['kin/scripts/cap', '3600', 'kin/scripts/engine', 'svg b19', '-v'], cwd=REPO, capture_output=True, text=True)
            out = r.stdout + r.stderr
            red = [l.strip() for l in out.splitlines() if l.startswith('    svg b19:')]
            verdict = 'RED' if r.returncode != 0 and red else 'SURVIVED'
            results.append('%s %s: %s' % (verdict, name, '; '.join(red[:3])))
            print(results[-1], flush=True)
        finally:
            p.write_text(original)
finally:
    lock.unlink()
print('%d of %d RED' % (sum(r.startswith('RED') for r in results), len(results)))
