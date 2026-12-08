import sys, statistics, collections
rows = collections.defaultdict(list); hashes = collections.defaultdict(set); serial = collections.defaultdict(list)
for line in open(sys.argv[1]):
    f = line.split()
    if not f or f[0] != 'variant': continue
    v = f[1]
    if f[2] == 'serial':
        # variant v serial rep 0 pages .. | engine .. total X cpu-s
        d = f[3:]
        total = float(d[d.index('total') + 1])
        serial[v].append(total)
        continue
    d = dict(zip(f[2::2], f[3::2]))
    k = int(d['threads'])
    hashes[k].add(d['hash'])
    rows[(v, k)].append({m: float(d[m]) for m in ('emit-wall', 'emit-cpu', 'total-wall', 'total-cpu')})
allh = set().union(*hashes.values()) if hashes else set()
print('hashes:', 'all agree' if len(allh) == 1 else 'DIFFER %s' % sorted(allh))
n = min(len(x) for x in rows.values()) if rows else 0
print('rounds', n)
def med(v, k, m): return statistics.median(x[m] for x in rows[(v, k)])
def mn(v, k, m): return min(x[m] for x in rows[(v, k)])
print('%-8s %3s %16s %16s %16s %8s %8s %8s %8s' % ('', 'thr', 'base wall', 'mid wall', 'after wall', 'mid%', 'after%', 'cpu mid%', 'cpu aft%'))
for k in sorted({k for (_, k) in rows}):
    bw, mw, aw = med('base', k, 'total-wall'), med('mid', k, 'total-wall'), med('after', k, 'total-wall')
    bc, mc, ac = med('base', k, 'total-cpu'), med('mid', k, 'total-cpu'), med('after', k, 'total-cpu')
    print('%-8s %3d %7.3f [%5.3f] %7.3f [%5.3f] %7.3f [%5.3f] %+7.1f%% %+7.1f%% %+7.1f%% %+7.1f%%' % (
        sys.argv[2] if len(sys.argv) > 2 else '', k, bw, mn('base', k, 'total-wall'), mw, mn('mid', k, 'total-wall'),
        aw, mn('after', k, 'total-wall'), 100 * (mw / bw - 1), 100 * (aw / bw - 1), 100 * (mc / bc - 1), 100 * (ac / bc - 1)))
for v in ('base', 'mid', 'after'):
    if serial[v]:
        print('serial (no executor) %-5s cpu median %.3f min %.3f (n=%d)' % (v, statistics.median(serial[v]), min(serial[v]), len(serial[v])))
if serial['base'] and serial['after']:
    print('serial after vs base: %+.1f%% (median), %+.1f%% (min)' % (100 * (statistics.median(serial['after']) / statistics.median(serial['base']) - 1),
                                                          100 * (min(serial['after']) / min(serial['base']) - 1)))
