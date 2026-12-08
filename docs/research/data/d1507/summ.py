import re, sys, statistics as st, collections
for f in sys.argv[1:]:
    recs = []; cur = {}
    for l in open(f):
        if l.startswith('round'):
            p = l.split(); d = dict(zip(p[0::2], p[1::2]))
            cur['k'] = int(d['threads']); cur['total'] = float(d['total-wall']); cur['emit'] = float(d['emit-wall']); cur['cpu'] = float(d['total-cpu'])
            recs.append(cur); cur = {}
        else:
            m = re.match(r'\s+(\S+)\s+([\d.]+) s\s+(\d+) calls', l)
            if m: cur[m.group(1)] = float(m.group(2))
    by = collections.defaultdict(list)
    for r in recs: by[r['k']].append(r)
    for k, rs in sorted(by.items()):
        T = st.median(r['total'] for r in rs)
        print(f'\n{f} threads {k} n={len(rs)} total wall median {T:.3f}  (min {min(r["total"] for r in rs):.3f})')
        keys = [x for x in rs[0] if x not in ('k', 'total', 'emit', 'cpu')]
        keys = ['emit'] + keys
        for x in sorted(keys, key=lambda x: -st.median(r.get(x, 0) for r in rs)):
            v = st.median(r.get(x, 0) for r in rs)
            if v > 0.004: print(f'  {x:<28} {v:7.3f} s {100*v/T:5.1f}%')
