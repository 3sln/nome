import json, sys
# mkcfg.py <scratch> <build,build,...> <out.json> [workload,...]
S = sys.argv[1]; builds = sys.argv[2].split(','); out = sys.argv[3]
wls = sys.argv[4].split(',') if len(sys.argv) > 4 else [
    'book12', 'book48', 'book192', 'realistic12', 'realistic48', 'mixed', 'invoices']
n = {'mixed': 200, 'invoices': 100}
cfg = {}
for host in ['rust', 'go']:
    for w in wls:
        key = f'{host}-{w}'
        cfg[key] = {}
        for b in builds:
            t = {'command': [f'{S}/h-{b}/{host}-batch', f'{S}/wl/{w}', f'{S}/wl/{w}', str(n.get(w, 1))],
                 'docs': n.get(w, 1), 'timeout': 1800}
            if host == 'go':
                t['env'] = {'GOGC': 'off'}
            cfg[key][b] = t
json.dump(cfg, open(out, 'w'), indent=1)
