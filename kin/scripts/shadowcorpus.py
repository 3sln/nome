#!/usr/bin/env python3
"""Ask a browser where a box-shadow falls, and commit the answer.

    kin/scripts/shadowcorpus.py            writes test/shadow/shapes.txt
    kin/scripts/shadowcorpus.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed; `bb shadow` reads the file and never looks for a browser.

EVERY SHADOW HERE HAS A BLUR OF ZERO, which is what makes it a shape. §6.1.2's
blur is a Gaussian over the pixels of the shape §6.1.1 defines, and a blurred
shadow prints as a bitmap with no geometry in it; an unblurred one prints as a
path, and the path is the answer.

THE SHADOW IS THE PATH FILLED IN THE SHADOW'S COLOUR. A page with a shadow on
it fills at least two: the shadow, and the element's own background over the
top. They are told apart by the fill colour in force, which is why the shadow
is a colour nothing else on the page uses.

The radii are read the way `radiuscorpus.py` reads them -- off the ends of the
straight edges, with -1 where two arcs met and the path cannot say how the side
was divided.
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "shadow", "shapes.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

PAGE_W, PAGE_H = 496, 296
AT = 60                 # the box's margin: room for a shadow on every side
BOX_W, BOX_H = 201, 123
LU = 64
EPS = 0.02
INK = (200 / 255.0, 40 / 255.0, 60 / 255.0)

# (name, border-radius, border width, shadow offset x, y, spread, inset)
CASES = [
    ("plain", "0", "0", 20, 10, 0, False),
    ("back", "0", "0", -25, -14, 0, False),
    ("spread", "0", "0", 20, 10, 15, False),
    ("shrink", "0", "0", 20, 10, -12, False),
    ("round", "20px", "0", 20, 10, 0, False),
    ("round-spread", "20px", "0", 20, 10, 15, False),
    # §6.1.1's own worked example: `if the border radius is 10px and the
    # spread distance is 20px (r = .5), the corner radius of the shadow
    # shape will be 10px + 20px x (1 + (.5 - 1)^3) = 27.5px`.
    ("cubic", "10px", "0", 0, 0, 20, False),
    ("cubic-far", "4px", "0", 0, 0, 30, False),
    ("square-stays", "0", "0", 0, 0, 25, False),
    ("just-meets", "20px", "0", 0, 0, 20, False),
    ("corners", "30px 8px 50px 2px", "0", 12, -7, 14, False),
    ("shrink-round", "40px", "0", 0, 0, -18, False),
    ("shrink-past", "10px", "0", 0, 0, -18, False),
    # Inner shadows start from the PADDING box, so a border moves them.
    ("inset", "0", "0", 20, 10, 0, True),
    ("inset-spread", "0", "0", 12, 6, 14, True),
    ("inset-round", "24px", "0", 10, 5, 0, True),
    ("inset-round-spread", "40px", "0", 0, 0, 18, True),
    ("inset-border", "24px", "13px", 10, 5, 0, True),
    ("inset-border-spread", "40px", "9px", 0, 0, 16, True),
    # A negative spread on an inner shadow GROWS it, which is the other
    # half of §6.1.1's cubic -- and the one place Chrome does not follow
    # the sentence. See DIVERGES.
    ("inset-grow", "8px", "0", 0, 0, -20, True),
]

# Cases Chrome answers differently from the specification. They are still
# rendered, so that the file records what it said, but they are not
# expectations: `bb shadow` checks them against §6.1.1 instead.
DIVERGES = {
    "inset-grow": "§6.1.1 applies the cubic to an inner shadow with a"
                  " negative spread -- `or in the case of an inner shadow,"
                  " less than the absolute value of a negative spread"
                  " distance` -- so an 8px radius grown by 20px is 23.68px."
                  " Chrome squares the corner instead",
}


def html_for(case):
    name, radius, border, dx, dy, spread, inset = case
    return """<!doctype html><meta charset=utf-8><style>
@page { size: %dpx %dpx; margin: 0 }
html,body { margin:0; padding:0 }
.box { width:%dpx; height:%dpx; margin:%dpx; background:#fff;
  box-sizing:border-box; border-style:solid; border-color:rgb(20,120,220);
  border-width:%s; border-radius:%s;
  box-shadow: rgb(200,40,60) %dpx %dpx 0 %dpx%s }
</style>
<div class=box></div>
""" % (PAGE_W, PAGE_H, BOX_W, BOX_H, AT, border, radius, dx, dy, spread,
       " inset" if inset else "")


def mul(m, n):
    a, b, c, d, e, f = m
    A, B, C, D, E, F = n
    return (a * A + b * C, a * B + b * D, c * A + d * C, c * B + d * D,
            e * A + f * C + E, e * B + f * D + F)


def apply(m, x, y):
    a, b, c, d, e, f = m
    return (a * x + c * y + e, b * x + d * y + f)


def inked(stream):
    """Every path filled in the shadow's colour, as points and flags."""
    out, cur, stack, ctm, nums = [], [], [], (1, 0, 0, 1, 0, 0), []
    fill = (0.0, 0.0, 0.0)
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
            stack.append((ctm, fill))
        elif t == "Q" and stack:
            ctm, fill = stack.pop()
        elif t == "cm" and len(nums) >= 6:
            ctm = mul(tuple(nums[-6:]), ctm)
        elif t == "rg" and len(nums) >= 3:
            fill = tuple(nums[-3:])
        elif t in ("m", "l") and len(nums) >= 2:
            if t == "m":
                # A SUBPATH BOUNDARY. An inner shadow is filled as two of
                # them, even-odd: the box it is cast from, and the shape
                # the light does not reach. Kept apart here so the second
                # can be told from the first.
                cur.append(None)
            if t == "l" and cur and cur[-1] is not None:
                cur[-1][2] = True
            cur.append(list(apply(ctm, nums[-2], nums[-1])) + [t == "l"])
        elif t == "c" and len(nums) >= 6:
            cur.append(list(apply(ctm, nums[-2], nums[-1])) + [False])
        elif t == "re" and len(nums) >= 4:
            x, y, w, h = nums[-4:]
            cur.append(None)
            for px, py in ((x, y), (x + w, y), (x + w, y + h), (x, y + h)):
                cur.append(list(apply(ctm, px, py)) + [True])
        elif t in ("f", "f*", "B", "B*"):
            near = sum(abs(fill[i] - INK[i]) for i in range(3))
            if cur and near < 0.01:
                out.append(cur)
            cur = []
        elif t in ("n", "S", "s"):
            cur = []
        nums = []
    return out


