#!/usr/bin/env python3
"""Build test/fonts/JoinStageSyriac.ttf (D1455) from NotoSansSyriacSubset.ttf.

    python3 -m venv venv && venv/bin/pip install fonttools==4.55.3
    venv/bin/python -I kin/scripts/joinstage.py

A JOINING FEATURE'S LOOKUP THAT READS ANOTHER JOINING FEATURE'S OUTPUT. The
seven joining features each get a mask of their own, and a single
substitution under one of them touches only its own glyphs -- so in Noto's
fonts, whose joining lookups are all single substitutions, they commute, and
whether HarfBuzz's pauses between them (`add_gsub_pause` after each) are
honoured cannot be seen (Arabic mutation A7). The pause matters to a
CONTEXTUAL joining lookup, whose backtrack is matched under no mask at all.

So this keeps beth, dalath, waw, rish, alaph and the space, and appends ONE
lookup to `fina`, AFTER every other: a chained context that turns a final
alaph into its `fin3` form when the glyph before it is beth's INITIAL form.
HarfBuzz runs `fina`'s stage before `init`'s, so when the lookup looks back
beth is not initial yet and nothing happens -- the answer is the parent
font's. A shaper that ran the joining features as one stage, by lookup
index, would run `init` (index 11) first and this lookup (the last) after,
and draw `ܒܐ` with the wrong alaph.

Deterministic: same input, same bytes. Noto Sans Syriac is under the SIL
Open Font License 1.1, and so is this.
"""
import os

from fontTools.ttLib import TTFont
from fontTools import subset
from fontTools.ttLib.tables import otTables as ot

here = os.path.dirname(os.path.abspath(__file__))
root = os.path.join(here, "..", "..")
src = os.path.join(root, "test/fonts/NotoSansSyriacSubset.ttf")
out = os.path.join(root, "test/fonts/JoinStageSyriac.ttf")

font = TTFont(src, recalcTimestamp=False)
opts = subset.Options()
opts.layout_features = ["*"]
opts.glyph_names = True
opts.notdef_outline = True
opts.name_IDs = ["*"]
sub = subset.Subsetter(options=opts)
sub.populate(unicodes=[0x20, 0x710, 0x712, 0x715, 0x718, 0x72A])
sub.subset(font)

gsub = font["GSUB"].table
cmap = font.getBestCmap()
alaph, beth = cmap[0x710], cmap[0x712]


def feature_lookups(tag):
    """The lookups `syrc`'s default language system names under `tag`."""
    for sr in gsub.ScriptList.ScriptRecord:
        if sr.ScriptTag == "syrc":
            for fi in sr.Script.DefaultLangSys.FeatureIndex:
                rec = gsub.FeatureList.FeatureRecord[fi]
                if rec.FeatureTag == tag:
                    return rec, rec.Feature.LookupListIndex
    raise SystemExit("joinstage.py: no syrc %s" % tag)


def single_map(indices, glyph):
    for i in indices:
        for st in gsub.LookupList.Lookup[i].SubTable:
            if st.__class__.__name__ == "SingleSubst" and glyph in st.mapping:
                return st.mapping[glyph]
    raise SystemExit("joinstage.py: no single substitution of %s" % glyph)


fina_rec, fina = feature_lookups("fina")
_, fin3 = feature_lookups("fin3")
_, init = feature_lookups("init")
alaph_fina = single_map(fina, alaph)
alaph_fin3 = single_map(fin3, alaph)
beth_init = single_map(init, beth)


def cov(glyphs):
    c = ot.Coverage()
    c.glyphs = sorted(glyphs, key=font.getGlyphID)
    return c


inner = ot.Lookup()
inner.LookupType = 1
inner.LookupFlag = 0
s1 = ot.SingleSubst()
s1.mapping = {alaph_fina: alaph_fin3}
inner.SubTable = [s1]
inner.SubTableCount = 1
lst = gsub.LookupList.Lookup
lst.append(inner)
inner_idx = len(lst) - 1

ctx = ot.Lookup()
ctx.LookupType = 6
ctx.LookupFlag = 0x0008     # IgnoreMarks, as Noto's joining lookups have
st = ot.ChainContextSubst()
st.Format = 3
st.BacktrackGlyphCount = 1
st.BacktrackCoverage = [cov([beth_init])]
st.InputGlyphCount = 1
st.InputCoverage = [cov([alaph_fina])]
st.LookAheadGlyphCount = 0
st.LookAheadCoverage = []
rec = ot.SubstLookupRecord()
rec.SequenceIndex = 0
rec.LookupListIndex = inner_idx
st.SubstLookupRecord = [rec]
st.SubstCount = 1
ctx.SubTable = [st]
ctx.SubTableCount = 1
lst.append(ctx)
gsub.LookupList.LookupCount = len(lst)
# every `fina` feature record, whichever language system names it
for r in gsub.FeatureList.FeatureRecord:
    if r.FeatureTag == "fina":
        r.Feature.LookupListIndex.append(len(lst) - 1)
        r.Feature.LookupCount = len(r.Feature.LookupListIndex)

font["name"].setName("Join Stage Syriac test", 1, 3, 1, 0x409)
font["name"].setName("Join Stage Syriac test", 4, 3, 1, 0x409)
font.save(out, reorderTables=True)
print("  wrote", os.path.relpath(out, root), "with",
      len(font.getGlyphOrder()), "glyphs; fina", fina, "init", init,
      "appended", len(lst) - 1)
