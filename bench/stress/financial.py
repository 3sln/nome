#!/usr/bin/env python3
"""bench/stress/financial.py -- a deterministic, number-heavy financial statement (D1607).

The owner's workload: a report of ~20,000 pages that is mostly ONE table of
numbers. This writes that document as HTML: a cover, a few statement headings,
and a ledger table with a repeated <thead> and <tfoot>, 13 columns (account
code, description, entity and ten right-aligned amount columns with
`tabular-nums`, thousands separators and negatives in red parentheses), zebra
striping, bold group subtotal rows with a top rule, `border-collapse:
collapse`, and landscape `@page` boxes with a running header, a running
statement name (`string-set`) and "Page X of Y".

    financial.py --rows N [--variant single|split|sections] [--size A4|letter]
                 [--seed S] [-o out.html]
    financial.py --pages P ...       # N from the calibration below

    financial.py ... --generator-dir DIR  # single table: HTML shell, frame and CSV
    financial.py ... --shadow dsd|expander   # the tables in ONE host's shadow tree
    financial.py ... --widths fixed|declared # column widths known before the first row

Variants:
  single    one table holding every row (the owner's case);
  split     tables of --table-rows body rows each (default 500, ~15 pages),
            each with its own caption, thead and tfoot;
  sections  six statement sections (h2), each with one table per entity (h3).

--shadow puts every table in the shadow tree of one `<x-ledger>` host (BG2b,
D1660): `dsd` as a declarative shadow root in the input (an input shadow root
is rendered eagerly, SPEC 2.0.4), `expander` as an empty `<x-ledger>` whose
expander answers the shadow markup, written beside the output as
`<output>.shadow.html` (only an EXPANDED host can be laid out lazily). The
table rules move into the shadow tree's own sheet (outer selectors do not
reach it); the cover, the first heading and the page boxes stay outside.

--widths (BG3b 4a, D1832) gives every column a width the windowed generator
can use without a measure pass: `fixed` makes the table `table-layout: fixed`
(its width is 100%) with widths on the header cells, the description taking
what is left; `declared` keeps the automatic layout and gives every cell of
every column a length `width` (the header's Description cell gains the body
cells' `d` class) that no row's content outgrows. A total wider than its
fixed column overflows it. The default `auto` is the owner's ledger.

Same arguments, same bytes: everything comes from one seeded PRNG and no
clock. ROWS_PER_PAGE is measured (docs/research/stress-financial-2026-12.md):
nome lays out about that many body rows, subtotals included, on a landscape
page with this sheet (A4 measured: 2,000 rows -> 62 pages; letter estimated).
It holds for the split and sections variants, whose tables stay short. ONE
table lays out fewer rows a page the longer it is (the repeated Total row's
figures widen the amount columns and the description wraps; D1688), so
--pages with --variant single --size A4 inverts SINGLE_A4, the page counts
measured for single-table row counts (D1688, D1691): linear between the
points, and past the last at its rows a page (19.3 at 185,412 rows; the
marginal rate between points is noisy, 17.5 to 22).
"""
import argparse
import csv
from pathlib import Path
import random
import sys

ROWS_PER_PAGE = {'A4': 32.8, 'letter': 34.0}   # D1607 calibration; see the note
# (rows, pages) of `--variant single --size A4`, measured (pages include the cover).
SINGLE_A4 = [(0, 1), (2000, 62), (32800, 1473), (65600, 3169), (150000, 7981), (185412, 9587)]


def single_rows(pages):
    """Body rows whose single A4 table lays out about `pages` pages (SINGLE_A4)."""
    pts = SINGLE_A4
    for (r0, p0), (r1, p1) in zip(pts, pts[1:]):
        if pages <= p1:
            return r0 + (pages - p0) * (r1 - r0) / (p1 - p0)
    r1, p1 = pts[-1]
    return r1 * pages / p1   # past the last point, its rows a page (they keep falling)

