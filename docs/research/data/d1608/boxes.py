#!/usr/bin/env python3
"""Per page colour boxes of a fixture: chrome, and nome drivers given as dirs.
usage: boxes.py fixture.html [label=driverdir ...]"""
import subprocess, sys, os, tempfile, pathlib
CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
COLS = {'B': (0, 0, 255), 'L': (0, 255, 0), 'G': (0, 128, 0), 'R': (255, 0, 0),
        'Y': (255, 255, 0), 'K': (0, 0, 0), 'O': (255, 165, 0)}

def pages_of(pdf):
    d = tempfile.mkdtemp(dir=os.path.dirname(os.path.abspath(__file__)) + '/tmp')
    subprocess.run(['pdftoppm', '-r', '96', pdf, d + '/p'], check=True)
    out = []
    for f in sorted(pathlib.Path(d).glob('p*.ppm')):
        b = f.read_bytes()
        parts = b.split(b'\n', 3)
        w, h = map(int, parts[1].split()); px = parts[3]
        boxes = {}
        for y in range(h):
            for x in range(w):
                i = 3 * (y * w + x); c = (px[i], px[i+1], px[i+2])
                keys = [k for k, v in COLS.items() if v == c]
                if c != (255, 255, 255): keys.append('X')
                for k in keys:
                    bb = boxes.setdefault(k, [x, y, x, y, 0])
                    bb[0] = min(bb[0], x); bb[1] = min(bb[1], y); bb[2] = max(bb[2], x); bb[3] = max(bb[3], y); bb[4] += 1
        out.append(' '.join(f'{k}{v[0]},{v[1]},{v[2]-v[0]+1},{v[3]-v[1]+1}#{v[4]}' for k, v in sorted(boxes.items())))
        f.unlink()
    return f'{len(out)} ' + ' '.join(f'p{i} [{p}]' for i, p in enumerate(out))

import re
def norm(t):
    n, *pages = t.split(' p')
    out=[n]
    for p in pages:
        boxes = re.findall(r'([A-Z])(\d+),(\d+),(\d+),(\d+)#\d+', p)
        out.append([(k,int(a),int(b),int(c),int(d)) for k,a,b,c,d in boxes if k not in 'XB'])
    return out
def near(a, b):
    A, B = norm(a), norm(b)
    if len(A) != len(B): return False
    for pa, pb in zip(A[1:], B[1:]):
        if [x[0] for x in pa] != [x[0] for x in pb]: return False
        for x, y in zip(pa, pb):
            if any(abs(u-v) > 1 for u, v in zip(x[1:], y[1:])): return False
    # blue (text) by position only
    ba = re.findall(r'B(\d+),(\d+)', a); bb = re.findall(r'B(\d+),(\d+)', b)
    if len(ba) != len(bb): return False
    return all(abs(int(x[0])-int(y[0]))<=1 and abs(int(x[1])-int(y[1]))<=1 for x, y in zip(ba, bb))
def main():
    fx = os.path.abspath(sys.argv[1])
    os.makedirs(os.path.dirname(os.path.abspath(__file__)) + '/tmp', exist_ok=True)
    tmp = os.path.dirname(os.path.abspath(__file__)) + '/tmp/'
    pdf = tmp + 'chrome%d.pdf' % os.getpid()
    cache = os.path.dirname(os.path.abspath(__file__)) + '/chromecache/' + os.path.basename(os.path.dirname(fx)) + '_' + os.path.basename(fx) + '.txt'
    os.makedirs(os.path.dirname(cache), exist_ok=True)
    if not os.path.exists(cache):
        subprocess.run([CHROME, '--headless=new', '--disable-gpu', '--allow-file-access-from-files', '--no-pdf-header-footer',
                        '--virtual-time-budget=3000', '--print-to-pdf=' + pdf, 'file://' + fx], capture_output=True)
        open(cache, 'w').write(pages_of(pdf))
    print(os.path.basename(fx))
    ch = open(cache).read()
    print('  chrome ', ch)
    res = []
    for arg in sys.argv[2:]:
        label, d = arg.split('=')
        r = subprocess.run([d + '/driver-go', '--stage=render', '--base=file://' + os.path.dirname(fx) + '/', '--root=' + os.path.dirname(fx), fx], capture_output=True)
        cells = r.stdout.split()
        if not cells:
            print('  ', label, 'ERROR', r.stderr[:300]); continue
        b = bytes(map(int, cells[1:]))
        p = tmp + label + '%d.pdf' % os.getpid(); open(p, 'wb').write(b)
        got = pages_of(p)
        print('  %-7s' % label, got, ' SAME' if got == ch else (' NEAR' if near(got, ch) else ' DIFF'))

if __name__ == "__main__": main()
