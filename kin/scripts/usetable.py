#!/usr/bin/env python3
"""Regenerate kin/ustable.kin: the Universal Shaping Engine's data.

    kin/scripts/usetable.py test > kin/ustable.kin

THREE THINGS, all of them DATA the shaper in `kin/shape.kin` reads:

  * THE CATEGORY OF EVERY CODE POINT. Microsoft's USE specification
    (https://learn.microsoft.com/typography/script-development/use) derives
    it from Unicode's Indic_Syllabic_Category and Indic_Positional_Category,
    the general category, the Arabic joining type and
    Default_Ignorable_Code_Point, with Microsoft's own override files on
    top. The rules below are HarfBuzz 14.3.1's `gen-use-table.py`, which is
    what every browser shapes with -- the rule for each category is a
    predicate, and the generator REQUIRES exactly one to hold for each
    code point it is given, as HarfBuzz's does. The category numbers are
    HarfBuzz's, so a table row can be read against `hb-ot-shaper-use-
    table.hh` without a translation.

  * THE SYLLABLE GRAMMAR, compiled to a DFA. The specification states the
    clusters as regular expressions over the categories; HarfBuzz writes
    them as a Ragel scanner (`hb-ot-shaper-use-machine.rl`), whose meaning
    is LONGEST MATCH, and among equally long matches the rule listed first.
    The grammar is written out below in that order and compiled here by
    subset construction; each DFA state records the first rule it accepts.
    The compiled machine is checked against a direct reading of the same
    rules (Python `re`, one rule at a time, longest prefix) on a fixed
    pseudo-random corpus before anything is printed.

  * THE SCRIPTS that HarfBuzz hands to this shaper
    (`hb_ot_shaper_categorize`), as OpenType tags, and the subset of them
    that join like Arabic.

The UCD files are Unicode 18.0.0 like every other table here; Microsoft's
two override files are vendored from HarfBuzz 14.3.1 (`src/ms-use`, MIT,
test/shape/ms-use/COPYING).
"""
import os
import random
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ucd

root = sys.argv[1]


def header(path, want):
    head = open(os.path.join(root, path), encoding="utf-8").readline()
    if not re.match(want, head):
        raise SystemExit("usetable.py: %s starts %r, not %s" % (path, head, want))


header("shape/IndicSyllabicCategory.txt", r"# IndicSyllabicCategory-18\.0\.0\.txt")
header("shape/IndicPositionalCategory.txt", r"# IndicPositionalCategory-18\.0\.0\.txt")
header("shape/ArabicShaping.txt", r"# ArabicShaping-18\.0\.0\.txt")
header("shape/DerivedCoreProperties.txt", r"# DerivedCoreProperties-18\.0\.0\.txt")
header("shape/DerivedGeneralCategory.txt", r"# DerivedGeneralCategory-18\.0\.0\.txt")
header("script/Scripts.txt", r"# Scripts-18\.0\.0\.txt")

# ---------------------------------------------------------------- the inputs
#
# HarfBuzz's generator keeps a code point only if one of the first four
# files names it (Indic syllabic and positional categories, joining type,
# default-ignorable) -- the Microsoft overrides count as the first two --
# and every other code point is OTHER. The defaults are its defaults.

ISC, IPC, JT, DI = {}, {}, {}, {}
for a, b, v in ucd.ranges(root, "shape/IndicSyllabicCategory.txt"):
    for u in range(a, b + 1):
        ISC[u] = v
for a, b, v in ucd.ranges(root, "shape/IndicPositionalCategory.txt"):
    for u in range(a, b + 1):
        IPC[u] = v
for a, b, v in ucd.ranges(root, "shape/ArabicShaping.txt", field=2):
    for u in range(a, b + 1):
        JT[u] = "jt_" + v
for line in open(os.path.join(root, "shape/DerivedCoreProperties.txt"),
                 encoding="utf-8"):
    line = line.split("#", 1)[0].strip()
    parts = [p.strip() for p in line.split(";")]
    if len(parts) >= 2 and parts[1] == "Default_Ignorable_Code_Point":
        a, _, b = parts[0].partition("..")
        for u in range(int(a, 16), int(b or a, 16) + 1):
            DI[u] = True
# The overrides: Microsoft renames one value HarfBuzz does not use
# (Consonant_Final_Modifier, typography-issues#336) and spells
# Not_Applicable `NA`.
for a, b, v in ucd.ranges(root, "shape/ms-use/IndicSyllabicCategory-Additional.txt"):
    if v == "Consonant_Final_Modifier":
        v = "Syllable_Modifier"
    for u in range(a, b + 1):
        ISC[u] = v
