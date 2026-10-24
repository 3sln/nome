#!/usr/bin/env python3
"""D1170 deterministic semantic CJK probes using Liberation outlines.

These glyphs are deliberately Latin outlines at CJK code points. They isolate
CSS break classes from system fallback fonts. This is a test font, not a CJK
font for documents. Rebuild with fontTools 4.55.3; source licence is unchanged.
"""
from pathlib import Path
from fontTools.ttLib import TTFont
from fontTools import subset
root=Path(__file__).resolve().parents[2]
f=TTFont(root/'test/fonts/LiberationSansBold.ttf',recalcTimestamp=False)
opt=subset.Options();opt.layout_features=[];opt.recalc_timestamp=False
sub=subset.Subsetter(options=opt);sub.populate(unicodes=range(32,127));sub.subset(f)
g=f.getBestCmap()[65]
for table in f['cmap'].tables:
 if table.isUnicode():
  for cp in [0x65e5,0x672c,0x3041,0x3042,0x30a1,0x30a2,0x301c,0x2010,0x3005,0x30fc]:table.cmap[cp]=g
for rec in f['name'].names:
 if rec.nameID in [1,4,6]:rec.string='NomeTextControls'.encode('utf-16be') if rec.isUnicode() else b'NomeTextControls'
f.save(root/'test/fonts/TextControls.ttf')
