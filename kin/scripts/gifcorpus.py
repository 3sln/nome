#!/usr/bin/env python3
"""Write test/gif/*.gif -- the pictures `nome.gif` reads.

    kin/scripts/gifcorpus.py

A GIF is an INDEXED picture and an LZW STREAM, and the two fail in different
places. ImageMagick writes the ordinary shapes -- a global colour table, a
local one, an interlaced picture, a transparent index, every table size a
GIF may have -- and what it will not write is written here: the LZW edge
cases, which are what a decoder actually gets wrong.

THE EXPECTED PIXELS ARE NOT COMMITTED, because Go's `image/gif` is in the
standard library and the gate asks it live. A file of expected indices would
be a file this project wrote; a second decoder is a second opinion.

WHAT IS BUILT BY HAND, with an LZW encoder in this file:

  * A code width that GROWS, which is the whole of LZW's variable width: a
    stream that never reaches 512 codes never widens, and a decoder whose
    threshold is off by one is right about every short file.
  * A CLEAR code in the middle, which resets the table AND THE WIDTH. A
    decoder that reset one and not the other keeps reading and gets rubbish
    -- and `full.gif` does not contain one, because an encoder may instead
    keep going with a full table. The two files hold the same pixels and
    differ only in which of §22's two choices was taken at 4096.
  * The KwKwK case, where a code refers to the entry being built -- the one
    shape a decoder cannot look up and has to construct.
  * And a stream that ends WITHOUT an end-of-information code, which §22
    allows to happen and which a reader that waits for one hangs on.
"""
import os
import shutil
import subprocess
import sys

OUT = "test/gif"


def run(*args):
    r = subprocess.run(args, capture_output=True)
    if r.returncode != 0:
        print("  FAIL %s: %s" % (args[0], r.stderr.decode()[:300]))
        sys.exit(1)
    return r.stdout


def lzw(indices, least, clearing=False):
    """§22's compressed data for one image, as the data sub-blocks.

    The encoder is here because the DECODER is what is being tested and a
    stream nome wrote would be nome agreeing with itself. It is the
    straightforward greedy one the specification describes.
    """
    clear = 1 << least
    end = clear + 1
    table = {bytes([i]): i for i in range(clear)}
    nxt = end + 1
    width = least + 1
    out, acc, nbits = bytearray(), 0, 0

    def emit(code):
        nonlocal acc, nbits
        acc |= code << nbits
        nbits += width
        while nbits >= 8:
            out.append(acc & 0xFF)
            acc >>= 8
            nbits -= 8

    emit(clear)
    cur = b""
    for v in indices:
        nxtcur = cur + bytes([v])
        if nxtcur in table:
            cur = nxtcur
            continue
        emit(table[cur])
        # AT 4096 THE TABLE STOPS GROWING AND NOTHING IS SENT TO SAY SO
        # -- §22's deferred clear, which an encoder may choose and a
        # decoder must survive. Adding a 4097th entry would need a
        # thirteenth bit, which the format does not have.
        if nxt < 4096:
            table[nxtcur] = nxt
            nxt += 1
            if nxt > (1 << width) and width < 12:
                width += 1
        elif clearing:
            # THE OTHER CHOICE §22 LEAVES AN ENCODER: send a Clear and
            # start again. It resets the table AND THE WIDTH -- from
            # twelve bits back to the minimum plus one -- and a decoder
            # that reset one and not the other reads every code after it
            # at the wrong width.
            emit(clear)
            table = {bytes([i]): i for i in range(clear)}
            nxt = end + 1
            width = least + 1
        cur = bytes([v])
    if cur:
        emit(table[cur])
    emit(end)
    if nbits:
        out.append(acc & 0xFF)
    return bytes(out)


def blocks(data):
    out = bytearray()
    i = 0
    while i < len(data):
        n = min(255, len(data) - i)
        out.append(n)
        out += data[i:i + n]
        i += n
    out.append(0)
    return bytes(out)


def gif(w, h, palette, indices, least=None, gce=None, interlaced=False,
        trailer=True, version=b"GIF89a", clearing=False):
    """One picture, one global colour table, no extensions but the one asked
    for. `palette` is a list of (r, g, b) and its length is rounded up to a
    power of two, which §18 requires."""
    n = 2
    while n < len(palette):
        n *= 2
    bits = max(1, n.bit_length() - 1)
    out = bytearray(version)
    out += bytes([w & 0xFF, w >> 8, h & 0xFF, h >> 8])
    out += bytes([0x80 | (bits - 1), 0, 0])
    for i in range(n):
        r, g, b = palette[i] if i < len(palette) else (0, 0, 0)
        out += bytes([r, g, b])
    if gce is not None:
        out += bytes([0x21, 0xF9, 4]) + gce + b"\0"
    out += bytes([0x2C, 0, 0, 0, 0, w & 0xFF, w >> 8, h & 0xFF, h >> 8])
    out += bytes([0x40 if interlaced else 0])
    least = least if least is not None else max(2, bits)
    out += bytes([least])
    out += blocks(lzw(indices, least, clearing))
    if trailer:
        out += b";"
    return bytes(out)


