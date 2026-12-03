#!/usr/bin/env python3
"""Rebuild test/fonts/ContextPosLatin.ttf (D1455).

    python3 -m venv venv && venv/bin/pip install fonttools==4.55.3
    venv/bin/python -I kin/scripts/contextposfont.py

PLAIN CONTEXTUAL POSITIONING BY GLYPH AND BY CLASS -- GPOS 7 formats 1 and
2 -- which no shipped font and no corpus font had, so the shared format-1/2
matcher (D1358) ran them only through GSUB 5 and GPOS 8. `LookupsLatin.ttf`
has GPOS 7 format 3 only; this is a separate font so that one's bytes, and
every gate that reads them, stay where they are.

Liberation Sans Bold's ASCII letters, the space and U+0301 (a GDEF mark), no
other layout. Four single adjustments are reached ONLY through the two
context lookups (no feature names them), so a value in the output is a
context that matched:

  lookup 0  single   v l          x-advance +150
  lookup 1  single   u a e o      y-placement +120
  lookup 2  single   b c d        x-placement -80, x-advance -40
  lookup 3  single   y z          x-advance +90
  lookup 4  7.1      `kern`, IgnoreMarks; coverage u l
                     u v w  -> (1, 0) (0, 1)     the longer rule first
                     u v    -> (0, 1)
                     l space l -> (2, 0)         reaches across a space
  lookup 5  7.2      `dist`, no flags; classes a e o = 1, b c d = 2,
                     space = 3, y = 4, every other glyph 0; coverage a e o
                     class set 1: 1 2 1 -> (1, 2)
                                  1 3 4 -> (2, 3) (0, 1)   records out of order
                                  1 0 1 -> (1, 3)          class 0 in the input
                     class set 2: 2 2 -> (0, 0)   never reached: b c d are not
                                                  in the coverage

Deterministic: same input, same bytes. Liberation Sans is under the SIL Open
Font License 1.1, and so is this.
"""
import os

from fontTools.ttLib import TTFont, newTable
from fontTools import subset
from fontTools.ttLib.tables import otTables as ot
from fontTools.otlLib import builder as ob

here = os.path.dirname(os.path.abspath(__file__))
root = os.path.join(here, "..", "..")
src = os.path.join(root, "test/fonts/LiberationSansBold.ttf")
out = os.path.join(root, "test/fonts/ContextPosLatin.ttf")

font = TTFont(src, recalcTimestamp=False)
opts = subset.Options()
opts.layout_features = []
opts.glyph_names = True
opts.notdef_outline = True
sub = subset.Subsetter(options=opts)
sub.populate(unicodes=[0x20] + list(range(0x41, 0x5B)) + list(range(0x61, 0x7B))
             + [0x301])
sub.subset(font)
for t in ("GSUB", "GPOS", "GDEF"):
    if t in font:
        del font[t]
order = font.getGlyphOrder()
mark = font.getBestCmap()[0x301]
space = font.getBestCmap()[0x20]


def single(glyphs, **value):
    return ob.buildLookup([ob.buildSinglePosSubtable(
        {g: ob.buildValue(value) for g in glyphs}, font.getReverseGlyphMap())])


def records(pairs):
    out = []
    for seq, lk in pairs:
        r = ot.PosLookupRecord()
        r.SequenceIndex = seq
        r.LookupListIndex = lk
        out.append(r)
    return out


def glyph_rule(inputs, pairs):
    r = ot.PosRule()
    r.GlyphCount = len(inputs) + 1
    r.Input = list(inputs)
    r.PosLookupRecord = records(pairs)
    r.PosCount = len(pairs)
    return r


def class_rule(classes, pairs):
    r = ot.PosClassRule()
    r.GlyphCount = len(classes) + 1
    r.Class = list(classes)
    r.PosLookupRecord = records(pairs)
    r.PosCount = len(pairs)
    return r


def lookup(subtable, flags):
    lk = ot.Lookup()
    lk.LookupType = 7
    lk.LookupFlag = flags
    lk.SubTable = [subtable]
    lk.SubTableCount = 1
    return lk


lookups = [
    single(["v", "l"], XAdvance=150),
    single(["u", "a", "e", "o"], YPlacement=120),
    single(["b", "c", "d"], XPlacement=-80, XAdvance=-40),
    single(["y", "z"], XAdvance=90),
]

