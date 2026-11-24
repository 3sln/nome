#!/usr/bin/env python3
"""Does the balanced column height equal the smallest column-fill:auto height that holds everything?

Random multicol docs under orphans:1/widows:1 (CD48's condition). For each, render balanced
(height from the 'ZZ' marker after the container) and then column-fill:auto at height h for
h ascending; the first h at which every word lies inside the container (y < h, x inside) is the
smallest that fits. Reports docs where balanced > smallest fit.
"""
import random, subprocess, sys, os, re
S = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad'
DRV = os.environ.get('DRV', S + '/b8t/drv/driver-go')
REPRO = S + '/b8t/p'
TMP = REPRO + '/zb8-fuzz.html'
WORD = re.compile(r'<word xMin="([0-9.]+)" yMin="([0-9.]+)" xMax="[0-9.]+" yMax="([0-9.]+)">([^<]*)</word>')

def render(html):
    open(TMP, 'w').write(html)
    out = subprocess.run([DRV, '--stage=render', '--base=https://probe.test/', '--root=' + REPRO, TMP],
                         capture_output=True, text=True).stdout.split()
    pdf = bytes(int(x) for x in out[1:])
    open(S + '/b8t/fz.pdf', 'wb').write(pdf)
    t = subprocess.run(['pdftotext', '-bbox', S + '/b8t/fz.pdf', '-'], capture_output=True, text=True).stdout
    pages = t.split('<page ')[1:]
    return [[(m[3], float(m[0]), float(m[1]), float(m[2])) for m in WORD.findall(p)] for p in pages]

def doc(body, style, ow):
    return ('<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="fonts.css"><style>'
            '@page{size:400px 2000px;margin:0}body{margin:0;font-size:12px;line-height:20px;orphans:%d;widows:%d}p{margin:0}'
            'h2{font-size:12px;margin:10px 0 4px}.cols{column-count:%d;column-gap:20px;width:300px}</style></head><body>'
            '<div class="cols" style="%s">%s</div><p>ZZ</p></body></html>') % (ow[0], ow[1], ow[2], style, body)

def gen(rng):
    parts, n = [], 0
    for i in range(rng.randint(3, 9)):
        k = rng.random()
        if k < 0.25:
            parts.append('<h2>h%d</h2>' % i)
        else:
            lines = rng.randint(1, 5)
            st = []
            if rng.random() < 0.2: st.append('break-inside:avoid')
            if rng.random() < 0.3: st.append('margin-top:%dpx' % rng.choice([5, 10, 20]))
            if rng.random() < 0.15: st.append('break-after:avoid')
            parts.append('<p style="%s">%s</p>' % (';'.join(st), '<br>'.join('w%d_%d' % (i, j) for j in range(lines))))
    return ''.join(parts)

def zz(pages):
    for w in pages[0]:
        if w[0] == 'ZZ':
            return w[2]
    return None

def main():
    seed = int(sys.argv[1]) if len(sys.argv) > 1 else 1
    count = int(sys.argv[2]) if len(sys.argv) > 2 else 50
    ow = (int(os.environ.get('ORPH', '1')), int(os.environ.get('WID', '1')))
    rng = random.Random(seed)
    bad = 0
    for t in range(count):
        body = gen(rng)
        ncol = rng.choice([2, 3])
        opts = (ow[0], ow[1], ncol)
        p = render(doc(body, '', opts))
        top = zz(p)
        if top is None or len(p) != 1:
            continue
        nwords = len(p[0])
        # balanced container height in pt: ZZ yMin less its 2.47pt ascent gap
        hb = round((top - 2.472188) / 0.75)
        best = None
        for h in range(1, hb + 1):
            q = render(doc(body, 'column-fill:auto;height:%dpx' % h, opts))
            if len(q) != 1 or len(q[0]) != nwords:
                continue
            ok = all(w[0] == 'ZZ' or (w[2] - 2.472188 + 15 <= h * 0.75 + 0.01 and w[1] < 225) for w in q[0])
            if ok:
                best = h
                break
        if best is not None and best < hb:
            bad += 1
            print('MISS seed', seed, 'case', t, 'ncol', ncol, 'balanced', hb, 'smallest', best)
            print('   ', body)
    print('done', count, 'misses', bad)

main()
