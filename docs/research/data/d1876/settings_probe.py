#!/usr/bin/env python3
"""D1876: an independent fold of nome.settings' probe (kin/settings.kin), as
D1681's settings-probe.json: seed 9973; kinds -1..kinds inclusive; each
kind's range endpoints + 2, then holds(v) for v in -2..65; then the claim,
extensions-on, mode, up and duplex at their defaults [0, 0, 0, 1, 0]; 32-bit
wrapping. Reproduces the old value with 14 kinds first."""
import json

def wrap(x):
    x &= 0xFFFFFFFF
    return x - (1 << 32) if x >= 1 << 31 else x

# (least, most) by kind, read off kin/settings.kin's sk-least / sk-most.
RANGES = {0: (0, 1), 1: (0, 3), 2: (0, 2), 3: (0, 1), 4: (0, 1), 5: (1, 64), 6: (0, 2),
          7: (0, 2), 8: (0, 1), 9: (0, 2), 10: (1, 2400), 11: (0, 1), 12: (0, 1), 13: (1, 2400)}

def probe(kinds, ranges):
    acc = 9973
    for k in range(-1, kinds + 1):
        lo, hi = ranges.get(k, (0, -1))
        acc = wrap(acc * 31 + lo + 2)
        acc = wrap(acc * 31 + hi + 2)
        for v in range(-2, 66):
            acc = wrap(acc * 31 + (1 if lo <= v <= hi else 0))
    for d in [0, 0, 0, 1, 0]:
        acc = wrap(acc * 31 + d)
    return acc

old = probe(14, RANGES)
new_ranges = dict(RANGES)
new_ranges[14] = (0, 1000000)
new = probe(15, new_ranges)
print(json.dumps({"derivation": __doc__.split('\n')[0], "old_kinds": 14, "new_kinds": 15,
                  "new_eager_window_pages_range": [0, 1000000], "old": old, "new": new}, indent=2))
