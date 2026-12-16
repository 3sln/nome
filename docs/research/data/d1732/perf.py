import os, subprocess, sys
S = sys.argv[1]; rounds = int(sys.argv[2])
drivers = {'base': S + '/base/driver-oracle', 'new': S + '/plain/driver-oracle'}
docs = {'flexgrid': [S + '/gen2/fg%d.html' % i for i in (1, 2, 4, 5)], 'book48': S + '/perf/book48.html',
        'smalldocs': [S + '/perf/small-%d.html' % i for i in range(40)]}
def run(drv, f, out):
    with open(out, 'wb') as o:
        p = subprocess.Popen([drv, '--stage=render', f], stdout=o, stderr=subprocess.DEVNULL)
        _, st, ru = os.wait4(p.pid, 0)
    return ru.ru_utime + ru.ru_stime, st
res = {}
for r in range(rounds):
    for name in docs:
        for k in (('base', 'new') if r % 2 == 0 else ('new', 'base')):
            fs = docs[name] if isinstance(docs[name], list) else [docs[name]]
            tot = 0
            for i, f in enumerate(fs):
                c, st = run(drivers[k], f, '%s/perf/%s-%s-%d.pdf' % (S, k, name, i))
                assert st == 0, (k, f)
                tot += c
            res.setdefault((name, k), []).append(tot)
same = 0; diff = 0
for name in docs:
    n = len(docs[name]) if isinstance(docs[name], list) else 1
    for i in range(n):
        a = open('%s/perf/base-%s-%d.pdf' % (S, name, i), 'rb').read()
        b = open('%s/perf/new-%s-%d.pdf' % (S, name, i), 'rb').read()
        if a == b: same += 1
        else: diff += 1; print('DIFF', name, i)
for name in docs:
    b = sorted(res[(name, 'base')]); n = sorted(res[(name, 'new')])
    print('%-10s base min %.2f med %.2f  new min %.2f med %.2f  (%+.1f%% min)' % (
        name, b[0], b[len(b)//2], n[0], n[len(n)//2], 100 * (n[0] - b[0]) / b[0]))
print('pdfs same %d differ %d' % (same, diff))