def px_of(x, y):
    return (x / 0.75, (PAGE_H * 0.75 - y) / 0.75)


def corners(points):
    """A rounded rectangle's box and eight radii, from its own outline."""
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

    def pair(span, lo, hi):
        if span is None:
            return (-1.0, -1.0)
        return (span[0] - lo, hi - span[1])

    tlh, trh = pair(along(1, top, 0), left, right)
    blh, brh = pair(along(1, bottom, 0), left, right)
    tlv, blv = pair(along(0, left, 1), top, bottom)
    trv, brv = pair(along(0, right, 1), top, bottom)
    return {"x": left, "y": top, "w": right - left, "h": bottom - top,
            "r": (tlh, tlv, trh, trv, brh, brv, blh, blv)}


def split(path):
    """One filled path as its subpaths."""
    out, cur = [], []
    for p in path:
        if p is None:
            if len(cur) >= 4:
                out.append(cur)
            cur = []
            continue
        cur.append(p)
    if len(cur) >= 4:
        out.append(cur)
    return out


def read(pdf_path):
    """The shadow's shape, told apart from the region it is painted in.

    An outer shadow is one subpath and is the shape. An inner one is
    filled even-odd as TWO: a rectangle covering everything the shadow
    touches, and the hole the light still reaches -- and the hole is the
    shape, which is the smaller of the two in every case because it is
    inside the other.
    """
    import pypdf
    page = pypdf.PdfReader(pdf_path).pages[0]
    got = []
    for p in inked(page.get_contents().get_data().decode("latin1")):
        got += split(p)
    if not got:
        return None, "nothing is filled in the shadow's colour"
    shapes = [corners(p) for p in got]
    return min(shapes, key=lambda s: s["w"] * s["h"]), None


def lu(v):
    return int(round(v * LU))


def sides_of(text):
    parts = text.split()
    while len(parts) < 4:
        if len(parts) == 1:
            parts = parts * 4
        elif len(parts) == 2:
            parts = [parts[0], parts[1], parts[0], parts[1]]
        else:
            parts = [parts[0], parts[1], parts[2], parts[1]]
    return [lu(float(p.rstrip("px"))) for p in parts]


def radii_of(radius):
    """`border-radius` as eight lengths in kin's order. Lengths only."""
    parts = radius.split()
    while len(parts) < 4:
        if len(parts) == 1:
            parts = parts * 4
        elif len(parts) == 2:
            parts = [parts[0], parts[1], parts[0], parts[1]]
        else:
            parts = [parts[0], parts[1], parts[2], parts[1]]
    out = []
    for p in parts:
        v = lu(float(p.rstrip("px")))
        out += [v, v]
    return out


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
        "# Where a box-shadow falls, per Chrome, printed with no blur.",
        "# Written by kin/scripts/shadowcorpus.py; see",
        "# test/shadow/README.md. LENGTHS ARE LAYOUT UNITS, a 64th of a CSS",
        "# pixel, read off the painted path.",
        "#",
        "# case <name> box <x> <y> <w> <h>       the border box, on the page",
        "#   border <top> <right> <bottom> <left>",
        "#   radius <r> x8                       border-box radii, kin's",
        "#                                       clockwise order",
        "#   shadow <dx> <dy> <spread> <inset 0 or 1>",
        "#   -> shape <x> <y> <w> <h> radius <r> x8   -1 where two arcs met",
        ""]
    work = tempfile.mkdtemp(prefix="nome-shadow")
    dropped = []
    for case in CASES:
        name, radius, border, dx, dy, spread, inset = case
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
        bd = sides_of(border)
        got, why = read(pdf)
        if got is None:
            dropped.append((name, why))
            continue
        if name in DIVERGES:
            dropped.append((name, "%s (it drew %g, %g, %g by %g, corners %s)"
                            % (DIVERGES[name], got["x"], got["y"], got["w"],
                               got["h"],
                               " ".join("%g" % v for v in got["r"]))))
            continue
        lines.append(
            "case %s box %d %d %d %d border %s radius %s shadow %d %d %d %d"
            " -> shape %d %d %d %d radius %s"
            % (name, AT * LU, AT * LU, BOX_W * LU, BOX_H * LU,
               " ".join(str(v) for v in bd),
               " ".join(str(v) for v in radii_of(radius)),
               dx * LU, dy * LU, spread * LU, 1 if inset else 0,
               lu(got["x"] - AT) + AT * LU, lu(got["y"] - AT) + AT * LU,
               lu(got["w"]), lu(got["h"]),
               " ".join("-1" if v < 0 else str(lu(v)) for v in got["r"])))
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
