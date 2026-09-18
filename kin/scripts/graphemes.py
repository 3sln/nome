#!/usr/bin/env python3
"""Regenerate kin/gbtable.kin from the Unicode Character Database.

    kin/scripts/graphemes.py test/graphemes > kin/gbtable.kin

UAX #29's grapheme cluster rules are a small state machine over a per-code-point
CLASS, and this builds the class table. Four UCD files feed it and each supplies
something the others do not:

    GraphemeBreakProperty.txt   Grapheme_Cluster_Break, the main property
    emoji-data.txt              Extended_Pictographic, which GB11 needs
    DerivedCoreProperties.txt   InCB, which GB9c needs
    GraphemeBreakTest.txt       the official conformance test, used by the gate

ONE CLASS PER CODE POINT, and the three properties are folded into it here
rather than carried separately. They are not independent -- a code point with
`InCB=Linker` is also `Grapheme_Cluster_Break=Extend`, and one that is
`Extended_Pictographic` is `Other` -- so a single class with the combinations
that actually occur is smaller than three tables and cannot disagree with
itself. The generator ASSERTS the combinations it sees are the ones it knows.

THE TABLE IS RANGES, not code points. 1.1 million code points and a few
thousand ranges, so a binary search over ranges is the whole lookup.
"""
import re
import sys
import os

ucd = sys.argv[1]


def read_ranges(path, want):
    """(first, last, value) for every line whose field 1 is in `want`."""
    out = []
    for line in open(os.path.join(ucd, path), encoding="utf-8"):
        line = line.split("#", 1)[0].strip()
        if not line:
            continue
        parts = [p.strip() for p in line.split(";")]
        if len(parts) < 2:
            continue
        cps, value = parts[0], parts[1]
        if value not in want:
            continue
        if ".." in cps:
            a, b = cps.split("..")
        else:
            a = b = cps
        out.append((int(a, 16), int(b, 16), value))
    return out


def read_incb(path):
    """InCB is a three-field line: `cps ; InCB ; value`."""
    out = []
    for line in open(os.path.join(ucd, path), encoding="utf-8"):
        line = line.split("#", 1)[0].strip()
        if not line:
            continue
        parts = [p.strip() for p in line.split(";")]
        if len(parts) != 3 or parts[1] != "InCB":
            continue
        cps, value = parts[0], parts[2]
        if value == "None":
            continue
        if ".." in cps:
            a, b = cps.split("..")
        else:
            a = b = cps
        out.append((int(a, 16), int(b, 16), value))
    return out


GCB = ["CR", "LF", "Control", "Extend", "ZWJ", "Regional_Indicator",
       "Prepend", "SpacingMark", "L", "V", "T", "LV", "LVT"]

# THE CLASS IS A COMBINATION, not a property. `Grapheme_Cluster_Break`,
# `Extended_Pictographic` and `InCB` are three properties and the rules need
# all three, but they co-occur in only a handful of ways -- so one class per
# OBSERVED COMBINATION is one integer per range instead of three, and
# `nome.graphemes` projects a class back onto whichever property a rule asks
# for.
#
# THE COMBINATIONS ARE LISTED AND NOT DERIVED, and the generator refuses to
# run on one it does not know. The first version asserted that an InCB=Linker
# is always GCB=Extend, which was true through Unicode 15 and is false in 18:
# three Zanabazar Square letters are InCB=Linker with GCB=Other. A rule that
# folded them onto Extend would have silently changed how they break.
#
#   class name          GCB                  ExtPict  InCB
COMBOS = [
    ("Other",           "Other",             False,   None),
    ("CR",              "CR",                False,   None),
    ("LF",              "LF",                False,   None),
    ("Control",         "Control",           False,   None),
    ("Extend",          "Extend",            False,   None),
    ("ZWJ",             "ZWJ",               False,   None),
    ("RI",              "Regional_Indicator", False,  None),
    ("Prepend",         "Prepend",           False,   None),
    ("SpacingMark",     "SpacingMark",       False,   None),
    ("L",               "L",                 False,   None),
    ("V",               "V",                 False,   None),
    ("T",               "T",                 False,   None),
    ("LV",              "LV",                False,   None),
    ("LVT",             "LVT",               False,   None),
    ("ExtPict",         "Other",             True,    None),
    ("Consonant",       "Other",             False,   "Consonant"),
    ("ExtendInCB",      "Extend",            False,   "Extend"),
    ("ZWJInCB",         "ZWJ",               False,   "Extend"),
    ("Linker",          "Extend",            False,   "Linker"),
    ("LinkerOther",     "Other",             False,   "Linker"),
]
CLASSES = [c[0] for c in COMBOS]
BY_COMBO = {(g, p, i): n for n, g, p, i in COMBOS}

