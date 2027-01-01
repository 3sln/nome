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
import glob
import json
import os
import re
import sys

raw = json.load(open(sys.argv[1]))
# mdn's value-type definitions, read from beside the properties so a
# `{1,n}` operand that names a type can be asked whether it is one
# component. A missing file leaves every type a terminal, which is what
# `one_component` already assumes for the ones mdn does not define.
try:
    SYNTAXES = {k: (v.get("syntax") or "") for k, v in json.load(
        open(os.path.join(os.path.dirname(sys.argv[1]),
                          "syntaxes.json"))).items()}
except FileNotFoundError:
    SYNTAXES = {}


def _webref_values(dirname):
    """Every `<type>` definition webref carries, at its HIGHEST level.

    WHY A SECOND SOURCE FOR THIS ONE THING. mdn is the only file that
    records which longhands a shorthand expands into, which is the
    argument for using it; webref is generated from the specs and is the
    better authority on a GRAMMAR, which `kin/props.kin`'s own header has
    said since it was written. `background` is where the difference stops
    being academic: mdn transcribes css-backgrounds-3's layer, which ends
    `<visual-box> || <visual-box>`, while carrying css-backgrounds-4's
    longhand syntaxes, where `background-origin` is `<visual-box>#` and
    `background-clip` is `<bg-clip>#`. THE FILE DISAGREES WITH ITSELF, and
    no rule about names can match two identical operands onto two
    different longhands. css-backgrounds-4 writes the same layer as
    `<visual-box> || <bg-clip>` and every operand lands. See D551.

    A LEVEL IS THE `-N` ON THE FILE NAME and an unsuffixed file is the
    base one, so `css-backgrounds-4.json` wins over `css-backgrounds.json`
    for a name both define.
    """
    out, lvl = {}, {}
    for path in sorted(glob.glob(os.path.join(dirname, "webref", "*.json"))):
        base = os.path.basename(path)[:-len(".json")]
        tail = base.rsplit("-", 1)[-1]
        level = int(tail) if tail.isdigit() else 0
        try:
            doc = json.load(open(path))
        except (ValueError, OSError):
            continue
        for v in doc.get("values", []):
            n, val = v.get("name"), v.get("value")
            if not n or not val:
                continue
            if n not in out or level > lvl[n]:
                out[n], lvl[n] = val, level
    return out


WEBREF = _webref_values(os.path.dirname(sys.argv[1]))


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
    if name == "stroke":
        return []  # SVG2: a paint longhand; mdn incorrectly lists stroke-*
    v = raw[name]["initial"]
    mdn = v if isinstance(v, list) else []
    # THE LEGACY `page-break-*` ARE SHORTHANDS of the matching `break-*`, which
    # css-break-3 §3.4 says in as many words and mdn's array does not (D937):
    # each is one longhand whose value is a keyword map, `always` to `page`.
    if name in LEGACY_BREAK:
        return [LEGACY_BREAK[name]]
    if name in SPEC_SHORTHANDS:
        return SPEC_SHORTHANDS[name]
    if not mdn:
        # `white-space` IS A SHORTHAND THAT mdn's ARRAY DOES NOT SAY IS ONE:
        # its `initial` is the string `normal`, so the cascade kept it as a
        # property of its own and `white-space-collapse` and
        # `text-wrap-mode` were never set by it. Its SYNTAX names the two
        # longhands outright, after four keywords whose meaning is
        # css-text-4 prose -- so it is recognised by that whole syntax,
        # and by nothing looser (D869).
        return ws_order(name) or []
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
 SH_GRID, SH_ALL, SH_REPS, SH_CLIST,
 SH_CLANY, SH_FLEX, SH_GTMPL,
 SH_GRIDSH, SH_WS, SH_LEGACY, SH_CLAMP) = 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16
# css-break-3 §3.4's three legacy shorthands and the longhand each maps to.
LEGACY_BREAK = {"page-break-before": "break-before",
                "page-break-after": "break-after",
                "page-break-inside": "break-inside"}
# SHORTHANDS mdn's DATA DOES NOT SAY ARE ONE, by the sentence that says they
# are (D945). css-overflow-3 §3.1: `the overflow property is a shorthand
# property that sets the specified values of overflow-x and overflow-y in that
# order. If the second value is omitted, it is copied from the first` -- and
# the vendored mdn row gives `overflow` the plain initial `visible`, so the
# cascade kept it as a property of its own: `overflow: hidden` set nothing, and
# every reader of `overflow-x` or `overflow-y` saw `visible`.
# css-overflow-4 5.1/5.1.1 (D1435): `line-clamp` and the legacy
# `-webkit-line-clamp` are BOTH shorthands of `max-lines`, `block-ellipsis` and
# `continue`, so whichever is later in the cascade wins (WPT line-clamp-019,
# 034). mdn's rows call each a plain property; the order here is the order
# `expand-line-clamp` writes them in.
CLAMP_LONGHANDS = ["max-lines", "block-ellipsis", "continue"]
SPEC_SHORTHANDS = {"line-clamp": CLAMP_LONGHANDS,
                   "-webkit-line-clamp": CLAMP_LONGHANDS,
                   "overflow": ["overflow-x", "overflow-y"],
                   "font-variant": ['font-variant-ligatures', 'font-variant-caps', 'font-variant-alternates', 'font-variant-numeric', 'font-variant-east-asian', 'font-variant-position', 'font-variant-emoji']}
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
    if name == "font-variant":
        # The pinned generated CSS Fonts grammar includes position values
        # omitted by MDN's old shorthand transcription (Fonts3 section6.9).
        document = json.load(open(os.path.join(os.path.dirname(sys.argv[1]), "webref", "css-fonts.json")))
        return next(p["value"] for p in document["properties"] if p["name"] == name)
    syn = (raw[name].get("syntax") or "").strip()
    m = ALIAS.fullmatch(syn)
    if m and depth < 4 and m.group(1) in raw:
        return syntax_of(m.group(1), depth + 1)
    return syn


# THE PHYSICAL ORDERS, stated once. CSS writes an edge list clockwise from
# the top and a corner list clockwise from the top-left, and where a
# shorthand covers ONE axis it writes it left to right or top to bottom.
# Those are the same conventions `SIDES` and `CORNERS` already are, and
# naming them here is what lets a `{1,2}` or `{1,4}` over a TYPE find its
# order without the spec's prose being retyped per property.
AXES = [("left", "right"), ("top", "bottom"), ("width", "height"), ("x", "y")]


def top_split(syn, sep):
    """`syn` split on `sep` at bracket/paren depth 0."""
    out, depth, last = [], 0, 0
    i = 0
    while i < len(syn):
        ch = syn[i]
        if ch in "[(":
            depth += 1
        elif ch in ")]":
            depth -= 1
        elif depth == 0 and syn.startswith(sep, i):
            out.append(syn[last:i])
            i += len(sep)
            last = i
            continue
        i += 1
    out.append(syn[last:])
    return out


def one_component(syn, depth=0):
    """Is every value this syntax can produce ONE top-level component?

    THE QUESTION THE BOX AND PAIR SHAPES ACTUALLY ASK. `values-of` splits
    a value by counting top-level tokens, so a `{1,4}` or `{1,2}` can only
    be spread that way when each repetition is exactly one of them.
    `scroll-padding`'s `[ auto | <length-percentage> ]` is -- every
    alternative is a keyword, a dimension or a `calc()` block, and a
    block is one component. `contain-intrinsic-size`'s
    `[ auto? [ none | <length> ] ]` is NOT: `auto 100px` is one
    repetition and two tokens, so spreading it by token count would read
    `contain-intrinsic-size: auto 100px` as width `auto`, height `100px`
    when both axes are `auto 100px`.

    The three `scroll-padding*` shorthands pass today, so this changes no
    row; it is here because the rule they pass was never stated, and a
    later data file with a group like `contain-intrinsic-size`'s would
    have been spread silently and wrongly. See D545.
    """
    if depth > 4:
        return False
    for alt in top_split(syn, "|"):
        a = alt.strip()
        while a.startswith("[") and a.endswith("]") and len(top_split(a[1:-1], "|")) >= 1:
            inner = a[1:-1].strip()
            if top_split(inner, "]") != [inner]:
                break
            a = inner
        if not a:
            return False
        # A multiplier, a juxtaposition or a combinator can all put two
        # components where one was asked for.
        if re.search(r"[?*+#{]|&&|\|\|", a):
            return False
        if re.fullmatch(r"[-a-zA-Z0-9]+", a):           # a keyword
            continue
        if re.fullmatch(r"<?[-a-zA-Z0-9]+\(\)>?", a):    # a function: one block
            continue
        # A PROPERTY REFERENCE is one component exactly when that
        # property's own value is: `margin`'s `<'margin-top'>{1,4}` is a
        # box because `margin-top` is `<length-percentage> | auto`.
        m = re.fullmatch(r"<'([-a-zA-Z0-9]+)'>", a)
        if m:
            if m.group(1) not in raw:
                return False
            if not one_component(syntax_of(m.group(1)), depth + 1):
                return False
            continue
        # A RANGE ANNOTATION says what a number may be, not how many
        # tokens it is: `<length-percentage [0,\u221e]>` is still one.
        m = re.fullmatch(r"<([-a-zA-Z0-9]+)(?: \[[^][]*\])?>", a)
        if not m:
            return False
        sub = SYNTAXES.get(m.group(1))
        # A type with no entry is a TERMINAL -- `<length>`, `<number>`,
        # `<custom-ident>` -- and every terminal is one token or one
        # function block.
        if sub is None:
            continue
        if not one_component(sub, depth + 1):
            return False
    return True


