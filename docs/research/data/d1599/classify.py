#!/usr/bin/env python3
"""Classify an inventory's changed inputs: page counts, extracted text (exact, and
with white space removed), and per page whether the raster changed.
usage: classify.py <inventory-pdfs dir> <scratch dir>"""
import subprocess, sys, os, glob, re
P, T = sys.argv[1], sys.argv[2]
os.makedirs(T, exist_ok=True)

def pages(pdf):
    out = subprocess.run(['pdfinfo', pdf], capture_output=True, text=True).stdout
    return int(re.search(r'Pages:\s+(\d+)', out).group(1))

def text(pdf):
    return subprocess.run(['pdftotext', '-enc', 'UTF-8', pdf, '-'], capture_output=True).stdout.decode('utf-8', 'replace')

def ppm(pdf, tag):
    d = os.path.join(T, tag); os.makedirs(d, exist_ok=True)
    for f in glob.glob(d + '/*'): os.remove(f)
    subprocess.run(['pdftoppm', '-r', '48', '-gray', pdf, d + '/p'], check=True)
    return [open(f, 'rb').read() for f in sorted(glob.glob(d + '/p*.pgm'))]

for b in sorted(glob.glob(P + '/before/**/*.pdf', recursive=True)):
    a = b.replace('/before/', '/after/', 1)
    name = b.split('/before/', 1)[1]
    pb, pa = pages(b), pages(a)
    tb, ta = text(b), text(a)
    exact = tb == ta
    nows = re.sub(r'\s+', '', tb) == re.sub(r'\s+', '', ta)
    # the same characters, in another reading order (an anchor glyph moved line)
    if not nows and sorted(re.sub(r'\s+', '', tb)) == sorted(re.sub(r'\s+', '', ta)):
        nows = 'reordered'
    # a page's text: the same characters on the same page
    perpage = all(sorted(re.sub(r'\s+', '', x)) == sorted(re.sub(r'\s+', '', y))
                  for x, y in zip(tb.split('\f'), ta.split('\f')))
    rb, ra = ppm(b, 'b'), ppm(a, 'a')
    diff = [i + 1 for i in range(min(len(rb), len(ra))) if rb[i] != ra[i]]
    kind = 'same' if exact else ('same-characters-reordered' if nows == 'reordered' else ('same-but-spacing' if nows else 'DIFFERENT'))
    print(f'{name}: pages {pb}->{pa} text {kind} per-page-characters {"same" if perpage else "MOVED"} raster-changed-pages {diff}')
