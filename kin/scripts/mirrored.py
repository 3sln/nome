#!/usr/bin/env python3
"""Regenerate kin/mirrortable.kin: the Bidi_Mirrored property per code point.

    kin/scripts/mirrored.py test > kin/mirrortable.kin

UAX #9's L4: `a character is depicted by a mirrored glyph if and only if (a) the
resolved directionality of that character is R, and (b) the Bidi_Mirrored
property value of that character is Yes`. This is the second half -- the
property -- and `nome.bidi`'s `bd-mirrored` is the conjunction.

THE PROPERTY IS IN `UnicodeData.txt` AND NOT IN A DERIVED FILE, which is why
this generator parses a different shape from every other table's: field 9 of
the fifteen, `Y` or `N`, one line per code point. `BidiMirroring.txt` is the
file that says WHICH GLYPH to use and it is not vendored -- that is the
shaper's question and a separate item.

AND UnicodeData.txt HAS RANGE MARKERS, which a parser that reads one line at a
time gets wrong: a `<..., First>` line and a `<..., Last>` line stand for every
code point between them, and the CJK and Hangul blocks are written that way.
None of them is mirrored today, so the ranges contribute nothing -- and this
reads them anyway, because a generator that would be wrong if Unicode changed
is a generator that is wrong.

TWO OF THE CHECKS HERE CANNOT BE TURNED RED BY TODAY'S DATA, and that is what
they are for. A mutation that treats a `First>` line as an ordinary code point
survives, and so does one that drops the requirement that a range's two ends
agree about the property -- because no range in this file is mirrored at either
end. They are refusals about data that does not exist yet: the alternative to
the first is a block's worth of code points silently missing, and to the second
is taking one end's answer for a hundred thousand characters. The field check
above is the one a mutation DOES reach, and it reaches it by refusing to run --
reading field 8 instead of 9 stops the generator rather than shipping a wrong
table, which is the outcome this kind of validation exists for.
"""
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ucd

root = sys.argv[1]
path = os.path.join(root, "normalize", "UnicodeData.txt")

mirrored = {}
pending = None          # the code point a `First>` line opened
count = 0
for line in open(path, encoding="utf-8"):
    line = line.rstrip("\n")
    if not line:
        continue
    f = line.split(";")
    if len(f) < 10:
        raise SystemExit("mirrored.py: %r has %d fields, not fifteen"
                         % (line[:40], len(f)))
    cp = int(f[0], 16)
    name, flag = f[1], f[9]
    if flag not in ("Y", "N"):
        raise SystemExit("mirrored.py: Bidi_Mirrored is %r for U+%04X, which "
                         "is neither Y nor N" % (flag, cp))
    if name.endswith(", First>"):
        pending = (cp, flag)
        continue
    if name.endswith(", Last>"):
        if pending is None:
            raise SystemExit("mirrored.py: a `Last>` line with no `First>`")
        start, startflag = pending
        pending = None
        if startflag != flag:
            raise SystemExit("mirrored.py: a range whose ends disagree about "
                             "Bidi_Mirrored")
        if flag == "Y":
            for c in range(start, cp + 1):
                mirrored[c] = "Yes"
                count += 1
        continue
    if flag == "Y":
        mirrored[cp] = "Yes"
        count += 1
if pending is not None:
    raise SystemExit("mirrored.py: a `First>` line with no `Last>`")
if count < 500:
    raise SystemExit("mirrored.py: only %d mirrored code points; Unicode has "
                     "about 570. A parser that read the wrong field would "
                     "find none, and one that read a neighbouring field would "
                     "find the wrong ones." % count)

COMBOS = [("No",), ("Yes",)]
ORDER = [c[0] for c in COMBOS]
rows = ucd.to_ranges(mirrored, ORDER)
ucd.emit("nome.mirrortable", "mr", rows, COMBOS,
         ["UAX #9 L4's Bidi_Mirrored property per code point, as RANGES.",
          "",
          "`A character is depicted by a mirrored glyph if and only if (a) the",
          "resolved directionality of that character is R, and (b) the",
          "Bidi_Mirrored property value of that character is Yes.` This is (b);",
          "`nome.bidi`'s `bd-mirrored` is the conjunction, and WHICH glyph to",
          "use is `BidiMirroring.txt`'s answer and the shaper's question.",
          "",
          "%d code points are mirrored, which is a bracket, a parenthesis, an"
          % count,
          "angle or a mathematical operator in nearly every case -- and the",
          "table is ranges rather than a set because that is what every other",
          "Unicode table here is, and the search is emitted with it (D282)."],
         "kin/scripts/mirrored.py")
