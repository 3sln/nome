#!/usr/bin/env python3
"""Ask a browser what a rounded box's corners actually are, and commit it.

    kin/scripts/radiuscorpus.py            writes test/radius/corners.txt
    kin/scripts/radiuscorpus.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed; `bb radius` reads the file and never looks for a browser.

A ROUNDED BACKGROUND PRINTS AS A PATH, and the path is the answer. Chrome
flattens the four ellipse quarters into a long chain of small beziers, so the
curves themselves are not worth reading -- but THE POINTS AT THE EXTREMES ARE.
Every point where the path touches `x = left` is either an end of the straight
left edge or the tangent where a corner arc meets it, and either way the
distance from the box's corner to that point IS the radius.

So each side is read the same way: take the points at the extreme, take the
range of the other coordinate, and the two radii on that side are the gaps at
its ends. Where the radii meet and there is no straight edge left, the range
collapses to a point and the arithmetic still holds -- the two radii are then
half the side each, which is what §4.5's reduction makes them.

AND THE INNER CURVE IS A CLIP AND NOT A FILL. Asked for `background-clip:
padding-box`, Chrome clips to the OUTER curve and rasterises the inset
background into a form, so the inner radii are nowhere in the file. Asked for
`overflow: hidden` instead -- which §4.3 says clips `to the curved padding
edge` -- it writes that curve out as a clip path, and the same reading works
on it. So the outer cases are filled paths and the inner ones are clip paths,
and both are read by their extremes.
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "radius", "corners.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

PAGE_W, PAGE_H = 496, 296
AT = 24
LU, PCT = 64, 100
EPS = 0.02        # CSS px; a path coordinate is written to seven digits

# (name, box w, box h, border-radius, border widths, mode)
#
# `mode` is "fill" -- a background on the border box, painted -- or "clip",
# where the box gets `overflow: hidden` and a child that fills it, so that
# what Chrome writes out is §4.3's curved PADDING edge.
CASES = [
    ("even", 301, 203, "40px", "0", "fill"),
    ("four", 301, 203, "20px 50px 80px 10px", "0", "fill"),
    ("split", 301, 203, "200px 30px 90px 5px / 150px 20px 60px 45px", "0",
     "fill"),
    ("zero", 301, 203, "0", "0", "fill"),
    ("one-corner", 301, 203, "0 90px 0 0", "0", "fill"),
    # §4.1's percentages: `refer to the corresponding dimension of the
    # border box`, so 30% on an oblong is an ellipse and not a circle.
    ("pct", 301, 203, "30%", "0", "fill"),
    ("pct-mixed", 301, 203, "10% 40% 25% 5%", "0", "fill"),
    ("pct-split", 301, 203, "40% / 20%", "0", "fill"),
    # §4.5's reduction, in each axis and in both at once.
    ("over-width", 301, 203, "200px", "0", "fill"),
    ("over-height", 301, 203,
     "200px 200px 200px 200px / 150px 150px 150px 150px", "0", "fill"),
    ("over-both", 301, 203, "260px", "0", "fill"),
    ("over-one-side", 301, 203, "250px 250px 10px 10px", "0", "fill"),
    ("over-pct", 301, 203, "70%", "0", "fill"),
    # AND THE REDUCTION TOUCHES CORNERS THAT HAD ROOM. The bottom pair
    # here is small and still shrinks, which is the whole of the note
    # under §4.5.
    ("over-spare", 301, 203, "290px 290px 12px 12px / 30px 30px 12px 12px",
     "0", "fill"),
    # §4.2's step inwards, with a frame whose sides differ -- which is the
    # only kind that says which thickness each radius loses.
    ("inner-even", 301, 203, "40px", "17px", "clip"),
    ("inner-sides", 301, 203, "40px", "5px 31px 13px 23px", "clip"),
    ("inner-small", 301, 203, "10px", "17px", "clip"),
    ("inner-mixed", 301, 203, "60px 20px 90px 8px", "11px 29px 7px 19px",
     "clip"),
    ("inner-pct", 301, 203, "30%", "13px 7px 21px 29px", "clip"),
    ("inner-over", 301, 203, "260px", "17px", "clip"),
    ("inner-zero", 301, 203, "0", "17px", "clip"),
    # A corner whose VERTICAL radius is the one the border eats. Chrome
    # squares the whole corner when either of a pair reaches nothing, and
    # nothing else in the corpus reaches that except across.
    ("inner-flat", 301, 203, "60px / 8px", "19px 5px 5px 5px", "clip"),
]


def html_for(case):
    name, bw, bh, radius, border, mode = case
    inside = ""
    extra = "background:rgb(200,40,60);"
    if mode == "clip":
        inside = "<div class=fill></div>"
        extra = "overflow:hidden;"
    return """<!doctype html><meta charset=utf-8><style>
