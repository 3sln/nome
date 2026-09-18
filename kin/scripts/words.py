#!/usr/bin/env python3
"""Regenerate kin/wbtable.kin from the Unicode Character Database.

    kin/scripts/words.py test > kin/wbtable.kin

Two files feed it, and `kin/scripts/ucd.py` is the shape it shares with every
other generated Unicode table:

    words/WordBreakProperty.txt    Word_Break, the main property
    graphemes/emoji-data.txt       Extended_Pictographic, which WB3c needs

SIX CODE POINTS ARE BOTH `ALetter` AND `Extended_Pictographic`, which is why
the combination is a class of its own: WB3c joins a ZWJ to them and WB5 joins
them to letters, and a table that picked one property would lose the other.
"""
import sys
import os

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ucd

root = sys.argv[1]

#          class name       Word_Break            Extended_Pictographic
COMBOS = [("Other",         "Other",              False),
          ("CR",            "CR",                 False),
          ("LF",            "LF",                 False),
          ("Newline",       "Newline",            False),
          ("Extend",        "Extend",             False),
          ("Format",        "Format",             False),
          ("ZWJ",           "ZWJ",                False),
          ("RI",            "Regional_Indicator", False),
          ("Katakana",      "Katakana",           False),
          ("HebrewLetter",  "Hebrew_Letter",      False),
          ("ALetter",       "ALetter",            False),
          ("SingleQuote",   "Single_Quote",       False),
          ("DoubleQuote",   "Double_Quote",       False),
          ("MidNumLet",     "MidNumLet",          False),
          ("MidLetter",     "MidLetter",          False),
          ("MidNum",        "MidNum",             False),
          ("Numeric",       "Numeric",            False),
          ("ExtendNumLet",  "ExtendNumLet",       False),
          ("WSegSpace",     "WSegSpace",          False),
          ("ExtPict",       "Other",              True),
          ("ALetterPict",   "ALetter",            True)]

wb = ucd.read_map(root, "words/WordBreakProperty.txt")
pict = ucd.read_set(root, "graphemes/emoji-data.txt", "Extended_Pictographic")

points = {cp: (wb.get(cp, "Other"), cp in pict) for cp in set(wb) | pict}
cls = ucd.classify(points, COMBOS, "words.py")
names = [c[0] for c in COMBOS]

ucd.emit("nome.wbtable", "wb", ucd.to_ranges(cls, names), COMBOS,
         ["UAX #29's Word_Break class per code point, as RANGES.",
          "",
          "SIX CODE POINTS ARE BOTH `ALetter` AND `Extended_Pictographic`:",
          "WB3c joins a ZWJ to them and WB5 joins them to letters, so a table",
          "that picked one property would lose the other."],
         "kin/scripts/words.py")
