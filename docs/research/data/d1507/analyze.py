import json, sys, statistics as st, collections
S = './'
ORDER = ['mixed', 'invoices', 'chromediff', 'book12', 'book48', 'book192', 'realistic12', 'realistic48']
for host in sys.argv[1:]:
    d = json.load(open(S + f'res-{host}.json'))
    rows = collections.defaultdict(list)
    for s in d['samples']:
        if s['rep'] >= 0:
            rows[(s['workload'], s['tag'])].append(s)
    def med(w, t, k): return st.median(r[k] for r in rows[(w, t)])
    def mn(w, t, k): return min(r[k] for r in rows[(w, t)])
    def spread(w, t, k):
        v = [r[k] for r in rows[(w, t)]]
        return (max(v) - min(v)) / st.median(v) * 100
    print(f'\n## {host}: instructions (G, median) and page counts')
    print('| workload | pages | d1389 | dec1 (D1425) | HEAD t1 | HEAD vs d1389 | HEAD vs dec1 | instr spread t1 | t8 instr vs t1 |')
    print('|---|--:|--:|--:|--:|--:|--:|--:|--:|')
    for w in ORDER:
        if (w, 't1') not in rows: continue
        a, b, c = [med(w, t, 'instructions') / 1e9 for t in ('d1389', 'dec1', 't1')]
        t8 = med(w, 't8', 'instructions') / 1e9
        print(f'| {w} | {rows[(w,"t1")][0]["pages"]} | {a:.3f} | {b:.3f} | {c:.3f} | {100*(c/a-1):+.1f}% | {100*(c/b-1):+.1f}% | {spread(w,"t1","instructions"):.1f}% | {100*(t8/c-1):+.1f}% |')
    print(f'\n## {host}: serial CPU pages/s (min CPU of 5) at d1389, dec1, HEAD')
    print('| workload | d1389 | dec1 | HEAD | HEAD vs d1389 |')
    print('|---|--:|--:|--:|--:|')
    for w in ORDER:
        if (w, 't1') not in rows: continue
        p = rows[(w, 't1')][0]['pages']
        v = [p / mn(w, t, 'cpu') for t in ('d1389', 'dec1', 't1')]
        print(f'| {w} | {v[0]:.0f} | {v[1]:.0f} | {v[2]:.0f} | {100*(v[2]/v[0]-1):+.0f}% |')
    print(f'\n## {host}: wall seconds (min [median]) and pages/s by thread count; speedup = t1 wall / tk wall (median), median-based in parens; cpu = CPU-s median')
    print('| workload | t1 wall | t2 wall | t4 wall | t8 wall | t1 pg/s | t2 | t4 | t8 | speedup 2/4/8 | cpu t1/t8 | t8 median/min |')
    print('|---|--:|--:|--:|--:|--:|--:|--:|--:|--|--:|--:|')
    for w in ORDER:
        if (w, 't1') not in rows: continue
        p = rows[(w, 't1')][0]['pages']
        wm = {k: med(w, f't{k}', 'wall') for k in (1, 2, 4, 8)}
        ws = {k: mn(w, f't{k}', 'wall') for k in (1, 2, 4, 8)}
        sp = ' / '.join(f'{ws[1]/ws[k]:.2f} ({wm[1]/wm[k]:.2f})' for k in (2, 4, 8))
        print(f'| {w} | ' + ' | '.join(f'{ws[k]:.3f} [{wm[k]:.3f}]' for k in (1, 2, 4, 8)) + ' | ' +
              ' | '.join(f'{p/ws[k]:.0f}' for k in (1, 2, 4, 8)) + f' | {sp} | {med(w,"t1","cpu"):.2f}/{med(w,"t8","cpu"):.2f} | {(med(w,"t8","wall")/mn(w,"t8","wall")-1)*100:.0f}% |')
