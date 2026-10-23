#!/usr/bin/env python3
"""Independent STIX/Core construction oracle. No kin imports or nome outputs.
FontTools supplies design metrics and HarfBuzz supplies token shaping. Geometry
uses exact fractions until its explicit LU boundaries, independently of kin.
Only the Slice 11 fixture vocabulary is admitted; assemblies belong to Slice 12.
"""
from dataclasses import dataclass,field
from fractions import Fraction
from pathlib import Path
from xml.etree import ElementTree as ET
from xml.sax.saxutils import escape
import hashlib,json,re,subprocess
ROOT=Path(__file__).resolve().parents[2]
def roundlu(x):
    x=Fraction(x);return (x.numerator*2+x.denominator)//(2*x.denominator) if x>=0 else -roundlu(-x)
def css(x):return format(x/64,'.6f').rstrip('0').rstrip('.') or '0'
@dataclass
class Box:
    w:int=0;a:int=0;d:int=0;ic:int=0;flags:int=0;anchor:int=0
    glyphs:list=field(default_factory=list);rules:list=field(default_factory=list)
    def moved(self,x,y):
        return [(g,s,gx+x,gy+y,cp) for g,s,gx,gy,cp in self.glyphs],[(rx+x,ry+y,w,h) for rx,ry,w,h in self.rules]
