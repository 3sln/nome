#!/usr/bin/env python3
"""Ask a browser where a background image's tiles go, and commit the answer.

    kin/scripts/backgroundcorpus.py            writes test/background/tiles.txt
    kin/scripts/backgroundcorpus.py --check    re-derives and diffs instead

SPEC §9.3 says Chromium is never a runtime dependency, so this runs OFFLINE and
its output is committed. `bb background` reads the file and never looks for a
browser.

THE ORACLE IS A PDF AND NOT A SCREENSHOT. Chrome snaps background tiles to
device pixels when it rasterises, which would hide exactly the fractional
geometry this is trying to check -- a rounded tile of 33.4px and a spec-exact
one of 33.375px land on the same screen. Printed, the same page comes out as a
PDF *tiling pattern* whose `/Matrix`, `/XStep` and `/YStep` are the unrounded
numbers themselves.

AND THE GENERATOR REFUSES WHAT IT CANNOT READ. For `background-repeat: space`,
and for a few other layouts, Chrome's print path rasterises the whole area into
one bitmap and there is no geometry left in the file. Those cases are dropped
here rather than guessed at, and `test/background/README.md` says which rules
are therefore checked against the specification's own arithmetic instead.
"""
import base64
import os
import struct
import subprocess
import sys
import tempfile
import zlib

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "background", "tiles.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

# The page is a multiple of 8 CSS px in both directions ON PURPOSE. Chrome's
# print path rounds the page box to whole units of 0.32px, and a page of 300px
# comes out 0.16px short -- which lands in every number on it. 496 by 296 is
# exact.
PAGE_W, PAGE_H = 496, 296
PX = 0.75  # CSS px to PDF points


def png(w, h):
    """A w by h image, opaque, whose natural size is the point."""
    def chunk(tag, body):
        c = tag + body
        return (struct.pack(">I", len(body)) + c
                + struct.pack(">I", zlib.crc32(c) & 0xffffffff))
    rows = b"".join(b"\x00" + bytes([200, 40, 60, 255] * w) for _ in range(h))
    return (b"\x89PNG\r\n\x1a\n"
            + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(rows))
            + chunk(b"IEND", b""))


# (name, image w, image h, box w, box h, background-size, repeat, position)
CASES = [
    # The natural size, which is the default sizing algorithm with no
    # constraint and an object that has natural dimensions.
    ("natural", 8, 4, 301, 203, "auto", "repeat", "0px 0px"),
    ("natural-odd", 13, 7, 301, 203, "auto", "repeat", "0px 0px"),
    # One axis given, the other from the natural aspect ratio.
    ("width-only", 8, 4, 301, 203, "37px", "repeat", "0px 0px"),
    ("height-only", 8, 4, 301, 203, "auto 23px", "repeat", "0px 0px"),
    ("width-pct", 8, 4, 301, 203, "30%", "repeat", "0px 0px"),
    ("height-pct", 8, 4, 301, 203, "auto 40%", "repeat", "0px 0px"),
    # Both given, no ratio kept.
    ("both", 8, 4, 301, 203, "37px 23px", "repeat", "0px 0px"),
    ("both-pct", 8, 4, 301, 203, "30% 40%", "repeat", "0px 0px"),
    ("both-mixed", 13, 7, 301, 203, "45% 19px", "repeat", "0px 0px"),
    # §4.3.2's two constraints. Chrome ROUNDS these to whole CSS px -- a
    # contain of a 2:1 image in a 301x203 area comes out 301x151 where the
    # arithmetic says 301x150.5 -- so they are dropped below and checked
    # against the specification's own sentence instead. The square case is
    # kept because its answer is whole either way, which is what shows the
    # rounding is Chrome's and not a misreading.
    ("contain-wide", 8, 4, 301, 203, "contain", "repeat", "0px 0px"),
    ("contain-tall", 4, 8, 301, 203, "contain", "repeat", "0px 0px"),
    ("contain-square", 6, 6, 301, 203, "contain", "repeat", "0px 0px"),
    # §2.9's second step: round.
    ("round-both", 8, 4, 301, 203, "37px 23px", "round", "0px 0px"),
    ("round-x", 8, 4, 301, 203, "37px 23px", "round repeat", "0px 0px"),
    ("round-y", 8, 4, 301, 203, "37px 23px", "repeat round", "0px 0px"),
    ("round-big", 8, 4, 301, 203, "200px 150px", "round", "0px 0px"),
    ("round-spec", 8, 4, 300, 200, "20% 30%", "no-repeat round", "0px 0px"),
    # §2.9's third step: an auto axis follows a rounded one. `For ONE
    # dimension ONLY` is load-bearing -- with BOTH axes rounding, the auto
    # one was already sized from the ratio in step one and then rounded in
    # step two, and restoring the ratio on top of that would undo the
    # rounding it just did. The last two cases are the ones that tell the
    # two readings apart.
    ("round-auto-y", 8, 4, 301, 203, "37px auto", "round repeat", "0px 0px"),
    ("round-auto-x", 8, 4, 301, 203, "auto 23px", "repeat round", "0px 0px"),
    ("round-auto-both-x", 8, 4, 301, 203, "37px auto", "round", "0px 0px"),
    ("round-auto-both-y", 8, 4, 301, 203, "auto 23px", "round", "0px 0px"),
    # §2.6's offsets.
    ("pos-px", 8, 4, 301, 203, "auto", "repeat", "11px 7px"),
    ("pos-neg", 8, 4, 301, 203, "auto", "repeat", "-13px -7px"),
    ("pos-pct", 8, 4, 301, 203, "37px 23px", "repeat", "25% 75%"),
    ("pos-pct-odd", 13, 7, 301, 203, "auto", "repeat", "33% 66%"),
    ("pos-centre", 8, 4, 301, 203, "37px 23px", "repeat", "center"),
    ("pos-edge", 8, 4, 301, 203, "auto", "repeat", "right 10px bottom 6px"),
    ("pos-edge-neg", 8, 4, 301, 203, "auto", "repeat", "right -4px top 3px"),
    ("pos-keyword", 8, 4, 301, 203, "37px 23px", "repeat", "right bottom"),
    # One axis repeating and the other not: the pattern still carries the
    # geometry, and the step in the still axis is the area.
    ("repeat-x", 8, 4, 301, 203, "37px 23px", "repeat no-repeat", "11px 7px"),
    ("repeat-y", 8, 4, 301, 203, "37px 23px", "no-repeat repeat", "11px 7px"),
    # A tile bigger than the area in one axis, which is where a percentage
    # position goes negative.
    ("over-wide", 8, 4, 301, 203, "400px 23px", "repeat", "50% 50%"),
    ("over-tall", 8, 4, 301, 203, "37px 300px", "repeat", "50% 50%"),
    # A box with a border and padding, to pin the positioning area.
    ("origin-padding", 8, 4, 301, 203, "37px 23px", "repeat", "50% 50%"),
]

