#!/usr/bin/env python3
"""Regenerate kin/intable.kin: the Indic, Khmer and Myanmar shapers' data.

    kin/scripts/indictable.py test > kin/intable.kin

FOUR THINGS, all DATA the shapers in `kin/shape.kin` read:

  * THE CATEGORY AND POSITION OF EVERY CODE POINT the three shapers see.
    HarfBuzz 14.3.1's `gen-indic-table.py`, rule for rule: Unicode's
    Indic_Syllabic_Category and Indic_Positional_Category, kept only for the
    Indic, Khmer and Myanmar blocks (Blocks.txt) and two singles, mapped to
    the shapers' categories, then HarfBuzz's per-code-point overrides, then
    the matra positions each script reorders to. The numbers are HarfBuzz's
    (the machines' `export`s and `ot_position_t`), so a row reads against
    `hb-ot-shaper-indic-table.cc` without translation.

  * THE THREE SYLLABLE GRAMMARS, compiled to DFAs (`machine.py`):
    `hb-ot-shaper-indic-machine.rl`, `-khmer-machine.rl` and
    `-myanmar-machine.rl`, rule for rule, each checked against the rules
    read directly on a seeded corpus before anything is printed.

  * THE VOWEL CONSTRAINTS: Microsoft's `IndicShapingInvalidCluster.txt`
    (vendored from HarfBuzz 14.3.1's `src/ms-use`, MIT), the sequences of an
    independent vowel and a vowel sign that spell another vowel, which the
    Indic and USE shapers break with a dotted circle (HarfBuzz's
    `gen-vowel-constraints.py`: a shorter sequence that is a prefix of a
    longer one replaces it, and the circle goes before the last character).

The UCD files are Unicode 18.0.0 like every other table here.
"""
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import machine
import ucd

root = sys.argv[1]


def header(path, want):
    head = open(os.path.join(root, path), encoding="utf-8").readline()
    if not re.match(want, head):
        raise SystemExit("indictable.py: %s starts %r, not %s" % (path, head, want))


header("shape/IndicSyllabicCategory.txt", r"# IndicSyllabicCategory-18\.0\.0\.txt")
header("shape/IndicPositionalCategory.txt", r"# IndicPositionalCategory-18\.0\.0\.txt")
header("shape/Blocks.txt", r"# Blocks-18\.0\.0\.txt")
header("script/Scripts.txt", r"# Scripts-18\.0\.0\.txt")
header("shape/ms-use/IndicShapingInvalidCluster.txt", r"# IndicShapingInvalidCluster\.txt")
header("shape/DerivedGeneralCategory.txt", r"# DerivedGeneralCategory-18\.0\.0\.txt")

# ------------------------------------------------------------ the inputs
#
# gen-indic-table.py keeps a code point that the syllabic or positional file
# names (Blocks.txt only says where it is), in an allowed block or one of
# the two singles.

ALLOWED_SINGLES = [0x00A0, 0x25CC]
ALLOWED_BLOCKS = ["Basic Latin", "Latin-1 Supplement", "Devanagari", "Bengali",
                  "Gurmukhi", "Gujarati", "Oriya", "Tamil", "Telugu", "Kannada",
                  "Malayalam", "Myanmar", "Khmer", "Vedic Extensions",
                  "General Punctuation", "Superscripts and Subscripts",
                  "Devanagari Extended", "Myanmar Extended-B",
                  "Myanmar Extended-A", "Myanmar Extended-C"]

data = [{}, {}, {}]
for i, path in enumerate(("shape/IndicSyllabicCategory.txt",
                          "shape/IndicPositionalCategory.txt",
                          "shape/Blocks.txt")):
    for a, b, v in ucd.ranges(root, path):
        for u in range(a, b + 1):
            data[i][u] = v
DEFAULTS = ("Other", "Not_Applicable", "No_Block")
combined = {}
for i, d in enumerate(data):
    for u, v in d.items():
        if i == 2 and u not in combined:
            continue
        if u not in combined:
            combined[u] = list(DEFAULTS)
        combined[u][i] = v
combined = {k: v for k, v in combined.items()
            if k in ALLOWED_SINGLES or v[2] in ALLOWED_BLOCKS}

# ------------------------------------------------------------ the rules

