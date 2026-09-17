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

rows, seen, got = [], 0, 0
for f in sorted((here / "wpt").glob("*.html")):
    text = f.read_text(errors="replace")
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
