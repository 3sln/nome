#!/usr/bin/env python3
"""Turn WPT's `CSS.supports()` tests into JSON the harness can read.

Three files from `css/css-conditional/js/`, vendored verbatim. Each asserts
what `CSS.supports()` answers, in one of two forms:

    assert_equals(CSS.supports("(color: red)"), true)
    assert_equals(CSS.supports("color", "red"), true)

which is exactly the question `nome.supports` answers -- the second being the
two-argument form, a property and a value rather than a condition.

A COMMENTED-OUT ASSERTION IS NOT AN ASSERTION, the same as in
`test/values/extract.py`: WPT disables one by commenting it out, and scoring
those would be scoring what the corpus does not claim.
"""
import json
import pathlib
import re

here = pathlib.Path(__file__).parent
CALL = re.compile(r"CSS\.supports\(")
ONE = re.compile(r'CSS\.supports\(\s*"((?:[^"\\]|\\.)*)"\s*\)\s*,\s*(true|false)')
TWO = re.compile(r'CSS\.supports\(\s*"((?:[^"\\]|\\.)*)"\s*,\s*"((?:[^"\\]|\\.)*)"\s*\)\s*,\s*(true|false)')


def live(text):
    out, block = [], False
    for line in text.split("\n"):
        if block:
            if "*/" in line:
                block = False
                line = line.split("*/", 1)[1]
            else:
                continue
        if "/*" in line and "*/" not in line:
            block = True
            line = line.split("/*", 1)[0]
        if line.lstrip().startswith("//"):
            continue
        out.append(line)
    return "\n".join(out)


rows, seen = [], 0
for f in sorted((here / "wpt").glob("*.html")):
    text = live(f.read_text(errors="replace"))
    seen += len(CALL.findall(text)) - 1     # the <title> mentions it too
    for m in TWO.finditer(text):
        rows.append({"property": json.loads('"' + m.group(1) + '"'),
                     "value": json.loads('"' + m.group(2) + '"'),
                     "want": m.group(3) == "true", "file": f.name})
    for m in ONE.finditer(text):
        rows.append({"condition": json.loads('"' + m.group(1) + '"'),
                     "want": m.group(2) == "true", "file": f.name})

if len(rows) < 40:
    raise SystemExit("extracted too little -- the vendored files changed shape")
(here / "supports.json").write_text(
    json.dumps({"rows": rows, "notExtracted": seen - len(rows)}, indent=1) + "\n")
print(f"  {len(rows)} assertions, {seen - len(rows)} not extracted")
