#!/usr/bin/env python3
"""Ask a browser what each colour is in each space, and write it down.

    test/color4/chromeconv.py > test/color4/chromeconv.json

css-color-4 §14 specifies the conversions as arithmetic, so a browser is
not the AUTHORITY here the way it is for a serialisation -- D375's rule
cuts the other way when the specification has already answered. What a
browser is, is a second implementation of the same arithmetic in floating
point, and the only thing that can say whether an integer engine's answers
are where they should be rather than merely self-consistent.

SO THIS CORPUS BOUNDS AND DOES NOT SETTLE. Chrome prints six significant
digits out of doubles; nome answers in integers at 2^24. Where they differ
in the last place, neither is wrong, and the gate says so by stating an
error rather than counting a match.

THE ORACLE IS `color-mix`, which is the only way CSS has of asking for a
conversion: `color-mix(in lab, C 100%, C 0%)` is C in Lab and nothing else.
Every row here is one of those, read back out of `getComputedStyle`.
"""
import json
import os
import re
import subprocess
import sys
import tempfile

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome")

SPACES = ["srgb", "srgb-linear", "display-p3", "display-p3-linear",
          "a98-rgb", "prophoto-rgb", "rec2020", "xyz-d50", "xyz-d65",
          "lab", "lch", "oklab", "oklch"]

# SOURCES IN EVERY KIND OF SPACE, because a conversion out of Lab is not
# the conversion into it run backwards: they meet different halves of the
# transfer functions and different sides of the white point.
SOURCES = [
    ("srgb", [0, 0, 0]), ("srgb", [1, 1, 1]), ("srgb", [1, 0, 0]),
    ("srgb", [0, 1, 0]), ("srgb", [0, 0, 1]), ("srgb", [0.5, 0.5, 0.5]),
    ("srgb", [0.2, 0.4, 0.6]), ("srgb", [0.03, 0.03, 0.03]),
    ("srgb", [0.9, 0.1, 0.35]), ("srgb", [1, 0.5, 0]),
    ("srgb", [0.004, 0.002, 0.001]),
    ("srgb-linear", [0.1, 0.5, 0.9]),
    ("display-p3-linear", [0.2, 0.6, 0.3]),
    ("display-p3", [0.2, 0.7, 0.4]), ("display-p3", [1, 0, 0]),
    ("a98-rgb", [0.4, 0.5, 0.6]),
    ("prophoto-rgb", [0.3, 0.6, 0.2]),
    ("rec2020", [0.8, 0.2, 0.1]),
    ("xyz-d65", [0.3, 0.4, 0.5]),
    ("xyz-d50", [0.2, 0.3, 0.4]),
    ("lab", [50, 20, -30]), ("lab", [95, -5, 8]), ("lab", [5, 40, -60]),
    ("lch", [60, 40, 200]), ("lch", [30, 100, 305]),
    ("oklab", [0.5, -0.1, 0.05]),
    ("oklch", [0.7, 0.15, 30]), ("oklch", [0.45, 0.31, 264]),
]


def spell(space, v):
    def n(x):
        return ("%.10g" % x)
    if space == "lab":
        return "lab(%s %s %s)" % (n(v[0]), n(v[1]), n(v[2]))
    if space == "lch":
        return "lch(%s %s %s)" % (n(v[0]), n(v[1]), n(v[2]))
    if space == "oklab":
        return "oklab(%s %s %s)" % (n(v[0]), n(v[1]), n(v[2]))
    if space == "oklch":
        return "oklch(%s %s %s)" % (n(v[0]), n(v[1]), n(v[2]))
    return "color(%s %s %s %s)" % (space, n(v[0]), n(v[1]), n(v[2]))


COMP = re.compile(r"none|-?\d+(?:\.\d+)?(?:e[-+]?\d+)?", re.I)


