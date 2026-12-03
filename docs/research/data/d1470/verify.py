#!/usr/bin/env python3
"""D1463 check: render the inventory's inputs with a driver whose mode-3 passes
compare every kept per-box row (and the model) against a fresh one and index
out of range (999999999) on any difference. Usage: verify.py <driver-go> <repo> <work> [jobs]"""
import subprocess, sys, pathlib, concurrent.futures as cf
drv, repo, work = sys.argv[1], pathlib.Path(sys.argv[2]), pathlib.Path(sys.argv[3])
jobs = int(sys.argv[4]) if len(sys.argv) > 4 else 4
work.mkdir(parents=True, exist_ok=True)
cases = []
names = subprocess.run(['git', 'ls-files', 'test'], cwd=repo, capture_output=True, text=True).stdout.split()
for n in names:
    if n.endswith('.html'):
        cases.append((n, repo/n, repo/('test/acceptance' if n.startswith('test/acceptance/') else 'test')))
for i in range(200):
    p = work/f'small-{i}.html'
    if not p.exists(): p.write_bytes(subprocess.check_output(['python3', repo/'bench/path10x/smalldoc.py', str(i)]))
    cases.append((f'small/{i}', p, repo/'test'))
for n in [3, 6, 12, 24, 48, 96, 192]:
    p = work/f'book-{n}.html'
    if not p.exists(): p.write_bytes(subprocess.check_output(['python3', repo/'kin/scripts/benchbook.py', str(n)]))
    cases.append((f'book/{n}', p, repo/'test'))
for n in [12, 48]:
    p = work/f'realistic-{n}.html'
    if not p.exists(): p.write_bytes(subprocess.check_output(['python3', repo/'kin/scripts/benchbook.py', '--realistic', str(n)]))
    cases.append((f'realistic/{n}', p, repo/'test'))
for kind, style in [('col', 'display:flex;flex-direction:column'), ('grid', 'display:grid')]:
    p = work/f'{kind}book-12.html'
    if not p.exists():
        h = subprocess.check_output(['python3', repo/'kin/scripts/benchbook.py', '12'], text=True)
        h = h.replace('<body>', f'<body><div style="{style}">', 1).replace('</body>', '</div></body>', 1)
        p.write_text(h)
    cases.append((f'{kind}book/12', p, repo/'test'))

def one(c):
    name, path, root = c
    try:
        r = subprocess.run([drv, '--stage=render', '--base=https://example.org/d/', '--root='+str(root), str(path)],
                           capture_output=True, timeout=900)
    except subprocess.TimeoutExpired:
        return name, 'timeout'
    err = r.stderr.decode(errors='replace')
    if '999999999' in err: return name, 'MISMATCH'
    if r.returncode != 0: return name, 'rc%d %s' % (r.returncode, err.strip().splitlines()[-1:] if err.strip() else '')
    return name, 'ok'

res = {}
with cf.ThreadPoolExecutor(jobs) as ex:
    for name, st in ex.map(one, cases):
        res[name] = st
        if st != 'ok': print(name, st, flush=True)
bad = [n for n, s in res.items() if s == 'MISMATCH']
print('inputs', len(res), 'mismatch', len(bad), 'other-fail', sum(1 for s in res.values() if s not in ('ok', 'MISMATCH')))
