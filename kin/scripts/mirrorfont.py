#!/usr/bin/env python3
"""B16: build test/fonts/MirrorControls.ttf, UAX #9 L4's mirroring fixture.

    venv/bin/python -I kin/scripts/mirrorfont.py

No font in test/fonts has an `rtlm` feature, so HarfBuzz's two halves of L4
-- substitute the Bidi_Mirroring_Glyph where the font has it, otherwise let
`rtlm` reach the glyph -- had nothing to tell them apart. This font is
Liberation Sans Bold (OFL) subset to a few characters, with:

  * `>` and `<`, `(` and `)`: each the other's mirror, both in the font;
  * `≤` mapped but `≥` NOT mapped, so `≤` keeps its own glyph in a
    right-to-left run and `rtlm` may reach it;
  * `∑`, which has no Bidi_Mirroring_Glyph at all;
  * an `rtlm` feature (DFLT, latn, hebr) that maps `summation` to `Sigma`,
    `lessequal` to `greaterequal`, `slash` to `backslash` -- and `greater`
    to `bar`, which a mirrored `<` must NOT reach (HarfBuzz's rtlm mask is
    set only on glyphs whose character was not replaced).

Built with fontTools 4.69.1; the output is checked in, so this runs only to
rebuild it.
"""
import os
import sys

from fontTools.ttLib import TTFont
from fontTools import subset
from fontTools.feaLib.builder import addOpenTypeFeaturesFromString

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.join(HERE, "..", "..")
SRC = os.path.join(REPO, "test", "fonts", "LiberationSansBold.ttf")
OUT = os.path.join(REPO, "test", "fonts", "MirrorControls.ttf")

KEEP = [0x20, 0x28, 0x29, 0x2F, 0x3C, 0x3E, 0x5C, 0x61, 0x62, 0x7C,
        0x3A3, 0x5D0, 0x5D1, 0x2211, 0x2264, 0x2265]

f = TTFont(SRC, recalcTimestamp=False)
opts = subset.Options()
opts.layout_features = []
opts.name_IDs = ["*"]
opts.notdef_outline = True
opts.recalc_timestamp = False
sub = subset.Subsetter(opts)
sub.populate(unicodes=KEEP)
sub.subset(f)
# `≥`'s glyph stays (rtlm names it) but no character reaches it.
for t in f["cmap"].tables:
    t.cmap.pop(0x2265, None)
if "GSUB" in f:
    del f["GSUB"]
addOpenTypeFeaturesFromString(f, """
languagesystem DFLT dflt;
languagesystem latn dflt;
languagesystem hebr dflt;
feature rtlm {
  sub summation by Sigma;
  sub lessequal by greaterequal;
  sub slash by backslash;
  sub greater by bar;
} rtlm;
""")
for n in f["name"].names:
    if n.nameID in (1, 4, 16):
        n.string = "Mirror Controls"
    if n.nameID == 6:
        n.string = "MirrorControls"
f.save(OUT)
print("  wrote", os.path.relpath(OUT, REPO))