for a, b, v in ucd.ranges(root, "shape/ms-use/IndicPositionalCategory-Additional.txt"):
    if v == "NA":
        v = "Not_Applicable"
    for u in range(a, b + 1):
        IPC[u] = v
GC = ucd.read_map(root, "shape/DerivedGeneralCategory.txt")
SC = ucd.read_map(root, "script/Scripts.txt")
DISABLED = {"Arabic", "Lao", "Samaritan", "Syriac", "Thai"}

points = set(ISC) | set(IPC) | set(JT) | set(DI)

# ---------------------------------------------------------------- the rules
#
# HarfBuzz 14.3.1 gen-use-table.py, predicate for predicate.


def is_BASE(U, isc, di, gc, jt):
    return (isc in ("Number", "Consonant", "Consonant_Head_Letter",
                    "Tone_Letter", "Vowel_Independent") or
            (jt in ("jt_C", "jt_D", "jt_L", "jt_R") and isc != "Joiner") or
            (gc == "Lo" and isc in ("Avagraha", "Bindu", "Consonant_Final",
                                    "Consonant_Medial", "Consonant_Subjoined",
                                    "Vowel", "Vowel_Dependent")))


def is_BASE_NUM(U, isc, di, gc, jt):
    return isc == "Brahmi_Joining_Number"


def is_BASE_OTHER(U, isc, di, gc, jt):
    if isc == "Consonant_Placeholder":
        return True
    return U in (0x2015, 0x2022, 0x25FB, 0x25FC, 0x25FD, 0x25FE)


def is_CGJ(U, isc, di, gc, jt):
    return isc == "Joiner" or (di and gc in ("Mc", "Me", "Mn"))


def is_CONS_FINAL(U, isc, di, gc, jt):
    return ((isc == "Consonant_Final" and gc != "Lo") or
            isc == "Consonant_Succeeding_Repha")


def is_CONS_FINAL_MOD(U, isc, di, gc, jt):
    return isc == "Syllable_Modifier"


def is_CONS_MED(U, isc, di, gc, jt):
    return ((isc == "Consonant_Medial" and gc != "Lo") or
            isc == "Consonant_Initial_Postfixed")


def is_CONS_MOD(U, isc, di, gc, jt):
    return isc in ("Nukta", "Gemination_Mark", "Consonant_Killer")


def is_CONS_SUB(U, isc, di, gc, jt):
    return isc == "Consonant_Subjoined" and gc != "Lo"


def is_CONS_WITH_STACKER(U, isc, di, gc, jt):
    return isc == "Consonant_With_Stacker"


def is_HALANT_OR_VOWEL_MODIFIER(U, isc, di, gc, jt):
    return U == 0x0DCA


def is_HALANT(U, isc, di, gc, jt):
    return isc == "Virama" and not is_HALANT_OR_VOWEL_MODIFIER(U, isc, di, gc, jt)


def is_HALANT_NUM(U, isc, di, gc, jt):
    return isc == "Number_Joiner"


def is_HIEROGLYPH(U, isc, di, gc, jt):
    return isc == "Hieroglyph"


def is_HIEROGLYPH_JOINER(U, isc, di, gc, jt):
    return isc == "Hieroglyph_Joiner"


def is_HIEROGLYPH_MIRROR(U, isc, di, gc, jt):
    return isc == "Hieroglyph_Mirror"


def is_HIEROGLYPH_MOD(U, isc, di, gc, jt):
    return isc == "Hieroglyph_Modifier"


def is_HIEROGLYPH_SEGMENT_BEGIN(U, isc, di, gc, jt):
    return isc in ("Hieroglyph_Mark_Begin", "Hieroglyph_Segment_Begin")


def is_HIEROGLYPH_SEGMENT_END(U, isc, di, gc, jt):
    return isc in ("Hieroglyph_Mark_End", "Hieroglyph_Segment_End")


def is_SAKOT(U, isc, di, gc, jt):
    return U == 0x1A60


def is_INVISIBLE_STACKER(U, isc, di, gc, jt):
    return isc == "Invisible_Stacker" and not is_SAKOT(U, isc, di, gc, jt)


def is_ZWNJ(U, isc, di, gc, jt):
    return isc == "Non_Joiner"


def is_SYM_MOD(U, isc, di, gc, jt):
    return isc == "Symbol_Modifier"


def is_Word_Joiner(U, isc, di, gc, jt):
    return ((di and U not in (0x115F, 0x1160, 0x3164, 0xFFA0, 0x1BCA0,
                              0x1BCA1, 0x1BCA2, 0x1BCA3)
             and isc == "Other" and not is_CGJ(U, isc, di, gc, jt))
            or gc == "Cn")