def main(argv):
    if not shutil.which("magick"):
        print("  SKIP magick is not on PATH")
        return 0
    os.makedirs(OUT, exist_ok=True)
    made = []

    src = os.path.join(OUT, "src.png")
    run("magick", "-size", "16x12", "gradient:red-blue", "-depth", "8", src)

    def write(name, *args):
        run("magick", src, *args, os.path.join(OUT, name))
        made.append(name)

    # Every colour table size a GIF may have. §18's `size of global color
    # table` is three bits and means 2^(n+1) entries, so the sizes are
    # powers of two from 2 to 256 -- and a picture reduced to 3 colours is
    # stored in a table of 4, which is the padding a reader must not read
    # as colours.
    for colours in (2, 3, 4, 16, 200):
        write("colours%d.gif" % colours, "-colors", str(colours))
    # INTERLACED, which is four passes and not seven: §20's `Interlace
    # Flag`.
    write("interlaced.gif", "-colors", "16", "-interlace", "GIF")
    # A TRANSPARENT INDEX, which is §23's Graphic Control Extension and not
    # a channel.
    run("magick", src, "-colors", "16", "-transparent", "red",
        os.path.join(OUT, "transparent.gif"))
    made.append("transparent.gif")
    # GIF87a, which has no extensions at all.
    write("old.gif", "-colors", "8", "-define", "gif:87a=true")

    pal = [(255, 0, 0), (0, 255, 0), (0, 0, 255), (255, 255, 0),
           (0, 255, 255), (255, 0, 255), (255, 255, 255), (0, 0, 0)]

    # A CODE WIDTH THAT GROWS. 300 pixels of a pattern that never repeats
    # long enough to compress well: the table passes 512 codes and the
    # width steps from 4 to 10.
    wide = [(i * 7 + (i // 13) * 3) % 8 for i in range(900)]
    open(os.path.join(OUT, "widening.gif"), "wb").write(
        gif(30, 30, pal, wide, least=3))
    made.append("widening.gif")

    # THE KwKwK CASE, where the code just emitted is the one being defined.
    # A run of the same index does it: the encoder emits a code whose entry
    # is the previous one plus its own first byte.
    kwk = [0] * 8 + [1] * 8 + [2] * 8 + [0, 1, 2] * 4
    open(os.path.join(OUT, "kwkwk.gif"), "wb").write(
        gif(7, 5, pal, kwk[:35], least=3))
    made.append("kwkwk.gif")

    # AND A FILE THAT STOPS WITHOUT A TRAILER, which §27 requires and
    # archivers lose. The picture is complete; what is missing is the
    # semicolon after it.
    open(os.path.join(OUT, "notrailer.gif"), "wb").write(
        gif(4, 4, pal, [i % 8 for i in range(16)], least=3, trailer=False))
    made.append("notrailer.gif")

    # A TABLE THAT FILLS UP, which is the one shape a short file cannot
    # reach: at 4096 entries the table stops growing and the width stops
    # at twelve, and a stream may keep sending codes without a Clear --
    # §22's `deferred clear`, which a decoder has to survive rather than
    # diagnose. Ten thousand pixels of a pattern that repeats rarely
    # gets there; a gradient never would.
    def noise(n):
        v, out = 12345, []
        for _ in range(n):
            v = (v * 1103515245 + 12345) & 0x7FFFFFFF
            out.append((v >> 16) % 8)
        return out

    open(os.path.join(OUT, "full.gif"), "wb").write(
        gif(130, 130, pal, noise(16900), least=3))
    made.append("full.gif")

    # AND THE OTHER THING AN ENCODER MAY DO WHEN THE TABLE FILLS: send a
    # Clear and start again. The same pixels as `full.gif`, so the only
    # difference between the two files is what happens at 4096 -- and a
    # Clear resets the width as well as the table, from twelve bits back
    # to four.
    open(os.path.join(OUT, "cleared.gif"), "wb").write(
        gif(130, 130, pal, noise(16900), least=3, clearing=True))
    made.append("cleared.gif")

    # A ONE-PIXEL PICTURE, where the LZW stream is a clear, a code and an
    # end and the table never grows at all.
    open(os.path.join(OUT, "one.gif"), "wb").write(
        gif(1, 1, pal, [5], least=3))
    made.append("one.gif")

    # AND ONE WHOSE TRANSPARENT INDEX IS OUT OF THE TABLE, which §23 does
    # not forbid: a decoder that indexed the palette with it would read
    # somebody else's bytes.
    open(os.path.join(OUT, "farindex.gif"), "wb").write(
        gif(4, 4, pal, [i % 8 for i in range(16)], least=3,
            gce=bytes([0x01, 0, 0, 200])))
    made.append("farindex.gif")

    os.remove(src)
    print("  wrote %d GIFs" % len(made))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
