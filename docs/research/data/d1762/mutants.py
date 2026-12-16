#!/usr/bin/env python3
"""D1762/D1763 mutants of the settled prefix: each applied to kin/deflate.kin,
emitted (stamp deleted, the mutant confirmed in gen/go), `kin/scripts/unit go`
run; RED = the laws fail. gen/ restored with `git checkout -- gen` each time.
Run from the repo root: python3 docs/research/data/d1762/mutants.py"""
import os, subprocess, sys
from pathlib import Path

repo = Path(__file__).resolve().parents[4]
os.chdir(repo)
src = repo / 'kin/deflate.kin'
lock = repo / '.mutation-lock'

M = [
    ('m1 lookahead 260 -> 259', '(return 260))', '(return 259))', 'return 259'),
    ('m2 block counter: every rebuilt position priced on the open block',
     '(set qstop (* (+ (quot q (dz-block)) 1) (dz-block))))',
     '(set qstop stopf))', None),
    ('m3 chain rebuild starts one past the window',
     '^:mut ^I32 q (- cut (dz-window))]', '^:mut ^I32 q (+ (- cut (dz-window)) 1)]', None),
    ('m4 Adler-32 not carried (s1 restarted)',
     '(cells-set res 0 (cells-at held 8))', '(cells-set res 0 1)', None),
    ('m5 open block header BFINAL always 0',
     '          (dz-bits out st last 1)\n          (dz-bits out st 1 2)\n          (while (< i nb)',
     '          (dz-bits out st 0 1)\n          (dz-bits out st 1 2)\n          (while (< i nb)', None),
    # (the first m6, `(<= cost ...)`, left `rmax` unused: a Go compile
    # error, which does not count; this one keeps it read)
    ('m6 fixed-sure credits the rest of the block instead of charging it',
     '(if (<= (+ cost rmax) (+ (* (- cut from) 8) 47))',
     '(if (<= (- cost rmax) (+ (* (- cut from) 8) 47))', None),
    ('m7 hold finishes a block ending at the body end',
     '(while (< (+ from (dz-block)) n)', '(while (<= (+ from (dz-block)) n)', None),
    ('m8 unwind: distance extra bits not consumed',
     '(set acc (quot acc (dz-pow2 (+ 5 de))))', '(set acc (quot acc (dz-pow2 5)))', None),
    # (the first m9, a step of one, left `step` unused: a compile error)
    ('m9 unwind: every other completion of a short code left out',
     '(set e (+ e step))))', '(set e (+ e (* step 2)))))', None),
    ('m10 rebuild inserts in the wrong block test (q + 1)',
     '        (if (< (+ q 2) qstop)', '        (if (< (+ q 1) qstop)', None),
]

def run(cmd):
    return subprocess.run(cmd, shell=True, capture_output=True, text=True)

only = sys.argv[1:] or None
lock.mkdir()
orig = src.read_text()
try:
    for name, a, b, probe in M:
        if only and name.split()[0] not in only:
            continue
        assert orig.count(a) == 1, name
        src.write_text(orig.replace(a, b))
        stamp = repo / '.emit-stamp'
        if stamp.exists():
            stamp.unlink()
        run('kin/scripts/emit')
        gen = (repo / 'gen/go/deflate/deflate.go').read_text()
        reached = run('git diff --quiet -- gen/go/deflate/deflate.go').returncode != 0
        r = run('kin/scripts/cap 900 kin/scripts/unit go')
        red = r.returncode != 0 or 'FAIL' in r.stdout
        fails = [l.strip() for l in r.stdout.splitlines() if l.strip().startswith('--- FAIL')]
        verdict = 'RED' if red else 'SURVIVED'
        if 'build failed' in r.stdout or 'declared and not used' in r.stdout:
            verdict = 'COMPILE-ONLY (does not count)'
        print(f"{name}: {verdict} (reached gen: {reached}) {fails[:4]}", flush=True)
        src.write_text(orig)
        run('git checkout -- gen')
finally:
    src.write_text(orig)
    run('git checkout -- gen')
    lock.rmdir()
