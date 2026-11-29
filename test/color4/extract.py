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
  * RELATIVE COLOUR SYNTAX, `rgb(from red r g b)`, which binds the origin
    colour's components as keywords inside the function -- a parser change
    rather than an arithmetic one, and the only place in the `<color>`
    grammar where an identifier means a number.
  * a relative length or a container query unit in the input, which needs the
    cascade's resolution context and therefore P2.17.
  * `currentcolor`, whose expectation is the INHERITED colour and not a parse
    -- the container sets `color: rgb(255, 0, 0)` and the row asks what that
    computes to. `parse-color` answers `currentcolor`, correctly; the
    question is the cascade's, and it is ANSWERED THERE: `bb absolute`
    transcribes this row into a document, because only a document has the
    container the row is really about. Resolving it here would mean the
    harness applying the rule rather than the engine.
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


# A `for (const X of [ … ]) { … }` LOOP, which several of these files use to
# say the same thirty rows about seven colour spaces. Until this existed the
# extractor walked straight past them: `color-computed-color-function.html`
# offered 179 rows and actually states 468, and the three biggest files left
# are built the same way.
#
# THE EXPANSION IS TEXTUAL AND DELIBERATELY NARROW. It repeats the body once
# per item with `${X}` replaced, and it evaluates ONE other form, because one
# other form is present:
#
#     const resultColorSpace = colorSpace == "xyz" ? "xyz-d65" : colorSpace;
#
# That line is not decoration -- it is where the corpus says `color(xyz …)`
# SERIALISES AS `color(xyz-d65 …)`, the `xyz` keyword being an alias. Dropping
# the loop would have dropped the only statement of that rule along with 72
# rows.
#
# AND ANYTHING ELSE IS LEFT UNSUBSTITUTED ON PURPOSE. A row that still holds a
# `${…}` after this is not a row; `main` drops it and counts it by name. The
# alternative -- emitting `color(${resultColorSpace} 0 0 0)` as a literal --
# would put a string that is not CSS into the corpus and score nome on
# whatever it happened to do with nonsense.
LOOP = re.compile(r"for\s*\(\s*const\s+(\w+)\s+of\s*\[(.*?)\]\s*\)\s*\{")
TERNARY = re.compile(
    r"""\s*const\s+(\w+)\s*=\s*(\w+)\s*==\s*(["'])(.*?)\3\s*\?"""
    r"""\s*(["'])(.*?)\5\s*:\s*(\w+)\s*;?\s*""")


def block_at(text, open_brace):
    """The text between `open_brace` and the `}` that closes it."""
    depth, i = 0, open_brace
    while i < len(text):
        if text[i] == "{":
            depth += 1
        elif text[i] == "}":
            depth -= 1
            if depth == 0:
                return text[open_brace + 1:i], i + 1
        i += 1
    return text[open_brace + 1:], len(text)


def expand_loops(text):
    """Every `for (const X of [ … ])` unrolled, innermost text untouched."""
    out, at = [], 0
    while True:
        m = LOOP.search(text, at)
        if not m:
            out.append(text[at:])
            return "".join(out)
        out.append(text[at:m.start()])
        body, after = block_at(text, m.end() - 1)
        # THE ARRAY IS SCANNED AND NOT SPLIT, because one of its items has
        # a COMMA INSIDE IT: `["", "in oklab, "]` is two items and a naive
        # `split(",")` makes three, two of which are not CSS. It cost this
        # extractor 489 of `color-computed-color-mix-function.html`'s 1000
        # rows and turned the rest into `color-mix(in oklaboklab(…)`, which
        # is the failure a template left unsubstituted is guarded against
        # one paragraph below -- arriving through the door that was not.
        items = [x for x in (Scan(text, text.index("[", m.start()))
                             .value() or []) if isinstance(x, str)]
        for item in items:
            piece = body
            t = TERNARY.match(piece)
            if t and t.group(2) == m.group(1) and t.group(7) == m.group(1):
                other = t.group(6) if item == t.group(4) else item
                piece = piece[t.end():].replace("${%s}" % t.group(1), other)
            out.append(piece.replace("${%s}" % m.group(1), item))
        at = after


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
                    out.append((m.start(), got, want_of(row[1]), 0.0))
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
        out.append((m.start(), got, want if want else [got], 0.0))
    # AND `fuzzy_test_computed_color`, WHICH IS THE OTHER HALF OF THE
    # CORPUS. Four of WPT's Color 4 files state every one of their rows
    # with it, which is why they read as unvendored rather than unscored:
    # this function looked only for the call above.
    #
    #     fuzzy_test_computed_color(specified, computed, epsilon)
    #
    # `css/support/color-testcommon.js` compares such a row by stripping
    # the numbers out of both serialisations, comparing the SKELETONS
    # exactly, and comparing the numbers with `assert_array_approx_equals`
    # at an epsilon DEFAULTING TO 0.01 -- because, in its own words,
    # `color-mix` and relative colour syntax "perform float arithmetic on
    # color channels". So the corpus scores itself with a tolerance, and a
    # row carries that tolerance here rather than being scored exactly by
    # a harness that did not know.
    #
    # A ONE-ARGUMENT CALL IS NOT FUZZY AT ALL. The helper falls through to
    # `test_computed_value` when no expectation is given, `fuzziness being
    # unnecessary` -- so such a row computes to itself and is scored
    # exactly, and its epsilon here is nought.
    for m in re.finditer(r'\bfuzzy_test_computed_color\(', text):
        sc = Scan(text, m.end())
        got = sc.value()
        if not isinstance(got, str):
            continue
        sc.space()
        want, eps = None, 0.01
        if sc.i < len(sc.s) and sc.s[sc.i] == ",":
            sc.i += 1
            want = want_of(sc.value())
            sc.space()
            if sc.i < len(sc.s) and sc.s[sc.i] == ",":
                sc.i += 1
                at = sc.i
                sc.value()
                try:
                    eps = float(sc.s[at:sc.i].strip().rstrip(")").strip())
                except ValueError:
                    pass
        out.append((m.start(), got, want if want else [got],
                    eps if want else 0.0))
    out.sort(key=lambda r: r[0])
    return [(a, b, c) for _, a, b, c in out]


