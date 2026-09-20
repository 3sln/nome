#!/usr/bin/env python3
"""Write the two fonts test/fontsubset needs and no real font is.

NO REAL FONT HERE HAS ONE, and three mutations walked straight through
because of it: a component record carries an optional 2x2 transform whose
LENGTH is what a subsetter has to know -- two bytes for a scale, four for
an x-and-y scale, eight for a two-by-two -- and a walk that skips the
wrong number of bytes reads the next component's flags out of the middle
of this one's arithmetic. Every composite in Composites.ttf,
SubsetLatin.ttf and LiberationSansBold.ttf is a plain offset, so all
three lengths were unreachable and the code could say anything (D373).

So three of Composites.ttf's composites are rewritten here, one per
form, and one of them carries the transform on its FIRST of two
components -- which is where a wrong length stops being a mis-skip and
becomes a component read out of nowhere.

The glyphs themselves are not changed: a scale of 1.0 draws what it drew.
What changes is how many bytes say so.

AND ONE WITHOUT HINTS. Three of the nine tables an embedded subset may
carry -- `cvt `, `fpgm` and `prep` -- are there `if present in the
original font`, and every font in test/fonts has all three, so a
subsetter that wrote a directory sized for nine tables regardless was
indistinguishable from one that counted. test/fontsubset/Unhinted.ttf is
HarfBuzz's own output with --no-hinting, which is the cheapest honest way
to get a font missing exactly those three.

    kin/scripts/fontsubsetfonts.py
"""
import shutil
import subprocess
import sys
import struct

SRC = "test/outline/Composites.ttf"
DST = "test/fontsubset/Scaled.ttf"

ARG_WORDS, SCALE, MORE, XY_SCALE, TWO_BY_TWO = 1, 8, 32, 64, 128
ONE = 0x4000  # F2Dot14 1.0


def tables(d):
    n = struct.unpack(">H", d[4:6])[0]
    out = {}
    for i in range(n):
        tag, _, off, ln = struct.unpack(">4sIII", d[12 + 16 * i:28 + 16 * i])
        out[tag.decode("latin1")] = (off, ln)
    return out


def components(d, rec):
    """Every component record of one composite glyph, as (flags, gid, args)."""
    p, out = 10, []
    while True:
        fl, gi = struct.unpack(">HH", rec[p:p + 4])
        q = p + 4
        args = rec[q:q + (4 if fl & ARG_WORDS else 2)]
        q += len(args)
        if fl & SCALE:
            q += 2
        elif fl & XY_SCALE:
            q += 4
        elif fl & TWO_BY_TWO:
            q += 8
        out.append((fl, gi, args))
        p = q
        if not fl & MORE:
            return out, p


def rebuilt(rec, forms, reverse=False):
    """The same composite, with `forms` applied to its components in turn.

    `reverse` puts the components the other way round, which is how a
    second component that nothing else pulls in gets to be second: the
    MORE flag is recomputed from the new positions rather than carried,
    because it is about where a component IS and not which one it is.
    """
    comps, _ = components(None, rec)
    if reverse:
        comps = comps[::-1]
    body = b""
    for i, (fl, gi, args) in enumerate(comps):
        form = forms[i] if i < len(forms) else None
        fl &= ~(SCALE | XY_SCALE | TWO_BY_TWO | MORE)
        if i + 1 < len(comps):
            fl |= MORE
        extra = b""
        if form == "scale":
            fl |= SCALE
            extra = struct.pack(">h", ONE)
        elif form == "xy":
            fl |= XY_SCALE
            extra = struct.pack(">hh", ONE, ONE)
        elif form == "2x2":
            fl |= TWO_BY_TWO
            extra = struct.pack(">hhhh", ONE, 0, 0, ONE)
        body += struct.pack(">HH", fl, gi) + args + extra
    return rec[:10] + body


