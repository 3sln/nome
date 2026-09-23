#!/usr/bin/env python3
"""Regenerate kin/props.kin from mdn/data's CSS property list.

    kin/scripts/properties.py test/props/properties.json > kin/props.kin

THE TABLE COMES FROM A PUBLISHED DATA FILE, not from a list typed here, which
is the argument every other table in this project makes. The source is
`mdn/data`'s `css/properties.json` rather than w3c/webref's per-spec data, and
the reason is one field: webref is generated from the specs and is the better
authority on a property's GRAMMAR, but it does not record which longhands a
shorthand expands into -- that fact lives in spec prose. mdn/data records it,
as an array in the `initial` field, and a cascade cannot expand `margin: 1px`
without it.

WHICH PROPERTIES: every one mdn marks `standard` and does not prefix, plus the
transitive closure of every longhand any of those name. The closure is not
optional -- `font` expands into `font-stretch`, which mdn marks obsolete
because the spec renamed it, and a shorthand whose longhand is missing is a
shorthand that cannot be expanded.
"""
import json
import re
import sys

raw = json.load(open(sys.argv[1]))


def named_operands(name):
    """The longhands a `A || B || ...` syntax names OUTRIGHT, or None.

    `<'text-decoration-line'>` names a property; `<line-width>` names a type.
    Only the first form is a list of longhands.
    """
    syn = syntax_of(name)
    if not ANY_SYNTAX.fullmatch(syn):
        return None
    ops = [o.strip()[1:-1] for o in syn.split("||")]
    if not all(o.startswith("'") for o in ops):
        return None
    return [o.strip("'") for o in ops]


def longhands(name):
    """Which longhands a shorthand names.

    mdn's `initial` array is the source, and it CAN GO STALE while the same
    file's `syntax` field does not: `text-decoration` is
    `<'text-decoration-line'> || <'text-decoration-style'> ||
    <'text-decoration-color'> || <'text-decoration-thickness'>` and the array
    lists three, having never gained the fourth. A `||` syntax whose operands
    NAME properties is a longhand list stated outright, so it is preferred --
    but only when it is a SUPERSET of the array, so this can add a longhand
    the array forgot and can never contradict one it has.
    """
    v = raw[name]["initial"]
    mdn = v if isinstance(v, list) else []
    if not mdn:
        return []
    named = named_operands(name)
    if named and set(named) >= set(mdn) and all(x in raw for x in named):
        return named
    return mdn


# --- the SHAPE of a shorthand, and the ORDER of its longhands ---------------
#
# mdn records WHICH longhands a shorthand names. It does not record in WHAT
# ORDER a multi-value shorthand assigns to them, and its array is not that
# order: `margin` comes back bottom, left, right, top -- alphabetical -- and
# `inset` comes back top, bottom, left, right, which is neither alphabetical
# nor the value order. A cascade that expanded `margin: 1px 2px` by walking
# that array would put 2px on the left.
#
# So the order is DERIVED, by a rule stated here and asserted, and the two
# rules between them cover the regular families:
#
#   BOX   syntax `<X>{1,4}` or `[X]{1,4}` over four longhands whose names each
#         carry exactly one of top/right/bottom/left as a hyphen-delimited
#         word. The order is top, right, bottom, left, which CSS Box uses
#         uniformly for every 1-to-4-value shorthand there is.
#
#   PAIR  either syntax `<'a'> <'b'>?`, where the syntax NAMES the longhands
#         and so states their order outright, or syntax `X{1,2}` over two
#         longhands whose names differ in exactly one word and that word is
#         `start` in one and `end` in the other.
#
#   ANY   syntax `A || B || ...` and nothing else, with one operand per
#         longhand. `||` is CSS Values' "one or more, in any order", so the
#         components partition into contiguous runs, one per operand, and
#         WHICH run goes to which longhand is a question about the
#         longhands' own grammars rather than about position. The order
#         emitted is the operand order, which is what a tie is broken by.
#
#         The operands name the longhands two ways and both are accepted:
#         `<'column-rule-width'>` names one outright, and `<line-width>`
#         names a TYPE, which is matched to the longhand whose name ends
#         with the type's last word -- `<line-width>` to `border-top-width`,
#         `<color>` to `border-top-color`. A bijection or nothing.
#
# Everything else is shape 0 and is not expanded generically: `font` is a
# grammar, `grid` is several, `flex` has defaults that are not its longhands'
# initial values, and `corner-top-shape` needs to know whether left or right
# comes first, which is spec prose rather than anything in this file. Those
# are named in the roadmap; getting them wrong silently is what this rule
# refuses to do.
#
# AND A SYNTAX MAY BE AN ALIAS FOR ANOTHER PROPERTY'S. `border-block` is
# `<'border-top'>` and nothing else: its grammar IS `border-top`'s, and its
# longhands are the block-direction analogues of `border-top`'s. So the shape
# is resolved against the syntax the alias points at, and the six logical
# border shorthands get the `||` rule for free -- the type-tail match names
# `border-block-width` from `<line-width>` exactly as it names
# `border-top-width`.
(SH_NONE, SH_BOX, SH_PAIR, SH_ANY, SH_SLASH, SH_SREFS,
 SH_GRID) = 0, 1, 2, 3, 4, 5, 6
