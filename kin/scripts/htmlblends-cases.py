#!/usr/bin/env python3
"""D1183 independent Compositing1 section10 float formulas and fixtures.
Outermost SVG CSS layout boxes follow Transforms1 section3 stacking contexts;
SVG graphics g transforms follow Compositing1 section3.3 and do not isolate.
"""
from pathlib import Path
import json,math
root=Path(__file__).resolve().parents[2]/'test/acceptance';out=root/'blendinput'
B=[64/255,128/255,192/255];S=[192/255,96/255,32/255]
modes=['normal','multiply','screen','overlay','darken','lighten','color-dodge','color-burn','hard-light','soft-light','difference','exclusion','hue','saturation','color','luminosity']
def lum(c):return sum(a*b for a,b in zip(c,[.3,.59,.11]))
def sat(c):return max(c)-min(c)
def clip(c):
 l=lum(c);lo=min(c);hi=max(c)
 if lo<0:c=[l+(v-l)*l/(l-lo) for v in c]
 if hi>1:c=[l+(v-l)*(1-l)/(hi-l) for v in c]
 return c
def setlum(c,l):return clip([v+l-lum(c) for v in c])
def setsat(c,s):
 ix=sorted(range(3),key=lambda i:c[i]);a,b,d=ix;r=[0.,0.,0.]
 if c[d]>c[a]:r[b]=(c[b]-c[a])*s/(c[d]-c[a]);r[d]=s
 return r
def mix(m):
 if m=='hue':return setlum(setsat(S,sat(B)),lum(B))
 if m=='saturation':return setlum(setsat(B,sat(S)),lum(B))
 if m=='color':return setlum(S,lum(B))
 if m=='luminosity':return setlum(B,lum(S))
 r=[]
 for b,s in zip(B,S):
  if m=='normal':v=s
  elif m=='multiply':v=b*s
  elif m=='screen':v=b+s-b*s
  elif m=='overlay':v=2*b*s if b<=.5 else 1-2*(1-b)*(1-s)
  elif m=='darken':v=min(b,s)
  elif m=='lighten':v=max(b,s)
  elif m=='color-dodge':v=0 if b==0 else 1 if s==1 else min(1,b/(1-s))
  elif m=='color-burn':v=1 if b==1 else 0 if s==0 else 1-min(1,(1-b)/s)
  elif m=='hard-light':v=2*b*s if s<=.5 else 1-2*(1-b)*(1-s)
  elif m=='soft-light':
   d=((16*b-12)*b+4)*b if b<=.25 else math.sqrt(b)
   v=b-(1-2*s)*b*(1-b) if s<=.5 else b+(2*s-1)*(d-b)
  elif m=='difference':v=abs(b-s)
  elif m=='exclusion':v=b+s-2*b*s
  else:raise AssertionError(m)
  r.append(v)
 return r
rgb=lambda c:[round(v*255) for v in c]
scenes=[]
base='<div class=backdrop></div><div class=wrap style="%s"><div class=source style="%s"></div></div>'
for i,m in enumerate(modes):scenes.append(dict(name=m,mode=i,html=base%('', 'mix-blend-mode:'+m),rgb=rgb(mix(m)),isolated=m!='normal'))
for name,style in [('auto',''),('explicit isolate','isolation:isolate'),('z-index zero','z-index:0'),('transform context','transform:translateX(0)'),('clip context','clip-path:inset(0)'),('mask context','mask-image:linear-gradient(black,black)')]:
 isolated=name!='auto';scenes.append(dict(name='backdrop '+name,mode=1,html=base%(style,'mix-blend-mode:multiply'),rgb=rgb(S if isolated else mix('multiply')),isolated=isolated))