CATEGORY_MAP = {
    "Other": "X", "Avagraha": "Symbol", "Bindu": "SM",
    "Brahmi_Joining_Number": "PLACEHOLDER", "Cantillation_Mark": "A",
    "Consonant": "C", "Consonant_Dead": "C", "Consonant_Final": "CM",
    "Consonant_Head_Letter": "C", "Consonant_Initial_Postfixed": "C",
    "Consonant_Killer": "M", "Consonant_Medial": "CM",
    "Consonant_Placeholder": "PLACEHOLDER", "Consonant_Preceding_Repha": "Repha",
    "Consonant_Prefixed": "X", "Consonant_Subjoined": "CM",
    "Consonant_Succeeding_Repha": "CM", "Consonant_With_Stacker": "CS",
    "Gemination_Mark": "SM", "Invisible_Stacker": "H", "Joiner": "ZWJ",
    "Modifying_Letter": "X", "Non_Joiner": "ZWNJ", "Nukta": "N",
    "Number": "PLACEHOLDER", "Number_Joiner": "PLACEHOLDER",
    "Pure_Killer": "M", "Register_Shifter": "RS", "Syllable_Modifier": "SM",
    "Tone_Letter": "X", "Tone_Mark": "N", "Virama": "H", "Visarga": "SM",
    "Vowel": "V", "Vowel_Dependent": "M", "Vowel_Independent": "V",
}
POSITION_MAP = {
    "Not_Applicable": "END", "Left": "PRE_C", "Top": "ABOVE_C",
    "Bottom": "BELOW_C", "Right": "POST_C",
    "Bottom_And_Right": "POST_C", "Left_And_Right": "POST_C",
    "Top_And_Bottom": "BELOW_C", "Top_And_Bottom_And_Left": "BELOW_C",
    "Top_And_Bottom_And_Right": "POST_C", "Top_And_Left": "ABOVE_C",
    "Top_And_Left_And_Right": "POST_C", "Top_And_Right": "POST_C",
    "Overstruck": "AFTER_MAIN", "Visual_order_left": "PRE_M",
}
CATEGORY_OVERRIDES = {}
for u in range(0xFE00, 0xFE10):
    CATEGORY_OVERRIDES[u] = "VS"
for u in (0x2015, 0x2022, 0x25FB, 0x25FC, 0x25FD, 0x25FE):
    CATEGORY_OVERRIDES[u] = "PLACEHOLDER"
for u in (0x0930, 0x09B0, 0x09F0, 0x0A30, 0x0AB0, 0x0B30, 0x0BB0, 0x0C30,
          0x0CB0, 0x0D30):
    CATEGORY_OVERRIDES[u] = "Ra"
CATEGORY_OVERRIDES.update({0x0953: "SM", 0x0954: "SM", 0x0A40: "MPst",
                           0x0A72: "C", 0x0A73: "C"})
for u in range(0x1CE2, 0x1CE9):
    CATEGORY_OVERRIDES[u] = "A"
CATEGORY_OVERRIDES[0x1CED] = "A"
for u in list(range(0xA8F2, 0xA8F8)) + [0x1CE9, 0x1CEA, 0x1CEB, 0x1CEC, 0x1CEE,
                                         0x1CEF, 0x1CF0, 0x1CF1]:
    CATEGORY_OVERRIDES[u] = "Symbol"
CATEGORY_OVERRIDES.update({
    0x0A51: "M", 0x11301: "SM", 0x11302: "SM", 0x11303: "SM", 0x1133B: "N",
    0x1133C: "N", 0x0AFB: "N", 0x0B55: "N", 0x09FC: "PLACEHOLDER",
    0x0C80: "PLACEHOLDER", 0x0D04: "PLACEHOLDER", 0x25CC: "DOTTEDCIRCLE",
    # Khmer
    0x179A: "Ra", 0x17CC: "Robatic", 0x17C9: "Robatic", 0x17CA: "Robatic",
    0x17C6: "Xgroup", 0x17CB: "Xgroup", 0x17CD: "Xgroup", 0x17CE: "Xgroup",
    0x17CF: "Xgroup", 0x17D0: "Xgroup", 0x17D1: "Xgroup",
    0x17C7: "Ygroup", 0x17C8: "Ygroup", 0x17DD: "Ygroup", 0x17D3: "Ygroup",
    0x17D9: "PLACEHOLDER",
    # Myanmar
    0x104E: "C", 0x1004: "Ra", 0x101B: "Ra", 0x105A: "Ra", 0x1032: "A",
    0x1036: "A", 0x103A: "As", 0x103E: "MH", 0x1060: "ML", 0x103C: "MR",
    0x103D: "MW", 0x1082: "MW", 0x103B: "MY", 0x105E: "MY", 0x105F: "MY",
    0x1063: "PT", 0x1064: "PT", 0x1069: "PT", 0x106A: "PT", 0x106B: "PT",
    0x106C: "PT", 0x106D: "PT", 0xAA7B: "PT",
    0x1038: "SM", 0x1087: "SM", 0x1088: "SM", 0x1089: "SM", 0x108A: "SM",
    0x108B: "SM", 0x108C: "SM", 0x108D: "SM", 0x108F: "SM", 0x109A: "SM",
    0x109B: "SM", 0x109C: "SM", 0x104A: "PLACEHOLDER",
})
POSITION_OVERRIDES = {0x0A51: "BELOW_C", 0x0B01: "BEFORE_SUB"}


