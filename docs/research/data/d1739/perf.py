#!/usr/bin/env python3
# perf.py ARM ROUNDS : interleaved base/new render CPU (user+sys of the child), per workload
import subprocess, sys, os, resource, statistics
S = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1739'
R = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-af9e9f0ec7896b724'
arm, rounds = sys.argv[1], int(sys.argv[2])
W = S + '/perfdocs'
os.makedirs(W, exist_ok=True)
small = []
for i in range(60):
    p = f'{W}/small-{i}.html'
    if not os.path.exists(p):
        open(p, 'w').write(subprocess.run(['python3', R + '/bench/path10x/smalldoc.py', str(i)], capture_output=True, text=True).stdout)
    small.append(p)
book = f'{W}/book24.html'
if not os.path.exists(book):
    open(book, 'w').write(subprocess.run(['python3', R + '/kin/scripts/benchbook.py', '24'], capture_output=True, text=True).stdout)
work = {'small60': small, 'book24': [book],
        'footnote-report': [R + '/test/driver/render/footnote-report.html'],
        'notes200': [S + '/docs/notes-200.html'], 'masks200': [S + '/docs/masks-200.html']}
for extra in sys.argv[3:]:
    work[os.path.basename(extra)] = [extra]
def cpu(d, files):
    t0 = resource.getrusage(resource.RUSAGE_CHILDREN)
    for f in files:
        subprocess.run([d + '/driver-' + arm, '--stage=render', '--base=https://example.org/d/', '--root=' + R, f], stdout=subprocess.DEVNULL, check=True)
    t1 = resource.getrusage(resource.RUSAGE_CHILDREN)
    return (t1.ru_utime - t0.ru_utime) + (t1.ru_stime - t0.ru_stime)
res = {k: {'base': [], 'new': []} for k in work}
for r in range(rounds):
    for k, files in work.items():
        for side, d in (('base', S + '/base/drv'), ('new', S + '/newdrv')) if r % 2 == 0 else (('new', S + '/newdrv'), ('base', S + '/base/drv')):
            res[k][side].append(cpu(d, files))
for k, v in res.items():
    b, n = v['base'], v['new']
    print(f"{k}: base min {min(b):.3f} med {statistics.median(b):.3f}  new min {min(n):.3f} med {statistics.median(n):.3f}  ratio min {min(n)/min(b):.3f} med {statistics.median(n)/statistics.median(b):.3f}")