scenes.append(dict(name='opacity isolates child blend',mode=1,html=base%('opacity:.5','mix-blend-mode:multiply'),rgb=rgb([(s+b)/2 for s,b in zip(S,B)]),isolated=True))
scenes.append(dict(name='group blend and opacity applied once',mode=1,html='<div class=backdrop></div><div class=wrap style="mix-blend-mode:multiply;opacity:.5"><div class=source style="width:60px"></div><div class=source style="position:absolute;left:20px;top:0;width:60px"></div></div>',rgb=rgb([(s+b)/2 for s,b in zip(mix('multiply'),B)]),isolated=True))
# SVG graphic groups share the same native PDF modes; image roots isolate.
import urllib.parse
rawsvg=lambda body,style='':'<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40" viewBox="0 0 80 40" style="'+style+'">'+body+'</svg>'
svg=lambda body,style='':'<div class=wrap>'+rawsvg(body,style)+'</div>'
back='<rect width="80" height="40" fill="rgb(64,128,192)"/>'
rect=lambda style='':'<rect width="80" height="40" fill="rgb(192,96,32)" style="'+style+'"/>'
for i,m in enumerate(modes):scenes.append(dict(name='SVG '+m,mode=i,svg=True,html=svg(back+rect('mix-blend-mode:'+m)),rgb=rgb(mix(m)),isolated=m!='normal'))
for name,body,style,want in [
 ('inline backdrop',rect('mix-blend-mode:multiply'),'',mix('multiply')),
 ('g two dimensional transform','<g transform="translate(0)">'+rect('mix-blend-mode:multiply')+'</g>','',mix('multiply')),
 ('root two dimensional transform',rect('mix-blend-mode:multiply'),'transform:translateX(0)',S),
 ('isolated g','<g style="isolation:isolate">'+rect('mix-blend-mode:multiply')+'</g>','',S),
 ('isolated root',rect('mix-blend-mode:multiply'),'isolation:isolate',S),
 ('opacity isolates g','<g opacity=".5">'+rect('mix-blend-mode:multiply')+'</g>','',[(s+b)/2 for s,b in zip(S,B)]),
 ('root blend applied once',rect(),'mix-blend-mode:multiply',mix('multiply')),
 ('use blend','<defs><symbol id="shape" viewBox="0 0 80 40">'+rect()+'</symbol></defs><use href="#shape" width="80" height="40" style="mix-blend-mode:multiply"/>','',mix('multiply'))]:
 scenes.append(dict(name='SVG '+name,mode=1,svg=True,html='<div class=backdrop></div>'+svg(body,style),rgb=rgb(want),isolated=True))
for name,body,want in [('external transparent root',rect('mix-blend-mode:multiply'),S),('external internal backdrop',back+rect('mix-blend-mode:multiply'),mix('multiply'))]:
 asset=rawsvg(body)
 url='data:image/svg+xml,'+urllib.parse.quote(asset,safe='')
 scenes.append(dict(name='SVG '+name,mode=1,svg=True,html='<div class=backdrop></div><div class=wrap><img width=80 height=40 src="'+url+'"></div>',rgb=rgb(want),isolated=True))
scenes.append(dict(name='SVG blend and opacity applied once',mode=1,svg=True,html=svg(back+'<g style="mix-blend-mode:multiply;opacity:.5"><rect width="60" height="40" fill="rgb(192,96,32)"/><rect x="20" width="60" height="40" fill="rgb(192,96,32)"/></g>'),rgb=rgb([(s+b)/2 for s,b in zip(mix('multiply'),B)]),isolated=True))
style='@font-face{font-family:A;src:url(../fonts/LiberationSansBold.ttf)}@page{size:200px 120px;margin:0}html,body{margin:0;font:12px A}.sheet{position:relative;width:200px;height:120px;overflow:hidden;break-after:page}.backdrop,.wrap{position:absolute;left:20px;top:20px;width:80px;height:40px}.backdrop{background:rgb(64,128,192)}.source{width:80px;height:40px;background:rgb(192,96,32)}p{position:absolute;left:20px;top:80px;margin:0}'
if __name__=='__main__':
 assert root.exists();out.mkdir(exist_ok=True)
 (out/'cases.json').write_text(json.dumps(scenes,indent=2)+'\n')
 for i,s in enumerate(scenes):(out/f'case-{i:02d}.html').write_text('<!doctype html><html lang=en><meta charset=utf-8><style>'+style+'</style><body><section class=sheet>'+s['html']+'<p>Blend</p></section></body></html>')
 (out/'values.html').write_text('<!doctype html><html lang=en><meta charset=utf-8><style>'+style+'</style><body>'+''.join('<section class=sheet id=p'+str(i)+'>'+s['html']+'<p>Blend</p></section>' for i,s in enumerate(scenes))+'</body></html>')
 print(len(scenes),[(s['name'],s['rgb']) for s in scenes])
