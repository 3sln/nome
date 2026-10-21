#!/usr/bin/env python3
"""Where the tiles go when the image has no size of its own.

    kin/scripts/backgroundsvg.py            writes test/background/svg.txt
    kin/scripts/backgroundsvg.py --check    re-derives and diffs instead

css-images-3 §4.3.1's later branches are about an object with no natural
width, no natural height, or neither -- and every image nome can decode has
both. An SVG need not, which makes it the only way to ask a browser what those
branches mean.

AND THE PRINTED PAGE CANNOT ANSWER THIS ONE. `backgroundcorpus.py` reads
Chrome's PDF tiling patterns, which carry the geometry unrounded; with an SVG
background Chrome rasterises the whole page into a single bitmap and there is
nothing left to read. So these cases are measured off a SCREENSHOT instead,
which costs precision -- a painted tile is snapped to whole device pixels --
and the gate allows a pixel for them. What they are about is WHICH RULE
APPLIES, and the rules differ by tiles rather than by 64ths.

THE IMAGE COVERS A QUARTER OF ITSELF, top left. A solid tile repeated over an
area is a solid area with no lattice in it; a tile with a corner painted leaves
one block per tile, and the blocks' runs across a row are the lattice. The step
is taken from the FIRST AND LAST block rather than from one gap, so a tile of
18.5px shows up as 18.5 and not as an alternation of 18 and 19.
"""
import os
import re
import subprocess
import sys
import tempfile
import urllib.parse

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "background", "svg.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

WIN_W, WIN_H = 496, 296
AT = 24                      # the box's margin, so its top left corner
BOX_W, BOX_H = 301, 203
INK = (200, 40, 60)
PAPER = (238, 238, 238)      # the box's own background-color

# name -> (svg, natural width, natural height, ratio w, ratio h)
#
# A `viewBox` with no width or height gives an SVG a ratio and no natural
# size; a width with no height gives it one natural dimension and no ratio;
# neither gives it nothing at all. The painted rect is a quarter of the
# viewport in each, so the lattice can be read whatever the used size is.
#
# AND A RATIO IMAGE IS NEVER GIVEN BOTH AXES. A viewBox is LETTERBOXED inside
# a viewport of a different shape, so a tile of 37x23 from an 8x4 viewBox
# paints its corner 2.25px down -- a measurement of SVG's centring rather than
# of where the tile is. `preserveAspectRatio=none` would stop that and cannot
# be used: it is also what tells a browser the image HAS no ratio, which is
# the thing these cases are asking about.
IMAGES = {
    "ratio": ("<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 8 4'>"
              "<rect width='4' height='2' fill='rgb(200,40,60)'/></svg>",
              -1, -1, 8, 4),
    "tall-ratio": ("<svg xmlns='http://www.w3.org/2000/svg'"
                   " viewBox='0 0 3 7'>"
                   "<rect width='1.5' height='3.5' fill='rgb(200,40,60)'/>"
                   "</svg>", -1, -1, 3, 7),
    "none": ("<svg xmlns='http://www.w3.org/2000/svg'>"
             "<rect width='50%' height='50%' fill='rgb(200,40,60)'/></svg>",
             -1, -1, 0, 0),
    "width": ("<svg xmlns='http://www.w3.org/2000/svg' width='37'>"
              "<rect width='50%' height='50%' fill='rgb(200,40,60)'/></svg>",
              37, -1, 0, 0),
    "height": ("<svg xmlns='http://www.w3.org/2000/svg' height='23'>"
               "<rect width='50%' height='50%' fill='rgb(200,40,60)'/></svg>",
               -1, 23, 0, 0),
}

