#!/usr/bin/env python3
"""Make test/fonts/NotoSansThaiPUA.ttf (D1363) from NotoSansThaiSubset.ttf.

    python3 -m venv venv && venv/bin/pip install fonttools==4.55.3
    venv/bin/python -I test/fonts/thai-pua.py test/fonts/NotoSansThaiSubset.ttf \
        test/fonts/NotoSansThaiPUA.ttf

A Thai face as the fonts before OpenType Thai were made: NO GSUB, and the
shifted marks and descender-less consonants reached through private-use
code points (the Windows set, U+F700-U+F71A, and for the shifted-down-left
tones the Mac set, U+F88C-U+F898, so a lookup falls back from one set to
the other), which is what HarfBuzz's `do_thai_pua_shaping` maps marks to
when a face's GSUB names no `thai` script. The glyphs are the Noto face's
own alternates its GSUB reached (lookups 0, 6, 7 and 8: shifted left,
shifted down, descender-less). GPOS is kept, so marks still attach.
Deterministic: same input, same bytes.
"""
import sys

from fontTools.ttLib import TTFont

source, target = sys.argv[1], sys.argv[2]
font = TTFont(source, recalcTimestamp=False)
cmap = font.getBestCmap()
glyph = {u: cmap[u] for u in cmap}

# private-use code point -> the alternate glyph it draws
pua = {
    # shift down (SD): tones, then below vowels
    0xF70A: "glyph00038", 0xF70B: "glyph00043", 0xF70C: "glyph00046",
    0xF70D: "glyph00035", 0xF70E: "glyph00108",
    0xF718: "glyph00092", 0xF719: "glyph00098", 0xF71A: "glyph00070",
    # shift down-left (SDL), Mac code points only
    0xF88C: "glyph00037", 0xF88F: "glyph00042", 0xF892: "glyph00045",
    0xF895: "glyph00034", 0xF898: "glyph00107",
    # shift left (SL): tones, then above vowels
    0xF713: "glyph00037", 0xF714: "glyph00042", 0xF715: "glyph00045",
    0xF716: "glyph00034", 0xF717: "glyph00107",
    0xF710: "glyph00040", 0xF701: "glyph00087", 0xF702: "glyph00089",
    0xF703: "glyph00094", 0xF704: "glyph00096", 0xF712: "glyph00048",
    0xF711: "glyph00054",
    # remove descender (RD): YO YING, THO THAN
    0xF70F: "glyph00129", 0xF700: "glyph00113",
}
order = set(font.getGlyphOrder())
for u, name in pua.items():
    if name not in order:
        raise SystemExit("thai-pua.py: no glyph %s" % name)
for table in font["cmap"].tables:
    if table.isUnicode():
        table.cmap.update(pua)
del font["GSUB"]
font["name"].setName("Noto Sans Thai PUA test", 1, 3, 1, 0x409)
font["name"].setName("Noto Sans Thai PUA test", 4, 3, 1, 0x409)
font.save(target, reorderTables=True)
