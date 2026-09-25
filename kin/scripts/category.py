#!/usr/bin/env python3
"""Regenerate kin/uctable.kin -- General_Category, for every code point.

    kin/scripts/category.py test > kin/uctable.kin

THE FIRST CALLER IS ::first-letter AND IT WILL NOT BE THE LAST. Every other
Unicode table here is the property ONE algorithm needed -- grapheme breaks,
word breaks, line breaks, bidi classes, scripts, East Asian width -- because
that is how they arrived. General_Category is different: it is the property
the other properties are defined against, and the specifications that reach
for it reach for it by name. css-pseudo-4 §2.2.1 gives the first letter as a
regular expression over `P`, `Zs`, `L`, `N`, `S`, `Ps` and `Pd`; css-text-3's
justification, `hanging-punctuation` and `text-transform` will each want a
different handful.

SO THE TABLE HOLDS THE THIRTY CLASSES AND NOT THE SEVEN SETS. A table that
answered `is this punctuation` would have to be regenerated for the next
caller, and a set folded into a table cannot be unfolded -- the UCD's own
grouping (`Lu` is a letter, `Pd` is punctuation) is in the NAMES, so a
consumer can have either.

`Cn` -- unassigned -- is the default and is left out, which is `ucd.py`'s
convention and here means the 970,000 code points nobody has assigned yet
cost nothing.
"""
import sys
import os
import hashlib

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ucd

root = sys.argv[1]

# The same file is under `test/linebreak` and `test/shape`, because each
# gate's corpus is self-contained. Two copies that drift would be worse than
# one, so the generator refuses to prefer one silently.
def digest(path):
    return hashlib.sha256(open(path, "rb").read()).hexdigest()


a = digest(os.path.join(root, "shape/DerivedGeneralCategory.txt"))
b = digest(os.path.join(root, "linebreak/DerivedGeneralCategory.txt"))
if a != b:
    raise SystemExit("category.py: the two copies of "
                     "DerivedGeneralCategory.txt have drifted apart (%s vs "
                     "%s). They are the same UCD file and must stay one."
                     % (a[:12], b[:12]))

# UAX #44 Table 12's abbreviations, in its own order: the default first
# because `ucd.classify` leaves the default out of the table, then the
# letters, marks, numbers, punctuation, symbols and separators.
ORDER = ["Cn", "Lu", "Ll", "Lt", "Lm", "Lo",
         "Mn", "Mc", "Me",
         "Nd", "Nl", "No",
         "Pc", "Pd", "Ps", "Pe", "Pi", "Pf", "Po",
         "Sm", "Sc", "Sk", "So",
         "Zs", "Zl", "Zp",
         "Cc", "Cf", "Cs", "Co"]

# A class here IS its property value, which is the simplest a `combos` list
# gets: `ucd.classify` folds several properties into one class and this folds
# one into one, so the list is the order rather than a mapping.
COMBOS = [(name, name) for name in ORDER]

points = {}
seen = set()
for first, last, value in ucd.ranges(root,
                                     "shape/DerivedGeneralCategory.txt"):
    seen.add(value)
    for cp in range(first, last + 1):
        points[cp] = (value,)
if len(seen) != len(COMBOS):
    raise SystemExit("category.py: the UCD has %d categories and this "
                     "generator lists %d -- %s" %
                     (len(seen), len(COMBOS),
                      sorted(seen ^ {c[0] for c in COMBOS})))

names = [c[0] for c in COMBOS]
cls = ucd.classify(points, COMBOS, "category.py")
rows = ucd.to_ranges(cls, names)

ucd.emit("nome.uctable", "uc", rows, COMBOS, [
    "General_Category (UAX #44), for every assigned code point.",
    "",
    "THE THIRTY CLASSES AND NOT A HANDFUL OF SETS. This is the property the",
    "other Unicode properties are defined against, and the specifications",
    "that reach for it name the classes: css-pseudo-4 §2.2.1's first letter",
    "is `(P (Zs|P)*)? (L|N|S) ((Zs|P-(Ps|Pd))* (P-(Ps|Pd))?`, which wants",
    "`P` as a group, `Ps` and `Pd` out of it, and `L`, `N`, `S` and `Zs` by",
    "themselves. A table that answered one consumer's question would have",
    "to be regenerated for the next.",
    "",
    "`Cn` is unassigned and is the default, so the code points nobody has",
    "assigned cost nothing.",
], "kin/scripts/category.py")