# (name, image, background-size, background-repeat, background-position)
CASES = [
    # §4.3.1's `no constraints` with no natural size at all: `its size is
    # resolved as a CONTAIN CONSTRAINT against the default object size`,
    # which for a background is the positioning area.
    ("ratio-auto", "ratio", "auto", "repeat", "0px 0px"),
    ("tall-auto", "tall-ratio", "auto", "repeat", "0px 0px"),
    ("none-auto", "none", "auto", "repeat", "0px 0px"),
    # One axis given and the other from the ratio, or -- with no ratio --
    # from the natural dimension, or from the default object size.
    ("ratio-width", "ratio", "37px", "repeat", "0px 0px"),
    ("ratio-height", "ratio", "auto 23px", "repeat", "0px 0px"),
    ("none-width", "none", "37px", "repeat", "0px 0px"),
    ("none-height", "none", "auto 23px", "repeat", "0px 0px"),
    # A natural dimension in one axis only: `otherwise, if the missing
    # dimension is present in the object's natural dimensions, the missing
    # dimension is taken from` them.
    ("width-auto", "width", "auto", "repeat", "0px 0px"),
    ("height-auto", "height", "auto", "repeat", "0px 0px"),
    ("width-given", "width", "auto 23px", "repeat", "0px 0px"),
    ("height-given", "height", "45px", "repeat", "0px 0px"),
    # §4.3.2 against a ratio that is not the area's, and without one.
    ("ratio-contain", "ratio", "contain", "repeat", "0px 0px"),
    ("tall-contain", "tall-ratio", "contain", "repeat", "0px 0px"),
    ("ratio-cover", "ratio", "cover", "repeat", "0px 0px"),
    ("none-contain", "none", "contain", "repeat", "0px 0px"),
    # And the rest of the machinery still applies to an image with no size.
    ("ratio-round", "ratio", "37px auto", "round", "0px 0px"),
    # §2.9's third step with no natural size to fall back on: the ratio is
    # the only thing there is to restore.
    ("ratio-round-x", "ratio", "37px auto", "round repeat", "0px 0px"),
    ("ratio-round-y", "ratio", "auto 23px", "repeat round", "0px 0px"),
    # AND THE ROUNDING HAS TO MOVE THE TILE FAR ENOUGH TO SEE. 37px rounds
    # to 37.625 and restores a height 0.3px from where it started, which a
    # screenshot cannot tell from no third step at all; 120px rounds DOWN
    # to 100.33 and the restored height moves ten pixels.
    ("ratio-round-far", "ratio", "120px auto", "round repeat", "0px 0px"),
    ("ratio-round-far-y", "ratio", "auto 70px", "repeat round", "0px 0px"),
    ("ratio-pos", "ratio", "37px", "repeat", "11px 7px"),
]

SIZES = {"auto": (0, 0, 0, 0), "contain": (4, 0, 4, 0), "cover": (3, 0, 3, 0)}
REPEATS = {"repeat": 0, "space": 1, "round": 2, "no-repeat": 3}
LU, PCT = 64, 100


def size_of(text):
    if text in SIZES:
        return SIZES[text]
    parts = text.split()
    if len(parts) == 1:
        parts.append("auto")
    out = []
    for p in parts:
        if p == "auto":
            out += [0, 0]
        elif p.endswith("px"):
            out += [1, int(round(float(p[:-2]) * LU))]
        else:
            out += [2, int(round(float(p[:-1]) * PCT))]
    return tuple(out)


def repeat_of(text):
    parts = text.split()
    if len(parts) == 1:
        parts.append(parts[0])
    return REPEATS[parts[0]], REPEATS[parts[1]]


def position_of(text):
    out = []
    for p in text.split():
        if p.endswith("%"):
            out += [0, 0, int(round(float(p[:-1]) * PCT))]
        else:
            out += [0, int(round(float(p[:-2]) * LU)), 0]
    return tuple(out)


def html_for(data, size, repeat, pos):
    return """<!doctype html><meta charset=utf-8><style>
html,body { margin:0; padding:0; background:#fff }
.box { width:%dpx; height:%dpx; margin:%dpx; background-color:rgb(%d,%d,%d);
  background-image:url("%s");
  background-size:%s; background-repeat:%s; background-position:%s }
</style>
<div class=box></div>
""" % (BOX_W, BOX_H, AT, PAPER[0], PAPER[1], PAPER[2], data, size, repeat,
       pos)


def runs(hits):
    """Contiguous runs in a sorted list of coordinates."""
    out, start, prev = [], None, None
    for v in hits:
        if start is None:
            start = v
        elif v != prev + 1:
            out.append((start, prev - start + 1))
            start = v
        prev = v
    if start is not None:
        out.append((start, prev - start + 1))
    return out


def lattice(pix, w, lo, hi, across):
    """The blocks' runs along one axis, as (first, size, step, count).

    `across` scans columns; otherwise rows. A pixel counts as ink if it is
    nearer the ink colour than the paper's, which is where an antialiased
    edge rounds the way the painter's own snapping does.
    """
    def ink(x, y):
        i = (y * w + x) * 3
        r, g, b = pix[i], pix[i + 1], pix[i + 2]
        near = abs(r - INK[0]) + abs(g - INK[1]) + abs(b - INK[2])
        far = abs(r - PAPER[0]) + abs(g - PAPER[1]) + abs(b - PAPER[2])
        return near < far
    hits = []
    if across:
        for x in range(AT, AT + BOX_W):
            if any(ink(x, y) for y in range(lo, hi)):
                hits.append(x)
    else:
        for y in range(AT, AT + BOX_H):
            if any(ink(x, y) for x in range(lo, hi)):
                hits.append(y)
    got = runs(hits)
    if not got:
        return None
    first, size = got[0]
    step = 0.0
    if len(got) >= 2:
        # FROM THE FIRST AND THE LAST, not from one gap: a step of 18.5
        # shows up in the pixels as an alternation of 18 and 19, and
        # dividing the whole span by the number of gaps recovers it.
        step = (got[-1][0] - got[0][0]) / float(len(got) - 1)
    return first, size, step, len(got)


