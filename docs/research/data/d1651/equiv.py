#!/usr/bin/env python3
"""equiv.py BASE_DRIVERS NEW_DRIVERS LIST [--jobs N] [--raster K] -- D1651's
equivalence over every input in LIST (one path a line), Go arm (the remote
inventory shows the four hosts agree on each side): old and new draw the same
objects in the same order (pdfdraws.py, no missing name, no object under two
names), the same page count, `qpdf --check` clean, the same `pdftotext
-layout` page by page; every K-th PDF and every PDF with an image XObject is
also rasterised by pdftoppm (72 dpi, every page) and must give identical
pixels. Prints one line an input that differs and a summary with byte sizes."""
import concurrent.futures as cf, glob, os, subprocess, sys, tempfile
HERE = os.path.dirname(os.path.abspath(__file__))
base, new, lst = sys.argv[1:4]
jobs = int(sys.argv[sys.argv.index('--jobs') + 1]) if '--jobs' in sys.argv else 4
every = int(sys.argv[sys.argv.index('--raster') + 1]) if '--raster' in sys.argv else 20


def render(d, f):
    r = subprocess.run([os.path.join(d, 'driver-go'), '--stage=render', '--base=https://example.org/d/',
                        '--root=' + os.path.dirname(f), f], capture_output=True, text=True)
    if r.returncode:
        return None
    return bytes(map(int, r.stdout.split()[1:]))


def run(args):
    i, f = args
    o, n = render(base, f), render(new, f)
    if o is None or n is None:
        return f, ('REFUSAL-DIFFERS' if (o is None) != (n is None) else 'refused-both'), 0, 0, 0
    if not o.startswith(b'%PDF'):
        return f, ('same-nonpdf' if o == n else 'NONPDF-DIFFERS'), len(o), len(n), 0
    t = tempfile.mkdtemp(prefix='eq-')
    po, pn = os.path.join(t, 'o.pdf'), os.path.join(t, 'n.pdf')
    open(po, 'wb').write(o); open(pn, 'wb').write(n)
    bad = []
    g = subprocess.run([sys.executable, os.path.join(HERE, 'pdfdraws.py'), po, pn], capture_output=True, text=True)
    if g.returncode: bad.append('draws: ' + (g.stdout + g.stderr).strip()[:400])
    pg = [subprocess.run(['qpdf', '--show-npages', p], capture_output=True, text=True).stdout.strip() for p in (po, pn)]
    if pg[0] != pg[1]: bad.append(f'pages {pg}')
    chk = subprocess.run(['qpdf', '--check', pn], capture_output=True, text=True)
    if chk.returncode not in (0, 3) or 'No syntax or stream encoding errors' not in chk.stdout:
        bad.append('qpdf --check: ' + (chk.stdout + chk.stderr)[-200:])
    tx = [subprocess.run(['pdftotext', '-layout', p, '-'], capture_output=True).stdout for p in (po, pn)]
    if tx[0] != tx[1]: bad.append('text differs')
    rast = 0
    if i % every == 0 or b'/Image' in o or b'/XObject' in o:
        pix = []
        for k, p in enumerate((po, pn)):
            subprocess.run(['pdftoppm', '-r', '72', p, os.path.join(t, f'p{k}')], capture_output=True)
            pix.append([open(x, 'rb').read() for x in sorted(glob.glob(os.path.join(t, f'p{k}-*.ppm')))])
        rast = 1
        if pix[0] != pix[1] or not pix[0]: bad.append('RASTER differs')
    subprocess.run(['rm', '-rf', t])
    return f, ('DIFFER ' + ' | '.join(bad)) if bad else 'same', len(o), len(n), rast


files = [l.strip() for l in open(lst) if l.strip()]
counts, ob, nb, rasters = {}, 0, 0, 0
with cf.ThreadPoolExecutor(jobs) as ex:
    for f, verdict, a, b, r in ex.map(run, enumerate(files)):
        key = verdict.split()[0]
        counts[key] = counts.get(key, 0) + 1
        ob += a; nb += b; rasters += r
        if key not in ('same', 'refused-both', 'same-nonpdf'):
            print(verdict, f, flush=True)
        elif a != b:
            print(f'smaller {f} {a} -> {b}', flush=True)
print(f'inputs {len(files)}: {counts}; rasterised {rasters}; bytes {ob} -> {nb}')
sys.exit(1 if any(k not in ('same', 'refused-both', 'same-nonpdf') for k in counts) else 0)
