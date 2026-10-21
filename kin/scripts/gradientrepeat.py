#!/usr/bin/env python3
"""Ask a browser where a repeating gradient's copies land.

    kin/scripts/gradientrepeat.py            writes test/gradient/repeats.txt
    kin/scripts/gradientrepeat.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed.

A REPEATING GRADIENT DOES NOT PRINT AS GEOMETRY. Chrome writes it as a
function-based shading whose function is a PostScript program -- the tiling
lives inside `dup truncate sub`, and the period is buried in the shading's
matrix and domain. So this one is measured off a SCREENSHOT instead, with
stops that make HARD EDGES: two colours, each held across half the period, so
the boundary between them is a step and a screenshot resolves it exactly.

What is being read is the lattice, not a colour: where each copy of the stop
list starts, which is the first stop's position plus multiples of the period.
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "gradient", "repeats.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

WIN_W, WIN_H = 420, 260
AT = 10
BOX_W, BOX_H = 360, 40
LU = 64
ONE = (200, 40, 60)
TWO = (20, 120, 220)

# (name, the first stop's position, the middle, the last) in CSS px. The
# gradient is `ONE first, ONE middle, TWO middle, TWO last`, so every copy
# is a block of ONE and a block of TWO with a step between them.
CASES = [
    ("even", 0, 20, 40),
    ("uneven", 0, 20, 47),
    ("offset", 13, 29, 53),
    ("offset-back", -17, 3, 23),
    ("tiny", 0, 3, 7),
    ("wide", 5, 70, 123),
    ("half", 0, 1, 2),
]


def html_for(case):
    name, first, mid, last = case
    rows = []
    for i, (n, f, m, l) in enumerate([case]):
        rows.append(
            '<div style="top:%dpx;background:repeating-linear-gradient('
            'to right, rgb(%d,%d,%d) %dpx, rgb(%d,%d,%d) %dpx,'
            ' rgb(%d,%d,%d) %dpx, rgb(%d,%d,%d) %dpx)"></div>'
            % (AT, ONE[0], ONE[1], ONE[2], f, ONE[0], ONE[1], ONE[2], m,
               TWO[0], TWO[1], TWO[2], m, TWO[0], TWO[1], TWO[2], l))
    return """<!doctype html><meta charset=utf-8><style>
html,body { margin:0; padding:0; background:#fff }
div { position:absolute; left:%dpx; width:%dpx; height:%dpx }
</style>
%s
""" % (AT, BOX_W, BOX_H, "\n".join(rows))


def read(raw, w):
    """Where the colour changes along a row, in CSS px from the box."""
    row = AT + BOX_H // 2
    edges = []
    prev = None
    for x in range(AT, AT + BOX_W):
        i = (row * w + x) * 3
        here = (raw[i], raw[i + 1], raw[i + 2])
        if prev is not None and here != prev:
            edges.append(x - AT)
        prev = here
    return edges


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
        "# Where a repeating gradient's copies land, per Chrome, drawn.",
        "# Written by kin/scripts/gradientrepeat.py; see",
        "# test/gradient/README.md. LENGTHS ARE LAYOUT UNITS.",
        "#",
        "# repeat <name> first <p> mid <p> last <p>",
        "#   -> edges <p> ...       every colour change across the box,",
        "#                          from its left edge",
        ""]
    work = tempfile.mkdtemp(prefix="nome-gdrepeat")
    dropped = []
    for case in CASES:
        name, first, mid, last = case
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
        edges = read(raw, WIN_W)
        if not edges:
            dropped.append((name, "nothing changed colour across the box"))
            continue
        lines.append("repeat %s first %d mid %d last %d -> edges %s"
                     % (name, first * LU, mid * LU, last * LU,
                        " ".join(str(v * LU) for v in edges)))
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
