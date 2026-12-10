#!/usr/bin/env python3
"""Interleaved child-CPU timing of driver-go --stage=render, base vs cur:
60 small documents (smalldoc.py seeds 0-59) per round, and book 24 (benchbook.py)."""
import subprocess, resource, os, sys, statistics
W = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a75324c31a809190b'
S = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1603'
D = S + '/perf'; os.makedirs(D, exist_ok=True)
small = []
for i in range(60):
    p = f'{D}/s{i}.html'
    if not os.path.exists(p):
        open(p, 'wb').write(subprocess.run(['python3', W + '/bench/path10x/smalldoc.py', str(i)], capture_output=True, check=True).stdout)
    small.append(p)
book = D + '/book-24.html'
if not os.path.exists(book):
    open(book, 'wb').write(subprocess.run(['python3', W + '/kin/scripts/benchbook.py', '24'], capture_output=True, check=True).stdout)

def cpu(drv, files):
    before = resource.getrusage(resource.RUSAGE_CHILDREN)
    for f in files:
        subprocess.run([drv, '--stage=render', '--base=file://' + W + '/test/', '--root=' + W + '/test', f], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    after = resource.getrusage(resource.RUSAGE_CHILDREN)
    return (after.ru_utime - before.ru_utime) + (after.ru_stime - before.ru_stime)

arms = {'base': S + '/pbase/driver-go', 'cur': S + '/pcur/driver-go'}
res = {}
for r in range(int(sys.argv[1]) if len(sys.argv) > 1 else 3):
    for a in (['base', 'cur'] if r % 2 == 0 else ['cur', 'base']):
        res.setdefault((a, 'small'), []).append(cpu(arms[a], small))
        res.setdefault((a, 'book'), []).append(cpu(arms[a], [book]))
        res[(a, 'book')].append(cpu(arms[a], [book]))
for k, v in sorted(res.items(), key=lambda kv: (kv[0][1], kv[0][0])):
    print(k, 'min %.3f median %.3f' % (min(v), statistics.median(v)), ['%.3f' % x for x in sorted(v)])
