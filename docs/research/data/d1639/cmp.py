#!/usr/bin/env python3
"""Read run.sh output; for each fixture, say SAME when every driver's line equals chrome's, else print them."""
import sys
L = sys.stdin.read().splitlines()
i = 0
while i < len(L):
    name = L[i]; i += 1
    rows = []
    while i < len(L) and L[i].startswith('  '):
        rows.append(L[i]); i += 1
    ch = rows[0].split(None, 1)[1] if rows else ''
    others = [(r.split(None, 1)[0], r.split(None, 1)[1] if len(r.split(None, 1)) > 1 else '') for r in rows[1:]]
    tags = ' '.join(f'{l}={"=" if v == ch else "x"}' for l, v in others)
    print(name, tags)
    if any(v != ch for _, v in others):
        for r in rows:
            print('   ', r)