ENTITIES = ['Holdings plc', 'Northern Ltd', 'Southern GmbH', 'Pacific Pte', 'Atlantic Inc', 'Iberia SL',
            'Nordic AB', 'Alpine AG']
STEMS = ['Cash at bank', 'Short-term deposits', 'Trade receivables', 'Other receivables', 'Prepayments',
         'Inventory - raw materials', 'Inventory - finished goods', 'Plant and machinery', 'Fixtures and fittings',
         'Motor vehicles', 'Accumulated depreciation', 'Goodwill', 'Software licences', 'Trade payables',
         'Accrued expenses', 'VAT payable', 'Payroll liabilities', 'Corporation tax', 'Deferred tax',
         'Bank loan - current', 'Bank loan - non-current', 'Lease liabilities', 'Share capital',
         'Retained earnings', 'Revenue - products', 'Revenue - services', 'Cost of sales', 'Freight inward',
         'Salaries and wages', 'Employer pension', 'Rent and rates', 'Utilities', 'Insurance', 'Travel',
         'Professional fees', 'Audit fees', 'Marketing', 'IT services', 'Bank charges', 'Interest payable',
         'Foreign exchange gains', 'Foreign exchange losses', 'Intercompany receivable',
         'Intercompany payable', 'Provision for doubtful debts', 'Warranty provision']
GROUPS = ['Current assets', 'Non-current assets', 'Current liabilities', 'Non-current liabilities', 'Equity',
          'Revenue', 'Cost of sales', 'Operating expenses', 'Finance costs', 'Other income']
SECTIONS = ['Statement of financial position', 'Statement of profit or loss', 'Statement of comprehensive income',
            'Statement of changes in equity', 'Statement of cash flows', 'Notes: segment analysis']
AMOUNTS = ['Q1', 'Q2', 'Q3', 'Q4', 'FY 2026', 'FY 2025', 'Variance', 'Var %', 'Budget', 'vs budget']

CSS = """
@page { size: %(size)s landscape; margin: 18mm 12mm 16mm 12mm;
  @top-left { content: "Example Holdings plc - consolidated ledger"; font: 600 8pt sans-serif; }
  @top-center { content: string(statement); font: 8pt sans-serif; }
  @top-right { content: "Year ended 31 December 2026"; font: 8pt sans-serif; }
  @bottom-left { content: "Confidential - for management use only"; font: 7pt sans-serif; color: #555; }
  @bottom-right { content: "Page " counter(page) " of " counter(pages); font: 8pt sans-serif; } }
@page cover { @top-left { content: none } @top-center { content: none } @top-right { content: none } }
html { font: 7.5pt/1.3 sans-serif; color: #111; }
body { margin: 0; }
.cover { page: cover; break-after: page; padding-top: 50mm; text-align: center; }
.cover h1 { font-size: 26pt; margin: 0 0 6mm; }
.cover p { font-size: 11pt; margin: 2mm 0; }
h2 { string-set: statement content(); font-size: 12pt; margin: 0 0 3mm; break-after: avoid; }
h2.next { break-before: page; }
h3 { font-size: 9.5pt; margin: 4mm 0 1.5mm; break-after: avoid; }
p.lead { margin: 0 0 3mm; max-width: 200mm; }
table { border-collapse: collapse; width: 100%%; font-variant-numeric: tabular-nums; }
caption { caption-side: top; text-align: left; font-weight: 600; padding: 1mm 0; }
th, td { padding: 0.6mm 1.4mm; border-bottom: 0.25pt solid #ccc; white-space: nowrap; }
thead th { background: #1f3a5f; color: #fff; font-weight: 600; text-align: right; border-bottom: 1pt solid #1f3a5f; }
thead th.l, td.l { text-align: left; }
td { text-align: right; }
td.d { white-space: normal; }
tbody tr:nth-child(even) { background: #f3f6fa; }
tr.sub td { font-weight: 700; border-top: 0.75pt solid #333; background: #e4e9f0; }
td.n { color: #b00020; }
tfoot td { font-weight: 700; border-top: 1.25pt double #111; background: #fff; }
"""


