#!/usr/bin/env python3
"""Regenerate kin/lbtable.kin from the Unicode Character Database.

    kin/scripts/linebreak.py test > kin/lbtable.kin

THE DEFAULTS ARE IN A DIFFERENT FILE FROM THE PROPERTY, and the prose summary
of them is WRONG. `LineBreak.txt` states its per-block defaults in English:

    #  - All unassigned code points in the following Plane 1 ranges, whether
    #      inside or outside of allocated blocks, also default to "ID":
    #         Plane 1 range:                      U+1F000..U+1FAFF

`DerivedLineBreak.txt` states the same defaults in `# @missing:` lines, and
they are not the same ranges:

    # @missing: 1F000..1F7FF; Ideographic
    # @missing: 1F900..1FAFF; Ideographic

Supplemental Arrows-C, U+1F800..U+1F8FF, is in the prose range and not in the
machine-readable one -- and `LineBreakTest.txt` sides with the machine-readable
one: it calls U+1F8FF `XX_ExtPictUnassigned` and breaks it like a letter. A
generator that believed the prose fails 71 of Unicode's own cases, which is
how this was found.

So the class comes from `DerivedLineBreak.txt`, whose `@missing` lines are the
defaults and whose entries are laid over them. `LineBreak.txt` is still
vendored and still read, as a CROSS-CHECK: the two files must agree on every
code point either one lists explicitly, or this generator refuses to run.

FIVE PROPERTIES GO INTO ONE TABLE, because the rules need them together and a
second lookup per character is a second binary search:

    class    the Line_Break property, UNRESOLVED -- LB1 is applied at
             runtime, so that `line-break: loose` can resolve CJ to ID
             rather than NS when the tailoring arrives
    flags    1  General_Category is Mn or Mc   (LB1's SA resolution)
             2  General_Category is Pi         (LB15a, LB19)
             4  General_Category is Pf         (LB15b, LB19)
             8  Extended_Pictographic and Cn   (LB30b)
            16  East_Asian_Width is W, F or H  (LB19a, LB30)
"""
import sys
import os
import re
import hashlib

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ucd

root = sys.argv[1]

CLASSES = [
    "XX", "AI", "AK", "AL", "AP", "AS", "B2", "BA", "BB", "BK", "CB", "CJ",
    "CL", "CM", "CP", "CR", "EB", "EM", "EX", "GL", "H2", "H3", "HH", "HL",
    "HY", "ID", "IN", "IS", "JL", "JT", "JV", "LF", "NL", "NS", "NU", "OP",
    "PO", "PR", "QU", "RI", "SA", "SG", "SP", "SY", "VF", "VI", "WJ", "ZW",
    "ZWJ",
]
NUM = {name: i for i, name in enumerate(CLASSES)}

# --- the same file, vendored twice, must be the same file --------------------
#
# `emoji-data.txt` is also under `test/graphemes` and `EastAsianWidth.txt` also
# under `test/script`, because each gate's corpus is self-contained. Two copies
# that drift would be worse than one copy read from a neighbour, so they are
# compared here.
def digest(path):
    return hashlib.sha256(open(path, "rb").read()).hexdigest()

for mine, theirs in (("linebreak/emoji-data.txt", "graphemes/emoji-data.txt"),
                     ("linebreak/EastAsianWidth.txt",
                      "script/EastAsianWidth.txt"),
                     ("linebreak/PropertyValueAliases.txt",
                      "script/PropertyValueAliases.txt")):
    a, b = digest(os.path.join(root, mine)), digest(os.path.join(root, theirs))
    if a != b:
        raise SystemExit("linebreak.py: %s and %s have drifted apart (%s vs "
                         "%s). They are the same UCD file and must stay one."
                         % (mine, theirs, a[:12], b[:12]))