def repeated(syn):
    """`n` if `syn` is `<X>{1,n}` or `[ … ]{1,n}` over ONE component.

    BRACKET-MATCHED RATHER THAN A REGEX, because the operand may itself
    hold brackets: `contain-intrinsic-size` is
    `[ auto? [ none | <length> ] ]{1,2}`, and a pattern for a bracket pair
    with no brackets inside it does not see that at all. It is then
    rejected for a second reason -- see `one_component`.
    """
    m = re.fullmatch(r"(.*)\{1,([24])\}", syn.strip())
    if not m:
        return None
    body = m.group(1).strip()
    if body.startswith("[") and body.endswith("]"):
        depth = 0
        for i, ch in enumerate(body):
            if ch == "[":
                depth += 1
            elif ch == "]":
                depth -= 1
                if depth == 0 and i != len(body) - 1:
                    return None
        body = body[1:-1].strip()
    elif not re.fullmatch(r"<[^<>]+>", body):
        return None
    return int(m.group(2)) if one_component(body) else None


def corner_box_order(name, kids):
    """`<X>{1,4}` over the four CORNERS -- `corner-shape`.

    The same 1-to-4 rule as an edge box and the same `spread`; what
    differs is only which four names it is over. mdn's array for
    `corner-shape` is top-left, top-right, BOTTOM-LEFT, bottom-right,
    which is not the clockwise order the value uses -- so deriving it is
    what makes the third and fourth values land on the right corners.
    """
    if repeated(syntax_of(name)) != 4 or len(kids) != 4:
        return None
    seen = {}
    for k in kids:
        w = words(k)
        hit = [c for c in CORNERS if c[0] in w and c[1] in w]
        if len(hit) != 1 or hit[0] in seen:
            return None
        seen[hit[0]] = k
    return [seen[c] for c in CORNERS]


def axis_pair_order(name, kids):
    """`<X>{1,2}` over two longhands that differ on ONE physical axis.

    `corner-top-shape` is its top-left and top-right corners, and
    `contain-intrinsic-size` its width and height. `pair_order` already
    covers the LOGICAL axis, start before end; this is the physical one,
    and the order is the convention rather than each spec's sentence.
    """
    if repeated(syntax_of(name)) != 2 or len(kids) != 2:
        return None
    a, b = kids
    wa, wb = words(a), words(b)
    if len(wa) != len(wb):
        return None
    diff = [i for i in range(len(wa)) if wa[i] != wb[i]]
    if len(diff) != 1:
        return None
    x, y = wa[diff[0]], wb[diff[0]]
    for first, second in AXES:
        if {x, y} == {first, second}:
            return [a, b] if x == first else [b, a]
    return None


def clany_order(name, kids):
    """`<layer>#` where the layer is a `||` over the longhands.

    `animation` is the one that reaches this: nine operands and nine
    longhands, every one named by `operand_of`'s three rules with
    nothing left over.

    THE OTHER THREE COMMA SHORTHANDS DO NOT, AND THE REASON IS WORTH
    SAYING because it is not a gap in this rule. `transition` repeats
    `<time>` -- once for the duration and once for the delay -- and
    `background` and `mask` repeat a box type for the origin and the
    clip. Two identical operands cannot be told apart by any rule about
    NAMES, because what distinguishes them is a sentence saying the
    first is one and the second the other. `background` and `mask` also
    carry `<bg-position> [ / <bg-size> ]?`, one operand for two
    longhands. See D549.
    """
    got = clany_layer(name, kids)
    return got[0] if got else None


def clany_layer(name, kids):
    """The layer grammar resolved onto the longhands, and its slash slot.

    TWO SHAPES OF LIST. `<layer>#` repeats one grammar, which is
    `animation`, `transition` and `mask`. `<layer>#? , <final-layer>` is
    `background`, whose LAST layer is the only one that may carry the
    colour -- and the final layer is the one used, for both. That is not
    a simplification: a single-layer `background` IS the final layer, and
    a multi-layer one has already been checked against the real grammar
    by `values/check-sheet` (D175), so a colour in a non-final layer
    never reaches here to be mis-assigned.
    """
    # A QUOTED SOLIDUS IS A SOLIDUS. `timeline-trigger` is the only
    # property in the file that writes it `'/'`, which is how some specs
    # spell a literal, and nothing downstream cares: the VALUE has a
    # plain solidus token either way.
    syn = syntax_of(name).strip().replace("'/'", "/")
    # A LAYER WRITTEN INLINE rather than as a named type --
    # `none | [ ... ]#`. The alternative before it is a whole-value
    # keyword and not a layer, so it is dropped.
    inline = re.fullmatch(r"(?:[a-z-]+ \| )?\[ (.*) \]#", syn)
    if inline:
        return any_operands(inline.group(1), kids, name)
    m = re.fullmatch(r"<([-a-zA-Z0-9]+)>#", syn)
    if not m:
        m = re.fullmatch(r"<[-a-zA-Z0-9]+>#\? , <([-a-zA-Z0-9]+)>", syn)
    if not m:
        return None
    # mdn FIRST, because mdn is where the longhand list comes from and a
    # layer has to name exactly those. webref is the fallback for when
    # mdn's own grammar contradicts mdn's own longhands -- `background`,
    # where the layer is css-backgrounds-3's and the longhands are level
    # 4's. It cannot be the default: webref's `<single-animation>` is
    # css-animations-2's and names `<'animation-delay-start'>`, a split
    # mdn's longhand list has not made, so preferring it would lose
    # `animation` to gain `background`. WHICHEVER SOURCE NAMES THE
    # LONGHANDS THIS FILE LISTS is the one that describes this property.
    for layer in (SYNTAXES.get(m.group(1)),
                  WEBREF.get("<" + m.group(1) + ">")):
        if not layer:
            continue
        got = any_operands(layer, kids, name)
        if got:
            return got
    return None


def clist_order(name, kids):
    """`[ <'A'> <'B'>? ]#` -- a comma list of pairs.

    NAMED OUTRIGHT, which is the whole reason these two are reachable
    and the other comma shorthands are not. `background`, `mask`,
    `animation` and `transition` repeat their layer as a `||` over
    TYPES, and two of those types occur TWICE -- `<time>` for
    transition's duration and delay, `<visual-box>` for background's
    origin and clip, `<geometry-box>` for mask's -- so which longhand a
    repeat belongs to is stated only as an order in prose. These two
    name their longhands, so there is nothing to guess.
    """
    m = re.fullmatch(r"\[ <'([-a-zA-Z0-9]+)'> <'([-a-zA-Z0-9]+)'>\? \]#",
                     syntax_of(name).strip())
    if not m or list(m.groups()) != list(kids):
        return None
    return list(m.groups())


def reps_order(name, kids):
    """`<group>{1,n}` where the group is NOT one component.

    `box_order` and `pair_order` refuse this (D545) because `values-of`
    splits by counting top-level components and a repetition here is not
    one of them: `contain-intrinsic-size: auto 100px` is ONE repetition
    of two tokens. So the repetitions are found by the GRAMMAR at
    expansion time and the 1-to-N rule runs over them.

    CLAIMED ONLY WHEN THE GROUP IS EVERY LONGHAND'S OWN SYNTAX, which is
    what lets the search ask one longhand and believe the answer for all
    of them -- and what makes "a repetition" mean something checkable
    rather than a shape guessed from the punctuation.
    """
    if len(kids) not in (2, 4):
        return None
    m = re.fullmatch(r"(.*)\{1,([24])\}", syntax_of(name).strip())
    if not m or int(m.group(2)) != len(kids):
        return None
    group = m.group(1).strip()
    if group.startswith("[") and group.endswith("]"):
        group = group[1:-1].strip()
    # A group that IS one component is shape 1 or 2, which is cheaper and
    # needs no grammar. This shape is for the ones those refuse.
    if one_component(group):
        return None
    if any(syntax_of(k) != group for k in kids):
        return None
    return list(kids)