@page { size: %dpx %dpx; margin: 0 }
html,body { margin:0; padding:0 }
.box { width:%dpx; height:%dpx; margin:%dpx; %s
  box-sizing:border-box; border-style:solid; border-color:transparent;
  border-width:%s; border-radius:%s }
.fill { width:100%%; height:100%%; background:rgb(200,40,60) }
</style>
<div class=box>%s</div>
""" % (PAGE_W, PAGE_H, bw, bh, AT, extra, border, radius, inside)


def mul(m, n):
    a, b, c, d, e, f = m
    A, B, C, D, E, F = n
    return (a * A + b * C, a * B + b * D, c * A + d * C, c * B + d * D,
            e * A + f * C + E, e * B + f * D + F)


def apply(m, x, y):
    a, b, c, d, e, f = m
    return (a * x + c * y + e, b * x + d * y + f)


OPERANDS = {"m": 2, "l": 2, "c": 6, "v": 4, "y": 4, "re": 4, "cm": 6}


def paths(stream, want):
    """Every filled (or clipping) path, as points in device points."""
    out, cur, stack, ctm, nums = [], [], [], (1, 0, 0, 1, 0, 0), []
    clipping = False
    for t in stream.split():
        try:
            nums.append(float(t))
            continue
        except ValueError:
            pass
        if t.startswith("/"):
            nums = []
            continue
        if t == "q":
            stack.append(ctm)
        elif t == "Q" and stack:
            ctm = stack.pop()
        elif t == "cm" and len(nums) >= 6:
            ctm = mul(tuple(nums[-6:]), ctm)
        elif t in ("m", "l") and len(nums) >= 2:
            # A STRAIGHT SEGMENT HAS TWO ENDS AND ONLY ONE OF THEM IS AN
            # `l`: the other is wherever the pen already was, which is an
            # `m` or the last point of an arc. Both are marked, because
            # both are tangents and the radius is measured from either.
            if t == "l" and cur:
                cur[-1][2] = True
            cur.append(list(apply(ctm, nums[-2], nums[-1])) + [t == "l"])
        elif t == "c" and len(nums) >= 6:
            cur.append(list(apply(ctm, nums[-2], nums[-1])) + [False])
        elif t == "re" and len(nums) >= 4:
            x, y, w, h = nums[-4:]
            for px, py in ((x, y), (x + w, y), (x + w, y + h), (x, y + h)):
                cur.append(list(apply(ctm, px, py)) + [True])
        elif t in ("f", "f*", "B", "B*"):
            if cur and want == "fill":
                out.append(cur)
            cur, clipping = [], False
        elif t in ("W", "W*"):
            clipping = True
        elif t in ("n", "S", "s"):
            if cur and clipping and want == "clip":
                out.append(cur)
            cur, clipping = [], False
        nums = []
    return out


def px_of(x, y):
    return (x / 0.75, (PAGE_H * 0.75 - y) / 0.75)


def corners(points):
    """The eight radii of a rounded rectangle, from its own outline.

    A RADIUS IS READ OFF THE STRAIGHT EDGE IT ENDS AT, and only there.
    Chrome flattens each arc into small beziers, and where a corner is much
    wider than it is tall the flattened curve runs within a hundredth of a
    pixel of the edge for several pixels either side of the tangent -- so
    the extreme points of the CURVE say nothing about where it left the
    edge. The endpoints of the straight segment do.

    Where two arcs meet and there is no straight segment on that side, the
    path cannot say how the side was divided between them, and both radii
    come back as -1 for the gate to skip.
    """
    pts = [px_of(p[0], p[1]) + (p[2],) for p in points]
    left = min(p[0] for p in pts)
    right = max(p[0] for p in pts)
    top = min(p[1] for p in pts)
    bottom = max(p[1] for p in pts)
    flat = [p for p in pts if p[2]]

    def along(fixed, at, other):
        got = [p[other] for p in flat if abs(p[fixed] - at) < EPS]
        if len(got) < 2:
            return None
        return (min(got), max(got))

    at_left = along(0, left, 1)
    at_right = along(0, right, 1)
    at_top = along(1, top, 0)
    at_bottom = along(1, bottom, 0)

    def pair(span, lo, hi):
        if span is None:
            return (-1.0, -1.0)
        return (span[0] - lo, hi - span[1])

    tlh, trh = pair(at_top, left, right)
    blh, brh = pair(at_bottom, left, right)
    tlv, blv = pair(at_left, top, bottom)
    trv, brv = pair(at_right, top, bottom)
    return {
        "box": (left, top, right - left, bottom - top),
        "tlh": tlh, "tlv": tlv, "trh": trh, "trv": trv,
        "brh": brh, "brv": brv, "blh": blh, "blv": blv,
    }


def read(pdf_path, want):
    """The corners of the painted path, or of the innermost clip.

    A fill is the largest one there is -- the page paints nothing else. A
    CLIP is the smallest: Chrome clips the whole page first, and the one
    that matters is the rounded one inside it.
    """
    import pypdf
    page = pypdf.PdfReader(pdf_path).pages[0]
    got = [p for p in paths(page.get_contents().get_data().decode("latin1"),
                            want) if len(p) >= 4]
    if not got:
        return None, "the page has no %s path" % want
    def area(p):
        xs = [q[0] for q in p]
        ys = [q[1] for q in p]
        return (max(xs) - min(xs)) * (max(ys) - min(ys))

    best = max(got, key=area) if want == "fill" else min(got, key=area)
    return corners(best), None


def lu(v):
    return int(round(v * LU))


def spec_of(radius):
    """`border-radius` as eight (kind, value) pairs, in kin's order.

    Only the forms the cases use: one to four values, optionally with a
    `/` and one to four more. A parser lives in the cascade; this is the
    generator saying what it wrote.
    """
    halves = radius.split("/")
    out = []
    for half in halves:
        parts = half.split()
        while len(parts) < 4:
            # css-backgrounds-3 §4.1's expansion: one value is all four,
            # two are the diagonals, three leave the fourth to the second.
            if len(parts) == 1:
                parts = parts * 4
            elif len(parts) == 2:
                parts = [parts[0], parts[1], parts[0], parts[1]]
            else:
                parts = [parts[0], parts[1], parts[2], parts[1]]
        out.append(parts)
    if len(out) == 1:
        out.append(out[0])
    pairs = []
    for i in range(4):
        for half in out:
            p = half[i]
            if p.endswith("%"):
                pairs.append((1, int(round(float(p[:-1]) * PCT))))
            else:
                pairs.append((0, lu(float(p.rstrip("px")))))
    return pairs


def sides_of(text):
    """A `border` or `padding` shorthand as four lengths, in lu."""
    parts = text.split()
    while len(parts) < 4:
        if len(parts) == 1:
            parts = parts * 4
        elif len(parts) == 2:
            parts = [parts[0], parts[1], parts[0], parts[1]]
        else:
            parts = [parts[0], parts[1], parts[2], parts[1]]
    return [lu(float(p.rstrip("px"))) for p in parts]


def main(argv):
    chrome = None
    for c in CHROME:
        if os.path.sep in c:
            if os.path.exists(c):
                chrome = c
                break
        else:
            from shutil import which
            if which(c):
                chrome = which(c)
                break
    if chrome is None:
        print("  no Chrome; looked for:\n    " + "\n    ".join(CHROME))
        return 2
    try:
        import pypdf  # noqa: F401
    except ImportError:
        print("  needs pypdf")
        return 2

    lines = [
        "# What a rounded box's corners actually are, per Chrome, printed.",
        "# Written by kin/scripts/radiuscorpus.py; see",
        "# test/radius/README.md. LENGTHS ARE LAYOUT UNITS, a 64th of a CSS",
        "# pixel, read off the painted path's own extremes.",
        "#",
        "# case <name> box <w> <h> edge <0 border, 1 padding>",
        "#   border <top> <right> <bottom> <left>",
        "#   radius <kind> <value> x8   0 length, 1 percent (hundredths),",
        "#                              in the order tl-across, tl-down,",
        "#                              tr-across, tr-down, br, bl",
        "#   -> used <r> x8             the same order, on the painted edge;",
        "#                              -1 where two arcs met and the path",
        "#                              cannot say how the side was split",
        ""]
    work = tempfile.mkdtemp(prefix="nome-radius")
    dropped = []
    for case in CASES:
        name, bw, bh, radius, border, mode = case
        src = os.path.join(work, name + ".html")
        with open(src, "w") as f:
            f.write(html_for(case))
        pdf = os.path.join(work, name + ".pdf")
        subprocess.run([chrome, "--headless", "--disable-features=MacAppCodeSignClone", "--disable-gpu", "--no-sandbox",
                        "--print-to-pdf=" + pdf, "--no-pdf-header-footer",
                        src], capture_output=True)
        if not os.path.exists(pdf):
            dropped.append((name, "Chrome printed nothing"))
            continue
        got, why = read(pdf, mode)
        if got is None:
            dropped.append((name, why or "the painted corners cannot be"
                            " read off the path"))
            continue
        # `box-sizing: border-box` makes the declared size the border
        # box; a clip case steps in by the border.
        bd = sides_of(border)
        want_w = bw * LU
        want_h = bh * LU
        if mode == "clip":
            want_w -= bd[1] + bd[3]
            want_h -= bd[0] + bd[2]
        if abs(lu(got["box"][2]) - want_w) > 2 or \
                abs(lu(got["box"][3]) - want_h) > 2:
            dropped.append((name, "the painted box is %g by %g and not %g by"
                            " %g" % (got["box"][2], got["box"][3],
                                     want_w / LU, want_h / LU)))
            continue
        pairs = spec_of(radius)
        lines.append(
            "case %s box %d %d edge %d border %s radius %s -> used %s"
            % (name, bw * LU, bh * LU, 0 if mode == "fill" else 1,
               " ".join(str(v) for v in bd),
               " ".join("%d %d" % p for p in pairs),
               " ".join("-1" if got[k] < 0 else str(lu(got[k]))
                        for k in ("tlh", "tlv", "trh", "trv", "brh",
                                  "brv", "blh", "blv"))))
    body = "\n".join(lines) + "\n"
    if dropped:
        body += "\n# Not here:\n"
        for name, why in dropped:
            body += "#   %s: %s\n" % (name, why)
    if "--check" in argv:
        old = open(OUT).read() if os.path.exists(OUT) else ""
        print("  same" if old == body else "  DIFFERS")
        return 0 if old == body else 1
    os.makedirs(os.path.dirname(OUT), exist_ok=True)
    with open(OUT, "w") as f:
        f.write(body)
    print("  %d cases, %d dropped -> %s"
          % (len(CASES) - len(dropped), len(dropped),
             os.path.relpath(OUT, REPO)))
    for name, why in dropped:
        print("    dropped %s: %s" % (name, why))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
