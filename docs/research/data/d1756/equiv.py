#!/usr/bin/env python3
"""equiv.py BASE_DRIVERS NEW_DRIVERS LIST [--jobs N] [--arm go|rust] -- D1756's
equivalence over every input in LIST (one path a line; D1651's equiv.py with
pdfres.py): old and new use the same objects and states in the same order
whatever their resource dictionaries hold (pdfres.py: no missing name, and
NEW's dictionaries hold no entry their stream does not use), the same page
count, `qpdf --check` clean, the same `pdftotext -layout`, and EVERY PDF
rasterised by pdftoppm (72 dpi, every page) to identical pixels. With
`--vera FLAVOUR` each PDF that claims PDF/A or PDF/UA is also validated by
veraPDF before and after and must give the same verdict. Prints a line an
input that differs and a summary with byte sizes."""
import concurrent.futures as cf, glob, os, re, subprocess, sys, tempfile
HERE = os.path.dirname(os.path.abspath(__file__))
base, new, lst = sys.argv[1:4]
jobs = int(sys.argv[sys.argv.index('--jobs') + 1]) if '--jobs' in sys.argv else 4
arm = sys.argv[sys.argv.index('--arm') + 1] if '--arm' in sys.argv else 'go'
vera = '--vera' in sys.argv


def render(d, f):
    r = subprocess.run([os.path.join(d, 'driver-' + arm), '--stage=render', '--base=https://example.org/d/',
                        '--root=' + os.path.dirname(f), f], capture_output=True, text=True)
    if r.returncode:
        return None
    return bytes(map(int, r.stdout.split()[1:]))


def verapdf(p):
    r = subprocess.run(['verapdf', '--format', 'text', p], capture_output=True, text=True)
    return ' '.join(l.split()[0] for l in r.stdout.splitlines() if l.strip())[:80]


def run(f):
    o, n = render(base, f), render(new, f)
    if o is None or n is None:
        return f, ('REFUSAL-DIFFERS' if (o is None) != (n is None) else 'refused-both'), 0, 0
    if not o.startswith(b'%PDF'):
        return f, ('same-nonpdf' if o == n else 'NONPDF-DIFFERS'), len(o), len(n)
    if o == n:
        return f, 'identical', len(o), len(n)
    t = tempfile.mkdtemp(prefix='eq-')
    po, pn = os.path.join(t, 'o.pdf'), os.path.join(t, 'n.pdf')
    open(po, 'wb').write(o); open(pn, 'wb').write(n)
    bad = []
    g = subprocess.run([sys.executable, '-I', os.path.join(HERE, 'pdfres.py'), po, pn], capture_output=True, text=True)
    if g.returncode: bad.append('res: ' + (g.stdout + g.stderr).strip()[:400])
    pg = [subprocess.run(['qpdf', '--show-npages', p], capture_output=True, text=True).stdout.strip() for p in (po, pn)]
    if pg[0] != pg[1]: bad.append(f'pages {pg}')
    chk = subprocess.run(['qpdf', '--check', pn], capture_output=True, text=True)
    if chk.returncode not in (0, 3) or 'No syntax or stream encoding errors' not in chk.stdout:
        bad.append('qpdf --check: ' + (chk.stdout + chk.stderr)[-200:])
    tx = [subprocess.run(['pdftotext', '-layout', p, '-'], capture_output=True).stdout for p in (po, pn)]
    if tx[0] != tx[1]: bad.append('text differs')
    pix = []
    for k, p in enumerate((po, pn)):
        subprocess.run(['pdftoppm', '-r', '72', p, os.path.join(t, f'p{k}')], capture_output=True)
        pix.append([open(x, 'rb').read() for x in sorted(glob.glob(os.path.join(t, f'p{k}-*.ppm')))])
    if pix[0] != pix[1] or not pix[0]: bad.append('RASTER differs')
    if vera and (b'pdfaid' in o or b'pdfuaid' in o):
        v = [verapdf(p) for p in (po, pn)]
        if v[0] != v[1]: bad.append(f'veraPDF {v}')
    subprocess.run(['rm', '-rf', t])
    return f, ('DIFFER ' + ' | '.join(bad)) if bad else 'equivalent', len(o), len(n)


files = [l.strip() for l in open(lst) if l.strip()]
counts, ob, nb = {}, 0, 0
with cf.ThreadPoolExecutor(jobs) as ex:
    for f, verdict, a, b in ex.map(run, files):
        key = verdict.split()[0]
        counts[key] = counts.get(key, 0) + 1
        ob += a; nb += b
        if key not in ('identical', 'equivalent', 'refused-both', 'same-nonpdf'):
            print(verdict, f, flush=True)
        elif key == 'equivalent':
            print(f'equivalent {f} {a} -> {b}', flush=True)
print(f'inputs {len(files)}: {counts}; bytes {ob} -> {nb}')
sys.exit(1 if any(k not in ('identical', 'equivalent', 'refused-both', 'same-nonpdf') for k in counts) else 0)
