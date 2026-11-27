#!/usr/bin/env python3
"""Mutants of B15's resource packs and bundled dictionaries (`nome.respack`,
`nome.hyphenreg`'s merge, `nome.usedtext`, the Go host's bundled hook): each
must turn the Go laws (`kin/scripts/unit go`) or the engine's resource-pack
rows red. Writes docs/research/data/<d>/mutations.txt (argv[1], e.g.
d1370). Takes .mutation-lock; every source is restored by its bytes."""
from pathlib import Path
import subprocess, sys

repo = Path(__file__).resolve().parents[2]
RP, REG, UT, GO = 'kin/respack.kin', 'kin/hyphenreg.kin', 'kin/usedtext.kin', 'host/go/nome/bundled.go'
UNIT = ['kin/scripts/cap', '1800', 'kin/scripts/unit', 'go']
ENGINE = ['kin/scripts/cap', '1800', 'kin/scripts/engine', 'resource packs']
MUTANTS = [
    ('bytes after the last entry allowed', RP, '(if (!= at n) (return (rp-fail msg (rp-p-trailing))))', '', UNIT),
    ('a pack registered into the config entry by entry', RP,
     '(if (== (hr-register work tag format source why) 0)', '(if (== (hr-register list tag format source why) 0)', UNIT),
    ('a pack face not checked against its pin', RP,
     '(if (== (bf-check id face) 0) (return (rp-fail-entry msg k (rp-p-pin))))',
     '(if (== (bf-check id face) 9) (return (rp-fail-entry msg k (rp-p-pin))))', UNIT),
    ('a 2 GiB length read as a length', RP, '(if (>= b0 128) (return (rp-fail-entry msg k (rp-p-short))))', '', UNIT),
    ('the version not read', RP, '(if (!= (blob-u8 pack 8) 1)', '(if (== (blob-u8 pack 8) 99)', UNIT),
    ('a notice allowed a format', RP, '(if (and (!= kind (rp-hyphenation)) (> flen 0))', '(if (and (== kind 9) (> flen 0))', UNIT),
    ('the merge puts the later registry first', REG,
     '      (hr-copy-records earlier (* 16 tnum) out)\n      (hr-copy-records later (- fl 4) out)',
     '      (hr-copy-records later (- fl 4) out)\n      (hr-copy-records earlier (* 16 tnum) out)', UNIT),
    ('the merge shifts the later registry one byte short', REG,
     '(hr-copy-records later (- fl 4) out)', '(hr-copy-records later (- fl 5) out)', UNIT),
    ('every primary subtag a built-in dictionary again', UT,
     '  (if (== (ut-primary-lang nodes attrs text el (kwt-hyphen-language)) 0)\n    (return 0))\n  (return -1))',
     '  (return (ut-primary-lang nodes attrs text el (kwt-hyphen-language))))', UNIT),
    ('a default Go build without its bundled dictionaries', GO,
     '	port.HyphenationBundled = func() []byte {', '	_ = func() []byte {', ENGINE),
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