def is_OTHER(U, isc, di, gc, jt):
    return ((gc == "Po" or isc in ("Consonant_Dead", "Joiner",
                                   "Modifying_Letter", "Other"))
            and not is_BASE(U, isc, di, gc, jt)
            and not is_BASE_OTHER(U, isc, di, gc, jt)
            and not is_CGJ(U, isc, di, gc, jt)
            and not is_SYM_MOD(U, isc, di, gc, jt)
            and not is_Word_Joiner(U, isc, di, gc, jt))


def is_REORDERING_KILLER(U, isc, di, gc, jt):
    return isc == "Reordering_Killer"


def is_REPHA(U, isc, di, gc, jt):
    return isc in ("Consonant_Preceding_Repha", "Consonant_Prefixed")


def is_VOWEL(U, isc, di, gc, jt):
    return (isc == "Pure_Killer" or
            (gc != "Lo" and isc in ("Vowel", "Vowel_Dependent")))


def is_VOWEL_MOD(U, isc, di, gc, jt):
    return (isc in ("Tone_Mark", "Cantillation_Mark", "Register_Shifter",
                    "Visarga") or (gc != "Lo" and isc == "Bindu"))


MAPPING = [
    ("B", is_BASE), ("N", is_BASE_NUM), ("GB", is_BASE_OTHER),
    ("CGJ", is_CGJ), ("F", is_CONS_FINAL), ("FM", is_CONS_FINAL_MOD),
    ("M", is_CONS_MED), ("CM", is_CONS_MOD), ("SUB", is_CONS_SUB),
    ("CS", is_CONS_WITH_STACKER), ("H", is_HALANT),
    ("HVM", is_HALANT_OR_VOWEL_MODIFIER), ("HN", is_HALANT_NUM),
    ("IS", is_INVISIBLE_STACKER), ("G", is_HIEROGLYPH),
    ("HM", is_HIEROGLYPH_MOD), ("HR", is_HIEROGLYPH_MIRROR),
    ("J", is_HIEROGLYPH_JOINER), ("SB", is_HIEROGLYPH_SEGMENT_BEGIN),
    ("SE", is_HIEROGLYPH_SEGMENT_END), ("ZWNJ", is_ZWNJ), ("O", is_OTHER),
    ("RK", is_REORDERING_KILLER), ("R", is_REPHA), ("Sk", is_SAKOT),
    ("SM", is_SYM_MOD), ("V", is_VOWEL), ("VM", is_VOWEL_MOD),
    ("WJ", is_Word_Joiner),
]

POSITIONS = {
    "F": {"Abv": ["Top"], "Blw": ["Bottom"], "Pst": ["Right"]},
    "M": {"Abv": ["Top"], "Blw": ["Bottom", "Bottom_And_Left", "Bottom_And_Right"],
          "Pst": ["Right"], "Pre": ["Left", "Top_And_Bottom_And_Left"]},
    "CM": {"Abv": ["Top"], "Blw": ["Bottom", "Overstruck"]},
    "V": {"Abv": ["Top", "Top_And_Bottom", "Top_And_Bottom_And_Right", "Top_And_Right"],
          "Blw": ["Bottom", "Overstruck", "Bottom_And_Right"],
          "Pst": ["Right"],
          "Pre": ["Left", "Top_And_Left", "Top_And_Left_And_Right", "Left_And_Right"]},
    "VM": {"Abv": ["Top"], "Blw": ["Bottom", "Overstruck"], "Pst": ["Right"],
           "Pre": ["Left"]},
    "SM": {"Abv": ["Top"], "Blw": ["Bottom"]},
    "FM": {"Abv": ["Top"], "Blw": ["Bottom"], "Pst": ["Not_Applicable"]},
}
NO_POSITION = {"H", "HM", "HR", "HVM", "IS", "B", "R", "RK", "SUB"}

# HarfBuzz's category numbers (hb-ot-shaper-use-machine.rl `export`).
NUMBER = {
    "O": 0, "B": 1, "N": 4, "GB": 5, "CGJ": 6, "SUB": 11, "H": 12, "HN": 13,
    "ZWNJ": 14, "WJ": 16, "R": 18, "CS": 43, "IS": 44, "Sk": 48, "G": 49,
    "J": 50, "SB": 51, "SE": 52, "HVM": 53, "HM": 54, "HR": 55, "RK": 56,
    "FAbv": 24, "FBlw": 25, "FPst": 26, "MAbv": 27, "MBlw": 28, "MPst": 29,
    "MPre": 30, "CMAbv": 31, "CMBlw": 32, "VAbv": 33, "VBlw": 34, "VPst": 35,
    "VPre": 22, "VMAbv": 37, "VMBlw": 38, "VMPst": 39, "VMPre": 23,
    "SMAbv": 41, "SMBlw": 42, "FMAbv": 45, "FMBlw": 46, "FMPst": 47,
}
WIDTH = 57


