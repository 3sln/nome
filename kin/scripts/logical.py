#!/usr/bin/env python3
"""Regenerate kin/logicaltable.kin: which physical property each logical one is.

    kin/scripts/logical.py test/props/properties.json > kin/logicaltable.kin

CSS Logical Properties and Values 1 states the pairing and `mdn/data` does not
record it, so this derives it -- and the derivation is a RULE STATED HERE AND
ASSERTED, which is the argument `properties.py` already makes for shorthand
longhand order. The rule is the naming convention the specification uses:

    <family>-<flow-relative side>[-<part>]   ->  <family>-<physical side>[-<part>]
    [min-|max-]<axis>-size                   ->  [min-|max-]<physical axis>

so `margin-block-start` is the `margin` family on the `block-start` side, and
`nome.wm`'s 6.4 table says which physical side that is in a given writing mode
and direction. Nothing here knows which side `block-start` maps to; that is the
point of having the table in one place.

FOUR FAMILIES BREAK THE PATTERN and each is listed rather than guessed:

  * `inset-block-start` is `top`, not `inset-top` -- the physical family is the
    bare `top`/`right`/`bottom`/`left`, which is what CSS 2.1 named them
    before there was an `inset` shorthand.
  * `border-block-start-width` puts the side in the MIDDLE:
    `border-top-width`. So does `-style` and `-color`.
  * `overflow-block` and `overflow-inline` are `overflow-y` and `overflow-x`,
    which is an AXIS mapping and not a side one -- and the physical names are
    x and y rather than horizontal and vertical.
  * `contain-intrinsic-inline-size` is `contain-intrinsic-width`: the family
    is a prefix and the axis word is the suffix.

A LOGICAL SHORTHAND IS NOT IN THIS TABLE. `margin-block` sets two longhands
and is expanded by the cascade before anything asks which physical property it
is, so pairing it with one would be pairing it with two. `properties.py`
already records its longhands; this table is longhands only, and the script
errors if a name it cannot classify as one reaches it.
"""
import html
import json
import os
import re
import sys

raw = json.load(open(sys.argv[1]))
std = {k for k, v in raw.items()
       if v.get("status") == "standard" and not k.startswith("-")}

# --- css-writing-modes-4 ------------------------------------------------------
#
# The second input, and the reason for D751: §7.5 says WHICH properties'
# physical `left` and `right` are line-relative rather than physical, and WHOSE
# writing mode decides. Three lists, in prose, and the distinction between the
# first two is the one a reader never remembers.
WM_SPEC = re.sub(r"\s+", " ",
                 html.unescape(re.sub(r"<[^>]+>", " ",
                                     open(sys.argv[2], encoding="utf-8",
                                          errors="replace").read())))

REF_LINE, REF_OVER = 0, 1          # which pair of sides is substituted
OF_BOX, OF_CONTAINING = 0, 1       # whose writing mode calculates it


