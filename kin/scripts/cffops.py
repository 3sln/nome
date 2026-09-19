#!/usr/bin/env python3
"""Build test/cff/Operators.otf -- every Type 2 operator nome runs.

    kin/scripts/cffops.py

`SubsetLatinCFF.otf` is a real font's outlines in a CFF container, and like
most CFFs built by a tool it uses about half the charstring language:
fourteen operators, no subroutines, no hints, no flex. The other half had no
corpus, and code with no corpus is code that is wrong and does not know it
(D373).

So this font is written as CHARSTRINGS RATHER THAN OUTLINES. Each glyph is a
program chosen to reach one corner of TN 5177 -- the leading odd number of
`hhcurveto`, the trailing fifth of `hvcurveto`, a `hintmask` whose length
depends on stems declared three operators earlier, a width in front of a
stem operator rather than a moveto, a local subroutine that calls a global
one -- and fontTools then runs it and says what it drew.

THE SHAPES ARE NONSENSE AND THAT IS FINE. Nothing here has to look like a
letter; it has to exercise an operator and be reproducible.
"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.join(HERE, "..", "..")
OUT = os.path.join(REPO, "test", "cff", "Operators.otf")

UPEM = 1000
NOMINAL = 500
DEFAULT = 400

# Subroutines, referred to by BIASED number: with fewer than 1240 of them
# the bias is 107, so subroutine 0 is called as -107.
LOCAL = [
    [20, 30, "rlineto", "return"],
    [10, "hlineto", 15, "vlineto", "return"],
    # NO `return` AT THE END. TN 5177 §3.1: `the charstring itself may end
    # with a return or endchar operator, but this is not required` -- so
    # falling off the end of a subroutine is a return, not a fault.
    [25, 35, "rlineto"],
]
GLOBAL = [
    [40, 0, 0, 40, -40, 0, "rrcurveto", "return"],
]

GLYPHS = {
    # no width: the charstring starts with the operator's own arguments
    ".notdef": [50, 50, "rmoveto", 100, "hlineto", 200, "vlineto",
                -100, "hlineto", "endchar"],
    # a width in front of an rmoveto -- three arguments where two belong
    "wideA": [120, 0, 0, "rmoveto", 100, 100, "rlineto", "endchar"],
    # a width in front of an hmoveto, and a width in front of an endchar
    "wideB": [-60, 40, "hmoveto", 80, "vlineto", "endchar"],
    "wideC": [-30, "endchar"],
    # a width in front of a STEM operator, which is the case a reader that
    # only looked at movetos would miss
    "wideD": [77, 0, 100, 200, 100, "hstemhm", 50, 50, "rmoveto",
              60, 60, "rlineto", "endchar"],
    # hints of every kind, and a hintmask whose length follows from them
    "hints": [0, 100, 200, 100, "hstem", 0, 50, 150, 50, "vstem",
              10, 10, "rmoveto", 40, 40, "rlineto", "endchar"],
    "masked": [0, 100, 200, 100, "hstemhm", 0, 50, 150, 50, "hintmask",
               bytes([0xF0]),
               20, 20, "rmoveto", 30, "hlineto", "hintmask",
               bytes([0x80]), 30, "vlineto", "endchar"],
    "counted": [0, 100, 200, 100, "hstemhm", 0, 50, "vstemhm",
                "cntrmask", bytes([0xE0]),
                5, 5, "rmoveto", 25, 25, "rlineto", "endchar"],
    # nine stems, so the mask is two bytes rather than one -- the case that
    # separates a reader that divides from one that rounds up
    "ninestems": [0, 10, 20, 10, 40, 10, 60, 10, 80, 10, 100, 10, 120, 10,
                  140, 10, 160, 10, "hstemhm", "hintmask",
                  bytes([255, 128]),
                  0, 0, "rmoveto", 70, 70, "rlineto", "endchar"],
    # lines: hlineto and vlineto with one argument and with many
    "lines1": [0, 0, "rmoveto", 50, "hlineto", "endchar"],
    "lines2": [0, 0, "rmoveto", 50, 60, 70, 80, 90, "hlineto", "endchar"],
    "lines3": [0, 0, "rmoveto", 50, 60, 70, 80, "vlineto", "endchar"],
    # curves: the leading odd number, and the trailing fifth
    "hh1": [0, 0, "rmoveto", 10, 20, 30, 40, "hhcurveto", "endchar"],
    "hh2": [0, 0, "rmoveto", 5, 10, 20, 30, 40, "hhcurveto", "endchar"],
    "vv1": [0, 0, "rmoveto", 10, 20, 30, 40, "vvcurveto", "endchar"],
    "vv2": [0, 0, "rmoveto", 5, 10, 20, 30, 40, "vvcurveto", "endchar"],
    "hv1": [0, 0, "rmoveto", 10, 20, 30, 40, "hvcurveto", "endchar"],
    "hv2": [0, 0, "rmoveto", 10, 20, 30, 40, 50, "hvcurveto", "endchar"],
    "hv3": [0, 0, "rmoveto", 10, 20, 30, 40, 50, 60, 70, 80,
            "hvcurveto", "endchar"],
    "hv4": [0, 0, "rmoveto", 10, 20, 30, 40, 50, 60, 70, 80, 90,
            "hvcurveto", "endchar"],
    "vh1": [0, 0, "rmoveto", 10, 20, 30, 40, "vhcurveto", "endchar"],
    "vh2": [0, 0, "rmoveto", 10, 20, 30, 40, 50, "vhcurveto", "endchar"],
    "vh3": [0, 0, "rmoveto", 10, 20, 30, 40, 50, 60, 70, 80, 90,
            "vhcurveto", "endchar"],
    "rr": [0, 0, "rmoveto", 10, 20, 30, 40, 50, 60, 10, 20, 30, 40, 50, 60,
           "rrcurveto", "endchar"],
    "rcl": [0, 0, "rmoveto", 10, 20, 30, 40, 50, 60, 70, 80, "rcurveline",
            "endchar"],
    "rlc": [0, 0, "rmoveto", 10, 20, 30, 40, 50, 60, 70, 80, 90, 100,
            "rlinecurve", "endchar"],
    # the four flex operators
    "flex": [0, 0, "rmoveto", 10, 5, 20, 10, 30, 5, 30, -5, 20, -10, 10, -5,
             50, "flex", "endchar"],
    "hflex": [0, 0, "rmoveto", 10, 20, 8, 30, 30, 20, 10, "hflex",
              "endchar"],
    "hflex1": [0, 0, "rmoveto", 10, 4, 20, 8, 30, 30, 20, -8, 10, "hflex1",
               "endchar"],
    "flex1": [0, 0, "rmoveto", 10, 4, 20, 8, 30, 6, 30, -6, 20, -8, 10,
              "flex1", "endchar"],
    # subroutines: local, global, and a local that calls a global
    "sub1": [0, 0, "rmoveto", -107, "callsubr", "endchar"],
    "sub2": [0, 0, "rmoveto", -106, "callsubr", "endchar"],
    "gsub1": [0, 0, "rmoveto", -107, "callgsubr", "endchar"],
    "nested": [0, 0, "rmoveto", -107, "callsubr", -107, "callgsubr",
               -106, "callsubr", "endchar"],
    "noreturn": [0, 0, "rmoveto", -105, "callsubr", 10, 10, "rlineto",
                 "endchar"],
    # a leading odd number AND more than one curve, so a reader that gave
    # the leading number to every curve rather than the first is caught
    "hh3": [0, 0, "rmoveto", 5, 10, 20, 30, 40, 50, 60, 70, 80,
            "hhcurveto", "endchar"],
    "vv3": [0, 0, "rmoveto", 5, 10, 20, 30, 40, 50, 60, 70, 80,
            "vvcurveto", "endchar"],
    # four declared stems and five implicit ones: nine in all, so the mask
    # is two bytes and a reader that ignored the operands still on the
    # stack would read one
    # AND THE OPERATOR AFTER THE SECOND MASK READS FROM THE BOTTOM OF THE
    # STACK. `rmoveto` takes the top two arguments, so a stray operand left
    # by a mask read one byte short is invisible to it; `rlineto` walks
    # from the bottom, so the same stray operand moves every number along
    # and the line comes out somewhere else.
    "masked9": [0, 10, 20, 10, 40, 10, 60, 10, "hstemhm",
                0, 10, 20, 10, 40, 10, 60, 10, 80, 10, "hintmask",
                bytes([255, 128]), 0, 0, "rmoveto", 30, "hlineto",
                "hintmask", bytes([255, 128]), 20, 20, "rlineto",
                "endchar"],
    # NO `twowidths` GLYPH. A charstring whose first stack-clearing
    # operator takes a width and whose SECOND has a spare argument too is
    # malformed, TN 5177 says nothing about it, and implementations
    # differ -- fontTools reads the first two arguments of that second
    # rmoveto and nome reads the last two. A corpus whose authority is
    # another implementation cannot settle undefined behaviour, so nome's
    # guard against taking a width twice is recorded as unreachable
    # rather than tested against a coin toss.
    # several contours, so a second rmoveto follows a drawing operator
    "twopaths": [0, 0, "rmoveto", 40, 40, "rlineto", 100, 0, "rmoveto",
                 40, -40, "rlineto", "endchar"],
    # THE TWO NOME REFUSES. `seac` is `endchar` with four operands and is
    # deprecated; a 16.16 operand is a fraction and SPEC §7 has no room for
    # one. Both are legal Type 2 and both must come back as a named code
    # rather than as a plausible path.
    "seac": [0, 0, "rmoveto", 100, 50, 65, 194, "endchar"],
    "fixed": [0, 0, "rmoveto", 10.5, 20, "rlineto", "endchar"],
}

# The glyphs above that nome must refuse, and why.
REFUSED = {"seac": "unsupported", "fixed": "unsupported"}


def main(argv):
    try:
        from fontTools.fontBuilder import FontBuilder
        from fontTools.misc.psCharStrings import T2CharString
        from fontTools.cffLib import SubrsIndex
    except ImportError:
        print("  SKIP fontTools is not installed")
        return 0

    order = [".notdef"] + sorted(n for n in GLYPHS if n != ".notdef")
    charstrings = {n: T2CharString(program=list(GLYPHS[n])) for n in order}

    fb = FontBuilder(UPEM, isTTF=False)
    fb.setupGlyphOrder(order)
    fb.setupCharacterMap({0x41 + i: n for i, n in enumerate(order[1:26])})
    fb.setupCFF("Operators", {"FullName": "CFF Operators"}, charstrings,
                {"nominalWidthX": NOMINAL, "defaultWidthX": DEFAULT})
    cff = fb.font["CFF "].cff
    priv = cff["Operators"].Private
    local = SubrsIndex()
    for prog in LOCAL:
        cs = T2CharString(program=list(prog))
        cs.private = priv
        local.append(cs)
    priv.Subrs = local
    for prog in GLOBAL:
        cs = T2CharString(program=list(prog))
        cs.private = priv
        cff.GlobalSubrs.append(cs)
    for cs in charstrings.values():
        cs.private = priv
        cs.globalSubrs = cff.GlobalSubrs
    # the advance every glyph really has, which is what the charstring's
    # optional width has to come back as
    widths = {}
    for n in order:
        prog = GLYPHS[n]
        w = DEFAULT
        head = [t for t in prog if not isinstance(t, str)]
        first = next((i for i, t in enumerate(prog) if isinstance(t, str)),
                     len(prog))
        op = prog[first] if first < len(prog) else None
        takes = {"rmoveto": 2, "hmoveto": 1, "vmoveto": 1, "endchar": 0}
        if op in takes:
            if first - 0 > takes[op]:
                w = NOMINAL + prog[0]
        elif op in ("hstem", "vstem", "hstemhm", "vstemhm", "hintmask",
                    "cntrmask"):
            if first % 2 == 1:
                w = NOMINAL + prog[0]
        widths[n] = (w, 0)
        _ = head
    fb.setupHorizontalMetrics(widths)
    fb.setupHorizontalHeader(ascent=800, descent=-200)
    fb.setupNameTable({"familyName": "CFFOperators", "styleName": "Regular"})
    fb.setupOS2()
    fb.setupPost()
    os.makedirs(os.path.dirname(OUT), exist_ok=True)
    fb.save(OUT)
    print("  wrote %s: %d glyphs, %d local subrs, %d global subrs, %d bytes"
          % (os.path.relpath(OUT, REPO), len(order), len(LOCAL), len(GLOBAL),
             os.path.getsize(OUT)))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
