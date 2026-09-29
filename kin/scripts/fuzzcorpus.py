#!/usr/bin/env python3
"""Generates a cascade corpus from seeds -- P8.5's generator.

WHY A CORPUS FILE AND NOT FOUR GENERATORS. P8.5 says "generate documents, assert the
four agree", and the obvious reading is a generator per language. That measures the
GENERATORS: four random streams that drifted would fail the gate with nothing wrong in
nome, and four that drifted identically would pass while testing less than they claim.

So the generator is one program and its output is a FILE in the format
`test/engine/cascade.txt` already uses -- which means the four-arm comparison P8.5
asks for is one that already exists and is already gated. What was missing was never
the assertion; it was documents nobody chose.

AND THE PRNG IS WRITTEN OUT HERE rather than taken from `random`. Python's Mersenne
Twister is not promised to be stable across versions, and a corpus that changed with
the interpreter would make a failing seed unreproducible -- which is the one thing a
property test must not be. An LCG is four lines and its stream is a fact.
"""
import sys

MASK = (1 << 64) - 1


class Rng:
    """Numerical Recipes' LCG, 64-bit. Small, stable, and stated."""

    def __init__(self, seed):
        self.s = (seed * 2862933555777941757 + 3037000493) & MASK

    def next(self):
        self.s = (self.s * 6364136223846793005 + 1442695040888963407) & MASK
        return (self.s >> 33) & 0x7FFFFFFF

    def below(self, n):
        return self.next() % n

    def pick(self, xs):
        return xs[self.below(len(xs))]

    def chance(self, n):
        """One in `n`."""
        return self.below(n) == 0


# THE TAGS ARE ONES HTML'S RENDERING SECTION TREATS DIFFERENTLY, not an alphabet: a
# document of `<div>`s exercises one rule of the user-agent sheet and a document with
# a `<li>`, a `<td>` and an `<em>` in it exercises the parts that disagree.
TAGS = ["div", "span", "p", "em", "strong", "li", "ul", "ol", "dd", "dt",
        "blockquote", "pre", "h1", "h3", "table", "tbody", "tr", "td", "th",
        "figure", "figcaption", "address", "hr", "b", "i", "small", "code"]

# AND THE PROPERTIES ARE THE ONES THE CORPUS ALREADY ASKS ABOUT, because a generated
# document is only worth running if the dump prints an answer for it -- a property no
# arm reads cannot differ.
DECLS = [
    ("color", ["red", "navy", "teal", "olive", "currentcolor", "inherit",
               "rgb(1 2 3)", "#abc"]),
    ("display", ["block", "inline", "inline-block", "none", "flow-root",
                 "list-item", "table-cell", "inherit"]),
    ("width", ["1px", "50%", "auto", "10em", "calc(1px + 2em)", "min-content"]),
    ("margin-top", ["0", "1px", "1em", "auto", "-3px", "10%"]),
    ("margin-block-start", ["2px", "auto", "0"]),
    ("margin-right", ["3px", "auto"]),
    ("padding-top", ["4px", "0", "5%"]),
    ("left", ["6px", "auto", "0"]),
    ("float", ["left", "right", "none", "inline-start"]),
    ("writing-mode", ["horizontal-tb", "vertical-rl", "vertical-lr"]),
    ("direction", ["ltr", "rtl"]),
    ("list-style-type", ["disc", "decimal", "none", "square"]),
    ("list-style-position", ["inside", "outside"]),
    ("box-sizing", ["border-box", "content-box"]),
    ("font-size", ["12px", "1.5em", "larger", "50%"]),
    ("background-color", ["transparent", "red", "rgb(0 0 0 / 50%)"]),
    ("flex-basis", ["auto", "content", "10px"]),
    # SHORTHANDS, because expansion is where a host can differ from another about
    # which longhands a declaration set and in what order.
    ("margin", ["1px", "1px 2px", "1px 2px 3px", "1px 2px 3px 4px"]),
    ("padding", ["5px", "5px 6px"]),
    ("list-style", ["square inside", "none"]),
    # AND CUSTOM PROPERTIES WITH `var()`, which is the substitution pass.
    ("--w", ["7px", "8em", "red"]),
    ("--c", ["teal", "var(--w)"]),
    ("--l", ["square", "decimal"]),
]