def all_order(name, kids):
    """ONE value to every longhand -- `marker`.

    CLAIMED ONLY WHEN EVERY LONGHAND'S SYNTAX IS THE SHORTHAND'S, which
    is the checkable form of css-markers' sentence "sets `marker-start`,
    `marker-mid` and `marker-end` to the same value": if the same value
    goes to all of them, they all take the same values.

    That test is the whole point rather than a formality, because mdn's
    data has a shorthand this shape would otherwise claim and ruin.
    `stroke` is listed with seven `stroke-*` longhands and a syntax of
    `<paint>`, which would make `stroke: red` set `stroke-width` and
    `stroke-linecap` to `red`. Every one of those seven has a different
    syntax, so the rule refuses it and says why. See D546.
    """
    if len(kids) < 2:
        return None
    syn = syntax_of(name)
    if not syn or any(syntax_of(k) != syn for k in kids):
        return None
    # AND ONE COMPONENT, because `spread` answers with a single component
    # index and so cannot say "both of these, to all of them". A shape
    # that cannot express a value is one that should not claim it. This
    # is also what makes `spread`'s `count 1` guard a STATED bound rather
    # than a branch nothing can reach: every value this shape sees is
    # valid (D175) and one component, so the guard is belt-and-braces of
    # the same kind `one-decl`'s own spread guard is.
    if not one_component(syn):
        return None
    return list(kids)


def box_order(name, kids):
    if repeated(syntax_of(name)) != 4:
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
    if repeated(syn) != 2:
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


def operand_of(op, left, owner):
    """Which longhand a `||` operand names, or None.

    THREE RULES, TRIED IN ORDER, and every one of them is about the
    NAME rather than about the grammar:

      1. `<'p'>` names `p` outright.
      2. a type whose name is a longhand with `single-` in front --
         `<single-animation-fill-mode>` is `animation-fill-mode`, which
         is how css-animations writes the per-layer form of a list
         property.
      3. a type whose LAST WORD matches exactly one longhand still
         unclaimed -- `<line-width>` is the one ending `-width`.

    THE OPERAND MAY BE BRACKETED, and then the rules are asked of the
    single TYPE inside it: `[ none | <keyframes-name> ]` is
    `animation-name` by rule 3. An operand holding more than one type is
    not one longhand's and answers None -- `<bg-position> [ / <bg-size> ]?`
    is two, which is why `background` is not claimed here.
    """
    op = op.strip()
    m = re.fullmatch(r"<'([-a-zA-Z0-9]+)'>", op)
    if m:
        return m.group(1) if m.group(1) in left else None
    types = re.findall(r"<'?([-a-zA-Z0-9]+)'?>", op)
    if len(types) != 1:
        return None
    t = types[0]
    if t.startswith("single-") and t[len("single-"):] in left:
        return t[len("single-"):]
    hit = [k for k in left if words(k)[-1] == words(t)[-1]]
    if len(hit) == 1:
        return hit[0]
    # 4. THE LONGHAND WHOSE OWN SYNTAX IS THIS OPERAND REPEATED. A list
    #    property's longhand is `<T>#` and the shorthand's layer holds
    #    `<T>`, which is the same fact stated at the two ends:
    #    `transition-duration` is `<time>#` and the layer has `<time>`.
    #    It is tried last because it is about grammar rather than names,
    #    and the name rules are the ones that carry intent.
    same = [k for k in left if hashed(syntax_of(k)) == unwrap(op)]
    if len(same) == 1:
        return same[0]
    # SEVERAL MATCH EQUALLY -- `<time>` is `transition-duration` and it is
    # `transition-delay`. The operand occurs once per candidate, so any
    # bijection uses each exactly once and the LIST is right whichever
    # way round it is built; which value lands in which is then settled
    # at expansion time by `gate-of`, whose test is the longhand's
    # IDENTITY and not its slot.
    #
    # WITHOUT A GATE THAT WOULD BE ARBITRARY, so a property that has no
    # sentence saying which is which does not get this shape. `GATED` is
    # the list of the ones that do, and it is the same list `gate-of`
    # implements -- stated here so the two cannot drift apart silently.
    if len(same) > 1 and owner not in GATED:
        return None
    if same:
        return same[0]
    # 5. THE LONGHAND WHOSE OWN SYNTAX THIS OPERAND STRICTLY CONTAINS,
    #    compared as SETS OF KEYWORDS rather than as strings.
    #
    #    `mask` IS THE ONE THAT NEEDS IT AND THE REASON IS THAT THE SPEC
    #    DISAGREES WITH ITSELF. css-masking writes its layer with
    #    `<geometry-box>` and writes `mask-origin` and `mask-clip` with
    #    `<coord-box>` -- in the SAME DOCUMENT -- and the two types differ
    #    by `margin-box`. D549's rule cannot settle it, because that rule
    #    picks whichever SOURCE names the longhands and here both halves
    #    come from one source; there is nothing to prefer.
    #
    #    SO THE MATCH IS BY CONTAINMENT AND THE DIFFERENCE IS KEPT. Every
    #    value the longhand accepts, the layer accepts, so assigning the
    #    operand to it can never be wrong about a value they agree on --
    #    and `margin-box`, the one they do not, reaches expansion where
    #    `fits` asks the LONGHAND's own grammar and refuses it. A missing
    #    style, which is what this file does everywhere it cannot decide,
    #    rather than a wrong one.
    #
    #    STRICT, AND UNIQUE, AND BOTH SIDES FULLY RESOLVED: a type that
    #    reaches something this cannot turn into keywords answers None
    #    rather than guessing, equality is rule 4's job and not this
    #    one's, and two candidates mean the operand says nothing about
    #    which.
    wide = kw_closure(unwrap(op))
    if wide:
        inner = [k for k in left
                 if (kw_closure(hashed(syntax_of(k)) or "") or set()) < wide]
        if len(inner) == 1:
            return inner[0]
    return None


def kw_closure(syn, depth=0):
    """Every KEYWORD an alternation can be, types followed, or None.

    None means "this reaches something that is not a keyword" -- a
    `<length>`, a function, a juxtaposition -- and a caller comparing two
    of these has to treat that as "cannot say" rather than as the empty
    set, or every such type would contain every other.
    """
    if depth > 6:
        return None
    out = set()
    for alt in top_split(unwrap(syn), "|"):
        alt = unwrap(alt).strip()
        if re.fullmatch(r"[a-z][-a-z0-9]*", alt):
            out.add(alt)
            continue
        m = re.fullmatch(r"<([-a-zA-Z0-9]+)>", alt)
        if not m:
            return None
        sub = SYNTAXES.get(m.group(1)) or WEBREF.get("<" + m.group(1) + ">")
        if not sub:
            return None
        got = kw_closure(sub, depth + 1)
        if got is None:
            return None
        out |= got
    return out


def unwrap(op):
    """An operand with its outermost `[ ]` taken off."""
    op = op.strip()
    while op.startswith("[") and op.endswith("]"):
        op = op[1:-1].strip()
    return op


def hashed(syn):
    """A longhand's syntax with the list `#` taken off the end."""
    syn = unwrap(syn.strip())
    return syn[:-1].strip() if syn.endswith("#") else None


# The shorthands whose spec says which of two equally-matching longhands
# a value belongs to. Both sentences are the same one: the first value
# that parses as a <time> is the duration and the second is the delay.
# `gate-of` in `kin/shorthand.kin` is the other half of this.
GATED = {"animation", "transition"}


