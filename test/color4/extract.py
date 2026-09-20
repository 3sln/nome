#!/usr/bin/env python3
"""Pull the colour rows out of WPT's computed-value tests.

    test/color4/extract.py > test/color4/color4.json

The files in `wpt/` are vendored verbatim and are HTML that a browser runs.
Each says the same thing in two shapes:

    tests = [ ["hwb(120 30% 50%)", "rgb(77, 128, 77)", "a description"], ... ]
    test_computed_value("color", "rgb(2, 3, 4)")
    test_computed_value("color", "#234", "rgb(34, 51, 68)")

A `test_computed_value` with no expectation means the value computes to
itself, and an expectation may be a LIST rather than a string -- WPT allows
more than one acceptable serialisation, which is why
`["rgb(2.5, 3.4, 4.6)", ["rgb(3, 3, 5)", "rgb(2.5, 3.4, 4.6)"]]` is one row
and not two. A regex reads that as a row whose input is `rgb(3, 3, 5)`, which
is why the arrays are SCANNED rather than matched.

WHAT IS LEFT OUT IS LEFT OUT BY CATEGORY, WITH A COUNT that `bb color` prints
on every run -- an exclusion that is invisible is a corpus chosen to agree
with the implementation. The categories:

  * `none`, the MISSING COMPONENT. Color 4 carries "this channel was not
    given" all the way through computation -- `hsl(none none none)` computes
    to `hsl(none none none)` and `rgb(128 none none)` to
    `color(srgb 0.50196078 none none)` -- so scoring one needs a missing mask
    on nome's answer AND a serialiser for the non-legacy spaces.
  * the Lab and OKLab families, `lab()`, `lch()`, `oklab()` and `oklch()`.
    These compute to THEMSELVES -- every row in `color-computed-lab.html` has
    its expectation in the same space as its input -- so they need no
    conversion at all, only a colour carried in a space that is not sRGB.
  * an expectation in another colour space -- every `color()` keyword but
    `srgb`, and the Lab/OKLab family, and `color-mix()` -- which needs the
    conversions. `color(srgb ...)` is NOT one of them: it is how an sRGB
    colour with a missing component is written, and nome answers it.
  * a relative length or a container query unit in the input, which needs the
    cascade's resolution context and therefore P2.17.
  * `currentcolor`, whose expectation is the INHERITED colour and not a parse
    -- the container sets `color: rgb(255, 0, 0)` and the row asks what that
    computes to. `parse-color` answers `currentcolor`, correctly, and the
    question belongs to the cascade.
  * `var()`, which needs custom property substitution and therefore P2.18.

Rows nome answers differently ON PURPOSE are not here; they are named one by
one in `exclusions.txt`, which is the file for a divergence rather than a
gap.
"""

import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
WPT = os.path.join(HERE, "wpt")

ESCAPES = {"n": "\n", "t": "\t", "r": "\r", "b": "\b", "f": "\f",
           "v": "\v", "0": "\0", "\\": "\\", "'": "'", '"': '"', "`": "`",
           "\n": ""}