def category(U):
    isc = ISC.get(U, "Other")
    ipc = IPC.get(U, "Not_Applicable")
    jt = JT.get(U, "jt_X")
    di = DI.get(U, False)
    gc = GC.get(U, "Cn")
    # HarfBuzz's own fixes for code points the UCD leaves unassigned.
    if 0x1CE2 <= U <= 0x1CE8:
        isc = "Cantillation_Mark"
    if 0x0F18 <= U <= 0x0F19 or 0x0F3E <= U <= 0x0F3F:
        isc = "Vowel_Dependent"
    if U == 0x1CED:
        isc = "Tone_Mark"
    hits = [k for k, f in MAPPING if f(U, isc, di, gc, jt)]
    if len(hits) != 1:
        raise SystemExit("usetable.py: U+%04X (%s, %s, %s, %s) matches %r, "
                         "not exactly one USE category" % (U, isc, di, gc, jt, hits))
    use = hits[0]
    if U in (0x11302, 0x11303, 0x114C1):
        ipc = "Top"
    if not (ipc in ("Not_Applicable", "Visual_Order_Left")
            or U in (0x0F7F, 0x11A3A) or use in POSITIONS or use in NO_POSITION
            or use in ("CGJ", "GB", "N", "HN", "ZWNJ", "O", "WJ", "CS", "Sk",
                       "G", "J", "SB", "SE")):
        raise SystemExit("usetable.py: U+%04X: %s has position %s" % (U, use, ipc))
    pos = POSITIONS.get(use)
    if pos:
        where = [k for k, v in pos.items() if ipc in v]
        if len(where) != 1:
            raise SystemExit("usetable.py: U+%04X: %s at %s maps to %r"
                             % (U, use, ipc, where))
        use += where[0]
    return use


cats = {}
counts = {}
for U in sorted(points):
    if SC.get(U, "Unknown") in DISABLED:
        continue
    c = category(U)
    if c not in NUMBER:
        raise SystemExit("usetable.py: U+%04X has category %s, which has no "
                         "number" % (U, c))
    counts[c] = counts.get(c, 0) + 1
    if c != "O":
        cats[U] = c

# Spot checks against HarfBuzz 14.3.1's generated table.
for U, want in [(0xA98F, "B"), (0xA9C0, "H"), (0xA9BE, "MPst"),
                (0xA9BA, "VPre"), (0xA980, "VMAbv"), (0x1B05, "B"),
                (0x1B44, "H"), (0x1B03, "FAbv"), (0x0DCA, "HVM"),
                (0x0D9A, "B"), (0x0DD9, "VPre"), (0x0F40, "B"),
                (0x0F90, "SUB"), (0x0F72, "VBlw"), (0x25CC, "B"),
                (0x200D, "CGJ"), (0x200C, "ZWNJ"), (0x2060, "WJ"),
                (0x1A60, "Sk"), (0x0915, "B"), (0x094D, "H"),
                (0x11046, "H"), (0x0F84, "VBlw"), (0xAA35, "MAbv")]:
    got = cats.get(U, "O")
    if got != want:
        raise SystemExit("usetable.py: U+%04X is %s, HarfBuzz says %s"
                         % (U, got, want))

ORDER = sorted(NUMBER, key=lambda k: NUMBER[k])

# ------------------------------------------------------------ the grammar
#
# hb-ot-shaper-use-machine.rl, rule for rule. A pattern is a tuple tree:
# ("c", name) one category, ("any",), ("seq", ...), ("alt", ...),
# ("star", p), ("plus", p), ("opt", p).


def C(*names):
    if len(names) == 1:
        return ("c", names[0])
    return ("alt",) + tuple(("c", n) for n in names)


def seq(*p): return ("seq",) + p
def alt(*p): return ("alt",) + p
def star(p): return ("star", p)
def plus(p): return ("plus", p)
def opt(p): return ("opt", p)


h = C("H", "HVM", "IS", "Sk")
consonant_modifiers = seq(star(C("CMAbv")), star(C("CMBlw")),
                          star(seq(alt(seq(h, C("B")), C("SUB")),
                                   star(C("CMAbv")), star(C("CMBlw")))))
medial_consonants = seq(opt(C("MPre")), opt(C("MAbv")), opt(C("MBlw")), opt(C("MPst")))
dependent_vowels = alt(seq(star(C("VPre")), star(C("VAbv")), star(C("VBlw")),
                           star(C("VPst"))), C("H"))