def matra_pos_left(u, block):
    return "PRE_M"


def matra_pos_right(u, block):
    if block == "Devanagari": return "AFTER_SUB"
    if block == "Bengali": return "AFTER_POST"
    if block == "Gurmukhi": return "AFTER_POST"
    if block == "Gujarati": return "AFTER_POST"
    if block == "Oriya": return "AFTER_POST"
    if block == "Tamil": return "AFTER_POST"
    if block == "Telugu": return "BEFORE_SUB" if u <= 0x0C42 else "AFTER_SUB"
    if block == "Kannada": return "BEFORE_SUB" if u < 0x0CC3 or u > 0x0CD6 else "AFTER_SUB"
    if block == "Malayalam": return "AFTER_POST"
    return "AFTER_SUB"


def matra_pos_top(u, block):
    if block == "Devanagari": return "AFTER_SUB"
    if block == "Gurmukhi": return "AFTER_POST"
    if block == "Gujarati": return "AFTER_SUB"
    if block == "Oriya": return "AFTER_MAIN"
    if block == "Tamil": return "AFTER_SUB"
    if block == "Telugu": return "BEFORE_SUB"
    if block == "Kannada": return "BEFORE_SUB"
    return "AFTER_SUB"


def matra_pos_bottom(u, block):
    if block == "Devanagari": return "AFTER_SUB"
    if block == "Bengali": return "AFTER_SUB"
    if block == "Gurmukhi": return "AFTER_POST"
    if block == "Gujarati": return "AFTER_POST"
    if block == "Oriya": return "AFTER_SUB"
    if block == "Tamil": return "AFTER_POST"
    if block == "Telugu": return "BEFORE_SUB"
    if block == "Kannada": return "BEFORE_SUB"
    if block == "Malayalam": return "AFTER_POST"
    return "AFTER_SUB"


def matra_position(u, pos, block):
    if pos == "PRE_C": return matra_pos_left(u, block)
    if pos == "POST_C": return matra_pos_right(u, block)
    if pos == "ABOVE_C": return matra_pos_top(u, block)
    if pos == "BELOW_C": return matra_pos_bottom(u, block)
    raise SystemExit("indictable.py: U+%04X: a matra at %s" % (u, pos))


def position_to_category(u, pos):
    if pos == "PRE_C": return "VPre"
    if pos == "ABOVE_C": return "VAbv"
    if pos == "BELOW_C": return "VBlw"
    if pos == "POST_C": return "VPst"
    raise SystemExit("indictable.py: U+%04X: a Khmer or Myanmar matra at %s" % (u, pos))


defaults = (CATEGORY_MAP[DEFAULTS[0]], POSITION_MAP[DEFAULTS[1]], DEFAULTS[2])
indic = {}
for k, (cat, pos, block) in combined.items():
    if cat not in CATEGORY_MAP or pos not in POSITION_MAP:
        raise SystemExit("indictable.py: U+%04X has %s at %s, which this "
                         "generator does not know" % (k, cat, pos))
    cat = CATEGORY_MAP[cat]
    if cat == "SM" and pos == "Not_Applicable":
        cat = "SMPst"
    indic[k] = (cat, POSITION_MAP[pos], block)
for k, new_cat in CATEGORY_OVERRIDES.items():
    (cat, pos, _) = indic.get(k, defaults)
    indic[k] = (new_cat, pos, data[2].get(k, "No_Block"))
POSITIONED = ("CM", "SM", "RS", "H", "M", "MPst")
for k, (cat, pos, block) in indic.items():
    if cat not in POSITIONED:
        indic[k] = (cat, "END", block)