SIDES = ["top", "right", "bottom", "left"]
# CLOCKWISE FROM TOP-LEFT, which is the order CSS states for a corner list and
# is the same walk `SIDES` is for an edge list. `border-radius`'s longhands
# happen to be in this order in the data file; deriving it is what makes that
# a check rather than a dependency.
CORNERS = [("top", "left"), ("top", "right"),
           ("bottom", "right"), ("bottom", "left")]
ALIAS = re.compile(r"<'([-a-zA-Z0-9]+)'>")
ANY_SYNTAX = re.compile(r"<'?[-a-zA-Z0-9]+'?>(?: \|\| <'?[-a-zA-Z0-9]+'?>)+$")


def words(name):
    return name.split("-")


def syntax_of(name, depth=0):
    """A property's value syntax, with an alias for another one followed.

    BOUNDED rather than trusted: a data file with `a: <'b'>` and `b: <'a'>`
    is a file, not an impossibility, and four steps is more than any real
    chain.
    """
    syn = (raw[name].get("syntax") or "").strip()
    m = ALIAS.fullmatch(syn)
    if m and depth < 4 and m.group(1) in raw:
        return syntax_of(m.group(1), depth + 1)
    return syn


def box_order(name, kids):
    if not re.fullmatch(r"(<[^<>]+>|\[[^][]*\])\{1,4\}", syntax_of(name)):
        return None
    if len(kids) != 4:
        return None
    seen = {}
    for k in kids:
        hit = [s for s in SIDES if s in words(k)]
        if len(hit) != 1 or hit[0] in seen:
            return None
        seen[hit[0]] = k
    return [seen[s] for s in SIDES]


def pair_order(name, kids):
    syn = syntax_of(name)
    named = re.fullmatch(r"<'([^']+)'> <'([^']+)'>\?", syn)
    if named and len(kids) == 2 and set(named.groups()) == set(kids):
        return list(named.groups())
    if not re.fullmatch(r"(<[^<>]+>|\[[^][]*\])\{1,2\}", syn):
        return None
    if len(kids) != 2:
        return None
    a, b = kids
    wa, wb = words(a), words(b)
    if len(wa) != len(wb):
        return None
    diff = [i for i in range(len(wa)) if wa[i] != wb[i]]
    if len(diff) != 1:
        return None
    x, y = wa[diff[0]], wb[diff[0]]
    if {x, y} != {"start", "end"}:
        return None
    return [a, b] if x == "start" else [b, a]


def any_order(name, kids):
    syn = syntax_of(name)
    if not ANY_SYNTAX.fullmatch(syn):
        return None
    ops = [o.strip()[1:-1] for o in syn.split("||")]
    if len(ops) != len(kids):
        return None
    # Named outright: `<'column-rule-width'> || ...`
    if all(o.startswith("'") for o in ops):
        named = [o.strip("'") for o in ops]
        return named if set(named) == set(kids) else None
    # Or named by TYPE, matched on the last word: `<line-width>` is the
    # longhand whose name ends `-width`.
    if any(o.startswith("'") for o in ops):
        return None
    out, left = [], list(kids)
    for o in ops:
        tail = words(o)[-1]
        hit = [k for k in left if words(k)[-1] == tail]
        if len(hit) != 1:
            return None
        out.append(hit[0])
        left.remove(hit[0])
    return out