def number(v):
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
    magick = None
    from shutil import which
    for c in ("magick", "convert"):
        if which(c):
            magick = which(c)
            break
    if magick is None:
        print("  needs ImageMagick to read the screenshots")
        return 2

    lines = [
        "# Where the tiles go when the image has no size of its own, per",
        "# Chrome, SCREENSHOT. Written by kin/scripts/backgroundsvg.py; see",
        "# test/background/README.md. Same format as tiles.txt, and lengths",
        "# are layout units -- but these are measured off painted pixels",
        "# rather than read out of a printed pattern, so they are good to",
        "# about a pixel and the gate allows one.",
        ""]
    work = tempfile.mkdtemp(prefix="nome-bgsvg")
    dropped = []
    for name, image, size, repeat, pos in CASES:
        svg, nw, nh, rw, rh = IMAGES[image]
        data = "data:image/svg+xml;utf8," + urllib.parse.quote(svg)
        src = os.path.join(work, name + ".html")
        with open(src, "w") as f:
            f.write(html_for(data, size, repeat, pos))
        shot = os.path.join(work, name + ".png")
        subprocess.run([chrome, "--headless", "--disable-features=MacAppCodeSignClone", "--disable-gpu", "--no-sandbox",
                        "--hide-scrollbars", "--force-device-scale-factor=1",
                        "--window-size=%d,%d" % (WIN_W, WIN_H),
                        "--screenshot=" + shot, src], capture_output=True)
        if not os.path.exists(shot):
            dropped.append((name, "Chrome drew nothing"))
            continue
        raw = os.path.join(work, name + ".rgb")
        subprocess.run([magick, shot, "-depth", "8", "RGB:" + raw],
                       capture_output=True)
        with open(raw, "rb") as f:
            pix = f.read()
        if len(pix) != WIN_W * WIN_H * 3:
            dropped.append((name, "the screenshot is %d bytes" % len(pix)))
            continue
        across = lattice(pix, WIN_W, AT, AT + BOX_H, True)
        down = lattice(pix, WIN_W, AT, AT + BOX_W, False)
        if across is None or down is None:
            dropped.append((name, "no tile was painted"))
            continue
        fx, wx, stepx, nx = across
        fy, wy, stepy, ny = down
        rex, rey = repeat_of(repeat)
        # THE BLOCK IS A QUARTER OF THE TILE, so a lone tile's size is
        # twice the block's.
        tw = 2.0 * wx
        th = 2.0 * wy
        # ... and where the tile repeats, the STEP is the tile and is known
        # far better than the block's own edges are.
        if nx >= 2:
            tw = stepx
        if ny >= 2:
            th = stepy
        # A step of 0 is an axis that does not repeat; where the axis
        # repeats but only one tile fits, the step was never painted and
        # -1 says so.
        sx = 0.0 if rex == 3 else (stepx if nx >= 2 else -1.0 / LU)
        sy = 0.0 if rey == 3 else (stepy if ny >= 2 else -1.0 / LU)
        ox, oy = fx - AT, fy - AT
        if sx > 0:
            ox = ox % sx
        if sy > 0:
            oy = oy % sy
        lines.append("case %s area %d %d image %d %d %d %d size %s"
                     " repeat %d %d position %s -> tile %d %d step %d %d"
                     " origin %d %d"
                     % (name, BOX_W * LU, BOX_H * LU, nw, nh, rw, rh,
                        " ".join(str(v) for v in size_of(size)), rex, rey,
                        " ".join(str(v) for v in position_of(pos)),
                        number(tw), number(th), number(sx), number(sy),
                        number(ox), number(oy)))
    body = "\n".join(lines) + "\n"
    if dropped:
        body += "\n# Not here:\n"
        for name, why in dropped:
            body += "#   %s: %s\n" % (name, why)
    if "--check" in argv:
        old = open(OUT).read() if os.path.exists(OUT) else ""
        print("  same" if old == body else "  DIFFERS")
        return 0 if old == body else 1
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
