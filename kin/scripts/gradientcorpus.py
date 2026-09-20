#!/usr/bin/env python3
"""Ask a browser where a linear gradient's line and stops are.

    kin/scripts/gradientcorpus.py            writes test/gradient/lines.txt
    kin/scripts/gradientcorpus.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed; `bb gradient` reads the file and never looks for a
browser.

A GRADIENT PRINTS AS A PDF AXIAL SHADING, which is the best oracle in this
repository: `/Coords` is the gradient line's two endpoints as exact numbers,
and the stitching function's `/Bounds` are the stops' positions along it as
fractions of one. Nothing is rasterised and nothing is rounded to a pixel --
§3.1's `|W sin A| + |H cos A|` comes back to seven digits.

The endpoints are in the pattern's own space, which the `/Matrix` puts at the
box's top left corner with y running down the page.
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "gradient", "lines.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

PAGE_W, PAGE_H = 496, 296
AT = 24
LU = 64
DEG = 64          # an angle is degrees at `one`, as nome.cssvalues reads it

# (name, box w, box h, direction, stops)
CASES = [
    # §3.1.1's keywords: `to top, to right, to bottom, to left` are 0, 90,
    # 180 and 270 degrees.
    ("to-top", 301, 203, "to top", "red, blue"),
    ("to-right", 301, 203, "to right", "red, blue"),
    ("to-bottom", 301, 203, "to bottom", "red, blue"),
    ("to-left", 301, 203, "to left", "red, blue"),
    ("default", 301, 203, None, "red, blue"),
    # Angles in every quadrant, on a box that is neither square nor
    # symmetric about its diagonal.
    ("deg-35", 301, 203, "35deg", "red, blue"),
    ("deg-125", 301, 203, "125deg", "red, blue"),
    ("deg-215", 301, 203, "215deg", "red, blue"),
    ("deg-305", 301, 203, "305deg", "red, blue"),
    ("deg-negative", 301, 203, "-40deg", "red, blue"),
    ("deg-over", 301, 203, "400deg", "red, blue"),
    ("deg-fraction", 301, 203, "12.5deg", "red, blue"),
    ("deg-tall", 123, 291, "35deg", "red, blue"),
    ("deg-square", 200, 200, "35deg", "red, blue"),
    ("deg-45-square", 200, 200, "45deg", "red, blue"),
    # §3.4.3's fixup, at every step it names.
    #
    # THE TWO ENDS ARE NEVER GIVEN A POSITION OF THEIR OWN. Chrome's
    # stitching function has one bound a stop only while the gradient
    # actually starts at the line's start and ends at its end; a first
    # stop at 10% makes it insert a flat segment before that, and the
    # bounds stop being the stops. Step one is what puts the ends at 0
    # and 100% anyway, so every case here exercises it.
    ("stops-plain", 301, 203, "to right", "red, lime 30%, blue"),
    ("stops-run", 301, 203, "to right", "red, lime, aqua, yellow, blue"),
    ("stops-backwards", 301, 203, "to right",
     "red, lime 60%, aqua 30%, blue"),
    ("stops-both", 301, 203, "to right",
     "red, lime 40%, aqua, yellow 20%, blue"),
    ("stops-px", 301, 203, "to right", "red, lime 150px, blue"),
    ("stops-mixed-run", 301, 203, "to right",
     "red, lime, aqua 70%, yellow, blue"),
    ("stops-tail", 301, 203, "to right",
     "red, lime 25%, aqua, yellow, blue"),
    ("stops-angled", 301, 203, "35deg", "red, lime 30%, blue"),
]

KEYWORDS = {"to top": 0, "to right": 90, "to bottom": 180, "to left": 270}


def html_for(case):
    name, w, h, direction, stops = case
    arg = stops if direction is None else "%s, %s" % (direction, stops)
    return """<!doctype html><meta charset=utf-8><style>
@page { size: %dpx %dpx; margin: 0 }
html,body { margin:0; padding:0 }
.box { width:%dpx; height:%dpx; margin:%dpx;
  background: linear-gradient(%s) }
