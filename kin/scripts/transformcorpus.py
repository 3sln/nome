#!/usr/bin/env python3
"""Ask a browser where a transformed box lands, and commit the answer.

    kin/scripts/transformcorpus.py            writes test/transform/boxes.txt
    kin/scripts/transformcorpus.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed.

WHAT IS RECORDED IS WHERE THE CORNERS WENT, not the matrix Chrome wrote.  A
transform prints as a `cm` and the box as a path inside it, so a reader that
accumulates the current transformation matrix -- which this one does, as
every corpus reader here does -- sees the composed mapping directly.  That
is the better thing to record: §3's model is `post-multiply the
transformation matrix TM of the element by p local`, a statement about
POINTS, and how a browser chose to factor the matrix on the way is its own
business.

THE PAGE IS A MULTIPLE OF EIGHT CSS PX.  Chrome rounds the page box to a
whole number of points, and 496x296 is the largest such page that divides
exactly -- at any other size a sixth of a unit leaks into every number.
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "transform", "boxes.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

PAGE_W, PAGE_H = 496, 296
AT_X, AT_Y = 40, 48
BOX_W, BOX_H = 160, 96
LU = 64
INK = (200, 40, 60)

# EACH CASE IS ITS OWN SOURCE OF TRUTH.  The numbers below are what goes
# into the corpus and the CSS handed to Chrome is DERIVED from them, so the
# two cannot drift apart -- with one deliberate exception, `css`, for the
# case that asks what a percentage resolves to, which is a question about
# used values rather than about matrices.
#
# Angles are in 64ths of a degree and ratios at 65536, which is how
# `nome.trig` and `nome.transform` write them; lengths are in 64ths of a
# pixel, the layout unit.
LU = 64
ONE = 65536
DEG = 64


def deg(v):
    return int(round(v * DEG))


def ratio(v):
    return int(round(v * ONE))


def px(v):
    return int(round(v * LU))


# (name, [op ...], (origin x, origin y) in layout units, css override)
CASES = [
    ("none", [], (0, 0), None),
    ("translate", [("translate", px(30), px(-12))], (0, 0), None),
    ("translate-x", [("translate", px(-18), 0)], (0, 0), None),
    ("translate-y", [("translate", 0, px(41))], (0, 0), None),
    ("translate-percent", [("translate", px(40), px(-48))], (0, 0),
     "translate(25%, -50%)"),
    ("scale", [("scale", ratio(1.5), ratio(1.5))], (0, 0), None),
    ("scale-two", [("scale", ratio(2), ratio(0.5))], (0, 0), None),
    ("scale-x", [("scale", ratio(0.25), ONE)], (0, 0), None),
    ("scale-y", [("scale", ONE, ratio(1.75))], (0, 0), None),
    ("scale-negative", [("scale", -ONE, ONE)], (0, 0), None),
    ("rotate", [("rotate", deg(30))], (0, 0), None),
    ("rotate-quarter", [("rotate", deg(90))], (0, 0), None),
    ("rotate-back", [("rotate", deg(-37))], (0, 0), None),
    ("rotate-eighth", [("rotate", deg(45))], (0, 0), None),
    ("skew-x", [("skew", deg(20), 0)], (0, 0), None),
    ("skew-y", [("skew", 0, deg(-15))], (0, 0), None),
    ("skew-both", [("skew", deg(10), deg(5))], (0, 0), None),
    ("matrix", [("matrix", ONE, ratio(0.2), ratio(-0.3), ONE, px(20),
                 px(10))], (0, 0), None),
    ("list", [("translate", px(-10), px(-20)), ("scale", ratio(2), ratio(2)),
              ("rotate", deg(45))], (0, 0), None),
    ("list-long", [("rotate", deg(15)), ("translate", px(40), px(12)),
                   ("scale", ratio(1.5), ONE), ("skew", 0, deg(8))],
     (0, 0), None),
    ("origin-corner", [("rotate", deg(30))], (px(160), px(96)), None),
    ("origin-middle", [("rotate", deg(30))], (px(80), px(48)), None),
    ("origin-length", [("rotate", deg(30))], (px(20), px(30)), None),
    ("origin-scale", [("scale", ratio(2), ratio(2))], (px(80), px(48)), None),
    ("origin-list", [("translate", px(-10), px(-20)),
                     ("scale", ratio(2), ratio(2)), ("rotate", deg(45))],
     (px(80), px(48)), None),
    ("origin-skew", [("skew", deg(12), deg(-6))], (px(160), 0), None),

    # css-transforms-2.  A 3D transform with no perspective FLATTENS TO AN
    # AFFINE MAP and Chrome prints it as an ordinary `cm`; one WITH
    # perspective does not, and Chrome prints a four-sided path instead,
    # because the matrix that would hold it does not exist.
    ("rotate-y", [("rotate3", 0, ONE, 0, deg(50))], (0, 0), None),
    ("rotate-x", [("rotate3", ONE, 0, 0, deg(40))], (0, 0), None),
    ("rotate-z", [("rotate3", 0, 0, ONE, deg(25))], (0, 0), None),
    ("rotate-axis", [("rotate3", ONE, ONE, 0, deg(35))], (0, 0), None),
    ("rotate-axis-long", [("rotate3", ratio(2), -ONE, ratio(3), deg(70))],
     (0, 0), None),
    ("translate-z", [("translate3", 0, 0, px(60))], (0, 0), None),
    ("translate-3d", [("translate3", px(20), px(-15), px(60))], (0, 0),
     None),
    ("scale-z", [("scale3", ONE, ONE, ratio(3))], (0, 0), None),
    ("scale-3d", [("scale3", ratio(1.25), ratio(0.75), ratio(2))], (0, 0),
     None),
    ("rotate-y-origin", [("rotate3", 0, ONE, 0, deg(50))],
     (px(80), px(48)), None),
    ("persp-rotate-y", [("perspective", px(500)),
                        ("rotate3", 0, ONE, 0, deg(40))], (0, 0), None),
    ("persp-rotate-x", [("perspective", px(300)),
                        ("rotate3", ONE, 0, 0, deg(35))], (0, 0), None),
    ("persp-axis", [("perspective", px(800)),
                    ("rotate3", ONE, ONE, 0, deg(45))], (0, 0), None),
    ("persp-translate-z", [("perspective", px(400)),
                           ("translate3", 0, 0, px(120))], (0, 0), None),
    ("persp-origin-middle", [("perspective", px(500)),
                             ("rotate3", 0, ONE, 0, deg(40))],
     (px(80), px(48)), None),
    ("persp-near", [("perspective", px(200)),
                    ("rotate3", 0, ONE, 0, deg(55))], (0, 0), None),
]


def css_of(ops):
    """The CSS for a list of operations -- one source, two readers."""
    out = []
    for op in ops:
        if op[0] == "translate":
            out.append("translate(%gpx, %gpx)" % (op[1] / LU, op[2] / LU))
        elif op[0] == "scale":
            out.append("scale(%g, %g)" % (op[1] / ONE, op[2] / ONE))
        elif op[0] == "rotate":
            out.append("rotate(%gdeg)" % (op[1] / DEG))
        elif op[0] == "skew":
            out.append("skew(%gdeg, %gdeg)" % (op[1] / DEG, op[2] / DEG))
        elif op[0] == "translate3":
            out.append("translate3d(%gpx, %gpx, %gpx)" % (
                op[1] / LU, op[2] / LU, op[3] / LU))
        elif op[0] == "scale3":
            out.append("scale3d(%g, %g, %g)" % (
                op[1] / ONE, op[2] / ONE, op[3] / ONE))
        elif op[0] == "rotate3":
            out.append("rotate3d(%g, %g, %g, %gdeg)" % (
                op[1] / ONE, op[2] / ONE, op[3] / ONE, op[4] / DEG))
        elif op[0] == "perspective":
            out.append("perspective(%gpx)" % (op[1] / LU))
        elif op[0] == "matrix":
            out.append("matrix(%g, %g, %g, %g, %g, %g)" % (
                op[1] / ONE, op[2] / ONE, op[3] / ONE, op[4] / ONE,
                op[5] / LU, op[6] / LU))
    return " ".join(out) if out else "none"


def html_for(case):
    name, ops, origin, override = case
    transform = override if override is not None else css_of(ops)
    return """<!doctype html><meta charset=utf-8><style>
