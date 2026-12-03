#!/usr/bin/env python3
"""Build the CMYK output profiles `bb cms` converts through (B13, P5.7).

    python3 kin/scripts/cmykprofiles.py          writes test/icc/cmyk-*.icc
    python3 kin/scripts/cmykprofiles.py --check  exits 1 when a file differs

BUILT, NOT COPIED, for test/icc/README.md's reason: every real press profile
belongs to somebody (FOGRA/ECI, IDEAlliance, a vendor), and a fixture whose
licence is ours is one the repository can carry. The printer they describe is
an invented, smooth one -- a subtractive model with a black that darkens
everything and a little dot gain -- because what `bb cms` tests is that nome
EVALUATES a profile the way ICC.1:2010 says (and Little CMS agrees), not that
the profile is a good press.

Four files, one per table type nome reads on the way out:

  cmyk-lut16.icc  v2.1, Lab PCS, `mft2` A2B0/A2B1/B2A0/B2A1 (legacy 16-bit Lab)
  cmyk-lut8.icc   v2.1, Lab PCS, `mft1` B2A0/B2A1 and A2B0 (8-bit Lab)
  cmyk-mab.icc    v4.3, Lab PCS, `mBA ` B2A0/B2A1 (B curves, matrix, M curves,
                  CLUT, A curves) and `mAB ` A2B0/A2B1
  cmyk-xyz16.icc  v2.1, XYZ PCS, `mft2` with a non-identity matrix

and a fifth for the rendering intents (B13), whose three B2A tables differ:

  cmyk-intents.icc  v2.1, Lab PCS, `mft2` B2A0 (perceptual: lightness
                    compressed toward the press's range), B2A1 (as lut16)
                    and B2A2 (saturation: chroma pushed out a third)
"""
import math
import struct
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
D50 = (0.9642, 1.0, 0.8249)


def s15(v):
    return struct.pack('>i', int(round(v * 65536)))


def u16(v):
    return struct.pack('>H', max(0, min(65535, int(round(v)))))


def clamp(v, lo=0.0, hi=1.0):
    return lo if v < lo else hi if v > hi else v


# ------------------------------------------------------------- the printer

def cmyk_to_xyz(c, m, y, k):
    """A smooth invented press: dot gain on each ink, subtractive mixing,
    a paper white a little warmer than D50, black that is not quite black."""
    def gain(t):
        return t + 0.12 * t * (1 - t)
    c, m, y, k = gain(c), gain(m), gain(y), gain(k)
    r = (1 - 0.92 * c) * (1 - 0.06 * m) * (1 - 0.02 * y)
    g = (1 - 0.18 * c) * (1 - 0.90 * m) * (1 - 0.08 * y)
    b = (1 - 0.10 * c) * (1 - 0.22 * m) * (1 - 0.88 * y)
    shade = 1 - 0.95 * k
    r, g, b = r * shade, g * shade, b * shade
    # a linear-light reflectance triple through D50-adapted sRGB primaries
    x = 0.4360 * r + 0.3851 * g + 0.1431 * b
    yy = 0.2225 * r + 0.7169 * g + 0.0606 * b
    z = 0.0139 * r + 0.0971 * g + 0.7141 * b
    paper = (0.97, 0.98, 0.93)
    return (x * paper[0] + 0.004, yy * paper[1] + 0.004, z * paper[2] + 0.004)


def xyz_to_lab(x, y, z):
    def f(t):
        return t ** (1 / 3) if t > 216 / 24389 else (24389 / 27 * t + 16) / 116
    fx, fy, fz = f(x / D50[0]), f(y / D50[1]), f(z / D50[2])
    return (116 * fy - 16, 500 * (fx - fy), 200 * (fy - fz))


def lab_to_xyz(L, a, b):
    fy = (L + 16) / 116
    fx = fy + a / 500
    fz = fy - b / 200

    def finv(t):
        return t ** 3 if t ** 3 > 216 / 24389 else (116 * t - 16) / (24389 / 27)
    return (finv(fx) * D50[0], finv(fy) * D50[1], finv(fz) * D50[2])


