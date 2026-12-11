#!/usr/bin/env python3
"""mutants.py -- D1651/D1653's mutants: each baked into kin/, emitted, and the
`bb engine` scaling rows ("D1651 D1653 ...") run; each must turn them red.
Takes .mutation-lock and restores every source in `finally`."""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[4]
os.chdir(repo)
lock = repo / '.mutation-lock'
lock.mkdir()
M = [
    ('M1 a use is its own name (no same-page lookup)', 'kin/pdfdl.kin',
     '''              (do (if (== (pd-pics-row pics r 0) page) (return other))''',
     '''              (do (if (== (pd-pics-row pics r 0) -7) (return other))'''),
    ('M2 the resources name every picture (no recording read)', 'kin/pdfdl.kin',
     '''        ^I32 own (cells-len pics)''', '''        ^I32 own 0'''),
    ('M3 the page rows start at row nought', 'kin/pdfdl.kin',
     '''  (return (pd-pics-first pics page)))''', '''  (return 0))'''),
    ('M4 the pending index rebuilt at every lookup', 'kin/resolveloop.kin',
     '''  (if (< (cells-len dx) 2) (rs-dx-reset dx))''', '''  (rs-dx-reset dx)'''),
    ('M5 the footnote arenas keep every note', 'kin/generated.kin',
     '''                    (cells-drop call 0)
                    (cells-drop marker 0)
''', ''),
    ('M6 the picture list scans for listed', 'kin/generated.kin',
     '''              (if (== (cells-at listed el) 0)''',
     '''              (if (== (gn-pl-scan out el) 0)'''),
]
EXTRA = {'M6': ('kin/generated.kin', '(defn ^:pub ^I32 gn-picture-list',
                '''(defn ^I32 gn-pl-scan [^Cells out ^I32 el]
  (let [^:mut ^I32 seen 0 ^:mut ^I32 j 0]
    (while (< j (cells-len out)) (do (if (== (cells-at out j) el) (set seen 1)) (set j (+ j 1))))
    (return seen)))

''')}
only = sys.argv[1:]
saved = {}
try:
    for name, path, old, new in M:
        tag = name.split()[0]
        if only and tag not in only:
            continue
        src = Path(path).read_text()
        saved.setdefault(path, src)
        assert src.count(old) == 1, (name, src.count(old))
        mut = src.replace(old, new)
        if tag in EXTRA:
            p2, anchor, text = EXTRA[tag]
            mut = mut.replace(anchor, text + anchor, 1)
        Path(path).write_text(mut)
        e = subprocess.run(['kin/scripts/emit'], capture_output=True, text=True)
        r = subprocess.run(['kin/scripts/cap', '900', 'bb', 'engine', 'D1651 D1653'], capture_output=True, text=True)
        out = r.stdout + r.stderr
        red = r.returncode != 0 or 'FAIL' in out
        fails = [l.strip() for l in out.splitlines() if 'FAIL' in l][:3]
        print(f'{tag}: {"RED" if red else "SURVIVED"} (emit {e.returncode}, engine {r.returncode}) {name}', flush=True)
        for l in fails:
            print('   ', l[:300], flush=True)
        Path(path).write_text(saved[path])
finally:
    for p, s in saved.items():
        Path(p).write_text(s)
    subprocess.run(['kin/scripts/emit'], capture_output=True)
    lock.rmdir()