def line_relative():
    """§7.5's three lists, read rather than typed."""
    i = WM_SPEC.index("The line-right and line-left directions are calculated")
    body = WM_SPEC[i:i + 2400]
    out = {}

    def props(chunk):
        return re.findall(r"the ([a-z-]+) property", chunk)

    m = re.search(r"with respect to the writing mode of the box and used to "
                  r"interpret the left and right values of the following "
                  r"properties: (.*?)The line-right", body, re.S)
    if m is None:
        sys.exit("logical: §7.5 no longer says which left/right are the box's")
    for n in props(m.group(1)):
        out[n] = (REF_LINE, OF_BOX)

    m = re.search(r"with respect to the writing mode of the containing block "
                  r"of the box and used to interpret the left and right values "
                  r"of the following properties: (.*?)The over and under",
                  body, re.S)
    if m is None:
        sys.exit("logical: §7.5 no longer says which left/right are the "
                 "containing block's")
    for n in props(m.group(1)):
        out[n] = (REF_LINE, OF_CONTAINING)

    # AND THE OTHER AXIS IS PROSE AND NOT A LIST, so it is read as one: `For
    # the vertical-align property, ... For the text-decoration property, ...`
    m = re.search(r"The over and under directions are calculated with respect "
                  r"to the writing mode of the box and used to define the "
                  r"interpretation of (.*?)7\.6", body, re.S)
    if m is None:
        sys.exit("logical: §7.5 no longer says what over and under interpret")
    for n in re.findall(r"For the ([a-z-]+) property", m.group(1)):
        out[n] = (REF_OVER, OF_BOX)

    if not out:
        sys.exit("logical: §7.5's lists came out empty")
    for n in out:
        if n not in raw:
            sys.exit("logical: §7.5 names a property mdn does not have: " + n)
    # THE TWO `left`/`right` LISTS MUST BE DIFFERENT LISTS, which is the whole
    # finding: if a revision merged them this table would say the same thing
    # twice and the distinction it exists to record would be gone.
    box = sorted(n for n, (k, w) in out.items()
                 if k == REF_LINE and w == OF_BOX)
    cb = sorted(n for n, (k, w) in out.items()
                if k == REF_LINE and w == OF_CONTAINING)
    # THIS CHECK CANNOT BE MADE RED BY TODAY'S SPEC, which is what it is for:
    # §7.5 does give two disjoint lists, so deleting it leaves the table
    # identical. It is a refusal about a revision that has not happened -- if
    # the two lists were ever merged, this table would say the same thing twice
    # and the distinction it exists to record would be gone silently.
    if not box or not cb or set(box) & set(cb):
        sys.exit("logical: §7.5's two left/right lists are not two: "
                 + " ".join(box) + " / " + " ".join(cb))
    return out


REFS = line_relative()


def flow_relative_values():
    """Which properties take a flow-relative VALUE, from the vendored syntaxes.

    Only the four explicit side names can be derived: `block`, `inline`,
    `start`, `end`, `over` and `under` are values of other properties too --
    `caret-shape: block`, `text-anchor: start`, `ruby-position: over` -- and
    which axis a bare keyword is about is the property's own business, which
    mdn's syntax does not record. So this finds the unambiguous ones and the
    roadmap names the rest.
    """
    out = {}
    for name in sorted(std):
        syn = raw[name].get("syntax", "")
        for side, code in SIDES.items():
            if re.search(r"(?<![-\w])" + side + r"(?![-\w])", syn):
                out.setdefault(name, []).append((side, code))
    # AND NEITHER CAN THIS ONE, for the same reason and with the same purpose:
    # the day mdn's data gives `caption-side` its css-logical-1 values, or a
    # new property arrives with flow-relative ones, this generator stops
    # instead of quietly emitting rows nothing has read.
    if sorted(out) != ["clear", "float"]:
        sys.exit("logical: the flow-relative value properties changed: "
                 + " ".join(sorted(out)))
    for name, vals in out.items():
        if sorted(v for v, _ in vals) != ["inline-end", "inline-start"]:
            sys.exit("logical: %s's flow-relative values changed: %s"
                     % (name, " ".join(v for v, _ in vals)))
    return out


def longhands(name):
    v = raw[name]["initial"]
    return v if isinstance(v, list) else []


# --- the side and axis codes, in `nome.wm`'s own order ----------------------
#
# These must agree with `nome.wm`'s `lg-*` and `px-*`, and the gate checks
# that they do rather than this script asserting it: a table whose codes
# drifted from the module that reads them would be a table read wrongly.
SIDES = {"block-start": 0, "block-end": 1, "inline-start": 2, "inline-end": 3}
AXES = {"block": 0, "inline": 1}