def comps(text):
    """Three components, with `none` as null.

    A COMPONENT CAN BE `none` AND IT IS NOT AN ERROR. css-color-4 makes a
    polar hue POWERLESS when the chroma is nothing, and Chrome writes that
    back as `none` -- `lch(0 0 none)` for black. Nine rows here are like
    that, and they are the corpus's own statement of a rule the arithmetic
    cannot make: nought is a number and `none` is not, so an integer
    engine answers nought and a law says the two mean the same thing
    there."""
    out = []
    for x in COMP.findall(text)[:3]:
        out.append(None if x.lower() == "none" else float(x))
    return out


def parse(text):
    """Chrome answers `color(<space> a b c)` or `<fn>(a b c)`."""
    text = text.strip()
    m = re.match(r"color\(\s*([a-z0-9-]+)\s+(.*)\)$", text)
    if m:
        return m.group(1), comps(m.group(2))
    m = re.match(r"(lab|lch|oklab|oklch)\((.*)\)$", text)
    if m:
        return m.group(1), comps(m.group(2))
    return None, None


def main():
    pairs = []
    for space, v in SOURCES:
        for target in SPACES:
            pairs.append((space, v, target))
    js = json.dumps([[spell(s, v), t] for s, v, t in pairs])
    html = """<!doctype html><html><body><div id="a"></div><script>
const pairs = %s;
const el = document.getElementById("a"), out = [];
for (const [c, sp] of pairs) {
  el.style.color = "";
  el.style.color = "color-mix(in " + sp + ", " + c + " 100%%, " + c + " 0%%)";
  out.push(getComputedStyle(el).color);
}
const pre = document.createElement("pre"); pre.id = "out";
pre.textContent = out.join("\\n"); document.body.appendChild(pre);
</script></body></html>""" % js
    d = tempfile.mkdtemp()
    path = os.path.join(d, "conv.html")
    with open(path, "w") as f:
        f.write(html)
    dom = subprocess.run(
        [CHROME, "--headless", "--disable-features=MacAppCodeSignClone", "--disable-gpu", "--virtual-time-budget=4000",
         "--dump-dom", "file://" + path],
        capture_output=True, text=True).stdout
    m = re.search(r'<pre id="out">(.*?)</pre>', dom, re.S)
    if not m:
        sys.stderr.write("no answer from the browser\n")
        sys.exit(1)
    lines = [x.strip() for x in m.group(1).split("\n")]
    if len(lines) != len(pairs):
        sys.stderr.write("asked %d and heard %d\n" % (len(pairs),
                                                      len(lines)))
        sys.exit(1)
    rows, dropped = [], 0
    for (space, v, target), answer in zip(pairs, lines):
        got, nums = parse(answer)
        if got is None or len(nums) != 3:
            dropped += 1
            sys.stderr.write("  unparsed %s -> %s: %s\n" %
                             (spell(space, v), target, answer))
            continue
        # THE SPACE IT ANSWERS IN IS PART OF THE ANSWER. `xyz` and
        # `xyz-d65` are the same space under two names and Chrome picks
        # one; anything else coming back in the wrong space is a row
        # that means something other than what it was asked.
        if got != target and not (got == "xyz-d65" and target == "xyz"):
            dropped += 1
            sys.stderr.write("  wrong space %s -> %s: %s\n" %
                             (spell(space, v), target, answer))
            continue
        rows.append({"from": space, "in": v, "to": target, "out": nums})
    out = {
        "note": ("Generated by test/color4/chromeconv.py. Each row is"
                 " `color-mix(in <to>, C 100%, C 0%)` read back out of"
                 " getComputedStyle, which is the only way CSS has of"
                 " asking for a conversion. It BOUNDS rather than"
                 " settles: Chrome prints six significant digits out of"
                 " doubles and nome answers in integers at 2^24."),
        "spaces": SPACES,
        "dropped": dropped,
        "rows": rows,
    }
    print(json.dumps(out, indent=1, sort_keys=True))


main()
