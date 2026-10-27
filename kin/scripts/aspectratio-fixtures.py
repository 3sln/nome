#!/usr/bin/env python3
"""Authored CSS/markup only; expected sizes remain independent spec arithmetic."""
from pathlib import Path
import json
root=Path(__file__).resolve().parents[2]/'test/acceptance/aspectinput'
html='<!doctype html><style>@font-face{font-family:Acceptance;src:url(../fonts/LiberationSansBold.ttf)}@page{size:800px 5000px;margin:0}body{margin:0;font:16px Acceptance}section{width:200px}</style>'
for i,r in enumerate(json.loads((root/'cases.json').read_text())):
 markup=r.get('markup','<div id="{id}">'+('<div style="height:100px"></div>' if r['child'] else '')+'</div>').replace('{id}',f'r{i}')
 markup=markup.replace(f'id="r{i}"',f'id="r{i}" style="{r["css"]}"')
 html+='<section style="'+r.get('parent_css','')+'">'+markup+'</section>'
(root/'values.html').write_text(html)
