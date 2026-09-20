#!/usr/bin/env python3
"""Write test/pngread/*.png and test/pngread/pixels.txt.

PNG IS FIVE COLOUR TYPES AT FIVE BIT DEPTHS, not one format -- a greyscale
pixel can be one bit, a palette index can be two, a truecolour sample can
be sixteen, and the alpha is either a channel, a chunk, or absent. Every
combination is a different arithmetic on the same reconstructed bytes, and
a reader that was only ever shown eight-bit RGBA would have most of it
unreachable.

So the corpus is one small picture written every way ImageMagick will
write it, and the expected pixels come from ImageMagick too -- `-depth 8
RGBA:` gives four bytes a pixel, which is the one form every colour type
can be compared in (D244). The files are committed; `pixels.txt` holds
their RGBA, hex, one row to a line.

    kin/scripts/pngreadcorpus.py
"""
import os
import struct
import shutil
import subprocess
import sys
import zlib

OUT = "test/pngread"
# tIME and tEXt hold the hour the file was made, which would make the
# corpus a different corpus every time it was rebuilt.
QUIET = "date,time,text"


def run(*args):
    r = subprocess.run(args, capture_output=True)
    if r.returncode != 0:
        print("  FAIL %s: %s" % (args[0], r.stderr.decode()[:300]))
        sys.exit(1)
    return r.stdout


def paeth(a, b, c):
    p = a + b - c
    pa, pb, pc = abs(p - a), abs(p - b), abs(p - c)
    if pa <= pb and pa <= pc:
        return a
    if pb <= pc:
        return b
    return c


def header(path):
    d = open(path, "rb").read()
    w, h, bd, ct, _, _, il = struct.unpack(">IIBBBBB", d[16:29])
    return w, h, bd, ct, il


