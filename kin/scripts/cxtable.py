#!/usr/bin/env python3
"""Write kin/cxtable.kin: the colour conversion matrices and white points.

    kin/scripts/cxtable.py > kin/cxtable.kin

css-color-4 names its spaces by CHROMATICITIES AND A WHITE POINT, and
gives matrices in its sample code as a convenience. The chromaticities are
the normative part, so they are what is written here and the matrices are
DERIVED -- D375's rule, that a corpus whose authority is another
implementation cannot settle behaviour that implementation is itself
choosing. A matrix copied out of anyone's sample code would be a number
nobody here could check.

IN EXACT RATIONALS AND NOT IN FLOATING POINT. Every chromaticity is a
terminating decimal, every operation below is a rational one, and the
single rounding is the last: half away from zero at the scale, per SPEC
§7.1 rule 4. Two machines cannot disagree about a Fraction, which is the
whole reason a generated table is committed rather than computed at
startup (rule 3).

THE SCALE IS 2^28. The largest entry any of these matrices holds is about
3.25 -- `XYZ` to linear sRGB -- so 2^28 leaves three bits of headroom in an
i32 and resolves to four parts in a thousand million, which is far finer
than the six significant digits CSS serialises. A power of two divides
without a second rounding, which a decimal scale would not.

WHAT IS NOT HERE IS THE TRANSFER FUNCTIONS. sRGB's 2.4 power, ProPhoto's
1.8, the two linear segments and Rec.2020's alpha and beta are arithmetic
rather than a table, and they wait on `po-pow`'s domain the way the cube
root did. This file is the matrices and the white points, which is what
rule 3 asks to be generated or not to exist.
"""
from fractions import Fraction as F
import sys

SCALE = 1 << 28

# ------------------------------------------------------------------ data
#
# css-color-4 §10. A white point is given as a chromaticity and turned into
# an XYZ triple with Y = 1, which is what every matrix below is relative to.

WHITE = {
    "D50": (F("0.3457"), F("0.3585")),
    "D65": (F("0.3127"), F("0.3290")),
}

# Primaries, and which white each space is relative to. ProPhoto is the one
# that is native to D50; every other RGB space here is D65.
SPACES = [
    ("srgb",         "D65", ("0.640", "0.330"), ("0.300", "0.600"),
                            ("0.150", "0.060")),
    ("display-p3",   "D65", ("0.680", "0.320"), ("0.265", "0.690"),
                            ("0.150", "0.060")),
    ("a98-rgb",      "D65", ("0.6400", "0.3300"), ("0.2100", "0.7100"),
                            ("0.1500", "0.0600")),
    ("prophoto-rgb", "D50", ("0.734699", "0.265301"),
                            ("0.159597", "0.840403"),
                            ("0.036598", "0.000105")),
    ("rec2020",      "D65", ("0.708", "0.292"), ("0.170", "0.797"),
                            ("0.131", "0.046")),
]

# The Bradford cone response, which css-color-4 §14.1 names for adapting
# between D65 and D50. It is a published constant rather than something
# derived, so it is written out and cited rather than computed.
BRADFORD = [[F("0.8951"), F("0.2664"), F("-0.1614")],
            [F("-0.7502"), F("1.7135"), F("0.0367")],
            [F("0.0389"), F("-0.0685"), F("1.0296")]]

# OKLab's two matrices are FITTED AND NOT DERIVED -- Ottosson chose them to
# make the space behave, and css-color-4 §14.3 gives them as constants. So
# they are copied, at the precision the specification prints, and the
# inverses below are derived from them rather than copied beside them, so
# that a round trip is a law here and not a coincidence of two listings.
XYZ_TO_LMS = [
    [F("0.8190224432164319"), F("0.3619062562801221"),
     F("-0.12887378261216414")],
    [F("0.0329836671980271"), F("0.9292868468965546"),
     F("0.03614466816999844")],
    [F("0.048177199566046255"), F("0.26423952494422764"),
     F("0.6335478258136937")],
]
LMS_TO_OKLAB = [
    [F("0.2104542553"), F("0.7936177850"), F("-0.0040720468")],
    [F("1.9779984951"), F("-2.4285922050"), F("0.4505937099")],
    [F("0.0259040371"), F("0.7827717662"), F("-0.8086757660")],
]

# ------------------------------------------------------- rational linear
# algebra, by the adjugate and not by elimination: three by three is small
# enough that the closed form is shorter than a pivot rule, and it has no
# choices in it for two runs to make differently.


def mul(a, b):
    return [[sum(a[i][k] * b[k][j] for k in range(3)) for j in range(3)]
            for i in range(3)]


def apply(m, v):
    return [sum(m[i][k] * v[k] for k in range(3)) for i in range(3)]


def det(m):
    return (m[0][0] * (m[1][1] * m[2][2] - m[1][2] * m[2][1])
            - m[0][1] * (m[1][0] * m[2][2] - m[1][2] * m[2][0])
            + m[0][2] * (m[1][0] * m[2][1] - m[1][1] * m[2][0]))


def inv(m):
    d = det(m)
    if d == 0:
        raise ValueError("singular")
    c = [[0] * 3 for _ in range(3)]
    for i in range(3):
        for j in range(3):
            r = [x for x in range(3) if x != i]
            s = [x for x in range(3) if x != j]
            minor = (m[r[0]][s[0]] * m[r[1]][s[1]]
                     - m[r[0]][s[1]] * m[r[1]][s[0]])
            c[j][i] = minor * (1 if (i + j) % 2 == 0 else -1) / d
    return c


def diag(v):
    return [[v[0], 0, 0], [0, v[1], 0], [0, 0, v[2]]]


