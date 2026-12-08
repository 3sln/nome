#!/usr/bin/env python3
"""D1508: every content stream nome writes saves and restores in balance.

ISO 32000-1 8.4.2: `q` and `Q` "shall occur in balanced pairs" within a
content stream (a page's /Contents taken together, a form XObject, a tiling
pattern, a Type 3 glyph); 9.4 / Figure 9: neither is allowed inside a text
object (BT ... ET), and BT/ET do not nest. A stream with a `Q` past its
depth makes Poppler print "Restoring state when no valid states to pop" and
is the kind of fault a PDF/A validator or a printer's RIP may refuse; D1508
found nome writing one.

    kin/scripts/qbalance.py FILE.pdf...     one line per fault, exit 1 on any

Used as a library by `kin/scripts/overflow-inventory` (every after-arm PDF of
the inventory) and `kin/scripts/conformsweep` (every file it validates):
`faults(pdf_bytes)` returns a list of strings, empty when the file is sound.

The streams are read through `qpdf --json` (decoded), so the checker needs
qpdf on PATH; which streams are content follows the object graph: every
page's /Contents, every stream whose /Subtype is /Form (XObjects and
annotation appearances), every /PatternType 1 pattern and every /CharProcs
entry. A page's /Contents array is one stream for the count (8.4.2 allows a
pair to cross the array's parts).
"""
import base64, json, subprocess, sys, tempfile, os

WS = b' \t\r\n\f\0'
DELIM = b'()<>[]{}/%'


def ops(data):
    """The operator tokens of a content stream, in order (operands skipped)."""
    i, n = 0, len(data)
    while i < n:
        c = data[i]
        if c in WS:
            i += 1
        elif c == 0x25:  # % comment
            while i < n and data[i] not in b'\r\n':
                i += 1
        elif c == 0x28:  # ( literal string, nested, with escapes
            depth, i = 1, i + 1
            while i < n and depth:
                d = data[i]
                if d == 0x5c:
                    i += 2
                    continue
                depth += (d == 0x28) - (d == 0x29)
                i += 1
        elif c == 0x3c:  # < hex string or << dictionary
            if i + 1 < n and data[i + 1] == 0x3c:
                i += 2
            else:
                j = data.find(b'>', i)
                i = n if j < 0 else j + 1
        elif c in b'>[]{}':
            i += 1
        elif c == 0x2f:  # /Name
            i += 1
            while i < n and data[i] not in WS and data[i] not in DELIM:
                i += 1
        else:
            j = i
            while j < n and data[j] not in WS and data[j] not in DELIM:
                j += 1
            tok = data[i:j]
            i = max(j, i + 1)
            if not tok or tok[0] in b'+-.0123456789':
                continue
            if tok in (b'true', b'false', b'null'):
                continue
            yield tok
            if tok == b'ID':  # inline image data up to EI
                k = data.find(b'EI', i)
                while k >= 0 and not ((k + 2 >= n or data[k + 2] in WS) and data[k - 1] in WS):
                    k = data.find(b'EI', k + 1)
                i = n if k < 0 else k + 2
                yield b'EI'


def balance(data):
    """Faults of one content stream: a Q with nothing saved, a q or Q in a
    text object, a nested BT, an ET with no BT, and what is open at the end."""
    out, depth, text = [], 0, False
    for k, op in enumerate(ops(data)):
        if op == b'q':
            if text:
                out.append('q inside BT (operator %d)' % k)
            depth += 1
        elif op == b'Q':
            if text:
                out.append('Q inside BT (operator %d)' % k)
            if depth == 0:
                out.append('Q with no saved state (operator %d)' % k)
            else:
                depth -= 1
        elif op == b'BT':
            if text:
                out.append('BT inside BT (operator %d)' % k)
            text = True
        elif op == b'ET':
            if not text:
                out.append('ET with no BT (operator %d)' % k)
            text = False
    if text:
        out.append('BT not closed at the end')
    if depth:
        out.append('%d q not restored at the end' % depth)
    return out


def faults(pdf):
    """Every fault of every content stream in the PDF `pdf` (bytes)."""
    with tempfile.NamedTemporaryFile(suffix='.pdf', delete=False) as f:
        f.write(pdf)
        path = f.name
    try:
        doc = json.loads(subprocess.run(
            ['qpdf', '--json=2', '--json-stream-data=inline', '--decode-level=generalized', path],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE).stdout)
    finally:
        os.unlink(path)
    objs = doc['qpdf'][1]

    def get(ref):
        return objs.get('obj:' + ref) if isinstance(ref, str) and ref.endswith(' R') else None

    def data(ref):
        o = get(ref)
        if not o or 'stream' not in o:
            return None
        d = o['stream'].get('data')
        return None if d is None else base64.b64decode(d)

    streams = {}  # name -> bytes
    for page in doc.get('pages', []):
        parts = [data(r) for r in page.get('contents', [])]
        if any(p is None for p in parts):
            continue
        streams['page %d /Contents' % (page['pageposfrom1'])] = b'\n'.join(parts)
    for key, o in objs.items():
        if not key.startswith('obj:') or 'stream' not in o:
            continue
        d = o['stream'].get('dict', {})
        ref = key[4:]
        if d.get('/Subtype') == '/Form' or d.get('/PatternType') == 1:
            b = data(ref)
            if b is not None:
                streams['%s (%s)' % (ref, '/Form' if d.get('/Subtype') == '/Form' else 'pattern')] = b
    for key, o in objs.items():
        v = o.get('value') if isinstance(o, dict) else None
        if isinstance(v, dict) and isinstance(v.get('/CharProcs'), (dict, str)):
            cp = v['/CharProcs']
            cp = get(cp).get('value', {}) if isinstance(cp, str) and get(cp) else cp
            for name, r in (cp.items() if isinstance(cp, dict) else []):
                b = data(r)
                if b is not None:
                    streams['%s glyph %s' % (key[4:], name)] = b
    out = []
    for name, b in streams.items():
        for f in balance(b):
            out.append('%s: %s' % (name, f))
    return out


if __name__ == '__main__':
    bad = 0
    for path in sys.argv[1:]:
        with open(path, 'rb') as f:
            fs = faults(f.read())
        for f in fs:
            print('FAIL %s: %s' % (path, f))
        bad += bool(fs)
    print('%d of %d files balanced' % (len(sys.argv) - 1 - bad, len(sys.argv) - 1))
    sys.exit(1 if bad else 0)
