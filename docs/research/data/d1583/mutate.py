#!/usr/bin/env python3
"""Bake each mutant into the worktree's kin, push a remote engine snapshot,
restore. usage: mutate.py <repo> <outdir> [names...]"""
import subprocess, sys, os, time, pathlib
repo = pathlib.Path(sys.argv[1]); out = pathlib.Path(sys.argv[2]); out.mkdir(exist_ok=True)
only = set(sys.argv[3:])
M = {
 'm1-horizontal-ch': ('kin/unitfaces.kin',
    '(if (== (uf-upright t rows el) 1)\n    (return (vt-advance b zero)))',
    '(if (== (uf-upright t rows el) 2)\n    (return (vt-advance b zero)))'),
 'm2-orientation-ignored': ('kin/unitfaces.kin',
    '(if (== (ut-text-orientation t rows el) (wm-upright))\n      (return 1))\n    (return 0)))',
    '(return 1)))'),
 'm3-sideways-modes-upright': ('kin/unitfaces.kin',
    '(if (and (!= mode (wm-vertical-rl)) (!= mode (wm-vertical-lr)))\n      (return 0))',
    '(if (== mode 0)\n      (return 0))'),
 'm4-no-hide': ('kin/round.kin',
    '(if (and (== has 1) (== (sz-is-auto (bm-at model b (bm-block-size))) 0))',
    '(if (and (== has 2) (== (sz-is-auto (bm-at model b (bm-block-size))) 0))'),
 'm5-no-remeasure': ('kin/round.kin',
    '          (do (if (< b (cells-len auto)) (cells-set auto b 0))\n              (set got (+ got 1))))',
    '          (do (if (< b (cells-len auto)) (cells-set auto b 0))\n              (set got (+ got 0))))'),
 'm6-flow-root-only': ('kin/round.kin',
    '                        (!= (bx-at boxes b (bf-inner)) (it-flow))))\n            (cells-push out b))',
    '                        (== (bx-at boxes b (bf-inner)) (it-flow-root))))\n            (cells-push out b))'),
 'm7-auto-kept': ('kin/round.kin',
    '          (do (if (< b (cells-len auto)) (cells-set auto b 0))',
    '          (do (if (< b (cells-len auto)) (cells-set auto b 1))'),
}
lock = repo / '.mutation-lock'
env = dict(os.environ, GOCACHE=str(repo / '.cache/go-build'))
lock.write_text('d1583\n')
try:
    items = list(M.items())
    if not only or 'm0-main' in only:
        items = [('m0-main', None)] + items
    for name, spec in items:
        if only and name not in only: continue
        if spec is None:
            files = ['kin/unitfaces.kin', 'kin/round.kin', 'kin/projloop.kin']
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
