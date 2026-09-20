#!/usr/bin/env python3
"""Write test/icc/*.icc -- profiles nome may carry, built here.

AN ICC PROFILE IS A LICENCE QUESTION AND A FIXTURE IS NOT. Every profile
on a machine belongs to somebody -- Apple's ColorSync set, Adobe's
AdobeRGB1998 -- and committing one to a repository is a redistribution
nobody asked for. So the fixtures are built: a header that says what
ICC.1:2010 §7.2 says a header says, and the tags §8.3 requires of a
display profile, with values that are real (the sRGB primaries, D50) and
provenance that is not anybody's.

They are not for colour MANAGEMENT -- nome does none, and the reader that
opens the PDF is the one with a colour engine. They are for carrying: the
bytes go in at one end and have to come out the other, and ImageMagick is
asked to extract them as the check.

    kin/scripts/iccprofile.py
"""
import os
import struct

OUT = "test/icc"


def s15(v):
    """s15Fixed16Number: §4.2's sixteen bits either side of the point."""
    return struct.pack(">i", int(round(v * 65536)))


def xyz(x, y, z):
    return b"XYZ " + b"\0" * 4 + s15(x) + s15(y) + s15(z)


def curv(gamma=None):
    """§10.6: a count of zero is the identity, one is a gamma."""
    if gamma is None:
        return b"curv" + b"\0" * 4 + struct.pack(">I", 0)
    return (b"curv" + b"\0" * 4 + struct.pack(">I", 1)
            + struct.pack(">H", int(round(gamma * 256))))


def desc(name):
    """§10.13's textDescriptionType, which a v2 profile uses for a name."""
    b = name.encode("ascii") + b"\0"
    return (b"desc" + b"\0" * 4 + struct.pack(">I", len(b)) + b
            + b"\0" * 4 + b"\0" * 8 + struct.pack(">HB", 0, 0)
            + b"\0" * 67)


def text(s):
    return b"text" + b"\0" * 4 + s.encode("ascii") + b"\0"


def profile(space, clas, tags, version=0x02100000):
    table = b""
    body = b""
    off = 128 + 4 + 12 * len(tags)
    for sig, b in tags:
        pad = (-len(b)) % 4
        table += sig + struct.pack(">II", off + len(body), len(b))
        body += b + b"\0" * pad
    size = 128 + 4 + 12 * len(tags) + len(body)
    head = bytearray(128)
    struct.pack_into(">I", head, 0, size)
    head[4:8] = b"none"
    struct.pack_into(">I", head, 8, version)
    head[12:16] = clas
    head[16:20] = space
    head[20:24] = b"XYZ "
    head[36:40] = b"acsp"
    head[40:44] = b"APPL"
    # §7.2.16's PCS illuminant, which `shall be` D50.
    head[68:80] = s15(0.9642) + s15(1.0) + s15(0.8249)
    return bytes(head) + struct.pack(">I", len(tags)) + table + body


def main():
    os.makedirs(OUT, exist_ok=True)
    made = []

    def write(name, data):
        open(os.path.join(OUT, name), "wb").write(data)
        made.append((name, len(data)))

    # The sRGB primaries, chromatically adapted to D50 as a v2 profile's
    # colorant tags are.
    rgb = profile(b"RGB ", b"mntr", [
        (b"desc", desc("nome test RGB")),
        (b"wtpt", xyz(0.9642, 1.0, 0.8249)),
        (b"rXYZ", xyz(0.4360, 0.2225, 0.0139)),
        (b"gXYZ", xyz(0.3851, 0.7169, 0.0971)),
        (b"bXYZ", xyz(0.1431, 0.0606, 0.7141)),
        (b"rTRC", curv(2.2)), (b"gTRC", curv(2.2)), (b"bTRC", curv(2.2)),
        (b"cprt", text("nome test fixture, no rights reserved")),
    ])
    write("rgb.icc", rgb)

    grey = profile(b"GRAY", b"mntr", [
        (b"desc", desc("nome test Gray")),
        (b"wtpt", xyz(0.9642, 1.0, 0.8249)),
        (b"kTRC", curv(2.2)),
        (b"cprt", text("nome test fixture, no rights reserved")),
    ])
    write("gray.icc", grey)

    # AND ONE BIGGER THAN A JPEG SEGMENT. §B.1's marker segments hold
    # 65533 bytes at most, so a profile larger than that is split across
    # several APP2s -- which is a case no profile on this machine is big
    # enough to reach. The padding is a private tag, which §8.1 allows:
    # `tags not defined in this specification may be used`.
    big = profile(b"RGB ", b"mntr", [
        (b"desc", desc("nome test RGB, oversized")),
        (b"wtpt", xyz(0.9642, 1.0, 0.8249)),
        (b"rXYZ", xyz(0.4360, 0.2225, 0.0139)),
        (b"gXYZ", xyz(0.3851, 0.7169, 0.0971)),
        (b"bXYZ", xyz(0.1431, 0.0606, 0.7141)),
        (b"rTRC", curv(2.2)), (b"gTRC", curv(2.2)), (b"bTRC", curv(2.2)),
        (b"cprt", text("nome test fixture, no rights reserved")),
        (b"nome", b"nmXX" + b"\0" * 4 + bytes(
            (i * 37 + 11) % 256 for i in range(70000))),
    ])
    write("big.icc", big)

    cmyk = profile(b"CMYK", b"prtr", [
        (b"desc", desc("nome test CMYK")),
        (b"wtpt", xyz(0.9642, 1.0, 0.8249)),
        (b"cprt", text("nome test fixture, no rights reserved")),
    ])
    write("cmyk.icc", cmyk)

    for name, n in made:
        print("  wrote %s/%s -- %d bytes" % (OUT, name, n))


main()
