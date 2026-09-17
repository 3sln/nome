#!/usr/bin/env python3
"""Turn WPT's per-property parsing tests into JSON the harness can read.

Every file under `wpt/` is one of WPT's `css/<spec>/parsing/*-valid.html` or
`*-invalid.html`, vendored verbatim. Each asserts declaration validity and
nothing else:

    test_valid_value("background-attachment", "scroll, fixed, local")
    test_invalid_value("background-attachment", "auto")

which is exactly the question `nome.values` answers. A valid row also carries
the value's canonical SERIALIZATION, which nome has no serializer for yet, so
only the validity half is extracted -- and that is said here rather than left
to be noticed.

WHAT IS NOT EXTRACTED: a call built inside a JavaScript loop or with a
template literal, because this does not run JavaScript. The count is reported
and the harness prints it.
"""
import json
import pathlib
import re

here = pathlib.Path(__file__).parent
CALL = re.compile(r"\btest_(valid|invalid)_value\(")
QUOTED = re.compile(
    r"""\btest_(valid|invalid)_value\(\s*"((?:[^"\\]|\\.)*)"\s*,\s*"((?:[^"\\]|\\.)*)"\s*[,)]""")

def live_lines(text):
    """The file's lines with the COMMENTED-OUT ones dropped.

    WPT disables an assertion by commenting it out -- `css-box`'s `height`
    test has `// test_valid_value("height", "available")` beneath a note that
    the value was removed from the spec -- and scoring those would be scoring
    what the corpus deliberately does not claim. A `//` is only a comment
    where it starts the statement, because `url(http://example.com)` is a
    value the corpus does use.
    """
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
        stripped = line.lstrip()
        if stripped.startswith("//"):
            continue
        out.append(line)
    return out


rows, seen, got = [], 0, 0
for f in sorted((here / "wpt").glob("*.html")):
    lines = live_lines(f.read_text(errors="replace"))
    text = "\n".join(lines)
    seen += len(CALL.findall(text))
    for m in QUOTED.finditer(text):
        value = json.loads('"' + m.group(3) + '"')
        if "${" in value:
            continue
        rows.append({"valid": m.group(1) == "valid",
                     "property": json.loads('"' + m.group(2) + '"'),
                     "value": value,
                     "file": f.name})
        got += 1

if len(rows) < 500:
    raise SystemExit("extracted too little -- the vendored files changed shape")
(here / "values.json").write_text(
    json.dumps({"rows": rows, "notExtracted": seen - got}, indent=1) + "\n")
print(f"  {len(rows)} assertions from {len(list((here / 'wpt').glob('*.html')))} files, "
      f"{seen - got} built by a loop")