# 7.1: rule sets in coverage order (glyph id order: l before u)
f1 = ot.ContextPos()
f1.Format = 1
f1.Coverage = ob.buildCoverage(["l", "u"], font.getReverseGlyphMap())
sets = {}
for first, rules in (
        ("u", [glyph_rule(["v", "w"], [(1, 0), (0, 1)]),
               glyph_rule(["v"], [(0, 1)])]),
        ("l", [glyph_rule([space, "l"], [(2, 0)])])):
    s = ot.PosRuleSet()
    s.PosRule = rules
    s.PosRuleCount = len(rules)
    sets[first] = s
f1.PosRuleSet = [sets[g] for g in f1.Coverage.glyphs]
f1.PosRuleSetCount = len(f1.PosRuleSet)
lookups.append(lookup(f1, 0x0008))

# 7.2
f2 = ot.ContextPos()
f2.Format = 2
f2.Coverage = ob.buildCoverage(["a", "e", "o"], font.getReverseGlyphMap())
f2.ClassDef = ot.ClassDef()
f2.ClassDef.classDefs = {"a": 1, "e": 1, "o": 1, "b": 2, "c": 2, "d": 2,
                         space: 3, "y": 4}
set1 = ot.PosClassSet()
set1.PosClassRule = [class_rule([2, 1], [(1, 2)]),
                     class_rule([3, 4], [(2, 3), (0, 1)]),
                     class_rule([0, 1], [(1, 3)])]
set1.PosClassRuleCount = 3
set2 = ot.PosClassSet()
set2.PosClassRule = [class_rule([2], [(0, 0)])]
set2.PosClassRuleCount = 1
f2.PosClassSet = [None, set1, set2, None, None]
f2.PosClassSetCount = 5
lookups.append(lookup(f2, 0))

gpos = newTable("GPOS")
gpos.table = ot.GPOS()
gpos.table.Version = 0x00010000
gpos.table.LookupList = ot.LookupList()
gpos.table.LookupList.Lookup = lookups
gpos.table.LookupList.LookupCount = len(lookups)
gpos.table.FeatureList = ot.FeatureList()
gpos.table.FeatureList.FeatureRecord = []
for tag, idx in (("dist", 5), ("kern", 4)):
    rec = ot.FeatureRecord()
    rec.FeatureTag = tag
    rec.Feature = ot.Feature()
    rec.Feature.FeatureParams = None
    rec.Feature.LookupListIndex = [idx]
    rec.Feature.LookupCount = 1
    gpos.table.FeatureList.FeatureRecord.append(rec)
gpos.table.FeatureList.FeatureCount = 2
gpos.table.ScriptList = ot.ScriptList()
gpos.table.ScriptList.ScriptRecord = []
for tag in ("DFLT", "latn"):
    ls = ot.LangSys()
    ls.LookupOrder = None
    ls.ReqFeatureIndex = 0xFFFF
    ls.FeatureIndex = [0, 1]
    ls.FeatureCount = 2
    sr = ot.ScriptRecord()
    sr.ScriptTag = tag
    sr.Script = ot.Script()
    sr.Script.DefaultLangSys = ls
    sr.Script.LangSysRecord = []
    sr.Script.LangSysCount = 0
    gpos.table.ScriptList.ScriptRecord.append(sr)
gpos.table.ScriptList.ScriptCount = 2
font["GPOS"] = gpos

gdef = newTable("GDEF")
gdef.table = ot.GDEF()
gdef.table.Version = 0x00010000
gdef.table.GlyphClassDef = ot.ClassDef()
gdef.table.GlyphClassDef.classDefs = {
    g: (3 if g == mark else 1) for g in order if g != ".notdef"}
gdef.table.AttachList = None
gdef.table.LigCaretList = None
gdef.table.MarkAttachClassDef = None
font["GDEF"] = gdef

font["name"].setName("Context Pos Latin test", 1, 3, 1, 0x409)
font["name"].setName("Context Pos Latin test", 4, 3, 1, 0x409)
font.save(out, reorderTables=True)
print("  wrote", os.path.relpath(out, root), "with", len(order), "glyphs")
