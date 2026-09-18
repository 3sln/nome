#!/usr/bin/env python3
"""Regenerate test/selectors/specificity.json from Selectors 4 section 17.

    kin/scripts/specificity.py test/selectors/selectors-4.html \
        > test/selectors/specificity.json

§17 states the rule and then works fourteen examples, in two shapes: a `<pre>`
of selectors each followed by `/* a=0 b=1 c=1 */`, and a prose list of the
four whose point is a pseudo-class with an evaluation context -- `:is()`,
`:where()`, `:nth-child(… of …)`, `:not()`. Both are extracted rather than
typed, which is the argument every table in this project makes, and it is
worth making twice here: a specificity table written alongside the
implementation is a table that agrees with the implementation's arithmetic
rather than with the spec's.

THE `<pre>` ROWS ARE SPLIT ON THE COMMENT, not read line by line, because the
last row wraps: `.foo :is(.bar, #baz)` is on one line and its `/* a=1 b=1
c=0 */` on the next. Splitting on the comment makes the selector "everything
since the last one", which is what the wrap means.
"""
import html
import json
import re
import sys

src = open(sys.argv[1], encoding="utf-8").read()
at = src.find('id="specificity"')
if at < 0:
    sys.exit("specificity: no section 17 in that file")
section = src[at:at + 14000]


def text(s):
    return re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", s))).strip()


rows = []

# --- the prose four -------------------------------------------------------
# `[^<]*` RATHER THAN `.*?`, because the lazy form still matches across an
# earlier `</span>`: the shortest match ending in `</span> has` starts at
# whichever `<span class=css>` precedes it, and the two before `.qux:where(…)`
# are `#foo` inside the previous sentence. A selector never contains `<`.
prose = re.findall(
    r'<span class="css">([^<]*)</span> has\s+a specificity of \((\d+),(\d+),(\d+)\)',
    section, re.S)
for sel, a, b, c in prose:
    rows.append({"selector": text(sel), "a": int(a), "b": int(b), "c": int(c)})
n_prose = len(rows)

# --- the worked table -----------------------------------------------------
pre = re.search(r"<pre>(.*?)</pre>", section, re.S)
if pre is None:
    sys.exit("specificity: section 17 has no worked examples")
body = html.unescape(pre.group(1))
parts = re.split(r"/\* a=(\d+) b=(\d+) c=(\d+) \*/", body)
# split gives [before, a, b, c, before, a, b, c, …, tail]
for i in range(0, len(parts) - 1, 4):
    sel = " ".join(parts[i].split())
    if not sel:
        sys.exit("specificity: a worked row has no selector")
    rows.append({"selector": sel,
                 "a": int(parts[i + 1]), "b": int(parts[i + 2]),
                 "c": int(parts[i + 3])})
n_table = len(rows) - n_prose

print(f"specificity: {n_prose} prose rows, {n_table} worked rows",
      file=sys.stderr)
json.dump({"rows": rows}, sys.stdout, indent=2)
sys.stdout.write("\n")