VAR_USES = [("width", "var(--w)"), ("color", "var(--c)"),
            ("list-style-type", "var(--l)"),
            ("width", "var(--nope, 9px)"), ("color", "var(--c, olive)")]

# THE GLOBAL KEYWORDS, which are the cascade's own vocabulary rather than any
# property's: `revert` goes back an ORIGIN and `unset` goes to inherited-or-initial,
# and a host that treated the two alike would answer most documents correctly.
GLOBALS = ["inherit", "initial", "unset", "revert", "revert-layer"]


# PRESENTATIONAL ATTRIBUTES, per tag, as the hints sheet actually spells them.
#
# WHY THIS EXISTS: a mutation that moved the hints sheet from the AUTHOR origin to the
# user-agent one SURVIVED four thousand generated documents, because not one of them
# had an attribute the hints sheet looks at -- so its origin never competed with
# anything and could not matter. HTML's presentational hints are a third sheet at the
# author origin with every selector in `:where()` (zero specificity), and the whole
# point of that arrangement is what happens when an author rule meets a hint.
#
# A GENERATOR THAT NEVER TRIPS A RULE HAS NOT TESTED THAT RULE, and the mutation is
# how the omission became visible rather than a thing I might have thought of.
HINT_ATTRS = {
    "ol": ['type="1"', 'type=a', 'type=I'],
    "ul": ["type=none", "type=circle", "type=square"],
    "li": ['type="1"', "type=disc", "type=square"],
    "table": ["align=left", "align=right", "align=center"],
    "tbody": ["align=center", "align=right"],
    "tr": ["align=left", "align=char"],
    "td": ["align=right", "valign=top", "nowrap"],
    "th": ["align=center", "valign=bottom"],
    "pre": ["wrap"],
    "div": ["align=center", "align=right"],
    "p": ["align=justify", "align=left"],
    "hr": ["align=center", "noshade"],
}


def selector(r, classes, ids, tags):
    """A selector over names the document actually uses, MOSTLY.

    A GENERATOR THAT ONLY EVER MATCHES TESTS THE CASCADE AND NOT THE MATCHER, so one
    in five names something absent -- which is the case where a host that matched too
    eagerly shows.
    """
    parts = []
    n = 1 + r.below(3)
    for _ in range(n):
        which = r.below(10)
        if which < 4:
            parts.append(r.pick(tags))
        elif which < 6:
            parts.append("." + r.pick(classes))
        elif which < 7:
            parts.append("#" + r.pick(ids))
        elif which < 8:
            parts.append(r.pick(tags) + "." + r.pick(classes))
        elif which < 9:
            parts.append(":not(." + r.pick(classes) + ")")
        elif which < 10:
            parts.append(r.pick(tags) + ":first-child")
        else:
            # AN ATTRIBUTE SELECTOR, whose operators are five different matches and
            # one of the places a matcher is most likely to be nearly right.
            parts.append(r.pick([
                "[id]", '[class~="a"]', '[id^="on"]', '[id$="ne"]',
                '[class*="ea"]', '[id|="one"]', '[class="a" i]']))
    sep = r.pick([" ", " > ", " ", " + ", " ~ "])
    return sep.join(parts)


def decls(r):
    out = []
    for _ in range(1 + r.below(4)):
        if r.chance(6):
            p, v = r.pick(VAR_USES)
        elif r.chance(7):
            p, _ = r.pick(DECLS)
            v = r.pick(GLOBALS)
        else:
            p, vs = r.pick(DECLS)
            v = r.pick(vs)
        # `!important` ON A MINORITY, because an origin-and-importance tie is the
        # part of the cascade with the most orderings to get wrong.
        if r.chance(7):
            v += " !important"
        out.append("%s: %s" % (p, v))
    return "; ".join(out)


