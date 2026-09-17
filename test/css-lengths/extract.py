#!/usr/bin/env python3
"""Turn the two vendored WPT files into one JSON the harness can read.

The files are WPT's, verbatim, and they are HTML with JavaScript in them --
neither shape a kin harness can consume. So this reads what each one ASSERTS
and writes it out as data, which is the same thing `test/selectors/extract.mjs`
does and for the same reason: the corpus stays third-party, and what nome
scores against it is derived by a script somebody can check.

Two different assertions come out, because the two files make two:

  computed  `viewport-units-compute.html` says what a value COMPUTES TO in a
            200x100 viewport -- `('100vw', '200px')`. The viewport is the
            iframe's size, declared in the file's own stylesheet.

  equal     `absolute-length-units-001.html` says two lengths are THE SAME,
            without saying what either one is -- `96px` and `2.54cm`. Seven
            pairs that chain every absolute unit to the pixel.
"""
import json
import pathlib
import re

here = pathlib.Path(__file__).parent

vp = (here / "viewport-units-compute.html").read_text()
computed = [[m.group(1), m.group(2)] for m in
            re.finditer(r"test_computed_value\('([^']*)',\s*'([^']*)'\)", vp)]

# The viewport is the iframe's declared size, which the file states once.
iframe = re.search(r"iframe\s*\{\s*width:\s*(\d+)px;\s*height:\s*(\d+)px;", vp)

ab = (here / "absolute-length-units-001.html").read_text()
equal = [[m.group(1).strip(), m.group(2).strip()] for m in
         re.finditer(r"#t\d+\s*\{\s*width:\s*([^;]+);\s*height:\s*([^;]+);\s*\}", ab)]

out = {
    "viewport": {"width": int(iframe.group(1)), "height": int(iframe.group(2))},
    "computed": computed,
    "equal": equal,
}
if not computed or not equal:
    raise SystemExit("extracted nothing -- the vendored files changed shape")
(here / "lengths.json").write_text(json.dumps(out, indent=1) + "\n")
print(f"  {len(computed)} computed, {len(equal)} equal")