def slash_box_order(name, kids):
    """`X{1,4} [ / X{1,4} ]?` over four CORNERS -- `border-radius`.

    TWO BOX GROUPS SEPARATED BY A TOP-LEVEL SLASH, and each longhand takes
    one component from each: the horizontal radius from the first group and
    the vertical from the second. The 1-to-4 rule inside a group is the box
    rule unchanged, which is why this shape reuses `spread` rather than
    stating the rule again.

    The same operand has to appear on both sides of the slash -- a
    backreference and not a second pattern, because `a{1,4} [ / b{1,4} ]?`
    would be a different shorthand and this rule should not claim it.
    """
    syn = syntax_of(name)
    if not re.fullmatch(r"(<[^<>]+>|\[[^][]*\])\{1,4\} \[ / \1\{1,4\} \]\?", syn):
        return None
    if len(kids) != 4:
        return None
    seen = {}
    for k in kids:
        w = words(k)
        hit = [c for c in CORNERS if c[0] in w and c[1] in w]
        if len(hit) != 1 or hit[0] in seen:
            return None
        seen[hit[0]] = k
    return [seen[c] for c in CORNERS]


TRAILING_SLASH = re.compile(r"^(?P<head>.*?)\s*\[\s*/\s*(?P<tail>.*?)\s*\]\?$")
REF = re.compile(r"<'([-a-z0-9]+)'>")
REFS_ONLY = re.compile(r"^[\s\[\]|&!?*+{},0-9]*(<'[-a-z0-9]+'>[\s\[\]|&!?*+{},0-9]*)+$")


def slash_refs_order(name, kids):
    """`<refs...> [ / <'one'> ]?` -- a head of longhand references and a
    trailing optional segment that is exactly ONE more.

    THE SLASH IS NOT AT THE TOP LEVEL AND NEVER IS. Every grammar of this
    family writes it inside the optional group -- `<'A'> [ / <'B'> ]?` --
    so this recognises the bracketed form rather than splitting the string
    at depth zero, which would find nothing. The top-level slash is a fact
    about the VALUE, where a solidus is a component of its own. See D540.

    THE TAIL IS ONE REFERENCE, and that is a condition and not an
    assumption: it is what lets the runtime say `the last longhand is the
    tail` and carry no mask. A grammar with two references after the slash
    is refused here and stays shape 0, which is a missing style rather
    than a wrong one.
    """
    m = TRAILING_SLASH.match(syntax_of(name))
    if not m:
        return None
    head, tail = m.group("head"), m.group("tail")
    if not REFS_ONLY.match(head) or not REFS_ONLY.match(tail):
        return None
    hr, tr = REF.findall(head), REF.findall(tail)
    if len(tr) != 1 or len(hr) < 1:
        return None
    order = hr + tr
    if len(order) != len(set(order)) or set(order) != set(kids):
        return None
    return order


GRID_LINES = re.compile(r"<grid-line>\s*\[\s*/\s*<grid-line>\s*\](\?|\{0,3\})")


def grid_lines_order(name, kids):
    """`<grid-line> [ / <grid-line> ]?` and its four-slot form.

    `grid-row`, `grid-column` and `grid-area`. The operand is a TYPE and
    not a `<'longhand'>` reference, so nothing in the grammar says which
    slot is which -- that is css-grid's prose, and the ORDER is derived
    here from the names rather than taken from the data file's array:
    START before END, and within each, ROW before COLUMN. For the
    two-slot form there is one axis and the order is start then end.
    """
    m = GRID_LINES.fullmatch(syntax_of(name))
    if not m:
        return None
    want = 2 if m.group(1) == "?" else 4
    if len(kids) != want:
        return None
    slots = {}
    for k in kids:
        w = words(k)
        if "start" in w:
            a = 0
        elif "end" in w:
            a = 1
        else:
            return None
        if want == 2:
            b = 0
        elif "row" in w:
            b = 0
        elif "column" in w:
            b = 1
        else:
            return None
        if (a, b) in slots:
            return None
        slots[(a, b)] = k
    order = [slots.get((a, b)) for a in (0, 1)
             for b in ((0,) if want == 2 else (0, 1))]
    if any(x is None for x in order):
        return None
    return order


def shape_of(name):
    kids = longhands(name)
    if not kids:
        return SH_NONE, kids
    o = grid_lines_order(name, kids)
    if o:
        return SH_GRID, o
    o = slash_box_order(name, kids)
    if o:
        return SH_SLASH, o
    o = box_order(name, kids)
    if o:
        return SH_BOX, o
    o = pair_order(name, kids)
    if o:
        return SH_PAIR, o
    o = any_order(name, kids)
    if o:
        return SH_ANY, o
    o = slash_refs_order(name, kids)
    if o:
        return SH_SREFS, o
    return SH_NONE, kids