def main():
    if not shutil.which("magick"):
        print("  SKIP magick is not on PATH")
        return
    os.makedirs(OUT, exist_ok=True)
    src = os.path.join(OUT, "src.png")
    run("magick", "-size", "16x12", "gradient:red-blue", "-depth", "8", src)
    odd = os.path.join(OUT, "odd.png")
    run("magick", "-size", "5x3", "gradient:white-black", "-depth", "8", odd)

    made = []

    def write(name, base, *args):
        path = os.path.join(OUT, name)
        run("magick", base, "-define", "png:exclude-chunks=" + QUIET,
            *args, path)
        made.append(name)
        return path

    ct = lambda n: ("-define", "png:color-type=%d" % n)
    bd = lambda n: ("-define", "png:bit-depth=%d" % n)

    # Greyscale, every depth the format has.
    for depth in (1, 2, 4, 8, 16):
        write("gray%d.png" % depth, src, "-colorspace", "Gray",
              "-depth", str(min(depth, 16)), *(ct(0) + bd(depth)))
    # Palette, every depth an index can be.
    # (ImageMagick will not write a one-bit palette: two colours come
    # out at two bits, so the depths a palette reaches here are 2, 4
    # and 8.)
    for depth, colours in ((2, 4), (4, 16), (8, 200)):
        write("palette%d.png" % depth, src, "-colors", str(colours),
              "-depth", str(depth), *(ct(3) + bd(depth)))
    # Truecolour and the two alpha forms.
    write("rgb8.png", src, "-depth", "8", *(ct(2) + bd(8)))
    write("rgb16.png", src, *(ct(2) + bd(16)))
    write("graya8.png", src, "-colorspace", "Gray", "-depth", "8",
          *(ct(4) + bd(8)))
    write("graya16.png", src, "-colorspace", "Gray", *(ct(4) + bd(16)))
    write("rgba8.png", src, "-depth", "8", *(ct(6) + bd(8)))
    write("rgba16.png", src, *(ct(6) + bd(16)))
    # A WIDTH THAT IS NOT A WHOLE NUMBER OF BYTES. Five pixels at one bit
    # is five bits, and the three left over are padding a reader must not
    # read as pixels.
    write("odd1.png", odd, "-colorspace", "Gray", "-depth", "1",
          *(ct(0) + bd(1)))
    write("odd4.png", odd, "-colorspace", "Gray", "-depth", "4",
          *(ct(0) + bd(4)))
    write("trns-palette.png", src, "-colors", "8", "-depth", "8", *ct(3))
    write("trns-gray.png", src, "-colorspace", "Gray", "-depth", "8",
          *(ct(0) + bd(8)))
    write("trns-rgb.png", src, "-depth", "8", *(ct(2) + bd(8)))
    write("trns-gray4.png", src, "-colorspace", "Gray", "-depth", "4",
          *(ct(0) + bd(4)))
    # A tRNS COLOUR THAT MATCHES ONE CHANNEL AND NOT THE OTHERS, which
    # is the case the rule is about: §11.3.1.1 names a pixel VALUE, so
    # all of its samples have to match and a reader that stopped at the
    # first would make a stripe of the picture disappear.
    write("trns-near.png", src, "-depth", "8", *(ct(2) + bd(8)))
    # And interlaced, which this reader refuses.
    # AND INTERLACED, which this reader refuses. The colour type is
    # not forced here, because ImageMagick drops the interlacing when it
    # is.
    write("adam7.png", src, "-interlace", "PNG", "-depth", "8")
    os.remove(src)
    os.remove(odd)

    # TRANSPARENCY AS A CHUNK RATHER THAN A CHANNEL. ImageMagick will
    # not write a tRNS while the colour type is being forced, so the
    # chunk is added here -- and ImageMagick is then asked what the file
    # says, which is the whole point: the answer still comes from
    # somebody else.
    def trns(name, payload):
        path = os.path.join(OUT, name)
        d = open(path, "rb").read()
        i, out = 8, bytearray(d[:8])
        for_ = b"tRNS"
        put = False
        while i < len(d):
            n = struct.unpack(">I", d[i:i + 4])[0]
            tag = d[i + 4:i + 8]
            if tag == b"IDAT" and not put:
                out += struct.pack(">I", len(payload)) + for_ + payload
                out += struct.pack(">I", zlib.crc32(for_ + payload))
                put = True
            out += d[i:i + 12 + n]
            i += 12 + n
        open(path, "wb").write(bytes(out))

    # One alpha byte per palette entry, and the array may be SHORTER than
    # the palette: `the remaining entries are assumed to be fully opaque`.
    trns("trns-palette.png", bytes([0, 128, 255]))
    # A greyscale level, as a two-byte sample whatever the bit depth --
    # AND ONE AT FOUR BITS, where the level in the chunk and the level a
    # reader would scale it to are different numbers.
    trns("trns-gray.png", struct.pack(">H", 0x0A))
    # 2 AND NOT 5: the level has to be one the picture actually
    # contains, or the chunk says nothing and a reader that compared
    # the wrong number would agree with one that compared the right
    # one. ImageMagick's four-bit gradient holds 1, 2 and 3.
    trns("trns-gray4.png", struct.pack(">H", 0x02))
    # And a truecolour pixel, three two-byte samples.
    trns("trns-rgb.png", struct.pack(">HHH", 0xFF, 0x00, 0x00))
    near = run("magick", os.path.join(OUT, "trns-near.png"), "-depth", "8",
               "RGBA:-")[4:8]
    trns("trns-near.png",
         struct.pack(">HHH", near[0], near[1], near[2] ^ 0xFF))

    # A PICTURE THAT HAS TO WRAP. Reconstruction is `Filt(x) + Pred`
    # MODULO 256, and a gradient's deltas all lean one way: every
    # reconstruction in a smooth image can come out under 256 and leave
    # the modulo doing nothing. Noise does not.
    noise = os.path.join(OUT, "noise.png")
    run("magick", "-size", "16x12", "xc:", "+noise", "Random",
        "-depth", "8", "-define", "png:exclude-chunks=" + QUIET,
        *(ct(2) + bd(8)), noise)
    made.append("noise.png")

    # AND ONE FILTERED THE HARD WAY AT FOUR BITS. A sub-byte image is
    # almost always written with no filter at all, so the byte `a` --
    # `the byte immediately before x, when the bit depth is less than
    # 8` -- is never looked at, and how far back it is cannot be told
    # from any file an encoder produces. This one is refiltered by hand
    # with Sub on every row, and ImageMagick is then asked what it
    # holds, which is where the expected pixels still come from.
    def refilter(name, out_name, kind):
        d = open(os.path.join(OUT, name), "rb").read()
        w, h, depth, colour, il = header(os.path.join(OUT, name))
        chans = {0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[colour]
        rowbytes = (w * chans * depth + 7) // 8
        bpp = max(1, chans * depth // 8)
        i, idat = 8, b""
        head = bytearray(d[:8])
        rest = b""
        while i < len(d):
            n = struct.unpack(">I", d[i:i + 4])[0]
            tag = d[i + 4:i + 8]
            if tag == b"IDAT":
                idat += d[i + 8:i + 8 + n]
            i += 12 + n
        flat = zlib.decompress(idat)
        rows = []
        prev = bytes(rowbytes)
        for y in range(h):
            line = flat[y * (rowbytes + 1):(y + 1) * (rowbytes + 1)]
            t, body = line[0], line[1:]
            out = bytearray(rowbytes)
            for k in range(rowbytes):
                a = out[k - bpp] if k >= bpp else 0
                b = prev[k]
                c = prev[k - bpp] if k >= bpp else 0
                pr = (0, a, b, (a + b) // 2, paeth(a, b, c))[t]
                out[k] = (body[k] + pr) % 256
            rows.append(bytes(out))
            prev = bytes(out)
        again = b""
        prev = bytes(rowbytes)
        for row in rows:
            out = bytearray()
            for k in range(rowbytes):
                a = row[k - bpp] if k >= bpp else 0
                b = prev[k]
                c = prev[k - bpp] if k >= bpp else 0
                pr = (0, a, b, (a + b) // 2, paeth(a, b, c))[kind]
                out.append((row[k] - pr) % 256)
            again += bytes([kind]) + bytes(out)
            prev = row
        body = zlib.compress(again, 9)
        i, out = 8, bytearray(d[:8])
        put = False
        while i < len(d):
            n = struct.unpack(">I", d[i:i + 4])[0]
            tag = d[i + 4:i + 8]
            if tag == b"IDAT":
                if not put:
                    out += struct.pack(">I", len(body)) + tag + body
                    out += struct.pack(">I", zlib.crc32(tag + body))
                    put = True
            else:
                out += d[i:i + 12 + n]
            i += 12 + n
        open(os.path.join(OUT, out_name), "wb").write(bytes(out))
        made.append(out_name)

    refilter("gray4.png", "sub4.png", 1)
    refilter("gray1.png", "paeth1.png", 4)

    # AND A WHOLE CHUNK AFTER IEND. §5.6 puts IEND last, so anything
    # after it is not part of the datastream -- but a reader that
    # searched the file for a chunk rather than the DATASTREAM for one
    # would find this tRNS and make a stripe of the picture disappear.
    # ImageMagick does not find it, which is what the expected pixels
    # here say.
    after = open(os.path.join(OUT, "rgb8.png"), "rb").read()
    pix = run("magick", os.path.join(OUT, "rgb8.png"), "-depth", "8",
              "RGBA:-")
    payload = struct.pack(">HHH", pix[0], pix[1], pix[2])
    tail = struct.pack(">I", len(payload)) + b"tRNS" + payload
    tail += struct.pack(">I", zlib.crc32(b"tRNS" + payload))
    with open(os.path.join(OUT, "afteriend.png"), "wb") as f:
        f.write(after + tail)
    made.append("afteriend.png")

    # BYTES AFTER IEND. §13.5: a decoder `may` ignore anything after the
    # trailer, and something usually does put something there.
    trailing = open(os.path.join(OUT, "rgb8.png"), "rb").read()
    with open(os.path.join(OUT, "trailing.png"), "wb") as f:
        f.write(trailing + b"and a note from the archiver")
    made.append("trailing.png")

    # AN ALPHA THAT VARIES, AND SIXTEEN BITS THAT ARE NOT TWO COPIES OF
    # EIGHT. ImageMagick's own output has neither: a gradient it wrote
    # is opaque everywhere, so a reader that ignored the alpha channel
    # would agree with one that read it; and a sixteen-bit sample it
    # made from an eight-bit source is `v * 257`, whose halves are
    # equal, so a reader that swapped them would agree too. Both are
    # written here sample by sample, and ImageMagick is then asked what
    # they hold.
    def raw_png(name, w, h, depth, colour, pixels):
        chans = {0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[colour]
        rows = b""
        for y in range(h):
            row = b""
            for x in range(w):
                for c in range(chans):
                    v = pixels(x, y, c)
                    row += (struct.pack(">H", v) if depth == 16
                            else bytes([v]))
            rows += b"\x00" + row
        out = bytearray(b"\x89PNG\r\n\x1a\n")

        def chunk(tag, body):
            out.extend(struct.pack(">I", len(body)))
            out.extend(tag)
            out.extend(body)
            out.extend(struct.pack(">I", zlib.crc32(tag + body)))

        chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, depth, colour, 0, 0, 0))
        chunk(b"IDAT", zlib.compress(rows, 9))
        chunk(b"IEND", b"")
        open(os.path.join(OUT, name), "wb").write(bytes(out))
        made.append(name)

    raw_png("alphagrad.png", 16, 12, 8, 6,
            lambda x, y, c: [x * 17, y * 21, 200 - x * 8,
                             x * 16 + y][c] % 256)
    raw_png("alphagrad16.png", 16, 12, 16, 6,
            lambda x, y, c: (x * 4099 + y * 17 + c * 1021) % 65536)
    raw_png("graya16.raw.png", 8, 6, 16, 4,
            lambda x, y, c: (x * 8191 + y * 31 + c * 513) % 65536)

    # TWO IDATs, WHICH IS ONE ZLIB STREAM. §12.8: `the encoder may divide
    # the compressed datastream into IDAT chunks however it wishes`, so a
    # reader that inflated the first one alone would work on almost every
    # file in the world and fail on some.
    whole = open(os.path.join(OUT, "rgb8.png"), "rb").read()
    i, out = 8, bytearray(whole[:8])
    while i < len(whole):
        n = struct.unpack(">I", whole[i:i + 4])[0]
        tag = whole[i + 4:i + 8]
        data = whole[i + 8:i + 8 + n]
        if tag == b"IDAT" and n > 4:
            for part in (data[:n // 2], data[n // 2:]):
                out += struct.pack(">I", len(part)) + tag + part
                out += struct.pack(">I", zlib.crc32(tag + part))
        else:
            out += whole[i:i + 12 + n]
        i += 12 + n
    with open(os.path.join(OUT, "twoidats.png"), "wb") as f:
        f.write(bytes(out))
    made.append("twoidats.png")

    rows = []
    for name in sorted(made):
        path = os.path.join(OUT, name)
        w, h, depth, colour, interlace = header(path)
        rgba = run("magick", path, "-depth", "8", "RGBA:-")
        if len(rgba) != w * h * 4:
            print("  FAIL %s: %d bytes for %dx%d" % (name, len(rgba), w, h))
            sys.exit(1)
        rows.append((name, w, h, depth, colour, interlace, rgba))

    with open(os.path.join(OUT, "pixels.txt"), "w") as f:
        f.write("# Every colour type and bit depth PNG has, written by\n")
        f.write("# ImageMagick, with the pixels ImageMagick reads back.\n")
        f.write("# Written by kin/scripts/pngreadcorpus.py.\n")
        f.write("#\n")
        f.write("# image <file> <width> <height> <depth> <colour type>"
                " <interlace>\n")
        f.write("# row <file> <y> <RGBA bytes, hex>\n")
        for name, w, h, depth, colour, interlace, rgba in rows:
            f.write("image %s %d %d %d %d %d\n"
                    % (name, w, h, depth, colour, interlace))
            for y in range(h):
                f.write("row %s %d %s\n"
                        % (name, y, rgba[y * w * 4:(y + 1) * w * 4].hex()))
    print("  wrote %d images and test/pngread/pixels.txt" % len(rows))


main()
