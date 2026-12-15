#!/usr/bin/env python3
"""bench/stress/measuretables.py -- generated tables for the BG2d measure pass (D1723).

    measuretables.py SEED COUNT OUT.html

COUNT tables from SEED: automatic and fixed layout (every fifth), one to
seven columns, column elements with no width, a length or a percentage (and
a column group with a width), cells spanning several columns -- some more
than the table has -- and rows, cell lengths, percentages, `min-width`,
padding and `nowrap`, captions with a `min-width`, a table `width` (length
or percentage), separated spacing or collapsed borders, a nested table now
and then, and 3 to 120 rows, so some tables cross pages. Under the BG oracle
(`rn-bg-oracle` 1) every table's columns are solved from the measured
summary and again from every cell at once (`tl-measure-oracle`).
"""
import random, sys

def table(rng, k):
    n = rng.randint(1, 7)
    parts = []
    style = []
    layout = 'fixed' if k % 5 == 4 else 'auto'
    style.append('table-layout: %s' % layout)
    if rng.random() < 0.4: style.append('width: %s' % rng.choice(['300px', '80%', '100%', '450px']))
    if rng.random() < 0.3: style.append('border-collapse: collapse')
    else: style.append('border-spacing: %dpx' % rng.randint(0, 6))
    parts.append('<table style="%s; border: 1px solid #555">' % '; '.join(style))
    if rng.random() < 0.4:
        parts.append('<caption style="min-width: %dpx">%s</caption>' % (rng.choice([0, 200, 520]), 'Caption ' * rng.randint(1, 6)))
    if rng.random() < 0.6:
        parts.append('<colgroup%s>' % (' style="width: 60px"' if rng.random() < 0.2 else ''))
        for c in range(n):
            r = rng.random()
            w = '' if r < 0.4 else (' style="width: %dpx"' % rng.randint(20, 140) if r < 0.75 else ' style="width: %d%%"' % rng.randint(5, 40))
            parts.append('<col%s>' % w)
        parts.append('</colgroup>')
    rows = rng.choice([3, 8, 20, 120])
    words = 'alpha beta gamma delta epsilon zeta eta theta iota kappa lambda supercalifragilistic'.split()
    pending = [0] * n
    for r in range(rows):
        parts.append('<tr>')
        c = 0
        while c < n:
            if pending[c] > 0:
                pending[c] -= 1; c += 1; continue
            span = 1
            if rng.random() < 0.2: span = rng.randint(2, n + 1)
            rs = 1
            if rng.random() < 0.08: rs = rng.randint(2, 3)
            attrs = ''
            if span > 1: attrs += ' colspan="%d"' % span
            if rs > 1: attrs += ' rowspan="%d"' % rs
            st = []
            x = rng.random()
            if x < 0.15: st.append('width: %dpx' % rng.randint(10, 160))
            elif x < 0.28: st.append('width: %d%%' % rng.randint(5, 60))
            if rng.random() < 0.12: st.append('min-width: %dpx' % rng.randint(30, 200))
            if rng.random() < 0.1: st.append('padding: %dpx' % rng.randint(0, 12))
            if rng.random() < 0.05: st.append('white-space: nowrap')
            if st: attrs += ' style="%s"' % '; '.join(st)
            text = ' '.join(rng.choice(words) for _ in range(rng.randint(0, 9)))
            if rng.random() < 0.03:
                text = '<table style="border-spacing: 1px"><tr><td>in</td><td colspan="2">%s</td></tr><tr><td>a</td><td>b</td><td>c</td></tr></table>' % text
            parts.append('<td%s>%s</td>' % (attrs, text))
            for j in range(c, min(n, c + span)):
                if rs > 1: pending[j] = max(pending[j], rs - 1)
            c += span
        parts.append('</tr>')
    parts.append('</table>')
    return ''.join(parts)

def main():
    seed = int(sys.argv[1]); count = int(sys.argv[2]); out = sys.argv[3]
    rng = random.Random(seed)
    body = []
    for k in range(count):
        body.append('<h3>Table %d</h3>' % k)
        body.append(table(rng, k))
    with open(out, 'w') as f:
        f.write('<!doctype html><style>@page { size: 420px 500px; margin: 20px } body { font: 9px/1.2 sans-serif } td { border: 1px solid #aaa }</style>%s' % ''.join(body))

main()
