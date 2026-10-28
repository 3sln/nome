from pathlib import Path
import json,math,base64
root=Path(__file__).resolve().parents[2]/'test/acceptance';out=root/'filterinput';out.mkdir(exist_ok=True)
scenes=[];base=(200,80,40)
def add(name,css,rgb,markup=None,point=(40,20),tol=2):
 scenes.append(dict(name=name,css=css,rgb=list(rgb),html=markup or '<div style="width:80px;height:40px;background:rgb(200,80,40);filter:'+css+'"></div>',point=list(point),tolerance=tol))
clamp=lambda v:max(0,min(255,v))
weights=(.2126,.7152,.0722)
def gray(v,a):
 y=sum(c*w for c,w in zip(v,weights));return [clamp(c*(1-a)+a*y) for c in v]
def sepia(v,a):
 mat=((.393,.769,.189),(.349,.686,.168),(.272,.534,.131));return [clamp((1-a)*v[i]+a*sum(c*m for c,m in zip(v,row))) for i,row in enumerate(mat)]
def saturate(v,a):return gray(v,1-a)
def hue(v,deg):
 c=math.cos(math.radians(deg));s=math.sin(math.radians(deg));r,g,b=v
 return [clamp((.213+.787*c-.213*s)*r+(.715-.715*c-.715*s)*g+(.072-.072*c+.928*s)*b),clamp((.213-.213*c+.143*s)*r+(.715+.285*c+.140*s)*g+(.072-.072*c-.283*s)*b),clamp((.213-.213*c-.787*s)*r+(.715-.715*c+.715*s)*g+(.072+.928*c+.072*s)*b)]
for name,fn,values in [('grayscale',gray,[0,.5,1,2]),('sepia',sepia,[0,.5,1,2]),('saturate',saturate,[0,.5,1,2]),('invert',lambda v,a:[clamp(c*(1-min(a,1))+min(a,1)*(255-c)) for c in v],[0,.5,1,2]),('brightness',lambda v,a:[clamp(c*a) for c in v],[0,.5,1,2]),('contrast',lambda v,a:[clamp((c-127.5)*a+127.5) for c in v],[0,.5,1,2])]:
 for a in values:
  for svg in [False,True]:
   css=f'{name}({a})';rgb=fn(base,min(a,1) if name in ['grayscale','sepia'] else a);markup=None
   if svg:markup='<svg width="80" height="40" style="display:block"><rect width="80" height="40" fill="rgb(200,80,40)" style="filter:'+css+'"/></svg>'
   add(('SVG ' if svg else 'HTML ')+css,css,[round(c) for c in rgb],markup)
for deg in [0,90,180,-90,450]:
 css=f'hue-rotate({deg}deg)';add(css,css,[round(c) for c in hue(base,deg)])
for a in [0,.5,1,2]:
 css=f'opacity({a})';add(css,css,[round(c*min(a,1)+255*(1-min(a,1))) for c in base])