names = {k for k, v in raw.items()
         if v.get("status") == "standard" and not k.startswith("-")}
# The closure, which adds the handful of renamed or experimental longhands a
# standard shorthand still names.
more = True
while more:
    more = False
    for n in list(names):
        for x in longhands(n):
            if x not in names and x in raw:
                names.add(x)
                more = True

order = sorted(names)
index = {n: i for i, n in enumerate(order)}

blob, initials, rows, lh = [], [], [], []
shapes = {SH_NONE: 0, SH_BOX: 0, SH_PAIR: 0, SH_ANY: 0, SH_SLASH: 0,
          SH_SREFS: 0, SH_GRID: 0}
for n in order:
    v = raw[n]
    shape, kids = shape_of(n)
    shapes[shape] += 1
    # THE ORDER IS THE SHAPE'S. For a recognised shape the list is emitted in
    # VALUE order, so a consumer reads `longhand-at(row, 0)` and gets the
    # longhand the first value belongs to. For shape 0 it stays as mdn had it,
    # because there is no order to claim.
    initial = v["initial"] if isinstance(v["initial"], str) else ""
    flags = (1 if v.get("inherited") else 0) | (2 if kids else 0)
    rows.append((len(blob), len(n), flags,
                 len(initials), len(initial), len(lh), len(kids), shape))
    blob.extend(n.encode("ascii"))
    initials.extend(initial.encode("utf-8"))
    for k in kids:
        lh.append(index[k])

# The rules above are asserted rather than trusted: a shape says something
# about the longhand list's LENGTH, and a future data file that broke that
# would otherwise give a consumer four values to spread over three longhands.
for i, n in enumerate(order):
    shape, kids = shape_of(n)
    if shape == SH_BOX:
        assert len(kids) == 4, (n, kids)
        assert len(set(kids)) == 4, (n, kids)
    if shape == SH_PAIR:
        assert len(kids) == 2, (n, kids)
        assert len(set(kids)) == 2, (n, kids)
    if shape == SH_ANY:
        assert len(kids) == len(set(kids)), (n, kids)
        assert set(kids) == set(longhands(n)), (n, kids)
        assert 2 <= len(kids) <= 5, (n, kids)
    if shape == SH_SLASH:
        assert len(kids) == 4, (n, kids)
        assert len(set(kids)) == 4, (n, kids)
    if shape == SH_GRID:
        assert len(kids) in (2, 4), (n, kids)
        assert len(kids) == len(set(kids)), (n, kids)
    if shape == SH_SREFS:
        assert len(kids) >= 2, (n, kids)
        assert len(kids) == len(set(kids)), (n, kids)
        assert set(kids) == set(longhands(n)), (n, kids)

# Consistency, checked here rather than trusted: every longhand resolves, and
# a shorthand's own longhands are not itself.
for i, n in enumerate(order):
    for k in longhands(n):
        assert k in index, (n, k)
        assert index[k] != i, n


def flat(xs, per=16, ind="         "):
    out = [ind + " ".join(str(x) for x in xs[i:i + per])
           for i in range(0, len(xs), per)]
    return "\n".join(out)[len(ind):]


# --- the rows kin has to NAME -----------------------------------------------
#
# A row index is not a constant anyone writes: the table is generated, and a
# new standard property shifts every row after it. But a few rules in kin are
# ABOUT ONE PROPERTY -- `currentcolor` means something different on `color`,
# and css-lists has a sentence about `none` in `list-style` that no grammar
# carries -- and kin has no string literal to look one up with. So the
# generator emits the handful of rows by name, which keeps the numbers a
# derived fact rather than a typed one.
WELL_KNOWN = ["color", "list-style", "list-style-image"]
for n in WELL_KNOWN:
    assert n in index, n
known = "\n".join(
    f"(defn ^:pub ^I32 prop-{n} [] (return {index[n]}))" for n in WELL_KNOWN)

shorthands = sum(1 for n in order if longhands(n))
inheriting = sum(1 for n in order if raw[n].get("inherited"))