def xyz_to_cmyk(x, y, z):
    """Not the inverse of the press -- a plausible separation with grey
    component replacement, which is all a B2A table has to be."""
    r = 3.1339 * x - 1.6170 * y - 0.4906 * z
    g = -0.9785 * x + 1.9160 * y + 0.0334 * z
    b = 0.0720 * x - 0.2290 * y + 1.4057 * z
    r, g, b = clamp(r), clamp(g), clamp(b)
    r, g, b = r ** (1 / 2.2), g ** (1 / 2.2), b ** (1 / 2.2)
    c, m, yy = 1 - r, 1 - g, 1 - b
    k = min(c, m, yy) * 0.85
    if k < 1:
        c, m, yy = (c - k) / (1 - k), (m - k) / (1 - k), (yy - k) / (1 - k)
    return (clamp(c), clamp(m), clamp(yy), clamp(k))


# ------------------------------------------------------- PCS encodings

def lab16_legacy(L, a, b):
    """ICC.1:2001 / lut16Type: L 0..100 -> 0..0xFF00, a b -128..127.996 with 0x8000 = 0."""
    return (clamp(L / 100) * 0xFF00, clamp((a + 128) / 255.99609375) * 0xFFFF,
            clamp((b + 128) / 255.99609375) * 0xFFFF)


def lab_from16_legacy(v):
    return (v[0] / 0xFF00 * 100, v[1] / 0xFFFF * 255.99609375 - 128, v[2] / 0xFFFF * 255.99609375 - 128)


def lab8(L, a, b):
    return (clamp(L / 100) * 255, clamp((a + 128) / 255) * 255, clamp((b + 128) / 255) * 255)


def lab_from8(v):
    return (v[0] / 255 * 100, v[1] - 128, v[2] - 128)


def lab_v4(L, a, b):
    return (clamp(L / 100), clamp((a + 128) / 255), clamp((b + 128) / 255))


def lab_from_v4(v):
    return (v[0] * 100, v[1] * 255 - 128, v[2] * 255 - 128)


# ------------------------------------------------------------- tags

def pad4(b):
    return b + b'\0' * ((-len(b)) % 4)


def xyz_tag(x, y, z):
    return b'XYZ \0\0\0\0' + s15(x) + s15(y) + s15(z)


def desc_tag(text):
    t = text.encode('ascii') + b'\0'
    return b'desc\0\0\0\0' + struct.pack('>I', len(t)) + t + b'\0' * 12 + b'\0' * 67


def mluc_tag(text):
    t = text.encode('utf-16-be')
    return b'mluc\0\0\0\0' + struct.pack('>II', 1, 12) + b'enUS' + struct.pack('>II', len(t), 28) + t


def text_tag(text):
    return b'text\0\0\0\0' + text.encode('ascii') + b'\0'


def grid_points(n, dims):
    """Every grid point, the FIRST input varying slowest (ICC.1:2010 10.8)."""
    if dims == 0:
        yield ()
        return
    for i in range(n):
        for rest in grid_points(n, dims - 1):
            yield (i / (n - 1),) + rest


def mft2(inputs, outputs, grid, fn, in_curve, out_curve, matrix=None, entries=256):
    m = matrix or (1, 0, 0, 0, 1, 0, 0, 0, 1)
    body = b'mft2\0\0\0\0' + bytes([inputs, outputs, grid, 0])
    body += b''.join(s15(v) for v in m)
    body += struct.pack('>HH', entries, entries)
    for ch in range(inputs):
        body += b''.join(u16(in_curve(ch, i / (entries - 1)) * 65535) for i in range(entries))
    for p in grid_points(grid, inputs):
        body += b''.join(u16(v * 65535) for v in fn(p))
    for ch in range(outputs):
        body += b''.join(u16(out_curve(ch, i / (entries - 1)) * 65535) for i in range(entries))
    return body


