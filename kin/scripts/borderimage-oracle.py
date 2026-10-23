#!/usr/bin/env python3
"""Independent Backgrounds 3 §5.6 space/round expansion, printed by Chrome.

Only offline oracle geometry: exact Fraction arithmetic from authored values;
never imports the renderer or reads nome's PDF. Retains the original Chrome
border-image observation separately in chrome-reference.json.
"""
from fractions import Fraction as F
from pathlib import Path
import hashlib,json,runpy,tempfile
ROOT=Path(__file__).resolve().parents[2]
a=runpy.run_path(str(ROOT/'kin/scripts/acceptance'),run_name='borderimage_oracle_api')
corpus=a['CORPUS'];name='borderimage-gradients';source=corpus/(name+'.html')
def number(v):return f'{float(v):.12f}'.rstrip('0').rstrip('.')
def axis(area,tile,mode):
 if mode=='stretch':return area,[F(0)]
 if mode=='round':
  n=max(1,int(area/tile+F(1,2)));tile=area/n;return tile,[i*tile for i in range(n)]
 assert mode=='space';n=int(area/tile)
 if not n:return tile,[]
 gap=(area-n*tile)/(n+1);return tile,[gap+i*(tile+gap) for i in range(n)]
xparts=[(F(0),F(48),F(360),F(14)),(F(48),F(144),F(374),F(212)),(F(192),F(48),F(586),F(14))]
yparts=[(F(0),F(132,5),F(256),F(14)),(F(132,5),F(396,5),F(270),F(104)),(F(528,5),F(132,5),F(374),F(14))]
regions=[];geometry=[]
for row,(cy,ch,y,h) in enumerate(yparts):
 for col,(cx,cw,x,w) in enumerate(xparts):
  if row==col==1:continue
  tw=cw*h/ch if col==1 else w;th=ch*w/cw if row==1 else h
  tw,xs=axis(w,tw,'space' if col==1 else 'stretch');th,ys=axis(h,th,'round' if row==1 else 'stretch')
  tiles=[]
  for oy in ys:
   for ox in xs:
    sx=tw/cw;sy=th/ch
    matrix=','.join(map(number,(sx,F(0),F(0),sy,x+ox-cx*sx,y+oy-cy*sy)))
    key='c'+str(len(regions))+'_'+str(len(tiles))
    clip=f'<clipPath id="{key}" clipPathUnits="userSpaceOnUse"><rect x="{number(x+ox)}" y="{number(y+oy)}" width="{number(tw)}" height="{number(th)}"/></clipPath>'
    tiles.append(clip+f'<g clip-path="url(#{key})"><g transform="matrix({matrix})"><rect width="240" height="132" fill="url(#stripe)"/></g></g>')
  regions.append(''.join(tiles))
  geometry.append(dict(row=row,column=col,crop=list(map(str,(cx,cy,cw,ch))),area=list(map(str,(x,y,w,h))),tile=list(map(str,(tw,th))),x_offsets=list(map(str,xs)),y_offsets=list(map(str,ys))))
html=source.read_text().replace('url(fonts/','url(../fonts/').replace('<div class="box d"></div>','')
svg='<svg xmlns="http://www.w3.org/2000/svg" width="640" height="480" style="position:absolute;left:0;top:0"><defs><linearGradient id="stripe" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="16" y2="0" spreadMethod="repeat"><stop offset="0" stop-color="#185894"/><stop offset="0.5" stop-color="#185894"/><stop offset="0.5" stop-color="#e9ac37"/><stop offset="1" stop-color="#e9ac37"/></linearGradient></defs>'+''.join(regions)+'</svg>'
html=html.replace('</html>',svg+'</html>')
manual=corpus/'manual/borderimage-gradients.html';manual.write_text(html)
manifest_path=corpus/'manifest.json';manifest=json.loads(manifest_path.read_text());d=next(d for d in manifest['documents'] if d['id']==name)
d.update(manual_reference='manual/borderimage-gradients.html',oracle_gap='borderimage-gradient-space')
manifest['oracle_gaps']['borderimage-gradient-space']=dict(reason='Chrome156 prints partial repeating-gradient border tiles into space gaps. Backgrounds3 §5.6 requires complete tiles only and n+1 equal end/interior gaps. Exact authored Fraction geometry is independently expanded into clipped, transformed SVG gradient rectangles, then printed by Chrome. The original border-image reference and scores remain recorded.',spec='docs/research/border-images.md')
manifest_path.write_text(json.dumps(manifest,indent=2,ensure_ascii=False)+'\n')
with tempfile.TemporaryDirectory(prefix='nome-borderimage-oracle-') as temp:
 work=Path(temp);server=a['FixtureServer']();chrome=None
 try:
  chrome=a['Chrome'](work,server.origin);pdf=work/'oracle.pdf';chrome.render(dict(id='manual/borderimage-gradients'),pdf)
  expected=dict(pages=a['page_count'](pdf),words=a['pdf_words'](pdf),rasters=a['raster'](pdf,work/'chrome',manifest['raster']),regions=a['regions'](pdf,work/'chrome',d))
  path=corpus/'manual-reference.json';refs=json.loads(path.read_text());old=dict(refs['documents'])
  refs['documents'][name]=dict(source='manual/borderimage-gradients.html',sha256=hashlib.sha256(manual.read_bytes()).hexdigest(),source_sha256=hashlib.sha256(source.read_bytes()).hexdigest(),normalizer_source='kin/scripts/borderimage-oracle.py',normalizer_sha256=hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),source_chrome=chrome.version,expected=expected)
  for key,value in old.items():
   if key!=name:assert refs['documents'][key]==value
  path.write_text(json.dumps(refs,sort_keys=True,separators=(',',':'))+'\n')
  (ROOT/'docs/research/data/d1163/space-oracle.json').write_text(json.dumps(dict(chrome=chrome.version,geometry=geometry,whole_image=[240,132],cuts=['20%']*4,used_widths=[14]*4,nome_top_nonwhite_spans_288dpi=[[48,91],[149,379],[437,667],[726,768]],original_chrome_spans=[[48,120],[148,380],[408,640],[668,768]],original_chrome_region_mae=.03526441380956026,original_chrome_region_ink=.31757172519159255),indent=2)+'\n')
 finally:
  if chrome:chrome.close()
  server.close()
print('Recorded independent clipped-gradient space oracle; all previous manual records preserved')
