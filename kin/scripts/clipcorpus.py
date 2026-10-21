#!/usr/bin/env python3
"""Ask a browser where a clip-path's shape is, and commit the answer.

    kin/scripts/clipcorpus.py            writes test/clip/shapes.txt
    kin/scripts/clipcorpus.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed.

A CLIP IS A REAL PATH IN THE PRINTED FILE -- `W n` -- so this is one of the
exact oracles rather than a screenshot.  Two shapes come out two ways:

  * a polygon is its own points, to the unit;
  * a circle, an ellipse and a rounded inset are FLATTENED INTO CUBICS,
    dozens of them, and what a reader can trust is that every endpoint
    LIES ON the curve.  That is enough: the gate asks nome's shape whether
    each of Chrome's points is on it, which pins the centre and the radii
    without depending on how either of us chose to draw the arc.

THE LAST CLIP IS THE SHAPE.  Chrome clips to the border box first for some
shapes and not others, so the file may hold one path or two, and the one
that matters is the one nearest the paint.
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "clip", "shapes.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

PAGE_W, PAGE_H = 496, 296
AT_X, AT_Y = 40, 48
BOX_W, BOX_H = 160, 96
BORDER, PADDING, MARGIN = 12, 8, 20
LU = 64
INK = (200, 40, 60)

# (name, the clip-path value, the geometry box or None)
CASES = [
    # inset(), §3.1: `the position of the top, right, bottom, and left
    # edges of a rectangle, respectively, as insets from the corresponding
    # edges of the reference box`.
    ("inset-one", "inset(20px)", None),
    ("inset-two", "inset(10px 25px)", None),
    ("inset-four", "inset(7px 13px 21px 29px)", None),
    ("inset-percent", "inset(10% 20% 30% 25%)", None),
    ("inset-round", "inset(10px 20px 30px 15px round 12px)", None),
    ("inset-round-two", "inset(12px round 20px 8px)", None),
    ("inset-round-percent", "inset(8px round 25% 15%)", None),
    # `A pair of insets in either dimension that add up to more than the
    # used dimension ... use the CSS Backgrounds 3 4.5 Overlapping Curves
    # rules to proportionally reduce the inset effect to 100%.`
    ("inset-over", "inset(75% 0% 50% 0%)", None),
    ("inset-over-both", "inset(60% 80% 60% 80%)", None),

    # circle(), whose <radial-size> is css-images-3's own.
    ("circle-plain", "circle()", None),
    ("circle-closest", "circle(closest-side)", None),
    ("circle-farthest", "circle(farthest-side)", None),
    ("circle-length", "circle(37px)", None),
    ("circle-percent", "circle(40%)", None),
    ("circle-at", "circle(40% at 30% 60%)", None),
    ("circle-at-length", "circle(30px at 25px 70px)", None),
    ("circle-closest-at", "circle(closest-side at 20% 80%)", None),
    ("circle-farthest-at", "circle(farthest-side at 70% 30%)", None),
    ("circle-outside", "circle(farthest-side at -20px 120px)", None),

    # ellipse(), the same with two radii.
    ("ellipse-plain", "ellipse()", None),
    ("ellipse-two", "ellipse(45px 28px)", None),
    ("ellipse-percent", "ellipse(30% 45%)", None),
    ("ellipse-at", "ellipse(30% 45% at 60px 40px)", None),
    ("ellipse-sides", "ellipse(closest-side farthest-side at 35% 65%)",
     None),
    ("ellipse-mixed", "ellipse(farthest-side 30px at 20% 20%)", None),

    # polygon(), which is exact.
    ("polygon-three", "polygon(0% 0%, 100% 25%, 60% 100%)", None),
    ("polygon-four", "polygon(20px 5px, 150px 30px, 120px 90px, 8px 60px)",
     None),
    ("polygon-star", "polygon(50% 0%, 61% 35%, 98% 35%, 68% 57%, 79% 91%,"
     " 50% 70%, 21% 91%, 32% 57%, 2% 35%, 39% 35%)", None),
    ("polygon-evenodd", "polygon(evenodd, 0% 0%, 100% 0%, 100% 100%,"
     " 0% 100%, 25% 25%, 75% 25%, 75% 75%, 25% 75%)", None),
    ("polygon-outside", "polygon(-30px -10px, 190px 20px, 100% 130%)",
     None),

    # And the <geometry-box>, which says what `100%` and the edges mean.
    ("box-content", "inset(10px)", "content-box"),
    ("box-padding", "inset(10px)", "padding-box"),
    ("box-border", "inset(10px)", "border-box"),
    ("box-margin", "inset(10px)", "margin-box"),
    ("box-content-circle", "circle(closest-side)", "content-box"),
    ("box-margin-circle", "circle(closest-side)", "margin-box"),
    ("box-padding-percent", "inset(25%)", "padding-box"),
]


def html_for(case):
    name, shape, geom = case
    value = shape if geom is None else "%s %s" % (shape, geom)
    return """<!doctype html><meta charset=utf-8><style>
