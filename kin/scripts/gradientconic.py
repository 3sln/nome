#!/usr/bin/env python3
"""Ask a browser where a conic gradient's rays fall.

    kin/scripts/gradientconic.py            writes test/gradient/cones.txt
    kin/scripts/gradientconic.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed.

A CONIC GRADIENT DOES NOT PRINT AS GEOMETRY -- PDF has no conic shading, and
Chrome writes a function-based shading whose function is a PostScript program
-- so this one is DRAWN, with stops that make hard edges. Two colours with
their boundaries at known angles cut the box into sectors, and the angle where
the colour changes along a circle round the centre is the answer.

THE CIRCLE IS SAMPLED AT ITS OWN PIXELS and not at a fixed step: at a radius
of sixty, one pixel of circumference is about one degree, which is as fine as
the question gets. What is recorded is the LAST pixel of the old colour and
the first of the new, so the gate compares against a boundary that has to lie
between them.
"""
import math
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "gradient", "cones.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

WIN_W, WIN_H = 320, 260
AT = 10
BOX_W, BOX_H = 280, 200
RADIUS = 60
DEG = 64
ONE = (200, 40, 60)
TWO = (20, 120, 220)

# (name, `from` in degrees, centre x, centre y in px, the two boundary
# angles in degrees)
CASES = [
    ("plain", 0, 140, 100, (90, 210)),
    ("from-35", 35, 140, 100, (90, 210)),
    ("from-negative", -50, 140, 100, (120, 250)),
    ("from-over", 400, 140, 100, (45, 300)),
    ("off-centre", 0, 90, 70, (90, 210)),
    ("off-centre-from", 25, 200, 130, (60, 180)),
    ("narrow", 0, 140, 100, (10, 30)),
    ("wide", 0, 140, 100, (5, 350)),
]


def html_for(case):
    name, frm, cx, cy, (a, b) = case
    return """<!doctype html><meta charset=utf-8><style>
html,body { margin:0; padding:0; background:#fff }
.box { position:absolute; left:%dpx; top:%dpx; width:%dpx; height:%dpx;
  background: conic-gradient(from %ddeg at %dpx %dpx,
    rgb(%d,%d,%d) 0deg, rgb(%d,%d,%d) %ddeg,
    rgb(%d,%d,%d) %ddeg, rgb(%d,%d,%d) %ddeg,
    rgb(%d,%d,%d) %ddeg, rgb(%d,%d,%d) 360deg) }
</style>
<div class=box></div>
""" % (AT, AT, BOX_W, BOX_H, frm, cx, cy,
       ONE[0], ONE[1], ONE[2], ONE[0], ONE[1], ONE[2], a,
       TWO[0], TWO[1], TWO[2], a, TWO[0], TWO[1], TWO[2], b,
       ONE[0], ONE[1], ONE[2], b, ONE[0], ONE[1], ONE[2])


def read(raw, cx, cy):
    """The colour round a circle, as (angle in degrees, which colour).

    THE ANGLE IS THE SAMPLED PIXEL'S OWN and not the one that was asked
    for. A point on a circle of sixty pixels lands half a pixel from
    where it was aimed, which is a third of a degree -- and a third of a
    degree is most of what this measurement is trying to resolve. So the
    angle is computed back from the integer coordinates, and the samples
    are sorted by it.
    """
    out = []
    steps = int(2 * math.pi * RADIUS * 4)
    for i in range(steps):
        aim = 360.0 * i / steps
        # CSS angles: zero points up, clockwise, y down.
        x = int(round(AT + cx + RADIUS * math.sin(math.radians(aim))))
        y = int(round(AT + cy - RADIUS * math.cos(math.radians(aim))))
        # A PIXEL'S CENTRE IS HALF A PIXEL PAST ITS INDEX, and at a
        # radius of sixty that half pixel is half a degree -- which is
        # most of what this measurement resolves. The gradient's centre
        # is a POINT on the grid, so the offset is from the pixel's
        # centre to it.
        a = math.degrees(math.atan2(x + 0.5 - (AT + cx),
                                    (AT + cy) - (y + 0.5))) % 360
        j = (y * WIN_W + x) * 3
        here = (raw[j], raw[j + 1], raw[j + 2])
        near_one = sum(abs(here[k] - ONE[k]) for k in range(3))
        near_two = sum(abs(here[k] - TWO[k]) for k in range(3))
        if near_one < 12:
            out.append((a, 1))
        elif near_two < 12:
            out.append((a, 2))
        else:
            out.append((a, 0))
    out.sort()
    return out


def edges(ring):
    """Where the colour changes, as (last of the old, first of the new)."""
    got = []
    for i in range(1, len(ring)):
        if ring[i][1] != ring[i - 1][1] and ring[i][1] and ring[i - 1][1]:
            got.append((ring[i - 1][0], ring[i][0]))
    return got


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
    from shutil import which
    magick = which("magick") or which("convert")
    if magick is None:
        print("  needs ImageMagick to read the screenshots")
        return 2

    lines = [
        "# Where a conic gradient's rays fall, per Chrome, drawn.",
        "# Written by kin/scripts/gradientconic.py; see",
        "# test/gradient/README.md. ANGLES ARE DEGREES AT `one`, the",
        "# same 64th a length is measured in.",
        "#",
        "# cone <name> from <a> centre <x> <y> stops <a> <b>",
        "#   -> edge <last of the old> <first of the new> ...",
        ""]
    work = tempfile.mkdtemp(prefix="nome-conic")
    dropped = []
    for case in CASES:
        name, frm, cx, cy, stops = case
        src = os.path.join(work, name + ".html")
        with open(src, "w") as f:
            f.write(html_for(case))
        shot = os.path.join(work, name + ".png")
        subprocess.run([chrome, "--headless", "--disable-features=MacAppCodeSignClone", "--disable-gpu", "--no-sandbox",
                        "--hide-scrollbars", "--force-device-scale-factor=1",
                        "--window-size=%d,%d" % (WIN_W, WIN_H),
                        "--screenshot=" + shot, src], capture_output=True)
        if not os.path.exists(shot):
            dropped.append((name, "Chrome drew nothing"))
            continue
        rgb = os.path.join(work, name + ".rgb")
        subprocess.run([magick, shot, "-depth", "8", "RGB:" + rgb],
                       capture_output=True)
        with open(rgb, "rb") as f:
            raw = f.read()
        if len(raw) != WIN_W * WIN_H * 3:
            dropped.append((name, "the screenshot is %d bytes" % len(raw)))
            continue
        got = edges(read(raw, cx, cy))
        if len(got) != 2:
            dropped.append((name, "%d colour changes round the circle, not"
                            " two" % len(got)))
            continue
        lines.append("cone %s from %d centre %d %d stops %d %d -> edge %s"
                     % (name, frm * DEG, cx * 64, cy * 64,
                        stops[0] * DEG, stops[1] * DEG,
                        " ".join("%d %d" % (int(round(a * DEG)),
                                            int(round(b * DEG)))
                                 for a, b in got)))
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