def top_items(syn):
    """A juxtaposition's operands, at bracket depth zero.

    A LAYER NEED NOT BE A `||`. `timeline-trigger` writes its four in a
    fixed SEQUENCE, and reading it as a `||` is safe for the reason the
    final background layer is: `values/check-sheet` has already checked
    the declaration against the property's real grammar (D175), so
    anything reaching expansion is a valid sequence, and a search that
    would also have accepted another order never sees one.

    A BRACKET GROUP BEGINNING WITH A SOLIDUS BELONGS TO THE ITEM BEFORE
    IT, because that is what `slash_run` reads -- a head and its tails
    are one operand however the grammar spaces them.
    """
    out, depth, cur = [], 0, ""
    for ch in syn:
        if ch in "[(":
            depth += 1
        elif ch in ")]":
            depth -= 1
        if ch.isspace() and depth == 0:
            if cur.strip():
                out.append(cur.strip())
            cur = ""
        else:
            cur += ch
    if cur.strip():
        out.append(cur.strip())
    merged = []
    for it in out:
        if merged and re.match(r"\[\s*/", it):
            merged[-1] = merged[-1] + " " + it
        else:
            merged.append(it)
    return merged


def slash_run(op, left, owner):
    """`<A> [ / <B> … ]?` as the longhands it covers, head first, or None.

    ONE OPERAND, SEVERAL LONGHANDS, which is what no amount of naming
    rules could fix. `background`'s layer writes the position and the
    size as a single `||` operand because a size may only appear after
    a position; `border-image` writes the slice, the width and the
    outset as one because each may only appear after the one before.

    THE BRACKETINGS DIFFER AND THE MEANING DOES NOT, so the refs are
    read out of the group in order rather than matched as a pattern.
    `border-image` writes `[ / <'w'> | / <'w'>? / <'o'> ]?` and
    `mask-border` writes `[ / <'w'>? [ / <'o'> ]? ]?`; both mean a
    slice, then optionally `/ width`, then optionally `/ outset`. The
    distinct refs in order of first appearance are the tails either
    way.
    """
    op = op.strip()
    cut = op.find("[")
    if cut < 0 or not op.endswith("]?"):
        return None
    head, group = op[:cut].strip(), op[cut:]
    if "/" not in group or "/" in head:
        return None
    a = operand_of(head, left, owner)
    if a is None:
        return None
    out, rest = [a], [k for k in left if k != a]
    for tok in re.findall(r"<'?[-a-zA-Z0-9]+'?>", group):
        hit = operand_of(tok, rest, owner)
        if hit is not None:
            out.append(hit)
            rest.remove(hit)
            continue
        # A REF THE ALTERNATION NAMES TWICE is not a failure to resolve.
        # `border-image` writes `[ / <'w'> | / <'w'>? / <'o'> ]?`, and the
        # second `<'w'>` no longer resolves because the first took it out
        # of the pool -- so it is asked of what has ALREADY been claimed,
        # and skipped when that is where it lands.
        if operand_of(tok, out, owner) is not None:
            continue
        return None
    if len(out) < 2 or len(out) > 3:
        return None
    return out


def any_operands(syn, kids, owner):
    """A `||` syntax's operands as longhands, one each, or None.

    MIXED NAMES AND TYPES ARE FINE, which the first version of this
    refused outright. `animation` names its duration and delay with
    `<'...'>` and everything else with a type, and refusing the mixture
    left all nine unassigned for no reason the data supports.
    """
    ops = top_split(syn, "||")
    if len(ops) == 1:
        ops = top_items(syn)
    # AT MOST ONE OPERAND COVERS A SLASH RUN, and a run is at most three
    # longhands, so the operand count is the longhand count or one or two
    # short of it.
    if len(ops) < 2 or len(ops) not in (len(kids), len(kids) - 1,
                                        len(kids) - 2):
        return None
    out, left, slot, tails = [], list(kids), -1, 0
    for o in ops:
        run = slash_run(o, left, owner)
        if run:
            if slot >= 0:
                return None          # two slash runs is not this shape
            out.extend(run)
            for r in run:
                left.remove(r)
            slot, tails = len(out) - len(run) + 1, len(run) - 1
            continue
        hit = operand_of(o, left, owner)
        if hit is None:
            return None
        out.append(hit)
        left.remove(hit)
    if len(out) != len(kids):
        return None
    return (out, slot, tails)


def any_order(name, kids):
    got = any_operands(syntax_of(name), kids, name)
    return got[0] if got else None


def any_extra(name, kids):
    """A plain `||`'s slash run as (first tail slot, how many tails)."""
    got = any_operands(syntax_of(name), kids, name)
    return (got[1], got[2]) if got else (-1, 0)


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
    m = re.fullmatch(r"(<[^<>]+>|\[[^][]*\])\{1,4\} \[ / \1\{1,4\} \]\?", syn)
    if not m or repeated(m.group(1) + "{1,4}") != 4:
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


SLASH_GROUP = re.compile(r"\[\s*/\s*<'([-a-z0-9]+)'>\s*\](\?|\{0,\d+\})")
REF = re.compile(r"<'([-a-z0-9]+)'>")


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


def bracket_pairs(syn):
    """Every `[` mapped to its `]` and whether the group is optional."""
    stack, out = [], {}
    for i, ch in enumerate(syn):
        if ch == "[":
            stack.append(i)
        elif ch == "]":
            if not stack:
                return None
            j = stack.pop()
            k = i + 1
            while k < len(syn) and syn[k] == " ":
                k += 1
            out[j] = (i, k < len(syn) and (syn[k] in "?*" or syn.startswith("{0,", k)))
    return None if stack else out


def top_alternatives(syn):
    """Split at a `|` that is at depth 0 and is not half of a `||`."""
    out, cur, depth, i = [], [], 0, 0
    while i < len(syn):
        ch = syn[i]
        if ch == "[":
            depth += 1
        elif ch == "]":
            depth -= 1
        if ch == "|" and depth == 0:
            if syn[i:i + 2] == "||":
                cur.append("||")
                i += 2
                continue
            out.append("".join(cur))
            cur = []
            i += 1
            continue
        cur.append(ch)
        i += 1
    out.append("".join(cur))
    return out


def refs_branch(syn):
    """The single top-level alternative that names longhands, or None.

    `font` is `[ … ] | <system-family-name>`, and everything this file
    derives about it is about the FIRST alternative. A syntax whose refs
    are spread over two alternatives is refused rather than guessed at.
    """
    alts = [a for a in top_alternatives(syn) if REF.search(a)]
    return alts[0] if len(alts) == 1 else None


def mandatory_refs(branch):
    """The refs in `branch` that nothing makes optional.

    A ref is mandatory when no enclosing group is optional, no enclosing
    level is an alternation, and it carries no `?` or `*` of its own.

    NOT THE SAME AS `NOT OPTIONAL`, which is why the alternation clause is
    there: `columns`'s two head refs sit in a `||`, so either alone is a
    valid value and neither may be required. Getting that wrong would
    refuse `columns: 12em`.
    """
    br = bracket_pairs(branch)
    if br is None:
        return None
    alt_at, stack, i = set(), [0], 0
    while i < len(branch):
        ch = branch[i]
        if ch == "[":
            stack.append(i)
        elif ch == "]":
            stack.pop()
        elif ch == "|":
            alt_at.add(stack[-1])
            i += 2 if branch[i:i + 2] == "||" else 1
            continue
        i += 1
    out = []
    for m in REF.finditer(branch):
        encl = [o for o in br if o < m.start() and br[o][0] > m.end()]
        if any(br[o][1] for o in encl) or any(o in alt_at for o in encl):
            continue
        if not encl and 0 in alt_at:
            continue
        k = m.end()
        while k < len(branch) and branch[k] == " ":
            k += 1
        if k < len(branch) and branch[k] in "?*":
            continue
        out.append(m.group(1))
    return out


def slash_refs_order(name, kids):
    """`<refs…> [ / <'X'> ]? <refs…>` -- a head, a slashed slot, a rest.

    `container`, `columns`, `offset` and `font`. THE SLASH IS NOT AT THE
    TOP LEVEL AND NEVER IS: every grammar of this family writes it inside
    the optional group, so this recognises the bracketed form rather than
    splitting at depth zero, which would find nothing (D540).

    THE ORDER COMES FROM THE GRAMMAR WHEN IT CAN AND IS CHECKED AGAINST IT
    WHEN IT CANNOT, which is two cases and both are verified:

      * every longhand named by a `<'…'>` ref -- `container`, `columns`,
        `offset` -- and the order is the order the refs appear in. mdn's
        array is NOT that order for `offset`, which puts `offset-anchor`
        before `offset-rotate` where the grammar has the rotate inside the
        head group and the anchor after the slash;
      * some longhand named by a TYPE instead -- `font`, whose
        `<font-variant-css2>` and `<font-width-css3>` name `font-variant`
        and `font-stretch`, the second being a renaming this data file does
        not record. Then the array's order is used, but only after checking
        that the refs it CAN see appear in it in the grammar's relative
        order. An array that disagrees is refused and the property stays
        shape 0.
    """
    syn = syntax_of(name)
    branch = refs_branch(syn)
    if branch is None:
        return None
    # ONE SLASH, AND THE COUNT IS THE CHECK. `mask-border` writes
    # `[ / <'width'>? [ / <'outset'> ]? ]?` -- two slashes, nested -- and a
    # regex looking for the bracketed form finds the INNER one and reports a
    # head and a rest that are not there. A branch with more than one solidus
    # is not this shape and is refused rather than half-matched.
    if branch.count("/") != 1:
        return None
    m = SLASH_GROUP.search(branch)
    if not m:
        return None
    grammar_refs = [r for r in REF.findall(branch)]
    if len(grammar_refs) != len(set(grammar_refs)):
        return None
    if set(grammar_refs) == set(kids):
        order = grammar_refs
    else:
        if not set(grammar_refs) <= set(kids):
            return None
        seen = [kids.index(r) for r in grammar_refs]
        if seen != sorted(seen):
            return None
        order = list(kids)
    if len(order) != len(kids) or set(order) != set(kids):
        return None
    if m.group(1) not in order:
        return None
    return order


