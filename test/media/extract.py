#!/usr/bin/env python3
"""Turn WPT's media-query suite into JSON the harness can read.

`test_media_queries.html` is one file that asserts four different things, and
the viewport it asserts them against changes as it runs. So this reads the
assertions IN ORDER, carrying the iframe's size at the point each was written
-- the same arrangement `test/css-lengths/extract.py` makes for a font size.

  parseable / not-parseable   the query matches the grammar, or does not. No
                              medium is involved; this is the grammar alone.
  known / unknown             the expression names a media feature the UA
                              recognises, with a value it accepts. The file
                              asks this as `(e), not all and (e)`, which is
                              only answerable with three-valued logic -- an
                              unknown feature's negation is unknown, not true.
  apply / not-apply           the query matches the medium the iframe is.

WHAT IS NOT EXTRACTED: an assertion built inside a JavaScript loop, with a
template literal rather than a quoted string. This script does not run
JavaScript. The count is reported and the harness prints it.
"""
import json
import pathlib
import re

here = pathlib.Path(__file__).parent
text = (here / "test_media_queries.html").read_text()

CALL = re.compile(
    r"\b(query_should_be_parseable|query_should_not_be_parseable"
    r"|expression_should_be_known|expression_should_be_unknown"
    r"|should_apply|should_not_apply)\(")
QUOTED = re.compile(
    r"\b(query_should_be_parseable|query_should_not_be_parseable"
    r"|expression_should_be_known|expression_should_be_unknown"
    r"|should_apply|should_not_apply)\("
    r"""(?:"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)')\)""")

width = height = None
consts = {}
rows = []
for line in text.split("\n"):
    m = re.search(r"var (width_val|height_val) = (\d+)", line)
    if m:
        consts[m.group(1)] = int(m.group(2))
    m = re.search(r"iframe_style\.(width|height) = "
                  r"""(?:(width_val|height_val) \+ ["']px["']|["'](\d+)(?:px)?["'])""", line)
    if m:
        v = consts[m.group(2)] if m.group(2) else int(m.group(3))
        if m.group(1) == "width":
            width = v
        else:
            height = v
        continue
    m = QUOTED.search(line)
    if m:
        q = m.group(2) if m.group(2) is not None else m.group(3)
        # A TEMPLATE LITERAL, evaluated by the file against values this
        # script does not compute. Counted as not extracted, like a call
        # inside a loop, rather than scored against a placeholder.
        if "${" in q:
            continue
        rows.append({"kind": m.group(1), "q": q,
                     "vw": width, "vh": height})

seen = len(CALL.findall(text))
out = {"rows": rows, "notExtracted": seen - len(rows)}
if len(rows) < 80:
    raise SystemExit("extracted too little -- the vendored file changed shape")
(here / "queries.json").write_text(json.dumps(out, indent=1) + "\n")
counts = {}
for r in rows:
    counts[r["kind"]] = counts.get(r["kind"], 0) + 1
print(f"  {len(rows)} assertions, {out['notExtracted']} built by a loop")
for k in sorted(counts):
    print(f"    {k:32} {counts[k]}")
