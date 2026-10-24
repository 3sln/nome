#!/usr/bin/env python3
"""Independent HB + per-glyph LayoutUnit expectations for CSS Fonts controls.
Usage: fontfeature-cases.py FONT_DIRECTORY OUTPUT_JSON (HB14.3.1 used).
"""
from pathlib import Path
import subprocess,json,hashlib,sys
w=Path(sys.argv[1]);output=Path(sys.argv[2]);rows=[]
def case(name,css,text,features='',font='InvoiceSerif.ttf',synthesis=0,shaped=None,shift=0):
 size=1024
 if synthesis&1:size=768
 if synthesis&2:size=round(size*2/3)
 glyphs=json.loads(subprocess.check_output(['hb-shape',str(w/font),shaped or text,'--features='+features,'--no-glyph-names','--output-format=json'],text=True))
 data=(w/font).read_bytes()
 upem=next(int.from_bytes(data[int.from_bytes(data[a+8:a+12],'big')+18:int.from_bytes(data[a+8:a+12],'big')+20],'big') for a in range(12,12+16*int.from_bytes(data[4:6],'big'),16) if data[a:a+4]==b'head')
 def lu(v):return (v*size+upem//2)//upem
 x=0;expected=[]
 for g in glyphs:
  expected.append([g['g'],size,x+lu(g['dx']),shift-lu(g['dy'])]);x+=lu(g['ax'])
 rows.append(dict(name=name,css=css,text=text,features=features,font=font,synthesis=synthesis,shaped=shaped or text,shift=shift,expected=expected,advance=x,hb=glyphs,upem=upem))
case('proportional control','','1188')
for css,feat in [('tabular-nums','pnum=0,tnum=1'),('proportional-nums','tnum=0,pnum=1'),('lining-nums','onum=0,lnum=1'),('oldstyle-nums','lnum=0,onum=1'),('oldstyle-nums tabular-nums','lnum=0,onum=1,pnum=0,tnum=1')]:case(css,'font-variant-numeric:'+css,'1188',feat)
for val,feat in [('"tnum"','tnum=1'),('"tnum" off','tnum=0'),('"tnum" 0, "tnum" on','tnum=1'),('"tnum" on, "tnum" off','tnum=0'),('"\\74 num" on','tnum=1'),('"TNUM" on','TNUM=1'),('"zzzz" 99999999999999999999','zzzz=65536')]:case('low '+val,'font-feature-settings:'+val,'1188',feat)
case('low overrides variant','font-variant-numeric:tabular-nums;font-feature-settings:"tnum" off','1188','pnum=0,tnum=0')
case('native small caps','font-variant-caps:small-caps','abc','smcp=1,c2sc=0')
case('native all small caps','font-variant-caps:all-small-caps','ABCabc','smcp=1,c2sc=1')
case('native petite fallback','font-variant-caps:petite-caps','abc','smcp=1,c2sc=0')
case('native caps disabled low','font-variant-caps:small-caps;font-feature-settings:"smcp" off','abc','smcp=0,c2sc=0')
case('low raw small caps','font-feature-settings:"smcp", "c2sc"','ABCabc','smcp=1,c2sc=1')
for text,css,feat in [('fi','font-variant-ligatures:no-common-ligatures','liga=0,clig=0'),('st','font-variant-ligatures:discretionary-ligatures','dlig=1'),('ct','font-variant-ligatures:historical-ligatures','hlig=1'),('ab','font-variant-ligatures:no-contextual','calt=0'),('fi','font-variant-ligatures:none','liga=0,clig=0,dlig=0,hlig=0,calt=0'),('ab','font-variant-ligatures:none','liga=0,clig=0,dlig=0,hlig=0,calt=0'),('fi','font-feature-settings:"liga" off','liga=0'),('st','font-feature-settings:"dlig" on','dlig=1'),('ab','font-feature-settings:"calt" off','calt=0'),('Q','font-feature-settings:"salt" 2','salt=2'),('Q','font-feature-settings:"salt" 3','salt=3'),('AV','font-kerning:none','kern=0'),('AV','font-kerning:normal','kern=1'),('AV','font-kerning:none;font-feature-settings:"kern" on','kern=1')]:case(css,css,text,feat,'FeatureControls.ttf')
case('native sub','font-variant-position:sub','2','subs=1,sups=0','FeatureControls.ttf')
case('native super','font-variant-position:super','2','sups=1,subs=0','FeatureControls.ttf')
case('synth whole mixed sub','font-variant-position:sub','2Q','subs=0,sups=0','FeatureControls.ttf',2,shift=205)
case('synth whole mixed super','font-variant-position:super','2Q','subs=0,sups=0','FeatureControls.ttf',2,shift=-341)
case('synth missing sub','font-variant-position:sub','Q','','FeatureControls.ttf',2,shift=205)
case('synth small cap lowercase','font-variant-caps:small-caps','abc','','FeatureControls.ttf',1,shaped='ABC')
case('synth all small caps','font-variant-caps:all-small-caps','ABC','','FeatureControls.ttf',1)
case('synth cap low does not disable fallback','font-variant-caps:small-caps;font-feature-settings:"smcp" off','abc','smcp=0','FeatureControls.ttf',1,shaped='ABC')
case('required ligature survives none','font-variant-ligatures:none','qu','liga=0,clig=0,dlig=0,hlig=0,calt=0','FeatureControls.ttf')
case('numeric shorthand','font-variant:tabular-nums lining-nums','1188','tnum=1,pnum=0,lnum=1,onum=0')
case('caps shorthand','font-variant:small-caps','abc','smcp=1,c2sc=0')
case('legacy font shorthand caps','font:small-caps 16px/32px F','abc','smcp=1,c2sc=0')
case('ligatures shorthand none','font-variant:none','fi','liga=0,clig=0,dlig=0,hlig=0,calt=0','FeatureControls.ttf')
case('position shorthand','font-variant:super','2','sups=1,subs=0','FeatureControls.ttf')
case('shorthand resets unmentioned variants','font-variant-numeric:tabular-nums;font-variant:none','1188','liga=0,clig=0,dlig=0,hlig=0,calt=0')
for css,feat in [('diagonal-fractions','afrc=0,frac=1'),('stacked-fractions','frac=0,afrc=1'),('ordinal','ordn=1'),('slashed-zero','zero=1')]:case(css,'font-variant-numeric:'+css,'1/20',feat)
for css,feat in [('all-petite-caps','pcap=0,c2pc=0,smcp=1,c2sc=1'),('titling-caps','titl=1')]:case(css,'font-variant-caps:'+css,'ABCabc',feat)
case('native invoice super','font-variant-position:super','a','sups=1,subs=0')
for css,feat in [('jis78','jp78=1'),('jis83','jp83=1'),('jis90','jp90=1'),('jis04','jp04=1'),('simplified','smpl=1'),('traditional','trad=1'),('full-width','fwid=1'),('proportional-width','pwid=1'),('ruby','ruby=1')]:case(css,'font-variant-east-asian:'+css,'日',feat,'FeatureControls.ttf')
case('historical forms','font-variant-alternates:historical-forms','A','hist=1','FeatureControls.ttf')
for css,feat in [('', 'kern=1'),('font-kerning:normal','kern=1'),('font-kerning:none','kern=0'),('font-kerning:none;font-feature-settings:"kern" on','kern=1')]:case('legacy '+(css or 'auto'),css,'AV',feat,'LegacyControls.ttf')
case('feature string continuation','font-feature-settings:"tn\\\num"','1188','tnum=1')
case('synthetic caps expand sharp s','font-variant-caps:small-caps','straße','','FeatureControls.ttf',1,shaped='STRASSE')
case('native ordinal letter','font-variant-numeric:ordinal','1a','ordn=1')
case('native stacked fraction','font-variant-numeric:stacked-fractions','1/2','afrc=1,frac=0','FeatureControls.ttf')
case('native petite caps','font-variant-caps:petite-caps','c','pcap=1,c2pc=0','FeatureControls.ttf')
case('native all petite caps','font-variant-caps:all-petite-caps','Cc','pcap=1,c2pc=1','FeatureControls.ttf')
case('native petite partial coverage is not synthesized','font-variant-caps:petite-caps','a','pcap=1,c2pc=0','FeatureControls.ttf')
case('native titling caps','font-variant-caps:titling-caps','C','titl=1','FeatureControls.ttf')
def segments(name,css,text,pieces,font='FeatureControls.ttf'):
 start=len(rows);x=0;expected=[];parts=[]
 for shaped,features,code,shift in pieces:
  case('segment',css,shaped,features,font,code,shift=shift)
  part=rows.pop();parts.append(part)
  for gid,size,gx,gy in part['expected']:expected.append([gid,size,x+gx,gy])
  x+=part['advance']
 rows.append(dict(name=name,css=css,text=text,font=font,segments=parts,expected=expected,advance=x))
segments('native small caps unicase fallback','font-variant-caps:unicase','Ab',[('a','smcp=1',0,0),('b','smcp=0',0,0)],'InvoiceSerif.ttf')
segments('synthetic unicase fallback','font-variant-caps:unicase','Ab',[('A','',1,0),('b','',0,0)])
segments('caseless glyphs keep their size','font-variant-caps:small-caps','a2X',[('A','',1,0),('2X','',0,0)])
segments('all small caps preserve caseless size','font-variant-caps:all-small-caps','Aa2',[('AA','',1,0),('2','',0,0)])
segments('caps and position synthesis compose','font-variant-caps:small-caps;font-variant-position:sub','ab2',[('AB','subs=0,sups=0',3,205),('2','subs=0,sups=0',2,205)])
case('legacy class normal','font-kerning:normal','AV','kern=1','LegacyClassControls.ttf')
case('legacy class none','font-kerning:none','AV','kern=0','LegacyClassControls.ttf')
case('Arabic required forms survive ligatures none','font-variant-ligatures:none','لا','liga=0,clig=0,dlig=0,hlig=0,calt=0','NotoSansArabicSubset.ttf')
case('Arabic low level required ligature toggle','font-feature-settings:"rlig" off','لا','rlig=0','NotoSansArabicSubset.ttf')
case('Arabic low level joining feature toggle','font-feature-settings:"init" off','بب','init=0','NotoSansArabicSubset.ttf')
case('synthetic caps keep combining cluster','font-variant-caps:small-caps','a\u0301','','LiberationSansBold.ttf',1,shaped='A\u0301')
case('math alternate value','font-feature-settings:"salt" calc(1 + 1)','Q','salt=2','FeatureControls.ttf')
case('math integer rounding','font-feature-settings:"salt" calc(0.5)','Q','salt=1','FeatureControls.ttf')
case('math negative clamps at computed value','font-feature-settings:"salt" calc(-1)','Q','salt=0','FeatureControls.ttf')
case('invalid dimensional math retains prior value','font-feature-settings:"salt" 2;font-feature-settings:"salt" calc(1px)','Q','salt=2','FeatureControls.ttf')
output.write_text(json.dumps(dict(harfbuzz=subprocess.check_output(['hb-shape','--version'],text=True).splitlines()[0],fonts={p.name:hashlib.sha256(p.read_bytes()).hexdigest() for p in [w/'InvoiceSerif.ttf',w/'FeatureControls.ttf',w/'LegacyControls.ttf',w/'LegacyClassControls.ttf',w/'NotoSansArabicSubset.ttf',w/'LiberationSansBold.ttf']},cases=rows),indent=2)+'\n')
print(len(rows),'independent shaping rows')
