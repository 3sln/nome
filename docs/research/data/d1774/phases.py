import sys, re
# phases.py BASE.err NEW.err: the Rust live-heap phase maxima (D1751's marks) grouped as
# D1759's table: host, prelude, first frame, rest of flow, after the loop, emission parts.
groups = [
    ('the host\'s box tree and facts (before `pj-run`)', ['pj-run']),
    ('the prelude (text passes)', ['p-positioned', 'rounds']),
    ('the flow\'s first frame', ['snap-begin', 'snapped', 'kept-self', 'frame-build', 'frame-lent', 'lent-snap']),
    ('the rest of the flow', ['snap-released', 'flow-end', 'rounds-done']),
    ('after the loop (placements .. margin boxes)', ['p-placements', 'p-windows', 'p-rules', 'p-inline-blocks', 'p-images', 'p-edges', 'pj-run-end']),
    ('emission, `pf-box-rows` and the groups', ['e-paint-boxes', 'e-ranks', 'e-box-rows', 'e-groups-done', 'e-images', 'e-lattices', 'e-ellipsis', 'e-index']),
    ('emission, the table painter', ['e-table-painter', 'e-resolved-edges']),
    ('emission, the pages and the file', ['paint-inputs-built', 'ef-pages', 'ef-file-early', 'exit']),
]


def load(p):
    out = {}
    first_emit = None
    for ln in open(p, errors='replace'):
        m = re.match(r'mark (\S+) phase_peak_before ([\d.]+) live ([\d.]+)', ln)
        if m:
            k = m.group(1)
            out[k] = max(out.get(k, 0.0), float(m.group(2)))
        m2 = re.match(r'peak_heap_mb ([\d.]+)', ln)
        if m2:
            out['_peak'] = float(m2.group(1))
    return out


b, n = load(sys.argv[1]), load(sys.argv[2])
print('| phase | base MB | new MB |')
print('| --- | ---: | ---: |')
for name, ks in groups:
    vb = max([b.get(k, 0) for k in ks])
    vn = max([n.get(k, 0) for k in ks])
    print('| %s | %s | %s |' % (name, '{:,.0f}'.format(vb) if vb else '--', '{:,.0f}'.format(vn) if vn else '--'))
print('| **the run** | %s | %s |' % ('{:,.1f}'.format(b.get('_peak', 0)), '{:,.1f}'.format(n.get('_peak', 0))))
