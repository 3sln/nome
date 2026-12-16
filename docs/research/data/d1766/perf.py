#!/usr/bin/env python3
# perf.py ROUNDS SCRATCH : D1766/D1767's workloads, interleaved base/new: CPU (user+sys of the child,
# whole render) and the harness's project/emit stage CPU and Go allocation. prof-base = main (929840041),
# prof-new = the change, both data/d1748/prof.go.txt built by buildprobe.sh. SCRATCH holds perf/
# (bench/path10x/smalldoc.py seeds 0-39, kin/scripts/benchbook.py 24) and docs/ (mkdocs.py here and
# data/d1748/mkdocs.py).
import subprocess, sys, resource, statistics, glob
S = sys.argv[2]
rounds = int(sys.argv[1])
work = {
 'small40': sorted(glob.glob(S + '/perf/small-*.html')),
 'book24': [S + '/perf/book24.html'],
 'masks800': [S + '/docs/masks-800.html'],
 'filt1-800': [S + '/docs/filt1-800.html'],
 'filt800': [S + '/docs/filt-800.html'],
 'svg800': [S + '/docs/svg-800.html'],
}
def run(arm, files):
    t0 = resource.getrusage(resource.RUSAGE_CHILDREN)
    st = {'project': [0.0, 0.0], 'emit': [0.0, 0.0]}
    for f in files:
        out = subprocess.run([S + '/prof-' + arm, f], capture_output=True, text=True, check=True).stdout
        for line in out.splitlines():
            w = line.split()
            if w and w[0] in st:
                st[w[0]][0] += float(w[2]); st[w[0]][1] += float(w[4])
    t1 = resource.getrusage(resource.RUSAGE_CHILDREN)
    return (t1.ru_utime - t0.ru_utime) + (t1.ru_stime - t0.ru_stime), st
res = {k: {'base': [], 'new': [], 'sbase': [], 'snew': []} for k in work}
for r in range(rounds):
    for k, files in work.items():
        for side in (('base', 'new') if r % 2 == 0 else ('new', 'base')):
            c, st = run(side, files)
            res[k][side].append(c); res[k]['s' + side].append(st)
for k, v in res.items():
    b, n = v['base'], v['new']
    def stage(side, s, i): return min(x[s][i] for x in v['s' + side])
    print(f"{k}: CPU base min {min(b):.3f} med {statistics.median(b):.3f}  new min {min(n):.3f} med {statistics.median(n):.3f}  "
          f"ratio min {min(n)/min(b):.3f} med {statistics.median(n)/statistics.median(b):.3f}  "
          f"project {stage('base','project',0):.3f} -> {stage('new','project',0):.3f} s, "
          f"emit {stage('base','emit',0):.3f} -> {stage('new','emit',0):.3f} s, "
          f"alloc {stage('base','project',1)+stage('base','emit',1):.4g} -> {stage('new','project',1)+stage('new','emit',1):.4g}", flush=True)