CONSONANTS = ("C", "CS", "Ra", "CM", "V", "PLACEHOLDER", "DOTTEDCIRCLE")
MATRAS = ("M", "MPst")
SMVD = ("SM", "SMPst", "VD", "A", "Symbol")
for k, (cat, pos, block) in indic.items():
    if cat in CONSONANTS:
        pos = "BASE_C"
    elif cat in MATRAS:
        if block.startswith("Khmer") or block.startswith("Myanmar"):
            cat = position_to_category(k, pos)
        else:
            pos = matra_position(k, pos, block)
    elif cat in SMVD:
        pos = "SMVD"
    indic[k] = (cat, pos, block)
for k, new_pos in POSITION_OVERRIDES.items():
    (cat, pos, _) = indic.get(k, defaults)
    indic[k] = (cat, new_pos, data[2].get(k, "No_Block"))

# HarfBuzz's numbers: the machines' exports, one numbering for all three.
CAT = {
    "X": 0, "C": 1, "V": 2, "N": 3, "H": 4, "ZWNJ": 5, "ZWJ": 6, "M": 7,
    "SM": 8, "A": 9, "VD": 9, "PLACEHOLDER": 10, "DOTTEDCIRCLE": 11, "RS": 12,
    "MPst": 13, "Repha": 14, "Ra": 15, "CM": 16, "Symbol": 17, "CS": 18,
    "SMPst": 57,
    "VAbv": 20, "VBlw": 21, "VPre": 22, "VPst": 23, "Robatic": 25,
    "Xgroup": 26, "Ygroup": 27,
    "IV": 2, "DB": 3, "GB": 10, "As": 32, "MH": 35, "MR": 36, "MW": 37,
    "MY": 38, "PT": 39, "VS": 40, "ML": 41,
}
WIDTH = 58
POS = {"START": 0, "RA_TO_BECOME_REPH": 1, "PRE_M": 2, "PRE_C": 3,
       "BASE_C": 4, "AFTER_MAIN": 5, "ABOVE_C": 6, "BEFORE_SUB": 7,
       "BELOW_C": 8, "AFTER_SUB": 9, "BEFORE_POST": 10, "POST_C": 11,
       "AFTER_POST": 12, "SMVD": 13, "END": 14}
DEFAULT_VALUE = CAT["X"] + 64 * POS["END"]

values = {}
counts = {}
for k, (cat, pos, _) in indic.items():
    v = CAT[cat] + 64 * POS[pos]
    counts[(cat, pos)] = counts.get((cat, pos), 0) + 1
    if v != DEFAULT_VALUE:
        values[k] = v

# Spot checks against HarfBuzz 14.3.1's generated table.
for U, cat, pos in [(0x0915, "C", "BASE_C"), (0x0930, "Ra", "BASE_C"),
                    (0x093F, "M", "PRE_M"), (0x0940, "M", "AFTER_SUB"),
                    (0x094D, "H", "BELOW_C"), (0x0A40, "MPst", "AFTER_POST"),
                    (0x0B01, "SM", "BEFORE_SUB"), (0x0C3E, "M", "BEFORE_SUB"),
                    (0x0CC3, "M", "AFTER_SUB"), (0x0D4E, "Repha", "END"),
                    (0x17C1, "VPre", "PRE_C"), (0x17D2, "H", "END"),
                    (0x103C, "MR", "END"), (0x1031, "VPre", "PRE_C"),
                    (0x25CC, "DOTTEDCIRCLE", "BASE_C"), (0x200D, "ZWJ", "END"),
                    (0xFE00, "VS", "END"), (0x0902, "SM", "SMVD"),
                    (0x0903, "SM", "SMVD")]:
    got = indic.get(U, defaults)
    if (got[0], got[1]) != (cat, pos):
        raise SystemExit("indictable.py: U+%04X is %s/%s, HarfBuzz says %s/%s"
                         % (U, got[0], got[1], cat, pos))

# ------------------------------------------------------------ the grammars


