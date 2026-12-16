#!/usr/bin/env python3
"""pdfres.py OLD.pdf NEW.pdf -- do two PDFs draw the same thing, whatever their
resource dictionaries hold? (D1756; D1651's pdfdraws.py over every kind)

D1756 made each page's, form's and appearance stream's `/Resources` hold only
the names its content stream uses (ISO 32000-1 7.8.3), where every page and
form had named every alpha and mask state of the document and every face.
This walks each file as pdfdraws.py does -- qpdf --json, decoded streams, from
/Root and /Info in sorted-key order, objects renamed by first reach -- but
takes EVERY `/Resources` dictionary out of the walk and resolves each named
operand in a content stream through the stream's own resources (a page's
/Contents through its page's; a form, pattern or appearance stream through
its own): `/X gs` (ExtGState), `/X n Tf` (Font), `/X Do` (XObject), `/X scn`,
`/X SCN` (Pattern), `/X cs`, `/X CS` (ColorSpace; the device spaces and
/Pattern are not resources) -- each replaced by the canonical walk of what
the name resolves to. So two files are equal when every content stream uses
the same objects and states in the same order, whatever the names and the
dictionaries. A use whose name its resources lack is MISSING (a reader
refuses it) and fails. For NEW it also counts each dictionary's entries that
its stream never uses (UNUSED: D1756 says there are none) and reports them.
Prints `same N objects, U uses, E entries, X unused` or the differences;
exit 1 on any difference or missing name, 2 on unused entries in NEW.
"""
import base64, json, re, subprocess, sys

TOK = re.compile(rb'%[^\r\n]*|\((?:\\.|[^\\()])*\)|<<|>>|<[0-9A-Fa-f\s]*>|\[|\]|\{|\}|/[^\s/\[\]<>(){}%]*|[^\s/\[\]<>(){}%]+',
                 re.S)
CAT = {b'gs': '/ExtGState', b'Tf': '/Font', b'Do': '/XObject', b'scn': '/Pattern', b'SCN': '/Pattern',
       b'cs': '/ColorSpace', b'CS': '/ColorSpace', b'sh': '/Shading'}
DEVICE = {'/DeviceRGB', '/DeviceGray', '/DeviceCMYK', '/Pattern'}


def tokens(raw):
    """7.2 tokens; a literal string with nested parentheses is cut by hand."""
    i, n = 0, len(raw)
    while i < n:
        c = raw[i:i + 1]
        if c in b' \t\r\n\f\x00':
            i += 1
            continue
        if c == b'(':
            depth, j = 0, i
            while j < n:
                d = raw[j:j + 1]
                if d == b'\\':
                    j += 2
                    continue
                if d == b'(':
                    depth += 1
                elif d == b')':
                    depth -= 1
                j += 1
                if depth == 0:
                    break
            yield i, j, raw[i:j]
            i = j
            continue
        m = TOK.match(raw, i)
        if not m:
            yield i, i + 1, c
            i += 1
            continue
        yield i, m.end(), m.group(0)
        i = m.end()


def load(path):
    r = subprocess.run(['qpdf', '--json=2', '--json-stream-data=inline', '--decode-level=generalized',
                        path], capture_output=True, text=True)
    if r.returncode not in (0, 3):
        raise SystemExit(f'qpdf failed on {path}: {r.stderr[:300]}')
    j = json.loads(r.stdout)
    objs = j['qpdf'][1]
    trailer = objs.get('trailer', {}).get('value', {})
    return objs, trailer


def isref(v):
    return isinstance(v, str) and v.endswith(' R') and v.count(' ') == 2


