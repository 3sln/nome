#!/usr/bin/env python3
"""bench/stress/bgpages.py -- documents for the page-incremental post-loop passes (BG1b, D1637).

Each kind exercises one pass that runs after the projection loop and carries
state from page to page, with the cases that reach BACK to an earlier page:

  abs       absolute boxes in a `position: relative` section many pages long,
            pinned to its top or bottom (they paint on the section's first or
            last page, wherever they stand in the source), and boxes of the
            initial containing block late in the source (they paint on page 1);
  fixed     a fixed header and footer with insets (no static position), and a
            fixed box late in the source with `top: auto` (its static
            position is decided where it stands, and it paints on every page);
  running   a running header element per section (`position: running()`,
            `element()` with first/start/last/first-except), and `string-set`
            on headings, some inside floats pushed to the next page so the
            assignments fall back out of page order;
  table     long tables with a repeated `thead`/`tfoot` and captions;
  mixed     all of the above in one document.

    bgpages.py --kind K [--pages P] [--seed S] [-o out.html]

Same arguments, same bytes (one seeded PRNG, no clock). `--pages` is
approximate: about 40 lines of text a page.
"""
import argparse
import random
import sys

WORDS = ('ledger account balance quarter forecast budget variance revenue expense margin capital reserve '
         'liability asset accrual deferral audit statement entity holding subsidiary dividend interest '
         'principal tax provision impairment goodwill amortisation depreciation lease payable receivable').split()

STYLE = """
@page { size: A5; margin: 22mm 16mm;
  @top-left { content: element(head, first); font-size: 8pt; }
  @top-center { content: string(section, first-except); font-size: 8pt; }
  @top-right { content: string(section, last); font-size: 8pt; }
  @bottom-left { content: string(section, start); font-size: 8pt; }
  @bottom-right { content: "Page " counter(page) " of " counter(pages); font-size: 8pt; } }
body { font: 10pt/1.35 serif; margin: 0; }
h2 { string-set: section content(); font-size: 13pt; margin: 14pt 0 6pt; }
.head { position: running(head); }
.rel { position: relative; border-left: 2pt solid #888; padding-left: 6pt; }
.pin-top { position: absolute; top: 0; right: 0; width: 30mm; background: #eef; font-size: 8pt; }
.pin-bottom { position: absolute; bottom: 0; right: 0; width: 30mm; background: #fee; font-size: 8pt; }
.icb { position: absolute; top: 4mm; left: 4mm; width: 40mm; font-size: 8pt; background: #efe; }
.fx-head { position: fixed; top: -14mm; left: 0; right: 0; font-size: 7pt; text-align: center; }
.fx-foot { position: fixed; bottom: -14mm; left: 0; font-size: 7pt; }
.fx-auto { position: fixed; right: 0; width: 25mm; font-size: 7pt; background: #ffe; }
.fl { float: right; width: 45%; font-size: 8pt; border: 1pt solid #ccc; }
.fl h2 { font-size: 9pt; margin: 0; }
table { border-collapse: collapse; width: 100%; margin: 8pt 0; font-size: 8pt; }
th, td { border: 0.5pt solid #999; padding: 1pt 3pt; }
td.n { text-align: right; font-variant-numeric: tabular-nums; }
"""


def para(rng, words):
    return '<p>' + ' '.join(rng.choice(WORDS) for _ in range(words)).capitalize() + '.</p>'


def text(rng, lines):
    out = []
    while lines > 0:
        n = rng.randint(3, 8)
        out.append(para(rng, n * 11))
        lines -= n
    return '\n'.join(out)


def section_abs(rng, i, pages):
    body = [f'<h2>Section {i}: positioned</h2>', '<div class="rel">',
            f'<div class="pin-top">top of section {i}</div>', text(rng, 40 * pages),
            f'<div class="pin-top" style="top: 12mm">late, top of section {i}</div>',
            f'<div class="pin-bottom">late, bottom of section {i}</div>', '</div>',
            text(rng, 20), f'<div class="icb">initial containing block, section {i}</div>']
    return '\n'.join(body)


def section_fixed(rng, i, pages, first):
    body = [f'<h2>Section {i}: fixed</h2>']
    if first:
        body += ['<div class="fx-head">fixed header</div>', '<div class="fx-foot">fixed footer</div>']
    body += [text(rng, 40 * pages), f'<div class="fx-auto">fixed, static position {i}</div>', text(rng, 10)]
    return '\n'.join(body)


def section_running(rng, i, pages):
    body = [f'<div class="head">Running head {i}</div>', f'<h2>Section {i}: strings</h2>']
    for k in range(pages):
        body.append(text(rng, 30))
        if rng.random() < 0.5:
            body.append(f'<div class="fl"><h2>Aside {i}.{k}</h2>{para(rng, 60)}</div>')
        if rng.random() < 0.3:
            body.append(f'<h2>Section {i}.{k}</h2>')
    return '\n'.join(body)


def section_table(rng, i, pages):
    rows = []
    for r in range(pages * 36):
        cells = ''.join(f'<td class="n">{rng.randint(-99999, 999999):,}</td>' for _ in range(5))
        rows.append(f'<tr><td>{rng.choice(WORDS)} {r}</td>{cells}</tr>')
    head = '<tr><th>Account</th>' + ''.join(f'<th>Q{q}</th>' for q in range(1, 5)) + '<th>FY</th></tr>'
    return '\n'.join([f'<h2>Section {i}: table</h2>',
                      f'<table><caption>Ledger {i}</caption><thead>{head}</thead>'
                      f'<tfoot><tr><td colspan="6">continued</td></tr></tfoot><tbody>',
                      '\n'.join(rows), '</tbody></table>'])


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--kind', choices=['abs', 'fixed', 'running', 'table', 'mixed'], required=True)
    ap.add_argument('--pages', type=int, default=12)
    ap.add_argument('--seed', type=int, default=1637)
    ap.add_argument('-o', '--output')
    a = ap.parse_args()
    rng = random.Random(a.seed)
    per = 3
    count = max(1, a.pages // per)
    kinds = ['abs', 'fixed', 'running', 'table'] if a.kind == 'mixed' else [a.kind]
    parts = []
    for i in range(count):
        k = kinds[i % len(kinds)]
        if k == 'abs':
            parts.append(section_abs(rng, i, per))
        elif k == 'fixed':
            parts.append(section_fixed(rng, i, per, i < len(kinds)))
        elif k == 'running':
            parts.append(section_running(rng, i, per))
        else:
            parts.append(section_table(rng, i, per))
    doc = ('<!doctype html>\n<html><head><meta charset="utf-8"><title>bgpages ' + a.kind +
           '</title><style>' + STYLE + '</style></head><body>\n' + '\n'.join(parts) + '\n</body></html>\n')
    if a.output:
        with open(a.output, 'w') as f:
            f.write(doc)
    else:
        sys.stdout.write(doc)


if __name__ == '__main__':
    main()
