#!/usr/bin/env python3
"""Per changed input: page counts, per-page text equality (pdftotext -layout), and the pages whose raster differs (pdftoppm 48 dpi).
usage: classify.py <inventory-pdfs dir> <tmpdir>"""
import subprocess, sys, os, glob, hashlib
D, T = sys.argv[1], sys.argv[2]
os.makedirs(T, exist_ok=True)
def pages(p):
    out = subprocess.run(['pdfinfo', p], capture_output=True, text=True).stdout
    for l in out.splitlines():
        if l.startswith('Pages:'): return int(l.split()[1])
def text(p, i):
    return subprocess.run(['pdftotext', '-f', str(i), '-l', str(i), p, '-'], capture_output=True, text=True).stdout
def layout(p, i):
    return subprocess.run(['pdftotext', '-layout', '-f', str(i), '-l', str(i), p, '-'], capture_output=True, text=True).stdout
def raster(p, i, tag):
    pre = os.path.join(T, tag)
    subprocess.run(['pdftoppm', '-r', '48', '-f', str(i), '-l', str(i), p, pre], check=True)
    f = sorted(glob.glob(pre + '*.ppm'))[-1]
    h = hashlib.sha1(open(f, 'rb').read()).hexdigest(); os.remove(f); return h
for b in sorted(glob.glob(os.path.join(D, 'before', '**', '*.pdf'), recursive=True)):
    a = b.replace('/before/', '/after/')
    name = os.path.relpath(b, os.path.join(D, 'before'))[:-4]
    pb, pa = pages(b), pages(a)
    difftext, difflayout, diffpix = [], [], []
    for i in range(1, min(pb, pa) + 1):
        if text(b, i) != text(a, i): difftext.append(i)
        if layout(b, i) != layout(a, i): difflayout.append(i)
        if raster(b, i, 'b') != raster(a, i, 'a'): diffpix.append(i)
    print(f'{name}: pages {pb}->{pa}; text differs {difftext or "none"}; layout text differs {difflayout or "none"}; raster differs {diffpix or "none"}', flush=True)