@page { size: %dpx %dpx; margin: 0 }
html,body { margin:0; padding:0 }
.box { position:absolute; left:%dpx; top:%dpx; width:%dpx; height:%dpx;
  box-sizing:border-box; margin:%dpx; border:%dpx solid rgb(30,120,200);
  padding:%dpx; background:rgb(%d,%d,%d); clip-path: %s }
</style>
<div class=box></div>
""" % (PAGE_W, PAGE_H, AT_X, AT_Y, BOX_W, BOX_H, MARGIN, BORDER, PADDING,
       INK[0], INK[1], INK[2], value)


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


def clips(stream):
    """Every clipping path, in CSS px, in the order they are set."""
    out, cur, stack, ctm, nums = [], [], [], (1, 0, 0, 1, 0, 0), []
    rule = "W"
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
            cur.append(px_of(*apply(ctm, nums[-2], nums[-1])))
        elif t == "c" and len(nums) >= 6:
            # THE ENDPOINT ONLY. The two control points of a flattened arc
            # are not on the curve and say nothing about it.
            cur.append(px_of(*apply(ctm, nums[-2], nums[-1])))
        elif t == "re" and len(nums) >= 4:
            x, y, w, h = nums[-4:]
            for px, py in ((x, y), (x + w, y), (x + w, y + h), (x, y + h)):
                cur.append(px_of(*apply(ctm, px, py)))
        elif t in ("W", "W*"):
            rule = t
        elif t in ("n", "f", "f*", "S", "s", "B", "B*"):
            if t == "n" and rule in ("W", "W*"):
                out.append((rule, list(cur)))
            rule, cur = None, []
        nums = []
    return out


def read(pdf_path):
    import pypdf
    page = pypdf.PdfReader(pdf_path).pages[0]
    got = clips(page.get_contents().get_data().decode("latin1"))
    if not got:
        return None, None, "nothing was clipped"
    rule, pts = got[-1]
    # A closed path names its first point twice.
    if len(pts) > 1 and pts[0] == pts[-1]:
        pts = pts[:-1]
    if len(pts) < 3:
        return None, None, "the shape came back as %d points" % len(pts)
    return rule, pts, None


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
            rule, pts, why = read(pdf)
            if pts is None:
                dropped.append((name, why))
                continue
            rows.append("case %s rule %s points %d -> %s" % (
                name, "evenodd" if rule == "W*" else "nonzero", len(pts),
                " ".join("%d %d" % (lu(x), lu(y)) for x, y in pts)))

    body = ["# Where a clip-path's shape is, per Chrome, printed. Written",
            "# by kin/scripts/clipcorpus.py; see test/clip/README.md.",
            "#",
            "# THE BOX IS %dx%d CSS PX AT (%d, %d) with a %dpx margin, a"
            % (BOX_W, BOX_H, AT_X, AT_Y, MARGIN),
            "# %dpx border and %dpx of padding, and `box-sizing: border-box`"
            % (BORDER, PADDING),
            "# -- so the four geometry boxes are four different rectangles.",
            "# EVERY NUMBER IS IN 64THS OF A PIXEL, the layout unit.",
            "#",
            "# A POLYGON IS ITS OWN POINTS. A circle, an ellipse and a",
            "# rounded inset are flattened into cubics, and the points",
            "# here are those cubics' ENDPOINTS, which lie on the curve;",
            "# the control points are not on it and are not recorded.",
            "#",
            "# case <name> rule <nonzero|evenodd> points <n> -> <x> <y> ...",
            ""]
    body += rows
    if dropped:
        body += ["", "# Not here:"]
        body += ["#   %s: %s" % (n, w) for n, w in dropped]
    text = "\n".join(body) + "\n"

    if "--check" in argv:
        have = open(OUT).read() if os.path.exists(OUT) else ""
        if have == text:
            print("  ok   %d cases match test/clip/shapes.txt" % len(rows))
            return 0
        print("  FAIL test/clip/shapes.txt is not what Chrome says now")
        return 1
    with open(OUT, "w") as fh:
        fh.write(text)
    print("  %d cases, %d dropped -> test/clip/shapes.txt"
          % (len(rows), len(dropped)))
    for n, w in dropped:
        print("    dropped %s: %s" % (n, w))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
