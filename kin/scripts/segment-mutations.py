#!/usr/bin/env python3
"""Mutants of B14/B15's Southeast Asian segmentation (`nome.segment`,
`nome.segreg`, the registry's segmentation records, the pack's version 2,
the relaxed rescan and ruby's tailoring order): each must turn the Go laws
(`kin/scripts/unit go`) or the engine's B14 rows red. Writes
docs/research/data/<d>/mutations.txt (argv[1], e.g. d1373). Takes
.mutation-lock; every source is restored by its bytes."""
from pathlib import Path
import subprocess, sys

repo = Path(__file__).resolve().parents[2]
SG, SR, HY, HR, LN, RP, TP = ('kin/segment.kin', 'kin/segreg.kin', 'kin/hyphen.kin', 'kin/hyphenreg.kin',
                              'kin/lines.kin', 'kin/respack.kin', 'kin/textpass.kin')
UNIT = ['kin/scripts/cap', '1800', 'kin/scripts/unit', 'go']
SEA = ['kin/scripts/cap', '1800', 'kin/scripts/engine', 'B14 SEA segmentation']
RUBY = ['kin/scripts/cap', '1800', 'kin/scripts/engine', 'B14 ruby']
MUTANTS = [
    ('a boundary inside a syllable kept', SG, '(if (== (sg-may-end cps at) 1) (cells-push out at))', '(cells-push out at)', UNIT),
    # (MAIYAMOK's own join is equivalent: no boundary may fall before ๆ.)
    ('PAIYANNOI not joined to the word before', SG, '(if (== uc 3631)', '(if (== uc 99999)', UNIT),
    ('a run of four Lao characters not divided', SG, '(if (< (- b a) 4) (return 0))', '(if (<= (- b a) 4) (return 0))', UNIT),
    ('the first registration for a script answers it', SG, '(set found (sg-be reg rec 4))',
     '(if (< found 0) (set found (sg-be reg rec 4)))', UNIT),
    # (Marking again on a third word is equivalent: the candidate is marked already.)
    ('the lookahead goes on past a third word', SG,
     '(do (sg-mark-current slots wf)\n                                          (set inner 0) (set going 0))',
     '(do (sg-mark-current slots wf)\n                                          (set inner 0))', SEA),
    ('a segmentation record found by a hyphenation lookup', HY, '(if (>= (blob-u8 reg (+ rec 13)) 2) (set same 0))',
     '(if (== (blob-u8 reg (+ rec 13)) 2) (set same 0))', UNIT),
    ('a hyphenation registration drops the segmentation one for its tag', HR,
     '(if (or (== (hr-same-tag list at lower) 0) (== (hr-seg-record list at) 1))', '(if (== (hr-same-tag list at lower) 0)', UNIT),
    ('the relaxed rescan asks UAX #14 alone', LN, '(if (== (ln-relaxes (cells-at lx 1) tailor) 1)',
     '(if (== (ln-relaxes (cells-at lx 1) tailor) 9)', UNIT),
    ('a version 1 pack holds a word list', RP, '(if (and (== kind (rp-segmentation)) (== (blob-u8 pack 8) 1))',
     '(if (and (== kind (rp-segmentation)) (== (blob-u8 pack 8) 9))', UNIT),
    ('rank ties broken by the higher code point', SR, '(< (cells-at chars q) (cells-at chars best))',
     '(> (cells-at chars q) (cells-at chars best))', SEA),
    ('the warning ignores registrations', SR, '(if (== (sg-dict reg s2 dd) 0)', '(if (>= (sg-dict reg s2 dd) 0)', SEA),
    ('ruby\'s tailoring before the per-element controls again', TP,
     '            (cb-index-ws cps controls boundaries lx)\n            (if (> rubies 0) (rb-break-tailor boxes cps owner lx controls))\n',
     '            (if (> rubies 0) (rb-break-tailor boxes cps owner lx (new-cells)))\n            (cb-index-ws cps controls boundaries lx)\n', RUBY),
]
d = sys.argv[1]
only = sys.argv[2:]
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
            results.append(f'{name} ({path}, {gate[2].split("/")[-1]} {" ".join(gate[3:])}): {"RED" if red else "SURVIVED"} -- rc={r.returncode}; ' + ' | '.join(fails))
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
