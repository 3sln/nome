#!/usr/bin/env python3
"""Turn the vendored WPT files into one JSON the harness can read.

The files are WPT's, verbatim, and they are HTML with JavaScript in them --
neither shape a kin harness can consume. So this reads what each one ASSERTS
and writes it out as data, which is the same thing `test/selectors/extract.mjs`
does and for the same reason: the corpus stays third-party, and what nome
scores against it is derived by a script somebody can check.

Each file becomes a SUITE with its own context, because each declares its own
font size and its own containing block and the rows mean different numbers
under different ones. Two row shapes come out:

  computed  a value and what it computes to, as a `<n>px` string, which the
            harness parses with its own arithmetic.
  equal     two values the file says have the same used value, without saying
            what either one is. The harness resolves both and compares.

WHAT IS NOT EXTRACTED, and it is worth saying plainly: a `test_math_used` call
built inside a JavaScript loop, with a template literal rather than a quoted
string. This script does not run JavaScript. Every file reports how many such
calls it skipped, and the harness prints the total, so the gap is a number
somebody can look at rather than a silence.
"""
import json
import pathlib
import re

here = pathlib.Path(__file__).parent

CALL = re.compile(r"test_(?:math_used|computed_value|length_equals)\(")
QUOTED = re.compile(
    r"test_(?:math_used|computed_value|length_equals)\('([^']*)',\s*'([^']*)'"
    r"(?:\s*,\s*\{([^}]*)\})?")


def counts(text):
    """How many assertions the file makes, and how many are quoted literals."""
    return len(CALL.findall(text)), len(QUOTED.findall(text))


def type_of(opts):
    if not opts:
        return ""
    m = re.search(r"type:\s*'([a-z]+)'", opts)
    return m.group(1) if m else ""


def read_rows(text, font):
    """Every quoted assertion, each carrying the font size in force where it
    was written. THREE OF THE FIVE FILES CHANGE THE FONT SIZE PARTWAY DOWN
    with a line of script, and the rows after the change mean different
    numbers -- so the rows are read in order rather than as a set."""
    rows = []
    for line in text.split("\n"):
        m = re.search(r"style\.fontSize = '(\d+)px'", line)
        if m:
            font = int(m.group(1))
            continue
        m = QUOTED.search(line)
        if m:
            rows.append({"a": m.group(1), "b": m.group(2),
                         "type": type_of(m.group(3)), "font": font})
    return rows


suites = []
skipped = 0

# ---- viewport-units-compute.html: computed values in a 200x100 viewport.
vp = (here / "viewport-units-compute.html").read_text()
iframe = re.search(r"iframe\s*\{\s*width:\s*(\d+)px;\s*height:\s*(\d+)px;", vp)
seen, got = counts(vp)
skipped += seen - got
suites.append({
    "file": "viewport-units-compute.html",
    "mode": "computed",
    "ctx": {"font": 16, "basis": 100,
            "vw": int(iframe.group(1)), "vh": int(iframe.group(2))},
    "rows": read_rows(vp, 16),
})

# ---- absolute-length-units-001.html: `width` and `height` of one rule are
# two spellings of the same length. The file asserts they compute equal.
ab = (here / "absolute-length-units-001.html").read_text()
suites.append({
    "file": "absolute-length-units-001.html",
    "mode": "equal",
    "ctx": {"font": 16, "basis": 100, "vw": 800, "vh": 600},
    "rows": [{"a": m.group(1).strip(), "b": m.group(2).strip(), "type": ""}
             for m in re.finditer(
                 r"#t\d+\s*\{\s*width:\s*([^;]+);\s*height:\s*([^;]+);\s*\}", ab)],
})

# ---- minmax-length-computed.html: the font size is declared in the markup
# and changed twice by a line of script, so the rows are read in order and
# each carries the size in force where it was written.
mm = (here / "minmax-length-computed.html").read_text()
seen, got = counts(mm)
skipped += seen - got
font = int(re.search(r'id="container"\s+style="font-size:\s*(\d+)px"', mm).group(1))
suites.append({
    "file": "minmax-length-computed.html",
    "mode": "equal",
    "ctx": {"font": font, "basis": 100, "vw": 800, "vh": 600},
    "rows": read_rows(mm, font),
})

# ---- round-mod-rem and signs-abs: each declares its own containing block,
# which is what a percentage in them resolves against.
for name in ("round-mod-rem-computed.html", "signs-abs-computed.html"):
    text = (here / name).read_text()
    seen, got = counts(text)
    skipped += seen - got
    width = re.search(r"width:\s*(\d+)px", text)
    size = re.search(r"font-size:\s*(\d+)px", text)
    suites.append({
        "file": name,
        "mode": "equal",
        "ctx": {"font": int(size.group(1)) if size else 16,
                "basis": int(width.group(1)) if width else 100,
                "vw": 800, "vh": 600},
        "rows": read_rows(text, int(size.group(1)) if size else 16),
    })

total = sum(len(s["rows"]) for s in suites)
if total < 200:
    raise SystemExit("extracted too little -- the vendored files changed shape")
(here / "lengths.json").write_text(
    json.dumps({"suites": suites, "notExtracted": skipped}, indent=1) + "\n")
print(f"  {total} rows from {len(suites)} files, {skipped} built by a loop")
