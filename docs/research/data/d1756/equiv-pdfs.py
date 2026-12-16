#!/usr/bin/env python3
"""equiv-pdfs.py BEFORE_DIR AFTER_DIR [--jobs N] -- equiv.py's checks over the
remote inventory's downloaded changed PDFs (`remote-gates --pdfs`: the same
relative path under before/ and after/): pdfres.py (no missing name, no
unused entry), page count, `qpdf --check`, `pdftotext -layout`, and pdftoppm
rasters at 72 dpi of every page. One line an input that differs; a summary."""
import concurrent.futures as cf, glob, os, subprocess, sys, tempfile
HERE = os.path.dirname(os.path.abspath(__file__))
bdir, adir = sys.argv[1:3]
jobs = int(sys.argv[sys.argv.index('--jobs') + 1]) if '--jobs' in sys.argv else 4


def run(rel):
    po, pn = os.path.join(bdir, rel), os.path.join(adir, rel)
    o, n = open(po, 'rb').read(), open(pn, 'rb').read()
    if o == n:
        return rel, 'identical', len(o), len(n)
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
    t = tempfile.mkdtemp(prefix='eqp-')
    same = True
    for k in range(1, int(pg[0] or 0) + 1):
        pix = []
        for j, p in enumerate((po, pn)):
            out = os.path.join(t, f'p{j}')
            subprocess.run(['pdftoppm', '-r', '72', '-f', str(k), '-l', str(k), p, out], capture_output=True)
            files = sorted(glob.glob(out + '*.ppm'))
            pix.append(open(files[0], 'rb').read() if files else None)
            for x in files: os.remove(x)
        if pix[0] != pix[1] or pix[0] is None:
            same = False
            break
    subprocess.run(['rm', '-rf', t])
    if not same: bad.append('RASTER differs')
    return rel, ('DIFFER ' + ' | '.join(bad)) if bad else 'equivalent', len(o), len(n)


rels = sorted(os.path.relpath(p, bdir) for p in glob.glob(os.path.join(bdir, '**', '*.pdf'), recursive=True))
counts, ob, nb = {}, 0, 0
with cf.ThreadPoolExecutor(jobs) as ex:
    for rel, verdict, a, b in ex.map(run, rels):
        key = verdict.split()[0]
        counts[key] = counts.get(key, 0) + 1
        ob += a; nb += b
        print(f'{verdict} {rel} {a} -> {b}', flush=True)
print(f'pdfs {len(rels)}: {counts}; bytes {ob} -> {nb}')
sys.exit(1 if any(k not in ('identical', 'equivalent') for k in counts) else 0)