def checksum(b):
    b = b + b"\x00" * (-len(b) % 4)
    return sum(struct.unpack(">%dI" % (len(b) // 4), b)) & 0xFFFFFFFF


def main():
    d = open(SRC, "rb").read()
    t = tables(d)
    head, maxp = t["head"][0], t["maxp"][0]
    fmt = struct.unpack(">h", d[head + 50:head + 52])[0]
    ng = struct.unpack(">H", d[maxp + 4:maxp + 6])[0]
    lo, gl = t["loca"][0], t["glyf"][0]
    offs = [(2 * struct.unpack(">H", d[lo + 2 * i:lo + 2 * i + 2])[0]
             if fmt == 0 else
             struct.unpack(">I", d[lo + 4 * i:lo + 4 * i + 4])[0])
            for i in range(ng + 1)]

    # EACH FORM ON A COMPOSITE WITH TWO COMPONENTS, because on a
    # composite with one the skip length does not matter: the component
    # has already been marked and the loop is about to end, so a walk
    # that lands two bytes late lands nowhere anybody looks. 97, 114 and
    # 115 have two components each, and the transform goes on the FIRST
    # of them -- which is where a wrong length stops being a mis-skip and
    # becomes a component read out of the middle of an offset.
    #
    # 102, 109 and 116 keep the one-component forms as well, because a
    # font is allowed to have those too.
    forms = {97: ["scale", None], 114: ["xy", None], 115: ["2x2", None],
             102: ["scale"], 109: ["xy"], 116: ["2x2"]}
    # AND 115's COMPONENTS GO THE OTHER WAY ROUND. They are 114 and 113,
    # and 114 names 113 itself -- so a walk that lost the second one
    # entirely still ended up with the same set, and the eight bytes of a
    # two-by-two were unfalsifiable for that reason alone. Reversed, the
    # second component is 114, which nothing else in the row reaches.
    reverse = {115}
    glyphs = []
    for g in range(ng):
        rec = d[gl + offs[g]:gl + offs[g + 1]]
        if g in forms and len(rec) > 0:
            assert struct.unpack(">h", rec[:2])[0] < 0, g
            rec = rebuilt(rec, forms[g], g in reverse)
        glyphs.append(rec + b"\x00" * (-len(rec) % 4))

    newloca, at = [], 0
    for rec in glyphs:
        newloca.append(at)
        at += len(rec)
    newloca.append(at)
    glyf = b"".join(glyphs)
    loca = b"".join(struct.pack(">I", v) for v in newloca)

    out = {}
    for tag, (off, ln) in t.items():
        out[tag] = d[off:off + ln]
    out["glyf"], out["loca"] = glyf, loca
    h = bytearray(out["head"])
    struct.pack_into(">h", h, 50, 1)
    struct.pack_into(">I", h, 8, 0)
    out["head"] = bytes(h)

    tags = sorted(out)
    n = len(tags)
    p, e = 1, 0
    while p * 2 <= n:
        p, e = p * 2, e + 1
    body, offset = b"", 12 + 16 * n
    recs = []
    for tag in tags:
        b = out[tag]
        recs.append((tag, checksum(b), offset, len(b)))
        pad = b + b"\x00" * (-len(b) % 4)
        body += pad
        offset += len(pad)
    fh = struct.pack(">IHHHH", 0x00010000, n, p * 16, e, n * 16 - p * 16)
    for tag, cs, off, ln in recs:
        fh += struct.pack(">4sIII", tag.encode("latin1"), cs, off, ln)
    whole = fh + body
    adj = (0xB1B0AFBA - checksum(whole)) & 0xFFFFFFFF
    at = dict((r[0], r[2]) for r in recs)["head"]
    whole = whole[:at + 8] + struct.pack(">I", adj) + whole[at + 12:]
    open(DST, "wb").write(whole)
    print("  wrote %s -- %d bytes, %d glyphs, transforms on %s"
          % (DST, len(whole), ng, sorted(forms)))

    if not shutil.which("hb-subset"):
        print("  SKIP hb-subset is not on PATH, so Unhinted.ttf is not"
              " rebuilt")
        return
    r = subprocess.run(
        ["hb-subset", "--gids=*", "--retain-gids", "--no-hinting",
         "--notdef-outline", "--no-layout-closure",
         "-o", "test/fontsubset/Unhinted.ttf", "test/fonts/SubsetLatin.ttf"],
        capture_output=True)
    if r.returncode != 0:
        print("  FAIL hb-subset: %s" % r.stderr.decode()[:200])
        sys.exit(1)
    print("  wrote test/fontsubset/Unhinted.ttf -- no cvt, fpgm or prep")


main()
