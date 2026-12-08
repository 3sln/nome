import json, os
S = './'
N = {'mixed': 200, 'invoices': 100, 'chromediff': 0, 'book12': 1, 'book48': 1, 'book192': 1, 'realistic12': 1, 'realistic48': 1}
N['chromediff'] = len([f for f in os.listdir(S + 'wl/chromediff') if f.endswith('.html')])
for host in ('rust', 'go'):
    cfg = {}
    for w, n in N.items():
        d = S + 'wl/' + w
        t = {}
        t['d1389'] = dict(command=[S + f'h1/{host}-batch', d, d, str(n)], docs=n)
        t['dec1'] = dict(command=[S + f'h2/{host}-batch', d, d, str(n)], docs=n)
        for k in (1, 2, 4, 8):
            e = {} if k == 1 else {'NOME_THREADS': str(k)}
            t[f't{k}'] = dict(command=[S + f'h3/{host}-multi', d, d, str(n)], docs=n, env=e)
        cfg[w] = t
    json.dump(cfg, open(S + f'cfg-{host}.json', 'w'), indent=1)