def slash_refs_extra(name, order):
    """The slash slot's index and the mandatory mask, for a `SH_SREFS`.

    ONE NUMBER AND ONE MASK is the whole of what this shape needs beyond
    the order: which longhand the `[ / … ]?` names, and which longhands a
    value may not omit. The second is what tells `font: caption` from
    `font: 12px serif` -- `caption` is a perfectly good `<family-name>`,
    so the solver finds a unique reading and is wrong; `<'font-size'>`
    being mandatory is what refuses it (D543).
    """
    branch = refs_branch(syntax_of(name))
    slot = order.index(SLASH_GROUP.search(branch).group(1))
    must = mandatory_refs(branch)
    if must is None:
        return None
    mask = 0
    for r in must:
        mask |= 1 << order.index(r)
    return slot, mask


WHITE_SPACE = re.compile(
    r"normal \| pre \| pre-wrap \| pre-line \| "
    r"<'([-a-z0-9]+)'> \|\| <'([-a-z0-9]+)'>")


def ws_order(name):
    """`normal | pre | pre-wrap | pre-line | <'a'> || <'b'>` -- `white-space`.

    THE FOUR KEYWORDS ARE PROSE, css-text-4 §3's table of what each sets
    `white-space-collapse` and `text-wrap-mode` to, so the shape carries
    only the longhands and their order and `nome.shorthand` writes the
    table beside the code that needs it, as it does `flex`'s defaults.
    Both operands must be properties the file has.
    """
    if name not in raw:
        return None
    m = WHITE_SPACE.fullmatch(syntax_of(name))
    if not m:
        return None
    o = list(m.groups())
    if len(set(o)) != 2 or any(x not in raw for x in o):
        return None
    return o


FLEX = re.compile(
    r"none \| \[ <'([-a-z0-9]+)'> <'([-a-z0-9]+)'>\? \|\| <'([-a-z0-9]+)'> \]")


def flex_order(name, kids):
    """`none | [ <'a'> <'b'>? || <'c'> ]` -- `flex`, and today only it.

    THE GRAMMAR NAMES ALL THREE LONGHANDS AND IN THE ORDER THE VALUE
    WRITES THEM, so the order is read out of the syntax rather than
    taken from the data file's array -- the same test every other shape
    here applies, and the same refusal when the two disagree.

    WHAT THE SHAPE CANNOT CARRY IS THE DEFAULTS, and it does not try.
    css-flexbox 7.1.1 gives an omitted `flex-grow` the value 1, an
    omitted `flex-shrink` 1 and an omitted `flex-basis` 0%, none of
    which is that property's initial value and none of which is in this
    file's reach: it knows grammars and longhand lists, and those three
    numbers are prose. `nome.shorthand` writes them, beside the code
    that needs them, exactly as it writes css-grid's three sentences
    about an omitted grid line.
    """
    m = FLEX.fullmatch(syntax_of(name))
    if not m:
        return None
    o = list(m.groups())
    if sorted(o) != sorted(kids) or len(set(o)) != 3:
        return None
    return o


GRID_TEMPLATE = re.compile(
    r"none \| \[ <'([-a-z0-9]+)'> / <'([-a-z0-9]+)'> \] \| "
    r"\[ <line-names>\? <string> <track-size>\? <line-names>\? \]\+ "
    r"\[ / <explicit-track-list> \]\?")


def grid_template_order(name, kids):
    """`none | [ <'r'> / <'c'> ] | [ …<string>… ]+ [ / …]?` -- `grid-template`.

    THE THIRD LONGHAND IS THE ONE THE GRAMMAR DOES NOT NAME, and that is
    the check rather than an assumption: two of the three appear as
    `<'longhand'>` references and the areas are written as `<string>+`,
    so the remaining longhand is identified by ELIMINATION and refused
    unless exactly one remains. That is the same move `grid_lines_order`
    makes for a different reason -- there no longhand is named and the
    order comes from the names; here two are named and the third is what
    is left.

    THE ORDER IS ROWS, COLUMNS, AREAS, which is the order the second
    branch writes the two it names and then the one it does not. It is
    not a value order -- no form of this shorthand lays its three
    longhands out in a line -- so what the order means here is only which
    slot `nome.shorthand` fills first; the expander names all three.
    """
    m = GRID_TEMPLATE.fullmatch(syntax_of(name))
    if not m:
        return None
    rows, cols = m.groups()
    rest = [k for k in kids if k not in (rows, cols)]
    if len(kids) != 3 or len(rest) != 1:
        return None
    return [rows, cols, rest[0]]


GRID_SH = re.compile(
    r"<'([-a-z0-9]+)'> \| <'([-a-z0-9]+)'> / \[ auto-flow && dense\? \] "
    r"<'([-a-z0-9]+)'>\? \| \[ auto-flow && dense\? \] <'([-a-z0-9]+)'>\? "
    r"/ <'([-a-z0-9]+)'>")

LITERAL = re.compile(r"(?<![<'\-])\b([a-z][-a-z0-9]*)\b(?!['>\-])")


def grid_order(name, kids):
    """`grid`, whose three branches are `grid-template` and two auto-flows.

    mdn's LONGHAND LIST FOR THIS ONE IS STALE AND THE GENERATOR SAYS SO
    RATHER THAN TRUSTING IT. It carries ten names; css-grid-2 §7.8 sets
    six -- "all of the explicit grid properties ... and all the implicit
    grid properties ... but not the gutter properties" -- and the four
    extra are `grid-column-gap`, `grid-row-gap`, `column-gap` and
    `row-gap`, which an older draft did reset. That is D549's finding in
    a third place: mdn transcribes one level's prose beside another
    level's grammar, and the file contradicts itself.

    SO THE SIX ARE DERIVED AND THE FOUR ARE REPORTED. The derivation is
    the grammar's own:

      * the `<'longhand'>` references, TRANSITIVELY -- `<'grid-template'>`
        is a shorthand, so its three longhands are grid's three;
      * plus any longhand whose OWN syntax uses a LITERAL that grid's
        grammar also uses. `dense` is one, and `grid-auto-flow` is the
        only property in the list whose syntax contains it -- which is
        how the one longhand the grammar reaches by keyword rather than
        by reference is found without being named here.

    Both halves are checks, not lookups: the shape is refused unless the
    derivation lands on exactly six, unless mdn's list CONTAINS all six,
    and unless every name left over is one of the four gutters. A
    different disagreement is a different fact and should stop the
    generator rather than be absorbed by it.
    """
    m = GRID_SH.fullmatch(syntax_of(name))
    if not m:
        return None
    tmpl, rows1, autocols, autorows, cols2 = m.groups()
    got = []
    for r in (tmpl, rows1, cols2, autorows, autocols):
        # A REFERENCED SHORTHAND CONTRIBUTES ITS OWN SHAPE'S ORDER and not
        # mdn's array: `grid-template` is rows, columns, areas once its own
        # rule has run, and grid's slots should read the same way round as
        # the property it delegates to.
        kin_order = shape_of(r)[1] if longhands(r) else [r]
        for x in kin_order:
            if x not in got:
                got.append(x)
    lits = set(LITERAL.findall(syntax_of(name)))
    by_keyword = [k for k in kids
                  if k not in got
                  and any(re.search(r"\b" + re.escape(l) + r"\b", syntax_of(k))
                          for l in lits)]
    if len(by_keyword) != 1:
        return None
    got.append(by_keyword[0])
    if len(got) != 6 or any(g not in kids for g in got):
        return None
    # THE LEFTOVERS ARE NAMED, so that a fifth one appearing is a refusal
    # rather than a silent widening of what this rule will absorb.
    if sorted(set(kids) - set(got)) != ["column-gap", "grid-column-gap",
                                        "grid-row-gap", "row-gap"]:
        return None
    return got