@page { size: %dpx %dpx; margin: 0 }
html,body { margin:0; padding:0 }
.box { position:absolute; left:%dpx; top:%dpx; width:%dpx; height:%dpx;
  background:rgb(%d,%d,%d);
  transform-origin: %s; transform: %s }
</style>
<div class=box></div>
""" % (PAGE_W, PAGE_H, AT_X, AT_Y, BOX_W, BOX_H, INK[0], INK[1], INK[2],
       "%gpx %gpx" % (origin[0] / LU, origin[1] / LU), transform)


def mul(m, n):
    a, b, c, d, e, f = m
    A, B, C, D, E, F = n
    return (a * A + b * C, a * B + b * D, c * A + d * C, c * B + d * D,
            e * A + f * C + E, e * B + f * D + F)


def apply(m, x, y):
    a, b, c, d, e, f = m
    return (a * x + c * y + e, b * x + d * y + f)


def px_of(x, y):
    return (x / 0.75, (PAGE_H * 0.75 - y) / 0.75)


def filled(stream, res, ctm=(1, 0, 0, 1, 0, 0), depth=0):
    """Every filled path, with the fill colour in force, in CSS px.

    A SCALE SENDS THE BOX INTO A FORM XOBJECT.  Chrome draws most
    transformed boxes inline under a `cm`, but a scale -- and only a scale,
    in this corpus -- makes it emit `/X4 Do` against a form whose own
    `/Matrix` carries the scaling.  So `Do` is followed, the form's matrix
    is composed onto the one in force, and the box inside is read in the
    same coordinates as every other case.
    """
    out, cur, stack, nums = [], [], [], []
    fill = (0.0, 0.0, 0.0)
    xobjs = {}
    if res is not None:
        xobjs = res.get("/XObject", {}) or {}
    last_name = None
    for t in stream.split():
        try:
            nums.append(float(t))
            continue
        except ValueError:
            pass
        if t.startswith("/"):
            last_name = t
            nums = []
            continue
        if t == "q":
            stack.append((ctm, fill))
        elif t == "Q" and stack:
            ctm, fill = stack.pop()
        elif t == "cm" and len(nums) >= 6:
            ctm = mul(tuple(nums[-6:]), ctm)
        elif t == "rg" and len(nums) >= 3:
            fill = tuple(nums[-3:])
        elif t in ("m", "l") and len(nums) >= 2:
            cur.append(px_of(*apply(ctm, nums[-2], nums[-1])))
        elif t == "re" and len(nums) >= 4:
            x, y, w, h = nums[-4:]
            for px, py in ((x, y), (x + w, y), (x + w, y + h), (x, y + h)):
                cur.append(px_of(*apply(ctm, px, py)))
        elif t in ("f", "f*", "B", "B*"):
            if cur:
                out.append((fill, cur))
            cur = []
        elif t in ("n", "S", "s"):
            cur = []
        elif t == "Do" and last_name is not None and depth < 8:
            form = xobjs.get(last_name)
            if form is not None:
                form = form.get_object()
                if form.get("/Subtype") == "/Form":
                    inner = tuple(float(v) for v in
                                  form.get("/Matrix", [1, 0, 0, 1, 0, 0]))
                    out += filled(form.get_data().decode("latin1"),
                                  form.get("/Resources"),
                                  mul(inner, ctm), depth + 1)
        nums = []
    return out


def read(pdf_path):
    """The box's four corners, in the order the path walks them."""
    import pypdf
    page = pypdf.PdfReader(pdf_path).pages[0]
    got = []
    for fill, points in filled(page.get_contents().get_data().decode(
            "latin1"), page.get("/Resources")):
        near = sum(abs(fill[i] - INK[i] / 255.0) for i in range(3))
        if near < 0.01:
            got.append(points)
    if len(got) != 1:
        return None, "the box is filled %d times and not once" % len(got)
    pts = got[0]
    # A CLOSED PATH NAMES ITS FIRST POINT TWICE.  Chrome writes the
    # perspective cases as `m l l l l h`, where the last `l` returns to the
    # start; the affine ones come from a `re` and do not.
    if len(pts) == 5 and pts[0] == pts[4]:
        pts = pts[:4]
    if len(pts) != 4:
        return None, "the box came back as %d points and not four" % len(pts)
    return pts, None


