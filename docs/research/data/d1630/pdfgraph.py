#!/usr/bin/env python3
"""pdfgraph.py OLD.pdf NEW.pdf -- are two PDFs the same object graph, modulo
object numbers and file offsets? (D1630)

Each file is read with qpdf --json (v2, streams decoded where qpdf can,
--decode-level=generalized), walked from the trailer's /Root and /Info in a
fixed order (dictionary keys sorted, arrays in order), and every indirect object
is renamed by the order it is first reached. Then every reachable object is
compared after renaming: values, dictionaries, and stream data. The file /ID
(a hash of the file, which the object order changes) is set aside, and so is
any occurrence of its hex in a stream (XMP's document and instance ids).
Prints `same N objects` or the first differences; exit 1 on any.
"""
import base64, json, subprocess, sys


def load(path):
    r = subprocess.run(['qpdf', '--json=2', '--json-stream-data=inline', '--decode-level=generalized',
                        path], capture_output=True, text=True)
    if r.returncode not in (0, 3):
        raise SystemExit(f'qpdf failed on {path}: {r.stderr[:300]}')
    j = json.loads(r.stdout)
    objs = j['qpdf'][1]
    trailer = objs.get('trailer', {}).get('value', {})
    return objs, trailer


def ident(trailer):
    ids = trailer.get('/ID')
    out = []
    if isinstance(ids, list):
        for x in ids:
            if isinstance(x, str) and x.startswith('b:'):
                out.append(x[2:].lower())
    return out


def canon(path):
    objs, trailer = load(path)
    ids = ident(trailer)
    order, seen, queue = [], {}, []

    def ref(v):
        if isinstance(v, str) and v.endswith(' R') and v.count(' ') == 2:
            if v not in seen:
                seen[v] = len(seen)
                queue.append(v)
            return f'@{seen[v]}'
        return None

    def walk(v):
        r = ref(v)
        if r is not None:
            return r
        if isinstance(v, dict):
            return {k: walk(v[k]) for k in sorted(v)}
        if isinstance(v, list):
            return [walk(x) for x in v]
        return v

    roots = {k: walk(trailer[k]) for k in ('/Root', '/Info') if k in trailer}
    out = {}
    i = 0
    while i < len(queue):
        key = queue[i]; i += 1
        o = objs.get('obj:' + key)
        if o is None:
            out[seen[key]] = ('missing', None)
            continue
        if 'stream' in o:
            st = o['stream']
            d = dict(st.get('dict', {}))
            data = st.get('data')
            raw = base64.b64decode(data) if data is not None else b''
            filtered = 'filter' if any(k in d for k in ('/Filter',)) and data is not None else ''
            for x in ids:
                raw = raw.replace(x.encode(), b'<ID>').replace(x.upper().encode(), b'<ID>')
            d.pop('/Length', None)
            out[seen[key]] = ('stream', walk(d), raw)
        else:
            out[seen[key]] = ('value', walk(o.get('value')))
    return roots, out


def main():
    a_roots, a = canon(sys.argv[1])
    b_roots, b = canon(sys.argv[2])
    diffs = []
    if a_roots != b_roots:
        diffs.append(f'trailer roots differ: {a_roots} vs {b_roots}')
    if len(a) != len(b):
        diffs.append(f'{len(a)} reachable objects vs {len(b)}')
    for k in sorted(set(a) | set(b)):
        if a.get(k) != b.get(k):
            x, y = a.get(k), b.get(k)
            diffs.append(f'object @{k}: {str(x)[:160]} | {str(y)[:160]}')
            if len(diffs) > 6:
                break
    if diffs:
        print('DIFFER ' + '\n  '.join(diffs))
        sys.exit(1)
    print(f'same {len(a)} objects')


main()
