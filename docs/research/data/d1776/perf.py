import sys, subprocess, os, resource, time
# perf.py RUNS doc.html... -- label=driver pairs from env DRVS="main=/x/driver-go new=/y/driver-go"
# interleaved: for each run, for each doc, each driver in turn; child CPU user+sys; min and median.
R = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ab047e3e13c9248a0'
runs = int(sys.argv[1]); docs = sys.argv[2:]
drvs = [x.split('=') for x in os.environ['DRVS'].split()]
res = {}
outs = {}
for r in range(runs):
    for d in docs:
        for lab, drv in (drvs if r % 2 == 0 else drvs[::-1]):
            b = resource.getrusage(resource.RUSAGE_CHILDREN)
            p = subprocess.run([drv, '--base=https://example.org/d/', '--root=' + R + '/test', '--stage=render', d], capture_output=True, env=dict(os.environ, NOME_LIMIT_PAGES='5000', NOME_LIMIT_STAGE_MS='3000000'))
            a = resource.getrusage(resource.RUSAGE_CHILDREN)
            cpu = (a.ru_utime - b.ru_utime) + (a.ru_stime - b.ru_stime)
            res.setdefault((os.path.basename(d), lab), []).append(cpu)
            h = hash(p.stdout)
            outs.setdefault(os.path.basename(d), set()).add(h)
for d in docs:
    n = os.path.basename(d)
    line = '%-14s' % n
    for lab, _ in drvs:
        v = sorted(res[(n, lab)])
        line += '  %s min %.3f med %.3f' % (lab, v[0], v[len(v) // 2])
    m0 = min(res[(n, drvs[0][0])]); m1 = min(res[(n, drvs[1][0])])
    line += '  ratio %.3f  %s' % (m1 / m0, 'identical' if len(outs[n]) == 1 else 'DIFFER')
    print(line, flush=True)
