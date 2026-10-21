#!/usr/bin/env python3
"""Ask a browser where a replaced element's content goes, and commit it.

    kin/scripts/objectfitcorpus.py            writes test/objectfit/fits.txt
    kin/scripts/objectfitcorpus.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed; `bb objectfit` reads the file and never looks for a
browser.

AN `<img>` PRINTS AS ONE IMAGE DRAW, and the `cm` matrix in front of it is
the content's rectangle. That is simpler than a background's tiling pattern
and one step coarser: Chrome ROUNDS a replaced element's paint rectangle to
whole CSS pixels, so a `contain` of 150.5 comes back 151. The gate allows a
pixel for that, which is nothing next to what the five values of `object-fit`
differ by -- 8x4 against 301x203 against 406x203.

AND `cover` IS DRAWN CROPPED. When the content overflows the box Chrome
re-encodes just the part that shows, cropped to whole SOURCE pixels, so the
draw is 6 of the image's 8 columns at 304.5px rather than all 8 at 406. The
full width is recovered from the scale -- the XObject says how many columns
it holds -- and the cases that crop are given `object-position: 0% 0%`, where
the crop is off the far edge and the near corner is still where the content
starts.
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
OUT = os.path.join(REPO, "test", "objectfit", "fits.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

PAGE_W, PAGE_H = 496, 296
AT = 24
UNITS = 3.125            # Chrome's print space, per CSS px
LU, PCT = 64, 100

FITS = {"fill": 0, "contain": 1, "cover": 2, "none": 3, "scale-down": 4}


def png(w, h):
    def chunk(tag, body):
        c = tag + body
        return (struct.pack(">I", len(body)) + c
                + struct.pack(">I", zlib.crc32(c) & 0xffffffff))
    rows = b"".join(b"\x00" + bytes([200, 40, 60, 255] * w) for _ in range(h))
    return (b"\x89PNG\r\n\x1a\n"
            + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(rows))
            + chunk(b"IEND", b""))


# (name, image w, image h, box w, box h, object-fit, object-position)
CASES = [
    # §4.5's five, in a box that is neither the content's size nor its
    # shape -- which is the only kind of box that tells them apart.
    ("fill", 8, 4, 301, 203, "fill", "0% 0%"),
    ("contain", 8, 4, 301, 203, "contain", "0% 0%"),
    ("cover", 8, 4, 301, 203, "cover", "0% 0%"),
    ("none", 8, 4, 301, 203, "none", "0% 0%"),
    ("scale-down", 8, 4, 301, 203, "scale-down", "0% 0%"),
    # A content LARGER than its box, where `none` overflows and
    # `scale-down` is the one that notices.
    ("big-none", 400, 300, 301, 203, "none", "0% 0%"),
    ("big-scale-down", 400, 300, 301, 203, "scale-down", "0% 0%"),
    ("big-contain", 400, 300, 301, 203, "contain", "0% 0%"),
    ("big-fill", 400, 300, 301, 203, "fill", "0% 0%"),
    # A tall content in a wide box and the other way about, so the two
    # constraints each take the other axis.
    ("tall-contain", 4, 8, 301, 203, "contain", "0% 0%"),
    ("tall-cover", 4, 8, 301, 203, "cover", "0% 0%"),
    ("wide-contain", 13, 3, 301, 203, "contain", "0% 0%"),
    ("wide-cover", 13, 3, 301, 203, "cover", "0% 0%"),
    # A box the content's own shape, where contain, cover and fill agree
    # and only `none` stands apart.
    ("square-contain", 6, 6, 200, 200, "contain", "0% 0%"),
    ("square-cover", 6, 6, 200, 200, "cover", "0% 0%"),
    ("square-none", 6, 6, 200, 200, "none", "0% 0%"),
    # §4.6's position, over the forms of <position>. These all use
    # `contain` or `none`, which never crop.
    ("pos-px", 8, 4, 301, 203, "contain", "11px 7px"),
    ("pos-pct", 8, 4, 301, 203, "contain", "25% 75%"),
    ("pos-centre", 8, 4, 301, 203, "contain", "center"),
    ("pos-corner", 8, 4, 301, 203, "contain", "right bottom"),
    ("pos-edge", 8, 4, 301, 203, "none", "right 10px bottom 6px"),
    ("pos-edge-neg", 8, 4, 301, 203, "none", "right -4px top 3px"),
    ("pos-none-pct", 8, 4, 301, 203, "none", "33% 66%"),
    # A content bigger than its box CROPS, and then its own corner is not
    # in the file at all. The case is kept so the generator says so.
    ("pos-big-pct", 400, 300, 301, 203, "none", "50% 50%"),
]

EDGES = {"left": (0, 0), "right": (0, 1), "top": (1, 0), "bottom": (1, 1),
         "center": None}


def position_of(text):
    """`object-position` as (fromfar, length, percent) per axis."""
    axes = [[0, 0, 0], [0, 0, 0]]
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
                axes[axis] = [far, int(round(float(
                    parts[at + 1].rstrip("px")) * LU)), 0]
                at += 1
            else:
                axes[axis] = [0, 0, 100 * PCT if far else 0]
            given[axis] = True
            at += 1
            continue
        axis = 0 if not given[0] else 1
        if p.endswith("%"):
            axes[axis] = [0, 0, int(round(float(p[:-1]) * PCT))]
        else:
            axes[axis] = [0, int(round(float(p[:-2]) * LU)), 0]
        given[axis] = True
        at += 1
    for axis in (0, 1):
        if not given[axis]:
            axes[axis] = [0, 0, 50 * PCT]
    return tuple(axes[0] + axes[1])


def html_for(case, data):
    name, iw, ih, bw, bh, fit, pos = case
    return """<!doctype html><meta charset=utf-8><style>
