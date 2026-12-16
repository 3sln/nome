import re, sys
# qtable.py Q-ALL.TXT: the D1775 table from mem2 lines (Rust: live, footprint, CPU, instructions).
rows = {}
order = []
for ln in open(sys.argv[1]):
    f = ln.rstrip('\n').split('\t')
    if len(f) < 10 or ' ' not in f[0]:
        continue
    name, host, arm = f[0].split()
    kv = dict(x.split('=', 1) for x in f[1:] if '=' in x)
    key = (name, host)
    if key not in rows:
        rows[key] = {}
        order.append(key)
    rows[key][arm] = kv
label = {'single2000': 'single table', 'dsd2000': 'DSD ledger (lazy)', 'split2000': 'split report',
         'single5000': 'single table', 'dsd5000': 'DSD ledger (lazy)', 'split5000': 'split report',
         'single10000': 'single table', 'dsd10000': 'DSD ledger (lazy)', 'split10000': 'split report (`--pages 10000`)',
         'single20000': 'single table (`--pages 20000`)', 'book24': 'book 24', 'book96': 'book 96'}


def g(kv, k, strip):
    if not kv:
        return '--'
    return kv.get(k, '--').replace(strip, '')


def pct(a, b):
    try:
        a, b = float(a), float(b)
        return ' (%+.1f%%)' % (100 * (b - a) / a)
    except Exception:
        return ''


print('| input | host | pages | live peak MB base -> new | footprint MB | CPU s | instructions |')
print('| --- | --- | ---: | --- | --- | --- | --- |')
for key in order:
    r = rows[key]
    b, n = r.get('base'), r.get('new')
    pages = (n or b).get('pages', '')
    hb, hn = g(b, 'heap', 'MB'), g(n, 'heap', 'MB')
    live = '%s -> %s%s' % (hb, hn, pct(hb, hn)) if key[1] == 'rust' else '--'
    print('| %s | %s | %s | %s | %s -> %s | %s -> %s | %s -> %s G%s |' % (
        label.get(key[0], key[0]), key[1], pages, live,
        g(b, 'fp', 'MB'), g(n, 'fp', 'MB'), g(b, 'cpu', ''), g(n, 'cpu', ''),
        g(b, 'ins', 'G'), g(n, 'ins', 'G'), pct(g(b, 'ins', 'G'), g(n, 'ins', 'G'))))