def mft1(inputs, outputs, grid, fn, in_curve, out_curve):
    body = b'mft1\0\0\0\0' + bytes([inputs, outputs, grid, 0])
    body += b''.join(s15(v) for v in (1, 0, 0, 0, 1, 0, 0, 0, 1))
    for ch in range(inputs):
        body += bytes(int(round(clamp(in_curve(ch, i / 255)) * 255)) for i in range(256))
    for p in grid_points(grid, inputs):
        body += bytes(int(round(clamp(v) * 255)) for v in fn(p))
    for ch in range(outputs):
        body += bytes(int(round(clamp(out_curve(ch, i / 255)) * 255)) for i in range(256))
    return body


def curv(gamma=None, table=None):
    if table is not None:
        b = b'curv\0\0\0\0' + struct.pack('>I', len(table)) + b''.join(u16(v * 65535) for v in table)
    elif gamma is None:
        b = b'curv\0\0\0\0' + struct.pack('>I', 0)
    else:
        b = b'curv\0\0\0\0' + struct.pack('>IH', 1, int(round(gamma * 256)))
    return pad4(b)


def para(kind, *params):
    return pad4(b'para\0\0\0\0' + struct.pack('>HH', kind, 0) + b''.join(s15(v) for v in params))


def clut(inputs, outputs, grid, fn, precision):
    b = bytes([grid] * inputs) + b'\0' * (16 - inputs) + bytes([precision, 0, 0, 0])
    for p in grid_points(grid, inputs):
        if precision == 2:
            b += b''.join(u16(v * 65535) for v in fn(p))
        else:
            b += bytes(int(round(clamp(v) * 255)) for v in fn(p))
    return pad4(b)


def lut_ab(sig, inputs, outputs, curves_b, matrix, curves_m, clut_bytes, curves_a):
    """mAB (A, CLUT, M, matrix, B) or mBA (B, matrix, M, CLUT, A); offsets
    are from the start of the tag, zero for an absent element."""
    head = 32
    parts = []
    off = {}
    pos = head

    def put(name, data):
        nonlocal pos
        if data is None:
            off[name] = 0
            return
        off[name] = pos
        parts.append(data)
        pos += len(data)
    if sig == b'mBA ':
        put('b', b''.join(curves_b)); put('matrix', matrix); put('m', b''.join(curves_m) if curves_m else None)
        put('clut', clut_bytes); put('a', b''.join(curves_a) if curves_a else None)
    else:
        put('a', b''.join(curves_a) if curves_a else None); put('clut', clut_bytes)
        put('m', b''.join(curves_m) if curves_m else None); put('matrix', matrix); put('b', b''.join(curves_b))
    hdr = sig + b'\0\0\0\0' + bytes([inputs, outputs, 0, 0])
    hdr += struct.pack('>IIIII', off['b'], off['matrix'], off['m'], off['clut'], off['a'])
    return hdr + b''.join(parts)


def matrix_element(m, offset):
    return b''.join(s15(v) for v in m) + b''.join(s15(v) for v in offset)


def profile(version, pcs, tags, cls=b'prtr', space=b'CMYK'):
    """A header (ICC.1:2010 7.2) and a tag table, the tags in the order given,
    each aligned on four bytes. No profile ID: zero is `not calculated`."""
    table = b''
    data = b''
    base = 128 + 4 + 12 * len(tags)
    for sig, body in tags:
        body = pad4(body)
        table += sig + struct.pack('>II', base + len(data), len(body))
        data += body
    size = base + len(data)
    hdr = struct.pack('>I', size) + b'nome' + bytes([version >> 8, version & 255, 0, 0])
    hdr += cls + space + pcs
    hdr += struct.pack('>HHHHHH', 2026, 11, 27, 0, 0, 0)
    hdr += b'acsp' + b'APPL' + struct.pack('>I', 0) + b'\0\0\0\0' + b'\0\0\0\0'
    hdr += b'\0' * 8 + struct.pack('>I', 1)  # attributes, rendering intent: relative colorimetric
    hdr += s15(D50[0]) + s15(D50[1]) + s15(D50[2]) + b'nome' + b'\0' * 16 + b'\0' * 28
    assert len(hdr) == 128, len(hdr)
    return hdr + struct.pack('>I', len(tags)) + table + data


# --------------------------------------------------------------- builds

def in_gamma(ch, t):
    return t ** (1.0 + 0.1 * ch) if t > 0 else 0.0


