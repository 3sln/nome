#!/usr/bin/env python3
"""Independent Chrome/native baseline quantization at pinned font sizes."""
from pathlib import Path
import runpy,json,tempfile,xml.etree.ElementTree as E,hashlib,argparse
parser=argparse.ArgumentParser();parser.add_argument('--drivers',type=Path,required=True);parser.add_argument('--output',type=Path,required=True);args=parser.parse_args()
repo=Path(__file__).resolve().parents[2];api=runpy.run_path(str(repo/'kin/scripts/acceptance'),run_name='alignment_font_audit');root=api['CORPUS'];path=root/'aligninput/font-audit.html';assert not path.exists()
sizes=[12+i/8 for i in range(105)]
path.write_text('<!doctype html><meta charset="utf-8"><style>@font-face{font-family:A;src:url(../fonts/LiberationSansBold.ttf)}@page{size:800px 4000px;margin:0}html,body{margin:0;font-kerning:none;color:#172033}p{margin:0;line-height:32px}</style>'+''.join('<p style="font-family:A;font-size:'+str(s)+'px">A A A A Ready for review</p>' for s in sizes))
after=args.drivers
def words(pdf):return [dict(text=x.text,**{k:float(v) for k,v in x.attrib.items()}) for x in E.fromstring(api['run'](['pdftotext','-bbox',pdf,'-'])).iter() if x.tag.endswith('word')]
try:
 with tempfile.TemporaryDirectory(prefix='nome-alignment-font-audit-') as tmp:
  w=Path(tmp);server=api['FixtureServer'](['aligninput/font-audit.html']);chrome=api['Chrome'](w,server.origin)
  try:chrome.render(dict(id='aligninput/font-audit'),w/'chrome.pdf')
  finally:chrome.close();server.close()
  api['nome_pdf'](after,dict(id='aligninput/font-audit'),w/'nome.pdf');c=words(w/'chrome.pdf');n=words(w/'nome.pdf');assert len(c)==len(n)==7*len(sizes)
  images={}
  for name in ['chrome','nome']:
   api['run'](['pdftoppm','-r','288','-gray','-singlefile',w/(name+'.pdf'),w/name])
   images[name]=api['pgm'](w/(name+'.pgm'))
  def ink_score(i,width):
   aa=images['chrome'];bb=images['nome'];assert aa[:2]==bb[:2]
   width=round(width*3);y0=i*96;delta=ink_a=ink_b=0
   for yy in range(y0,y0+96):
    off=yy*aa[0]
    for xx in range(width):
     av=aa[2][off+xx];bv=bb[2][off+xx];delta+=abs(av-bv);ink_a+=255-av;ink_b+=255-bv
   return dict(mae=delta/(255*width*96),ink_diff=delta/max(1,ink_a,ink_b))
  rows=[dict(size=s,dy_pt=n[i*7]['yMin']-c[i*7]['yMin'],dx_pt=n[i*7]['xMin']-c[i*7]['xMin'],letter=ink_score(i,s),line=ink_score(i,400)) for i,s in enumerate(sizes)];args.output.write_text(json.dumps(dict(source_sha256=hashlib.sha256(path.read_bytes()).hexdigest(),rows=rows),indent=2)+'\n');print(sorted(rows,key=lambda x:max(x['letter']['ink_diff'],x['line']['ink_diff']))[:20])
finally:path.unlink()
