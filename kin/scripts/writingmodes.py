#!/usr/bin/env python3
"""Regenerate kin/wm.kin from CSS Writing Modes 4 section 6.4's table.

    kin/scripts/writingmodes.py test/wm/css-writing-modes-4.html > kin/wm.kin

6.4 IS A TABLE and this is it, read off the vendored spec rather than
transcribed -- which matters more here than for most tables in this project,
because the table is the one place the answers are not guessable. Reading
6.3's prose about Mongolian typesetting, a careful person concludes that
`vertical-lr`'s line-over side is its block-end side and stops there; the
table says `vertical-lr`'s `over` is `right` and `sideways-lr`'s is `left`,
which is that conclusion for one mode and its opposite for the other. A
transcription would have had one of them wrong.

THE COLSPANS CARRY THE MEANING. A row whose answer does not vary across a
writing mode's two directions writes one cell spanning both, and a row that
does not vary across modes writes one spanning those. So the cells are
expanded by their `colspan` into eight columns -- four writing-mode groups
times two directions -- before anything is read from them. Reading the cells
in order without expanding gives `block-start` three answers for four modes.

AND THE MARKUP HAS NO CLOSING TAGS. HTML makes `</td>` and `</tr>` optional
and this table leaves them out, so a cell runs to the next cell's start tag
and not to a closing one.
"""
import html
import re
import sys

# The order the emitted table is indexed by. The spec's row labels, so a
# reader can put the two side by side.
TERMS = ["block-size", "inline-size", "block-start", "block-end",
         "inline-start", "inline-end", "over", "under",
         "line-left", "line-right"]

# The eight columns, in the order 6.4 writes them. `vertical-rl` and
# `sideways-rl` share a column group in the spec and are separated here,
# because a mode is one value in a stylesheet and the table's grouping is a
# fact about the answers rather than about the modes.
MODES = ["horizontal-tb", "vertical-rl", "sideways-rl", "vertical-lr",
         "sideways-lr"]
SIDES = ["top", "right", "bottom", "left"]
DIMS = ["width", "height"]


def cells(row):
    """The cells of one row, each with its colspan."""
    out = []
    for m in re.finditer(r"<(t[dh])([^>]*)>(.*?)(?=<t[dh]|\Z)", row, re.S):
        span = re.search(r'colspan\s*=\s*"?(\d+)', m.group(2))
        text = re.sub(r"\s+", " ",
                      html.unescape(re.sub(r"<[^>]+>", "", m.group(3)))).strip()
        out.append((text, int(span.group(1)) if span else 1))
    return out


def main():
    src = open(sys.argv[1], encoding="utf-8").read()
    at = src.find('id="logical-to-physical"')
    if at < 0:
        sys.exit("writingmodes: no section 6.4 in that file")
    seg = src[at:src.find('id="abstract-layout"')]
    table = seg[seg.find("<table"):seg.find("</table>")]
    if "Abstract-Physical Mapping" not in table:
        sys.exit("writingmodes: 6.4's table is not the abstract-physical one")

    rows = {}
    for raw in re.split(r"<tr[^>]*>", table)[1:]:
        c = cells(raw)
        if not c:
            continue
        label = c[0][0]
        wide = []
        for text, span in c[1:]:
            wide.extend([text] * span)
        rows[label] = wide

    # THE HEADER ROWS ARE CHECKED AND NOT ASSUMED. If the spec ever reorders
    # the columns, every answer below shifts and nothing else would say so.
    head = rows.get("writing-mode")
    dirs = rows.get("direction")
    if head is None or dirs is None:
        sys.exit("writingmodes: 6.4's table has no header rows")
    want_head = ["horizontal-tb", "horizontal-tb",
                 "vertical-rl, sideways-rl", "vertical-rl, sideways-rl",
                 "vertical-lr", "vertical-lr", "sideways-lr", "sideways-lr"]
    if head != want_head:
        sys.exit(f"writingmodes: 6.4's columns are {head}")
    if dirs != ["ltr", "rtl"] * 4:
        sys.exit(f"writingmodes: 6.4's directions are {dirs}")

    # Column index for a (mode, direction) pair, from the header above.
    col = {}
    for i, name in enumerate(head):
        for mode in name.split(", "):
            col[(mode, dirs[i])] = i

    data = []
    for term in TERMS:
        answers = rows.get(term)
        if answers is None:
            sys.exit(f"writingmodes: 6.4's table has no {term} row")
        for mode in MODES:
            for d in ("ltr", "rtl"):
                a = answers[col[(mode, d)]]
                if term.endswith("size"):
                    if a not in DIMS:
                        sys.exit(f"writingmodes: {term} of {mode} is {a!r}")
                    data.append(DIMS.index(a))
                else:
                    if a not in SIDES:
                        sys.exit(f"writingmodes: {term} of {mode} is {a!r}")
                    data.append(SIDES.index(a))

    print(f"writingmodes: {len(TERMS)} terms over {len(MODES)} modes",
          file=sys.stderr)
    out = sys.stdout
    out.write(f""";; CSS Writing Modes 4 6.4's abstract-to-physical mapping.
;;
;; Generated by `kin/scripts/writingmodes.py` from the vendored spec, and
;; committed. A ROW PER TERM, {len(MODES) * 2} cells each: the five writing modes in
;; `wm-*` order, each with its `ltr` answer and then its `rtl` one. The
;; answer is a side -- top, right, bottom, left as 0 to 3 -- for every term
;; but the two sizes, whose answer is a dimension: width 0, height 1.
;;
;; IT IS A TABLE AND NOT A SET OF RULES because the spec's answers are not
;; derivable from each other. `over` is the block-start side in three modes
;; and the block-end side in `vertical-lr`, which 6.3 explains by Mongolian
;; typesetting -- and `sideways-lr`, which reads the same way in prose, is
;; the other way round. Rules would have got one of those wrong; a table
;; cannot.
(ns nome.wmtable
  (:require [nome.lang :refer [I32]]
            [kin.lang :refer [defdata]]))

(defdata ^:pub wm-map
  :emitter kin.lang/flat-array
  :stride {len(MODES) * 2}
  :data [""")
    per = len(MODES) * 2
    for i in range(0, len(data), per):
        pad = "" if i == 0 else "         "
        out.write(pad + " ".join(str(x) for x in data[i:i + per]))
        out.write("]" if i + per >= len(data) else "\n")
    out.write("""
  :accessors {^I32 wm-term-count [^I32 ignored]
              ^I32 wm-at [^I32 ignored ^I32 term ^I32 col]})
""")


main()