def sheet(r, classes, ids, tags):
    rules = []
    for _ in range(1 + r.below(6)):
        s = selector(r, classes, ids, tags)
        d = decls(r)
        which = r.below(12)
        if which == 0:
            # A MEDIA CONDITION, which nome MARKS rather than prunes (D216) -- so a
            # host that pruned would answer a different value and not merely a
            # different count.
            q = r.pick(["print", "screen", "(min-width: 1px)",
                        "(orientation: landscape)", "not screen"])
            rules.append("@media %s { %s { %s } }" % (q, s, d))
        elif which == 1:
            # A LAYER, which is a whole tier of the cascade: an unlayered rule beats
            # a layered one at the same origin, and `revert-layer` above only means
            # anything inside one.
            rules.append("@layer %s { %s { %s } }"
                         % (r.pick(["base", "theme", "base, theme"]), s, d))
        elif which == 2:
            # AND A `supports()` CONDITION, which is STATIC: it asks about the
            # grammar and not about the document.
            q = r.pick(["(display: block)", "(display: nonsuch)",
                        "not (display: nonsuch)", "(color: red) and (width: 1px)"])
            rules.append("@supports %s { %s { %s } }" % (q, s, d))
        else:
            rules.append("%s { %s }" % (s, d))
    return " ".join(rules)


def tree(r, depth, classes, ids, tags):
    """One element and its children, as one line of HTML."""
    tag = r.pick(tags)
    attrs = ""
    if r.chance(2):
        attrs += ' class="%s"' % r.pick(classes)
    if r.chance(4):
        attrs += ' id="%s"' % r.pick(ids)
    if r.chance(6):
        attrs += ' style="%s"' % decls(r)
    # AND A PRESENTATIONAL ATTRIBUTE, often: the hints sheet is a whole tier of the
    # cascade and nothing reached it before.
    if tag in HINT_ATTRS and r.chance(3):
        attrs += " " + r.pick(HINT_ATTRS[tag])
    inner = ""
    # A DECLARATIVE SHADOW ROOT SOMETIMES, because a shadow tree's elements are in
    # the walk and its rules are not the document's.
    if depth > 0 and r.chance(9):
        inner += ('<template shadowrootmode="open"><style>%s { %s }</style>'
                  '<slot></slot></template>'
                  % (r.pick(tags), decls(r)))
    if depth > 0:
        for _ in range(r.below(3)):
            inner += tree(r, depth - 1, classes, ids, tags)
    if not inner or r.chance(3):
        inner += r.pick(["x", "hello", "a b", "text"])
    # VOID ELEMENTS TAKE NO CHILDREN, and a generator that gave them some would be
    # testing the parser's error recovery under the name of the cascade.
    if tag == "hr":
        return "<hr%s>" % attrs
    return "<%s%s>%s</%s>" % (tag, attrs, inner, tag)


def document(seed):
    r = Rng(seed)
    classes = ["a", "b", "c", "wide", "lead"]
    ids = ["one", "two", "three"]
    tags = TAGS
    body = ""
    for _ in range(1 + r.below(3)):
        body += tree(r, 2 + r.below(2), classes, ids, tags)
    return "<style>%s</style>%s" % (sheet(r, classes, ids, tags), body)


def main():
    lo = int(sys.argv[1])
    hi = int(sys.argv[2])
    print("# GENERATED by kin/scripts/fuzzcorpus.py -- do not edit.")
    print("#")
    print("# Seeds %d to %d. A case's NAME IS ITS SEED, which is the whole point:"
          % (lo, hi))
    print("# a failing case is reproducible from this file and from nothing else,")
    print("# and re-running the generator with that one seed gives that one")
    print("# document back.")
    print("")
    print("props display color width margin-top margin-block-start writing-mode "
          "direction float list-style-type list-style-position box-sizing "
          "margin-right font-size background-color --w --c --l padding-top left "
          "flex-basis")
    print("")
    for seed in range(lo, hi + 1):
        print("case seed-%d" % seed)
        print(document(seed))
        print("")


if __name__ == "__main__":
    main()
