#!/usr/bin/env python3
"""Write test/jpeg/*.jpg and test/jpeg/images.txt.

A JPEG is a sequence of marker segments and nome reads four facts out of
it -- how big, how many components, how many bits, and whether it can go
into a PDF unre-encoded. Every one of those is in a different place, and
the file formats that carry them are not all the same: a JFIF file starts
with an APP0, an Adobe one with an APP14, a camera's with an APP1 full
of EXIF, and the frame header that actually says the size is behind all
of them.

So the corpus is written by OTHER PROGRAMS -- ImageMagick and
libjpeg-turbo's cjpeg -- and the expected answers come from
ImageMagick's `identify`, which is nothing to do with this project
(D244). The gate asks Go's image/jpeg the same questions again while it
runs.

    kin/scripts/jpegcorpus.py
"""
import os
import struct
import subprocess
import shutil
import sys

OUT = "test/jpeg"


def run(*args):
    r = subprocess.run(args, capture_output=True)
    if r.returncode != 0:
        print("  FAIL %s: %s" % (args[0], r.stderr.decode()[:300]))
        sys.exit(1)
    return r.stdout


def identify(path, fmt):
    return run("identify", "-format", fmt, path).decode().strip()


def main():
    for tool in ("magick", "cjpeg", "identify"):
        if not shutil.which(tool):
            print("  SKIP %s is not on PATH" % tool)
            return
    os.makedirs(OUT, exist_ok=True)
    src = os.path.join(OUT, "source.png")
    run("magick", "-size", "32x24", "gradient:red-blue", src)
    wide = os.path.join(OUT, "wide.png")
    run("magick", "-size", "17x5", "gradient:yellow-green", wide)
    big = os.path.join(OUT, "big.png")
    run("magick", "-size", "160x120", "plasma:fractal", big)

    made = []

    def magick(name, *args):
        path = os.path.join(OUT, name)
        run("magick", *args, path)
        made.append(name)
        return path

    # The ordinary cases, and the two chroma samplings -- which change the
    # frame header's per-component bytes and nothing this reads, which is
    # worth having the corpus say.
    magick("rgb-420.jpg", src, "-quality", "80",
           "-sampling-factor", "2x2")
    magick("rgb-444.jpg", src, "-quality", "80",
           "-sampling-factor", "1x1")
    magick("progressive.jpg", src, "-quality", "80", "-interlace", "JPEG")
    magick("gray.jpg", src, "-colorspace", "Gray", "-quality", "80")
    magick("cmyk.jpg", src, "-colorspace", "CMYK", "-quality", "80")
    magick("odd.jpg", wide, "-quality", "90")
    magick("big.jpg", big, "-quality", "75")

    # Restart intervals, which put an RST marker inside the scan -- a
    # standalone marker with no length, and the one thing a reader that
    # walks segments by length gets wrong if it walks past the scan.
    pnm = os.path.join(OUT, "tmp.pnm")
    run("magick", src, pnm)
    with open(os.path.join(OUT, "restart.jpg"), "wb") as f:
        f.write(run("cjpeg", "-quality", "80", "-restart", "1", pnm))
    made.append("restart.jpg")

    # Arithmetic coding: a real JPEG that a PDF reader cannot take,
    # because DCTDecode is Huffman.
    with open(os.path.join(OUT, "arithmetic.jpg"), "wb") as f:
        f.write(run("cjpeg", "-quality", "80", "-arithmetic", pnm))
    made.append("arithmetic.jpg")
    os.remove(pnm)

    # AND ONE WITH SOMETHING IN FRONT OF THE FRAME. A camera's APP1 is
    # tens of kilobytes of EXIF, and a reader that assumed the frame
    # header was near the start would find it anyway on every file above.
    plain = open(os.path.join(OUT, "rgb-420.jpg"), "rb").read()
    app1 = b"\xFF\xE1" + struct.pack(">H", 2 + 6 + 2000) + b"Exif\x00\x00" \
        + bytes(2000)
    with open(os.path.join(OUT, "exif.jpg"), "wb") as f:
        f.write(plain[:2] + app1 + plain[2:])
    made.append("exif.jpg")

    # A COLOUR PROFILE, in the segment ICC's embedding note puts it in:
    # an APP2 whose payload begins `ICC_PROFILE`, a null, a chunk number
    # and a count. ImageMagick will not attach one without transforming
    # the picture, so the segment is written here and ImageMagick is
    # asked to read it back.
    def app2(name, out_name, profile, pieces):
        d = open(os.path.join(OUT, name), "rb").read()
        segs = b""
        step = (len(profile) + pieces - 1) // pieces
        for k in range(pieces):
            part = profile[k * step:(k + 1) * step]
            body = b"ICC_PROFILE\0" + bytes([k + 1, pieces]) + part
            segs += b"\xFF\xE2" + struct.pack(">H", len(body) + 2) + body
        with open(os.path.join(OUT, out_name), "wb") as f:
            f.write(d[:2] + segs + d[2:])
        made.append(out_name)

    icc = os.path.join("test", "icc")
    if os.path.exists(os.path.join(icc, "rgb.icc")):
        app2("rgb-420.jpg", "icc-rgb.jpg",
             open(os.path.join(icc, "rgb.icc"), "rb").read(), 1)
        # THE SAME PROFILE IN TWO PIECES, which is the case a real one
        # only reaches above 64 kilobytes.
        app2("rgb-420.jpg", "icc-split.jpg",
             open(os.path.join(icc, "rgb.icc"), "rb").read(), 2)
        # And one that really is too big for a segment.
        app2("gray.jpg", "icc-big.jpg",
             open(os.path.join(icc, "big.icc"), "rb").read(), 2)

    for name in (src, wide, big):
        os.remove(name)

    rows = []
    for name in sorted(made):
        path = os.path.join(OUT, name)
        w = identify(path, "%w")
        h = identify(path, "%h")
        space = identify(path, "%[colorspace]")
        inter = identify(path, "%[interlace]")
        depth = identify(path, "%[bit-depth]")
        comps = {"Gray": 1, "sRGB": 3, "RGB": 3, "CMYK": 4}.get(space)
        if comps is None:
            print("  FAIL %s is %s" % (name, space))
            sys.exit(1)
        rows.append((name, w, h, comps, depth,
                     1 if inter == "JPEG" else 0))

    with open(os.path.join(OUT, "images.txt"), "w") as f:
        f.write("# What ImageMagick says about each file.  Written by\n")
        f.write("# kin/scripts/jpegcorpus.py.\n")
        f.write("#\n")
        f.write("# image <file> <width> <height> <components> <depth>"
                " <progressive>\n")
        for r in rows:
            f.write("image %s %s %s %d %s %d\n" % r)
    print("  wrote %d images and test/jpeg/images.txt" % len(rows))


main()
