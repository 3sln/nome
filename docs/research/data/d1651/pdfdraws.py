#!/usr/bin/env python3
"""pdfdraws.py OLD.pdf NEW.pdf -- do two PDFs draw the same thing, modulo the
names their resources give XObjects? (D1651; D1630's pdfgraph.py, extended)

D1651 changed which names a page's `/Resources /XObject` holds (only the
page's pictures, one name per XObject) and so the names in its content
stream. This walks each file as pdfgraph.py does -- qpdf --json, decoded
streams, from /Root and /Info in sorted-key order, objects renamed by first
reach -- but takes every `/XObject` resource dictionary OUT of the walk and
resolves each `/Name Do` in a content stream (a page's /Contents through the
page's /Resources; a form, pattern or appearance stream through its own) to
the object it names, written `@k Do`. So two files are equal when every
content stream draws the same objects in the same order, whatever the names.
Unused XObjects (named by the old resources, drawn by nothing) fall out of
both walks. A `Do` whose name its resources do not define is MISSING (a page
a reader refuses) and fails. For NEW it also checks that no resource
dictionary gives one object two names, and counts names and draws.
Prints `same N objects, ...` or the first differences; exit 1 on any.
"""
import base64, json, re, subprocess, sys

DO = re.compile(rb'/([^\s/\[\]<>(){}%]+)(\s+)Do(?![^\s/\[\]<>(){}%])')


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
    stats = {'names': 0, 'draws': 0}

    def deref(v):
        if isref(v):
            o = objs.get('obj:' + v) or {}
            if 'value' in o:
                return o['value']
            return o.get('stream', {}).get('dict')
        return v

    def xobjects(res):
        res = deref(res)
        if not isinstance(res, dict):
            return {}
        x = deref(res.get('/XObject'))
        if not isinstance(x, dict):
            return {}
        if strict:
            refs = [v for v in x.values() if isref(v)]
            if len(refs) != len(set(refs)):
                problems.append('one XObject under two names in one resource dictionary')
            stats['names'] += len(x)
        return x

    def ref(v):
        if v not in seen:
            seen[v] = len(seen)
            queue.append(v)
        return f'@{seen[v]}'

    def walk(v, skip_x=False):
        if isref(v):
            return ref(v)
        if isinstance(v, dict):
            out = {}
            for k in sorted(v):
                if k == '/Resources':
                    out[k] = walk_res(v[k])
                elif skip_x and k == '/XObject':
                    continue
                else:
                    out[k] = walk(v[k])
            if '/Contents' in v and '/Resources' in v:
                names = xobjects(v['/Resources'])
                cs = v['/Contents']
                for c in (cs if isinstance(cs, list) else [cs]):
                    if isref(c):
                        owner[c] = names
            return out
        if isinstance(v, list):
            return [walk(x) for x in v]
        return v

    def walk_res(r):
        if isref(r):
            o = objs.get('obj:' + r) or {}
            return {'res': walk(o.get('value'), skip_x=True)}
        return walk(r, skip_x=True)

    def resolve(raw, names):
        def sub(m):
            n = '/' + m.group(1).decode('latin-1')
            if n not in names:
                problems.append(f'MISSING {n}')
                return b'MISSING' + m.group(0)
            stats['draws'] += 1
            return ref(names[n]).encode() + m.group(2) + b'Do'
        return DO.sub(sub, raw)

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
            wd = walk(d)
            if '/Resources' in d:
                raw = resolve(raw, xobjects(d['/Resources']))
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
            diffs.append(f'object @{k}: {str(a.get(k))[:200]} | {str(b.get(k))[:200]}')
            if len(diffs) > 6:
                break
    if diffs:
        print('DIFFER ' + '\n  '.join(diffs))
        sys.exit(1)
    print(f'same {len(a)} objects, {stats["names"]} names, {stats["draws"]} draws')


main()
