#!/usr/bin/env python3
"""D1591/D1592: bake each mutant into the worktree's kin, push a remote engine
snapshot, restore. usage: mutate.py <repo> <outdir> [--check] [names...]"""
import subprocess, sys, os, time, pathlib
repo = pathlib.Path(sys.argv[1]); out = pathlib.Path(sys.argv[2]); out.mkdir(exist_ok=True)
check = '--check' in sys.argv
only = set(a for a in sys.argv[3:] if a != '--check')
B = 'kin/blocklayout.kin'
T = 'kin/tablepaint.kin'
R = 'kin/round.kin'
M = {
 'm0-main': ('MAIN', None, None),
 'm1-pushed-trial': (B, '(if (or (>= line 0) (< ty rowroom))', '(if (or (>= line 0) (< ty (+ rowroom 100000000)))'),
 'm2-pushed-window': (B, '(if (and (or (== rcarry 1) (and (== fwants 1) (== finside 0)))',
                      '(if (and (or (== rcarry 2) (and (== fwants 2) (== finside 0)))'),
 'm3-carry-y': (B, '(return (lu-max 0 (- y shift))))', '(return y))'),
 'm4-rcarry-slack-item': (B, '(if (and (or (== fwants 1) (== rcarry 1))', '(if (and (or (== fwants 1) (== rcarry 2))'),
 'm5-rcarry-stretch-cut': (B, '(if (and (== fstopped 1) (or (== fwants 1) (== rcarry 1)))',
                           '(if (and (== fstopped 1) (or (== fwants 1) (== rcarry 2)))'),
 'm6-rcarry-continuation': (B, '(and (or (== finside 0) (== rcarry 1)) (and (== rsplit 0) (== rspent 0))))',
                            '(and (or (== finside 0) (== rcarry 2)) (and (== rsplit 0) (== rspent 0))))'),
 'm7-grid-unfragmented-off': (B, '(if (> (bl-grid-row-reach tokens boxes box ginside gcarry) 0)\n        (set gunfrag',
                              '(if (> (bl-grid-row-reach tokens boxes box ginside gcarry) 100000000)\n        (set gunfrag'),
 'm8-line-slack-stop': (B, '                            (set sstop 1))))))', '                            (set sstop 0))))))'),
 'm9-first-line-trial-slack': (B, 'mframe inner 1 mode dir))', 'mframe inner 0 mode dir))'),
 'm10-later-line-trial-slack': (B, 'pageroom (- room rowroom) inner 1', 'pageroom (- room rowroom) inner 0'),
 'm11-window-not-held': (B, 'wsin 1 mode dir)))', 'wsin 0 mode dir)))'),
 'm12-slice-rest-nought': (B, '(set ssize (lu-max 0 (- (fr-at frags spf (ff-block-size)) syin)))', '(set ssize 0)'),
 'm13-between-off': (B, '(if (and (== bgo 0) (and (== carry 0) (> bneed bmax)))', '(if (and (== bgo 2) (and (== carry 0) (> bneed bmax)))'),
 'm14-unstart-off': (B, '(bl-table-unstart frags model cellboxes cellfrags bbrc)', '(bl-table-unstart frags model cellboxes cellfrags 100000)'),
 'm15-tail-off': (B, '(if (and (> btail 0) (== pcross 1))', '(if (and (> btail 100000000) (== pcross 1))'),
 'm16-later-band-off': (B, '(if (and (== tlate 0) (and (> tbend (+ stop 1))', '(if (and (== tlate 2) (and (> tbend (+ stop 1))'),
 'm17-half-off': (T, '(if (== half 1) (set yend (+ y (bc-half-start width))))', '(if (== half 3) (set yend (+ y (bc-half-start width))))'),
 'm18-whole-off': (T, '(if (>= wat 0)', '(if (>= wat 100000000)'),
 'm19-pushed-lines': (R, '(if (== out (bl-pushed))\n                (set end from))', '(if (== out 12345)\n                (set end from))'),
 'm20-pushed-token': (R, '(if (== stop (bl-pushed))', '(if (== stop 12345)'),
}
for name, (f, old, new) in M.items():
    if f == 'MAIN': continue
    n = (repo / f).read_text().count(old)
    if n != 1: print('BAD', name, n)
if check: sys.exit(0)
lock = repo / '.mutation-lock'
env = dict(os.environ, GOCACHE=str(repo / '.cache/go-build'))
lock.write_text('d1591\n')
try:
    for name, spec in M.items():
        if only and name not in only: continue
        f, old, new = spec
        if f == 'MAIN':
            files = [B, T, R]
            saved_all = {g: (repo / g).read_text() for g in files}
            mains = {g: subprocess.run(['git', 'show', 'main:' + g], cwd=repo, capture_output=True, check=True).stdout.decode() for g in files}
        else:
            saved_all = {f: (repo / f).read_text()}
            assert saved_all[f].count(old) == 1, name
            mains = {f: saved_all[f].replace(old, new)}
        try:
            for g, txt in mains.items(): (repo / g).write_text(txt)
            subprocess.run(['kin/scripts/emit'], cwd=repo, env=env, check=True, capture_output=True)
            log = open(out / (name + '.txt'), 'w')
            proc = subprocess.Popen(['kin/scripts/remote-gates', 'engine'], cwd=repo, env=env, stdout=log, stderr=subprocess.STDOUT)
            print(name, 'pid', proc.pid, flush=True)
            while True:
                time.sleep(3)
                t = (out / (name + '.txt')).read_text()
                if 'pushed ci-tmp' in t or 'FAIL' in t or proc.poll() is not None: break
        finally:
            for g, txt in saved_all.items(): (repo / g).write_text(txt)
    subprocess.run(['kin/scripts/emit'], cwd=repo, env=env, check=True, capture_output=True)
finally:
    lock.unlink()
print('all pushed; restored')
