#!/usr/bin/env python3
"""D1420 mutants: each must turn a `bb engine D1420` row RED. Restores in finally."""
from pathlib import Path
import os, subprocess, sys
repo = Path(__file__).resolve().parents[2]
MUTANTS = [
    ('shorthand: wide keyword spread only for border/outline', 'kin/shorthand.kin',
     '      (if (>= (decl-wide b toks from to prop) 0)\n        (let [^I32 name-wide',
     '      (if (and (or (== prop (prop-border)) (== prop (prop-outline))) (>= (decl-wide b toks from to prop) 0))\n        (let [^I32 name-wide'),
    ('textpass: overflow clip is a bottom-edge baseline again', 'kin/textpass.kin',
     '(if (< (ut-word t rows el (us-overflow-x) (kwt-overflow)) 0)',
     '(if (!= (ut-word t rows el (us-overflow-x) (kwt-overflow)) 0)'),
    ('formvalue: an empty control has no line', 'kin/formvalue.kin',
     '(if (and (== n 0) (or (== tag2 (tag-input)) (== tag2 (tag-select))))\n   (do (cells-push value 32) (set n 1)))',
     '(if (== n 0) (return 1))'),
    ('blocklayout: a repeated header keeps no top edge', 'kin/blocklayout.kin',
     '(if (and (== sliced 1) (and (== first 0) (== head-count 0))) (set header 0))',
     '(if (and (== sliced 1) (== first 0)) (set header 0))'),
    ('blocklayout: a repeated footer keeps no bottom edge', 'kin/blocklayout.kin',
     '(or (== ebe 0) (> foot-count 0))',
     '(== ebe 0)'),
]
lock = repo/'.mutation-lock'
assert not lock.exists(), 'mutation lock held'
lock.write_text('d1420\n')
out = []
try:
    for name, rel, old, new in MUTANTS:
        if os.environ.get('MUT_ONLY') and os.environ['MUT_ONLY'] not in name: continue
        p = repo/rel; src = p.read_text()
        assert src.count(old) == 1, (name, 'anchor')
        try:
            p.write_text(src.replace(old, new))
            subprocess.run(['./kin/scripts/emit'], cwd=repo, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            r = subprocess.run(['kin/scripts/cap', '900', 'bb', 'engine', 'D1420', '-v'], cwd=repo, capture_output=True, text=True)
            text = r.stdout + r.stderr
            fails = [l.strip() for l in text.splitlines() if l.startswith('    D1420')]
            verdict = 'RED' if (r.returncode != 0 and fails) or 'panic' in text else 'SURVIVED'
            line = f'{verdict}  {name}: ' + ('; '.join(fails) if fails else text.strip().splitlines()[-1] if text.strip() else '')
        finally:
            p.write_text(src)
        print(line, flush=True); out.append(line)
finally:
    lock.unlink(missing_ok=True)
    subprocess.run(['./kin/scripts/emit'], cwd=repo, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
if len(sys.argv) > 1: Path(sys.argv[1]).write_text('\n'.join(out) + '\n')
