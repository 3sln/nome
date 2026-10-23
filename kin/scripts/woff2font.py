#!/usr/bin/env python3
"""Regenerate WOFF2 fixtures. Needs woff2_compress, fontTools and brotli.

Source fonts are bundled under OFL; see test/fonts and test/cff.
"""
from pathlib import Path
from fontTools.ttLib import TTFont,TTCollection
from fontTools.ttLib.woff2 import WOFF2FlavorData, WOFF2Reader, woff2KnownTags
import subprocess,hashlib,json,shutil
import tempfile, os
root=Path(__file__).resolve().parents[2]; out=root/'test/woff2';scratch=tempfile.TemporaryDirectory(prefix='nome-woff2-fixtures-');work=Path(scratch.name); rows=[]
os.chdir(root)
for name in ['SubsetLatin','LookupsLatin','JoinOrderArabic','NotoSansArabicSubset','LiberationSansBold','VerticalLatin','STIXTwoMath-Regular']:
 src=root/f'test/fonts/{name}.ttf';tmp=work/src.name;shutil.copyfile(src,tmp);subprocess.run(['woff2_compress',str(tmp)],check=True,stdout=subprocess.DEVNULL);dest=out/f'{name}.woff2';shutil.copyfile(tmp.with_suffix('.woff2'),dest);rows.append({'woff2':dest.name,'source':str(src.relative_to(root)),'sha256':hashlib.sha256(src.read_bytes()).hexdigest(),'encoder':'google woff2_compress 1.0.2'})
# Null transforms, and hmtx transform with raw glyf as well as transformed glyf.
for name,tables in [('SubsetLatin-null',()),('SubsetLatin-hmtx',('glyf','loca','hmtx')),('SubsetLatin-hmtx-raw',('hmtx',))]:
 src=root/'test/fonts/SubsetLatin.ttf';f=TTFont(src,recalcTimestamp=False);f.flavor='woff2';f.flavorData=WOFF2FlavorData(transformedTables=set(tables));f.save(out/f'{name}.woff2');rows.append({'woff2':name+'.woff2','source':str(src.relative_to(root)),'sha256':hashlib.sha256(src.read_bytes()).hexdigest(),'encoder':'fontTools '+__import__('fontTools').version,'transforms':list(tables)})
# CFF null transform.
src=root/'test/cff/SubsetLatinCFF.otf';f=TTFont(src,recalcTimestamp=False);f.flavor='woff2';f.save(out/'SubsetLatinCFF.woff2');rows.append({'woff2':'SubsetLatinCFF.woff2','source':str(src.relative_to(root)),'sha256':hashlib.sha256(src.read_bytes()).hexdigest(),'encoder':'fontTools'})
# The reference compressor supports collections.
c=TTCollection();c.fonts=[TTFont(root/'test/fonts/SubsetLatin.ttf',recalcTimestamp=False),TTFont(root/'test/fonts/LookupsLatin.ttf',recalcTimestamp=False)];c.save(work/'LatinCollection.ttc');subprocess.run(['woff2_compress',str(work/'LatinCollection.ttc')],check=True)
if (work/'LatinCollection.woff2').exists():shutil.copyfile(work/'LatinCollection.woff2',out/'LatinCollection.woff2')
# Derive version 2 from the identical version-1 collection directory.
b=bytearray((out/'LatinCollection.woff2').read_bytes());at=48
for _ in range(int.from_bytes(b[12:14],'big')):
 flags=b[at];at+=1;idx=flags&63
 if idx==63:tag=bytes(b[at:at+4]).decode('latin1');at+=4
 else:tag=woff2KnownTags[idx]
 while b[at]&128:at+=1
 at+=1
 transformed=(tag in ('glyf','loca') and flags>>6==0) or (tag not in ('glyf','loca') and flags>>6!=0)
 if transformed:
  while b[at]&128:at+=1
  at+=1
assert b[at:at+4]==b'\0\1\0\0'
b[at:at+4]=b'\0\2\0\0';(out/'LatinCollectionV2.woff2').write_bytes(b)
p=out
for name,tail in [('SubsetLatin-hmtx-flags1',True),('SubsetLatin-hmtx-flags3',False)]:
 f=TTFont('test/fonts/SubsetLatin.ttf',recalcTimestamp=False)
 for glyph in f.getGlyphOrder():
  advance,lsb=f['hmtx'][glyph];g=f['glyf'][glyph];f['hmtx'][glyph]=(advance,getattr(g,'xMin',0))
 if tail:
  glyph=f.getGlyphOrder()[-1];advance,lsb=f['hmtx'][glyph];f['hmtx'][glyph]=(advance,lsb+1)
 src=p/(name+'.ttf');f.save(src);f.close()
 f=TTFont(src,recalcTimestamp=False);f.flavor='woff2';f.flavorData=WOFF2FlavorData(transformedTables={'glyf','loca','hmtx'});f.save(p/(name+'.woff2'));f.close()
 r=WOFF2Reader(open(p/(name+'.woff2'),'rb'));print(name,r.transformBuffer.getvalue()[r.tables['hmtx'].offset])
 rows.append({'woff2':name+'.woff2','source':str(src.relative_to(root)),'sha256':hashlib.sha256(src.read_bytes()).hexdigest(),'derived_from':'test/fonts/SubsetLatin.ttf','derived_from_sha256':hashlib.sha256(Path('test/fonts/SubsetLatin.ttf').read_bytes()).hexdigest(),'recipe':'Set every hmtx lsb to the glyph xMin (empty=0)'+('; add 1 to last lsb' if tail else ''),'encoder':'fontTools'})
# Metadata and private blocks do not affect the font program.
f=TTFont('test/fonts/SubsetLatin.ttf',recalcTimestamp=False);f.flavor='woff2';f.flavorData=WOFF2FlavorData();f.flavorData.metaData=b'<?xml version="1.0"?><metadata version="1.0"/>';f.flavorData.privData=b'nome WOFF2 private data';f.save(p/'SubsetLatin-extras.woff2');f.close();rows.append({'woff2':'SubsetLatin-extras.woff2','source':'test/fonts/SubsetLatin.ttf','sha256':hashlib.sha256(Path('test/fonts/SubsetLatin.ttf').read_bytes()).hexdigest(),'encoder':'fontTools with metadata/private blocks'})

scratch.cleanup()
(out/'sources.json').write_text(json.dumps(rows,indent=2)+'\n')

(out/'collection-sources.json').write_text(json.dumps([{'source':str(f.relative_to(root)), 'sha256':hashlib.sha256(f.read_bytes()).hexdigest()} for f in [root/'test/fonts/SubsetLatin.ttf',root/'test/fonts/LookupsLatin.ttf']],indent=2)+'\n')
(root/'test/fonts/LiberationSansBold.woff2').write_bytes((out/'LiberationSansBold.woff2').read_bytes())
(out/'SHA256SUMS').write_text(''.join(f'{hashlib.sha256(f.read_bytes()).hexdigest()}  {f.name}\n' for f in sorted(out.iterdir()) if f.suffix in ['.ttf','.woff2']))
