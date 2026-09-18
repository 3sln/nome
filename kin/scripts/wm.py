#!/usr/bin/env python3
"""Regenerate test/wm/mapping.json from CSS Writing Modes 4 section 6.4.

    kin/scripts/wm.py test/wm/css-writing-modes-4.html > test/wm/mapping.json

THE SAME TABLE `kin/scripts/writingmodes.py` READS, THROUGH A SECOND
PROGRAM. That is the whole point: a generated table checked against itself
proves the generator consistent and nothing else, so the gate's corpus is
extracted separately and the two are compared by `bb wm`. They read the same
cells and they could only agree by both being right -- or by sharing a bug,
which is why this one writes NAMES where the other writes indices, and so
does not share the index arithmetic that is the part with mistakes in it.
"""
import html
import json
import re
import sys

MODES = ["horizontal-tb", "vertical-rl", "sideways-rl", "vertical-lr",
         "sideways-lr"]


def cells(row):
    out = []
    for m in re.finditer(r"<(t[dh])([^>]*)>(.*?)(?=<t[dh]|\Z)", row, re.S):
        span = re.search(r'colspan\s*=\s*"?(\d+)', m.group(2))
        text = re.sub(r"\s+", " ",
                      html.unescape(re.sub(r"<[^>]+>", "", m.group(3)))).strip()
        out.append((text, int(span.group(1)) if span else 1))
    return out


src = open(sys.argv[1], encoding="utf-8").read()
at = src.find('id="logical-to-physical"')
if at < 0:
    sys.exit("wm: no section 6.4 in that file")
seg = src[at:src.find('id="abstract-layout"')]
table = seg[seg.find("<table"):seg.find("</table>")]

rows = {}
for raw in re.split(r"<tr[^>]*>", table)[1:]:
    c = cells(raw)
    if not c:
        continue
    wide = []
    for text, span in c[1:]:
        wide.extend([text] * span)
    rows[c[0][0]] = wide

head, dirs = rows.pop("writing-mode"), rows.pop("direction")
col = {}
for i, name in enumerate(head):
    for mode in name.split(", "):
        col[(mode, dirs[i])] = i
if sorted({m for m, _ in col}) != sorted(MODES):
    sys.exit(f"wm: 6.4 names {sorted({m for m, _ in col})}")

out = []
for term, answers in rows.items():
    for mode in MODES:
        for d in ("ltr", "rtl"):
            out.append({"term": term, "mode": mode, "dir": d,
                        "want": answers[col[(mode, d)]]})
print(f"wm: {len(out)} cells", file=sys.stderr)
json.dump({"rows": out}, sys.stdout, indent=1)
sys.stdout.write("\n")