vowel_modifiers = seq(opt(C("HVM")), star(C("VMPre")), star(C("VMAbv")),
                      star(C("VMBlw")), star(C("VMPst")))
final_consonants = seq(star(C("FAbv")), star(C("FBlw")), star(C("FPst")))
final_modifiers = alt(seq(star(C("FMAbv")), star(C("FMBlw"))), opt(C("FMPst")))
complex_syllable_start = seq(opt(C("R", "CS")), C("B", "GB"))
complex_syllable_middle = seq(consonant_modifiers, medial_consonants,
                              dependent_vowels, vowel_modifiers,
                              star(seq(C("Sk"), C("B"))))
complex_syllable_tail = seq(complex_syllable_middle, final_consonants,
                            final_modifiers)
number_joiner_terminated_cluster_tail = seq(star(seq(C("HN"), C("N"))), C("HN"))
numeral_cluster_tail = plus(seq(C("HN"), C("N")))
symbol_cluster_tail = alt(seq(plus(C("SMAbv")), star(C("SMBlw"))), plus(C("SMBlw")))
virama_terminated_cluster_tail = seq(consonant_modifiers, C("IS", "RK"))
virama_terminated_cluster = seq(complex_syllable_start, virama_terminated_cluster_tail)
sakot_terminated_cluster_tail = seq(complex_syllable_middle, C("Sk"))
sakot_terminated_cluster = seq(complex_syllable_start, sakot_terminated_cluster_tail)
standard_cluster = seq(complex_syllable_start, complex_syllable_tail)
tail = alt(complex_syllable_tail, sakot_terminated_cluster_tail,
           symbol_cluster_tail, virama_terminated_cluster_tail)
broken_cluster = seq(opt(C("R")), alt(tail, number_joiner_terminated_cluster_tail,
                                      numeral_cluster_tail))
number_joiner_terminated_cluster = seq(C("N"), number_joiner_terminated_cluster_tail)
numeral_cluster = seq(C("N"), opt(numeral_cluster_tail))
symbol_cluster = seq(C("O", "GB", "SB"), opt(tail))
hieroglyph_cluster = seq(star(C("SB")), C("G"), opt(C("HR")), opt(C("HM")),
                         star(C("SE")),
                         star(seq(C("J"), star(C("SB")),
                                  opt(seq(C("G"), opt(C("HR")), opt(C("HM")),
                                          star(C("SE")))))))
zwnj = opt(C("ZWNJ"))

# (syllable type, pattern), in the scanner's order. The types are
# HarfBuzz's `use_syllable_type_t`.
VIRAMA, SAKOT, STANDARD, NUMJOIN, NUMERAL, SYMBOL, HIERO, BROKEN, NONE = range(9)
RULES = [
    (VIRAMA, seq(virama_terminated_cluster, zwnj)),
    (SAKOT, seq(sakot_terminated_cluster, zwnj)),
    (STANDARD, seq(standard_cluster, zwnj)),
    (NUMJOIN, seq(number_joiner_terminated_cluster, zwnj)),
    (NUMERAL, seq(numeral_cluster, zwnj)),
    (SYMBOL, seq(symbol_cluster, zwnj)),
    (HIERO, seq(hieroglyph_cluster, zwnj)),
    (NONE, C("FMPst")),
    (BROKEN, seq(broken_cluster, zwnj)),
    (NONE, ("any",)),
]

# Thompson NFA: states are ints, edges (state, symbol or None, state).
edges = []
nstates = [0]


def new():
    nstates[0] += 1
    return nstates[0] - 1


def build(p):
    """Return (start, end) of a fragment for pattern p."""
    kind = p[0]
    s, e = new(), new()
    if kind == "c":
        edges.append((s, NUMBER[p[1]], e))
    elif kind == "any":
        for k in range(WIDTH):
            edges.append((s, k, e))
    elif kind == "seq":
        cur = s
        for q in p[1:]:
            a, b = build(q)
            edges.append((cur, None, a))
            cur = b
        edges.append((cur, None, e))
    elif kind == "alt":
        for q in p[1:]:
            a, b = build(q)
            edges.append((s, None, a))
            edges.append((b, None, e))
    elif kind in ("star", "plus", "opt"):
        a, b = build(p[1])
        edges.append((s, None, a))
        if kind != "plus":
            edges.append((s, None, e))
        edges.append((b, None, e))
        if kind != "opt":
            edges.append((b, None, a))
    return s, e


start = new()
accepting = {}
for ri, (_, pat) in enumerate(RULES):
    a, b = build(pat)
    edges.append((start, None, a))
    accepting[b] = ri