def out_s(ch, t):
    return clamp(t + 0.04 * math.sin(math.pi * t) * (1 if ch % 2 else -1))


def ident(ch, t):
    return t


def inv_out_s(ch, v):
    lo, hi = 0.0, 1.0
    for _ in range(40):
        mid = (lo + hi) / 2
        if out_s(ch, mid) < v:
            lo = mid
        else:
            hi = mid
    return (lo + hi) / 2


def inv_in_gamma(ch, v):
    return v ** (1 / (1.0 + 0.1 * ch)) if v > 0 else 0.0


def build_lut16():
    def b2a(p):
        lab = lab_from16_legacy(tuple(inv_in_gamma(i, p[i]) * 0xFFFF for i in range(3)))
        cmyk = xyz_to_cmyk(*lab_to_xyz(*lab))
        return tuple(inv_out_s(i, cmyk[i]) for i in range(4))

    def a2b(p):
        lab = xyz_to_lab(*cmyk_to_xyz(*p))
        return tuple(v / 0xFFFF for v in lab16_legacy(*lab))
    tags = [(b'desc', desc_tag('nome invented press, lut16')),
            (b'cprt', text_tag('No copyright: nome test fixture')),
            (b'wtpt', xyz_tag(*D50)),
            (b'A2B0', mft2(4, 3, 5, a2b, ident, ident)),
            (b'B2A0', mft2(3, 4, 9, b2a, in_gamma, out_s)),
            (b'B2A1', mft2(3, 4, 9, b2a, in_gamma, out_s))]
    tags.insert(4, (b'A2B1', tags[3][1]))
    return profile(0x0210, b'Lab ', tags)


def build_lut8():
    def b2a(p):
        lab = lab_from8(tuple(v * 255 for v in p))
        return xyz_to_cmyk(*lab_to_xyz(*lab))

    def a2b(p):
        lab = xyz_to_lab(*cmyk_to_xyz(*p))
        return tuple(v / 255 for v in lab8(*lab))
    return profile(0x0210, b'Lab ', [
        (b'desc', desc_tag('nome invented press, lut8')),
        (b'cprt', text_tag('No copyright: nome test fixture')),
        (b'wtpt', xyz_tag(*D50)),
        (b'A2B0', mft1(4, 3, 5, a2b, ident, ident)),
        (b'B2A0', mft1(3, 4, 11, b2a, ident, ident)),
        (b'B2A1', mft1(3, 4, 11, b2a, ident, ident))])


def build_mab():
    # mBA: B curves (parametric type 3 on L, gamma on a/b), a matrix with an
    # offset, M curves, an 8-bit CLUT, A curves as tables.
    bcurves = [para(3, 1.8, 1.0, 0.0, 0.5, 0.25), para(0, 1.0), para(1, 1.2, 1.0, 0.0)]
    mat = (0.9, 0.05, 0.05, 0.02, 0.96, 0.02, 0.0, 0.04, 0.96)
    moff = (0.01, 0.0, -0.005)
    mcurves = [curv(), curv(gamma=1.1), curv(table=[(i / 15) ** 0.95 for i in range(16)])]
    acurves = [curv(table=[clamp((i / 32) * (1 + 0.05 * math.sin(math.pi * i / 32 + ch))) for i in range(33)]) for ch in range(4)]

    def mba_clut(p):
        # p is what the M curves answered; undo the front end approximately
        L = p[0] * 100
        a = p[1] * 255 - 128
        b = p[2] * 255 - 128
        return xyz_to_cmyk(*lab_to_xyz(L, a, b))
    mba = lut_ab(b'mBA ', 3, 4, bcurves, matrix_element(mat, moff), mcurves,
                 clut(3, 4, 9, mba_clut, 1), acurves)
    # mAB: A curves, a 16-bit CLUT, no M or matrix, B curves gamma 1.
    acurves_ab = [curv(gamma=1.0) for _ in range(4)]

    def mab_clut(p):
        return lab_v4(*xyz_to_lab(*cmyk_to_xyz(*p)))
    mab = lut_ab(b'mAB ', 4, 3, [curv(), curv(), curv()], None, None,
                 clut(4, 3, 5, mab_clut, 2), acurves_ab)
    return profile(0x0430, b'Lab ', [
        (b'desc', mluc_tag('nome invented press, mAB/mBA')),
        (b'cprt', mluc_tag('No copyright: nome test fixture')),
        (b'wtpt', xyz_tag(*D50)),
        (b'A2B0', mab), (b'A2B1', mab),
        (b'B2A0', mba), (b'B2A1', mba)])


