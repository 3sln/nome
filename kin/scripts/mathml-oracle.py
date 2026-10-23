#!/usr/bin/env python3
"""Independent Slice 10 oracle: FontTools/HarfBuzz + Core row arithmetic.
Only the fixed inline report's one token row is admitted. Never imports kin,
never reads nome output; transforms only Chrome's oracle, not nome's source.
Regeneration requires FontTools 4.55.3 and hb-shape.
"""
import hashlib,json,re,subprocess
from pathlib import Path
from xml.sax.saxutils import escape
ROOT=Path(__file__).resolve().parents[2]
def generate():
    import fontTools
    from fontTools.ttLib import TTFont
    assert fontTools.__version__=='4.55.3'
    source=ROOT/'test/acceptance/report-math-inline.html';font=ROOT/'test/fonts/STIXTwoMath-Regular.ttf'
    html=source.read_text();match=re.search(r'<math\b[^>]*>(.*?)</math>',html)
    assert match and len(re.findall(r'<math\b',html))==1
    tokens=re.findall(r'<(mi|mn|mo)>([^<]+)</\1>',match[1]);assert tokens==[('mi','x'),('mo','+'),('mi','y'),('mo','='),('mn','12')]
    assert hashlib.sha256(font.read_bytes()).hexdigest()=='49b22767985171bce579307b21d98f4d35012fa39e316acc4ffcab8644dfb69b'
    f=TTFont(font);em=f['head'].unitsPerEm
    math_css=re.search(r'math\s*\{([^}]+)\}',html).group(1)
    pixels=int(re.search(r'font-size:\s*(\d+)px',math_css).group(1));size=pixels*64
    ital=f['MATH'].table.MathGlyphInfo.MathItalicsCorrectionInfo
    corrections={g:v.Value for g,v in zip(ital.Coverage.glyphs,ital.ItalicsCorrection)}
    def rounded(n,d):return (n+d//2)//d if n>=0 else -((-n+d//2)//d)
    def css(lu):return format(lu/64,'.6f').rstrip('0').rstrip('.')
    operators=json.loads((ROOT/'test/math/operators.json').read_text())['rows']
    pen=previous=ascent=descent=0;parts=[];proof=[]
    for tag,text in tokens:
        rendered={'x':'𝑥','y':'𝑦'}.get(text,text) if tag=='mi' else text
        shaped=json.loads(subprocess.check_output(['hb-shape',str(font),rendered,'--script=latn','--no-glyph-names','--output-format=json'],text=True))
        ic=rounded(corrections.get(f.getGlyphName(shaped[0]['g']),0)*size,em) if len(shaped)==1 else 0
        slanted=tag!='mo' and ic!=0
        if not slanted:pen+=previous
        left=right=0
        if tag=='mo':
            row=next(r for r in operators if r[:3]==[ord(text),0,0]);left=rounded(size*row[3],18);right=rounded(size*row[4],18)
        pen+=left;x=pen;advance=0
        for g in shaped:
            outline=f['glyf'][f.getGlyphName(g['g'])]
            ascent=max(ascent,rounded((outline.yMax+g['dy'])*size,em))
            descent=max(descent,rounded((-outline.yMin-g['dy'])*size,em))
            advance+=rounded(g['ax']*size,em)
        parts.append((rendered,x));pen+=advance+right;previous=ic if slanted else 0
        proof.append({'token':tag,'source':text,'rendered':rendered,'glyphs':shaped,'x_lu':x,'advance_lu':advance,'italic_lu':ic,'lspace_lu':left,'rspace_lu':right})
    width=pen+previous;height=ascent+descent
    svg=f'<svg xmlns="http://www.w3.org/2000/svg" width="{css(width)}" height="{css(height)}" style="vertical-align:-{css(descent)}px;overflow:visible;font-family:AcceptanceMath;font-size:{pixels}px">'
    svg+=''.join(f'<text x="{css(x)}" y="{css(ascent)}">{escape(text)}</text>' for text,x in parts)+'</svg>'
    normalized=html[:match.start()]+svg+html[match.end():]
    normalized=normalized.replace('url(fonts/','url(../fonts/').replace('url(assets/','url(../assets/')
    return normalized,{'fonttools':fontTools.__version__,'harfbuzz':subprocess.check_output(['hb-shape','--version'],text=True).splitlines()[0],
                       'operator_data_sha256':hashlib.sha256((ROOT/'test/math/operators.json').read_bytes()).hexdigest(),'font_sha256':hashlib.sha256(font.read_bytes()).hexdigest(),'width_lu':width,'ascent_lu':ascent,'descent_lu':descent,'tokens':proof}
if __name__=='__main__':
    normalized,proof=generate();(ROOT/'test/acceptance/manual/report-math-inline.html').write_text(normalized)
    print(json.dumps(proof,indent=2,ensure_ascii=False))