class Scan:
    """Just enough of a JavaScript reader to walk an array of arrays."""

    def __init__(self, text, at):
        self.s = text
        self.i = at

    def space(self):
        while self.i < len(self.s):
            c = self.s[self.i]
            if c in " \t\r\n":
                self.i += 1
            elif self.s.startswith("//", self.i):
                self.i = self.s.find("\n", self.i)
                if self.i < 0:
                    self.i = len(self.s)
            elif self.s.startswith("/*", self.i):
                j = self.s.find("*/", self.i)
                self.i = len(self.s) if j < 0 else j + 2
            else:
                return

    def string(self):
        q = self.s[self.i]
        self.i += 1
        out = []
        while self.i < len(self.s) and self.s[self.i] != q:
            c = self.s[self.i]
            if c == "\\":
                self.i += 1
                e = self.s[self.i]
                if e == "u":
                    out.append(chr(int(self.s[self.i + 1:self.i + 5], 16)))
                    self.i += 4
                else:
                    out.append(ESCAPES.get(e, e))
            else:
                out.append(c)
            self.i += 1
        self.i += 1
        return "".join(out)

    def value(self):
        """A string, an array of them, or None for anything else."""
        self.space()
        if self.i >= len(self.s):
            return None
        c = self.s[self.i]
        if c in "\"'`":
            return self.string()
        if c == "[":
            self.i += 1
            out = []
            while True:
                self.space()
                if self.i >= len(self.s):
                    return out
                if self.s[self.i] == "]":
                    self.i += 1
                    return out
                if self.s[self.i] == ",":
                    self.i += 1
                    continue
                v = self.value()
                if v is None:
                    return out
                out.append(v)
        # Anything else -- an identifier, a number, a template with a
        # substitution -- is read to the next comma or bracket and dropped.
        depth = 0
        while self.i < len(self.s):
            c = self.s[self.i]
            if c in "([{":
                depth += 1
            elif c in ")]}":
                if depth == 0:
                    break
                depth -= 1
            elif c == "," and depth == 0:
                break
            self.i += 1
        return None


def want_of(v):
    """An expectation, as the list of serialisations WPT will accept."""
    if v is None:
        return None
    if isinstance(v, str):
        return [v]
    return [x for x in v if isinstance(x, str)]


def rows_of(text):
    """Every (input, [expected]) the file states, in source order."""
    out = []
    for m in re.finditer(r"\btests\s*=\s*\[", text):
        sc = Scan(text, m.end() - 1)
        for row in sc.value() or []:
            if isinstance(row, list) and len(row) >= 2:
                got = row[0]
                if isinstance(got, str):
                    out.append((m.start(), got, want_of(row[1])))
    for m in re.finditer(r'test_computed_value\(\s*"color"\s*,', text):
        sc = Scan(text, m.end())
        got = sc.value()
        if not isinstance(got, str):
            continue
        sc.space()
        want = None
        if sc.i < len(sc.s) and sc.s[sc.i] == ",":
            sc.i += 1
            want = want_of(sc.value())
        out.append((m.start(), got, want if want else [got]))
    out.sort(key=lambda r: r[0])
    return [(a, b) for _, a, b in out]


# A CONTAINER unit, which the length context has no slot for. Font-relative
# and viewport-relative units are no longer a reason to defer: the cascade
# resolves them and `kin/scripts/color.go` supplies the 16px context these
# tests were written under. Container units need a container query, which is
# P2.19's, so they are still held back -- and named as what they are rather
# than lumped in with lengths in general.
CONTAINER = re.compile(r"\b\d*\.?\d+cq[whibm]\b")

# TWO THINGS THE MATH LAYER CANNOT SAY, and both are properties of the input
# rather than of whether it happens to pass.
#
# NOTHING IS DEFERRED FOR A MATH FUNCTION'S TYPE ANY MORE. The math layer had
# a number and a length; it now has a percentage and an angle too, which is
# what these rows were waiting on. A percentage with a basis still resolves to
# a length, so nothing that had one changed; without a basis it stays a
# percentage, which is what a colour channel needs, since a channel's basis is
# its own range and is not a length.

