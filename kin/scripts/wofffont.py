#!/usr/bin/env python3
"""Write test/woff/*.woff and test/woff/*.sfnt from the fonts in test/fonts.

    kin/scripts/wofffont.py

NEITHER SIDE OF THE PAIR IS NOME'S. fontTools packs the WOFF and fontTools
writes the sfnt it must decode back to, so the relationship between the two
belongs to a program nome had no hand in (D244) -- and the WOFF
specification is explicit about what that relationship is:

    The result of creating a WOFF file and then decoding this to regenerate
    an sfnt font MUST result in a final font that is bitwise-identical to
    the well-formed input font.

The sfnt is written from the SAME fontTools object as the WOFF rather than
copied from test/fonts, because saving re-serialises a font and the bytes
that come out are not always the bytes that went in. What is being tested
is the WOFF round trip, not fontTools' fidelity to its input.

Needs fontTools. The outputs are committed, so this only runs when the
corpus is being regenerated.
"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.join(HERE, "..", "..")
FONTS = os.path.join(REPO, "test", "fonts")
OUT = os.path.join(REPO, "test", "woff")

# Every font here comes out with BOTH kinds of table -- fontTools stores a
# table uncompressed when deflating it would not make it smaller, which is
# what the specification requires ("if the length of a compressed font table
# would be the same as or greater than the length of the input font table,
# the font table MUST be stored uncompressed") -- so a reader that always
# inflated, or never did, fails on every case rather than on none.
#
# One case carries a metadata block and a private block, because their
# offsets and lengths are checked against every other range in the file and
# a file with neither never exercises that.
CASES = [
    ("LookupsLatin.ttf", False),
    ("SubsetLatin.ttf", True),
    ("JoinOrderArabic.ttf", False),
    ("NotoSansArabicSubset.ttf", False),
    ("LiberationSansBold.ttf", False),
]

META = (b'<?xml version="1.0" encoding="UTF-8"?>\n'
        b'<metadata version="1.0">\n'
        b'  <uniqueid id="org.3sln.nome.woff.test.1" />\n'
        b'  <vendor name="nome" url="https://example.invalid/" />\n'
        b'</metadata>\n')
PRIV = b"nome woff gate: arbitrary private bytes, no meaning at all.\n"


def main(argv):
    try:
        from fontTools.ttLib import TTFont
    except ImportError:
        print("  SKIP fontTools is not installed")
        return 0
    from fontTools.ttLib.sfnt import WOFFFlavorData
    total = 0
    for name, extras in CASES:
        stem = os.path.splitext(name)[0]
        src = os.path.join(FONTS, name)

        f = TTFont(src)
        f.flavor = None
        sfnt = os.path.join(OUT, stem + ".sfnt")
        f.save(sfnt)
        f.close()

        f = TTFont(src)
        f.flavor = "woff"
        if extras:
            d = WOFFFlavorData()
            d.metaData = META
            d.privData = PRIV
            f.flavorData = d
        woff = os.path.join(OUT, stem + ".woff")
        f.save(woff)
        f.close()

        print("  %-28s %7d sfnt  %7d woff%s"
              % (stem, os.path.getsize(sfnt), os.path.getsize(woff),
                 "  + metadata and private data" if extras else ""))
        total += 1
    print("  %d pairs" % total)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
