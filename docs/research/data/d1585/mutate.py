#!/usr/bin/env python3
"""Bake each mutant into the worktree's kin, push a remote engine snapshot,
restore. usage: mutate.py <repo> <outdir> [names...]"""
import subprocess, sys, os, time, pathlib
repo = pathlib.Path(sys.argv[1]); out = pathlib.Path(sys.argv[2]); out.mkdir(exist_ok=True)
only = set(sys.argv[3:])
M = {
 'm1-ib-line-mode': ('kin/round.kin',
    '(if (>= (bm-ortho-mode model box) 0) (return (bm-ortho-mode model box)))',
    '(if (>= (bm-ortho-mode model box) 9) (return (bm-ortho-mode model box)))'),
 'm2-height-not-turned': ('kin/textpass.kin',
    '          (do (set hgt (+ (+ (fr-at frags f (ff-inline-size)) mt)',
    '          (do (set hgt (+ (+ (fr-at frags f (ff-block-size)) mt)'),
 'm3-advance-own-inline': ('kin/textpass.kin',
    '  (if (> (bx-at boxes b (bf-count)) 0)\n    (return (cells-at owidths b)))',
    '  (if (> (bx-at boxes b (bf-count)) 0)\n    (return (pa-outer-inline model b)))'),
 'm4-written-size-fixed': ('kin/round.kin',
    '(if (or (>= pb (cells-len auto)) (!= (cells-at auto pb) 1))',
    '(if (or (>= pb (cells-len auto)) (!= (cells-at auto pb) 7))'),
 'm5-no-inline-roots': ('kin/layoutfill.kin',
    '(if (or (!= (bx-at boxes b (bf-outer)) (ot-inline))',
    '(if (or (!= (bx-at boxes b (bf-outer)) (ot-block))'),
 'm6-empty-centred': ('kin/textfaces.kin',
    '                                              (< (bm-ortho-mode model b) 0))\n                                          (and (== (ut-writing-mode t rows el) (wm-horizontal-tb))',
    '                                              (< (bm-ortho-mode model b) 9))\n                                          (and (== (ut-writing-mode t rows el) (wm-horizontal-tb))'),
 'm7-empty-not-turned': ('kin/round.kin',
    '(if (or (== (rd-vertical-el boxes wmd box) 1) (>= (bm-ortho-mode model box) 0))',
    '(if (or (== (rd-vertical-el boxes wmd box) 1) (>= (bm-ortho-mode model box) 9))'),
 'm8-flex-not-synthesized': ('kin/textpass.kin',
    '(set base (+ (fr-child-block frags links f 0) (fr-at frags g (ff-block-size))))',
    '(set base base)'),
 'm9-no-bleed': ('kin/emitfile.kin',
    '(if (== bleeds 1) (set b (pcx-page-sheet geo pg 1)))',
    '(if (== bleeds 7) (set b (pcx-page-sheet geo pg 1)))'),
 'm10-row-width-own': ('kin/textpass.kin',
    '          (if (and (>= (bm-ortho-mode model ab) 0) (== (bx-at boxes ab (bf-outer)) (ot-inline)))',
    '          (if (and (>= (bm-ortho-mode model ab) 9) (== (bx-at boxes ab (bf-outer)) (ot-inline)))'),
}
lock = repo / '.mutation-lock'
env = dict(os.environ, GOCACHE=str(repo / '.cache/go-build'))
lock.write_text('d1585\n')
try:
    items = list(M.items())
    if not only or 'm0-main' in only:
        items = [('m0-main', None)] + items
    for name, spec in items:
        if only and name not in only: continue
        if spec is None:
            files = ['kin/round.kin', 'kin/projloop.kin', 'kin/textpass.kin', 'kin/textfaces.kin', 'kin/layoutfill.kin', 'kin/emitfile.kin', 'kin/link.kin']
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