def shape_of(name):
    kids = longhands(name)
    if name == "font-variant":
        return SH_ANY, kids
    if not kids:
        return SH_NONE, kids
    if name in LEGACY_BREAK:
        return SH_LEGACY, kids
    if kids == CLAMP_LONGHANDS:
        return SH_CLAMP, kids
    o = ws_order(name)
    if o:
        return SH_WS, o
    o = grid_lines_order(name, kids)
    if o:
        return SH_GRID, o
    o = flex_order(name, kids)
    if o:
        return SH_FLEX, o
    o = grid_template_order(name, kids)
    if o:
        return SH_GTMPL, o
    o = grid_order(name, kids)
    if o:
        return SH_GRIDSH, o
    o = slash_box_order(name, kids)
    if o:
        return SH_SLASH, o
    o = box_order(name, kids)
    if o:
        return SH_BOX, o
    o = corner_box_order(name, kids)
    if o:
        return SH_BOX, o
    o = pair_order(name, kids)
    if o:
        return SH_PAIR, o
    o = axis_pair_order(name, kids)
    if o:
        return SH_PAIR, o
    o = all_order(name, kids)
    if o:
        return SH_ALL, o
    o = reps_order(name, kids)
    if o:
        return SH_REPS, o
    o = clist_order(name, kids)
    if o:
        return SH_CLIST, o
    o = clany_order(name, kids)
    if o:
        return SH_CLANY, o
    o = any_order(name, kids)
    if o:
        return SH_ANY, o
    o = slash_refs_order(name, kids)
    if o:
        return SH_SREFS, o
    return SH_NONE, kids


def draft_props(dirname):
    """The draft properties `kin/scripts/draftprops.txt` names, as rows in
    mdn's own shape so nothing downstream has to know where they came from.

    THE SET IS mdn's AND A FEW NAMES ARE NOT IN IT. A property a Working
    Draft adds is not in `properties.json`, so `propname` answered `no row`
    and every stylesheet that wrote one had the declaration dropped -- while
    the module implementing it was already in `kin/`. The list says which
    module reads each one, and takes the grammar from the SPECIFICATION IT
    NAMES, because two of them are defined twice and by different values.
    """
    here = os.path.dirname(os.path.abspath(__file__))
    out = {}
    with open(os.path.join(here, "draftprops.txt")) as f:
        for line in f:
            line = line.split("#")[0].strip()
            if not line:
                continue
            bits = line.split()
            name, spec = bits[0], bits[1]
            # `mdn` AS THE SPEC is a property mdn HAS and does not mark
            # standard -- the legacy `page-break-*`, which css-break-3 §3.4
            # keeps as shorthands and every print stylesheet still writes, and
            # which webref does not carry at all. Its row is mdn's own (D887).
            if spec == "mdn":
                if name not in raw:
                    raise SystemExit(f"{name}: mdn has no row for it")
                out[name] = dict(raw[name], status="standard")
                continue
            d = json.load(open(os.path.join(dirname, "webref", spec + ".json")))
            for pr in d.get("properties", []):
                if pr["name"] != name or not pr.get("value"):
                    continue
                out[name] = {
                    "syntax": pr["value"],
                    "initial": pr.get("initial") or "",
                    "inherited": (pr.get("inherited") or "").startswith("yes"),
                    "status": "standard",
                }
            if name not in out:
                raise SystemExit(f"{name}: {spec} has no grammar for it")
    return out


raw.update(draft_props(os.path.dirname(os.path.abspath(sys.argv[1]))))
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

from nomevocab import PROPERTIES, LEGACY
for name, (initial, syntax) in list(PROPERTIES.items()) + list(LEGACY.items()):
    raw[name] = dict(initial=initial, syntax=syntax, inherited=False)
order = sorted(names) + sorted(PROPERTIES) + sorted(LEGACY)
index = {n: i for i, n in enumerate(order)}

blob, initials, rows, lh = [], [], [], []
shapes = {SH_NONE: 0, SH_BOX: 0, SH_PAIR: 0, SH_ANY: 0, SH_SLASH: 0,
          SH_SREFS: 0, SH_GRID: 0, SH_ALL: 0, SH_REPS: 0, SH_CLIST: 0,
          SH_CLANY: 0, SH_FLEX: 0, SH_GTMPL: 0, SH_GRIDSH: 0,
          SH_WS: 0, SH_LEGACY: 0, SH_CLAMP: 0}
