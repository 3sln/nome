#!/usr/bin/env python3
"""Bake each mutant into the worktree's kin, push a remote engine snapshot,
restore. usage: mutate.py <repo> <outdir> [names...]"""
import subprocess, sys, os, time, pathlib
repo = pathlib.Path(sys.argv[1]); out = pathlib.Path(sys.argv[2]); out.mkdir(exist_ok=True)
only = set(sys.argv[3:])
B = 'kin/blocklayout.kin'
M = {
 'm1-flex-first-not-carried': (B, '(do (set rcarry 1)\n                            (set rleft own))',
                               '(do (set rcarry 0)\n                            (set rleft own))'),
 'm2-flex-continuation-spent': (B, '(do (set rcarry 1)\n                      (set rspent 0)',
                                '(do (set rcarry 0)\n                      (set rspent rspent)'),
 'm3-grid-no-own-slack': (B, '(if (and (!= room (lu-none)) (and (> rowsize room) (> rowsize gtall)))',
                          '(if (and (!= room (lu-none)) (and (> rowsize room) (> rowsize (+ gtall 100000000))))'),
 'm4-grid-reach-not-recorded': (B, '(set gbandx (+ growroom greach0))', '(set gbandx gbandx)'),
 'm5-grid-continuation-own-again': (B, '(if (and (== r0 0) (== ginside 0))\n        (if (== out (fr-complete))\n          (if (== (af-at facts box (af-height-auto)) 0)',
                                    '(if (== r0 0)\n        (if (== out (fr-complete))\n          (if (== (af-at facts box (af-height-auto)) 0)'),
 'm6-anonymous-not-skipped': (B, '    (if (== (bx-at boxes box (bf-el)) -1)', '    (if (== (bx-at boxes box (bf-el)) -2)'),
 'm7-no-row-after-continued': (B, '(if (or (< gsplit 0) (and (== gsplit r0) (and (== ginside 1) (== gstopped 0))))',
                               '(if (< gsplit 0)'),
 'm8-band-needs-a-break': (B, '    (return tok)))', '    (return 0)))'),
 'm9-own-rest-unguarded': (B, '(if (and (== inside 1) (<= reach 0)) (return 0))', '(if (and (== inside 2) (<= reach 0)) (return 0))'),
 'm10-reach-not-subtracted': (B, '(if (> greach0 0)\n            (cells-set cands r0', '(if (> greach0 100000000)\n            (cells-set cands r0'),
 'm11-continued-row-not-resumed': (B, '            (if (== ginside 1)\n                              (if (== wrow r0)\n                                (set wsplit 1)))',
                                   '            (if (== ginside 2)\n                              (if (== wrow r0)\n                                (set wsplit 1)))'),
}
lock = repo / '.mutation-lock'
env = dict(os.environ, GOCACHE=str(repo / '.cache/go-build'))
lock.write_text('d1587\n')
try:
    items = list(M.items())
    if not only or 'm0-main' in only:
        items = [('m0-main', None)] + items
    for name, spec in items:
        if only and name not in only: continue
        if spec is None:
            files = [B]
            saved = {f: (repo / f).read_text() for f in files}
            mains = {f: subprocess.run(['git', 'show', 'main:' + f], cwd=repo, capture_output=True, check=True).stdout.decode() for f in files}
        else:
            f, old, new = spec
            saved = {f: (repo / f).read_text()}
            assert saved[f].count(old) == 1, (name, saved[f].count(old))
            mains = {f: saved[f].replace(old, new)}
        try:
            for f2, txt in mains.items(): (repo / f2).write_text(txt)
            subprocess.run(['kin/scripts/emit'], cwd=repo, env=env, check=True, capture_output=True)
            log = open(out / (name + '.txt'), 'w')
            proc = subprocess.Popen(['kin/scripts/remote-gates', 'engine'], cwd=repo, env=env, stdout=log, stderr=subprocess.STDOUT)
            print(name, 'pid', proc.pid, flush=True)
            while True:
                time.sleep(3)
                t = (out / (name + '.txt')).read_text()
                if 'pushed ci-tmp' in t or 'FAIL' in t or proc.poll() is not None: break
        finally:
            for f2, txt in saved.items(): (repo / f2).write_text(txt)
    subprocess.run(['kin/scripts/emit'], cwd=repo, env=env, check=True, capture_output=True)
finally:
    lock.unlink()
print('all pushed; restored')