# The cases above are all background-origin: padding-box (the initial value)
# with no border or padding, so the positioning area is the box itself. The
# last one gets a border and padding, declared here.
EXTRA = {"origin-padding": "border: 7px solid black; padding: 5px 9px;"}


def html_for(case, data_url):
    name, iw, ih, bw, bh, size, repeat, pos = case
    extra = EXTRA.get(name, "")
    return """<!doctype html><meta charset=utf-8><style>
@page { size: %dpx %dpx; margin: 0 }
html,body { margin:0; padding:0 }
.box { width:%dpx; height:%dpx; margin:24px; %s
  background-image:url("%s");
  background-color:#eee;
  background-size:%s; background-repeat:%s; background-position:%s }
</style>
<div class=box></div>
""" % (PAGE_W, PAGE_H, bw, bh, extra, data_url, size, repeat, pos)


def mul(m, n):
    """Two PDF matrices, m then n."""
    a, b, c, d, e, f = m
    A, B, C, D, E, F = n
    return (a * A + b * C, a * B + b * D, c * A + d * C, c * B + d * D,
            e * A + f * C + E, e * B + f * D + F)


def apply(m, x, y):
    a, b, c, d, e, f = m
    return (a * x + c * y + e, b * x + d * y + f)


def tokens(stream):
    out, at = [], 0
    while at < len(stream):
        ch = stream[at]
        if ch in " \t\r\n":
            at += 1
            continue
        start = at
        while at < len(stream) and stream[at] not in " \t\r\n":
            at += 1
        out.append(stream[start:at])
    return out


def draws(stream, ctm):
    """Every `Do` in a content stream, with the matrix in force."""
    found, stack, cur = [], [], list(ctm)
    nums = []
    for t in tokens(stream):
        if t == "q":
            stack.append(list(cur))
        elif t == "Q" and stack:
            cur = stack.pop()
        elif t == "cm" and len(nums) >= 6:
            cur = list(mul(tuple(nums[-6:]), tuple(cur)))
        elif t == "Do":
            found.append((nums[-1] if nums else None, tuple(cur)))
        elif t == "re" and len(nums) >= 4:
            found.append(("re " + " ".join(str(v) for v in nums[-4:]),
                          tuple(cur)))
        try:
            nums.append(float(t))
            continue
        except ValueError:
            pass
        if t.startswith("/"):
            nums.append(t)
            continue
        nums = []
    return found


def px_of(pt_x, pt_y):
    """A device point to CSS px from the page's top left."""
    return (pt_x / PX, (PAGE_H * PX - pt_y) / PX)