def build_xyz16():
    m = (0.95, 0.03, 0.02, 0.01, 0.98, 0.01, 0.02, 0.01, 0.97)

    def b2a(p):
        # the input curves see the matrix's output, XYZ at u1Fixed15
        xyz = tuple(v * 65535 / 32768 for v in p)
        return xyz_to_cmyk(*xyz)

    def a2b(p):
        return tuple(clamp(v * 32768 / 65535) for v in cmyk_to_xyz(*p))
    return profile(0x0210, b'XYZ ', [
        (b'desc', desc_tag('nome invented press, XYZ lut16')),
        (b'cprt', text_tag('No copyright: nome test fixture')),
        (b'wtpt', xyz_tag(*D50)),
        (b'A2B0', mft2(4, 3, 5, a2b, ident, ident)),
        (b'B2A0', mft2(3, 4, 9, b2a, ident, ident, matrix=m, entries=64)),
        (b'B2A1', mft2(3, 4, 9, b2a, ident, ident, matrix=m, entries=64))])


def build_intents():
    def b2a_of(L_map, ab_gain):
        def b2a(p):
            L, a, b = lab_from16_legacy(tuple(inv_in_gamma(i, p[i]) * 0xFFFF for i in range(3)))
            cmyk = xyz_to_cmyk(*lab_to_xyz(L_map(L), a * ab_gain, b * ab_gain))
            return tuple(inv_out_s(i, cmyk[i]) for i in range(4))
        return b2a

    def a2b(p):
        lab = xyz_to_lab(*cmyk_to_xyz(*p))
        return tuple(v / 0xFFFF for v in lab16_legacy(*lab))
    a2b_tag = mft2(4, 3, 5, a2b, ident, ident)
    return profile(0x0210, b'Lab ', [
        (b'desc', desc_tag('nome invented press, three intents')),
        (b'cprt', text_tag('No copyright: nome test fixture')),
        (b'wtpt', xyz_tag(*D50)),
        (b'A2B0', a2b_tag), (b'A2B1', a2b_tag),
        (b'B2A0', mft2(3, 4, 9, b2a_of(lambda L: 12 + 0.85 * L, 0.9), in_gamma, out_s)),
        (b'B2A1', mft2(3, 4, 9, b2a_of(lambda L: L, 1.0), in_gamma, out_s)),
        (b'B2A2', mft2(3, 4, 9, b2a_of(lambda L: L, 1.33), in_gamma, out_s))])


# ------------------------------------------------- input profiles (D1405)
#
# css-color-5's `@color-profile` reads a profile the other way, data -> PCS,
# so `bb cms` needs INPUT profiles too: two RGB matrix/TRC ones, one per curve
# kind nome evaluates (a sampled `curv` and ICC.1:2010 10.18's `para`), and a
# CMYK one with A2B tables only, a different press from the output intents so
# a conversion from one to another moves every ink.

def trc_table(gamma, n=256, toe=0.0):
    out = []
    for i in range(n):
        t = i / (n - 1)
        out.append(clamp(t ** gamma * (1 - toe) + toe * t))
    return out


def build_rgb_curv():
    # Adobe RGB (1998)-like primaries, D50-adapted; three different sampled
    # curves; an input-class v2 profile with a white that is not D50, which
    # absolute colorimetry reads.
    return profile(0x0210, b'XYZ ', [
        (b'desc', desc_tag('nome RGB input, sampled curves')),
        (b'cprt', text_tag('No copyright: nome test fixture')),
        (b'wtpt', xyz_tag(0.9505, 1.0, 1.0890)),
        (b'rXYZ', xyz_tag(0.6097, 0.3111, 0.0195)),
        (b'gXYZ', xyz_tag(0.2053, 0.6257, 0.0609)),
        (b'bXYZ', xyz_tag(0.1492, 0.0632, 0.7446)),
        (b'rTRC', curv(table=trc_table(2.2, 256, 0.02))),
        (b'gTRC', curv(table=trc_table(2.0, 1024))),
        (b'bTRC', curv(table=trc_table(2.4, 37, 0.05)))], cls=b'scnr', space=b'RGB ')