gcb = {}
for a, b, v in read_ranges("GraphemeBreakProperty.txt", set(GCB)):
    for cp in range(a, b + 1):
        gcb[cp] = v

pict = set()
for a, b, _ in read_ranges("emoji-data.txt", {"Extended_Pictographic"}):
    pict.update(range(a, b + 1))

incb = {}
for a, b, v in read_incb("DerivedCoreProperties.txt"):
    for cp in range(a, b + 1):
        incb[cp] = v

# --- fold the three into one class, asserting the combinations --------------
#
# Every combination this sees must be one it knows. A new Unicode version that
# introduced, say, an InCB=Linker that was not GCB=Extend would stop the
# generator rather than produce a table that quietly disagreed with UAX #29.
cls = {}
seen = set()
for cp in set(gcb) | pict | set(incb):
    combo = (gcb.get(cp, "Other"), cp in pict, incb.get(cp))
    seen.add(combo)
    if combo not in BY_COMBO:
        raise SystemExit(
            "graphemes.py: U+%04X has the combination "
            "(GCB=%s, Extended_Pictographic=%s, InCB=%s), which this "
            "generator does not know. Add it to COMBOS after checking what "
            "UAX #29 says about it -- do not fold it onto a neighbour."
            % (cp, combo[0], combo[1], combo[2]))
    name = BY_COMBO[combo]
    if name != "Other":
        cls[cp] = name

# --- ranges -----------------------------------------------------------------
rows = []
for cp in sorted(cls):
    c = CLASSES.index(cls[cp])
    if rows and rows[-1][1] == cp - 1 and rows[-1][2] == c:
        rows[-1][1] = cp
    else:
        rows.append([cp, cp, c])

print(";; GENERATED by kin/scripts/graphemes.py -- do not edit.")
print(";;")
print(";; UAX #29's Grapheme_Cluster_Break class per code point, as RANGES.")
print(";; 1.1 million code points and %d ranges, so a binary search over the" % len(rows))
print(";; ranges is the whole lookup -- and `Other` is class 0, so the code")
print(";; points with no entry at all are the ones that need none.")
print(";;")
print(";; THE CLASS IS A COMBINATION of the three properties the rules need --")
print(";; Grapheme_Cluster_Break, Extended_Pictographic (GB11) and InCB")
print(";; (GB9c) -- because they co-occur in only a handful of ways. One")
print(";; integer per range instead of three tables, and `nome.graphemes`")
print(";; projects a class back onto whichever property a rule asks for.")
print(";;")
print(";; THE COMBINATIONS ARE LISTED AND NOT DERIVED. The generator refuses")
print(";; to run on one it does not know, which is how Unicode 18's three")
print(";; Zanabazar Square InCB=Linker letters with GCB=Other were found: the")
print(";; rule that an InCB=Linker is always GCB=Extend held through Unicode")
print(";; 15 and does not hold now.")
print(";;")
print(";; The classes, in order, as (Grapheme_Cluster_Break,")
print(";; Extended_Pictographic, InCB):")
for i, (n, g, p, ib) in enumerate(COMBOS):
    print(";;   %2d %-14s %-20s %-6s %s" % (i, n, g, p, ib))
print("(ns nome.gbtable")
print("  (:require [nome.lang :refer [I32]]")
print("            [kin.lang :refer [defdata]]))")
print()
print(";; first, last, class")
print("(defdata ^:pub gb-ranges")
print("  :emitter kin.lang/flat-array")
print("  :stride 3")
print("  :data [", end="")
for i, (a, b, c) in enumerate(rows):
    print(("\n         " if i else "") + "%d %d %d" % (a, b, c), end="")
print("]")
print("  :accessors {^I32 gb-range-count [^I32 ignored]")
print("              ^I32 gb-range-at [^I32 ignored ^I32 row ^I32 field]})")
