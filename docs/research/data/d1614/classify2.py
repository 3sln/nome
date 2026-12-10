#!/usr/bin/env python3
"""Per changed input: is each page's text equal once every '#' is removed (the self-link markers), and do the link annotations move?"""
import subprocess, sys, os, glob, re
D = sys.argv[1]
def pages(p):
    for l in subprocess.run(['pdfinfo', p], capture_output=True, text=True).stdout.splitlines():
        if l.startswith('Pages:'): return int(l.split()[1])
def words(p, i):
    t = subprocess.run(['pdftotext', '-f', str(i), '-l', str(i), p, '-'], capture_output=True, text=True).stdout
    return t.replace('#', '').split()
def rects(p):
    b = open(p, 'rb').read()
    return re.findall(rb'/Rect\s*\[([^\]]*)\]', b)
for b in sorted(glob.glob(os.path.join(D, 'before', '**', '*.pdf'), recursive=True)):
    a = b.replace('/before/', '/after/')
    name = os.path.relpath(b, os.path.join(D, 'before'))[:-4]
    n = pages(b); other = [i for i in range(1, n + 1) if words(b, i) != words(a, i)]
    rb, ra = rects(b), rects(a)
    moved = sum(1 for x, y in zip(rb, ra) if x != y)
    print(f'{name}: words other than # differ on {other or "no page"}; link rects {len(rb)}->{len(ra)}, {moved} moved', flush=True)
