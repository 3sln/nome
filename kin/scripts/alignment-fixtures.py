#!/usr/bin/env python3
from pathlib import Path
import json,html
root=Path(__file__).resolve().parents[2]/'test/acceptance/aligninput';cases=json.loads((root/'cases.json').read_text());fonts=sorted({c['font'] for c in cases if c.get('font')});families={f:'F'+str(i) for i,f in enumerate(fonts)}
css='@font-face{font-family:A;src:url(../fonts/LiberationSansBold.ttf)}'+''.join('@font-face{font-family:'+families[f]+';src:url(../fonts/'+f+')}' for f in fonts)+'@page{size:800px 4000px;margin:0}html,body{margin:0;font:16px/20px A;font-kerning:none;color:#000}section,p{margin:0;width:200px}'
rows=[]
for c in cases:
 style=c['css']+(';font-family:'+families[c['font']] if c.get('font') else '');content=c.get('markup',html.escape(c['text']));rows.append('<section style="'+html.escape(c.get('parent_css',''),quote=True)+'"><p id="'+c['id']+'" style="'+html.escape(style,quote=True)+'">'+content+'</p></section>')
(root/'values.html').write_text('<!doctype html><html lang="en"><meta charset="utf-8"><style>'+css+'</style><body>'+''.join(rows)+'</body></html>\n')
