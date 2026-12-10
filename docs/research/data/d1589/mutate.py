#!/usr/bin/env python3
"""D1589/D1590 mutants: bake one into the worktree's kin, emit, push a remote
engine run (remote-gates engine, backgrounded), wait for its push line, then
restore the kept sources and re-emit. usage: mutate.py NAME"""
import subprocess, sys, os, time, shutil
W = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a511fa04ffaaaf8bb'
S = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1589'
FILES = ['para.kin', 'textpass.kin', 'lines.kin', 'cssbreak.kin']

def sub(f, old, new):
    p = W + '/kin/' + f
    s = open(p).read()
    assert s.count(old) == 1, (f, old)
    open(p, 'w').write(s.replace(old, new))

def main_kin():
    for f in FILES:
        b = subprocess.run(['git', '-C', W, 'show', 'main:kin/' + f], capture_output=True, check=True).stdout
        open(W + '/kin/' + f, 'wb').write(b)

M = {
    'main': main_kin,
    'm1-positive-only': lambda: sub('para.kin', '(if (== (sz-is-auto w) 0)', '(if (> w 0)'),
    'm2-empty-unknown': lambda: sub('textpass.kin', '        (return (sz-auto))\n        (set size 0)))', '        (return (sz-auto))\n        (return (sz-auto))))'),
    'm3-no-margins': lambda: sub('textpass.kin', '(+ (bm-at model b (bm-edges-inline-end)) (+ ms me))', '(+ (bm-at model b (bm-edges-inline-end)) 0)'),
    'm4-no-edge-run': lambda: sub('lines.kin', '  (if (or (== cp 8291) (== cp 8288)) (return 1))', '  (if (== cp -5) (return 1))'),
    'm5-no-after': lambda: sub('lines.kin', '      (if (== hit 0)\n        (if (== (ln-closing-edge right) 0)', '      (if (== hit 7)\n        (if (== (ln-closing-edge right) 0)'),
    'm6-break-before-space': lambda: sub('lines.kin', '        (if (or (== rc (lb-sp)) (or', '        (if (or (== rc -5) (or'),
    'm7-no-break-before-space': lambda: sub('lines.kin', '        (if (or (== rc (lb-bk)) (or (== rc (lb-cr))', '        (if (or (== rc (lb-sp)) (or (== rc (lb-cr))'),
}

def restore():
    for f in FILES:
        shutil.copy(S + '/keep/' + f, W + '/kin/' + f)

def emit():
    env = dict(os.environ, GOCACHE=W + '/.cache/go-build')
    r = subprocess.run([W + '/kin/scripts/emit'], cwd=W, env=env, capture_output=True, text=True)
    if r.returncode != 0:
        print(r.stdout[-2000:], r.stderr[-2000:]); raise SystemExit('emit failed')

name = sys.argv[1]
try:
    M[name]()
    emit()
    log = open(S + '/remote-' + name + '.txt', 'w')
    p = subprocess.Popen([W + '/kin/scripts/remote-gates', 'engine'], cwd=W, stdout=log, stderr=subprocess.STDOUT,
                         env=dict(os.environ, NOME_REQUIRE_TOOLS='1'), start_new_session=True)
    open(S + '/remote-' + name + '.pid', 'w').write(str(p.pid))
    for _ in range(120):
        time.sleep(2)
        if 'pushed ci-tmp' in open(S + '/remote-' + name + '.txt').read():
            break
    print(name, 'pushed, pid', p.pid)
finally:
    restore()
    emit()
