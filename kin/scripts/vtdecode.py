#!/usr/bin/env python3
"""VT5: an independent decoder for nome's GIF, APNG and PNG-sequence output.

Python's standard library only (zlib, struct): written from the formats'
specifications (W3C PNG 3rd edition's APNG chunks; GIF89a), sharing no code
with the kin encoders, so a `bb vt` check that decodes an encoder's bytes
here and compares them with the frames nome rendered is a real round trip.

    vtdecode.py png  FILE   -> one line a datastream: `frame W H FNV64`
    vtdecode.py apng FILE   -> `frame W H FNV64 DELAY_NUM DELAY_DEN` a frame
    vtdecode.py gif  FILE   -> `frame W H FNV64 DELAY_CS` a frame
    vtdecode.py compare KIND FILE PNGSEQ BOUND FPS [MEAN_BOUND]
        decodes FILE (apng or gif) and the PNG sequence PNGSEQ, expands each
        frame by its delay into sequence frames at the rate the sequence has
        (the PNG sequence's frame count), and compares: APNG exactly, GIF with
        every colour channel of every pixel within BOUND, and transparency
        exactly where the rendered frame's alpha is under 128.

Pixels are straight RGBA8 throughout; the FNV is FNV-1a 64 over them.
"""
import struct
import sys
import zlib


def fnv(b):
    h = 0xcbf29ce484222325
    for x in b:
        h ^= x
        h = (h * 0x100000001b3) & 0xffffffffffffffff
    return '%016x' % h


# ------------------------------------------------------------------ PNG/APNG

def chunks(b, at):
    while at < len(b):
        n, = struct.unpack('>I', b[at:at + 4])
        t = b[at + 4:at + 8]
        data = b[at + 8:at + 8 + n]
        crc, = struct.unpack('>I', b[at + 8 + n:at + 12 + n])
        if zlib.crc32(t + data) & 0xffffffff != crc:
            raise ValueError('bad CRC in ' + t.decode('latin1'))
        yield t, data
        at += 12 + n
        if t == b'IEND':
            return


def unfilter(raw, w, h):
    """8-bit RGBA scanlines (filter byte each) to w*h*4 bytes."""
    stride = w * 4
    out = bytearray(stride * h)
    prev = bytearray(stride)
    at = 0
    for y in range(h):
        f = raw[at]
        line = bytearray(raw[at + 1:at + 1 + stride])
        at += 1 + stride
        for i in range(stride):
            a = line[i - 4] if i >= 4 else 0
            b = prev[i]
            c = prev[i - 4] if i >= 4 else 0
            if f == 0:
                p = 0
            elif f == 1:
                p = a
            elif f == 2:
                p = b
            elif f == 3:
                p = (a + b) // 2
            elif f == 4:
                pa, pb, pc = abs(b - c), abs(a - c), abs(a + b - 2 * c)
                p = a if pa <= pb and pa <= pc else (b if pb <= pc else c)
            else:
                raise ValueError('filter %d' % f)
            line[i] = (line[i] + p) & 255
        out[y * stride:(y + 1) * stride] = line
        prev = line
    return bytes(out)


def png_streams(b):
    at = 0
    while at < len(b):
        if b[at:at + 8] != b'\x89PNG\r\n\x1a\n':
            raise ValueError('not a PNG datastream at %d' % at)
        end = at + 8
        for t, d in chunks(b, at + 8):
            n = len(d)
            end += 12 + n
        yield b[at:end]
        at = end


def decode_png(b):
    w = h = 0
    idat = b''
    for t, d in chunks(b, 8):
        if t == b'IHDR':
            w, h, depth, ctype, _, _, inter = struct.unpack('>IIBBBBB', d)
            if depth != 8 or ctype != 6 or inter != 0:
                raise ValueError('not 8-bit RGBA non-interlaced')
        elif t == b'IDAT':
            idat += d
    return w, h, unfilter(zlib.decompress(idat), w, h)


