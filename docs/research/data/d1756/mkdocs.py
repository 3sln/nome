#!/usr/bin/env python3
# mkdocs.py OUTDIR N... : D1756's documents. late-N: N pages each a masked and a clipped box, the SVG
# resources after the content (the engine row's); tall-N: the same boxes on one page (render with
# TALL=1, D1748's prof harness: a 30,000px page); masks-N is data/d1748/mkdocs.py's.
import sys, os
out = sys.argv[1]; os.makedirs(out, exist_ok=True)
STYLE = ('.m{mask:url(#m);width:20px;height:20px;background:blue}'
         '.c{clip-path:url(#c);width:20px;height:20px;background:red}')
SVG = ('<svg width=0 height=0><mask id=m><rect width=10 height=10 fill=white /></mask>'
       '<clipPath id=c><rect width=5 height=5 /></clipPath></svg>')
for n in map(int, sys.argv[2:]):
    b = ['<style>p{margin:0;break-before:page;height:20px}' + STYLE + '</style>']
    for i in range(n):
        b.append(f'<p>Page {i}</p><div class=m></div><div class=c></div>' + '<i></i>' * 10)
    open(f'{out}/late-{n}.html', 'w').write(''.join(b) + SVG)
    b = ['<style>p{margin:0;height:20px}' + STYLE + '</style>']
    for i in range(n):
        b.append(f'<p>Box {i}</p><div class=m></div><div class=c></div>')
    open(f'{out}/tall-{n}.html', 'w').write(''.join(b) + SVG)
