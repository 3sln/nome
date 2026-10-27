#!/usr/bin/env python3
"""D1184 image occurrence fixtures; independent Images3/SVG1.1 expectations."""
from pathlib import Path
import json,struct,zlib
root=Path(__file__).resolve().parents[2]/'test/acceptance';out=root/'renderinput';out.mkdir(exist_ok=True);assets=root/'assets/rendering';assets.mkdir(exist_ok=True)
def chunk(k,v):return struct.pack('>I',len(v))+k+v+struct.pack('>I',zlib.crc32(k+v))
raw=bytes([0,255,0,0,255,0,0,255,255,0,0,255,255,255,255,0,255,255,255])
# Two by two opaque checker, no external image generator or decoder as oracle.
raw=b'\x00'+bytes([220,40,40,255,30,80,220,255])+b'\x00'+bytes([30,80,220,255,220,40,40,255])
(assets/'checker.png').write_bytes(b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>IIBBBBB',2,2,8,6,0,0,0))+chunk(b'IDAT',zlib.compress(raw))+chunk(b'IEND',b''))
(assets/'solid.png').write_bytes(b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>IIBBBBB',1,1,8,2,0,0,0))+chunk(b'IDAT',zlib.compress(bytes([0,220,40,40])))+chunk(b'IEND',b''))
style='@font-face{font-family:Acceptance;src:url(../fonts/LiberationSansBold.ttf)}@page{size:400px 400px;margin:0}html,body{margin:0;font:14px Acceptance}h1{font:24px Acceptance;margin:24px}p{margin:16px 24px}img,svg,.bg{display:block;width:80px;height:80px}.box{position:absolute;width:80px;height:80px;top:100px}.bg{background:url(assets/rendering/checker.png);background-size:80px 80px;background-repeat:no-repeat}'
values=['auto','pixelated','crisp-edges','smooth','optimizeSpeed','optimizeQuality']
cases=[]
for name in values:
 for context in ['html','inherited','background','svg']:
  mode=0 if name=='auto' else 1 if name in ['pixelated','crisp-edges','optimizeSpeed'] else 2
  css='image-rendering:'+name
  if context=='svg':html='<svg id=probe width="80" height="80" style="'+css+'"><image href="../assets/rendering/checker.png" width="80" height="80"/></svg>'
  elif context=='background':html='<div id=probe style="width:80px;height:80px;background:url(../assets/rendering/checker.png) 0 0/80px 80px no-repeat;'+css+'"></div>'
  elif context=='inherited':html='<div style="'+css+'"><img id=probe width=80 height=80 src="../assets/rendering/checker.png"></div>'
  else:html='<img id=probe style="'+css+'" width=80 height=80 src="../assets/rendering/checker.png">'
  cases.append(dict(name=context+' '+name,html=html,mode=mode,computed=name))
(out/'cases.json').write_text(json.dumps(cases,indent=2)+'\n')
(out/'values.html').write_text('<!doctype html><html lang=en><style>'+style.replace('url(assets/rendering/','url(../assets/rendering/')+'</style><body>'+''.join('<section style="height:400px;break-after:page">'+c['html'].replace('id=probe','id=p'+str(i))+'<p>Sampling</p></section>' for i,c in enumerate(cases))+'</body></html>')
# Main document uses CSS values supported in both browser and PDF.
style=style.replace('../fonts/','../fonts/')
style=style.replace('../fonts/','fonts/')
html='<!doctype html><html lang=en><meta charset=utf-8><style>'+style+'</style><body><h1>Image sampling register</h1><p>Separate image rendering choices</p>'
for i,(mode,label) in enumerate([('pixelated','Pixelated'),('smooth','Smooth'),('crisp-edges','Crisp edges')]):
 source='solid.png' if mode=='smooth' else 'checker.png'
 html+=f'<div class=box style="left:{24+120*i}px;image-rendering:{mode}"><img src="assets/rendering/{source}"><p style="margin:12px 0">{label}</p></div>'
html+='<p style="position:absolute;margin:0;left:24px;top:240px">Native vector label and original pixels</p><p style="position:absolute;margin:0;left:24px;top:280px">PDF interpolation follows each occurrence.</p></body></html>'
(root/'image-sampling-register.html').write_text(html)
p=root/'manifest.json';m=json.loads(p.read_text());m['documents']=[d for d in m['documents'] if d['id']!='image-sampling-register'];m['documents'].append(dict(id='image-sampling-register',title='Image sampling register',category='graphics',features=['image-rendering','PNG','per-occurrence interpolation','native SVG'],required_text=['Image sampling register','Separate image rendering choices'],identity=True,page_footer=False,nome_pages=1,regions=[dict(page=1,x=24,y=100,width=80,height=80,dpi=288,max_mae=.025,max_ink_diff=.2),dict(page=1,x=144,y=100,width=80,height=80,dpi=288,max_mae=.025,max_ink_diff=.2)]));p.write_text(json.dumps(m,indent=2)+'\n')