def decode_apng(b):
    """The composited frames, each (w, h, rgba, num, den)."""
    if b[:8] != b'\x89PNG\r\n\x1a\n':
        raise ValueError('not a PNG')
    w = h = 0
    frames = []
    canvas = None
    fctl = None
    data = b''
    seq_expect = 0
    declared = None

    def flush():
        nonlocal canvas
        if fctl is None:
            return
        _, fw, fh, x0, y0, dn, dd, dispose, blend = fctl
        px = unfilter(zlib.decompress(data), fw, fh)
        if canvas is None:
            canvas = bytearray(w * h * 4)
        before = bytes(canvas)
        for y in range(fh):
            for x in range(fw):
                s = (y * fw + x) * 4
                o = ((y0 + y) * w + x0 + x) * 4
                if blend == 0:
                    canvas[o:o + 4] = px[s:s + 4]
                else:
                    sa = px[s + 3]
                    if sa == 255:
                        canvas[o:o + 4] = px[s:s + 4]
                    elif sa != 0:
                        # APNG's OVER on straight alpha (the APNG
                        # specification's formula), rounded to 8 bits.
                        da = canvas[o + 3]
                        oa = sa * 255 + da * (255 - sa)
                        for c in range(3):
                            canvas[o + c] = (px[s + c] * sa * 255 + canvas[o + c] * da * (255 - sa) + oa // 2) // oa
                        canvas[o + 3] = (oa + 127) // 255
        frames.append((w, h, bytes(canvas), dn, dd))
        if dispose == 1:
            for y in range(fh):
                o = ((y0 + y) * w + x0) * 4
                canvas[o:o + fw * 4] = bytes(fw * 4)
        elif dispose == 2:
            canvas[:] = before

    for t, d in chunks(b, 8):
        if t == b'IHDR':
            w, h = struct.unpack('>II', d[:8])
        elif t == b'acTL':
            declared, plays = struct.unpack('>II', d)
        elif t == b'fcTL':
            flush()
            f = struct.unpack('>IIIIIHHBB', d)
            if f[0] != seq_expect:
                raise ValueError('fcTL sequence %d, expected %d' % (f[0], seq_expect))
            seq_expect += 1
            fctl, data = f, b''
        elif t == b'IDAT':
            data += d
        elif t == b'fdAT':
            s, = struct.unpack('>I', d[:4])
            if s != seq_expect:
                raise ValueError('fdAT sequence %d, expected %d' % (s, seq_expect))
            seq_expect += 1
            data += d[4:]
    flush()
    if declared is not None and declared != len(frames):
        raise ValueError('acTL says %d frames, the file has %d' % (declared, len(frames)))
    return frames


# ------------------------------------------------------------------ GIF

def lzw_decode(data, min_size, n):
    clear, eoi = 1 << min_size, (1 << min_size) + 1
    size = min_size + 1
    table = [bytes([i]) for i in range(clear)] + [b'', b'']
    out = bytearray()
    bits = 0
    nbits = 0
    prev = None
    at = 0
    while True:
        while nbits < size:
            if at >= len(data):
                return bytes(out)
            bits |= data[at] << nbits
            at += 1
            nbits += 8
        code = bits & ((1 << size) - 1)
        bits >>= size
        nbits -= size
        if code == clear:
            size = min_size + 1
            table = table[:clear + 2]
            prev = None
            continue
        if code == eoi:
            return bytes(out)
        if prev is None:
            entry = table[code]
        elif code < len(table):
            entry = table[code]
            table.append(prev + entry[:1])
        elif code == len(table):
            entry = prev + prev[:1]
            table.append(entry)
        else:
            raise ValueError('LZW code %d past the table (%d)' % (code, len(table)))
        out += entry
        prev = entry
        if len(table) == (1 << size) and size < 12:
            size += 1


def decode_gif(b):
    """The composited frames, each (w, h, rgba, delay_cs)."""
    if b[:6] != b'GIF89a':
        raise ValueError('not GIF89a')
    w, h, packed, _, _ = struct.unpack('<HHBBB', b[6:13])
    at = 13
    gct = None
    if packed & 0x80:
        n = 2 << (packed & 7)
        gct = b[at:at + 3 * n]
        at += 3 * n
    canvas = bytearray(w * h * 4)
    frames = []
    gce = (0, 0, -1)
    while at < len(b):
        tag = b[at]
        at += 1
        if tag == 0x3B:
            break
        if tag == 0x21:
            label = b[at]
            at += 1
            blocks = b''
            while b[at]:
                blocks += b[at + 1:at + 1 + b[at]]
                at += 1 + b[at]
            at += 1
            if label == 0xF9:
                p, delay, ti = struct.unpack('<BHB', blocks[:4])
                gce = ((p >> 2) & 7, delay, ti if p & 1 else -1)
            continue
        if tag != 0x2C:
            raise ValueError('unknown block %x' % tag)
        x0, y0, fw, fh, p = struct.unpack('<HHHHB', b[at:at + 9])
        at += 9
        table = gct
        if p & 0x80:
            n = 2 << (p & 7)
            table = b[at:at + 3 * n]
            at += 3 * n
        if p & 0x40:
            raise ValueError('interlaced')
        min_size = b[at]
        at += 1
        data = b''
        while b[at]:
            data += b[at + 1:at + 1 + b[at]]
            at += 1 + b[at]
        at += 1
        idx = lzw_decode(data, min_size, fw * fh)
        if len(idx) < fw * fh:
            raise ValueError('short image data')
        disposal, delay, trans = gce
        before = bytes(canvas)
        for y in range(fh):
            for x in range(fw):
                i = idx[y * fw + x]
                if i == trans:
                    continue
                o = ((y0 + y) * w + x0 + x) * 4
                canvas[o:o + 4] = bytes(table[3 * i:3 * i + 3]) + b'\xff'
        frames.append((w, h, bytes(canvas), delay))
        if disposal == 2:
            for y in range(fh):
                o = ((y0 + y) * w + x0) * 4
                canvas[o:o + fw * 4] = bytes(fw * 4)
        elif disposal == 3:
            canvas[:] = before
        gce = (0, 0, -1)
    return frames


# ------------------------------------------------------------------ compare

def expand(frames, durations, total, unit_of):
    """Each decoded frame repeated for the sequence frames its delay covers:
    frame boundaries are the cumulative delays, a sequence frame i shown at
    time i / rate belongs to the frame whose interval holds it (unit_of
    maps a cumulative delay to a sequence-frame boundary, rounding to the
    nearest)."""
    out = []
    at = 0.0
    for f, d in zip(frames, durations):
        start = unit_of(at)
        at += d
        end = unit_of(at)
        out += [f] * max(end - start, 0)
    return out[:total]


def main():
    kind = sys.argv[1]
    if kind == 'png':
        for s in png_streams(open(sys.argv[2], 'rb').read()):
            w, h, px = decode_png(s)
            print('frame', w, h, fnv(px))
    elif kind == 'apng':
        for w, h, px, n, d in decode_apng(open(sys.argv[2], 'rb').read()):
            print('frame', w, h, fnv(px), n, d)
    elif kind == 'gif':
        for w, h, px, d in decode_gif(open(sys.argv[2], 'rb').read()):
            print('frame', w, h, fnv(px), d)
    elif kind == 'compare':
        what, path, seq = sys.argv[2], sys.argv[3], sys.argv[4]
        bound = int(sys.argv[5]) if len(sys.argv) > 5 else 0
        fps_n, fps_d = (int(x) for x in sys.argv[6].split('/')) if len(sys.argv) > 6 else (0, 1)
        ref = [decode_png(s) for s in png_streams(open(seq, 'rb').read())]
        b = open(path, 'rb').read()
        if what == 'apng':
            fr = decode_apng(b)
            dur = [n / (d or 100) for _, _, _, n, d in fr]
            fr = [(w, h, px) for w, h, px, _, _ in fr]
        else:
            fr = decode_gif(b)
            dur = [d / 100 for _, _, _, d in fr]
            fr = [(w, h, px) for w, h, px, _ in fr]
        rate = fps_n / fps_d
        got = expand(fr, dur, len(ref), lambda s: int(s * rate + 0.5))
        if len(got) != len(ref):
            print('FAIL %s: %d sequence frames decoded, %d rendered' % (what, len(got), len(ref)))
            sys.exit(1)
        worst = 0
        total = count = 0
        for i, ((w, h, a), (rw, rh, r)) in enumerate(zip(got, ref)):
            if (w, h) != (rw, rh):
                print('FAIL %s frame %d: %dx%d, rendered %dx%d' % (what, i, w, h, rw, rh))
                sys.exit(1)
            if what == 'apng':
                if a != r:
                    print('FAIL apng frame %d differs from the rendered frame' % i)
                    sys.exit(1)
                continue
            for p in range(0, len(a), 4):
                # ONE-BIT ALPHA AT 50% (the GIF encoder's rule).
                if r[p + 3] < 128:
                    if a[p + 3] != 0:
                        print('FAIL gif frame %d pixel %d: opaque where the frame is transparent' % (i, p // 4))
                        sys.exit(1)
                    continue
                if a[p + 3] == 0:
                    print('FAIL gif frame %d pixel %d: transparent where the frame is not' % (i, p // 4))
                    sys.exit(1)
                e = max(abs(a[p + c] - r[p + c]) for c in range(3))
                worst = max(worst, e)
                total += sum(abs(a[p + c] - r[p + c]) for c in range(3))
                count += 3
        mean = total / count if count else 0.0
        mean_bound = float(sys.argv[7]) if len(sys.argv) > 7 else 255.0
        if worst > bound:
            print('FAIL gif: a channel is %d from the rendered frame, past the bound %d' % (worst, bound))
            sys.exit(1)
        if mean > mean_bound:
            print('FAIL gif: the mean channel error is %.2f, past the bound %.2f' % (mean, mean_bound))
            sys.exit(1)
        print('ok %s %d sequence frames%s' % (what, len(ref), '' if what == 'apng' else
              ', worst channel error %d, mean %.2f' % (worst, mean)))


if __name__ == '__main__':
    main()
