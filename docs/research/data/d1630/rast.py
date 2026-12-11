#!/usr/bin/env python3
"""rast.py BASE_DRIVERS NEW_DRIVERS file... -- the Go host's old and new PDF of
each input rasterised by pdftoppm (72 dpi, every page) must give identical pixels."""
import glob, os, subprocess, sys, tempfile
base, new = sys.argv[1], sys.argv[2]
same = diff = 0
for f in sys.argv[3:]:
    pdfs = []
    for d in (base, new):
        r = subprocess.run([os.path.join(d, 'driver-go'), '--stage=render', '--base=https://example.org/d/',
                            '--root=' + os.path.dirname(f), f], capture_output=True, text=True)
        cells = r.stdout.split()
        pdfs.append(bytes(map(int, cells[1:])) if r.returncode == 0 and cells else None)
    if pdfs[0] is None or not pdfs[0].startswith(b'%PDF'):
        continue
    t = tempfile.mkdtemp(prefix='rast-')
    pix = []
    for i, b in enumerate(pdfs):
        p = os.path.join(t, f'{i}.pdf'); open(p, 'wb').write(b)
        subprocess.run(['pdftoppm', '-r', '72', p, os.path.join(t, f'p{i}')], capture_output=True)
        pix.append([open(x, 'rb').read() for x in sorted(glob.glob(os.path.join(t, f'p{i}-*.ppm')))])
    if pix[0] == pix[1] and pix[0]:
        same += 1
    else:
        diff += 1; print('RASTER DIFFERS', f, len(pix[0]), len(pix[1]))
print(f'rasters identical {same}, different {diff}')
sys.exit(1 if diff else 0)