for n in order:
    v = raw[n]
    shape, kids = shape_of(n)
    shapes[shape] += 1
    # THE ORDER IS THE SHAPE'S. For a recognised shape the list is emitted in
    # VALUE order, so a consumer reads `longhand-at(row, 0)` and gets the
    # longhand the first value belongs to. For shape 0 it stays as mdn had it,
    # because there is no order to claim.
    initial = v["initial"] if isinstance(v["initial"], str) else ""
    if n == "stroke":
        initial = "none"  # SVG2 painting, not mdn's stale shorthand metadata
    flags = (1 if v.get("inherited") else 0) | (2 if kids else 0)
    slot, must = -1, 0
    if shape == SH_ANY:
        slot, must = any_extra(n, kids)
    if shape == SH_CLANY:
        # WHICH SLOT IS THE ONE AFTER THE SOLIDUS. `background`'s layer
        # writes the position and the size as ONE `||` operand, because a
        # size may only follow a position; the slot before this one is
        # the position. -1 when the layer has no such operand.
        got = clany_layer(n, kids)
        slot, must = got[1], got[2]
    if shape == SH_SREFS:
        extra = slash_refs_extra(n, kids)
        if extra is None:
            sys.exit("properties: %s has a slashed shape and no slot" % n)
        slot, must = extra
    rows.append((len(blob), len(n), flags,
                 len(initials), len(initial), len(lh), len(kids), shape,
                 slot, must))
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
    if shape in (SH_ANY, SH_CLANY):
        assert len(kids) == len(set(kids)), (n, kids)
        assert set(kids) == set(longhands(n)), (n, kids)
        # THE BOUND IS THE MASK AND NOT THE DATA. This read `<= 5` when
        # five was the most longhands any `||` shorthand had; `animation`
        # has nine and `mask-border` six, and `bit-of` was once five cases
        # written against the same stale fact (D544). What actually bounds
        # it is `solve`'s `used`, an i32 bitmask, so a slot must fit below
        # the sign bit.
        assert 2 <= len(kids) <= 31, (n, kids)
    if shape == SH_SLASH:
        assert len(kids) == 4, (n, kids)
        assert len(set(kids)) == 4, (n, kids)
    if shape == SH_GRID:
        assert len(kids) in (2, 4), (n, kids)
        assert len(kids) == len(set(kids)), (n, kids)
    if shape == SH_SREFS:
        slot, must = slash_refs_extra(n, kids)
        assert 0 <= slot < len(kids), (n, slot)
        # THE MASK NAMES LONGHANDS THAT EXIST, and no more: a bit past the
        # list would be a mandatory longhand nothing could ever satisfy.
        assert 0 <= must < (1 << len(kids)), (n, must)
        # AND THE SLASH SLOT IS NEVER MANDATORY -- it sits behind a `?`.
        assert (must >> slot) & 1 == 0, (n, slot, must)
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
WELL_KNOWN = ["color", "list-style", "list-style-image",
              "list-style-type",
              "animation", "animation-delay", "animation-duration",
              "transition", "transition-delay", "transition-duration",
              "background", "background-clip", "background-origin",
              # `grid` DELEGATES ITS FIRST BRANCH to `grid-template` by
              # splicing one in, which `sh-expand`'s walk then expands --
              # so it has to name that property, and a shorthand is as
              # nameable here as a longhand. D619.
              "grid-template",
              # THE COMPUTED-TEXT TABLE'S SLOTS (D1034): `nome.usedtext`
              # names the properties a host fills its table with, and the
              # host asks kin which rows they are rather than spelling them.
              "white-space-collapse", "text-wrap-mode", "text-align",
              "direction", "hyphens", "hyphenate-character", "hyphenate-limit-chars", "hyphenate-limit-lines",
              "hyphenate-limit-zone", "initial-letter", "text-transform", "unicode-bidi",
              "float", "float-reference", "position", "display",
              "border-top-style", "border-right-style",
              "border-bottom-style", "border-left-style",
              "column-rule-style", "align-self", "align-items",
              "writing-mode", "break-before", "break-after", "break-inside",
              "box-decoration-break", "orphans", "widows",
              # AND THE LENGTHS' (D1038): `nome.usedlen` reads these.
              "font-size", "line-height", "letter-spacing", "word-spacing",
              "tab-size", "vertical-align", "opacity",
              "margin-top", "margin-right", "margin-bottom", "margin-left",
              "padding-top", "padding-right", "padding-bottom",
              "padding-left", "border-top-width", "border-right-width",
              "border-bottom-width", "border-left-width",
              "column-rule-width", "width", "height", "min-width",
              "max-width", "min-height", "max-height", "text-indent",
              # THE REMAINING LENGTH READERS (D1040, HK.1 Lengths, third
              # slice): insets, flex-basis and the gaps, column-width, the
              # font-size-chain writer `grid-template-*` and `shape-outside`
              # need, and `shape-margin`.
              "top", "right", "bottom", "left", "flex-basis", "row-gap",
              "column-gap", "column-width", "text-decoration-thickness",
              "shape-margin", "grid-template-columns", "grid-template-rows",
              "grid-auto-rows", "grid-auto-columns", "shape-outside",
              # THE COLOUR PROPERTIES (D1041, HK.1 Box keywords' last item):
              # `color` itself is already above. `nome.usedtext`'s
              # `ut-colour-word` reads these through the table instead of a
              # fresh `Value` and tokenize per call.
              "text-decoration-color", "background-color",
              "border-top-color", "border-right-color",
              "border-bottom-color", "border-left-color",
              "column-rule-color",
              # THE LAYER-LIST READ'S FIRST CONSUMER (D1042, HK.1's last
              # item): `nome.valuelist`'s `vl-item` finds one layer of this
              # list, and `ut-bg-repeat-half` decodes it over the
              # pre-built `kwt-bg-repeat` table.
              "background-repeat",
              # THE LAYER-LIST READ'S SECOND CONSUMER (HK.1's close):
              # `background-size`, `vl-item` over its own keyword table and
              # a length or bare percentage read in the writer's context.
              "background-size",
              # AND THE THIRD: `background-position`'s own per-layer axes
              # (`background-origin`/`background-clip` are WELL_KNOWN
              # already, from the shorthand solver's own need). AND
              # `object-position`, a single (unlayered) `<position>` read by
              # the SAME decoder -- the host's `positionAxesOf` served both.
              "background-position", "object-position",
              # AND THE LAST LAYER-LIST READ (HK.1's own close): the eight
              # `border-*-radius` longhands, each a space-separated
              # horizontal/vertical pair rather than a comma list, but read
              # by the same font-size-chain machinery as every other length.
              "border-top-left-radius", "border-top-right-radius",
              "border-bottom-right-radius", "border-bottom-left-radius",
              # THE PAINT ARENA BUILDERS (HK.2): `nome.paintfill` asks
              # `visibility` for every box it paints.
              "visibility", "z-index", "object-fit",
              # AND THE LAYOUT ARENA BUILDERS' (HK.2): `nome.layoutfill`.
              "flex-grow", "flex-shrink", "flex-direction",
              "justify-content", "flex-wrap", "align-content",
              "column-count", "column-fill", "grid-template-areas",
              "grid-column-start", "grid-column-end", "grid-row-start",
              "grid-row-end", "justify-self", "justify-items",
              "grid-auto-flow", "box-sizing", "overflow-x", "overflow-y",
              "clear", "list-style-position", "content-visibility",
              "caption-side",
              # AND THE TEXT PASS'S (HK.3): the font properties `fp-choose`
              # reads and the decoration words `nome.textpass` splits.
              "font-family", "font-weight", "font-style", "font-stretch",
              "text-decoration-line", "text-decoration-style",
              # AND THE BACKGROUND PICTURES (D1095): `nome.paintfill`'s
              # `pf-layer-tables` reads `background-image`'s comma list.
              "background-image",
              # AND THE MARGIN PASS'S (D1110): a page-margin box's `content`
              # and the page context's `counter-reset`/`counter-increment`,
              # read from the `@page` candidates the cascade keeps.
              "content", "counter-reset", "counter-increment",
              # AND THE NAMED STRINGS' (D1112): `string-set` is a slot of the
              # computed-text table, read by the margin pass.
              "string-set",
              # AND THE GENERATED CONTENT'S (HK.5): `nome.generated` reads
              # the counter properties and `quotes` for every element.
              "counter-set", "quotes", "bookmark-level", "bookmark-state", "bookmark-label",
              "border-collapse", "border-spacing", "table-layout", "empty-cells",
              "math-style", "math-depth",
              "footnote-display", "footnote-policy", "page",
              "border-image-source", "border-image-slice", "border-image-width",
              "border-image-outset", "border-image-repeat", "border",
              "word-break", "overflow-wrap", "line-break"]
WELL_KNOWN += [n for n in ['font-kerning', 'font-variant-numeric', 'font-variant-ligatures', 'font-variant-caps', 'font-variant-position', 'font-feature-settings', 'font-variant-east-asian', 'font-variant-alternates', 'font', 'font-variant', 'font-size-adjust', 'font-language-override', 'text-overflow', 'transform', 'transform-origin', 'transform-box', 'box-shadow', 'text-shadow', 'outline', 'outline-style', 'outline-width', 'outline-color', 'outline-offset', 'aspect-ratio', 'text-align-last', 'text-justify', 'clip-path', 'mask-image', 'mask-mode', 'mask-size', 'mask-position', 'mask-repeat', 'mask-origin', 'mask-clip', 'mask-composite', 'mix-blend-mode', 'isolation', 'image-rendering', 'filter', 'appearance', 'accent-color', 'column-span'] if n not in WELL_KNOWN]
# B3 (D1299): the variation and synthesis properties a derived face reads.
WELL_KNOWN += [n for n in ['font-variation-settings', 'font-optical-sizing', 'font-synthesis-weight', 'font-synthesis-style', 'font-synthesis'] if n not in WELL_KNOWN]
# B6: `background-attachment`, whose `fixed` anchors a layer to the page.
WELL_KNOWN += [n for n in ['background-attachment'] if n not in WELL_KNOWN]
# B7 (D1321): `line-clamp`, which a paragraph's lines stop at.
WELL_KNOWN += [n for n in ['line-clamp'] if n not in WELL_KNOWN]
# D1435: the three longhands `line-clamp` and `-webkit-line-clamp` expand into.
WELL_KNOWN += ["max-lines", "block-ellipsis", "continue"]
# B7 (D1323): the two a query container is made of.
WELL_KNOWN += [n for n in ['container-type', 'container-name'] if n not in WELL_KNOWN]
WELL_KNOWN += ["backdrop-filter"]
# B9: `text-orientation` and `text-combine-upright`, read by `nome.vertical`.
WELL_KNOWN += ["text-orientation", "text-combine-upright"]
# B14: css-text-4 8.4/8.5, read by `nome.cjkspace`.
WELL_KNOWN += ["text-autospace", "text-spacing-trim"]
# B14: css-ruby-1 3/4 and css-text-decor-4 3, read by `nome.ruby`.
WELL_KNOWN += ["ruby-position", "ruby-align", "ruby-overhang",
               "text-emphasis-style", "text-emphasis-color", "text-emphasis-position"]
# B14: css-text-3 9.2, read by `nome.hang`.
WELL_KNOWN += ["hanging-punctuation"]
# B12: css-text-4 6.3.6, read by `nome.lines`; css-page-floats 5.1, read by
# `nome.layoutbreak`.
WELL_KNOWN += ["hyphenate-limit-last", "float-defer"]
# B23: css-images-3 `image-orientation`, read by `nome.usedtext`.
WELL_KNOWN += ["image-orientation"]
# B19 (D1406): css-masking-1 §8's mask border, read by `nome.usedtext` and
# `nome.htmlmask`; `mask`, which §7.9 says resets all six (`nome.shorthand`).
WELL_KNOWN += ["mask", "mask-border-source", "mask-border-slice", "mask-border-width",
               "mask-border-outset", "mask-border-repeat", "mask-border-mode"]
