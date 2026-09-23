#!/usr/bin/env python3
"""Pull RFC 3492 §7.1's sample strings out of the RFC itself.

    test/punycode/extract.py test/punycode/rfc3492.txt > test/punycode/punycode.json

TRANSCRIBING THEM WOULD HAVE BEEN THE MISTAKE. The nineteen vectors are
hundreds of code points written as `u+XXXX`, and a typo in one of them
produces a corpus that agrees with a typo -- so the RFC is vendored whole and
the vectors are read out of it. The line breaks the RFC inserted into long
Punycode strings are marked with a backslash and joined back here.
"""
import json
import re
import sys

LABEL = re.compile(r"^\s*\(([A-Z])\)\s*(.*)$")
CPS = re.compile(r"[uU]\+([0-9A-Fa-f]{4,6})")
# NOT `\S*`: entry (S) is `-> $1.00 <--`, which has spaces in it. A
# vector whose whole point is that punctuation survives is exactly the
# one a tighter pattern drops, and dropping it silently is worse.
PUNY = re.compile(r"^\s*Punycode:\s*(.*?)\s*$")
NOISE = re.compile(r"^(Costello\s|RFC 3492\s|\f)")


def main():
    if len(sys.argv) != 2:
        sys.exit("usage: extract.py <rfc3492.txt>")
    lines = open(sys.argv[1], encoding="utf-8", errors="replace").read().split("\n")
    start = next(i for i, l in enumerate(lines) if l.startswith("7.1 Sample strings"))
    stop = next(i for i, l in enumerate(lines) if l.startswith("7.2 Decoding traces"))

    rows, cur, joining = [], None, False
    for line in lines[start:stop]:
        if NOISE.match(line) or not line.strip():
            continue
        if joining:
            cur["ascii"] += line.strip().rstrip("\\")
            joining = line.rstrip().endswith("\\")
            continue
        m = LABEL.match(line)
        if m:
            cur = {"name": m.group(1), "cps": [], "ascii": None}
            rows.append(cur)
        if cur is None:
            continue
        p = PUNY.match(line)
        if p:
            cur["ascii"] = p.group(1).rstrip("\\")
            joining = line.rstrip().endswith("\\")
            continue
        # The label line may carry code points of its own, and a name written
        # as `<ccaron>` is prose rather than a code point -- so only `u+XXXX`
        # is read, from every line of the entry alike.
        cur["cps"].extend(int(h, 16) for h in CPS.findall(line))

    for r in rows:
        if r["ascii"] is None or not r["cps"]:
            sys.exit("punycode: entry (%s) is incomplete" % r["name"])
    # THE COUNT IS ASSERTED, because a parser that silently found three
    # entries would make a green gate out of a broken extractor.
    if len(rows) != 19:
        sys.exit("punycode: found %d entries, and §7.1 has nineteen" % len(rows))
    print(json.dumps({"note": "RFC 3492 §7.1, extracted from the vendored RFC"
                              " by extract.py -- see README.md",
                      "rows": rows}, indent=1))


main()