@page { size: %dpx %dpx; margin: 0 }
html,body { margin:0; padding:0 }
img { display:block; width:%dpx; height:%dpx; margin:%dpx; background:#eee;
  object-fit:%s; object-position:%s }
</style>
<img src="%s">
""" % (PAGE_W, PAGE_H, bw, bh, AT, fit, pos, data)


def mul(m, n):
    a, b, c, d, e, f = m
    A, B, C, D, E, F = n
    return (a * A + b * C, a * B + b * D, c * A + d * C, c * B + d * D,
            e * A + f * C + E, e * B + f * D + F)


def draws(stream, ctm):
    """Every `Do` in a content stream, with the matrix in force."""
    found, stack, cur, nums = [], [], list(ctm), []
    for t in stream.split():
        if t == "q":
            stack.append(list(cur))
        elif t == "Q" and stack:
            cur = stack.pop()
        elif t == "cm" and len(nums) >= 6:
            cur = list(mul(tuple(nums[-6:]), tuple(cur)))
        elif t == "Do":
            found.append((nums[-1] if nums else None, tuple(cur)))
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


def apply(m, x, y):
    a, b, c, d, e, f = m
    return (a * x + c * y + e, b * x + d * y + f)


def px_of(pt_x, pt_y):
    """A device point to CSS px from the page's top left."""
    return (pt_x / 0.75, (PAGE_H * 0.75 - pt_y) / 0.75)


def read(pdf_path, iw, ih):
    """The content's rectangle in CSS px from the page's top left."""
    import pypdf
    page = pypdf.PdfReader(pdf_path).pages[0]
    found = [d for d in draws(page.get_contents().get_data().decode("latin1"),
                              (1, 0, 0, 1, 0, 0))
             if isinstance(d[0], str) and d[0].startswith("/")]
    if len(found) != 1:
        return None, "the page draws %d images" % len(found)
    name, cm = found[0]
    xo = page["/Resources"]["/XObject"][name].get_object()
    w, h = int(xo["/Width"]), int(xo["/Height"])
    # The image's own unit square through the matrix in force, which
    # already carries Chrome's outer transform.
    x0, y0 = px_of(*apply(cm, 0, 0))
    x1, y1 = px_of(*apply(cm, 1, 1))
    left, right = min(x0, x1), max(x0, x1)
    top, bottom = min(y0, y1), max(y0, y1)
    wide, tall = right - left, bottom - top
    # A cropped draw holds only the columns and rows that show; the scale
    # is the same, so the whole content is the image's own size times it.
    cropped = w != iw or h != ih
    if w != iw:
        wide = wide * iw / float(w)
    if h != ih:
        tall = tall * ih / float(h)
    return (wide, tall, left, top, cropped), None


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
        "# Where a replaced element's content goes, per Chrome, printed.",
        "# Written by kin/scripts/objectfitcorpus.py; see",
        "# test/objectfit/README.md. LENGTHS ARE LAYOUT UNITS, a 64th of a",
        "# CSS pixel -- but a replaced element's paint rectangle is rounded",
        "# by Chrome to whole pixels, so these are good to one and the gate",
        "# allows one.",
        "#",
        "# case <name> box <w> <h> image <w> <h> <rw> <rh> (CSS px)",
        "#   fit <0 fill, 1 contain, 2 cover, 3 none, 4 scale-down>",
        "#   position <far> <len> <pct> x2   far: 0 from the left or top,",
        "#                                   1 from the right or bottom",
        "#   -> content <w> <h> at <x> <y>   from the content box's corner",
        ""]
    work = tempfile.mkdtemp(prefix="nome-offit")
    dropped = []
    for case in CASES:
        name, iw, ih, bw, bh, fit, pos = case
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
        wide, tall, left, top, cropped = got
        # A CROPPED DRAW HAS NO ORIGIN IN IT. Chrome re-encodes only the
        # part that shows, and how many source columns it dropped off the
        # NEAR edge is not in the file -- so where the content overflows,
        # only a position that keeps its near corner in the box can be
        # read back. `object-position: 0% 0%` is that position, and a
        # case that crops with any other is dropped rather than guessed.
        if cropped and position_of(pos) != (0, 0, 0, 0, 0, 0):
            dropped.append((name, "the draw is cropped, so the content's"
                            " own corner is not in the file"))
            continue
        lines.append("case %s box %d %d image %d %d %d %d fit %d"
                     " position %s -> content %d %d at %d %d"
                     % (name, bw * LU, bh * LU, iw, ih, iw, ih, FITS[fit],
                        " ".join(str(v) for v in position_of(pos)),
                        lu(wide), lu(tall), lu(left - AT), lu(top - AT)))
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