# D1413: css-shapes-1 §6.2, read by `nome.projloop` for an image shape.
WELL_KNOWN += ["shape-image-threshold"]
# D1419: css-page-floats 7, read by `nome.projloop` for a page float.
WELL_KNOWN += ["float-offset"]
# D1436: the later stacking-context triggers `nome.stacking` reads --
# css-contain-2's `contain`, css-will-change-1's `will-change`, and
# css-transforms-2's `perspective` and `transform-style`.
WELL_KNOWN += ["contain", "will-change", "perspective", "transform-style"]
# D1555: css-flexbox-1 5.4's `order`, the order-modified document order
# `nome.layoutfill` sorts each flex and grid container's items by.
WELL_KNOWN += ["order"]
# VT3 (VT-125): the animation longhands `nome.animate` reads, and the
# individual transforms `nome.usedtext` folds into `transform`.
WELL_KNOWN += ["animation-name", "animation-timing-function",
               "animation-iteration-count", "animation-direction",
               "animation-fill-mode", "animation-play-state",
               "animation-composition", "translate", "rotate",
               "scale"]
# VT4: the transition longhands `nome.transit` reads, and `interpolate-size`.
WELL_KNOWN += ["transition-property", "transition-timing-function",
               "transition-behavior", "interpolate-size", "animation-timeline"]
for n in WELL_KNOWN:
    assert n in index, n
known = "\n".join(
    f"(defn ^:pub ^I32 prop-{n} [] (return {index[n]}))" for n in WELL_KNOWN)

known += "\n(defn ^:pub ^I32 prop-extension-start [] (return %d))" % index[sorted(PROPERTIES)[0]]
# D1412: each extension row by name (`prop-nome-inset-inside`), which
# `nome.usedtext`'s sparse slots read (SPEC 12.2).
known += "\n" + "\n".join(
    f"(defn ^:pub ^I32 prop{n} [] (return {index[n]}))" for n in sorted(PROPERTIES))
# D1321: the legacy `-webkit-` rows, after the extensions; `propname` scans
# them only for a `-webkit-` name, so the standard rows' binary search and
# every row number before them are unchanged.
known += "\n(defn ^:pub ^I32 prop-legacy-start [] (return %d))" % index[sorted(LEGACY)[0]]
known += "\n" + "\n".join(
    f"(defn ^:pub ^I32 prop{n} [] (return {index[n]}))" for n in sorted(LEGACY))

# VT3 (VT-125): EACH ROW'S ANIMATION TYPE, mdn's `animationType` mapped to
# `nome.interp`'s `ak-` kinds: 0 not animatable, 1 discrete, 2 by computed
# value (numbers, lengths, percentages, calc(), colours -- the generic token
# walk), 3 integer, 4 visibility, 5 transform list, 6 filter list, 7 box
# shadow list, 8 basic shape, 9 position list, 10 background-size list,
# 11 translate, 12 rotate, 13 scale, 14 text shadow list, 16 a number whose
# percentage is that number hundredths (the opacities). A shorthand is 0: a
# keyframe's shorthand is expanded before anything animates it.
ANIM_TYPES = {"notAnimatable": 0, "discrete": 1, "superellipseInterpolation": 1,
              "discreteButVisibleForDurationWhenAnimatedNone": 1,
              "byComputedValueType": 2, "byComputedValue": 2, "lpc": 2,
              "length": 2, "color": 2, "number": 2, "simpleListOfLpc": 2,
              "simpleListOfLpcDifferenceLpc": 2, "rectangle": 2,
              "numberOrLength": 2, "asIfPossibleOtherwiseDiscrete": 2,
              "byComputedValueTypeNormalAnimatesAsObliqueZeroDeg": 2,
              "integer": 3, "filterList": 6,
              "basicShapeOtherwiseNo": 8, "position": 9}
ANIM_BY_NAME = {"visibility": 4, "transform": 5, "translate": 11, "rotate": 12, "scale": 13,
                "font-variation-settings": 2, "box-shadow": 7,
                "text-shadow": 14, "background-position": 9,
                "mask-position": 9, "object-position": 9,
                "background-size": 10, "mask-size": 10,
                "background-position-x": 2, "background-position-y": 2,
                "stroke-dasharray": 2, "background-clip": 1,
                "background-origin": 1, "opacity": 16, "fill-opacity": 16,
                "stroke-opacity": 16, "flood-opacity": 16,
                "stop-opacity": 16,
                # VT4 (VT-135, VT-137): display and content-visibility keep the
                # non-none (non-hidden) end for the whole interval; the sizes
                # interpolate calc-size() and, under interpolate-size, keywords.
                "display": 17, "content-visibility": 18,
                "width": 19, "height": 19, "min-width": 19, "min-height": 19,
                "max-width": 19, "max-height": 19, "inline-size": 19,
                "block-size": 19, "min-inline-size": 19, "min-block-size": 19,
                "max-inline-size": 19, "max-block-size": 19, "flex-basis": 19}
anims = []
for n in order:
    if longhands(n):
        anims.append(0)
    elif n in ANIM_BY_NAME:
        anims.append(ANIM_BY_NAME[n])
    else:
        t = raw[n].get("animationType")
        anims.append(ANIM_TYPES.get(t, 1) if isinstance(t, str) else 1)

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
;; longhand-at longhand-count shape slash-slot must-mask]`. The last two are
;; shape 5's alone and are -1 and 0 for every other row: which longhand the
;; `[ / … ]?` group names, and which longhands a value may not omit. The
;; second is what tells `font: caption` from `font: 12px serif`.
;; `flags` is bit 0 for inherited and bit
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
;;   7  ALL, one value to every longhand -- `marker`. Claimed only when
;;      every longhand's syntax IS the shorthand's
;;   8  REPS, a `{{1,n}}` whose repetition is more than one component, so
;;      the repetitions are found by the grammar and the 1-to-n rule
;;      runs over THEM -- `contain-intrinsic-size`
;;   9  CLIST, `[ <'A'> <'B'>? ]#`, each longhand taking the
;;      comma-joined list of its own halves
;;  10  CLANY, `<layer>#` where the layer is a `||` over the longhands
;;      -- `animation`. Shape 3 per item, then the same comma-joined
;;      lists shape 9 builds
;;   0  no generic rule -- `font`, `grid`, `flex`, `transition`
;;   1  BOX, four longhands, the 1-to-4-value rule, walked clockwise:
;;      top right bottom left for an edge list, and top-left top-right
;;      bottom-right bottom-left for a corner one -- `corner-shape`
;;   2  PAIR, two longhands, one value for both or one each. The two are
;;      an axis: start then end, left then right, top then bottom, width
;;      then height
;;   3  ANY, `A || B || ...`: the components partition into contiguous runs,
;;      one per longhand, in any order, and an omitted longhand takes its
;;      initial value. WHICH run is which is decided by the longhands' own
;;      grammars, so the order here is only what a tie is broken by.
;;
;; {shapes[SH_BOX]} properties are box shorthands, {shapes[SH_PAIR]} are pairs, {shapes[SH_ANY]} are `||`, {shapes[SH_SLASH]} is a slash-box, {shapes[SH_SREFS]} are a head with a slashed tail and {shapes[SH_GRID]} are grid-line slots, {shapes[SH_ALL]} is one value to every longhand {shapes[SH_REPS]} is a grammar-found repetition {shapes[SH_CLIST]} are comma lists of pairs {shapes[SH_CLANY]} are comma lists of `||` {shapes[SH_FLEX]} is `flex`, whose omitted longhands take a default that is not their initial value, {shapes[SH_GTMPL]} is `grid-template`, three grammars in one, {shapes[SH_GRIDSH]} is `grid`, whose longhands are derived because mdn's list for it is a level out of date, {shapes[SH_WS]} is `white-space`, whose four keywords are prose, {shapes[SH_LEGACY]} are the legacy `page-break-*`, each one longhand by a keyword map, and {shapes[SH_CLAMP]} are `line-clamp` and `-webkit-line-clamp`, each the three longhands by css-overflow-4 5.1's prose. mdn's own array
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
  :stride 10
  :data [{flat([x for r in rows for x in r], per=16)}]
  :accessors {{^I32 prop-count [^I32 ignored]
              ^I32 prop-at [^I32 ignored ^I32 i ^I32 f]}})

(defdata ^:pub initial-bytes
  :emitter kin.lang/flat-array
  :data [{flat(initials)}]
  :accessors {{^I32 initial-byte-count [^I32 ignored]
              ^I32 initial-byte [^I32 ignored ^I32 i]}})

(defdata ^:pub anim-types
  :emitter kin.lang/flat-array
  :data [{flat(anims)}]
  :accessors {{^I32 prop-anim [^I32 ignored ^I32 i]}})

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