def grammar_indic():
    def C(*n): return machine.C(CAT, *n)
    seq, alt, star, opt = machine.seq, machine.alt, machine.star, machine.opt
    c = C("C", "Ra")
    n = seq(opt(seq(opt(C("ZWNJ")), C("RS"))), opt(seq(C("N"), opt(C("N")))))
    z = C("ZWJ", "ZWNJ")
    reph = alt(seq(C("Ra"), C("H")), C("Repha"))
    sm = C("SM", "SMPst")
    cn = seq(c, opt(C("ZWJ")), opt(n))
    symbol = seq(C("Symbol"), opt(C("N")))
    matra_group = seq(star(z), alt(C("M"), seq(opt(sm), C("MPst"))),
                      opt(C("N")), opt(C("H")))
    syllable_tail = seq(opt(seq(opt(z), sm, opt(sm), opt(C("ZWNJ")))),
                        star(C("A", "VD")))
    halant_group = seq(opt(z), C("H"), opt(seq(C("ZWJ"), opt(C("N")))))
    final_halant_group = alt(halant_group, seq(C("H"), C("ZWNJ")))
    medial_group = opt(C("CM"))
    halant_or_matra_group = alt(final_halant_group, star(matra_group))
    complex_syllable_tail = seq(star(seq(halant_group, cn)), medial_group,
                                halant_or_matra_group, syllable_tail)
    consonant_syllable = seq(opt(C("Repha", "CS")), cn, complex_syllable_tail)
    vowel_syllable = seq(opt(reph), C("V"), opt(n),
                         alt(C("ZWJ"), complex_syllable_tail))
    standalone_cluster = seq(alt(seq(opt(C("Repha", "CS")), C("PLACEHOLDER")),
                                 seq(opt(reph), C("DOTTEDCIRCLE"))),
                             opt(n), complex_syllable_tail)
    symbol_cluster = seq(symbol, syllable_tail)
    broken_cluster = seq(opt(reph), opt(n), complex_syllable_tail)
    # indic_syllable_type_t
    CONS, VOWEL, STANDALONE, SYMBOL, BROKEN, NONE = range(6)
    return [(CONS, consonant_syllable), (VOWEL, vowel_syllable),
            (STANDALONE, standalone_cluster), (SYMBOL, symbol_cluster),
            (NONE, C("SMPst")), (BROKEN, broken_cluster), (NONE, machine.ANY)]


def grammar_khmer():
    def C(*n): return machine.C(CAT, *n)
    seq, alt, star, opt = machine.seq, machine.alt, machine.star, machine.opt
    c = C("C", "Ra", "V")
    joiner = C("ZWJ", "ZWNJ")
    cn = seq(c, opt(seq(opt(joiner), C("Robatic"))))
    xgroup = star(seq(star(joiner), C("Xgroup")))
    ygroup = star(C("Ygroup"))
    matra_group = seq(opt(C("VPre")), xgroup, opt(C("VBlw")), xgroup,
                      opt(seq(opt(joiner), C("VAbv"))), xgroup, opt(C("VPst")))
    syllable_tail = seq(xgroup, matra_group, xgroup, opt(seq(C("H"), c)), ygroup)
    broken_cluster = seq(opt(C("Robatic")), star(seq(C("H"), cn)),
                         alt(C("H"), syllable_tail))
    consonant_syllable = seq(alt(cn, C("PLACEHOLDER"), C("DOTTEDCIRCLE")),
                             broken_cluster)
    CONS, BROKEN, NONE = range(3)
    return [(CONS, consonant_syllable), (BROKEN, broken_cluster),
            (NONE, machine.ANY)]


def grammar_myanmar():
    def C(*n): return machine.C(CAT, *n)
    seq, alt, star, opt = machine.seq, machine.alt, machine.star, machine.opt
    j = C("ZWJ", "ZWNJ")
    k = seq(C("Ra"), C("As"), C("H"))
    sm = C("SM", "SMPst")
    c = C("C", "Ra")
    medial_group = seq(opt(C("MY")), opt(C("As")), opt(C("MR")),
                       opt(seq(alt(seq(C("MW"), opt(C("MH")), opt(C("ML"))),
                                   seq(C("MH"), opt(C("ML"))),
                                   C("ML")),
                               opt(C("As")))))
    main_vowel_group = seq(star(seq(C("VPre"), opt(C("VS")))), star(C("VAbv")),
                           star(C("VBlw")), star(C("A")),
                           opt(seq(C("DB"), opt(C("As")))))
    post_vowel_group = seq(C("VPst"), opt(C("MH")), opt(C("ML")), star(C("As")),
                           star(C("VAbv")), star(C("A")),
                           opt(seq(C("DB"), opt(C("As")))))
    tone_group = alt(sm, seq(C("PT"), star(C("A")), opt(C("DB")), opt(C("As"))))
    complex_syllable_tail = seq(star(C("As")), medial_group, main_vowel_group,
                                star(post_vowel_group), star(tone_group), opt(j))
    syllable_tail = seq(star(seq(C("H"), alt(c, C("IV")), opt(C("VS")))),
                        alt(C("H"), complex_syllable_tail))
    consonant_syllable = seq(opt(alt(k, C("CS"))),
                             alt(c, C("IV"), C("GB"), C("DOTTEDCIRCLE")),
                             opt(C("VS")), syllable_tail)
    broken_cluster = seq(opt(k), opt(C("VS")), syllable_tail)
    CONS, BROKEN, NONE = range(3)
    return [(CONS, consonant_syllable), (NONE, alt(j, C("SMPst"))),
            (BROKEN, broken_cluster), (NONE, machine.ANY)]


