#!/usr/bin/env python3
"""render a family of split-row stretched-item fixtures with a driver; report panics/errors.
usage: fuzz.py driverdir"""
import itertools, os, subprocess, sys
d = sys.argv[1]
S = os.path.dirname(os.path.abspath(__file__))
out = S + '/fx/fz/'; os.makedirs(out, exist_ok=True)
items = [
 '<div class=y style="display:flex;flex-direction:column;border-bottom:5px solid black%s"><div>a</div></div>',
 '<div class=y style="display:flex;flex-direction:column;justify-content:center;border-bottom:5px solid black%s"><div>a</div></div>',
 '<div class=y style="display:flex;flex-direction:column;justify-content:flex-end;border-bottom:5px solid black%s"><div>a</div><div>b</div></div>',
 '<div class=y style="display:flex;border-bottom:5px solid black%s">a</div>',
 '<div class=y style="display:grid;border-bottom:5px solid black%s"><div>a</div><div>b</div></div>',
 '<div class=y style="border-bottom:5px solid black%s">a<br>b</div>',
 '<div class=y style="display:flow-root;padding-bottom:7px%s"><div style="float:left">a</div></div>',
 '<div class=y style="display:table%s"><div>a</div></div>',
 '<div class=y style="display:flex;flex-direction:column%s"><div style="display:flex;flex-direction:column;flex:1;border-bottom:3px solid black">a</div></div>',
]
extra = ['', ';min-height:30px', ';margin-bottom:10px', ';padding-top:10px']
conts = [
 ('<div style="display:flex">', '</div>'),
 ('<div style="display:flex;height:180px">', '</div>'),
 ('<div style="display:flex;flex-wrap:wrap;width:200px"><div class=k style="width:200px;height:20px"></div>', '</div>'),
 ('<div style="display:grid;grid-template-columns:50px 60px">', '</div>'),
 ('<div style="display:grid;grid-template-columns:50px 60px;grid-template-rows:170px">', '</div>'),
]
tall = ['<div class=g style="width:50px;height:%dpx"></div>']
n = bad = 0
for (ci, (a, b)), (ii, it), (ei, ex), red, h in itertools.product(enumerate(conts), enumerate(items), enumerate(extra), [100, 150, 170, 190], [80, 150, 260]):
    body = '<div class=r style="height:%dpx"></div>' % red + a + (tall[0] % h) + (it % ex) + b + '<div class=b style="height:30px"></div>'
    html = '<!doctype html><style>@page{size:400px 200px;margin:0}body{margin:0;font:20px/20px monospace}.r{background:red}.b{background:blue}.g{background:green}.y{background:yellow}.k{background:black}</style>' + body
    f = out + 'f.html'; open(f, 'w').write(html)
    r = subprocess.run([d + '/driver-go', '--stage=render', '--base=file://' + out, '--root=' + out, f], capture_output=True)
    n += 1
    if r.returncode != 0 or not r.stdout.strip():
        bad += 1
        name = 'c%d-i%d-e%d-r%d-h%d' % (ci, ii, ei, red, h)
        open(out + name + '.html', 'w').write(html)
        print('ERR', name, r.stderr[:120])
print(n, 'renders', bad, 'errors')