eps = {}
moves = {}
for a, sym, b in edges:
    if sym is None:
        eps.setdefault(a, []).append(b)
    else:
        moves.setdefault(a, {}).setdefault(sym, []).append(b)


def closure(states):
    out = set(states)
    todo = list(states)
    while todo:
        s = todo.pop()
        for t in eps.get(s, ()):
            if t not in out:
                out.add(t)
                todo.append(t)
    return frozenset(out)


# DFA state 0 is DEAD, 1 is the start.
dstates = [frozenset(), closure([start])]
index = {dstates[0]: 0, dstates[1]: 1}
trans = []
i = 0
while i < len(dstates):
    row = []
    for sym in range(WIDTH):
        nxt = set()
        for s in dstates[i]:
            nxt.update(moves.get(s, {}).get(sym, ()))
        c = closure(nxt) if nxt else frozenset()
        if c not in index:
            index[c] = len(dstates)
            dstates.append(c)
        row.append(index[c])
    trans.append(row)
    i += 1
accept = []
for d in dstates:
    rules = [accepting[s] for s in d if s in accepting]
    accept.append(min(rules) + 1 if rules else 0)

# MINIMIZED (Moore): states that accept the same rule and go to equivalent
# states on every category are one state. The dead state stays 0 and the
# start 1; the rest are numbered in order of first appearance.
block = [(accept[s], s == 0) for s in range(len(trans))]
while True:
    sig = [(block[s],) + tuple(block[t] for t in trans[s]) for s in range(len(trans))]
    names = {}
    nb = [names.setdefault(x, len(names)) for x in sig]
    if len(names) == len(set(block)):
        block = nb
        break
    block = nb
order = []
for s in [0, 1] + list(range(2, len(trans))):
    if block[s] not in order:
        order.append(block[s])
renum = {b: i for i, b in enumerate(order)}
mtrans = [None] * len(order)
maccept = [0] * len(order)
for s in range(len(trans)):
    m = renum[block[s]]
    if mtrans[m] is None:
        mtrans[m] = [renum[block[t]] for t in trans[s]]
        maccept[m] = accept[s]
if renum[block[0]] != 0 or renum[block[1]] != 1:
    raise SystemExit("usetable.py: minimization moved the dead or start state")
unminimized = len(trans)
trans, accept = mtrans, maccept


def dfa_scan(seq_):
    """(end, type) of each syllable by the compiled machine."""
    out, at = [], 0
    while at < len(seq_):
        state, last, kind, k = 1, -1, -1, at
        while k < len(seq_):
            state = trans[state][seq_[k]]
            if state == 0:
                break
            k += 1
            if accept[state]:
                last, kind = k, RULES[accept[state] - 1][0]
        out.append((last, kind))
        at = last
    return out


# ---------------------------------------------------- the self-check
#
# The same rules read directly: each pattern becomes a Python regular
# expression over one letter per category, and a syllable is the longest
# prefix any rule matches in full, the earliest rule among equals.
LETTER = {k: chr(0x100 + k) for k in range(WIDTH)}


def rx(p):
    kind = p[0]
    if kind == "c":
        return re.escape(LETTER[NUMBER[p[1]]])
    if kind == "any":
        return "."
    if kind == "seq":
        return "".join("(?:%s)" % rx(q) for q in p[1:])
    if kind == "alt":
        return "|".join("(?:%s)" % rx(q) for q in p[1:])
    return "(?:%s)%s" % (rx(p[1]), {"star": "*", "plus": "+", "opt": "?"}[kind])


COMPILED = [re.compile(rx(pat), re.S) for _, pat in RULES]


def re_scan(seq_):
    s = "".join(LETTER[c] for c in seq_)
    out, at = [], 0
    while at < len(s):
        best, kind = -1, -1
        for ri, r in enumerate(COMPILED):
            for end in range(len(s), at, -1):
                if end <= best:
                    break
                if r.fullmatch(s, at, end):
                    best, kind = end, RULES[ri][0]
                    break
        out.append((best, kind))
        at = best
    return out


rng = random.Random(1186)
alphabet = sorted(set(NUMBER.values()) - {NUMBER["CGJ"]})
# Weighted towards the categories a syllable is made of, so most strings
# are real clusters rather than runs of OTHER.
common = [NUMBER[k] for k in ("B", "H", "R", "VPre", "VAbv", "VBlw", "VPst",
                              "MPre", "MBlw", "MPst", "SUB", "VMAbv", "VMPst",
                              "FAbv", "IS", "N", "HN", "ZWNJ", "GB", "Sk")]