# --- the long names the @missing lines use -----------------------------------
long = {}
for line in open(os.path.join(root, "linebreak/PropertyValueAliases.txt"),
                 encoding="utf-8"):
    line = line.split("#", 1)[0].strip()
    if not line:
        continue
    p = [x.strip() for x in line.split(";")]
    if p[0] != "lb" or len(p) < 3:
        continue
    for name in p[1:]:
        long[name] = p[1]
if len(long) < 48:
    raise SystemExit("linebreak.py: only %d Line_Break aliases found" % len(long))

def number(name):
    short = long.get(name, name)
    if short not in NUM:
        raise SystemExit("linebreak.py: %r is not a Line_Break class" % name)
    return short

# --- the defaults, out of the `@missing` lines -------------------------------
path = os.path.join(root, "linebreak/DerivedLineBreak.txt")
missing = re.compile(r"^#\s*@missing:\s*([0-9A-Fa-f]+)\.\.([0-9A-Fa-f]+);\s*(\S+)")
cls = {}
defaults = 0
for line in open(path, encoding="utf-8"):
    m = missing.match(line)
    if not m:
        continue
    defaults += 1
    a, b = int(m.group(1), 16), int(m.group(2), 16)
    value = number(m.group(3))
    for cp in range(a, b + 1):
        cls[cp] = value
if defaults < 9:
    raise SystemExit("linebreak.py: only %d `@missing:` lines found; the file "
                     "has ten, and they are the block defaults. They are "
                     "comments, so a parser that drops comments drops them."
                     % defaults)

# --- the explicit entries, over the top --------------------------------------
explicit = 0
for a, b, value in ucd.ranges(root, "linebreak/DerivedLineBreak.txt"):
    explicit += 1
    v = number(value)
    for cp in range(a, b + 1):
        cls[cp] = v

# --- and the source file, as a cross-check -----------------------------------
#
# The two files disagree about the DEFAULTS on purpose (see the docstring).
# They must not disagree about anything either one states outright.
listed = 0
for a, b, value in ucd.ranges(root, "linebreak/LineBreak.txt"):
    v = number(value)
    for cp in range(a, b + 1):
        listed += 1
        if cls.get(cp, "XX") != v:
            raise SystemExit(
                "linebreak.py: LineBreak.txt says U+%04X is %s and "
                "DerivedLineBreak.txt says %s. The two vendored files are "
                "different Unicode versions." % (cp, v, cls.get(cp, "XX")))
if listed < 100000:
    raise SystemExit("linebreak.py: LineBreak.txt only listed %d code points"
                     % listed)

# --- the flags ---------------------------------------------------------------
flags = {}

def mark(cp, bit):
    flags[cp] = flags.get(cp, 0) | bit

gc = {}
for a, b, value in ucd.ranges(root, "linebreak/DerivedGeneralCategory.txt"):
    for cp in range(a, b + 1):
        gc[cp] = value
for cp, value in gc.items():
    if value in ("Mn", "Mc"):
        mark(cp, 1)
    if value == "Pi":
        mark(cp, 2)
    if value == "Pf":
        mark(cp, 4)
for a, b, value in ucd.ranges(root, "linebreak/emoji-data.txt",
                              want={"Extended_Pictographic"}):
    for cp in range(a, b + 1):
        if gc.get(cp, "Cn") == "Cn":
            mark(cp, 8)
for a, b, value in ucd.ranges(root, "linebreak/EastAsianWidth.txt",
                              want={"W", "F", "H"}):
    for cp in range(a, b + 1):
        mark(cp, 16)
# AND A SECOND EAST ASIAN SET, because css-text-3 and UAX #14 do not want the
# same one: LB19a and LB30 read W, F or H, and css-text-3 §5.2's suffix and
# prefix rules read "the East Asian Width property Ambiguous, Fullwidth, or
# Wide". H and A are in one set each, so one bit cannot serve both.
for a, b, value in ucd.ranges(root, "linebreak/EastAsianWidth.txt",
                              want={"A", "F", "W"}):
    for cp in range(a, b + 1):
        mark(cp, 32)