# --- the families ----------------------------------------------------------
#
# Each entry says how to build the physical name from the physical side. A
# `{}` is where the side goes.
SIDE_FAMILIES = {
    "margin": "margin-{}",
    "padding": "padding-{}",
    "inset": "{}",
    "scroll-margin": "scroll-margin-{}",
    "scroll-padding": "scroll-padding-{}",
    "border-width": "border-{}-width",
    "border-style": "border-{}-style",
    "border-color": "border-{}-color",
    "border": "border-{}",
}
AXIS_FAMILIES = {
    "size": "{}",
    "min-size": "min-{}",
    "max-size": "max-{}",
    "contain-intrinsic-size": "contain-intrinsic-{}",
    "overflow": "overflow-{}",
    "overscroll-behavior": "overscroll-behavior-{}",
}
# The physical word for an axis, per family. `overflow` and
# `overscroll-behavior` name the axes x and y; everything else names the
# extents width and height. Which of the two a logical axis IS depends on the
# writing mode, so the table records BOTH and `nome.logical` picks.
AXIS_WORDS = {
    "overflow": ("y", "x"),                 # block, inline
    "overscroll-behavior": ("y", "x"),
    "size": ("height", "width"),
    "min-size": ("height", "width"),
    "max-size": ("height", "width"),
    "contain-intrinsic-size": ("height", "width"),
}

SIDE_RE = re.compile(r"^(?:(.*)-)?(block|inline)-(start|end)(?:-(width|style|color))?$")
AXIS_RE = re.compile(r"^(min|max)?-?(?:(.*)-)?(block|inline)(?:-(size))?$")

rows = []        # (logical name, family key, kind, side-or-axis code)
skipped = []


def classify(name):
    """The family key and the side or axis this logical longhand names."""
    m = SIDE_RE.match(name)
    if m:
        head, axis, end, part = m.groups()
        side = SIDES["%s-%s" % (axis, end)]
        key = head or "inset"
        if part:
            key = "%s-%s" % (head, part) if head else part
        if key not in SIDE_FAMILIES:
            raise SystemExit("logical.py: no family for %r (key %r)" % (name, key))
        return key, "side", side
    m = AXIS_RE.match(name)
    if m:
        minmax, head, axis, size = m.groups()
        if size:
            key = "size" if not head else "%s-size" % head
            if minmax:
                key = "%s-size" % minmax
        else:
            key = head or ""
        if key not in AXIS_FAMILIES:
            raise SystemExit("logical.py: no family for %r (key %r)" % (name, key))
        return key, "axis", AXES[axis]
    raise SystemExit("logical.py: cannot classify %r" % name)


PAT = re.compile(r"(^|-)(block|inline)(-(start|end))?($|-)")
CORNER = re.compile(r"^corner-(block|inline)-(start|end)-shape$")

for name in sorted(std):
    if not PAT.search(name):
        continue
    if CORNER.match(name):
        # Corner shapes are flow-relative CORNERS, not sides: a corner is two
        # sides and needs 6.5's line-relative mapping as well. Deferred here
        # rather than mis-paired, and the gate says so.
        skipped.append((name, "a flow-relative corner, not a side"))
        continue
    if longhands(name):
        skipped.append((name, "a shorthand; the cascade expands it"))
        continue
    key, kind, code = classify(name)
    if kind == "side":
        # Both physical spellings, so the reader picks by writing mode.
        phys = [SIDE_FAMILIES[key].format(s)
                for s in ("top", "right", "bottom", "left")]
    else:
        lo, hi = AXIS_WORDS[key]
        phys = [AXIS_FAMILIES[key].format(lo), AXIS_FAMILIES[key].format(hi)]
    for p in phys:
        if p not in std:
            raise SystemExit("logical.py: %r maps to %r, which mdn does not "
                             "call standard" % (name, p))
    rows.append((name, key, kind, code, phys))

print(";; GENERATED by kin/scripts/logical.py -- do not edit.")
print(";;")
print(";; Which physical property each logical longhand is, per CSS Logical")
print(";; Properties and Values 1. The pairing is DERIVED from the naming")
print(";; convention the specification uses and asserted against `mdn/data`'s")
print(";; standard-property list: every physical name this table produces is")
print(";; one mdn calls standard, or the generator refuses to run.")
print(";;")
print(";; A ROW IS A LOGICAL PROPERTY AND FOUR PHYSICAL ONES for a side")
print(";; mapping, or TWO for an axis mapping -- because which physical")
print(";; property a logical one is depends on the writing mode, and this")
print(";; table does not know the writing mode. `nome.wm`'s 6.4 table answers")
print(";; that and `nome.logical` puts the two together.")
print(";;")
print(";; %d rows. Skipped, each for a stated reason:" % len(rows))
for n, why in skipped:
    print(";;   %-32s %s" % (n, why))