def amount(v):
    """Thousands separators; a negative in parentheses."""
    s = '{:,}'.format(abs(v))
    return '(%s)' % s if v < 0 else s


def amount_fields(vals):
    for i, value in enumerate(vals):
        if i == 7:  # Var %: one decimal, negatives in parentheses
            text = '%.1f%%' % (abs(value) / 10.0)
            yield '(' + text + ')' if value < 0 else text
        else:
            yield amount(value)
        yield 'n' if value < 0 else ''


ROW_COLUMNS = ['kind', 'code', 'description', 'entity'] + [
    field for i in range(len(AMOUNTS)) for field in (f'amount{i}', f'sign{i}')
]
ROW_TEMPLATE = ('<tr class="{kind}"><td class="l">{code}</td>'
                '<td class="l d">{description}</td><td class="l">{entity}</td>'
                + ''.join(f'<td class="{{sign{i}}}">{{amount{i}}}</td>' for i in range(len(AMOUNTS)))
                + '</tr>')


def row_html(row):
    # The eager fixture predates empty class attributes. Keep its HTML stable.
    return ROW_TEMPLATE.format(**dict(zip(ROW_COLUMNS, row))).replace(' class=""', '')


def row_values(rng):
    q = [rng.randint(-400000, 2500000) for _ in range(4)]
    fy = sum(q)
    prior = fy + rng.randint(-600000, 600000)
    var = fy - prior
    pct = int(round(1000.0 * var / prior)) if prior else 0
    budget = fy + rng.randint(-500000, 500000)
    return [*q, fy, prior, var, pct, budget, fy - budget]


# BG3b 4a (D1832): column widths known before the first row.
FIXED_WIDTHS = ('14mm', None, '20mm') + ('17mm',) * len(AMOUNTS)
# D1931: the declared widths, with each cell's padding, fit the A4 landscape
# page (Description 25mm, was 30mm). A cell's `width` is no longer a minimum
# (css-tables-3 3.8.2, owner decision 2026-12-28): at 30mm the table's
# max-content width passed the page by about 2mm, so it was squeezed to the
# page -- where CSS 2.1's minimum had let it overflow -- and a squeezed table
# is one whose page windows decline (`tl-squeezed`).
DECLARED_CSS = """th, td { width: 17mm; }
th.l, td.l { width: 15mm; }
th.e { width: 20mm; }
th.d, td.d { width: 25mm; }
"""


def widths_css(widths):
    if widths == 'fixed':
        return 'table { table-layout: fixed; }\n'
    if widths == 'declared':
        return DECLARED_CSS
    return ''


def head(ncols_amount=len(AMOUNTS), widths='auto'):
    def style(i):
        return ' style="width: %s"' % FIXED_WIDTHS[i] if widths == 'fixed' and FIXED_WIDTHS[i] else ''
    th = ''.join('<th%s>%s</th>' % (style(3 + i), a) for i, a in enumerate(AMOUNTS[:ncols_amount]))
    d = ' d' if widths == 'declared' else ''
    e = ' e' if widths == 'declared' else ''
    return ('<thead><tr><th class="l"%s>Account</th><th class="l%s">Description</th><th class="l%s"%s>Entity</th>%s</tr></thead>'
            % (style(0), d, e, style(2), th))