def build_rgb_para():
    # Display P3-like primaries, D50-adapted; three parametric curves (the
    # sRGB function, type 4 with an offset, a plain power).
    return profile(0x0430, b'XYZ ', [
        (b'desc', mluc_tag('nome RGB input, parametric curves')),
        (b'cprt', mluc_tag('No copyright: nome test fixture')),
        (b'wtpt', xyz_tag(*D50)),
        (b'rXYZ', xyz_tag(0.5151, 0.2412, -0.0011)),
        (b'gXYZ', xyz_tag(0.2920, 0.6922, 0.0419)),
        (b'bXYZ', xyz_tag(0.1571, 0.0666, 0.7841)),
        (b'rTRC', para(3, 2.4, 1 / 1.055, 0.055 / 1.055, 1 / 12.92, 0.04045)),
        (b'gTRC', para(4, 2.2, 0.95, 0.05, 0.08, 0.06, 0.0, 0.01)),
        (b'bTRC', para(0, 1.8))], cls=b'mntr', space=b'RGB ')


def cmyk_to_xyz_other(c, m, y, k):
    """A second invented press: more dot gain, a cooler cyan, a paper
    whiter than the first's."""
    def gain(t):
        return t + 0.2 * t * (1 - t)
    c, m, y, k = gain(c), gain(m), gain(y), gain(k)
    r = (1 - 0.85 * c) * (1 - 0.1 * m) * (1 - 0.03 * y)
    g = (1 - 0.3 * c) * (1 - 0.88 * m) * (1 - 0.1 * y)
    b = (1 - 0.05 * c) * (1 - 0.3 * m) * (1 - 0.9 * y)
    shade = 1 - 0.92 * k
    r, g, b = r * shade, g * shade, b * shade
    x = 0.4360 * r + 0.3851 * g + 0.1431 * b
    yy = 0.2225 * r + 0.7169 * g + 0.0606 * b
    z = 0.0139 * r + 0.0971 * g + 0.7141 * b
    return (x * 0.99 + 0.003, yy + 0.003, z * 0.97 + 0.003)


def build_cmyk_input():
    # A2B0 and A2B1 differ (perceptual lifts the shadows); no B2A, so it is
    # an input profile only. Its media white is the paper's.
    def a2b_of(lift):
        def a2b(p):
            L, a, b = xyz_to_lab(*cmyk_to_xyz_other(*p))
            return tuple(v / 0xFFFF for v in lab16_legacy(lift + (1 - lift / 100) * L, a, b))
        return a2b
    return profile(0x0210, b'Lab ', [
        (b'desc', desc_tag('nome CMYK input, a second press')),
        (b'cprt', text_tag('No copyright: nome test fixture')),
        (b'wtpt', xyz_tag(0.9380, 0.9710, 0.7930)),
        (b'A2B0', mft2(4, 3, 7, a2b_of(4.0), in_gamma, ident)),
        (b'A2B1', mft2(4, 3, 7, a2b_of(0.0), in_gamma, ident))])


# ------------------------------------------- a raised black (D1454, P5.7)
#
# Black point compensation the job asks for (`black-point-compensation: on`,
# lcms2's `-b`) changes nothing through the presses above: each one's B2A
# round trip reaches L 0, so Adobe's detection finds a black of nought and
# there is nothing to compensate (D1376's parking-lot note). A real press
# does not reach L 0, so these two do not either: the darkest ink is L 16,
# and lightness below it separates to full black. Their B2A tables differ in
# how they reach that floor -- a hard corner (the requested L or 16, which
# ever is larger) or a toe -- because Adobe's detection takes two different
# paths: a round trip straight in its mid range (every L* above the darkest
# fifth within 4 of where it went) keeps the first guess, and one that is
# not fits a quadratic to the shadows.
#
#   cmyk-toe.icc   v2.1: B2A1 a soft toe (the curve fit), B2A0 the hard
#                  corner, B2A2 a softer toe (the fit's perceptual window)
#   cmyk-flat.icc  v2.1: B2A1 a gentle toe that strays 3.3 from straight
#                  in the mid range -- straight by 4, not by 3, so the
#                  first guess, and the threshold is held -- B2A0 the soft
#                  toe

