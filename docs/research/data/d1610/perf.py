#!/usr/bin/env python3
# perf.py: interleaved CPU (user+sys of children) before vs after, Rust CLI.
# Small docs: 60 smalldoc.py documents, one process each, summed per round.
# Book: benchbook.py 48 chapters. Rounds alternate order; prints min/median.
import os, resource, subprocess, sys, statistics
here = os.path.dirname(os.path.abspath(__file__))
repo = os.environ.get('NOME_REPO', '.')
docs = os.path.join(here, 'small'); os.makedirs(docs, exist_ok=True)
N = 60
for i in range(N):
    p = os.path.join(docs, f'd{i}.html')
    if not os.path.exists(p):
        with open(p, 'w') as f:
            f.write(subprocess.check_output(['python3', f'{repo}/bench/path10x/smalldoc.py', str(i)], text=True))
bins = {'before': os.path.join(here, 'nome-before'), 'after': os.path.join(here, 'nome-after')}
def cpu(cmds):
    r0 = resource.getrusage(resource.RUSAGE_CHILDREN)
    for c in cmds:
        subprocess.run(c, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True)
    r1 = resource.getrusage(resource.RUSAGE_CHILDREN)
    return (r1.ru_utime - r0.ru_utime) + (r1.ru_stime - r0.ru_stime)
out = os.path.join(here, 'perf-out.pdf')
res = {('small', k): [] for k in bins}; res.update({('book', k): [] for k in bins})
rounds = int(sys.argv[1]) if len(sys.argv) > 1 else 5
for rnd in range(rounds):
    order = list(bins) if rnd % 2 == 0 else list(reversed(bins))
    for k in order:
        res[('small', k)].append(cpu([[bins[k], os.path.join(docs, f'd{i}.html'), '-o', out] for i in range(N)]))
        res[('book', k)].append(cpu([[bins[k], os.path.join(here, 'book48.html'), '-o', out]]))
for w in ['small', 'book']:
    for k in bins:
        v = res[(w, k)]
        print(f'{w}\t{k}\tmin {min(v):.3f}\tmedian {statistics.median(v):.3f}\t{" ".join(f"{x:.2f}" for x in v)}')
    print(f'{w}\tafter/before median {statistics.median(res[(w,"after")])/statistics.median(res[(w,"before")]):.3f}')
os.remove(out)