class Ledger:
    """One pass through the ledger, accumulating the repeated footer totals."""

    def __init__(self, rng, count, code):
        self.rng, self.count, self.code = rng, count, code
        self.total = [0] * len(AMOUNTS)

    def rows(self):
        group = [0] * len(AMOUNTS)
        remaining = self.rng.randint(12, 24)
        gi = 0
        for n in range(self.count):
            if remaining == 0 or n == self.count - 1:
                yield ('sub', '', 'Subtotal: ' + GROUPS[gi % len(GROUPS)], '', *amount_fields(group))
                group = [0] * len(AMOUNTS)
                gi += 1
                remaining = self.rng.randint(12, 24)
                continue
            vals = row_values(self.rng)
            self.code += self.rng.randint(1, 9)
            desc = '%s - %s' % (self.rng.choice(STEMS), GROUPS[gi % len(GROUPS)].lower())
            yield ('', '%d-%04d' % (self.code // 10000, self.code % 10000),
                   desc, self.rng.choice(ENTITIES), *amount_fields(vals))
            group = [a + b for a, b in zip(group, vals)]
            self.total = [a + b for a, b in zip(self.total, vals)]
            remaining -= 1

    def footer(self):
        self.total[7] = 0
        return '<tfoot>' + row_html(('', '', 'Total', '', *amount_fields(self.total))) + '</tfoot>'


def table(rng, rows, caption=None, first_code=100000, widths='auto'):
    """One ledger table of `rows` body rows (subtotals counted), with its tfoot."""
    ledger = Ledger(rng, rows, first_code)
    body = '\n'.join(map(row_html, ledger.rows()))
    title = '<caption>%s</caption>' % caption if caption else ''
    return ('<table>' + title + head(widths=widths) + ledger.footer() + '<tbody>\n' + body
            + '\n</tbody></table>'), ledger.code


TABLE_RULES = CSS[CSS.index('table {'):] % {}
HOST_CSS = 'x-ledger { display: block; }\n'


def document(rows, variant='single', size='A4', seed=1607, table_rows=500, shadow='none', generator=False,
             widths='auto'):
    """The document, and with --shadow the ledger's shadow markup (else None)."""
    rng = random.Random(seed)
    css = CSS % {'size': size} + widths_css(widths)
    if shadow != 'none' or generator:
        css = css[:css.index('table {')] + HOST_CSS
    parts = ['<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Example Holdings plc: consolidated ledger 2026</title>',
             '<style>%s</style></head><body>' % css,
             '<section class="cover"><h1>Example Holdings plc</h1><p>Consolidated general ledger and statements</p>'
             '<p>Year ended 31 December 2026</p><p>All amounts in USD; negatives in parentheses</p></section>']
    lead = ('<p class="lead">Amounts are unaudited management figures. Variance compares the current year with '
            'the prior year; budget variance compares it with the approved budget.</p>')
    if variant == 'single':
        parts.append('<h2>Consolidated general ledger</h2>' + lead)
        parts.append('<x-ledger></x-ledger>' if generator else table(rng, rows, widths=widths)[0])
    elif variant == 'split':
        parts.append('<h2>Consolidated general ledger</h2>' + lead)
        groups = max(1, -(-rows // table_rows))
        per, code = rows // groups, 100000
        for g in range(groups):
            n = per + (1 if g < rows % groups else 0)
            t, code = table(rng, n, 'Ledger part %d of %d' % (g + 1, groups), code, widths)
            parts.append(t)
    elif variant == 'sections':
        per_section = rows // len(SECTIONS)
        code = 100000
        for si, sec in enumerate(SECTIONS):
            parts.append('<h2%s>%s</h2>' % (' class="next"' if si else '', sec) + lead)
            n_sec = per_section + (rows % len(SECTIONS) if si == len(SECTIONS) - 1 else 0)
            per = n_sec // len(ENTITIES)
            for ei, ent in enumerate(ENTITIES):
                n = per + (n_sec % len(ENTITIES) if ei == len(ENTITIES) - 1 else 0)
                parts.append('<h3>%s</h3>' % ent)
                t, code = table(rng, max(1, n), None, code, widths)
                parts.append(t)
    else:
        raise SystemExit('unknown variant %r' % variant)
    if shadow == 'none':
        parts.append('</body></html>\n')
        return ''.join(parts), None
    # single/split: the heading and its lead stay outside (parts[3]); sections:
    # its headings go in with the tables (string-set reads the flat tree).
    keep = 4 if variant in ('single', 'split') else 3
    inner = '<style>%s</style>' % (TABLE_RULES + widths_css(widths)) + ''.join(parts[keep:])
    outer = parts[:keep]
    if shadow == 'dsd':
        outer.append('<x-ledger><template shadowrootmode="open">%s</template></x-ledger>' % inner)
    else:
        outer.append('<x-ledger></x-ledger>')
    outer.append('</body></html>\n')
    return ''.join(outer), inner


def generator_fixture(directory, rows, size, seed, widths='auto'):
    """Write CSV incrementally; the render pulls it through the CLI's file cursor."""
    directory.mkdir(parents=True, exist_ok=True)
    ledger = Ledger(random.Random(seed), rows, 100000)
    with (directory / 'rows.csv').open('w', encoding='utf-8', newline='') as stream:
        writer = csv.writer(stream)
        writer.writerow(ROW_COLUMNS)
        writer.writerows(ledger.rows())
    frame = ('<style>' + TABLE_RULES + widths_css(widths) + '</style><table>' + head(widths=widths) + ledger.footer()
             + '<tbody>\n<!--rows-->\n</tbody></table>')
    (directory / 'frame.html').write_text(frame, encoding='utf-8')
    (directory / 'row.html').write_text(ROW_TEMPLATE + '\n', encoding='utf-8')
    html, _ = document(rows, size=size, generator=True, widths=widths)
    (directory / 'report.html').write_text(html, encoding='utf-8')


def main():
    ap = argparse.ArgumentParser(description=__doc__.split('\n')[0])
    g = ap.add_mutually_exclusive_group(required=True)
    g.add_argument('--rows', type=int)
    g.add_argument('--pages', type=int, help='target page count (rows from the calibration)')
    ap.add_argument('--variant', choices=['single', 'split', 'sections'], default='single')
    ap.add_argument('--size', choices=['A4', 'letter'], default='A4')
    ap.add_argument('--seed', type=int, default=1607)
    ap.add_argument('--table-rows', type=int, default=500, help='split: body rows per table (default 500, ~15 pages)')
    ap.add_argument('--shadow', choices=['none', 'dsd', 'expander'], default='none',
                    help="the tables in one <x-ledger> host's shadow tree (BG2b)")
    ap.add_argument('--widths', choices=['auto', 'fixed', 'declared'], default='auto',
                    help='column widths known before the first row (BG3b 4a): a fixed table, or every column declared')
    ap.add_argument('-o', '--output')
    ap.add_argument('--generator-dir', type=Path, help='write the single-table generator fixture here')
    a = ap.parse_args()
    if a.rows is not None:
        rows = a.rows
    elif a.variant == 'single' and a.size == 'A4':
        rows = max(1, int(round(single_rows(a.pages))))
    else:
        rows = max(1, int(round(a.pages * ROWS_PER_PAGE[a.size])))
    if a.generator_dir is not None:
        if a.variant != 'single' or a.shadow != 'none' or a.output:
            ap.error('--generator-dir requires the single-table variant and supplies its own HTML output')
        generator_fixture(a.generator_dir, rows, a.size, a.seed, a.widths)
        return
    html, inner = document(rows, a.variant, a.size, a.seed, a.table_rows, a.shadow, widths=a.widths)
    if a.shadow == 'expander' and not a.output:
        raise SystemExit('--shadow expander writes <output>.shadow.html: give -o')
    if a.output:
        with open(a.output, 'w', encoding='utf-8') as f:
            f.write(html)
        if a.shadow == 'expander':
            with open(a.output + '.shadow.html', 'w', encoding='utf-8') as f:
                f.write(inner)
    else:
        sys.stdout.write(html)


if __name__ == '__main__':
    main()