def white_xyz(name):
    x, y = WHITE[name]
    return [x / y, F(1), (1 - x - y) / y]


def rgb_to_xyz(prims, white):
    """css-color-4 §14: the primaries as columns, scaled so that (1,1,1)
    is the white point exactly."""
    cols = []
    for (xs, ys) in prims:
        x, y = F(xs), F(ys)
        cols.append([x / y, F(1), (1 - x - y) / y])
    m0 = [[cols[j][i] for j in range(3)] for i in range(3)]
    s = apply(inv(m0), white)
    return mul(m0, diag(s))


def adapt(src, dst):
    """§14.1: the Bradford chromatic adaptation from one white to another."""
    a, b = apply(BRADFORD, src), apply(BRADFORD, dst)
    return mul(inv(BRADFORD), mul(diag([b[i] / a[i] for i in range(3)]),
                                  BRADFORD))


def q(f):
    """Half away from zero, per SPEC §7.1 rule 4. The only rounding here."""
    n, d = (f * SCALE).numerator, (f * SCALE).denominator
    if n >= 0:
        return (2 * n + d) // (2 * d)
    return -((-2 * n + d) // (2 * d))


# --------------------------------------------------------------- the rows

rows = []      # (name, comment, 3x3 of Fractions)
for name, wname, r, g, b in SPACES:
    w = white_xyz(wname)
    m = rgb_to_xyz([r, g, b], w)
    rows.append(("%s-to-xyz" % name,
                 "linear %s to XYZ, relative to %s" % (name, wname), m))
    rows.append(("xyz-to-%s" % name,
                 "XYZ relative to %s, to linear %s" % (wname, name), inv(m)))
rows.append(("d65-to-d50", "Bradford, XYZ D65 to XYZ D50",
             adapt(white_xyz("D65"), white_xyz("D50"))))
rows.append(("d50-to-d65", "Bradford, XYZ D50 to XYZ D65",
             adapt(white_xyz("D50"), white_xyz("D65"))))
rows.append(("xyz-to-lms", "XYZ D65 to OKLab's cone response", XYZ_TO_LMS))
rows.append(("lms-to-oklab", "the cube roots of LMS to OKLab", LMS_TO_OKLAB))
rows.append(("oklab-to-lms", "OKLab to the cube roots of LMS",
             inv(LMS_TO_OKLAB)))
rows.append(("lms-to-xyz", "OKLab's cone response to XYZ D65",
             inv(XYZ_TO_LMS)))

whites = [("d50", "D50, which Lab and LCH are relative to", "D50"),
          ("d65", "D65, which every other space here is relative to", "D65")]

# --------------------------------------------------------------- the file

out = []
w = out.append
w(""";; GENERATED by kin/scripts/cxtable.py -- do not edit.
;;
;; The colour conversion matrices of css-color-4 and the two white points
;; they are relative to, scaled by %d and rounded half away from zero.
;;
;; DERIVED FROM CHROMATICITIES AND NOT COPIED FROM SAMPLE CODE. §10 names
;; each space by its primaries and its white point, which is the normative
;; part; the matrices in §14's sample code are a convenience, and a number
;; copied from one would be a number nobody here could check. The generator
;; works in exact rationals and rounds once, at the end.
;;
;; THE SCALE IS A POWER OF TWO so that dividing by it is exact where the
;; multiply was, and large enough that the largest entry -- about 3.25, in
;; XYZ to linear sRGB -- keeps three bits of headroom in an i32.
;;
;; THE TRANSFER FUNCTIONS ARE NOT HERE. They are arithmetic rather than a
;; table, and they wait on `po-pow`'s domain the way the cube root did.
(ns nome.cxtable
  (:require [nome.lang :refer [I32]]
            [kin.lang :refer [defdata defn return comment]]))
""" % SCALE)

w("(defn ^:pub ^I32 cx-one []")
w('  (comment "What a matrix entry of one comes back as, and the scale")')
w('  (comment "every entry in this file is written at.")')
w("  (return %d))\n" % SCALE)

for i, (name, why, _m) in enumerate(rows):
    w("(defn ^:pub ^I32 cx-%s []" % name)
    w('  (comment "%s.")' % why)
    w("  (return %d))\n" % i)

for i, (name, why, _k) in enumerate(whites):
    w("(defn ^:pub ^I32 cx-white-%s []" % name)
    w('  (comment "%s.")' % why)
    w("  (return %d))\n" % i)

w(";; A row per matrix, nine cells each, read across: cell `3i + j` is the")
w(";; entry in row `i` and column `j`, so an output component is the dot")
w(";; product of one row of three with the three input components.")
w("(defdata ^:pub cx-m")
w("  :emitter kin.lang/flat-array")
w("  :stride 9")
body = []
for name, _why, m in rows:
    cells = [q(m[i][j]) for i in range(3) for j in range(3)]
    body.append("         " + " ".join(str(c) for c in cells))
w("  :data [%s]" % "\n".join(body).strip())
w("  :accessors {^I32 cx-count [^I32 ignored]")
w("              ^I32 cx-at [^I32 ignored ^I32 m ^I32 cell]})\n")

w(";; The white points, X Y Z across, with Y one by construction.")
w("(defdata ^:pub cx-w")
w("  :emitter kin.lang/flat-array")
w("  :stride 3")
wbody = []
for _name, _why, key in whites:
    wbody.append("         " + " ".join(str(q(c)) for c in white_xyz(key)))
w("  :data [%s]" % "\n".join(wbody).strip())
w("  :accessors {^I32 cx-white-count [^I32 ignored]")
w("              ^I32 cx-white-at [^I32 ignored ^I32 w ^I32 cell]})")

sys.stdout.write("\n".join(out) + "\n")
