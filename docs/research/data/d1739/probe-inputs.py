#!/usr/bin/env python3
# mkdocs.py OUTDIR N... : probe inputs -- one inline footnote, one masked box,
# one filtered box, one clipped box, each before N empty <i> elements in
# blocks of 50 (about N + N/50 nodes).
import sys, os
out = sys.argv[1]
os.makedirs(out, exist_ok=True)
def body(n):
    return ''.join('<div>' + '<i></i>' * 50 + '</div>' for _ in range(n // 50))
for n in map(int, sys.argv[2:]):
    style = '<style>@page{size:200px 120px;margin:0}body{margin:0;font:6px/8px sans-serif}</style>'
    open(f'{out}/note-{n}.html', 'w').write(style + '<style>.fn{float:footnote;footnote-display:inline}</style>'
        '<p>Text<span class=fn>Note</span></p>' + body(n))
    svg = '<svg width=0 height=0><mask id=m><rect width=10 height=10 fill=white /></mask>' \
          '<filter id=f><feFlood flood-color=red /></filter><clipPath id=c><rect width=5 height=5 /></clipPath></svg>'
    open(f'{out}/mask-{n}.html', 'w').write(style + '<style>.m{mask:url(#m);width:20px;height:20px;background:blue}</style>'
        + svg + '<div class=m></div>' + body(n))
    open(f'{out}/filter-{n}.html', 'w').write(style + '<style>.m{filter:url(#f);width:20px;height:20px;background:blue}</style>'
        + svg + '<div class=m></div>' + body(n))
    open(f'{out}/clip-{n}.html', 'w').write(style + '<style>.m{clip-path:url(#c);width:20px;height:20px;background:blue}</style>'
        + svg + '<div class=m></div>' + body(n))
