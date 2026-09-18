#!/usr/bin/env python3
"""Rebuild test/fonts/LookupsLatin.ttf.

    kin/scripts/lookupsfont.py          (needs fontTools)

A FONT THAT USES THE LOOKUP TYPES NOBODY'S LATIN FONT USES. Single, multiple,
alternate, plain contextual and reverse-chaining substitution; cursive
attachment, mark-to-ligature and plain contextual positioning. Every real font
that has them is either proprietary or Arabic -- proprietary ones cannot be
committed, and Arabic ones need a complex shaper before `hb-shape` and nome
would agree about anything at all.

So this one is BUILT, out of Liberation's outlines and a feature file, with
every lookup under `latn` and in a feature the default shaper turns on. The
glyphs are nonsense -- `q` becomes `Q`, `w` becomes two `v`s -- because the
point is the table format and not the typography.

IT IS COMMITTED, like the subset font, so the gate needs neither fontTools nor
this script. Rebuild it only when the shaper needs a lookup type the font does
not have yet.
"""
import os
import sys

from fontTools.ttLib import TTFont
from fontTools import subset
from fontTools.feaLib.builder import addOpenTypeFeatures
from fontTools.pens.ttGlyphPen import TTGlyphPen

here = os.path.dirname(os.path.abspath(__file__))
root = os.path.join(here, "..", "..")
src = os.path.join(root, "test/fonts/LiberationSansBold.ttf")
out = os.path.join(root, "test/fonts/LookupsLatin.ttf")
fea = os.path.join(here, "lookupsfont.fea")

font = TTFont(src)
opts = subset.Options()
opts.layout_features = []
opts.glyph_names = True
opts.notdef_outline = True
sub = subset.Subsetter(options=opts)
sub.populate(unicodes=[0x20] + list(range(0x41, 0x5B)) + list(range(0x61, 0x7B))
             + [0x301, 0x323])
sub.subset(font)
for t in ("GSUB", "GPOS", "GDEF"):
    if t in font:
        del font[t]

# A LIGATURE GLYPH TO ATTACH MARKS TO. Liberation has no `fi`, so one is made
# by copying a letter -- mark-to-ligature positioning needs a glyph GDEF calls
# a ligature, and what it looks like does not matter.
glyf, hmtx = font["glyf"], font["hmtx"]
order = font.getGlyphOrder()
if "f_i" not in order:
    pen = TTGlyphPen(None)
    glyf["m"].draw(pen, glyf)
    font.setGlyphOrder(list(order) + ["f_i"])
    glyf.glyphOrder = font.getGlyphOrder()
    glyf["f_i"] = pen.glyph()
    hmtx["f_i"] = hmtx["m"]
    font["maxp"].numGlyphs = len(font.getGlyphOrder())

addOpenTypeFeatures(font, fea)

# --- the two formats no compiler emits ---------------------------------------
#
# PLAIN CONTEXT, GSUB 5 and GPOS 7, is what chaining context replaced. A
# feature file cannot ask for it -- feaLib compiles every contextual rule as
# chaining, because that is what every modern font wants -- so the two
# subtables are built here by hand. A reader that handles only the chaining
# ones passes every test until it meets a font from 1998.
from fontTools.ttLib.tables import otTables as ot


def coverage(glyphs):
    c = ot.Coverage()
    c.glyphs = list(glyphs)
    return c


def add_lookup(table, lookup):
    lst = table.table.LookupList.Lookup
    lst.append(lookup)
    table.table.LookupList.LookupCount = len(lst)
    return len(lst) - 1


def add_feature(table, tag, indices):
    """A new feature, referenced from every script and language system."""
    rec = ot.FeatureRecord()
    rec.FeatureTag = tag
    rec.Feature = ot.Feature()
    rec.Feature.FeatureParams = None
    rec.Feature.LookupListIndex = list(indices)
    rec.Feature.LookupCount = len(indices)
    feats = table.table.FeatureList.FeatureRecord
    feats.append(rec)
    table.table.FeatureList.FeatureCount = len(feats)
    idx = len(feats) - 1
    for srec in table.table.ScriptList.ScriptRecord:
        for ls in [srec.Script.DefaultLangSys] + \
                  [r.LangSys for r in srec.Script.LangSysRecord]:
            if ls is None:
                continue
            ls.FeatureIndex.append(idx)
            ls.FeatureCount = len(ls.FeatureIndex)


# GSUB 5 format 3: `n o p` with a single substitution applied at the middle.
inner = ot.Lookup()
inner.LookupType = 1
inner.LookupFlag = 0
sub1 = ot.SingleSubst()
sub1.Format = 2
sub1.mapping = {"o": "O"}
inner.SubTable = [sub1]
inner.SubTableCount = 1
inner_idx = add_lookup(font["GSUB"], inner)

ctx = ot.Lookup()
ctx.LookupType = 5
ctx.LookupFlag = 0
st = ot.ContextSubst()
st.Format = 3
st.GlyphCount = 3
st.Coverage = [coverage(["n"]), coverage(["o"]), coverage(["p"])]
rec = ot.SubstLookupRecord()
rec.SequenceIndex = 1
rec.LookupListIndex = inner_idx
st.SubstLookupRecord = [rec]
st.SubstCount = 1
ctx.SubTable = [st]
ctx.SubTableCount = 1
# A TAG THE FONT DOES NOT ALREADY USE. A language system lists
# feature indices and a shaper takes the FIRST whose tag matches, so a
# second `ccmp` here would never be reached.
add_feature(font["GSUB"], "rlig", [add_lookup(font["GSUB"], ctx)])

# GPOS 7 format 3: `r s t` with a single adjustment applied at the middle.
innerp = ot.Lookup()
innerp.LookupType = 1
innerp.LookupFlag = 0
pos1 = ot.SinglePos()
pos1.Format = 1
pos1.Coverage = coverage(["s"])
pos1.ValueFormat = 0x0004
pos1.Value = ot.ValueRecord()
pos1.Value.XAdvance = 175
innerp.SubTable = [pos1]
innerp.SubTableCount = 1
innerp_idx = add_lookup(font["GPOS"], innerp)

ctxp = ot.Lookup()
ctxp.LookupType = 7
ctxp.LookupFlag = 0
stp = ot.ContextPos()
stp.Format = 3
stp.GlyphCount = 3
stp.Coverage = [coverage(["r"]), coverage(["s"]), coverage(["t"])]
recp = ot.PosLookupRecord()
recp.SequenceIndex = 1
recp.LookupListIndex = innerp_idx
stp.PosLookupRecord = [recp]
stp.PosCount = 1
ctxp.SubTable = [stp]
ctxp.SubTableCount = 1
add_feature(font["GPOS"], "dist", [add_lookup(font["GPOS"], ctxp)])

font.save(out)
print("  wrote", os.path.relpath(out, root), "with",
      len(font.getGlyphOrder()), "glyphs")