# A CONTAINER unit, which the length context has no slot for. Font-relative
# and viewport-relative units are no longer a reason to defer: the cascade
# resolves them and `kin/scripts/color.go` supplies the 16px context these
# tests were written under. Container units need a container query, which is
# P2.19's. B24 (D1400): such a row carries its container's width (`cq`, from
# the script's `#container` width), which `color.go` puts in the context.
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
# WHAT IS LEFT IS `color-mix()` AND NOTHING ELSE. This used to hold every
# `color()` keyword but `srgb`, and then every one but the ten; it holds none
# of them now, because `color-function` answers all ten out of one table.
OTHER_SPACE = re.compile(r"(?!)")
# WHAT IS LEFT IS RELATIVE COLOUR SYNTAX AND NOTHING ELSE. `color-mix()` used
# to be here and is not any more: `nome.cssvalues` answers it out of
# `nome.mix`. `from` binds the origin colour's components as keywords INSIDE
# the function -- `rgb(from red r g b)` -- which is a parser change rather
# than an arithmetic one, and the only place in the `<color>` grammar where
# an identifier means a number.
#
# THE PREDICATE IS THE KEYWORD AND A SPACE, not the bare word: `from` is a
# valid custom identifier elsewhere and `lab(from ...)` is the only shape
# this needs to see.
RELATIVE = re.compile(r"\(\s*from\s")

# `light-dark()`, whose answer is the USED COLOUR SCHEME and not a parse: it
# picks one of its two arguments by what `color-scheme` resolved to, which is
# the cascade's question and not this layer's.
LIGHT_DARK = re.compile(r"\blight-dark\(")

# And CSS Values 4's exponential and trigonometric functions, which
# `nome.mathfn` HAS and the shunting yard does not call: `math-name` knows
# `calc`, `min`, `max`, `clamp`, `round`, `mod`, `rem`, `abs` and `sign` and
# stops there, so `calc(sin(pi / 4) * 100)` is refused by the parser and not
# by the arithmetic. What stands between them is a scale -- `nome.mathfn`
# works at 65536 and the value layer at a million -- and that is its own
# item under P2.11.
EXPONENT = re.compile(
    r"\b(pow|sqrt|hypot|log|exp|sin|cos|tan|asin|acos|atan|atan2)\(")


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


WIDTH = re.compile(r'getElementById\("container"\)\.style\.width\s*=\s*"(\d+)px"')


def container_width(text, got):
    # The last `#container` width the script set before the row's call.
    at = text.find(json.dumps(got)[1:-1])
    if at < 0:
        return None
    found = None
    for m in WIDTH.finditer(text, 0, at):
        found = int(m.group(1))
    return found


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
        text = expand_loops(open(os.path.join(WPT, name),
                                 encoding="utf-8").read())
        for got, want, eps in rows_of(text):
            if not want or got in seen:
                continue
            if "${" in got or any("${" in w for w in want):
                defer("a template the extractor does not evaluate")
                continue
            seen.add(got)
            joined = got + " " + " ".join(want)
            if CONTAINER.search(got):
                # B24 (D1400): the row's container is WPT's `#container`,
                # whose width the script sets just before the row is asked;
                # the row carries it and `color.go` gives the context it.
                cq = container_width(text, got)
                if cq is None:
                    defer("a container unit whose container has no width")
                else:
                    rows.append({"in": got, "want": want, "cq": cq})
            elif got.lower().lstrip("/*").strip().startswith("currentcolor"):
                defer("`currentcolor`, whose answer is the inherited colour"
                      " -- asked of a document in `bb absolute`")
            elif "var(" in got:
                defer("`var()`, which needs P2.18")
            elif OTHER_SPACE.search(joined):
                defer("`color-mix()`, which needs the conversions")
            elif LIGHT_DARK.search(got):
                defer("`light-dark()`, which needs the used colour scheme")
            else:
                row = {"in": got, "want": want}
                if eps:
                    row["eps"] = eps
                rows.append(row)

    json.dump({"rows": rows, "deferred": deferred}, sys.stdout, indent=0)
    sys.stdout.write("\n")
    print("  %d rows, %d deferred" % (len(rows),
                                      sum(len(v) for v in deferred.values())),
          file=sys.stderr)


if __name__ == "__main__":
    main()
