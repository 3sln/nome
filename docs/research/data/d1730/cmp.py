#!/usr/bin/env python3
"""cmp.py out.txt: for each fixture, each nome driver's row against chrome's (EQ/DIFF)."""
import sys
cur = None; d = {}; order = []
for l in open(sys.argv[1]):
    if l.rstrip().endswith('.html'):
        cur = l.strip(); order.append(cur); d[cur] = {}; continue
    p = l.split()
    if p and cur: d[cur][p[0]] = ' '.join(p[1:])
for k in order:
    c = d[k].get('chrome')
    tags = ' '.join(f"{lab}={'EQ' if v == c else 'DIFF'}" for lab, v in d[k].items() if lab != 'chrome')
    print(k, tags)
