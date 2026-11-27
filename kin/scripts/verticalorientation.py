#!/usr/bin/env python3
"""Regenerate kin/votable.kin: UAX #50's Vertical_Orientation per code point.

    kin/scripts/verticalorientation.py test > kin/votable.kin

css-writing-modes-4 5.1 (`text-orientation: mixed`) sets each character
upright or sideways BY THIS PROPERTY: `U` and `Tu` upright, `R` sideways, and
`Tr` upright through the font's vertical alternate where it has one and
rotated where it does not. The file is UAX #50's own data file, vendored at
the same Unicode version as every other table here (18.0.0).

THE DEFAULT IS `R`, AND THE FILE SAYS SO IN A COMMENT: `# @missing:
0000..10FFFF; R`. That makes `R` class 0, so the 1.1 million code points that
are rotated -- Latin, Arabic, every unassigned plane -- cost no row, and the
rows are the upright CJK, Hangul and symbol blocks (unassigned code points in
them included: UAX #50 assigns a block's default, which is why the file lists
reserved ranges). A generator that took the default from anywhere but the
file would be one that went wrong the year Unicode changed it, so the
`@missing` line is read and REQUIRED to name `R`.

AND THE FOUR VALUES ARE LISTED: a fifth would stop the generator rather than
fold onto a neighbour (ucd.py's discipline).
"""
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ucd

root = sys.argv[1]
path = os.path.join("wm", "VerticalOrientation.txt")
text = open(os.path.join(root, path), encoding="utf-8").read()

head = text.splitlines()[0]
if not re.match(r"# VerticalOrientation-18\.0\.0\.txt$", head):
    raise SystemExit("verticalorientation.py: %r is not Unicode 18.0.0's file; "
                     "every other table here is 18.0.0" % head)
missing = re.findall(r"^# @missing: ([0-9A-F.]+); (\w+)", text, re.M)
if missing != [("0000..10FFFF", "R")]:
    raise SystemExit("verticalorientation.py: the file's default is %r, not "
                     "R over every code point -- class 0 would be wrong"
                     % (missing,))

COMBOS = [("R",), ("U",), ("Tu",), ("Tr",)]
ORDER = [c[0] for c in COMBOS]
values = {}
counts = {name: 0 for name in ORDER}
for a, b, v in ucd.ranges(root, path):
    if v not in ORDER:
        raise SystemExit("verticalorientation.py: U+%04X has %r, which is not "
                         "one of UAX #50's four values" % (a, v))
    for cp in range(a, b + 1):
        if cp in values:
            raise SystemExit("verticalorientation.py: U+%04X is listed twice" % cp)
        counts[v] += b + 1 - a if cp == a else 0
        if v != "R":
            values[cp] = v
# Spot checks the specification itself states (UAX #50 section 3 and 5).
for cp, want in [(0x0041, "R"), (0x65E5, "U"), (0x3001, "Tu"),
                 (0x300C, "Tr"), (0xAC00, "U"), (0xFF08, "Tr"),
                 (0x30FC, "Tr"), (0x0030, "R"), (0x1F600, "U")]:
    got = values.get(cp, "R")
    if got != want:
        raise SystemExit("verticalorientation.py: U+%04X reads %s, and UAX #50 "
                         "gives %s" % (cp, got, want))
if counts["U"] < 100000:
    raise SystemExit("verticalorientation.py: only %d upright code points; "
                     "the CJK blocks alone are more" % counts["U"])

rows = ucd.to_ranges(values, ORDER)
ucd.emit("nome.votable", "vo", rows, COMBOS,
         ["UAX #50's Vertical_Orientation per code point, as RANGES.",
          "",
          "css-writing-modes-4 5.1: under `text-orientation: mixed` a",
          "character of class U or Tu is set UPRIGHT, R is set SIDEWAYS",
          "(rotated 90 degrees clockwise), and Tr is upright through the",
          "font's vertical alternate (`vert`) where it has one and sideways",
          "where it does not. `nome.vertical` reads it.",
          "",
          "Code points by value: %d U, %d Tu, %d Tr; the rest R, the"
          % (counts["U"], counts["Tu"], counts["Tr"]),
          "default the file's own `@missing` line names."],
         "kin/scripts/verticalorientation.py")
