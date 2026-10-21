#!/usr/bin/env python3
"""Ask a browser what a filter does to a colour, and commit the answer.

    kin/scripts/filtercorpus.py            writes test/filter/colours.txt
    kin/scripts/filtercorpus.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed.

A FILTER MAKES CHROME RASTERISE, every one of them: the box stops being a
path and becomes an /Image.  That would be bad news for geometry and is
perfect here -- a solid box through a colour filter is a SOLID BITMAP, so
one pixel of it is the filtered colour exactly, with no sampling and no
averaging.  The image is FlateDecode DeviceRGB at eight bits, and the pixel
read is well inside the box.

EACH PAGE HOLDS EVERY FILTER FOR ONE INPUT COLOUR, side by side, so the run
is one Chrome invocation per colour rather than one per case.
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "filter", "colours.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

PAGE_W, PAGE_H = 496, 296
CELL = 40

# The inputs: a saturated colour, a muted one, a light one, a dark one, and
# the two ends -- black and white are what a clamp shows up on.
COLOURS = [(200, 80, 40), (90, 140, 70), (230, 220, 180), (35, 40, 90),
           (0, 0, 0), (255, 255, 255), (255, 0, 0), (0, 128, 255)]

# (name, the CSS, and the argument as nome writes it -- amounts at 65536,
# angles in 64ths of a degree)
FILTERS = [
    ("grayscale", "grayscale(%s)", [0.0, 0.25, 0.5, 0.75, 1.0]),
    ("sepia", "sepia(%s)", [0.0, 0.3, 0.6, 1.0]),
    ("saturate", "saturate(%s)", [0.0, 0.5, 1.0, 1.8, 3.0]),
    ("invert", "invert(%s)", [0.0, 0.2, 0.5, 0.9, 1.0]),
    ("brightness", "brightness(%s)", [0.0, 0.4, 1.0, 1.5, 2.5]),
    ("contrast", "contrast(%s)", [0.0, 0.3, 1.0, 1.7, 3.0]),
    ("opacity", "opacity(%s)", [1.0]),
]
ANGLES = [0, 45, 90, 137, 180, 270, 330]


def cases():
    out = []
    for name, css, amounts in FILTERS:
        for a in amounts:
            out.append((name, css % ("%g" % a), a))
    for deg in ANGLES:
        out.append(("hue-rotate", "hue-rotate(%ddeg)" % deg, deg))
    return out


def html_for(colour):
    cs = cases()
    cols = PAGE_W // CELL
    cells = []
    for i, (name, css, _) in enumerate(cs):
        x = (i % cols) * CELL
        y = (i // cols) * CELL
        cells.append('<div class=c style="left:%dpx;top:%dpx;filter:%s"></div>'
                     % (x, y, css))
    return """<!doctype html><meta charset=utf-8><style>
@page { size: %dpx %dpx; margin: 0 }
html,body { margin:0; padding:0; background:#fff }
.c { position:absolute; width:%dpx; height:%dpx;
     background:rgb(%d,%d,%d) }
</style>
%s
""" % (PAGE_W, PAGE_H, CELL, CELL, colour[0], colour[1], colour[2],
       "\n".join(cells))


def pixels(pdf_path):
    """Every image on the page, as (x, y, w, h, rows) in CSS px."""
    import pypdf
    page = pypdf.PdfReader(pdf_path).pages[0]
    res = page.get("/Resources", {})
    out = []
    for name, ref in (res.get("/XObject", {}) or {}).items():
        o = ref.get_object()
        if o.get("/Subtype") != "/Image":
            continue
        out.append((str(name), int(o["/Width"]), int(o["/Height"]),
                    o.get_data(), str(o.get("/ColorSpace"))))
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
                chrome = c
                break
    if chrome is None:
        print("  SKIP no Chrome on this machine")
        return 0

    cs = cases()
    rows, dropped = [], []
    with tempfile.TemporaryDirectory() as work:
        for colour in COLOURS:
            tag = "%d-%d-%d" % colour
            src = os.path.join(work, tag + ".html")
            pdf = os.path.join(work, tag + ".pdf")
            with open(src, "w") as fh:
                fh.write(html_for(colour))
            subprocess.run([chrome, "--headless", "--disable-features=MacAppCodeSignClone", "--disable-gpu",
                            "--no-pdf-header-footer", "--print-to-pdf=" + pdf,
                            "file://" + src], check=True,
                           stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL)
            imgs = pixels(pdf)
            if len(imgs) != len(cs):
                dropped.append((tag, "%d images for %d filters"
                                % (len(imgs), len(cs))))
                continue
            # THE IMAGES ARE IN THE ORDER THEY WERE PAINTED, which is
            # document order, which is the order of `cases()`.
            for (name, css, arg), (xname, w, h, data, space) in zip(cs, imgs):
                if space != "/DeviceRGB" or len(data) < 3 * w * h:
                    dropped.append((css, "the image is %s" % space))
                    continue
                # Well inside, so no edge blending can reach it.
                mid = ((h // 2) * w + (w // 2)) * 3
                r, g, b = data[mid], data[mid + 1], data[mid + 2]
                rows.append("case %s %s in %d %d %d -> %d %d %d"
                            % (name, ("%g" % arg) if name != "hue-rotate"
                               else "%d" % arg, colour[0], colour[1],
                               colour[2], r, g, b))

    body = ["# What a filter does to a colour, per Chrome, printed. Written",
            "# by kin/scripts/filtercorpus.py; see test/filter/README.md.",
            "#",
            "# A FILTER MAKES CHROME RASTERISE -- every one of them -- so a",
            "# solid box becomes a solid bitmap and one pixel of it is the",
            "# filtered colour exactly. Eight bits a channel, sRGB.",
            "#",
            "# case <filter> <amount|degrees> in <r> <g> <b> -> <r> <g> <b>",
            ""]
    body += rows
    if dropped:
        body += ["", "# Not here:"]
        body += ["#   %s: %s" % (n, w) for n, w in dropped]
    text = "\n".join(body) + "\n"

    if "--check" in argv:
        have = open(OUT).read() if os.path.exists(OUT) else ""
        if have == text:
            print("  ok   %d cases match test/filter/colours.txt" % len(rows))
            return 0
        print("  FAIL test/filter/colours.txt is not what Chrome says now")
        return 1
    with open(OUT, "w") as fh:
        fh.write(text)
    print("  %d cases, %d dropped -> test/filter/colours.txt"
          % (len(rows), len(dropped)))
    for n, w in dropped[:8]:
        print("    dropped %s: %s" % (n, w))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