alphabet = sorted(set(CAT.values()))


def weighted(*names):
    return [CAT[n] for n in names]


INDIC = machine.Machine(grammar_indic(), WIDTH)
KHMER = machine.Machine(grammar_khmer(), WIDTH)
MYANMAR = machine.Machine(grammar_myanmar(), WIDTH)
checked = [
    INDIC.check("indictable.py (indic)", alphabet,
                weighted("C", "Ra", "V", "N", "H", "ZWNJ", "ZWJ", "M", "SM",
                         "A", "PLACEHOLDER", "DOTTEDCIRCLE", "RS", "MPst",
                         "Repha", "CM", "Symbol", "CS", "SMPst"), 1358),
    KHMER.check("indictable.py (khmer)", alphabet,
                weighted("C", "Ra", "V", "H", "ZWNJ", "ZWJ", "PLACEHOLDER",
                         "DOTTEDCIRCLE", "VAbv", "VBlw", "VPre", "VPst",
                         "Robatic", "Xgroup", "Ygroup"), 1359),
    MYANMAR.check("indictable.py (myanmar)", alphabet,
                  weighted("C", "IV", "DB", "H", "ZWNJ", "ZWJ", "SM", "GB",
                           "DOTTEDCIRCLE", "A", "Ra", "CS", "SMPst", "VAbv",
                           "VBlw", "VPre", "VPst", "As", "MH", "MR", "MW",
                           "MY", "PT", "VS", "ML"), 1360),
]

# ------------------------------------------------------------ the constraints

SC = {}
script_order = {}
for a, b, v in ucd.ranges(root, "script/Scripts.txt"):
    for u in range(a, b + 1):
        SC[u] = v
    if v not in script_order:
        script_order[v] = a
iso = {}
for line in open(os.path.join(root, "script/PropertyValueAliases.txt"),
                 encoding="utf-8"):
    parts = [p.strip() for p in line.split("#", 1)[0].split(";")]
    if len(parts) >= 3 and parts[0] == "sc":
        iso[parts[2]] = parts[1]


def ot(name):
    v = 0
    for ch in iso[name].lower():
        v = v * 256 + ord(ch)
    return v


constraints = {}
lines = open(os.path.join(root, "shape/ms-use/IndicShapingInvalidCluster.txt"),
             encoding="utf-8").read().split("\n")
for line in lines:
    line = line.split("#", 1)[0]
    seq_ = [int(cp, 16) for cp in line.split(";")[0].split()]
    if not seq_:
        continue
    if len(seq_) < 2 or len(seq_) > 3:
        raise SystemExit("indictable.py: a constraint of %d code points" % len(seq_))
    constraints.setdefault(SC[seq_[0]], []).append(seq_)


def merged(seqs):
    """gen-vowel-constraints.py's ConstraintSet: a sequence that is a prefix
    of another replaces it, and the generator's C needs the result to be
    two or three long."""
    out = []
    for s in seqs:
        if any(s[:len(t)] == t for t in out):
            continue
        out = [t for t in out if t[:len(s)] != s]
        out.append(s)
    return sorted(out)


vowel_rows = []
vowel_scripts = []
for script in sorted(constraints, key=lambda s: script_order[s]):
    vowel_scripts.append(script)
    for s in merged(constraints[script]):
        vowel_rows.append([ot(script), len(s)] + s + [0] * (3 - len(s)))
vowel_rows.sort()

# ------------------------------------------------------------ the word test
#
# The Indic shaper applies `init` to a left matra at the start of a word,
# which HarfBuzz decides by the general category of the glyph before it:
# a word goes on after a letter, mark, format character or unassigned code
# point (FLAG_RANGE (FORMAT, NON_SPACING_MARK) over HarfBuzz's category
# order) and not after a control, number, punctuation, symbol or separator.

NONWORD = {"Cc", "Nd", "Nl", "No", "Pc", "Pd", "Ps", "Pe", "Pi", "Pf", "Po",
           "Sm", "Sc", "Sk", "So", "Zs", "Zl", "Zp"}
