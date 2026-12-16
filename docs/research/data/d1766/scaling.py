#!/usr/bin/env python3
# scaling.py SCRATCH : D1766/D1767's documents at n and 8n, main (prof-base) against the change (prof-new),
# data/d1748/prof.go.txt's harness: project and emit stage CPU (min of three, base and new in turn) and
# Go allocation, and the exponent log(ratio)/log(8).
import subprocess, sys, math
S = sys.argv[1]
docs = [('filt', 100, 800), ('svg', 100, 800), ('masks', 100, 800), ('filt1', 100, 800),
        ('masks', 800, 6400), ('filt1', 800, 6400)]
def stage(arm, f):
    best = {}
    for r in range(3):
        out = subprocess.run([S + '/prof-' + arm, f], capture_output=True, text=True, check=True).stdout
        for line in out.splitlines():
            w = line.split()
            if w and w[0] in ('project', 'emit'):
                c, a = float(w[2]), float(w[4])
                p = best.get(w[0], (math.inf, a))
                best[w[0]] = (min(p[0], c), a)
            if w and w[0] == 'pages':
                best['pdf'] = int(w[3])
    return best
for name, a, b in docs:
    res = {}
    for arm in ('base', 'new'):
        res[arm] = (stage(arm, f'{S}/docs/{name}-{a}.html'), stage(arm, f'{S}/docs/{name}-{b}.html'))
    for st in ('project', 'emit'):
        row = []
        for arm in ('base', 'new'):
            s, l = res[arm]
            r = l[st][0] / s[st][0]
            row.append(f"{arm} {s[st][0]:.3f} -> {l[st][0]:.3f} s {r:.2f}x (exp {math.log(r)/math.log(b/a):.2f}), "
                       f"alloc {s[st][1]:.3g} -> {l[st][1]:.3g} {l[st][1]/s[st][1]:.2f}x")
        print(f"{name} {a}->{b} {st}: " + ' | '.join(row), flush=True)
    print(f"{name} {a}->{b} pdf bytes: base {res['base'][1]['pdf']} new {res['new'][1]['pdf']}", flush=True)
