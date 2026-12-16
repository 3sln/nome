#!/usr/bin/env python3
# mknotes.py OUTDIR : varied inline/compact footnote documents for the D1749 equality check.
import sys, os
out = sys.argv[1]; os.makedirs(out, exist_ok=True)
docs = {
 'ex-units': '<style>@page{size:300px 200px;margin:10px;@footnote{padding:1ex 2ch;border-top:0.1em solid;font-size:80%}}'
             'body{font:12px/1.4 serif}.fn{float:footnote;footnote-display:inline;margin-left:1ex;padding:0.5em}</style>'
             + ''.join(f'<p>Para {i} text text text<span class=fn>Note {i} with <b style="font-size:1.5em">big</b> and <i style="margin:1ch">x</i></span> more.</p>' for i in range(30)),
 'compact': '<style>@page{size:250px 180px;margin:8px}body{font:10px/12px sans-serif}.fn{float:footnote;footnote-display:compact;line-height:2;width:50%}'
            'p{margin:0 0 4px}</style>'
            + ''.join(f'<p>P{i}<span class=fn>N{i} ' + 'long note text ' * (i % 7) + '</span>.</p>' for i in range(40)),
 'split': '<style>@page{size:200px 120px;margin:0}body{font:8px/10px sans-serif}.fn{float:footnote;footnote-display:inline;font-size:calc(1em + 1px)}</style>'
          + ''.join(f'<p>Start {i}<span class=fn>' + 'very long footnote words ' * (12 + i % 5) + '</span> end.</p>' for i in range(12)),
 'nested': '<style>@page{size:260px 200px;margin:12px;@footnote{margin-top:1rem;font-size:smaller}}html{font-size:11px}body{font:1rem/1.2 serif}'
           '.fn{float:footnote;footnote-display:inline}.fn span{padding:0 .2em;border:1px solid;letter-spacing:.1em}</style>'
           + ''.join(f'<div style="font-size:{90+i%3*10}%"><p>Q{i}<span class=fn>A <span>nested {i}</span><img style="width:2em;height:1ex"> tail</span></p></div>' for i in range(25)),
}
for k, v in docs.items():
    open(f'{out}/{k}.html', 'w').write(v)