add('per-function clamping','brightness(2) brightness(.5)',[128,80,40])
add('gradient clamps between functions','brightness(2) brightness(.5)',[120,70,120],'<div style="width:80px;height:40px;background:linear-gradient(to right,rgb(200,80,40),rgb(40,60,200));filter:brightness(2) brightness(.5)"></div>')
add('opaque and translucent composite','brightness(2)',[255,255,255],'<div style="width:80px;height:40px;background:white;filter:brightness(2)"><div style="width:40px;height:40px;background:rgba(0,0,0,.5)"></div></div>',point=(20,20))
add('two translucent colors composite','brightness(2)',[191,64,255],'<div style="position:relative;width:80px;height:40px;filter:brightness(2)"><div style="position:absolute;width:80px;height:40px;background:rgba(255,0,0,.5)"></div><div style="position:absolute;width:80px;height:40px;background:rgba(0,0,255,.5)"></div></div>')
add('zero drop shadow alpha','drop-shadow(20px 20px black)',[0,0,0],point=(90,50))
add('drop shadow retains source','drop-shadow(20px 20px black)',base)
add('opacity before shadow','opacity(.5) drop-shadow(20px 20px black)',[128,128,128],point=(90,50))
add('opacity after shadow','drop-shadow(20px 20px black) opacity(.5)',[128,128,128],point=(90,50))
# Bitmap samples remain compressed and native; tint transforms carry the RGB work.
import struct,zlib,subprocess,tempfile
def png(path,rgba):
 def chunk(tag,payload):return struct.pack('>I',len(payload))+tag+payload+struct.pack('>I',zlib.crc32(tag+payload)&0xffffffff)
 path.write_bytes(b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>IIBBBBB',2,1,8,6,0,0,0))+chunk(b'IDAT',zlib.compress(b'\0'+bytes(rgba)))+chunk(b'IEND',b''))
png(out/'colors.png',[200,80,40,255,40,60,200,255]);png(out/'holes.png',[0,0,0,0,200,80,40,255])
for css,rgb in [('grayscale(1)',[103]*3),('sepia(1)',[148,131,102]),('saturate(0)',[103]*3),('hue-rotate(90deg)',[40,131,5]),('invert(1)',[55,175,215]),('brightness(2)',[255,160,80]),('contrast(2)',[255,32,0])]:
 add('native PNG '+css,css,rgb,'<img src="/filterinput/colors.png" style="display:block;width:80px;height:40px;image-rendering:pixelated;filter:'+css+'">',point=(20,20));scenes[-1]['authored_bitmap']=True
add('PNG alpha shadow hole','drop-shadow(20px 20px black)',[255]*3,'<img src="/filterinput/holes.png" style="display:block;width:80px;height:40px;image-rendering:pixelated;filter:drop-shadow(20px 20px black)">',point=(30,50));scenes[-1]['authored_bitmap']=True
add('PNG alpha shadow ink','drop-shadow(20px 20px black)',[0]*3,'<img src="/filterinput/holes.png" style="display:block;width:80px;height:40px;image-rendering:pixelated;filter:drop-shadow(20px 20px black)">',point=(90,50));scenes[-1]['authored_bitmap']=True
for css,rgb in [('opacity(.5) drop-shadow(20px 20px black)',[164,104,84]),('drop-shadow(20px 20px black) opacity(.5)',[228,168,148])]:add('overlap '+css,css,rgb,point=(40,30))
add('bounded blurred shadow','drop-shadow(20px 0 4px blue)',[0,0,255],point=(84,20));scenes[-1]['raster']=True;scenes[-1]['native_foreground']=True
add('native inline glyph','grayscale(1)',[103]*3,'<span style="font:40px/40px Acceptance;color:rgb(200,80,40);filter:grayscale(1)">H</span>',point=(4,18));scenes[-1]['words']=['H','F']
add('native SVG glyph','grayscale(1)',[103]*3,'<svg width="80" height="40" style="display:block"><text x="0" y="32" style="font:40px Acceptance;fill:rgb(200,80,40);filter:grayscale(1)">H</text></svg>',point=(4,18));scenes[-1]['words']=['H','F']
add('transparent glyph casts no shadow','drop-shadow(60px 0 4px blue)',[255]*3,'<span style="display:inline-block;font:40px/40px Acceptance;color:rgba(200,80,40,0);filter:drop-shadow(60px 0 4px blue)">H</span>',point=(64,18));scenes[-1]['words']=['H','F'];scenes[-1]['raster']=True
for positioned in ['absolute','fixed']:
 for css,point in [('brightness(1)',(45,35)),('none',(15,15))]:
  add(positioned+' filter containing block '+css,css,[255,0,0],'<div style="margin:20px 0 0 30px;width:100px;height:80px;filter:'+css+'"><div style="position:'+positioned+';left:10px;top:10px;width:20px;height:20px;background:red"></div></div>',point=point)
add('document root filter exception','brightness(1)',[255,0,0],'<div style="position:fixed;left:10px;top:10px;width:20px;height:20px;background:red"></div>',point=(15,15));scenes[-1]['root_style']='margin:30px;filter:brightness(1)'
add('SVG opacity','opacity(.5)',[228,168,148],'<svg width="80" height="40" style="display:block"><rect width="80" height="40" fill="rgb(200,80,40)" style="filter:opacity(.5)"/></svg>')
add('SVG native shadow','drop-shadow(20px 20px black)',[0]*3,'<svg width="160" height="100" style="display:block"><rect width="80" height="40" fill="rgb(200,80,40)" style="filter:drop-shadow(20px 20px black)"/></svg>',point=(90,50))
png(out/'solid.png',[200,80,40,255,200,80,40,255])
if not (out/'solid.jpg').exists():subprocess.run(['/usr/bin/sips','-s','format','jpeg',out/'solid.png','--out',out/'solid.jpg'],check=True,stdout=subprocess.DEVNULL)
add('native JPEG grayscale','grayscale(1)',[103]*3,'<img src="/filterinput/solid.jpg" style="display:block;width:80px;height:40px;filter:grayscale(1)">',point=(20,20));scenes[-1]['authored_bitmap']=True
for x in [96,100,104]:
 value=round(255*(1-.5*(1+math.erf((100-(x+1/6))/(4*math.sqrt(2))))))
 add('Gaussian shadow profile '+str(x),'drop-shadow(20px 0 4px blue)',[value,value,255],point=(x,20),tol=13);scenes[-1]['raster']=True;scenes[-1]['native_foreground']=True;scenes[-1]['dpi']=288
add('SVG root filter once','brightness(.5)',[100,40,20],'<svg width=80 height=40 style="display:block;filter:brightness(.5)"><rect width=80 height=40 fill="rgb(200,80,40)"/></svg>')
for kind in ['radial','conic']:
 add(kind+' gradient matrix','grayscale(1)',[103]*3,'<div style="width:80px;height:40px;background:'+kind+'-gradient(rgb(200,80,40),rgb(200,80,40));filter:grayscale(1)"></div>')
add('sampled composite retains selectable text','brightness(2)',[255]*3,'<div style="position:relative;width:80px;height:40px;background:white;filter:brightness(2)"><div style="width:40px;height:40px;background:rgba(0,0,0,.5)"></div><span style="position:absolute;left:45px;top:0;font:32px/40px Acceptance">H</span></div>',point=(20,20));scenes[-1]['raster']=True;scenes[-1]['words']=['H','F']
add('sampled SVG retains selectable text','brightness(2)',[128]*3,'<svg width=80 height=40 style="display:block;filter:brightness(2)"><rect width=80 height=40 fill="white"/><rect width=40 height=40 fill=black opacity=".75"/><text x=45 y=30 style="font:32px Acceptance">H</text></svg>',point=(20,20));scenes[-1]['raster']=True;scenes[-1]['words']=['H','F']
chain=' '.join(['brightness(.99)']*16)
add('long matrix chain',chain,[round(v*.99**16) for v in base])
add('long gradient chain',chain,[round(v*.99**16) for v in [120,70,120]],'<div style="width:80px;height:40px;background:linear-gradient(to right,rgb(200,80,40),rgb(40,60,200));filter:'+chain+'"></div>')
for i,c in enumerate(scenes):
 c.setdefault('raster',i in [59,60]);c.setdefault('authored_bitmap',False);c.setdefault('words',['F'])
for c in scenes:
 for asset,mime in [('colors.png','image/png'),('holes.png','image/png'),('solid.jpg','image/jpeg')]:
  c['html']=c['html'].replace('/filterinput/'+asset,'data:'+mime+';base64,'+base64.b64encode((out/asset).read_bytes()).decode())
style='@font-face{font-family:Acceptance;src:url(../fonts/LiberationSansBold.ttf)}@page{size:240px 180px;margin:0}html,body{margin:0;font:12px Acceptance}'
for c in scenes:c['html']=c['html'].replace('<rect ','<rect id=probe ',1) if '<rect ' in c['html'] else c['html'].replace('<div ','<div id=probe ',1)
for i,c in enumerate(scenes):(out/f'case-{i:02d}.html').write_text('<!doctype html><html lang=en'+(' style="'+c['root_style']+'"' if 'root_style' in c else '')+'><style>'+style+'</style><body><span style="position:absolute;left:210px;top:150px">F</span>'+c['html']+'</body></html>')
(out/'cases.json').write_text(json.dumps(scenes,indent=2)+'\n');print(len(scenes),'independent filter scenes')
