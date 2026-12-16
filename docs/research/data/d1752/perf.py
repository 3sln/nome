"""Interleaved CPU time, base vs new driver-go: a 24-chapter bench book (min of
5) and 150 small documents (sum per round, min of 3 rounds)."""
import os, subprocess, resource, sys
S = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1752/'
W = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a9cce027a93644cad/'
os.makedirs(S + 'perf', exist_ok=True)
book = S + 'perf/book24.html'
if not os.path.exists(book):
    open(book, 'wb').write(subprocess.run(['python3', W + 'kin/scripts/benchbook.py', '24'], capture_output=True, check=True).stdout)
small = []
for i in range(150):
    p = S + 'perf/s%d.html' % i
    if not os.path.exists(p):
        open(p, 'wb').write(subprocess.run(['python3', W + 'bench/path10x/smalldoc.py', str(i)], capture_output=True, check=True).stdout)
    small.append(p)

def cpu(d, f):
    r0 = resource.getrusage(resource.RUSAGE_CHILDREN)
    subprocess.run([S + d + '/driver-go', '--stage=render', '--base=file://' + W + 'test/', '--root=' + W + 'test', f], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    r1 = resource.getrusage(resource.RUSAGE_CHILDREN)
    return (r1.ru_utime - r0.ru_utime) + (r1.ru_stime - r0.ru_stime)

bk = {'base': [], 'new': []}
for k in range(5):
    for d in ('base', 'new') if k % 2 == 0 else ('new', 'base'):
        bk[d].append(cpu(d, book))
sm = {'base': [], 'new': []}
for k in range(3):
    t = {'base': 0, 'new': 0}
    for f in small:
        for d in ('base', 'new') if k % 2 == 0 else ('new', 'base'):
            t[d] += cpu(d, f)
    for d in t:
        sm[d].append(t[d])
print('book24 min cpu s: base %.2f new %.2f' % (min(bk['base']), min(bk['new'])))
print('150 smalldocs min cpu s: base %.2f new %.2f' % (min(sm['base']), min(sm['new'])))