def oracle():
    import fontTools
    from fontTools.ttLib import TTFont
    assert fontTools.__version__=='4.55.3'
    path=ROOT/'test/fonts/STIXTwoMath-Regular.ttf';f=TTFont(path);em=f['head'].unitsPerEm;mt=f['MATH'].table
    assert hashlib.sha256(path.read_bytes()).hexdigest()=='49b22767985171bce579307b21d98f4d35012fa39e316acc4ffcab8644dfb69b'
    cmap=f.getBestCmap();info=mt.MathGlyphInfo
    ital=dict(zip(info.MathItalicsCorrectionInfo.Coverage.glyphs,[v.Value for v in info.MathItalicsCorrectionInfo.ItalicsCorrection]))
    anchors=dict(zip(info.MathTopAccentAttachment.TopAccentCoverage.glyphs,[v.Value for v in info.MathTopAccentAttachment.TopAccentAttachment]))
    dictionary=json.loads((ROOT/'test/math/operators.json').read_text())['rows']
    def scale(v,size):return roundlu(Fraction(v*size,em))
    def constant(name,size):
        value=getattr(mt.MathConstants,name);return scale(getattr(value,'Value',value),size)
    def variant(g,size,target,horizontal=False):
        outline=f['glyf'][g];extent=f['hmtx'][g][0] if horizontal else outline.yMax-outline.yMin
        if scale(extent,size)>=target:return g
        cov=mt.MathVariants.HorizGlyphCoverage if horizontal else mt.MathVariants.VertGlyphCoverage
        records=mt.MathVariants.HorizGlyphConstruction if horizontal else mt.MathVariants.VertGlyphConstruction
        if g not in cov.glyphs:return g
        selected=g
        for v in records[cov.glyphs.index(g)].MathGlyphVariantRecord:
            selected=v.VariantGlyph
            if scale(v.AdvanceMeasurement,size)>=target:break
        return selected
    def append(b,child,x,y):
        gs,rs=child.moved(x,y);b.glyphs+=gs;b.rules+=rs
    def token(e,size,depth,display,pos,count):
        tag=e.tag;text=''.join(e.itertext()).strip();rendered=text
        if tag=='mi' and len(text)==1 and e.get('mathvariant')!='normal':
            if 'a'<=text<='z':rendered=chr(0x1d44e+ord(text)-97) if text!='h' else 'ℎ'
        shaped=json.loads(subprocess.check_output(['hb-shape',str(path),rendered,'--script=latn','--no-glyph-names','--output-format=json'],text=True))
        left=right=flags=0
        if tag=='mo' and len(rendered)==1:
            form=1 if pos==0 and count>1 else 2 if pos==count-1 and count>1 else 0
            rows=[r for r in dictionary if r[:2]==[ord(rendered),0]]
            op=next((r for k in [form,0,2,1] for r in rows if r[2]==k),[0,0,0,5,5,0,0]);flags=op[5]|64
            if depth==0:left,right=[roundlu(Fraction(size*v,18)) for v in op[3:5]]
        b=Box(w=left,flags=flags)
        for sh in shaped:
            g=f.getGlyphName(sh['g']);y=-scale(sh['dy'],size);adv=scale(sh['ax'],size)
            if display and flags&4 and len(rendered)==1:
                g=variant(g,size,constant('DisplayOperatorMinHeight',size))
                o=f['glyf'][g];y=(scale(o.yMax,size)+scale(o.yMin,size))//2-constant('AxisHeight',size);adv=scale(f['hmtx'][g][0],size)
            o=f['glyf'][g];gx=b.w+scale(sh['dx'],size)
            top=scale(o.yMax,size)-y;bottom=-scale(o.yMin,size)+y
            b.a=max(b.a,top) if b.glyphs else top;b.d=max(b.d,bottom) if b.glyphs else bottom
            b.glyphs.append((g,size,gx,y,rendered[sh['cl']]))
            b.ic=scale(ital.get(g,0),size);b.w+=adv
            b.anchor=gx+scale(anchors.get(g,Fraction(f['hmtx'][g][0],2)),size)
        b.w+=right
        # Spacing belongs to the outer row, separated from the content box.
        return b,left,right
    def childsize(size,depth,inc):
        def ratio(d):return Fraction(1) if d==0 else Fraction(70,100) if d==1 else Fraction(55,100)*Fraction(71,100)**(d-2)
        return roundlu(size*ratio(depth+inc)/ratio(depth))
    def layout(e,size,depth=0,display=True,cramped=False,pos=0,count=1):
        tag=e.tag;children=list(e)
        if tag in ('mi','mn','mo','mtext'):return token(e,size,depth,display,pos,count)
        b=Box();left=right=0
        if tag in ('math','mrow','msqrt'):
            previous=0
            for i,c in enumerate(children):
                cb,cl,cr=layout(c,size,depth,display,cramped or tag=='msqrt',i,len(children))
                slanted=cb.ic and not cb.flags&64
                if not slanted:b.w+=previous
                append(b,cb,b.w,0);b.w+=cb.w;b.a=max(b.a,cb.a);b.d=max(b.d,cb.d);previous=cb.ic if slanted else 0
            b.ic=previous;b.anchor=b.w//2
            if tag!='msqrt':return b,0,0
        elif tag=='mfrac':
            inc=0 if display else 1;cs=childsize(size,depth,inc)
            num,_,_=layout(children[0],cs,depth+inc,False,cramped)
            den,_,_=layout(children[1],cs,depth+inc,False,True)
            thick=constant('FractionRuleThickness',size);axis=constant('AxisHeight',size)
            ns='FractionNumeratorDisplayStyleShiftUp' if display else 'FractionNumeratorShiftUp';ds='FractionDenominatorDisplayStyleShiftDown' if display else 'FractionDenominatorShiftDown'
            ng='FractionNumDisplayStyleGapMin' if display else 'FractionNumeratorGapMin';dg='FractionDenomDisplayStyleGapMin' if display else 'FractionDenominatorGapMin'
            up=max(constant(ns,size),axis+(thick+1)//2+constant(ng,size)+num.d);down=max(constant(ds,size),thick//2+constant(dg,size)+den.a-axis)
            content=max(num.w+num.ic,den.w+den.ic)
            append(b,num,64+(content-num.w-num.ic)//2,-up);append(b,den,64+(content-den.w-den.ic)//2,down)
            b.w=content+128;b.a=max(num.a+up,den.a-down,axis+(thick+1)//2);b.d=max(0,num.d-up,den.d+down,thick//2-axis)
            b.rules.append((64,-axis-(thick+1)//2,content,thick));b.anchor=b.w//2
            return b,0,0
        elif tag in ('msub','msup','munderover','mover'):
            base,bl,br=layout(children[0],size,depth,display,cramped,pos,count)
            # Detach operator spaces so scripts/limits share the core operator.
            if base.flags&64:
                base.glyphs=[(g,s,x-bl,y,cp) for g,s,x,y,cp in base.glyphs];base.w-=bl+br;base.anchor-=bl;left,right=bl,br
            sub=sup=None
            if tag in ('msub','munderover'):sub=layout(children[1],childsize(size,depth,1),depth+1,False,True)[0]
            if tag in ('msup','mover','munderover'):
                acc=e.get('accent')=='true';sup=layout(children[-1],size if acc else childsize(size,depth,1),depth+1,False,cramped)[0]
            bx=sx=sy=tx=ty=0;b.w=base.w;b.a=base.a;b.d=base.d
            limits=tag in ('mover','munderover') and (display or not base.flags&8)
            if not limits:
                if sub:
                    sy=max(constant('SubscriptShiftDown',size),sub.a-constant('SubscriptTopMax',size),constant('SubscriptBaselineDropMin',size)+base.d)
                    sx=base.w-(base.ic if base.flags&4 else 0);b.w=max(b.w,sx+sub.w)
                if sup:
                    rise=max(constant('SuperscriptShiftUpCramped' if cramped else 'SuperscriptShiftUp',size),constant('SuperscriptBottomMin',size)+sup.d,base.a-constant('SuperscriptBaselineDropMax',size))
                    ty=-rise;tx=base.w+(0 if base.flags&4 else base.ic);b.w=max(b.w,tx+sup.w)
                b.w+=constant('SpaceAfterScript',size)
            else:
                correction=base.ic if base.flags&4 else 0;lo=0;hi=base.w
                if sub:
                    sx=(base.w-sub.w-correction)//2
                    sy=base.d+max(constant('LowerLimitBaselineDropMin',size),constant('LowerLimitGapMin',size)+sub.a)
                    lo=min(lo,sx);hi=max(hi,sx+sub.w)
                if sup:
                    # Stretch horizontal operator accents using real variants.
                    if len(sup.glyphs)==1 and sup.flags&1:
                        g,ss,xx,yy,cp=sup.glyphs[0];g=variant(g,ss,base.w,True);o=f['glyf'][g]
                        sup=Box(w=scale(f['hmtx'][g][0],ss),a=scale(o.yMax,ss),d=-scale(o.yMin,ss),ic=scale(ital.get(g,0),ss),flags=sup.flags,anchor=scale(anchors.get(g,Fraction(f['hmtx'][g][0],2)),ss),glyphs=[(g,ss,xx,yy,cp)])
                    tx=base.anchor-sup.anchor+correction//2
                    if base.flags&4:shift=max(constant('UpperLimitBaselineRiseMin',size),constant('UpperLimitGapMin',size)+sup.d);extra=0
                    else:shift=(max(0,constant('AccentBaseHeight',size)-base.a) if e.get('accent')=='true' else constant('OverbarVerticalGap',size))+sup.d;extra=constant('OverbarExtraAscender',size)
                    ty=-base.a-shift;lo=min(lo,tx);hi=max(hi,tx+sup.w);b.a=max(b.a,sup.a-ty+extra)
                bx=-lo;sx+=bx;tx+=bx;b.w=hi-lo
            append(b,base,bx,0)
            for cb,x,y in [(sub,sx,sy),(sup,tx,ty)]:
                if cb:append(b,cb,x,y);b.a=max(b.a,cb.a-y);b.d=max(b.d,cb.d+y)
            gs,rs=b.moved(left,0);b.glyphs=gs;b.rules=rs;b.w+=left+right;b.flags=base.flags;b.anchor=b.w//2
            return b,left,right
        else:raise ValueError('unadmitted oracle element '+tag)
        # Square root's anonymous row has just been laid out.
        b.w+=b.ic
        thick=constant('RadicalRuleThickness',size);extra=constant('RadicalExtraAscender',size);gap=constant('RadicalDisplayStyleVerticalGap' if display else 'RadicalVerticalGap',size)
        g=variant(cmap[0x221a],size,b.a+b.d+gap+thick);o=f['glyf'][g];ga=scale(o.yMax,size);gd=-scale(o.yMin,size);rw=scale(f['hmtx'][g][0],size)
        result=Box(w=rw+b.w,a=b.a+gap+thick+extra);result.d=max(b.d,ga+gd+extra-result.a)
        append(result,b,rw,0);result.glyphs.append((g,size,0,ga-result.a+extra,'√'));result.rules.append((rw,-result.a+extra,b.w,thick));result.anchor=result.w//2
        return result,0,0
    def generate(source,text_only=False):
        html=source.read_text();matches=list(re.finditer(r'<math\b([^>]*)>(.*?)</math>',html,re.S));offset=0;proof=[]
        for match in matches:
            root=ET.fromstring('<math'+match[1]+'>'+match[2]+'</math>')
            for el in root.iter():el.tag=el.tag.rsplit('}',1)[-1]
            size=52*64;b,_,_=layout(root,size,display=root.get('display')=='block')
            b.w+=b.ic
            # Glyph variants have no Unicode mapping: use independently derived
            # FontTools outlines for those glyphs only; original glyphs stay text.
            from fontTools.pens.svgPathPen import SVGPathPen
            parts=[]
            for g,s,x,y,cp in b.glyphs:
                if text_only or cmap.get(ord(cp))==g:parts.append(f'<text x="{css(x)}" y="{css(y+b.a)}" font-size="{css(s)}">{escape(cp)}</text>')
                else:
                    pen=SVGPathPen(f.getGlyphSet());f.getGlyphSet()[g].draw(pen)
                    parts.append(f'<path transform="translate({css(x)} {css(y+b.a)}) scale({s/64/em} {-s/64/em})" d="{pen.getCommands()}"/>')
            parts += [f'<rect x="{css(x)}" y="{css(y+b.a)}" width="{css(w)}" height="{css(h)}"/>' for x,y,w,h in b.rules]
            svg=f'<svg xmlns="http://www.w3.org/2000/svg" width="{css(b.w)}" height="{css(b.a+b.d)}" style="font-family:AcceptanceMath;overflow:visible;vertical-align:-{css(b.d)}px">'+''.join(parts)+'</svg>'
            # Block math's box starts at its containing block's top and centers.
            if root.get('display')=='block':svg='<div style="text-align:center;line-height:0">'+svg+'</div>'
            start,end=match.start()+offset,match.end()+offset;html=html[:start]+svg+html[end:];offset+=len(svg)-(match.end()-match.start())
            proof.append({'width_lu':b.w,'ascent_lu':b.a,'descent_lu':b.d,'glyphs':b.glyphs,'rules':b.rules})
        html=html.replace('url(fonts/','url(../fonts/').replace('url(assets/','url(../assets/')
        return html,{'fonttools':fontTools.__version__,'harfbuzz':subprocess.check_output(['hb-shape','--version'],text=True).splitlines()[0],
                     'font_sha256':hashlib.sha256(path.read_bytes()).hexdigest(),'operator_data_sha256':hashlib.sha256((ROOT/'test/math/operators.json').read_bytes()).hexdigest(),'formulas':proof}
    return generate
if __name__=='__main__':
    html,proof=oracle()(ROOT/'test/acceptance/report-math-formulas.html')
    (ROOT/'test/acceptance/manual/report-math-formulas.html').write_text(html)
    print(json.dumps(proof,indent=2,ensure_ascii=False))
