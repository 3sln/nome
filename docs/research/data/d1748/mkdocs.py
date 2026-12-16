#!/usr/bin/env python3
# mkdocs.py OUTDIR N... : the D1739 engine row's documents as files:
# notes-N: N pages each a paragraph with an inline footnote and ten blocks;
# masks-N: N pages each a box masked by one inline SVG mask (blue background);
# opac-N: N pages each a box with opacity .5 (any grouped box).
import sys, os
out = sys.argv[1]; os.makedirs(out, exist_ok=True)
for n in map(int, sys.argv[2:]):
    b = ['<style>p{margin:0;break-before:page;height:20px}.fn{float:footnote;footnote-display:inline}</style>']
    for i in range(n):
        b.append(f'<p>Page {i}<span class=fn>Note {i}</span></p>' + '<div>x</div>' * 10)
    open(f'{out}/notes-{n}.html', 'w').write(''.join(b))
    b = ['<style>p{margin:0;break-before:page;height:20px}.m{mask:url(#m);width:20px;height:20px;background:blue}</style>'
         '<svg width=0 height=0><mask id=m><rect width=10 height=10 fill=white /></mask></svg>']
    for i in range(n):
        b.append(f'<p>Page {i}</p><div class=m></div>' + '<i></i>' * 10)
    open(f'{out}/masks-{n}.html', 'w').write(''.join(b))
    b = ['<style>p{margin:0;break-before:page;height:20px}.m{opacity:.5;width:20px;height:20px;background:blue}</style>']
    for i in range(n):
        b.append(f'<p>Page {i}</p><div class=m></div>' + '<i>a</i>' * 10)
    open(f'{out}/opac-{n}.html', 'w').write(''.join(b))