print("(ns nome.logicaltable")
print("  (:require [nome.lang :refer [I32]]")
print("            [kin.lang :refer [defdata]]))")
print()
print(";; name, name length, kind (0 side / 1 axis), side-or-axis code, then")
print(";; four property-name offsets and lengths -- top right bottom left for")
print(";; a side mapping, and block inline twice over for an axis one -- and")
print(";; then the same five properties as ROWS OF THE PROPERTY TABLE.")
print(";;")
print(";; THE ROWS ARE WHAT A CONSUMER CAN USE. A name is what this table was")
print(";; built to check -- every physical name asserted against mdn's own")
print(";; list -- and it is no use to the cascade, which knows a property by")
print(";; its row. Deriving both here keeps the check and gives the caller")
print(";; something it can act on without a second lookup over a blob it has")
print(";; no `Blob` for. See D561.")
STRIDE = 17
blob = bytearray()
offs = {}


def intern(s):
    if s not in offs:
        offs[s] = len(blob)
        blob.extend(s.encode("ascii"))
    return offs[s]


def draft_names():
    """The draft properties `kin/scripts/draftprops.txt` names, which are in
    the property table and not in mdn/data.

    THIS FILE HOLDS ROWS OF THAT TABLE, so it has to know: a property set that
    is nine names short puts every row after `float-defer` one place out, and
    `margin-top` then reads as the property before it. The gate that found it
    was `bb computed` and the gate that should have is in `bb tables` now.
    """
    here = os.path.dirname(os.path.abspath(__file__))
    out = set()
    with open(os.path.join(here, "draftprops.txt")) as f:
        for line in f:
            line = line.split("#")[0].strip()
            if line:
                out.add(line.split()[0])
    return out


def property_order(props):
    """The same set and order `kin/scripts/properties.py` writes, so a row in
    one table is the same property as that row in the other. Derived the same
    way in both rather than passed between them, exactly as
    `kin/scripts/valuegrammar.py` does it -- and `bb tables` checks the
    tables are the same length."""
    names = {k for k, v in props.items()
             if v.get("status") == "standard" and not k.startswith("-")}
    names.update(draft_names())
    more = True
    while more:
        more = False
        for n in list(names):
            if n not in props:
                continue
            v = props[n]["initial"]
            if isinstance(v, list):
                for x in v:
                    if x not in names and x in props:
                        names.add(x)
                        more = True
    return sorted(names)


ORDER = property_order(raw)
ROW = {n: i for i, n in enumerate(ORDER)}

data = []
for name, key, kind, code, phys in rows:
    if kind == "axis":
        phys = [phys[0], phys[1], phys[0], phys[1]]
    cells = [intern(name), len(name), 0 if kind == "side" else 1, code]
    for p in phys:
        cells.append(intern(p))
        cells.append(len(p))
    # THE PROPERTY TABLE'S ROW FOR EACH, the logical one first. Every one of
    # them is asserted present rather than defaulted: a -1 here would be a
    # consumer silently doing nothing, which is the failure this table
    # exists to make impossible.
    for p in [name] + list(phys):
        assert p in ROW, (name, p)
        cells.append(ROW[p])
    assert len(cells) == STRIDE, (name, len(cells))
    data.append(cells)

# --- §7.5, AND THE VALUES THAT REACH IT ---------------------------------------
#
# COMPUTED BEFORE THE BLOB IS PRINTED, because `intern` appends to it: a value
# name interned after the blob was emitted is an offset past its end, which is
# what the first draft did and what the gate caught on its first run.
VALUES = flow_relative_values()

