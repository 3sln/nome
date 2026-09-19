#!/usr/bin/env python3
"""Build test/outline/Composites.ttf -- the composite glyphs no real font has.

    kin/scripts/compositefont.py

`test/fonts` holds five real fonts and 2,817 composite components between
them, and EVERY ONE IS A PLAIN OFFSET: nothing is scaled, nothing is
sheared, nothing is positioned by matching a point to a point, and nothing
nests. So the code that handles those forms had no corpus, and code with no
corpus is code that is wrong and does not know it.

This font supplies one. It is built by fontTools from glyphs taken out of
SubsetLatin, so the OUTLINES are a real font's; what is synthetic is the
composition, which is the thing under test. fontTools then says what each
one decodes to, exactly as it does for the real fonts.

    nest2       a composite of a composite -- depth two
    deep0..N    a chain longer than nome will follow
    scaled      a component with a scale, which nome refuses
    matched     a component positioned by point matching, which nome refuses
"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.join(HERE, "..", "..")
SRC = os.path.join(REPO, "test", "fonts", "SubsetLatin.ttf")
OUT = os.path.join(REPO, "test", "outline", "Composites.ttf")
DEEP = 12  # longer than og-depth, which is 8


def main(argv):
    try:
        from fontTools.ttLib import TTFont
        from fontTools.ttLib.tables._g_l_y_f import Glyph, GlyphComponent
    except ImportError:
        print("  SKIP fontTools is not installed")
        return 0

    f = TTFont(SRC)
    glyf = f["glyf"]
    hmtx = f["hmtx"]
    order = list(f.getGlyphOrder())

    # two real outlines to build out of
    base = next(n for n in order
                if glyf[n].numberOfContours > 0 and n not in ("space",))
    mark = next(n for n in order[::-1]
                if glyf[n].numberOfContours > 0 and n != base)

    def composite(components):
        g = Glyph()
        g.numberOfContours = -1
        g.components = components
        return g

    def part(name, x=0, y=0, transform=None, pts=None):
        c = GlyphComponent()
        c.glyphName = name
        c.flags = 0
        if pts is None:
            c.x, c.y = x, y
        else:
            c.firstPt, c.secondPt = pts
        if transform is not None:
            c.transform = transform
        return c

    added = []

    def add(name, glyph):
        glyf.glyphs[name] = glyph
        order.append(name)
        hmtx.metrics[name] = hmtx.metrics[base]
        added.append(name)

    # depth one, so the file has an ordinary case to compare against
    add("nest1", composite([part(base, 0, 0), part(mark, 120, -40)]))
    # depth two: a composite whose component is a composite
    add("nest2", composite([part("nest1", 300, 250), part(mark, -60, 10)]))
    # depth three, where the offsets have to add up through two levels
    add("nest3", composite([part("nest2", -25, 75)]))
    # a chain longer than nome will follow
    add("deep0", composite([part(base, 1, 1)]))
    for k in range(1, DEEP):
        add("deep%d" % k, composite([part("deep%d" % (k - 1), 1, 1)]))
    # the two forms nome refuses
    add("scaled", composite([part(base, 10, 20, transform=[[1.5, 0], [0, 1.5]])]))
    add("matched", composite([part(base, 0, 0),
                              part(mark, pts=(1, 0))]))

    f.setGlyphOrder(order)
    f["maxp"].numGlyphs = len(order)
    f.save(OUT)
    print("  wrote %s: %d glyphs, %d added"
          % (os.path.relpath(OUT, REPO), len(order), len(added)))
    for n in added:
        print("    %-10s gid %d" % (n, order.index(n)))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
