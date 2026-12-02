#!/usr/bin/env python3
"""D1451 (P2.18, B24's last four) mutants: each baked into the tree, the
engine's D1451 rows run, the file restored.

    kin/scripts/d1451-mutations.py [NAME-PREFIX]

RED = the engine exits non-zero with a failing D1451 row. Results go to
docs/research/data/d1451/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

ENGINE = (['kin/scripts/cap', '3000', 'kin/scripts/engine', 'D1451', '-v'], '    D1451')

# (name, file, old, new, gate)
MUTANTS = [
  ('M1 no font-size or line-height cycle', 'kin/substitute.kin',
   '        (if (> (cn-count cnames) 0)',
   '        (if (> (cn-count cnames) 1000000)', ENGINE),
  ('M2 the custom property in a cycle keeps its value', 'kin/substitute.kin',
   '            (if (== (su-own-cycle style index nodes cnames ctext cdt cdx cdb el row depth) 1)',
   '            (if (== (su-own-cycle style index nodes cnames ctext cdt cdx cdb el row depth) 7)', ENGINE),
  ('M3 a font-size marks no var()', 'kin/substitute.kin',
   '(if (== (cells-at ws q) at) (cells-set ws q -1))',
   '(cells-set ws q -1)', ENGINE),
  ('M4 the font-size chain ignores the suffix', 'kin/usedlen.kin',
   '        (if (>= mx 0)\n          (let [^Bytes mt (new-bytes)]\n            (if (== (ul-mixed-text t mx el',
   '        (if (>= mx 1000000000)\n          (let [^Bytes mt (new-bytes)]\n            (if (== (ul-mixed-text t mx el', ENGINE),
  ('M5 every mark takes the first writer', 'kin/usedlen.kin',
   '^:mut ^I32 wi nth]',
   '^:mut ^I32 wi 0]', ENGINE),
  ('M6 no row is settled', 'kin/unitfaces.kin',
   '(if (== (ul-settle tb rows nodes sizes lens um vp root w h first -1) 0)',
   '(if (== 0 0)', ENGINE),
  ('M7 Value marks no var()', 'kin/substitute.kin',
   '    (if (< (cells-len info) 3) (return 0))\n    (return (su-mark-suffix',
   '    (if (< (cells-len info) 3000) (return 0))\n    (return (su-mark-suffix', ENGINE),
  ('M8 an unregistered var() is no text of the declaration', 'kin/substitute.kin',
   '                (set flags (bit-or flags 1))\n                (set flags (bit-or flags 2)))',
   '                (set flags (bit-or flags 1))\n                (set flags flags))', ENGINE),
  ('M9 a registered custom property is never absolute in Value', 'kin/substitute.kin',
   '          (su-append body out)\n          (bytes-push out (ut-mixed-mark))',
   '          (su-append body out)\n          (return 0)\n          (bytes-push out (ut-mixed-mark))', ENGINE),
]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/d1451'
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
            bad = [l.strip() for l in o if l.startswith(mark)]
            red = r.returncode != 0 and bool(bad)
            tail = ' | '.join(bad[:3]) or ' | '.join(o[-3:])
            results.append('%s: %s -- rc=%d; %s' % (name, 'RED' if red else 'SURVIVED', r.returncode, tail[:400]))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
    subprocess.run(['kin/scripts/emit'], stdout=subprocess.DEVNULL)
(out / ('mutations%s.txt' % ('-' + only.split()[0] if only else ''))).write_text('\n'.join(results) + '\n')
