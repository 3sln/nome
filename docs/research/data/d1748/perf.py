#!/usr/bin/env python3
# perf.py ROUNDS : interleaved base/new CPU (user+sys of the child, whole render) and Go allocation
# (project+emit, from the harness), per workload, Go harness (prof-base = main, prof-new = the change).
import subprocess, sys, os, resource, statistics, glob
S = os.path.dirname(os.path.abspath(__file__))
rounds = int(sys.argv[1])
work = {
 'small40': sorted(glob.glob(S + '/perf/small-*.html')),
 'book24': [S + '/perf/book24.html'],
 'footnote-report': ['/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a82bfe97a1ec50558/test/driver/render/footnote-report.html'],
 'notes200': [S + '/docs/notes-200.html'],
 'masks200': [S + '/docs/masks-200.html'],
 'opac200': [S + '/docs/opac-200.html'],
 'late200': [S + '/docs/late-200.html'],
}
def run(arm, files):
    t0 = resource.getrusage(resource.RUSAGE_CHILDREN)
    alloc = 0.0
    for f in files:
        out = subprocess.run([S + '/prof-' + arm, f], capture_output=True, text=True, check=True).stdout
        for line in out.splitlines():
            w = line.split()
            if w and w[0] in ('project', 'emit'):
                alloc += float(w[4])
    t1 = resource.getrusage(resource.RUSAGE_CHILDREN)
    return (t1.ru_utime - t0.ru_utime) + (t1.ru_stime - t0.ru_stime), alloc
res = {k: {'base': [], 'new': [], 'abase': 0, 'anew': 0} for k in work}
for r in range(rounds):
    for k, files in work.items():
        for side in (('base', 'new') if r % 2 == 0 else ('new', 'base')):
            c, a = run(side, files)
            res[k][side].append(c); res[k]['a' + side] = a
for k, v in res.items():
    b, n = v['base'], v['new']
    print(f"{k}: CPU base min {min(b):.3f} med {statistics.median(b):.3f}  new min {min(n):.3f} med {statistics.median(n):.3f}  "
          f"ratio min {min(n)/min(b):.3f} med {statistics.median(n)/statistics.median(b):.3f}  alloc {v['abase']:.3g} -> {v['anew']:.3g} ({v['anew']/v['abase']:.3f}x)", flush=True)