nonword = []
for u, g in sorted(ucd.read_map(root, "shape/DerivedGeneralCategory.txt").items()):
    if g in NONWORD:
        if nonword and nonword[-1][1] == u - 1:
            nonword[-1][1] = u
        else:
            nonword.append([u, u])

# ------------------------------------------------------------ the output

rows = []
for u in sorted(values):
    v = values[u]
    if rows and rows[-1][1] == u - 1 and rows[-1][2] == v:
        rows[-1][1] = u
    else:
        rows.append([u, u, v])


def flat(name, stride, data_, per):
    print("(defdata ^:pub %s" % name)
    print("  :emitter kin.lang/flat-array")
    print("  :stride %d" % stride)
    print("  :data [", end="")
    for i in range(0, len(data_), per):
        print(("\n         " if i else "") + " ".join(str(x) for x in data_[i:i + per]), end="")
    print("]")


def machine_out(prefix, m):
    flat(prefix + "-trans", WIDTH, [x for r in m.trans for x in r], WIDTH)
    print("  :accessors {^I32 %s-trans-at [^I32 ignored ^I32 row ^I32 field]})" % prefix)
    print()
    flat(prefix + "-accept", 1, [m.rules[a - 1][0] + 1 if a else 0 for a in m.accept], 20)
    print("  :accessors {^I32 %s-accept-at [^I32 ignored ^I32 row ^I32 field]})" % prefix)
    print()


print(";; GENERATED by kin/scripts/indictable.py -- do not edit.")
print(";;")
print(";; The Indic, Khmer and Myanmar shapers' data, as HarfBuzz 14.3.1 states")
print(";; it: the category and position of every code point they see, their")
print(";; three syllable grammars compiled to DFAs, and the vowel constraints.")
print(";;")
print(";; A VALUE is category + 64 x position, HarfBuzz's numbers for both;")
print(";; %d ranges, X at END (%d) the default. Code points by category and" % (len(rows), DEFAULT_VALUE))
print(";; position:")
for (cat, pos) in sorted(counts, key=lambda k: (CAT[k[0]], POS[k[1]])):
    print(";;   %-12s %-17s %4d" % (cat, pos, counts[(cat, pos)]))
print(";;")
print(";; THE MACHINES, each over %d categories, state 0 dead and 1 the start;" % WIDTH)
print(";; `*-accept` is 1 + the syllable type a state ends (0: none):")
print(";;   indic   %3d states (%d before minimizing): 0 consonant, 1 vowel," % (len(INDIC.trans), INDIC.unminimized))
print(";;           2 standalone, 3 symbol, 4 broken, 5 non-Indic")
print(";;   khmer   %3d states (%d): 0 consonant, 1 broken, 2 non-Khmer" % (len(KHMER.trans), KHMER.unminimized))
print(";;   myanmar %3d states (%d): 0 consonant, 1 broken, 2 non-Myanmar" % (len(MYANMAR.trans), MYANMAR.unminimized))
print(";; Each checked against its rules read directly on %d strings." % checked[0])
print(";;")
print(";; NOT A WORD: %d ranges of controls, numbers, punctuation, symbols" % len(nonword))
print(";; and separators (DerivedGeneralCategory).")
print(";;")
print(";; THE VOWEL CONSTRAINTS: %d sequences in %d scripts (%s)." % (
    len(vowel_rows), len(vowel_scripts), ", ".join(vowel_scripts)))
