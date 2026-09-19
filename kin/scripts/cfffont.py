#!/usr/bin/env python3
"""Build test/cff/SubsetLatinCFF.otf from test/fonts/SubsetLatin.ttf.

    kin/scripts/cfffont.py

`nome.cff` needs a CFF font to read and there is not one in the corpus:
every font in `test/fonts` is TrueType, because every font this project had
a reason for was. So fontTools builds one, the same way it builds
`test/outline/Composites.ttf` and for the same reason (D373) -- the OUTLINES
are a real font's, converted, and what is synthetic is the container.

A QUADRATIC CURVE IS A CUBIC CURVE, exactly: the conversion the other way
round is the lossy one. `Qu2CuPen` does it, so
every point in the CFF is a point that was in the TrueType.

Needs fontTools. The output is committed, so this only runs when the corpus
is being regenerated.
"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.join(HERE, "..", "..")
SRC = os.path.join(REPO, "test", "fonts", "SubsetLatin.ttf")
OUT = os.path.join(REPO, "test", "cff", "SubsetLatinCFF.otf")


def main(argv):
    try:
        from fontTools.ttLib import TTFont
        from fontTools.fontBuilder import FontBuilder
        from fontTools.pens.t2CharStringPen import T2CharStringPen
        from fontTools.pens.qu2cuPen import Qu2CuPen
    except ImportError:
        print("  SKIP fontTools is not installed")
        return 0

    f = TTFont(SRC)
    glyf = f["glyf"]
    hmtx = f["hmtx"]
    upem = f["head"].unitsPerEm
    order = list(f.getGlyphOrder())

    glyphSet = f.getGlyphSet()
    charstrings = {}
    for name in order:
        width = hmtx[name][0]
        pen = T2CharStringPen(width, glyphSet)
        glyf[name].draw(Qu2CuPen(pen, max_err=0.001, all_cubic=True), glyf)
        charstrings[name] = pen.getCharString()

    fb = FontBuilder(upem, isTTF=False)
    fb.setupGlyphOrder(order)
    fb.setupCharacterMap(f.getBestCmap())
    fb.setupCFF("SubsetLatinCFF", {"FullName": "Subset Latin CFF"},
                charstrings, {})
    fb.setupHorizontalMetrics({n: hmtx[n] for n in order})
    fb.setupHorizontalHeader(ascent=f["hhea"].ascent,
                             descent=f["hhea"].descent)
    fb.setupNameTable({"familyName": "SubsetLatinCFF",
                       "styleName": "Regular"})
    fb.setupOS2()
    fb.setupPost()
    os.makedirs(os.path.dirname(OUT), exist_ok=True)
    fb.save(OUT)
    print("  wrote %s: %d glyphs, %d bytes"
          % (os.path.relpath(OUT, REPO), len(order), os.path.getsize(OUT)))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
