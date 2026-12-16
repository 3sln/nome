#!/usr/bin/env python3
"""bench/stress/measureflexgrid.py -- generated flex and grid containers for the BG2d measure pass (D1732, D1733).

    measureflexgrid.py SEED COUNT OUT.html

COUNT containers from SEED, each a flex or a grid container. FLEX: row and
column directions (and their reverses), `nowrap`/`wrap`/`wrap-reverse`,
a definite height or `max-height` now and then (a column's freeze loop),
`inline-flex`, floats and absolute boxes (shrink-to-fit), items with
`flex` factors and bases (lengths, percentages, `auto`, `content`),
`min-`/`max-height` and widths, margins, padding and borders, `order`, gaps,
nested flex and grid containers. GRID: column and row templates of lengths,
`auto`, `min-content`, `max-content`, `fr`, `minmax()`, `fit-content()`,
percentages and `repeat(auto-fill, ...)`, implicit tracks, `grid-auto-flow`
row, column and `dense`, items spanning columns and rows (some past the
explicit grid), placed and auto-placed, percentage widths, `order`, a
definite height or none, `min-`/`max-height`, gaps, row subgrids and nested
containers, and 2 to 160 items, so some containers cross pages. Under the BG
oracle (`rn-bg-oracle` 1) a column line's main sizes, a flex container's
shrink-to-fit widths, a grid's column tracks and its rows are each solved
from the measured summary and again from every item
(`bl-col-line-oracle`, `in-fill-flex`, `rd-grid-cols-oracle`,
`bl-grid-rows-oracle`).
"""
import random, sys

WORDS = ('alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu '
         'supercalifragilistic antidisestablishment x y z').split()


def text(rng, lo=1, hi=12):
    return ' '.join(rng.choice(WORDS) for _ in range(rng.randint(lo, hi)))


def length(rng, opts):
    return rng.choice(opts)


def flex_item(rng, depth, column):
    st = []
    r = rng.random()
    if r < 0.5:
        st.append('flex: %s %s %s' % (rng.choice(['0', '1', '2', '0.5', '0.25', '3']),
                                      rng.choice(['0', '1', '2', '0.5']),
                                      rng.choice(['auto', '0', '40px', '120px', '30%', 'content'])))
    elif r < 0.7:
        st.append('flex-grow: %s' % rng.choice(['1', '2', '0.3']))
    if rng.random() < 0.3:
        st.append('%s: %dpx' % (rng.choice(['min-height', 'min-width']), rng.randint(10, 160)))
    if rng.random() < 0.3:
        st.append('%s: %dpx' % (rng.choice(['max-height', 'max-width']), rng.randint(20, 220)))
    if rng.random() < 0.3:
        st.append('%s: %s' % (rng.choice(['height', 'width']), rng.choice(['50px', '25%', '140px', 'auto'])))
    if rng.random() < 0.5:
        st.append('margin: %dpx %dpx' % (rng.randint(-4, 12), rng.randint(0, 10)))
    if rng.random() < 0.5:
        st.append('padding: %dpx' % rng.randint(0, 9))
    if rng.random() < 0.4:
        st.append('border: %dpx solid #789' % rng.randint(1, 4))
    if rng.random() < 0.2:
        st.append('order: %d' % rng.randint(-2, 3))
    if rng.random() < 0.1:
        st.append('overflow: hidden')
    body = text(rng, 1, 30)
    if depth < 2 and rng.random() < 0.12:
        body = container(rng, depth + 1, small=True)
    return '<div style="%s">%s</div>' % ('; '.join(st), body)


def flex(rng, depth, small):
    st = ['display: %s' % ('inline-flex' if rng.random() < 0.15 else 'flex')]
    d = rng.choice(['row', 'column', 'column', 'row-reverse', 'column-reverse'])
    st.append('flex-direction: %s' % d)
    st.append('flex-wrap: %s' % rng.choice(['nowrap', 'nowrap', 'wrap', 'wrap-reverse']))
    if rng.random() < 0.5:
        st.append('height: %s' % rng.choice(['200px', '400px', '900px', '60px']))
    elif rng.random() < 0.3:
        st.append('max-height: %dpx' % rng.randint(100, 700))
    if rng.random() < 0.3:
        st.append('width: %s' % rng.choice(['300px', '60%', 'auto', 'max-content', 'min-content', 'fit-content']))
    if rng.random() < 0.15:
        st.append('float: %s' % rng.choice(['left', 'right']))
    if rng.random() < 0.4:
        st.append('gap: %dpx %dpx' % (rng.randint(0, 12), rng.randint(0, 12)))
    if rng.random() < 0.3:
        st.append('align-items: %s' % rng.choice(['stretch', 'flex-start', 'center', 'baseline']))
    st.append('border: 1px solid #555')
    n = rng.randint(2, 8 if small else 120)
    return '<div style="%s">%s</div>' % ('; '.join(st), ''.join(flex_item(rng, depth, 'column' in d) for _ in range(n)))


