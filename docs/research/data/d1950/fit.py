#!/usr/bin/env python3
"""D1950: fit.py BENCH_DIR [--size A4|letter] PAGES... -- for the single ledger at each --pages, the amount
columns' widest body/subtotal figure, the Total row's widest figure, and the CSS `declared_css` adds."""
import random, sys
sys.path.insert(0, sys.argv[1]); import financial as F
args = sys.argv[2:]
size = 'A4'
if args[:1] == ['--size']:
    size, args = args[1], args[2:]
for P in map(int, args):
    rows = max(1, int(round(F.single_rows(P) if size == 'A4' else P * F.ROWS_PER_PAGE[size])))
    L = F.Ledger(random.Random(1607), rows, 100000)
    for _ in L.rows():
        pass
    widest = max(L.widest(), key=F.figure_mm)
    total = max(list(F.amount_fields(L.totals()))[0::2], key=F.figure_mm)
    keep = F.DECLARED_CSS.split('\n')[1:]
    css = [r for r in F.declared_css([L], size).split('\n') if r and r not in keep]
    print('%s %d pages, %d rows: widest %s (%.2fmm), total %s (%.2fmm); %s'
          % (size, P, rows, widest, F.figure_mm(widest), total, F.figure_mm(total), ' '.join(css)))