print(f''';; The CSS properties -- all {len(order)} of them, {shorthands} of which are
;; shorthands and {inheriting} of which inherit.
;;
;; Generated by `kin/scripts/properties.py` from mdn/data's
;; `css/properties.json`, and committed. Taken from a published data file
;; rather than typed here, which is the argument every other table in this
;; project makes.
;;
;; WHY mdn/data AND NOT w3c/webref, which the media feature table uses: webref
;; is generated from the specs and is the better authority on a property's
;; grammar, but it does not record which longhands a shorthand expands into --
;; that fact lives in spec prose. A cascade cannot expand `margin: 1px`
;; without it.
;;
;; A row is `[name-offset name-length flags initial-offset initial-length
;; longhand-at longhand-count shape]`. `flags` is bit 0 for inherited and bit
;; 1 for shorthand. A shorthand's `initial` is empty, because its initial
;; value is its longhands' -- which is what the CSSOM means by "see individual
;; properties".
;;
;; The longhands are DIRECT ones and a shorthand may name another shorthand:
;; `border` names `border-width`, which names `border-top-width`. Expanding
;; the whole way is the consumer's walk, not the table's.
;;
;; `shape` SAYS HOW A MULTI-VALUE SHORTHAND ASSIGNS TO THEM, and for a shape
;; that is not 0 the longhand list is in VALUE ORDER rather than mdn's:
;;
;;   4  two box groups separated by a `/`, each longhand taking one
;;      component from each -- `border-radius`
;;   5  a head of longhand references and a trailing `[ / <'one'> ]?`, the
;;      LAST longhand being the tail -- `container`, `columns`, `offset`
;;   6  `<grid-line>` slots separated by `/`, a missing one taking the
;;      slot two before it when that is a bare custom-ident and `auto`
;;      otherwise -- `grid-row`, `grid-column`, `grid-area`
;;   0  no generic rule -- `font`, `grid`, `flex`, `corner-top-shape`
;;   1  BOX, four longhands, the 1-to-4-value rule, top right bottom left
;;   2  PAIR, two longhands, one value for both or one each
;;   3  ANY, `A || B || ...`: the components partition into contiguous runs,
;;      one per longhand, in any order, and an omitted longhand takes its
;;      initial value. WHICH run is which is decided by the longhands' own
;;      grammars, so the order here is only what a tie is broken by.
;;
;; {shapes[SH_BOX]} properties are box shorthands, {shapes[SH_PAIR]} are pairs, {shapes[SH_ANY]} are `||`, {shapes[SH_SLASH]} is a slash-box, {shapes[SH_SREFS]} are a head with a slashed tail and {shapes[SH_GRID]} are grid-line slots. mdn's own array
;; is NOT the value order -- `margin` comes back alphabetical and `inset`
;; comes back neither -- so the order is derived by a rule the generator
;; states and asserts. See `kin/scripts/properties.py`.
(ns nome.props
  (:require [nome.lang :refer [I32]]
            [kin.lang :refer [defdata defn return]]))

(defdata ^:pub prop-name-bytes
  :emitter kin.lang/flat-array
  :data [{flat(blob)}]
  :accessors {{^I32 prop-byte-count [^I32 ignored]
              ^I32 prop-byte [^I32 ignored ^I32 i]}})

(defdata ^:pub prop-rows
  :emitter kin.lang/flat-array
  :stride 8
  :data [{flat([x for r in rows for x in r], per=16)}]
  :accessors {{^I32 prop-count [^I32 ignored]
              ^I32 prop-at [^I32 ignored ^I32 i ^I32 f]}})

(defdata ^:pub initial-bytes
  :emitter kin.lang/flat-array
  :data [{flat(initials)}]
  :accessors {{^I32 initial-byte-count [^I32 ignored]
              ^I32 initial-byte [^I32 ignored ^I32 i]}})

(defdata ^:pub longhand-rows
  :emitter kin.lang/flat-array
  :data [{flat(lh)}]
  :accessors {{^I32 longhand-total [^I32 ignored]
              ^I32 longhand-row [^I32 ignored ^I32 i]}})

;; THE ROWS KIN HAS TO NAME. A row index is not a constant anyone writes --
;; the table is generated and a new standard property shifts every row after
;; it -- but a few rules in kin are about ONE property, and kin has no string
;; literal to look one up with. These are emitted by name so the numbers stay
;; a derived fact. `nome.propname` re-exports them.
{known}''')
