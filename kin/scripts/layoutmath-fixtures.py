#!/usr/bin/env python3
"""Authored layout-math scenes shared by engine and Chrome observations."""
from pathlib import Path
import json,html
root=Path(__file__).resolve().parents[2]/'test/acceptance/layoutmathinput';cases=json.loads((root/'cases.json').read_text())
css='@font-face{font-family:A;src:url(../fonts/LiberationSansBold.ttf)}@page{size:4000px 12000px;margin:0}html,body{margin:0;width:4000px;font:16px/20px A;font-kerning:none}article,section{margin:0}article{width:4000px}.probe{background:red}'
rows=[]
for i,c in enumerate(cases):
 attrs='class="probe" id="p'+str(i)+'" style="'+html.escape(c['css'],quote=True)+'"'
 markup=c.get('markup','<div {probe}></div>').replace('{probe}',attrs)
 rows.append('<article data-case="'+str(i)+'"><section style="'+html.escape(c['parent_css'],quote=True)+'">'+markup+'</section></article>')
(root/'values.html').write_text('<!doctype html><html lang="en"><meta charset="utf-8"><style>'+css+'</style><body>'+''.join(rows)+'</body></html>\n')
