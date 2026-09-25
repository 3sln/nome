#!/usr/bin/env python3
"""Write test/jp2/*.jp2 -- the pictures nome passes through as JPXDecode.

    kin/scripts/jp2corpus.py

A JPEG 2000 goes into a PDF WITHOUT BEING DECODED, so what this corpus is
for is the PACKAGING: ISO/IEC 15444-1 Annex I's boxes, which is where the
size, the channel count and the depth are. ImageMagick writes them.

AND ONE FILE THAT IS NOT ONE. A raw codestream -- `.j2k`, the compressed
data with no boxes around it -- is what ISO 32000-1 §7.4.9 rules out when it
says the filter `shall expect to read a full JPX file structure`, so there
has to be one to refuse.
"""
import os
import shutil
import struct
import subprocess
import sys

OUT = "test/jp2"


def run(*args):
    r = subprocess.run(args, capture_output=True)
    if r.returncode != 0:
        print("  FAIL %s: %s" % (args[0], r.stderr.decode()[:300]))
        sys.exit(1)
    return r.stdout


def main(argv):
    if not shutil.which("magick"):
        print("  SKIP magick is not on PATH")
        return 0
    os.makedirs(OUT, exist_ok=True)
    src = os.path.join(OUT, "src.png")
    run("magick", "-size", "16x12", "gradient:red-blue", "-depth", "8", src)
    made = []

    def write(name, *args):
        run("magick", src, *args, os.path.join(OUT, name))
        made.append(name)

    # Two channel counts, which are two of the colour spaces Annex I's
    # `colr` box enumerates.
    #
    # AND NOT FOUR: asked for CMYK, this ImageMagick converts to sRGB and
    # writes three channels, so a four-channel picture with no alpha is a
    # file this build cannot produce. §7.4.9 says enumerated colour space
    # 12 (CMYK) `shall be supported in a PDF`, and nome writes no
    # ColorSpace for a JPX image at all -- so what would be tested is the
    # reader's channel count, which `rgba.jp2` tests at four anyway.
    write("rgb.jp2")
    write("gray.jp2", "-colorspace", "Gray")
    # AN OPACITY CHANNEL, which is the one thing the dictionary has to say
    # anything about: §7.4.9's SMaskInData. The `cdef` box is what
    # distinguishes it from a fourth ink.
    write("rgba.jp2", "-alpha", "set", "-channel", "A", "-evaluate",
          "set", "50%")
    # THREE DEPTHS, because `BPC` holds the depth MINUS ONE and a reader
    # that forgot would be right about nothing and wrong by one
    # everywhere. ImageMagick picks the smallest depth that holds the
    # picture, so the plain files above are FOUR bits -- which is worth
    # knowing: the two below say eight and sixteen because they are told
    # to.
    write("rgb8.jp2", "-depth", "8", "-define", "jp2:depth=8")
    write("rgb16.jp2", "-depth", "16", "-define", "jp2:depth=16")
    # A `cdef` BOX WITH NO OPACITY IN IT, which ImageMagick will not write
    # and which is the only thing that tells the box's TYPE field apart
    # from its PRESENCE: Annex I's channel definition box says what every
    # channel is, and `0` means a colour. A reader that took the box as a
    # yes-or-no would be right about `rgba.jp2` and wrong here.
    #
    # It is `rgb.jp2` with three colour entries spliced into its `jp2h`
    # superbox, whose length has to grow by the box's size -- which is
    # also a small test of the length rule, since a wrong one moves the
    # codestream.
    def splice_cdef(name, out_name, entries):
        d = open(os.path.join(OUT, name), "rb").read()
        body = struct.pack(">H", len(entries))
        for cn, typ, asoc in entries:
            body += struct.pack(">HHH", cn, typ, asoc)
        box = struct.pack(">I", 8 + len(body)) + b"cdef" + body
        i = 0
        out = bytearray()
        while i + 8 <= len(d):
            n = struct.unpack(">I", d[i:i + 4])[0]
            t = d[i + 4:i + 8]
            if t == b"jp2h":
                out += struct.pack(">I", n + len(box)) + t
                out += d[i + 8:i + n] + box
            else:
                out += d[i:i + n]
            i += n
        open(os.path.join(OUT, out_name), "wb").write(bytes(out))
        made.append(out_name)

    splice_cdef("rgb.jp2", "cdefcolour.jp2",
                [(0, 0, 1), (1, 0, 2), (2, 0, 3)])

    # AND A RAW CODESTREAM, which is not a JP2 at all.
    run("magick", src, os.path.join(OUT, "bare.j2k"))
    made.append("bare.j2k")
    os.remove(src)
    print("  wrote %d files" % len(made))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
