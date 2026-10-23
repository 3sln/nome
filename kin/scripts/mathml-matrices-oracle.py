#!/usr/bin/env python3
"""Independent fixed-matrix oracle: STIX outlines, MATH constants and Core 3.5.
Reads only the authored report and pinned font; no kin or nome measurements.
"""
from fractions import Fraction
from pathlib import Path
from xml.etree import ElementTree as ET
import hashlib,json,re
ROOT=Path(__file__).resolve().parents[2]
def roundlu(x):
 x=Fraction(x);return (2*x.numerator+x.denominator)//(2*x.denominator) if x>=0 else -roundlu(-x)
def css(x):return format(x/64,'.6f').rstrip('0').rstrip('.') or '0'
def oracle():
 import fontTools
 from fontTools.ttLib import TTFont
 from fontTools.pens.svgPathPen import SVGPathPen
 assert fontTools.__version__=='4.55.3'
 path=ROOT/'test/fonts/STIXTwoMath-Regular.ttf';f=TTFont(path);em=f['head'].unitsPerEm;math=f['MATH'].table;size=40*64;cmap=f.getBestCmap()
 assert hashlib.sha256(path.read_bytes()).hexdigest()=='49b22767985171bce579307b21d98f4d35012fa39e316acc4ffcab8644dfb69b'
 def scale(v,s=size):return roundlu(Fraction(v*s,em))
 def constant(name):return scale(getattr(math.MathConstants,name).Value)
 def glyph(g,s,cp,x=0,y=0):
  o=f['glyf'][g];return {'w':scale(f['hmtx'][g][0],s),'a':scale(o.yMax,s),'d':-scale(o.yMin,s),'gs':[(g,s,x,y,cp)],'rs':[]}
 def shift(b,x,y):
  return [(g,s,gx+x,gy+y,cp) for g,s,gx,gy,cp in b['gs']],[(rx+x,ry+y,w,h) for rx,ry,w,h in b['rs']]
 def stretch(cp,target):
  g=cmap[ord(cp)];con=math.MathVariants.VertGlyphConstruction[math.MathVariants.VertGlyphCoverage.glyphs.index(g)]
  for v in con.MathGlyphVariantRecord:
   if scale(v.AdvanceMeasurement)>=target:return glyph(v.VariantGlyph,size,cp)
  ps=con.GlyphAssembly.PartRecords;minimum=math.MathVariants.MinConnectorOverlap
  ext=[p for p in ps if p.PartFlags&1];fixed=[p for p in ps if not p.PartFlags&1]
  # Core uses equal repetition and overlap. Keep exact fractions until the
  # font-unit target admission and the final LU origin rounding.
  design=(target*em+size-1)//size;growth=sum(p.FullAdvance-minimum for p in ext)
  repeat=max(0,-(-(design-sum(p.FullAdvance for p in fixed)+minimum*(len(fixed)-1))//growth))
  selected=[p for p in ps for _ in range(repeat if p.PartFlags&1 else 1)];total=sum(p.FullAdvance for p in selected)
  overlap=min([Fraction(total-design,len(selected)-1)]+[p.EndConnectorLength for p in selected[:-1]]+[p.StartConnectorLength for p in selected[1:]])
  span=scale(total-overlap*(len(selected)-1));at=Fraction(0);gs=[]
  for i,p in enumerate(selected):
   # The outline's lower edge coincides with the assembly's origin.
   g2=p.glyph;gs.append((g2,size,0,-scale(at)-scale(-f['glyf'][g2].yMin),cp if i==0 else ''))
   at+=p.FullAdvance-overlap
  return {'w':max(scale(f['hmtx'][p.glyph][0]) for p in ps),'a':span,'d':0,'gs':gs,'rs':[]}
 def generate(source,text_only=False):
  html=source.read_text();match=re.search(r'<math\b([^>]*)>(.*?)</math>',html,re.S);assert match
  root=ET.fromstring('<math'+match[1]+'>'+match[2]+'</math>')
  for e in root.iter():e.tag=e.tag.rsplit('}',1)[-1]
  row=root.find('mrow');table=row.find('mtable');assert len(row)==3 and row[0].text=='(' and row[2].text==')'
  cell_rows=[];proof=[]
  for tr in table:
   cells=[]
   for td in tr:
    frac=td.find('mfrac');assert frac is not None and len(td)==1 and len(frac)==2
    script=roundlu(Fraction(size*math.MathConstants.ScriptPercentScaleDown,100))
    num=glyph(cmap[ord(frac[0].text)],script,frac[0].text);den=glyph(cmap[ord(frac[1].text)],script,frac[1].text)
    rule=constant('FractionRuleThickness');axis=constant('AxisHeight')
    up=max(constant('FractionNumeratorShiftUp'),axis+(rule+1)//2+constant('FractionNumeratorGapMin')+num['d'])
    down=max(constant('FractionDenominatorShiftDown'),rule//2+constant('FractionDenominatorGapMin')+den['a']-axis)
    w=max(num['w'],den['w']);a=max(up+num['a'],den['a']-down,axis+(rule+1)//2);d=max(0,num['d']-up,den['d']+down,rule//2-axis)
    gs1,rs1=shift(num,64+(w-num['w'])//2,-up);gs2,rs2=shift(den,64+(w-den['w'])//2,down)
    px=roundlu(Fraction(size*4,10));py=roundlu(Fraction(f['OS/2'].sxHeight*size,em*2))
    b={'w':w+128+2*px,'a':a+py,'d':d+py,'gs':gs1+gs2,'rs':[(64,-axis-(rule+1)//2,w,rule)]}
    b['gs'],b['rs']=shift(b,px,0);cells.append(b)
   cell_rows.append(cells)
  widths=[max(r[c]['w'] for r in cell_rows) for c in range(3)];ascents=[max(b['a'] for b in r) for r in cell_rows];descents=[max(b['d'] for b in r) for r in cell_rows]
  height=sum(ascents)+sum(descents);a=height//2+constant('AxisHeight');d=height-a;tw=sum(widths);gs=[];rs=[];y=-a
  for nr,cells in enumerate(cell_rows):
   x=0
   for nc,b in enumerate(cells):
    gss,rss=shift(b,x+(widths[nc]-b['w'])//2,y+ascents[nr]);gs+=gss;rs+=rss;x+=widths[nc]
   y+=ascents[nr]+descents[nr]
  fence_target=2*max(a-constant('AxisHeight'),d+constant('AxisHeight'));fences=[stretch('(',fence_target),stretch(')',fence_target)];left,right=fences
  for b in fences:
   # Symmetric target already equals the axis-centered table's ink extents.
   delta=(b['a']-b['d']-2*constant('AxisHeight'))//2;b['gs'],b['rs']=shift(b,0,delta);b['a']-=delta;b['d']+=delta
  lgs,lrs=shift(left,0,0);gs=[(g,s,x+left['w'],y,cp) for g,s,x,y,cp in gs];rs=[(x+left['w'],y,w,h) for x,y,w,h in rs];rgs,rrs=shift(right,left['w']+tw,0)
  gs=lgs+gs+rgs;rs=lrs+rs+rrs;w=left['w']+tw+right['w'];a=max(a,left['a'],right['a']);d=max(d,left['d'],right['d']);parts=[]
  for g,s,x,y,cp in gs:
   if text_only:
    if cp:parts.append(f'<text x="{css(x)}" y="{css(y+a)}" font-size="{css(s)}">{cp}</text>')
   elif cp and cmap.get(ord(cp))==g:parts.append(f'<text x="{css(x)}" y="{css(y+a)}" font-size="{css(s)}">{cp}</text>')
   else:
    pen=SVGPathPen(f.getGlyphSet());f.getGlyphSet()[g].draw(pen);parts.append(f'<path transform="translate({css(x)} {css(y+a)}) scale({s/64/em} {-s/64/em})" d="{pen.getCommands()}"/>')
  parts += [f'<rect x="{css(x)}" y="{css(y+a)}" width="{css(ww)}" height="{css(h)}"/>' for x,y,ww,h in rs]
  # Keep the SVG viewport at the authored containing-block origin. Chrome
  # rounds the paint origin of a centered replaced SVG to whole CSS pixels;
  # the mathematical centering belongs inside the vector coordinate system.
  available=roundlu(Fraction(re.search(r'\.graphic\s*\{[^}]*width:\s*([0-9.]+)px',html).group(1))*64)
  center=(available-w)//2
  svg=f'<div style="line-height:0"><svg xmlns="http://www.w3.org/2000/svg" width="{css(available)}" height="{css(a+d)}" style="font-family:AcceptanceMath;overflow:visible"><g transform="translate({css(center)} 0)">'+''.join(parts)+'</g></svg></div>'
  html=html[:match.start()]+svg+html[match.end():]
  # Chrome rounds an ordinary 16px HTML text baseline to 15px. The fixture's
  # unhinted hhea ascent is 1854/2048*16 = 14.484375px. Place that text by
  # its independent font metric inside a vector viewport at the authored top.
  footer_font=ROOT/'test/fonts/LiberationSansBold.ttf';ff=TTFont(footer_font)
  footer_ascent=roundlu(Fraction(ff['hhea'].ascent*16*64,ff['head'].unitsPerEm))
  fm=re.search(r'<footer>(.*?)</footer>',html,re.S);assert fm
  footer=f'<footer><svg xmlns="http://www.w3.org/2000/svg" width="576" height="24" style="font-family:Acceptance"><text x="0" y="{css(footer_ascent)}" font-size="16">{fm[1]}</text></svg></footer>'
  html=html[:fm.start()]+footer+html[fm.end():]
  html=html.replace('url(fonts/','url(../fonts/').replace('url(assets/','url(../assets/')
  return html,{'fonttools':fontTools.__version__,'font_sha256':hashlib.sha256(path.read_bytes()).hexdigest(),'operator_data_sha256':hashlib.sha256((ROOT/'test/math/operators.json').read_bytes()).hexdigest(),'footer_font_sha256':hashlib.sha256(footer_font.read_bytes()).hexdigest(),'footer_ascent_lu':footer_ascent,'containing_width_lu':available,'center_lu':center,'width_lu':w,'ascent_lu':a,'descent_lu':d,'columns_lu':widths,'rows_ascent_lu':ascents,'rows_descent_lu':descents,'glyphs':gs,'rules':rs}
 return generate