def track(rng):
    return rng.choice(['80px', 'auto', 'min-content', 'max-content', '1fr', '2fr', '0.5fr',
                       'minmax(60px, 1fr)', 'minmax(min-content, 200px)', 'minmax(0, auto)',
                       'fit-content(120px)', '20%', 'minmax(auto, max-content)', 'minmax(40px, 3fr)'])


def grid(rng, depth, small):
    st = ['display: %s' % ('inline-grid' if rng.random() < 0.15 else 'grid')]
    nc = rng.randint(1, 6)
    if rng.random() < 0.15:
        st.append('grid-template-columns: repeat(auto-fill, minmax(%dpx, 1fr))' % rng.randint(40, 160))
    else:
        st.append('grid-template-columns: %s' % ' '.join(track(rng) for _ in range(nc)))
    if rng.random() < 0.6:
        st.append('grid-template-rows: %s' % ' '.join(track(rng) for _ in range(rng.randint(1, 5))))
    if rng.random() < 0.4:
        st.append('grid-auto-rows: %s' % track(rng))
    if rng.random() < 0.2:
        st.append('grid-auto-columns: %s' % track(rng))
    st.append('grid-auto-flow: %s' % rng.choice(['row', 'row', 'column', 'row dense', 'dense']))
    if rng.random() < 0.4:
        st.append('height: %s' % rng.choice(['300px', '700px', '1200px', '80px']))
    elif rng.random() < 0.3:
        st.append('%s: %dpx' % (rng.choice(['min-height', 'max-height']), rng.randint(100, 900)))
    if rng.random() < 0.2:
        st.append('width: %s' % rng.choice(['400px', '70%', 'max-content', 'min-content']))
    if rng.random() < 0.1:
        st.append('float: left')
    if rng.random() < 0.5:
        st.append('gap: %dpx %dpx' % (rng.randint(0, 14), rng.randint(0, 14)))
    if rng.random() < 0.3:
        st.append('justify-content: %s' % rng.choice(['normal', 'start', 'center', 'space-between']))
    if rng.random() < 0.3:
        st.append('align-content: %s' % rng.choice(['normal', 'start', 'end', 'stretch']))
    st.append('border: 1px solid #555')
    n = rng.randint(2, 10 if small else 160)
    items = []
    for _ in range(n):
        s = []
        if rng.random() < 0.3:
            s.append('grid-column: span %d' % rng.randint(2, nc + 2))
        elif rng.random() < 0.15:
            a = rng.randint(1, nc + 1)
            s.append('grid-column: %d / %d' % (a, a + rng.randint(1, 3)))
        if rng.random() < 0.25:
            s.append('grid-row: span %d' % rng.randint(2, 4))
        elif rng.random() < 0.1:
            a = rng.randint(1, 6)
            s.append('grid-row: %d / span %d' % (a, rng.randint(1, 3)))
        if rng.random() < 0.15:
            s.append('width: %s' % rng.choice(['50%', '120px', '100%']))
        if rng.random() < 0.15:
            s.append('height: %s' % rng.choice(['40px', '160px', '30%']))
        if rng.random() < 0.15:
            s.append('min-height: %dpx' % rng.randint(10, 120))
        if rng.random() < 0.3:
            s.append('margin: %dpx' % rng.randint(0, 8))
        if rng.random() < 0.3:
            s.append('padding: %dpx' % rng.randint(0, 8))
        if rng.random() < 0.15:
            s.append('order: %d' % rng.randint(-2, 3))
        if rng.random() < 0.15:
            s.append('align-self: %s' % rng.choice(['start', 'center', 'end', 'stretch']))
        body = text(rng, 1, 40)
        if depth < 2 and rng.random() < 0.1:
            body = container(rng, depth + 1, small=True)
        elif rng.random() < 0.05:
            s.append('display: grid; grid-template-rows: subgrid; grid-row: span 2')
            body = ''.join('<div>%s</div>' % text(rng, 1, 8) for _ in range(2))
        items.append('<div style="%s; background: #eef">%s</div>' % ('; '.join(s), body))
    return '<div style="%s">%s</div>' % ('; '.join(st), ''.join(items))


def container(rng, depth=0, small=False):
    return flex(rng, depth, small) if rng.random() < 0.5 else grid(rng, depth, small)


def main():
    seed, count, out = int(sys.argv[1]), int(sys.argv[2]), sys.argv[3]
    rng = random.Random(seed)
    parts = ['<!doctype html><html><head><style>@page { size: 420px 560px; margin: 20px } '
             'body { font: 11px/1.3 sans-serif }</style></head><body>']
    for k in range(count):
        parts.append('<h3>%d</h3>' % k)
        if rng.random() < 0.08:
            parts.append('<div style="position: relative; height: 200px">'
                         '<div style="position: absolute; top: 0; left: 0">%s</div></div>' % container(rng, 1, True))
        else:
            parts.append(container(rng))
    parts.append('</body></html>')
    with open(out, 'w') as f:
        f.write('\n'.join(parts))


if __name__ == '__main__':
    main()