checked = 0
for trial in range(4000):
    n = rng.randint(1, 9)
    s = [rng.choice(common if rng.random() < 0.8 else alphabet) for _ in range(n)]
    if dfa_scan(s) != re_scan(s):
        raise SystemExit("usetable.py: the machine segments %r as %r, the "
                         "rules as %r" % (s, dfa_scan(s), re_scan(s)))
    checked += 1

# ------------------------------------------------------------ the scripts
#
# hb_ot_shaper_categorize in HarfBuzz 14.3.1, its USE list, by Unicode long
# name; PropertyValueAliases gives the ISO 15924 code and the OpenType tag
# is that code lower-cased, `Nkoo` excepted (`nko `). JOINING is
# has_arabic_joining() less Arabic and Syriac, which have their own shaper.
USE_SCRIPTS = """Tibetan Mongolian Sinhala Buhid Hanunoo Tagalog Tagbanwa Limbu
Tai_Le Buginese Kharoshthi Syloti_Nagri Tifinagh Balinese Nko Phags_Pa Cham
Kayah_Li Lepcha Rejang Saurashtra Sundanese Egyptian_Hieroglyphs Javanese
Kaithi Meetei_Mayek Tai_Tham Tai_Viet Batak Brahmi Mandaic Chakma Miao Sharada
Takri Duployan Grantha Khojki Khudawadi Mahajani Manichaean Modi Pahawh_Hmong
Psalter_Pahlavi Siddham Tirhuta Ahom Multani Adlam Bhaiksuki Marchen Newa
Masaram_Gondi Soyombo Zanabazar_Square Dogra Gunjala_Gondi Hanifi_Rohingya
Makasar Medefaidrin Old_Sogdian Sogdian Elymaic Nandinagari
Nyiakeng_Puachue_Hmong Wancho Chorasmian Dives_Akuru Khitan_Small_Script
Yezidi Cypro_Minoan Old_Uyghur Tangsa Toto Vithkuqi Kawi Nag_Mundari Garay
Gurung_Khema Kirat_Rai Ol_Onal Sunuwar Todhri Tulu_Tigalari Beria_Erfe Sidetic
Tai_Yo Tolong_Siki""".split()
JOINING = """Adlam Chorasmian Hanifi_Rohingya Mandaic Manichaean Mongolian Nko
Old_Uyghur Phags_Pa Psalter_Pahlavi Sogdian""".split()
iso = {}
for line in open(os.path.join(root, "script/PropertyValueAliases.txt"),
                 encoding="utf-8"):
    parts = [p.strip() for p in line.split("#", 1)[0].split(";")]
    if len(parts) >= 3 and parts[0] == "sc":
        iso[parts[2]] = parts[1]


def ot(name):
    code = iso[name]
    t = "nko " if code == "Nkoo" else code.lower()
    v = 0
    for ch in t:
        v = v * 256 + ord(ch)
    return v


tags = sorted(ot(n) for n in USE_SCRIPTS)
joining = sorted(ot(n) for n in JOINING)
if len(set(tags)) != len(USE_SCRIPTS) or not set(joining) <= set(tags):
    raise SystemExit("usetable.py: the script lists do not agree")

# ------------------------------------------------------------ the output
rows = ucd.to_ranges(cats, ORDER)
# to_ranges numbers by position in ORDER; the table wants HarfBuzz's numbers.
rows = [[a, b, NUMBER[ORDER[c]]] for a, b, c in rows]


def flat(name, stride, data, per):
    print("(defdata ^:pub %s" % name)
    print("  :emitter kin.lang/flat-array")
    print("  :stride %d" % stride)
    print("  :data [", end="")
    for i in range(0, len(data), per):
        print(("\n         " if i else "") + " ".join(str(x) for x in data[i:i + per]), end="")
    print("]")


print(";; GENERATED by kin/scripts/usetable.py -- do not edit.")
print(";;")
print(";; The Universal Shaping Engine's data (Microsoft's USE specification,")
print(";; as HarfBuzz 14.3.1 states it): the category of every code point, the")
print(";; syllable grammar compiled to a DFA, and the scripts that use it.")
print(";;")
print(";; CATEGORIES are HarfBuzz's numbers; %d ranges, OTHER (0) the default." % len(rows))
print(";; Code points by category:")
for k in ORDER:
    if k in counts:
        print(";;   %2d %-6s %6d" % (NUMBER[k], k, counts[k]))