vrows = []
for name in sorted(VALUES):
    for side, code in sorted(VALUES[name], key=lambda p: p[1]):
        vrows.append((ROW[name], intern(side), len(side), code))

print("(defdata ^:pub logical-rows")
print("  :emitter kin.lang/flat-array")
print("  :stride %d" % STRIDE)
print("  :data [", end="")
for i, cells in enumerate(data):
    print(("\n         " if i else "") + " ".join(str(c) for c in cells), end="")
print("]")
print("  :accessors {^I32 logical-count [^I32 ignored]")
print("              ^I32 logical-at [^I32 ignored ^I32 row ^I32 field]})")
print()
print(";; Every property name, once each, back to back. Shared between rows:")
print(";; `margin-top` is named by `margin-block-start` in one writing mode")
print(";; and by `margin-inline-start` in another, and it is one string.")
print("(defdata ^:pub logical-names")
print("  :emitter kin.lang/flat-array")
# NO :stride. A byte blob is not a table of rows, and omitting the stride is
# what gives the accessor its two-argument form -- the same shape
# `kin/uasheet.kin` uses. Declaring `:stride 1` asks for a row-and-column
# accessor and kin refuses the arity, which is the right refusal.
print("  :data [", end="")
for i, b in enumerate(blob):
    print(("\n         " if i and i % 20 == 0 else (" " if i else "")) + str(b),
          end="")
print("]")
print("  :accessors {^I32 logical-blob-len [^I32 ignored]")
print("              ^I32 logical-name-byte [^I32 ignored ^I32 i]})")

print()
print(";; A PROPERTY THAT TAKES A FLOW-RELATIVE VALUE, one row per value:")
print(";; the property's row of the property table, then the value name's")
print(";; offset and length in the blob above, then its side code.")
print(";;")
print(";; DERIVED FROM THE VENDORED SYNTAXES and asserted to be exactly")
print(";; `float` and `clear` with exactly `inline-start` and `inline-end`:")
print(";; every other flow-relative value is a BARE keyword -- `block`,")
print(";; `inline`, `start`, `end`, `over`, `under` -- which other properties")
print(";; use for other things (`caret-shape: block`, `text-anchor: start`),")
print(";; and which axis a bare one is about is the property's own business")
print(";; that mdn's syntax does not record.")
print("(defdata ^:pub logical-values")
print("  :emitter kin.lang/flat-array")
print("  :stride 4")
print("  :data [", end="")
for i, cells in enumerate(vrows):
    print(("\n         " if i else "") + " ".join(str(c) for c in cells), end="")
print("]")
print("  :accessors {^I32 logical-value-count [^I32 ignored]")
print("              ^I32 logical-value-at [^I32 ignored ^I32 row ^I32 field]})")

rrows = sorted((ROW[n], k, w) for n, (k, w) in REFS.items())
print()
print(";; AND WHOSE WRITING MODE INTERPRETS A PHYSICAL VALUE, from")
print(";; css-writing-modes-4 §7.5: the property's row, which pair of sides")
print(";; is substituted (0 line-left/line-right for `left`/`right`, 1")
print(";; over/under for the line box's `top`/`bottom`), and whose writing")
print(";; mode calculates it (0 the box, 1 the CONTAINING BLOCK).")
print(";;")
print(";; THE THIRD FIELD IS THE POINT. §7.5 gives two lists of properties")
print(";; whose `left` and `right` are line-relative, and they differ only in")
print(";; whose writing mode decides: `text-align` is the box's own, while")
print(";; `float`, `clear` and `caption-side` are its CONTAINING BLOCK's.")
print("(defdata ^:pub logical-refs")
print("  :emitter kin.lang/flat-array")
print("  :stride 3")
print("  :data [", end="")
for i, cells in enumerate(rrows):
    print(("\n         " if i else "") + " ".join(str(c) for c in cells), end="")
print("]")
print("  :accessors {^I32 logical-ref-count [^I32 ignored]")
print("              ^I32 logical-ref-at [^I32 ignored ^I32 row ^I32 field]})")
