#!/usr/bin/env python3
"""Ask a browser where a border's four bands are, and commit the answer.

    kin/scripts/bordercorpus.py            writes test/border/sides.txt
    kin/scripts/bordercorpus.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed.

CHROME PAINTS THE TOP AND BOTTOM AS FULL-WIDTH RECTANGLES AND THEN COVERS
THEIR CORNERS. The left and right bands go down last, as trapezia whose
slanted ends are §4.4's colour transitions, so what a reader sees is the
mitred border -- but only two of the four bands are in the file as their own
shape. Those two are what this records, and they are enough: the transition
they name is the same line the top and bottom are cut by, from the outer
corner of the box to the inner one.

Each band is read as the path filled in that side's colour, which is why the
four sides are given four colours nothing else on the page uses.
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "border", "sides.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

PAGE_W, PAGE_H = 496, 296
AT = 40
LU = 64
INK = {"top": (200, 40, 60), "right": (20, 120, 220),
       "bottom": (240, 230, 10), "left": (40, 180, 90)}

# (name, box w, box h, the four widths top right bottom left)
CASES = [
    ("even", 201, 123, (20, 20, 20, 20)),
    ("uneven", 201, 123, (20, 35, 12, 27)),
    ("thin", 201, 123, (1, 2, 3, 4)),
    ("one-side", 201, 123, (0, 30, 0, 0)),
    ("two-sides", 201, 123, (17, 0, 0, 29)),
    ("thick", 201, 123, (50, 70, 40, 60)),
    ("all-but-top", 201, 123, (0, 24, 24, 24)),
    ("narrow-box", 61, 41, (12, 9, 6, 3)),
]


def html_for(case):
    name, w, h, widths = case
    return """<!doctype html><meta charset=utf-8><style>
@page { size: %dpx %dpx; margin: 0 }
html,body { margin:0; padding:0 }
.box { width:%dpx; height:%dpx; margin:%dpx; box-sizing:border-box;
  border-style:solid; border-width:%dpx %dpx %dpx %dpx;
  border-color:rgb(%d,%d,%d) rgb(%d,%d,%d) rgb(%d,%d,%d) rgb(%d,%d,%d) }
</style>
<div class=box></div>
""" % (PAGE_W, PAGE_H, w, h, AT, widths[0], widths[1], widths[2], widths[3],
       INK["top"][0], INK["top"][1], INK["top"][2],
       INK["right"][0], INK["right"][1], INK["right"][2],
       INK["bottom"][0], INK["bottom"][1], INK["bottom"][2],
       INK["left"][0], INK["left"][1], INK["left"][2])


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


def filled(stream):
    """Every filled path, with the fill colour in force, in CSS px."""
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
        nums = []
    return out


def read(pdf_path):
    """The corners of each band, by the colour it was filled in."""
    import pypdf
    page = pypdf.PdfReader(pdf_path).pages[0]
    got = filled(page.get_contents().get_data().decode("latin1"))
    bands = {}
    for fill, points in got:
        for side, ink in INK.items():
            near = sum(abs(fill[i] - ink[i] / 255.0) for i in range(3))
            if near < 0.01:
                if side in bands:
                    return None, "the %s side is filled twice" % side
                bands[side] = points
    return bands, None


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
        "# Where a border's bands are, per Chrome, printed.",
        "# Written by kin/scripts/bordercorpus.py; see",
        "# test/border/README.md. LENGTHS ARE LAYOUT UNITS, relative to",
        "# the border box's top left corner.",
        "#",
        "# case <name> box <w> <h> width <top> <right> <bottom> <left>",
        "#   <side> <x> <y> x4     side is `left` or `right`; the corners",
        "#                         are a set, in no particular order",
        "#",
        "# ONLY THE LEFT AND RIGHT ARE HERE. Chrome paints the top and",
        "# bottom as full-width rectangles and covers their corners with",
        "# these two, so those two are the only bands in the file with",
        "# their own shape.",
        ""]
    work = tempfile.mkdtemp(prefix="nome-border")
    dropped = []
    for case in CASES:
        name, w, h, widths = case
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
        bands, why = read(pdf)
        if bands is None:
            dropped.append((name, why))
            continue
        row = ["case %s box %d %d width %d %d %d %d"
               % (name, w * LU, h * LU, widths[0] * LU, widths[1] * LU,
                  widths[2] * LU, widths[3] * LU)]
        seen = 0
        for side in ("left", "right"):
            if side not in bands:
                continue
            pts = bands[side]
            if len(pts) != 4:
                dropped.append((name, "the %s band has %d corners"
                                % (side, len(pts))))
                seen = -1
                break
            seen += 1
            row.append(side)
            for px, py in sorted(pts):
                row.append("%d %d" % (lu(px - AT), lu(py - AT)))
        if seen <= 0:
            continue
        lines.append(" ".join(row))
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