def lu(v):
    return int(round(v * LU))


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
                chrome = c
                break
    if chrome is None:
        print("  SKIP no Chrome on this machine")
        return 0

    rows, dropped = [], []
    with tempfile.TemporaryDirectory() as work:
        for case in CASES:
            name = case[0]
            src = os.path.join(work, name + ".html")
            pdf = os.path.join(work, name + ".pdf")
            with open(src, "w") as fh:
                fh.write(html_for(case))
            subprocess.run([chrome, "--headless", "--disable-features=MacAppCodeSignClone", "--disable-gpu",
                            "--no-pdf-header-footer", "--print-to-pdf=" + pdf,
                            "file://" + src], check=True,
                           stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL)
            pts, why = read(pdf)
            if pts is None:
                dropped.append((name, why))
                continue
            ops = " ".join(" ".join(str(v) for v in op) for op in case[1])
            rows.append("case %s origin %d %d ops %s -> %s" % (
                name, case[2][0], case[2][1], ops if ops else "none",
                " ".join("%d %d" % (lu(x), lu(y)) for x, y in pts)))

    body = ["# Where a transformed box's corners land, per Chrome, printed.",
            "# Written by kin/scripts/transformcorpus.py; see",
            "# test/transform/README.md. THE BOX IS %dx%d CSS PX AT (%d, %d)"
            % (BOX_W, BOX_H, AT_X, AT_Y),
            "# AND EVERY NUMBER IS IN 64THS OF A PIXEL, the layout unit.",
            "#",
            "# case <name> origin <ox> <oy> ops <op ...> -> <x> <y> x4,",
            "# the corners in path order. An op is its name and its",
            "# arguments: translate in layout units, scale at 65536,",
            "# rotate and skew in 64ths of a degree, matrix as four",
            "# ratios then two distances.",
            ""]
    body += rows
    if dropped:
        body += ["", "# Not here:"]
        body += ["#   %s: %s" % (n, w) for n, w in dropped]
    text = "\n".join(body) + "\n"

    if "--check" in argv:
        have = open(OUT).read() if os.path.exists(OUT) else ""
        if have == text:
            print("  ok   %d cases match test/transform/boxes.txt"
                  % len(rows))
            return 0
        print("  FAIL test/transform/boxes.txt is not what Chrome says now")
        return 1
    with open(OUT, "w") as fh:
        fh.write(text)
    print("  %d cases, %d dropped -> test/transform/boxes.txt"
          % (len(rows), len(dropped)))
    for n, w in dropped:
        print("    dropped %s: %s" % (n, w))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