# `hsl()` and `hwb()` take their SATURATION and LIGHTNESS (and `hwb()` its
# whiteness and blackness) as bare numbers only in Color 4, which this build
# deliberately does not do yet -- `hsl(0, 0, 0)` being invalid is what part of
# the Color 3 corpus checks.
#
# A math function in the HUE position is no longer a reason to defer:
# `hue-degrees` evaluates one and takes an angle or a number.
#
# THE COMPONENTS ARE SCANNED, NOT MATCHED. Two regex attempts got this wrong
# in opposite directions -- one matched any numeral anywhere inside an `hsl()`
# and swallowed 2791 rows, the next counted parens to a fixed depth and missed
# `calc(50 + (sign(1em - 10px) * 10))`, which is three deep. Balanced
# delimiters are not a regular language; a counter is four lines.
# `color(srgb ...)` IS NOT ANOTHER SPACE. It is how Color 4 writes an sRGB
# colour that has a missing component, because the legacy form cannot express
# one -- `rgb(128 none none)` computes to `color(srgb 0.50196078 none none)`.
# Deferring it deferred sixteen rows that nome answers exactly, sRGB being the
# space it already has. Every OTHER `color()` keyword is a conversion and is
# deferred; so are the Lab and OKLab families and `color-mix()`.
# THE LAB AND OKLAB FAMILIES COMPUTE TO THEMSELVES. Every one of
# `color-computed-lab.html`'s 128 rows has its expectation in the SAME space
# as its input -- `lab(50 -20 0)` computes to `lab(50 -20 0)` -- so none of
# them needs a conversion, a cube root or the sRGB transfer function. What
# they need is for a colour to be carried in a space that is not sRGB, which
# is the `none` work's nine-cell answer with four more space tags. Deferred
# until it has them, and named for what it is rather than lumped in with the
# conversions.
LAB_FAMILY = re.compile(r"\b(?:lab|lch|oklab|oklch)\(")

OTHER_SPACE = re.compile(
    r"\bcolor\(\s*(?!srgb[\s)])|\b(?:lab|lch|oklab|oklch|color-mix)\(")


def polar_numbers(v):
    """Whether an hsl() or hwb() writes bare numbers where a percentage
    could go.

    NOTHING DEFERS ON THIS ANY MORE.  Color 4 widened both functions to
    take `<percentage> | <number>` in the space-separated syntax, and
    nome does too, so the six rows this used to hold back are scored.
    It is kept because it is the only place the rule is written down as
    a test rather than as prose, and because a future widening -- `rgb()`
    mixing numbers and percentages is the other half -- will want it.
    """
    m = re.search(r"\b(?:hsla?|hwb)\(", v)
    if not m:
        return False
    parts, depth, cur = [], 0, ""
    for ch in v[m.end():]:
        if ch in "([":
            depth += 1
        elif ch in ")]":
            if depth == 0:
                break
            depth -= 1
        if depth == 0 and (ch in ",/" or ch.isspace()):
            if cur.strip():
                parts.append(cur.strip())
            cur = ""
            continue
        cur += ch
    if cur.strip():
        parts.append(cur.strip())
    # The second and third components are saturation and lightness. Bare
    # means no `%`, and a numeral rather than a keyword like `none`.
    return (len(parts) >= 3
            and all(re.fullmatch(r"[\d.]+", x) for x in parts[1:3]))


def main():
    rows = []
    deferred = {}
    seen = set()

    def defer(why):
        # THE ROWS AND NOT A COUNT. A deferral that records only how many
        # rows it swallowed cannot be audited: the roadmap claimed for a
        # long time that nothing in the corpus reached Color 4's wider
        # `hsl()`, while this file was quietly counting six rows that did,
        # and there was no way to see them without editing this script.
        deferred.setdefault(why, []).append({"in": got, "want": want})

    for name in sorted(os.listdir(WPT)):
        if not name.endswith(".html"):
            continue
        text = open(os.path.join(WPT, name), encoding="utf-8").read()
        for got, want in rows_of(text):
            if not want or got in seen:
                continue
            seen.add(got)
            joined = got + " " + " ".join(want)
            if CONTAINER.search(got):
                defer("a container unit, which needs P2.19")
            elif got.lower().lstrip("/*").strip().startswith("currentcolor"):
                defer("`currentcolor`, whose answer is the inherited colour")
            elif "var(" in got:
                defer("`var()`, which needs P2.18")
            elif LAB_FAMILY.search(joined):
                defer("the Lab and OKLab families, which need a colour "
                      "carried in a space that is not sRGB")
            elif OTHER_SPACE.search(joined):
                defer("another colour space, which needs the conversions")
            else:
                rows.append({"in": got, "want": want})

    json.dump({"rows": rows, "deferred": deferred}, sys.stdout, indent=0)
    sys.stdout.write("\n")
    print("  %d rows, %d deferred" % (len(rows),
                                      sum(len(v) for v in deferred.values())),
          file=sys.stderr)


if __name__ == "__main__":
    main()
