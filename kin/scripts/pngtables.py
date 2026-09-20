#!/usr/bin/env python3
"""Write test/png/crcs.txt and test/png/filters.txt.

THE NUMBERS COME FROM SOMEWHERE ELSE, which is the only reason a table of
expected answers is worth having (D244).

  * Every CRC is `zlib.crc32`, which is the standard library's and not a
    transcription of Annex D. `nome.png` walks the eight steps Annex D's
    table-builder walks; this asks a program that has the table.
  * The filters are PNG 3rd edition Table 11 and Figure 20, written out
    here in Python -- a transcription, and therefore weaker. What it pins
    is the CHOICE, which is §12.7's informative heuristic and so a
    decision nome makes rather than a fact it reads. Whether the bytes
    are right is settled elsewhere and harder: the file nome writes is
    handed to Go's `image/png`, which reconstructs the pixels.

    kin/scripts/pngtables.py
"""
import random
import zlib

BPP = 4


def paeth(a, b, c):
    p = a + b - c
    pa, pb, pc = abs(p - a), abs(p - b), abs(p - c)
    if pa <= pb and pa <= pc:
        return a
    if pb <= pc:
        return b
    return c


def pred(t, a, b, c):
    return (0, a, b, (a + b) // 2, paeth(a, b, c))[t]


def at(row, i):
    if i < 0 or i >= len(row):
        return 0
    return row[i]


def filt(t, cur, prev):
    return bytes((at(cur, i) - pred(t, at(cur, i - BPP), at(prev, i),
                                    at(prev, i - BPP))) % 256
                 for i in range(len(cur)))


def signed(v):
    return v if v < 128 else 256 - v


def choose(cur, prev):
    best, low = 0, sum(signed(v) for v in filt(0, cur, prev))
    for t in range(1, 5):
        c = sum(signed(v) for v in filt(t, cur, prev))
        if c < low:
            best, low = t, c
    return best


def main():
    rng = random.Random(20260919)

    rows = []
    # The chunk types on their own, which is what an empty chunk's CRC is
    # -- and IEND's is the one number every PNG in the world ends with.
    for t in (b"IHDR", b"IDAT", b"IEND", b"PLTE", b"tRNS"):
        rows.append(t)
    rows.append(b"")
    rows.append(b"\x00")
    rows.append(b"\xff")
    rows.append(bytes(range(256)))
    # A real IHDR body: 4x3, eight bits, colour type 6.
    rows.append(b"IHDR\x00\x00\x00\x04\x00\x00\x00\x03\x08\x06\x00\x00\x00")
    for n in (1, 2, 3, 7, 64, 255, 1000):
        rows.append(bytes(rng.randrange(256) for _ in range(n)))

    with open("test/png/crcs.txt", "w") as f:
        f.write("# PNG 3rd edition 5.5 and Annex D, answered by Python's\n")
        f.write("# zlib.crc32.  Written by kin/scripts/pngtables.py.\n")
        f.write("#\n")
        f.write("# crc <bytes, hex> <crc-32, hex>\n")
        for r in rows:
            f.write("crc %s %08x\n" % (r.hex() or "-", zlib.crc32(r)))

    cases = []
    # The corners first: an empty prior scanline is what the top row of
    # every image has, and it is what makes Up and Paeth degenerate.
    cases.append((bytes([10, 20, 30, 255, 11, 21, 31, 255]), b""))
    # A flat row over a flat row -- Up wins and costs nothing.
    cases.append((bytes([7] * 16), bytes([7] * 16)))
    # A horizontal gradient one pixel wide in each channel, where Sub is
    # a constant and everything else is not.
    cases.append((bytes(b for i in range(8)
                        for b in (i, i * 2, i * 3, 255)), b""))
    # A vertical gradient, where Up is the constant one.
    cases.append((bytes([50, 60, 70, 255] * 4), bytes([40, 50, 60, 255] * 4)))
    # A row whose left neighbour and upper neighbour disagree, which is
    # where Average and Paeth part company.
    cases.append((bytes([0, 128, 255, 128] * 3),
                  bytes([255, 0, 128, 255] * 3)))
    # One pixel, which is the smallest scanline there is.
    cases.append((bytes([1, 2, 3, 4]), bytes([9, 9, 9, 9])))
    # And noise, where no filter has an advantage and the tie-break and
    # the modulo both get exercised.
    for n in (1, 2, 3, 5, 8, 16, 40):
        cases.append((bytes(rng.randrange(256) for _ in range(n * BPP)),
                      bytes(rng.randrange(256) for _ in range(n * BPP))))

    with open("test/png/filters.txt", "w") as f:
        f.write("# PNG 3rd edition Table 11, Figure 20 and 12.7.\n")
        f.write("# Written by kin/scripts/pngtables.py.\n")
        f.write("#\n")
        f.write("# paeth <a> <b> <c> <Pr>\n")
        f.write("# filter <cur, hex> <prev, hex> <type> <filtered, hex>\n")
        f.write("# choose <cur, hex> <prev, hex> <type>\n")
        f.write("#\n")
        f.write("# The Paeth rows first, and the ties among them: 12.7\n")
        f.write("# says the order of the comparisons `is critical and\n")
        f.write("# shall not be altered`, which is only visible where two\n")
        f.write("# distances are equal.\n")
        pae = [(0, 0, 0), (1, 2, 3), (3, 2, 1), (255, 0, 0), (0, 255, 0),
               (0, 0, 255), (10, 10, 10), (10, 20, 15), (20, 10, 15),
               (100, 100, 50), (50, 100, 100), (100, 50, 100),
               (128, 129, 127), (255, 255, 0), (0, 255, 255), (255, 0, 255),
               (7, 9, 8), (9, 7, 8), (200, 100, 150), (100, 200, 150),
               # THE TIE THAT DECIDES BETWEEN `a` AND `c`, which is the
               # only place the first comparison's `<=` can be told from
               # a `<`: a = c - 2d and b = c + d put pa and pc equal
               # while pb is twice either, so a predictor that insists
               # on a strict inequality falls all the way through to c.
               (80, 110, 100), (140, 80, 100), (0, 96, 64), (255, 0, 85),
               (17, 128, 91), (250, 10, 90)]
        for a, b, c in pae:
            f.write("paeth %d %d %d %d\n" % (a, b, c, paeth(a, b, c)))
        # EVERY TYPE ON EVERY ROW, and the choice as its own row, so
        # that a wrong CHOICE and a wrong FILTER cannot be mistaken for
        # one another -- the first is one number and the second is the
        # bytes.
        for cur, prev in cases:
            f.write("choose %s %s %d\n"
                    % (cur.hex(), prev.hex() or "-", choose(cur, prev)))
            for ty in range(5):
                f.write("filter %s %s %d %s\n"
                        % (cur.hex(), prev.hex() or "-", ty,
                           filt(ty, cur, prev).hex()))

    print("  wrote test/png/crcs.txt and test/png/filters.txt")


main()
