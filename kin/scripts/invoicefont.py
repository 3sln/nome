#!/usr/bin/env python3
"""D1171: deterministic OFL invoice and independent feature-control fixtures.

python invoicefont.py /path/to/SourceSerif4-Regular.ttf /output/directory
Requires fontTools 4.55.3. Source Serif upstream release commit
80d3f8894c09c937bebfa9011247d2e1c79fd6f4, TTF/SourceSerif4-Regular.ttf.
"""
from pathlib import Path
import sys,hashlib,struct
from fontTools.ttLib.tables.DefaultTable import DefaultTable
from fontTools.ttLib import TTFont, newTable
from fontTools.ttLib.tables._k_e_r_n import KernTable_format_0
from fontTools import subset
from fontTools.feaLib.builder import addOpenTypeFeaturesFromString
import fontTools
assert fontTools.__version__ == "4.55.3", "Reproduce with fontTools 4.55.3"
src=Path(sys.argv[1]);dest=Path(sys.argv[2]);dest.mkdir(exist_ok=True,parents=True)
assert hashlib.sha256(src.read_bytes()).hexdigest()=='e5a4ee6a3d87bb9024796be390c6771e2a0eb1883dae25effaf57ca01668e24b'
f=TTFont(src,recalcTimestamp=False)
pnum=next(x.Feature for x in f['GSUB'].table.FeatureList.FeatureRecord if x.FeatureTag=='pnum')
mapping={}
for i in pnum.LookupListIndex:
 for sub in f['GSUB'].table.LookupList.Lookup[i].SubTable:mapping.update(sub.mapping)
for t in f['cmap'].tables:
 if t.isUnicode():
  for cp in range(48,58):t.cmap[cp]=mapping.get(t.cmap[cp],t.cmap[cp])
# No outlines, metrics or lookups change. Existing tnum maps the proportional
# digit glyphs back to the font's designed tabular glyphs. Rename RFN Source.
for n in f['name'].names:
 if n.nameID in [1,4,6,16,21]:
  n.string=('NomeInvoiceSerif-Regular' if n.nameID==6 else 'Nome Invoice Serif').encode(n.getEncoding())
 elif n.nameID==3:n.string='NomeInvoiceSerif-4.005-D1171'.encode(n.getEncoding())
f['head'].created=f['head'].modified=3406620153
f.save(dest/'InvoiceSerif.ttf')
# This tiny independent fixture exercises optional and value-bearing lookups,
# plus positional features with deliberately PARTIAL character coverage.
repo=Path(__file__).resolve().parents[2]
base=repo/'test/fonts/LiberationSansBold.ttf'
g=TTFont(base,recalcTimestamp=False);o=subset.Options();o.layout_features=[];o.glyph_names=True;o.notdef_outline=True
s=subset.Subsetter(options=o);s.populate(unicodes=[*range(32,127),0xDF]);s.subset(g)
for t in ['GSUB','GPOS','GDEF']:
 if t in g:del g[t]
for table in g['cmap'].tables:
 if table.isUnicode():table.cmap[0x65E5]='A'
# Distinct designed fixture glyphs; their shapes and advances remain openly
# inspectable. The real invoice uses Adobe's original small-cap/figure glyphs.
addOpenTypeFeaturesFromString(g,'''languagesystem DFLT dflt;
languagesystem latn dflt;
feature rlig { script latn; language dflt required; sub q u by at; } rlig;
feature liga { sub f i by m; } liga;
feature dlig { sub s t by ampersand; } dlig;
feature hlig { sub c t by percent; } hlig;
feature calt { sub a' b by A; } calt;
feature salt { sub Q from [R S]; } salt;
feature subs { sub two by z; } subs;
feature sups { sub two by Z; } sups;
feature kern { pos A V -128; } kern;
feature jp78 { sub A by W; } jp78;
feature jp83 { sub A by I; } jp83;
feature jp90 { sub A by M; } jp90;
feature jp04 { sub A by N; } jp04;
feature smpl { sub A by B; } smpl;
feature trad { sub A by C; } trad;
feature fwid { sub A by X; } fwid;
feature pwid { sub A by i; } pwid;
feature ruby { sub A by j; } ruby;
feature hist { sub A by Q; } hist;
feature afrc { sub one slash two by ampersand; } afrc;
feature pcap { sub c by x; } pcap;
feature c2pc { sub C by x; } c2pc;
feature titl { sub C by W; } titl;
''')
for n in g['name'].names:
 if n.nameID in [1,4,6,16,21]:n.string=('NomeFeatureControls-Regular' if n.nameID==6 else 'Nome Feature Controls').encode(n.getEncoding())
 elif n.nameID==3:n.string='NomeFeatureControls-D1171'.encode(n.getEncoding())
# An intentionally different legacy pair proves GPOS takes precedence.
g['kern']=newTable('kern');g['kern'].version=0
legacy=KernTable_format_0();legacy.version=0;legacy.coverage=1;legacy.kernTable={('A','V'):-256}
g['kern'].kernTables=[legacy]
g['head'].created=g['head'].modified=3406620153;g.save(dest/'FeatureControls.ttf')
del g['GPOS'];g['kern'].kernTables[0].kernTable={('A','V'):-128}
for n in g['name'].names:
 if n.nameID in [1,4,6,16,21]:n.string=('NomeLegacyControls-Regular' if n.nameID==6 else 'Nome Legacy Controls').encode(n.getEncoding())
 elif n.nameID==3:n.string='NomeLegacyControls-D1171'.encode(n.getEncoding())
g.save(dest/'LegacyControls.ttf')
# OpenType kern format2: two classes each, row/column0 are zero.
left=g.getGlyphID('A');right=g.getGlyphID('V')
payload=struct.pack('>HHHH',4,14,20,26)
payload+=struct.pack('>HHH',left,1,30)+struct.pack('>HHH',right,1,2)
payload+=struct.pack('>hhhh',0,0,0,-128)
raw=struct.pack('>HHHHH',0,1,0,6+len(payload),0x0201)+payload
table=DefaultTable('kern');table.data=raw;g['kern']=table
for n in g['name'].names:
 if n.nameID in [1,4,6,16,21]:n.string=('NomeLegacyClassControls-Regular' if n.nameID==6 else 'Nome Legacy Class Controls').encode(n.getEncoding())
 elif n.nameID==3:n.string='NomeLegacyClassControls-D1171'.encode(n.getEncoding())
g.save(dest/'LegacyClassControls.ttf')
for p in [dest/'InvoiceSerif.ttf',dest/'FeatureControls.ttf',dest/'LegacyControls.ttf',dest/'LegacyClassControls.ttf']:print(p.name,hashlib.sha256(p.read_bytes()).hexdigest())
