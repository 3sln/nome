#!/usr/bin/env python3
"""Build test/fonts/VerticalLatin.ttf -- a font with `vhea` and `vmtx`.

    kin/scripts/verticalfont.py

No font in test/fonts has vertical metrics, because every font this project
had a reason for was a horizontal one. CSS Writing Modes needs them and
`nome.metrics` reads them, so there has to be a font that carries them
(D373).

It is SubsetLatin with two tables added. The outlines are a real font's and
what is synthetic is the vertical metrics, which are the thing under test --
and they are chosen so no two are equal and none is a round number, because
a reader that returned the wrong field would otherwise have a good chance of
returning the right number.

`numOfLongVerMetrics` is deliberately SMALLER than the glyph count, so the
tail of the `vmtx` table -- where a run of glyphs share one advance and only
their top side bearings are stored -- is exercised. That is the same shape
`hmtx` has and the same place a reader that indexed past the first array
reads a bearing as an advance.
"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.join(HERE, "..", "..")
SRC = os.path.join(REPO, "test", "fonts", "SubsetLatin.ttf")
OUT = os.path.join(REPO, "test", "fonts", "VerticalLatin.ttf")

ASCENT = 503        # not the horizontal ascender, and not half the em
DESCENT = -497
LINE_GAP = 37
LONG = 40           # fewer than the glyph count, so vmtx has a tail


def main(argv):
    try:
        from fontTools.ttLib import TTFont, newTable
    except ImportError:
        print("  SKIP fontTools is not installed")
        return 0

    f = TTFont(SRC)
    order = f.getGlyphOrder()

    vmtx = newTable("vmtx")
    vmtx.metrics = {}
    for i, name in enumerate(order):
        if i < LONG:
            vmtx.metrics[name] = (900 + i * 7, -13 - i * 3)
        else:
            # past numOfLongVerMetrics every glyph shares the last advance
            vmtx.metrics[name] = (900 + (LONG - 1) * 7, -13 - i * 3)
    f["vmtx"] = vmtx

    vhea = newTable("vhea")
    vhea.tableVersion = 0x00011000
    vhea.ascent = ASCENT
    vhea.descent = DESCENT
    vhea.lineGap = LINE_GAP
    vhea.advanceHeightMax = 900 + (LONG - 1) * 7
    vhea.minTopSideBearing = -13 - (len(order) - 1) * 3
    vhea.minBottomSideBearing = 5
    vhea.yMaxExtent = 811
    vhea.caretSlopeRise = 0
    vhea.caretSlopeRun = 1
    vhea.caretOffset = 0
    vhea.reserved0 = 0
    vhea.reserved1 = 0
    vhea.reserved2 = 0
    vhea.reserved3 = 0
    vhea.reserved4 = 0
    vhea.metricDataFormat = 0
    vhea.numberOfVMetrics = LONG
    f["vhea"] = vhea

    f.save(OUT)
    print("  wrote %s: %d glyphs, %d long vertical metrics, %d bytes"
          % (os.path.relpath(OUT, REPO), len(order), LONG,
             os.path.getsize(OUT)))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