RAISED_L = 16.0


def raised_toe(soft):
    def toe(L):
        top = math.sqrt(1e4 + soft * soft) - soft
        return RAISED_L + (100 - RAISED_L) * (math.sqrt(L * L + soft * soft) - soft) / top
    return toe


def raised_corner(L):
    return max(L, RAISED_L)


def raised_a2b(p):
    c, m, y, k = p
    L = RAISED_L + (100 - RAISED_L) * (1 - k) * (1 - 0.25 * max(c, m, y))
    a = 60 * (m - c) * (1 - k)
    b = 60 * (y - (c + m) / 2) * (1 - k)
    return tuple(v / 0xFFFF for v in lab16_legacy(L, a, b))


def raised_b2a(lmap):
    def b2a(p):
        L, a, b = lab_from16_legacy(tuple(inv_in_gamma(i, p[i]) * 0xFFFF for i in range(3)))
        k = clamp(1 - (lmap(L) - RAISED_L) / (100 - RAISED_L))
        s = max(1 - k, 0.5)
        d1, d2 = a / 60 / s, b / 60 / s
        m, c = max(d1, 0), max(-d1, 0)
        cmyk = (clamp(c), clamp(m), clamp(d2 + (c + m) / 2), k)
        return tuple(inv_out_s(i, cmyk[i]) for i in range(4))
    return b2a


def build_raised(what, b2a0, b2a1, b2a2=None):
    a2b_tag = mft2(4, 3, 9, raised_a2b, ident, ident)
    tags = [(b'desc', desc_tag('nome invented press, raised black, ' + what)),
            (b'cprt', text_tag('No copyright: nome test fixture')),
            (b'wtpt', xyz_tag(*D50)),
            (b'A2B0', a2b_tag), (b'A2B1', a2b_tag),
            (b'B2A0', mft2(3, 4, 17, raised_b2a(b2a0), in_gamma, out_s)),
            (b'B2A1', mft2(3, 4, 17, raised_b2a(b2a1), in_gamma, out_s))]
    if b2a2 is not None:
        tags.append((b'B2A2', mft2(3, 4, 17, raised_b2a(b2a2), in_gamma, out_s)))
    return profile(0x0210, b'Lab ', tags)


def build_toe():
    return build_raised('soft toe', raised_corner, raised_toe(45.0), raised_toe(30.0))


def build_flat():
    return build_raised('gentle toe', raised_toe(45.0), raised_toe(14.0))


BUILDS = {'cmyk-lut16.icc': build_lut16, 'cmyk-lut8.icc': build_lut8,
          'cmyk-mab.icc': build_mab, 'cmyk-xyz16.icc': build_xyz16,
          'cmyk-intents.icc': build_intents,
          'rgb-curv.icc': build_rgb_curv, 'rgb-para.icc': build_rgb_para,
          'cmyk-input.icc': build_cmyk_input,
          'cmyk-toe.icc': build_toe, 'cmyk-flat.icc': build_flat}


def main():
    check = '--check' in sys.argv
    bad = 0
    for name, build in BUILDS.items():
        data = build()
        path = ROOT / 'test' / 'icc' / name
        if check:
            if not path.exists() or path.read_bytes() != data:
                print('  FAIL %s is not what kin/scripts/cmykprofiles.py builds' % path.relative_to(ROOT))
                bad += 1
        else:
            path.write_bytes(data)
            print('wrote %s (%d bytes)' % (path.relative_to(ROOT), len(data)))
    sys.exit(1 if bad else 0)


if __name__ == '__main__':
    main()