print("(ns nome.intable")
print("  (:require [nome.lang :refer [I32]]")
print("            [kin.lang :refer [defdata defn return let set while if")
print("                              comment do and or + - * < > <= >= == != quot rem]]))")
print()
print(";; first, last, value")
flat("in-ranges", 3, [x for r in rows for x in r], 3)
print("  :accessors {^I32 in-range-count [^I32 ignored]")
print("              ^I32 in-range-at [^I32 ignored ^I32 row ^I32 field]})")
print()
machine_out("in-indic", INDIC)
machine_out("in-khmer", KHMER)
machine_out("in-myanmar", MYANMAR)
print(";; script tag, length, then the code points (0 pads), sorted")
flat("in-vowels", 5, [x for r in vowel_rows for x in r], 5)
print("  :accessors {^I32 in-vowel-count [^I32 ignored]")
print("              ^I32 in-vowel-at [^I32 ignored ^I32 row ^I32 field]})")
print()
print(";; first, last")
flat("in-nonwords", 2, [x for r in nonword for x in r], 4)
print("  :accessors {^I32 in-nonword-count [^I32 ignored]")
print("              ^I32 in-nonword-at [^I32 ignored ^I32 row ^I32 field]})")
print("""
(defn ^I32 in-value [^I32 cp]
  (let [^:mut ^I32 lo 0
        ^:mut ^I32 hi (- (in-range-count 0) 1)
        ^:mut ^I32 found %d]
    (while (<= lo hi)
      (do (let [^I32 mid (+ lo (quot (- hi lo) 2))
                ^I32 first (in-range-at 0 mid 0)
                ^I32 last (in-range-at 0 mid 1)]
            (if (< cp first)
              (set hi (- mid 1))
              (if (> cp last)
                (set lo (+ mid 1))
                (do (set found (in-range-at 0 mid 2))
                    (set lo (+ hi 1))))))))
    (return found)))

(defn ^:pub ^I32 in-category [^I32 cp]
  (comment "The Indic/Khmer/Myanmar category of a code point, HarfBuzz's")
  (comment "number; 0 X.")
  (return (rem (in-value cp) 64)))

(defn ^:pub ^I32 in-position [^I32 cp]
  (comment "Its position (HarfBuzz's `ot_position_t`); 14 END.")
  (return (quot (in-value cp) 64)))

(defn ^:pub ^I32 in-next [^I32 machine ^I32 state ^I32 cat]
  (comment "Machine 0 Indic, 1 Khmer, 2 Myanmar: the next state; 0 is dead.")
  (if (or (< cat 0) (>= cat %d)) (return 0))
  (if (== machine 1) (return (in-khmer-trans-at 0 state cat)))
  (if (== machine 2) (return (in-myanmar-trans-at 0 state cat)))
  (return (in-indic-trans-at 0 state cat)))

(defn ^:pub ^I32 in-accepts [^I32 machine ^I32 state]
  (comment "1 + the syllable type a match ending in this state is, or 0.")
  (if (== machine 1) (return (in-khmer-accept-at 0 state 0)))
  (if (== machine 2) (return (in-myanmar-accept-at 0 state 0)))
  (return (in-indic-accept-at 0 state 0)))

(defn ^:pub ^I32 in-vowel-first [^I32 script]
  (comment "The first constraint row of this script tag, or -1.")
  (let [^:mut ^I32 lo 0
        ^:mut ^I32 hi (in-vowel-count 0)]
    (while (< lo hi)
      (let [^I32 mid (+ lo (quot (- hi lo) 2))]
        (if (< (in-vowel-at 0 mid 0) script) (set lo (+ mid 1)) (set hi mid))))
    (if (< lo (in-vowel-count 0))
      (if (== (in-vowel-at 0 lo 0) script) (return lo)))
    (return -1)))

(defn ^:pub ^I32 in-vowel-rows [] (return (in-vowel-count 0)))

(defn ^:pub ^I32 in-vowel-field [^I32 row ^I32 field]
  (comment "Field 0 the script, 1 the length, 2.. the code points.")
  (return (in-vowel-at 0 row field)))

(defn ^:pub ^I32 in-nonword [^I32 cp]
  (comment "1 for a control, number, punctuation, symbol or separator.")
  (let [^:mut ^I32 lo 0
        ^:mut ^I32 hi (- (in-nonword-count 0) 1)]
    (while (<= lo hi)
      (let [^I32 mid (+ lo (quot (- hi lo) 2))]
        (if (< cp (in-nonword-at 0 mid 0))
          (set hi (- mid 1))
          (if (> cp (in-nonword-at 0 mid 1))
            (set lo (+ mid 1))
            (return 1)))))
    (return 0)))

(defn ^:pub ^I32 in-selfcheck []
  (comment "1 when the search reaches both ends of the table, answers X at")
  (comment "END outside Unicode, and every machine's start is live.")
  (let [^I32 n (in-range-count 0)]
    (if (== n 0) (return 0))
    (if (!= (in-value (in-range-at 0 0 0)) (in-range-at 0 0 2)) (return 0))
    (if (!= (in-value (in-range-at 0 (- n 1) 1)) (in-range-at 0 (- n 1) 2)) (return 0))
    (if (!= (in-value 1114112) %d) (return 0))
    (if (== (in-next 0 1 1) 0) (return 0))
    (if (== (in-next 1 1 1) 0) (return 0))
    (if (== (in-next 2 1 1) 0) (return 0))
    (if (!= (in-nonword 32) 1) (return 0))
    (if (!= (in-nonword 2325) 0) (return 0))
    (return 1)))""" % (DEFAULT_VALUE, WIDTH, DEFAULT_VALUE))