def canon(path, strict):
    objs, trailer = load(path)
    ids = [x[2:].lower() for x in trailer.get('/ID', []) if isinstance(x, str) and x.startswith('b:')]
    seen, queue, owner, problems = {}, [], {}, []
    stats = {'uses': 0, 'entries': 0, 'unused': 0}

    def deref(v):
        if isref(v):
            o = objs.get('obj:' + v) or {}
            if 'value' in o:
                return o['value']
            return o.get('stream', {}).get('dict')
        return v

    def resources(res):
        res = deref(res)
        if not isinstance(res, dict):
            return {}
        out = {}
        for cat in set(CAT.values()):
            d = deref(res.get(cat))
            if isinstance(d, dict):
                out[cat] = d
        return out

    def ref(v):
        if v not in seen:
            seen[v] = len(seen)
            queue.append(v)
        return f'@{seen[v]}'

    def walk(v):
        if isref(v):
            return ref(v)
        if isinstance(v, dict):
            out = {}
            for k in sorted(v):
                if k == '/Resources':
                    continue
                out[k] = walk(v[k])
            if '/Contents' in v and '/Resources' in v:
                res = resources(v['/Resources'])
                cs = v['/Contents']
                for c in (cs if isinstance(cs, list) else [cs]):
                    if isref(c):
                        owner[c] = res
            return out
        if isinstance(v, list):
            return [walk(x) for x in v]
        return v

    def resolve(raw, res):
        used = set()
        out, last = [], 0
        names = []  # (start, end, name) operands since the last operator
        for s, e, t in tokens(raw):
            if t.startswith(b'/'):
                names.append((s, e, t.decode('latin-1')))
                continue
            if t[:1] in b'(<[]>{}%' or t[:1].isdigit() or t[:1] in b'+-.':
                continue
            cat = CAT.get(t)
            if cat and names:
                s0, e0, n = names[-1]
                if not (cat == '/ColorSpace' and n in DEVICE):
                    d = res.get(cat, {})
                    if n not in d:
                        problems.append(f'MISSING {cat} {n}')
                        rep = b'MISSING' + n.encode('latin-1')
                    else:
                        used.add((cat, n))
                        stats['uses'] += 1
                        rep = json.dumps(walk(d[n]), sort_keys=True).encode()
                    out.append(raw[last:s0])
                    out.append(rep)
                    last = e0
            names = []
        out.append(raw[last:])
        if strict:
            for cat, d in res.items():
                for n in d:
                    stats['entries'] += 1
                    if (cat, n) not in used:
                        stats['unused'] += 1
                        stats.setdefault('which', set()).add(f'{cat} {n}')
        return b''.join(out)

    roots = {k: walk(trailer[k]) for k in ('/Root', '/Info') if k in trailer}
    out, i = {}, 0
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
            for x in ids:
                raw = raw.replace(x.encode(), b'<ID>').replace(x.upper().encode(), b'<ID>')
            d.pop('/Length', None)
            d.pop('/Filter', None)
            d.pop('/DecodeParms', None)
            wd = walk(d)
            if '/Resources' in d:
                raw = resolve(raw, resources(d['/Resources']))
            elif key in owner:
                raw = resolve(raw, owner[key])
            out[seen[key]] = ('stream', wd, raw)
        else:
            out[seen[key]] = ('value', walk(o.get('value')))
    return roots, out, problems, stats


def main():
    a_roots, a, _, _ = canon(sys.argv[1], False)
    b_roots, b, problems, stats = canon(sys.argv[2], True)
    diffs = list(dict.fromkeys(problems))[:4]
    if a_roots != b_roots:
        diffs.append(f'trailer roots differ: {str(a_roots)[:200]} vs {str(b_roots)[:200]}')
    if len(a) != len(b):
        diffs.append(f'{len(a)} reachable objects vs {len(b)}')
    for k in sorted(set(a) | set(b)):
        if a.get(k) != b.get(k):
            diffs.append(f'object @{k}: {str(a.get(k))[:300]} | {str(b.get(k))[:300]}')
            if len(diffs) > 6:
                break
    if diffs:
        print('DIFFER ' + '\n  '.join(diffs))
        sys.exit(1)
    which = ' '.join(sorted(stats.get('which', ())))[:200]
    print(f'same {len(a)} objects, {stats["uses"]} uses, {stats["entries"]} entries, {stats["unused"]} unused {which}'.rstrip())
    sys.exit(2 if stats['unused'] else 0)


main()
