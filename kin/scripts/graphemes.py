#!/usr/bin/env python3
"""Regenerate kin/gbtable.kin from the Unicode Character Database.

    kin/scripts/graphemes.py test > kin/gbtable.kin

Three property files feed it and each supplies something the others do not;
`kin/scripts/ucd.py` is the shape it shares with every other generated table.

    graphemes/GraphemeBreakProperty.txt   Grapheme_Cluster_Break
    graphemes/emoji-data.txt              Extended_Pictographic, for GB11
    graphemes/DerivedCoreProperties.txt   InCB, for GB9c

THE COMBINATIONS ARE LISTED AND NOT DERIVED. The first version asserted that
an `InCB=Linker` is always `GCB=Extend`, which was true through Unicode 15 and
is false in 18: three Zanabazar Square letters are `InCB=Linker` with
`GCB=Other`. A rule that folded them onto Extend would have silently changed
how they break under every rule except GB9c.
"""
import sys
import os

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ucd

root = sys.argv[1]

#          class name       GCB                   ExtPict  InCB
COMBOS = [("Other",         "Other",              False,   None),
          ("CR",            "CR",                 False,   None),
          ("LF",            "LF",                 False,   None),
          ("Control",       "Control",            False,   None),
          ("Extend",        "Extend",             False,   None),
          ("ZWJ",           "ZWJ",                False,   None),
          ("RI",            "Regional_Indicator", False,   None),
          ("Prepend",       "Prepend",            False,   None),
          ("SpacingMark",   "SpacingMark",        False,   None),
          ("L",             "L",                  False,   None),
          ("V",             "V",                  False,   None),
          ("T",             "T",                  False,   None),
          ("LV",            "LV",                 False,   None),
          ("LVT",           "LVT",                False,   None),
          ("ExtPict",       "Other",              True,    None),
          ("Consonant",     "Other",              False,   "Consonant"),
          ("ExtendInCB",    "Extend",             False,   "Extend"),
          ("ZWJInCB",       "ZWJ",                False,   "Extend"),
          ("Linker",        "Extend",             False,   "Linker"),
          ("LinkerOther",   "Other",              False,   "Linker")]

GCB = {"CR", "LF", "Control", "Extend", "ZWJ", "Regional_Indicator",
       "Prepend", "SpacingMark", "L", "V", "T", "LV", "LVT"}

gcb = ucd.read_map(root, "graphemes/GraphemeBreakProperty.txt", want=GCB)
pict = ucd.read_set(root, "graphemes/emoji-data.txt", "Extended_Pictographic")
# InCB is a three-field line: `cps ; InCB ; value`, so the property name is in
# field 1 and the value in field 2.
# `DerivedCoreProperties.txt` carries a dozen properties, so the read filters
# on the NAME as well as the value -- reading it without that mixes InCB with
# `Alphabetic`, `Math` and the rest.
incb = ucd.read_map(root, "graphemes/DerivedCoreProperties.txt",
                    named="InCB", want={"Consonant", "Extend", "Linker"})

points = {cp: (gcb.get(cp, "Other"), cp in pict, incb.get(cp))
          for cp in set(gcb) | pict | set(incb)}
cls = ucd.classify(points, COMBOS, "graphemes.py")
names = [c[0] for c in COMBOS]

ucd.emit("nome.gbtable", "gb", ucd.to_ranges(cls, names), COMBOS,
         ["UAX #29's Grapheme_Cluster_Break class per code point, as RANGES.",
          "",
          "The rule that an `InCB=Linker` is always `GCB=Extend` held through",
          "Unicode 15 and does not hold now -- three Zanabazar Square letters",
          "are `InCB=Linker` with `GCB=Other`, and folding them onto Extend",
          "would change how they break under every rule except GB9c."],
         "kin/scripts/graphemes.py")
