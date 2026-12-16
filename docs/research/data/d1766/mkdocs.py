#!/usr/bin/env python3
# mkdocs.py OUTDIR N... : D1766's documents (render with data/d1748/prof.go.txt's harness).
# filt-N: N pages each a box with sixteen `url(#f)` in its `filter` and a hidden block of a hundred
#   elements, the <filter> after the content (the engine row's);
# filt1-N: the same with one `url(#f)` and ten visible elements a page (the plain filtered page);
# svg-N: one inline SVG of N shapes, each filled and stroked with a gradient, masked and clipped,
#   every resource after the shapes and four empty elements of filler a shape (the engine row's asset).
# masks-N (data/d1748/mkdocs.py) is the masked-page document D1767 measures.
import sys, os

def svg(n, filler=4):
    b = ['<svg xmlns="http://www.w3.org/2000/svg" width="400" height="400">']
    for i in range(n):
        b.append(f'<rect x="{i % 20 * 20}" y="{i // 20 % 20 * 20}" width="10" height="10" fill="url(#g)" '
                 'stroke="url(#g)" mask="url(#m)" clip-path="url(#c)"/>')
        b.append('<defs>' + '<g/>' * filler + '</defs>')
    b.append('<linearGradient id="g"><stop stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient>'
             '<mask id="m"><rect width="400" height="400" fill="white"/></mask>'
             '<clipPath id="c"><rect width="400" height="400"/></clipPath></svg>')
    return ''.join(b)

def filt(n, urls=16, filler='<div style="display:none">' + '<i></i>' * 100 + '</div>'):
    b = ['<style>p{margin:0;break-before:page;height:20px}.f{filter:' + ' '.join(['url(#f)'] * urls) +
         ';width:20px;height:20px;background:blue}</style>']
    for i in range(n):
        b.append(f'<p>Page {i}</p><div class=f></div>' + filler)
    b.append('<svg width=0 height=0><filter id=f><feColorMatrix type="saturate" values="0.5"/></filter></svg>')
    return ''.join(b)

if __name__ == '__main__':
    out = sys.argv[1]; os.makedirs(out, exist_ok=True)
    for n in map(int, sys.argv[2:]):
        open(f'{out}/filt-{n}.html', 'w').write(filt(n))
        open(f'{out}/filt1-{n}.html', 'w').write(filt(n, 1, '<i></i>' * 10))
        open(f'{out}/svg-{n}.html', 'w').write('<p>x</p>' + svg(n))
