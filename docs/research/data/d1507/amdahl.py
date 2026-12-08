import json, sys, collections
S = './'
ORDER = ['mixed', 'invoices', 'chromediff', 'book12', 'book48', 'book192', 'realistic12', 'realistic48']
NDOC = {'mixed': 200, 'invoices': 100, 'chromediff': 73}
CP5 = {  # (cp5 nome cpu s, x Chrome, docs)
 'rust': {'mixed': (1.249, 13.74, 200), 'invoices': (0.825, 11.15, 100), 'chromediff': (1.166, 5.24, 73), 'book12': (0.404, 0.94, 1), 'book48': (1.626, 0.84, 1), 'book192': (6.478, 0.94, 1), 'realistic12': (0.653, 0.49, 1), 'realistic48': (2.995, 0.42, 1)},
 'go': {'mixed': (1.852, 9.27, 200), 'invoices': (1.358, 6.77, 100), 'chromediff': (1.848, 3.31, 73), 'book12': (0.691, 0.55, 1), 'book48': (2.732, 0.50, 1), 'book192': (11.778, 0.52, 1), 'realistic12': (1.148, 0.28, 1), 'realistic48': (4.876, 0.26, 1)},
}
for host in sys.argv[1:]:
    d = json.load(open(S + f'res-{host}.json'))
    rows = collections.defaultdict(list)
    for s in d['samples']:
        if s['rep'] >= 0: rows[(s['workload'], s['tag'])].append(s)
    print(f'\n## {host}: Amdahl fit wall(k) = a + b/k on the min walls; Chrome from cp5 per-doc CPU (not rerun)')
    print('| workload | a serial s | b parallel s | serial share of t1 | cap at infinite threads | Chrome ms/doc | nome t1 CPU ms/doc | x Chrome (t1 CPU) | nome t8 wall ms/doc | Chrome CPU / nome t8 wall |')
    print('|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|')
    for w in ORDER:
        if (w, 't1') not in rows: continue
        ks = [1, 2, 4, 8.]
        y = [min(r['wall'] for r in rows[(w, f't{int(k)}')]) for k in ks]
        x = [1 / k for k in ks]; mx = sum(x) / 4; my = sum(y) / 4
        b = sum((xi - mx) * (yi - my) for xi, yi in zip(x, y)) / sum((xi - mx) ** 2 for xi in x); a = my - b * mx
        cs, ratio, docs = CP5[host][w]
        chrome = cs * ratio / docs * 1000
        n = NDOC.get(w, 1)
        cpu1 = min(r['cpu'] for r in rows[(w, 't1')]) / n * 1000
        w8 = y[3] / n * 1000
        print(f'| {w} | {a:.3f} | {b:.3f} | {a/(a+b)*100:.0f}% | {(a+b)/a:.2f}x | {chrome:.1f} | {cpu1:.1f} | {chrome/cpu1:.2f}x | {w8:.1f} | {chrome/w8:.2f}x |')