def read(pdf_path, iw, ih):
    """The tile geometry Chrome drew, in CSS px, or a reason it cannot be read.

    ONLY A PATTERN IS BELIEVED. When one tile covers everything Chrome draws
    the image once instead, and that draw is ROUNDED TO WHOLE CSS PIXELS --
    `contain` on a 301x203 area comes out 301x151 where the arithmetic says
    301x150.5. The pattern path keeps its numbers in Blink's own 1/64 px and
    is what this reads.

    AND A PATTERN CELL HOLDS MORE THAN THE TILE: Chrome pads it with one-pixel
    strips of the image stretched along each edge, to keep a seam from showing
    where two cells meet. The draw whose XObject is the image at its natural
    size is the tile; the slivers are ignored.
    """
    import pypdf
    r = pypdf.PdfReader(pdf_path)
    page = r.pages[0]
    res = page["/Resources"]
    pats = res.get("/Pattern", {})
    if not pats:
        return None, "the page has no pattern, so Chrome drew it rounded"
    if len(pats) != 1:
        return None, "the page holds %d patterns" % len(pats)
    pat = list(pats.values())[0].get_object()
    m = tuple(float(v) for v in pat["/Matrix"])
    inner = draws(pat.get_data().decode("latin1"), m)
    tile = None
    for name, cm in inner:
        if not (isinstance(name, str) and name.startswith("/")):
            continue
        xo = pat["/Resources"]["/XObject"][name].get_object()
        if int(xo["/Width"]) == iw and int(xo["/Height"]) == ih:
            if tile is not None:
                return None, "the pattern draws the image twice"
            tile = cm
    if tile is None:
        return None, "the pattern holds no draw of the image at its own size"
    x0, y0 = px_of(*apply(tile, 0, 0))
    x1, y1 = px_of(*apply(tile, 1, 1))
    left, right = min(x0, x1), max(x0, x1)
    top, bottom = min(y0, y1), max(y0, y1)
    zx, zy = px_of(*apply(m, 0, 0))
    sx, _ = px_of(*apply(m, float(pat["/XStep"]), 0))
    _, sy = px_of(*apply(m, 0, float(pat["/YStep"])))
    return (right - left, bottom - top, abs(sx - zx), abs(sy - zy),
            left, top), None


LU = 64          # SPEC §7's layout unit: a 64th of a CSS pixel.
PCT = 100        # a percentage in hundredths, so 33.5% is 3350.


def lu(v):
    """A CSS px length as layout units.

    EVERY NUMBER CHROME PRINTS HERE IS ALREADY A MULTIPLE OF A 64TH -- Blink's
    LayoutUnit is the same 1/64 px SPEC §7 uses -- so this is a snap and not a
    conversion: it takes 22.999994 back to 23 and 90.296875 straight through.
    """
    return int(round(v * LU))


def size_of(text):
    """`background-size` as (kind, value) per axis. See the file's header."""
    if text == "cover":
        return (3, 0, 3, 0)
    if text == "contain":
        return (4, 0, 4, 0)
    parts = text.split()
    if len(parts) == 1:
        parts.append("auto")
    out = []
    for p in parts:
        if p == "auto":
            out += [0, 0]
        elif p.endswith("px"):
            out += [1, lu(float(p[:-2]))]
        elif p.endswith("%"):
            out += [2, int(round(float(p[:-1]) * PCT))]
        else:
            raise SystemExit("a size this does not parse: " + p)
    return tuple(out)


REPEATS = {"repeat": 0, "space": 1, "round": 2, "no-repeat": 3}


def repeat_of(text):
    parts = text.split()
    if len(parts) == 1:
        parts.append(parts[0])
    return REPEATS[parts[0]], REPEATS[parts[1]]


EDGES = {"left": (0, 0), "right": (0, 1), "top": (1, 0), "bottom": (1, 1),
         "center": None}