# --- the rows ----------------------------------------------------------------
keys = set(cls) | set(flags)
rows = []
for cp in sorted(keys):
    v = (NUM[cls.get(cp, "XX")], flags.get(cp, 0))
    if v == (0, 0):
        continue
    if rows and rows[-1][1] == cp - 1 and rows[-1][2] == v[0] \
            and rows[-1][3] == v[1]:
        rows[-1][1] = cp
    else:
        rows.append([cp, cp, v[0], v[1]])

print(";; GENERATED by kin/scripts/linebreak.py -- do not edit.")
print(";;")
print(";; UAX #14's Line_Break per code point, as RANGES, with the five other")
print(";; properties the rules need packed beside it -- four of UAX #14's own")
print(";; and one css-text-3 asks for.")
print(";;")
print(";; THE DEFAULTS ARE IN A DIFFERENT FILE FROM THE PROPERTY, and the")
print(";; prose summary of them is wrong. `LineBreak.txt` says in English that")
print(";; unassigned code points in U+1F000..U+1FAFF default to ID;")
print(";; `DerivedLineBreak.txt` says U+1F000..U+1F7FF and U+1F900..U+1FAFF,")
print(";; leaving Supplemental Arrows-C out -- and `LineBreakTest.txt` agrees")
print(";; with the second. %d `@missing:` lines were read, then %d entries laid" % (defaults, explicit))
print(";; over them, and every one of the %d code points `LineBreak.txt` lists" % listed)
print(";; outright was checked against the result.")
print(";;")
print(";; THE CLASS IS UNRESOLVED. LB1 folds AI, SG and XX into AL, SA into")
print(";; CM or AL by General_Category, and CJ into NS -- but `line-break:")
print(";; loose` wants CJ as ID, so the fold happens at runtime.")
print(";;")
print(";; flags: 1 Mn or Mc, 2 Pi, 4 Pf, 8 Extended_Pictographic and Cn,")
print(";;        16 East_Asian_Width in W, F, H (UAX #14's LB19a and LB30),")
print(";;        32 East_Asian_Width in A, F, W (css-text-3 §5.2's suffixes")
print(";;           and prefixes, which is a DIFFERENT set: H in one, A in")
print(";;           the other)")
print(";;")
print(";; %d ranges." % len(rows))
print("(ns nome.lbtable")
print("  (:require [nome.lang :refer [I32]]")
print("            [kin.lang :refer [defdata]]))")
print()
print(";; first, last, class, flags")
print("(defdata ^:pub lb-ranges")
print("  :emitter kin.lang/flat-array")
print("  :stride 4")
print("  :data [", end="")
for i, row in enumerate(rows):
    print(("\n         " if i else "") + "%d %d %d %d" % tuple(row), end="")
print("]")
print("  :accessors {^I32 lb-range-count [^I32 ignored]")
print("              ^I32 lb-range-at [^I32 ignored ^I32 row ^I32 field]})")

# --- each Latin-1 code point's row (D1072) -----------------------------------
low = []
for cp in range(256):
    r = -1
    for i, row in enumerate(rows):
        if row[0] <= cp <= row[1]:
            r = i
            break
    low.append(r)
print()
print(";; THE ROW OF EACH CODE POINT BELOW 256, -1 for one no range covers")
print(";; (D1072). Latin-1 is most of what a book breaks, and every class the")
print(";; rules ask for was a binary search of the ranges above -- a dozen")
print(";; probes a lookup, several lookups a break opportunity -- where this is")
print(";; one read. The ranges stay the answer; this is where they are.")
print("(defdata ^:pub lb-low")
print("  :emitter kin.lang/flat-array")
print("  :data [", end="")
for i in range(0, 256, 16):
    print(("\n         " if i else "") + " ".join("%d" % v for v in low[i:i + 16]), end="")
print("]")
print("  :accessors {^I32 lb-low-count [^I32 ignored]")
print("              ^I32 lb-low-at [^I32 ignored ^I32 cp]})")
