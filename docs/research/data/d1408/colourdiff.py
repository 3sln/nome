#!/usr/bin/env python3
"""D1408: compare a before PDF (bytes over 256) with an after PDF (over 255).

Every object is compared token by token, streams decompressed (Flate). The
operands of colour operators (rg RG g G k K sc scn SC SCN), /ca and /CA values,
/C0 /C1 shading-function arrays and the `r g b rg` inside a /DA string are
normalised to the byte they mean: after-side round(v*255); before-side
round(v*256) when v is a whole number of 256ths (pd-channel, /ca), else
round(v*255) (gradient stops were already over 255). /Length values,
the xref table and startxref are ignored. Anything else that differs is
printed. Exit 0 iff no difference remains.
"""
import re, sys, zlib

NUM = re.compile(rb'^[+-]?(\d+\.?\d*|\.\d+)$')
TOK = re.compile(rb'\s*(<<|>>|\[|\]|<[0-9A-Fa-f\s]*>|\((?:\\.|[^\\)])*\)|/[^\s/\[\]<>()]*|[^\s/\[\]<>()]+)', re.S)
COLOUR_OPS = {b'rg', b'RG', b'g', b'G', b'k', b'K', b'sc', b'scn', b'SC', b'SCN'}


def tokens(data):
    out, at = [], 0
    while at < len(data):
        m = TOK.match(data, at)
        if not m or m.end() == at:
            out.append(data[at:at+1]); at += 1; continue
        out.append(m.group(1)); at = m.end()
    return out


def byte_of(tok, side):
    v = float(tok)
    if side == 'before':
        s = v * 256
        if abs(s - round(s)) < 1e-9:
            return ('c', min(255, int(round(s))))
    return ('c', int(round(v * 255)))


def normalise(toks, side):
    toks = list(toks)
    out = []
    i = 0
    # first pass: mark numeric operands that precede a colour operator
    mark = [False] * len(toks)
    for j, t in enumerate(toks):
        if t in COLOUR_OPS:
            k = j - 1
            while k >= 0 and NUM.match(toks[k]) and j - k <= 4:
                mark[k] = True; k -= 1
        if t in (b'/ca', b'/CA') and j + 1 < len(toks) and NUM.match(toks[j+1]):
            mark[j+1] = True
        if t in (b'/C0', b'/C1') and j + 1 < len(toks) and toks[j+1] == b'[':
            k = j + 2
            while k < len(toks) and toks[k] != b']':
                if NUM.match(toks[k]): mark[k] = True
                k += 1
        if t == b'/Length' and j + 1 < len(toks) and NUM.match(toks[j+1]):
            toks[j+1] = b'<len>'
    for j, t in enumerate(toks):
        if mark[j]:
            out.append(byte_of(t, side))
        elif t.startswith(b'(') and t.endswith(b'rg)'):
            inner = tokens(t[1:-1])
            out.append(('s', tuple(normalise(inner, side))))
        else:
            out.append(t)
    return out


def objects(pdf):
    objs = {}
    for m in re.finditer(rb'(\d+) (\d+) obj\b(.*?)endobj', pdf, re.S):
        body = m.group(3)
        sm = re.search(rb'stream\r?\n(.*)\r?\nendstream', body, re.S)
        if sm:
            head = body[:sm.start()]
            raw = sm.group(1)
            if b'/FlateDecode' in head:
                try:
                    raw = zlib.decompress(raw)
                except Exception:
                    pass
            objs[int(m.group(1))] = (head, raw)
        else:
            objs[int(m.group(1))] = (body, None)
    return objs


def textish(b):
    if not b: return True
    return sum(1 for c in b[:4096] if c < 9 or (13 < c < 32) or c > 126) < len(b[:4096]) // 50 + 1


def same(ra, rb):
    """Token lists equal once colour operands are read as the bytes they mean.
    A token that is textually the same on both sides is the same (a 16.16 mask
    alpha D1408 did not touch can look like a byte over 256)."""
    na, nb = normalise(ra, 'before'), normalise(rb, 'after')
    if len(ra) != len(rb) or len(na) != len(nb):
        return na == nb, na, nb
    na = [x if x == y else p for x, y, p in zip(ra, rb, na)]
    nb = [y if x == y else q for x, y, q in zip(ra, rb, nb)]
    return na == nb, na, nb


def compare(a, b):
    oa, ob = objects(a), objects(b)
    diffs = []
    if set(oa) != set(ob):
        diffs.append(('object set', sorted(set(oa) ^ set(ob))[:10]))
    for n in sorted(set(oa) & set(ob)):
        (ha, sa), (hb, sb) = oa[n], ob[n]
        if not same(tokens(ha), tokens(hb))[0]:
            diffs.append((n, 'dict', ha[:200], hb[:200]))
        if (sa is None) != (sb is None):
            diffs.append((n, 'stream presence')); continue
        if sa is None or sa == sb:
            continue
        if textish(sa) and textish(sb):
            ok, ta, tb = same(tokens(sa), tokens(sb))
            if not ok:
                k = next((i for i, (x, y) in enumerate(zip(ta, tb)) if x != y), min(len(ta), len(tb)))
                diffs.append((n, 'stream', ta[max(0, k-6):k+6], tb[max(0, k-6):k+6]))
        else:
            diffs.append((n, 'binary stream differs', len(sa), len(sb)))
    # trailer (outside objects), minus xref/startxref
    def tail(p):
        t = p[p.rfind(b'trailer'):] if b'trailer' in p else b''
        t = re.sub(rb'startxref\s+\d+', b'', t)
        return t
    if tail(a) != tail(b):
        diffs.append(('trailer', tail(a)[:200], tail(b)[:200]))
    return diffs


if __name__ == '__main__':
    d = compare(open(sys.argv[1], 'rb').read(), open(sys.argv[2], 'rb').read())
    for x in d[:20]:
        print(x)
    sys.exit(1 if d else 0)
