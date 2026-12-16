import re, sys
# coldrw.py FILE...: rewrite direct model reads/writes of cold fields into
# td-cold-get / td-cold-put. Prints what it could not classify.
COLD = ['bm-inline-pct', 'bm-edge-pct', 'bm-bound-pct', 'bm-block-pct', 'bm-block-bound-pct',
        'bm-inline-pct-add', 'bm-block-pct-add', 'bm-flex-grow', 'bm-flex-shrink', 'bm-flex-basis',
        'bm-align-self', 'bm-flex-dir', 'bm-col-gap', 'bm-flex-line', 'bm-flex-wrap', 'bm-cross-gap',
        'bm-align-content', 'bm-basis-pct', 'bm-justify-self', 'bm-shrunk', 'bm-grid-flow', 'bm-float',
        'bm-anchor-line', 'bm-anchor-before', 'bm-mc-width', 'bm-mc-count', 'bm-mc-gap', 'bm-mc-fill',
        'ar-cell-rw', 'ar-cell-rh', 'ar-cell-flags', 'ar-cell-ni', 'ar-cell-nb']
COLDRE = re.compile(r'\((%s)\)' % '|'.join(re.escape(c) for c in COLD))


def scan(s, i):
    """End index (exclusive) of the form starting at s[i] == '('."""
    depth = 0
    j = i
    n = len(s)
    while j < n:
        c = s[j]
        if c == '"':
            j += 1
            while s[j] != '"':
                if s[j] == '\\':
                    j += 1
                j += 1
        elif c == ';':
            while j < n and s[j] != '\n':
                j += 1
            continue
        elif c == '(':
            depth += 1
        elif c == ')':
            depth -= 1
            if depth == 0:
                return j + 1
        j += 1
    raise ValueError('unbalanced at %d' % i)


def items(form):
    """Top-level items of a form string '(a b (c) ...)' as (start, end) in form."""
    out = []
    j = 1
    n = len(form) - 1
    while j < n:
        c = form[j]
        if c.isspace():
            j += 1
            continue
        if c == '(':
            e = scan(form, j)
        elif c == '"':
            e = j + 1
            while form[e] != '"':
                if form[e] == '\\':
                    e += 1
                e += 1
            e += 1
        elif c == ';':
            while form[j] != '\n':
                j += 1
            continue
        else:
            e = j
            while e < n and not form[e].isspace() and form[e] not in '()':
                e += 1
        out.append((j, e))
        j = e
    return out


def is_cold(expr):
    expr = expr.strip()
    if COLDRE.fullmatch(expr):
        return True
    if expr.startswith('(+ '):
        it = items(expr)
        parts = [expr[a:b] for a, b in it]
        if len(parts) == 3 and parts[0] == '+' and COLDRE.fullmatch(parts[1].strip()):
            return True
    return False


def split_addr(addr):
    """addr = (+ ROW FIELD) with a cold FIELD -> (ROW, FIELD) or None."""
    addr = addr.strip()
    if not addr.startswith('(+ '):
        return None
    it = items(addr)
    parts = [addr[a:b] for a, b in it]
    if len(parts) != 3 or parts[0] != '+':
        return None
    a, b = parts[1], parts[2]
    if is_cold(b) and not COLDRE.search(a):
        return a, b
    if is_cold(a) and not COLDRE.search(b):
        return b, a
    # (+ (+ ROW (bm-cold)) k)
    if a.startswith('(+ ') and not COLDRE.search(b):
        r = split_addr(a)
        if r:
            return r[0], '(+ %s %s)' % (r[1], b)
    return None


def rewrite(s, fname):
    out = []
    i = 0
    miss = []
    pat = re.compile(r'\((cells-at|cells-set) ')
    while True:
        m = pat.search(s, i)
        if not m:
            out.append(s[i:])
            break
        st = m.start()
        e = scan(s, st)
        form = s[st:e]
        if not COLDRE.search(form):
            out.append(s[i:e])
            i = e
            continue
        it = items(form)
        parts = [form[a:b] for a, b in it]
        # rewrite inner forms first (a value may itself hold a cold read)
        inner = [rewrite(p, fname)[0] if p.startswith('(') else p for p in parts]
        op = parts[0]
        r = split_addr(parts[2]) if len(parts) >= 3 else None
        if r is None:
            if COLDRE.search(parts[2] if len(parts) > 2 else ''):
                line = s.count('\n', 0, st) + 1
                miss.append('%s:%d: %s' % (fname, line, form[:160].replace('\n', ' ')))
            out.append(s[i:st])
            # keep the form but with its inner forms rewritten
            rebuilt = '(' + ' '.join(inner) + ')' if inner != parts else form
            out.append(rebuilt if inner != parts else form)
            i = e
            continue
        row, field = r
        row = rewrite(row, fname)[0] if row.startswith('(') else row
        out.append(s[i:st])
        if op == 'cells-at':
            out.append('(td-cold-get %s %s %s)' % (inner[1], row, field))
        else:
            out.append('(td-cold-put %s %s %s %s)' % (inner[1], row, field, inner[3]))
        i = e
    return ''.join(out), miss


allmiss = []
for f in sys.argv[1:]:
    s = open(f).read()
    t, miss = rewrite(s, f)
    allmiss += miss
    if t != s:
        open(f, 'w').write(t)
        print('rewrote', f, s.count('(cells-') - t.count('(cells-'))
for m in allmiss:
    print('MISS', m)
