#!/usr/bin/env python3
"""Regenerate kin/bctable.kin from the Unicode Character Database.

    kin/scripts/bidi.py test > kin/bctable.kin

THE `@missing` LINES ARE LOAD-BEARING AND THEY ARE COMMENTS. Most UCD files
default everything unlisted to one value; `DerivedBidiClass.txt` defaults it
by BLOCK -- an unassigned code point in the Hebrew range is `R` and one in an
Arabic range is `AL`, not `L` -- and it says so in twenty-three `# @missing:`
lines that an ordinary parser throws away with the rest of the comments.

A generator that ignored them would give every unassigned code point in those
blocks the wrong direction, which is invisible in any test that uses only
assigned characters. So they are read first, applied over their ranges, and
the explicit entries overlaid on top.
"""
import sys
import os
import re

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ucd

root = sys.argv[1]

# The long names `DerivedBidiClass.txt` uses, in nome's class order. `L` is 0
# because it is the overall default and therefore the one a code point with no
# range needs no entry for.
NAMES = [
    ("L", "Left_To_Right"), ("R", "Right_To_Left"),
    ("AL", "Arabic_Letter"), ("EN", "European_Number"),
    ("ES", "European_Separator"), ("ET", "European_Terminator"),
    ("AN", "Arabic_Number"), ("CS", "Common_Separator"),
    ("NSM", "Nonspacing_Mark"), ("BN", "Boundary_Neutral"),
    ("B", "Paragraph_Separator"), ("S", "Segment_Separator"),
    ("WS", "White_Space"), ("ON", "Other_Neutral"),
    ("LRE", "Left_To_Right_Embedding"), ("LRO", "Left_To_Right_Override"),
    ("RLE", "Right_To_Left_Embedding"), ("RLO", "Right_To_Left_Override"),
    ("PDF", "Pop_Directional_Format"), ("LRI", "Left_To_Right_Isolate"),
    ("RLI", "Right_To_Left_Isolate"), ("FSI", "First_Strong_Isolate"),
    ("PDI", "Pop_Directional_Isolate"),
]
SHORT = {long: short for short, long in NAMES}
SHORT.update({short: short for short, _ in NAMES})
COMBOS = [(short,) for short, _ in NAMES]
ORDER = [c[0] for c in COMBOS]

path = os.path.join(root, "bidi/DerivedBidiClass.txt")

# --- the defaults, from the comments ----------------------------------------
cls = {}
missing = re.compile(r"^#\s*@missing:\s*([0-9A-Fa-f]+)\.\.([0-9A-Fa-f]+);\s*(\S+)")
found = 0
for line in open(path, encoding="utf-8"):
    m = missing.match(line)
    if not m:
        continue
    found += 1
    a, b, value = int(m.group(1), 16), int(m.group(2), 16), m.group(3)
    if value not in SHORT:
        raise SystemExit("bidi.py: @missing names %r, which is not a bidi "
                         "class this generator knows" % value)
    for cp in range(a, b + 1):
        cls[cp] = SHORT[value]
if found < 20:
    raise SystemExit("bidi.py: only %d @missing lines found; the file has 24. "
                     "They are comments, so a parser that drops comments "
                     "drops the block defaults with them." % found)

# --- the explicit entries, over the top --------------------------------------
explicit = 0
for a, b, value in ucd.ranges(root, "bidi/DerivedBidiClass.txt"):
    if value not in SHORT:
        raise SystemExit("bidi.py: unknown bidi class %r" % value)
    explicit += 1
    for cp in range(a, b + 1):
        cls[cp] = SHORT[value]

# `L` needs no entry.
cls = {cp: v for cp, v in cls.items() if v != "L"}

rows = ucd.to_ranges(cls, ORDER)
ucd.emit("nome.bctable", "bc", rows, COMBOS,
         ["UAX #9's Bidi_Class per code point, as RANGES.",
          "",
          "THE `@missing` LINES ARE LOAD-BEARING AND THEY ARE COMMENTS.",
          "`DerivedBidiClass.txt` defaults unassigned code points BY BLOCK --",
          "one in the Hebrew range is `R` and one in an Arabic range is `AL`,",
          "not `L` -- in twenty-four `# @missing:` lines that an ordinary",
          "parser throws away. %d of them were read here, then %d explicit"
          % (found, explicit),
          "entries laid over the top."],
         "kin/scripts/bidi.py")