print(";;")
print(";; THE MACHINE: %d states (%d before minimizing) x %d categories," % (len(trans), unminimized, WIDTH))
print(";; state 0 dead and 1 the start; `us-accept` is 1 + the syllable type")
print(";; a state ends (0: none):")
print(";; 0 virama-terminated, 1 sakot-terminated, 2 standard, 3 number-joiner")
print(";; terminated, 4 numeral, 5 symbol, 6 hieroglyph, 7 broken, 8 non-cluster.")
print(";; Checked against the rules read directly on %d strings." % checked)
print("(ns nome.ustable")
print("  (:require [nome.lang :refer [I32]]")
print("            [kin.lang :refer [defdata defn return let set while if")
print("                              comment do and or + - * < > <= >= == != quot]]))")
print()
print(";; first, last, category")
flat("us-ranges", 3, [x for r in rows for x in r], 3)
print("  :accessors {^I32 us-range-count [^I32 ignored]")
print("              ^I32 us-range-at [^I32 ignored ^I32 row ^I32 field]})")
print()
print(";; the next state, by state and category")
flat("us-trans", WIDTH, [x for r in trans for x in r], WIDTH)
print("  :accessors {^I32 us-trans-at [^I32 ignored ^I32 row ^I32 field]})")
print()
flat("us-accept", 1, [RULES[a - 1][0] + 1 if a else 0 for a in accept], 20)
print("  :accessors {^I32 us-accept-at [^I32 ignored ^I32 row ^I32 field]})")
print()
print(";; OpenType script tags HarfBuzz shapes with this engine, sorted")
flat("us-scripts", 1, tags, 8)
print("  :accessors {^I32 us-script-count [^I32 ignored]")
print("              ^I32 us-script-at [^I32 ignored ^I32 row ^I32 field]})")
print()
print(";; the ones among them that join like Arabic, sorted")
flat("us-joining", 1, joining, 8)
print("  :accessors {^I32 us-joining-count [^I32 ignored]")
print("              ^I32 us-joining-at [^I32 ignored ^I32 row ^I32 field]})")
print("""
(defn ^:pub ^I32 us-category [^I32 cp]
  (comment "The USE category of a code point, HarfBuzz's number; 0 OTHER.")
  (let [^:mut ^I32 lo 0
        ^:mut ^I32 hi (- (us-range-count 0) 1)
        ^:mut ^I32 found 0]
    (while (<= lo hi)
      (do (let [^I32 mid (+ lo (quot (- hi lo) 2))
                ^I32 first (us-range-at 0 mid 0)
                ^I32 last (us-range-at 0 mid 1)]
            (if (< cp first)
              (set hi (- mid 1))
              (if (> cp last)
                (set lo (+ mid 1))
                (do (set found (us-range-at 0 mid 2))
                    (set lo (+ hi 1))))))))
    (return found)))

(defn ^:pub ^I32 us-next [^I32 state ^I32 cat]
  (comment "The machine's next state; 0 is dead.")
  (if (or (< cat 0) (>= cat %d)) (return 0))
  (return (us-trans-at 0 state cat)))

(defn ^:pub ^I32 us-accepts [^I32 state]
  (comment "1 + the syllable type a match ending in this state is, or 0.")
  (return (us-accept-at 0 state 0)))

(defn ^:pub ^I32 us-script [^I32 tag]
  (comment "1 when HarfBuzz shapes this OpenType script with USE.")
  (let [^:mut ^I32 lo 0
        ^:mut ^I32 hi (- (us-script-count 0) 1)]
    (while (<= lo hi)
      (let [^I32 mid (+ lo (quot (- hi lo) 2))
            ^I32 v (us-script-at 0 mid 0)]
        (if (== v tag) (return 1))
        (if (< v tag) (set lo (+ mid 1)) (set hi (- mid 1)))))
    (return 0)))

(defn ^:pub ^I32 us-joins [^I32 tag]
  (comment "1 when this USE script joins like Arabic.")
  (let [^:mut ^I32 lo 0
        ^:mut ^I32 hi (- (us-joining-count 0) 1)]
    (while (<= lo hi)
      (let [^I32 mid (+ lo (quot (- hi lo) 2))
            ^I32 v (us-joining-at 0 mid 0)]
        (if (== v tag) (return 1))
        (if (< v tag) (set lo (+ mid 1)) (set hi (- mid 1)))))
    (return 0)))

(defn ^:pub ^I32 us-selfcheck []
  (comment "1 when the search reaches both ends of the table, answers OTHER")
  (comment "outside Unicode, and the machine's start is live.")
  (let [^I32 n (us-range-count 0)]
    (if (== n 0) (return 0))
    (if (!= (us-category (us-range-at 0 0 0)) (us-range-at 0 0 2)) (return 0))
    (if (!= (us-category (us-range-at 0 (- n 1) 1)) (us-range-at 0 (- n 1) 2)) (return 0))
    (if (!= (us-category 1114112) 0) (return 0))
    (if (== (us-next 1 1) 0) (return 0))
    (return 1)))""" % WIDTH)