def position_of(text):
    """`background-position` as (fromfar, length, percent) per axis.

    §2.6: one or two values are offsets from the top left, with a keyword
    computing to a percentage; three or four values name an EDGE and offset
    inward from it, so `right 10px` is ten pixels in from the right.
    """
    axes = [[0, 0, 0], [0, 0, 0]]     # x, y: from-far, length, percent
    given = [False, False]
    parts = text.split()
    at = 0
    while at < len(parts):
        p = parts[at]
        if p in EDGES:
            if p == "center":
                axis = 0 if not given[0] else 1
                axes[axis] = [0, 0, 50 * PCT]
                given[axis] = True
                at += 1
                continue
            axis, far = EDGES[p]
            if at + 1 < len(parts) and parts[at + 1] not in EDGES:
                # Three or four values: an EDGE and an offset inward from
                # it, which is a different thing from a percentage.
                axes[axis] = [far, lu(float(parts[at + 1].rstrip("px"))), 0]
                at += 1
            else:
                # One or two values: `right` COMPUTES TO 100%, measured
                # from the near edge like any other percentage.
                axes[axis] = [0, 0, 100 * PCT if far else 0]
            given[axis] = True
            at += 1
            continue
        axis = 0 if not given[0] else 1
        if p.endswith("%"):
            axes[axis] = [0, 0, int(round(float(p[:-1]) * PCT))]
        else:
            axes[axis] = [0, lu(float(p[:-2])), 0]
        given[axis] = True
        at += 1
    for axis in (0, 1):
        if not given[axis]:
            axes[axis] = [0, 0, 50 * PCT]
    return tuple(axes[0] + axes[1])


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
        "# Where a background image's tiles go, per Chrome, printed.",
        "# Written by kin/scripts/backgroundcorpus.py; see",
        "# test/background/README.md. LENGTHS ARE LAYOUT UNITS, a 64th of a",
        "# CSS pixel, which is what Blink measures in as well.",
        "#",
        "# case <name> area <w> <h> image <w> <h> <rw> <rh> (CSS px; a",
        "#                                        natural dimension is -1",
        "#                                        where the image has none,",
        "#                                        and the ratio 0 0 where it",
        "#                                        has none)",
        "#   size <kind> <value> <kind> <value>   0 auto, 1 length, 2 percent",
        "#                                        (hundredths), 3 cover,",
        "#                                        4 contain",
        "#   repeat <x> <y>                       0 repeat, 1 space, 2 round,",
        "#                                        3 no-repeat",
        "#   position <far> <len> <pct> x2        far: 0 from the left or top,",
        "#                                        1 from the right or bottom",
        "#   -> tile <w> <h> step <x> <y> origin <x> <y>",
        "#",
        "# A step of 0 is an axis that does not repeat, and -1 an axis where",
        "# only one tile fits and Chrome's own step is padding; the origin is",
        "# tile's own offset; a repeating axis has no first tile, so the origin",
        "# is taken modulo the step. Both are measured from the positioning",
        "# area's top left corner.",
        ""]
    work = tempfile.mkdtemp(prefix="nome-bgcorpus")
    dropped = []
    for case in CASES:
        name, iw, ih, bw, bh, size, repeat, pos = case
        data = "data:image/png;base64," + base64.b64encode(
            png(iw, ih)).decode()
        src = os.path.join(work, name + ".html")
        with open(src, "w") as f:
            f.write(html_for(case, data))
        pdf = os.path.join(work, name + ".pdf")
        subprocess.run([chrome, "--headless", "--disable-features=MacAppCodeSignClone", "--disable-gpu", "--no-sandbox",
                        "--print-to-pdf=" + pdf, "--no-pdf-header-footer",
                        src], capture_output=True)
        if not os.path.exists(pdf):
            dropped.append((name, "Chrome printed nothing"))
            continue
        got, why = read(pdf, iw, ih)
        if got is None:
            dropped.append((name, why))
            continue
        tw, th, sx, sy, left, top = got
        ax, ay = 24.0, 24.0
        pw, ph = float(bw), float(bh)
        if name in EXTRA:
            ax, ay = 24.0 + 7.0, 24.0 + 7.0
            pw, ph = bw + 18.0, bh + 10.0
        kinds = size_of(size)
        if kinds[0] in (3, 4) and iw != ih:
            dropped.append((name, "Chrome rounds a contain or cover result"
                            " to whole CSS px"))
            continue
        rx, ry = repeat_of(repeat)
        tw, th = lu(tw), lu(th)
        ox, oy = lu(left - ax), lu(top - ay)
        # THE STEP IS ONLY THE STEP WHERE THE TILE REPEATS. Where one tile
        # covers the axis, Chrome still writes a pattern -- padded with
        # stretched slivers and given a step wider than the area, so that no
        # second copy can land -- and that number is not the tiling period.
        # It is written as -1, which the gate reads as `do not ask`.
        sx = 0 if rx == 3 else (lu(sx) if 2 * tw <= lu(pw) else -1)
        sy = 0 if ry == 3 else (lu(sy) if 2 * th <= lu(ph) else -1)
        if sx > 0:
            ox = ox % sx
        if sy > 0:
            oy = oy % sy
        lines.append("case %s area %d %d image %d %d %d %d size %s"
                     " repeat %d %d position %s -> tile %d %d step %d %d"
                     " origin %d %d"
                     % (name, lu(pw), lu(ph), iw, ih, iw, ih,
                        " ".join(str(v) for v in size_of(size)), rx, ry,
                        " ".join(str(v) for v in position_of(pos)),
                        tw, th, sx, sy, ox, oy))
    body = "\n".join(lines) + "\n"
    if dropped:
        body += ("\n# Chrome's print path left no geometry for these, so they"
                 " are not here:\n")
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
