#!/usr/bin/env python3
"""Mutants of B15's widened dictionary reader and trie (`nome.hyphenreg`,
`nome.hyphen`, `nome.lines`): each must turn the Go laws (`kin/scripts/unit
go`) or the engine's registered-hyphenation rows red. Writes
docs/research/data/<d>/mutations.txt (argv[1], e.g. d1368). Takes
.mutation-lock; every source is restored by its bytes."""
from pathlib import Path
import subprocess, sys

repo = Path(__file__).resolve().parents[2]
REG, HY, LN = 'kin/hyphenreg.kin', 'kin/hyphen.kin', 'kin/lines.kin'
UNIT = ['kin/scripts/cap', '1800', 'kin/scripts/unit', 'go']
ENGINE = ['kin/scripts/cap', '1800', 'kin/scripts/engine', 'registered hyphenation']
MUTANTS = [
    ('a wide symbol read one short', HY, '(return (+ (* (+ 63 (hy-fixed reg (+ at 1) 2)) 4) 3))',
     '(return (+ (* (+ 62 (hy-fixed reg (+ at 1) 2)) 4) 3))', UNIT),
    ('symbol 63 written in one unit', REG, '(if (< sym 63) (do (cells-push out sym) (return 1)))',
     '(if (< sym 64) (do (cells-push out sym) (return 1)))', UNIT),
    ('an alphabet of 64 kept narrow', REG, '(if (>= asize 64) (set hdr 3))', '(if (>= asize 65) (set hdr 3))', UNIT),
    ('a wide record\'s flags read after one unit', HY, '(if (== (hy-unit-in reg node) 63) (set width 3))', '', UNIT),
    ('punctuation still refused', REG, '(if (and (>= cls 1) (<= cls 22)) (return 1)))', '(if (and (>= cls 1) (<= cls 8)) (return 1)))', UNIT),
    ('a .dic\'s double digit the first', REG, '(set pending (- c 48))', '(if (== digit 0) (set pending (- c 48)))', UNIT),
    ('a .dic repeat merged by maximum', REG, '(if (< (hr-put nodes pats vals alts key values points nonstandard) 0)',
     '(if (< (hr-put nodes pats vals alts key values points 0) 0)', UNIT),
    ('a change without = still refused', REG, '      (if (== eqs 0) (return 0))\n', '      (if (== eqs 0) (return (hr-fail-run why (hr-p-ns-shape) cps from to)))\n', UNIT),
    ('the compound left minimum one short', HY, '(while (and (< (+ q 1) cl) (< q ws))', '(while (and (< q cl) (< q ws))', UNIT),
    ('a boundary not ending its left part', HY, '(if (== (rem (cells-at h i) 2) 1) (set r2 0))', '', UNIT),
    ('NOHYPHEN not before a string', HY, '(if (> k 0) (cells-set h (- k 1) 0))', '', UNIT),
    ('NOHYPHEN only its first string', REG, '        (set i (+ e 1)))))\n  (return 0))\n\n(defn ^I32 hr-dic-lines',
     '        (set i to))))\n  (return 0))\n\n(defn ^I32 hr-dic-lines', UNIT),
    ('two levels walked as one', HY, '(if (== (hy-meta reg dictionary 5) 1) (return (hy-two-level reg dotted out dictionary))))',
     '(if (== (hy-meta reg dictionary 5) 9) (return (hy-two-level reg dotted out dictionary))))', UNIT),
    ('an 8-bit set read one off', REG, '(cs-byte (- enc 2) c)', '(cs-byte (- enc 1) c)', UNIT),
    ('a macro argument not substituted', REG, '(do (cells-append made cps a0 (- a1 a0)) (set q (+ q 2)))', '(do (set q (+ q 2)))', UNIT),
    ('a registered dictionary\'s punctuation not a word letter', LN, '(return (hy-word-char reg dictionary cp)))))',
     '(return 0))))', ENGINE),
]
d = sys.argv[1]
only = sys.argv[2:]  # names to rerun; their lines replace the earlier ones
if only:
    MUTANTS = [m for m in MUTANTS if m[0] in only]
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for name, path, old, new, gate in MUTANTS:
        p = repo / path
        orig = p.read_bytes(); text = orig.decode()
        assert text.count(old) == 1, name
        try:
            p.write_text(text.replace(old, new, 1))
            r = subprocess.run(gate, cwd=repo, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            o = r.stdout.decode(errors='replace').splitlines()
            fails = [l.strip() for l in o if 'FAIL' in l or 'want' in l or 'error' in l.lower()][:3]
            red = r.returncode != 0
            results.append(f'{name} ({path}, {gate[2].split("/")[-1]}): {"RED" if red else "SURVIVED"} -- rc={r.returncode}; ' + ' | '.join(fails))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
    subprocess.run(['kin/scripts/emit'], cwd=repo, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
out = repo / f'docs/research/data/{d}'
out.mkdir(parents=True, exist_ok=True)
if only and (out / 'mutations.txt').exists():
    kept = [l for l in (out / 'mutations.txt').read_text().splitlines() if not any(l.startswith(n + ' (') for n in only)]
    results = kept + results
(out / 'mutations.txt').write_text('\n'.join(results) + '\n')
sys.exit(0 if all(': RED ' in r for r in results) else 1)