</style>
<div class=box></div>
""" % (PAGE_W, PAGE_H, w, h, AT, arg)


def read(pdf_path):
    """The gradient line's endpoints in CSS px, and the stops' fractions."""
    import pypdf
    page = pypdf.PdfReader(pdf_path).pages[0]
    pats = page["/Resources"].get("/Pattern", {})
    if len(pats) != 1:
        return None, "the page holds %d patterns" % len(pats)
    pat = list(pats.values())[0].get_object()
    if int(pat.get("/PatternType", 0)) != 2:
        return None, "the pattern is not a shading"
    sh = pat["/Shading"]
    sh = sh.get_object() if hasattr(sh, "get_object") else sh
    if int(sh.get("/ShadingType", 0)) != 2:
        return None, "the shading is not axial"
    m = [float(v) for v in pat["/Matrix"]]
    # The matrix is [s 0 0 -s e f]: the pattern's own coordinates are CSS
    # px from the box's top left, with y down. Only the scale is needed,
    # because everything is measured from the box.
    scale = abs(m[0]) / 0.75
    coords = [float(v) / scale for v in sh["/Coords"]]
    fn = sh["/Function"]
    fn = fn.get_object() if hasattr(fn, "get_object") else fn
    bounds = []
    if int(fn.get("/FunctionType", 0)) == 3:
        bounds = [float(v) for v in fn.get("/Bounds", [])]
    return (coords, bounds), None


def lu(v):
    return int(round(v * LU))


def stops_of(text, span):
    """The declared stops as (given, position in lu along the line).

    Only the forms the cases use: a colour, optionally followed by a
    percentage or a pixel length. A PERCENTAGE IS OF THE GRADIENT LINE
    and not of the box -- §3.4.1 -- which is invisible while the line
    runs along a side and is 30% of 339px rather than of 301px the
    moment it does not.
    """
    out = []
    for part in text.split(","):
        bits = part.split()
        if len(bits) == 1:
            out.append((0, 0))
        elif bits[1].endswith("%"):
            out.append((1, lu(float(bits[1][:-1]) / 100.0 * span)))
        else:
            out.append((1, lu(float(bits[1].rstrip("px")))))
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
        "# Where a linear gradient's line and stops are, per Chrome,",
        "# printed. Written by kin/scripts/gradientcorpus.py; see",
        "# test/gradient/README.md. LENGTHS ARE LAYOUT UNITS and an ANGLE",
        "# IS DEGREES AT `one`, the same 64th, which is what",
        "# nome.cssvalues reads one at.",
        "#",
        "# case <name> box <w> <h> angle <a>",
        "#   stops <given> <position> x n        -1 -1 ends the list",
        "#   -> line <x0> <y0> <x1> <y1> at <position> x n",
        ""]
    work = tempfile.mkdtemp(prefix="nome-gradient")
    dropped = []
    for case in CASES:
        name, w, h, direction, stops = case
        src = os.path.join(work, name + ".html")
        with open(src, "w") as f:
            f.write(html_for(case))
        pdf = os.path.join(work, name + ".pdf")
        subprocess.run([chrome, "--headless", "--disable-gpu", "--no-sandbox",
                        "--print-to-pdf=" + pdf, "--no-pdf-header-footer",
                        src], capture_output=True)
        if not os.path.exists(pdf):
            dropped.append((name, "Chrome printed nothing"))
            continue
        got, why = read(pdf)
        if got is None:
            dropped.append((name, why))
            continue
        coords, bounds = got
        if direction is None:
            angle = 180
        elif direction in KEYWORDS:
            angle = KEYWORDS[direction]
        else:
            angle = float(direction.rstrip("deg"))
        span = ((coords[2] - coords[0]) ** 2
                + (coords[3] - coords[1]) ** 2) ** 0.5
        declared = stops_of(stops, span)
        # The interior stops' positions along the line, from the stitching
        # function's bounds; the two ends are the line's own, by the
        # shading's domain.
        used = [0.0] + [b * span for b in bounds] + [span]
        if len(used) != len(declared):
            dropped.append((name, "Chrome's %d stops are not the %d"
                            " declared -- it merges stops that land on"
                            " the same point" % (len(used),
                                                 len(declared))))
            continue
        lines.append(
            "case %s box %d %d angle %d stops %s -1 -1 -> line %d %d %d %d"
            " at %s"
            % (name, w * LU, h * LU, int(round(angle * DEG)),
               " ".join("%d %d" % s for s in declared),
               lu(coords[0]), lu(coords[1]), lu(coords[2]), lu(coords[3]),
               " ".join(str(lu(v)) for v in used)))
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
