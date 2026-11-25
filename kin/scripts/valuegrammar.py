#!/usr/bin/env python3
"""Compile CSS value definition syntax into a flat program.

    kin/scripts/valuegrammar.py test/props > kin/grammar.kin

TWO SOURCES, EACH FOR WHAT IT IS GOOD AT. The grammars come from w3c/webref,
which is generated from the specs, and fall back to mdn/data where webref has
published no definition. mdn keeps the two jobs webref cannot do: saying which
properties exist, and which longhands a shorthand expands into.

Every property's value is written in the notation CSS Values 2.6 defines --
`<length-percentage> | auto`, `<'margin-top'>{1,4}`, `[ <line-width> ||
<line-style> ]` -- and a declaration is valid exactly when its component
values match it. That notation is a LANGUAGE, and this is its compiler: it
parses the string, resolves every `<name>` to a named syntax, a property, or a
terminal, and emits a flat array of integers for `kin/values.kin` to match
against.

WHY COMPILE IT AT ALL. The alternative is a hand-written parser per property,
which is five hundred parsers that have to agree with the spec one at a time.
One compiler over a published data file is one thing to be right about, and
when the data file changes the parsers change with it.

THE OUTPUT IS CHECKED BY ROUND TRIP. A program that cannot be read back as the
grammar it came from is a program that lost something, so the generator prints
each compiled grammar back out of the FLAT ARRAY -- not out of the parse tree
-- and refuses to emit if it does not match.
"""
import json
import pathlib
import re
import sys

# ---------------------------------------------------------------- the notation

TOKEN = re.compile(r"""
    (?P<ws>\s+)
  | (?P<lbr>'\[')
  | (?P<rbr>'\]')
  | (?P<bar2>\|\|)
  | (?P<bar>\|)
  | (?P<and>&&)
  | (?P<open>\[)
  | (?P<close>\])
  | (?P<type><'[^']+'>|<[a-zA-Z0-9_-]+(?:\(\))?(?:\s*\[[^\]]*\])?>)
  | (?P<func>[a-zA-Z-][a-zA-Z0-9-]*\()
  | (?P<word>[a-zA-Z-][a-zA-Z0-9-]*)
  | (?P<range>\{\s*\d+\s*(?:,\s*\d*\s*)?\})
  | (?P<mult>[?*+#!])
  | (?P<punct>.)
""", re.X)


def lex(s):
    out, i = [], 0
    while i < len(s):
        m = TOKEN.match(s, i)
        if not m:
            raise SyntaxError(f"stuck at {s[i:i+20]!r} in {s!r}")
        i = m.end()
        kind = m.lastgroup
        if kind != "ws":
            out.append((kind, m.group()))
        else:
            out.append(("ws", " "))
    return out


class P:
    def __init__(self, toks):
        self.t = [x for x in toks]
        self.i = 0
        self.depth = 0

    def peek(self, skip_ws=True):
        j = self.i
        if skip_ws:
            while j < len(self.t) and self.t[j][0] == "ws":
                j += 1
        return self.t[j] if j < len(self.t) else (None, None)

    def take(self):
        while self.i < len(self.t) and self.t[self.i][0] == "ws":
            self.i += 1
        if self.i >= len(self.t):
            raise SyntaxError("ran out of notation")
        x = self.t[self.i]
        self.i += 1
        return x

    def at_ws(self):
        return self.i < len(self.t) and self.t[self.i][0] == "ws"

    def done(self):
        j = self.i
        while j < len(self.t) and self.t[j][0] == "ws":
            j += 1
        return j >= len(self.t)


# The precedence ladder, loosest first: `|`, then `||`, then `&&`, then
# juxtaposition, then the multipliers, then a term. CSS Values 2.6 lists it in
# exactly this order and getting it wrong is silent: `a b | c d` is
# `[a b] | [c d]` and not `a [b|c] d`.

def parse(p):
    return p_bar(p)


def p_bar(p):
    xs = [p_bar2(p)]
    while p.peek()[0] == "bar":
        p.take()
        xs.append(p_bar2(p))
    return xs[0] if len(xs) == 1 else ("alt", xs)


def p_bar2(p):
    xs = [p_and(p)]
    while p.peek()[0] == "bar2":
        p.take()
        xs.append(p_and(p))
    return xs[0] if len(xs) == 1 else ("some", xs)


def p_and(p):
    xs = [p_juxta(p)]
    while p.peek()[0] == "and":
        p.take()
        xs.append(p_juxta(p))
    return xs[0] if len(xs) == 1 else ("all", xs)


STOP = {"bar", "bar2", "and", "close", "rbr", None}


def stops(p):
    # A `)` ENDS A JUXTAPOSITION, but only inside something that opened one.
    # It is lexed as ordinary punctuation because `,` and `/` are too. Where
    # nothing is open it is an ordinary literal, which is how
    # `<general-enclosed>` is written: `[ <function-token> <any-value> ) ]`
    # names the closing parenthesis of a function it never opened.
    kind, text = p.peek()
    if kind in STOP:
        return True
    return text == ")" and p.depth > 0


def p_juxta(p):
    xs = [p_mult(p)]
    while not stops(p):
        xs.append(p_mult(p))
    return xs[0] if len(xs) == 1 else ("seq", xs)


def p_mult(p):
    node = p_term(p)
    while True:
        # A MULTIPLIER BINDS TIGHT AND TAKES NO SPACE BEFORE IT: `a ?` is two
        # things and `a?` is one optional thing. The lexer keeps the
        # whitespace so this can tell them apart.
        if p.at_ws():
            return node
        kind, text = p.peek(skip_ws=False)
        if kind == "mult":
            p.take()
            if text == "?":
                node = ("rep", node, 0, 1, 0)
            elif text == "*":
                node = ("rep", node, 0, -1, 0)
            elif text == "+":
                node = ("rep", node, 1, -1, 0)
            elif text == "#":
                node = ("rep", node, 1, -1, 1)
            else:
                node = ("req", node)
        elif kind == "range":
            p.take()
            nums = re.findall(r"\d*", text)
            nums = [x for x in nums if x != ""]
            lo = int(nums[0])
            hi = lo if "," not in text else (int(nums[1]) if len(nums) > 1 else -1)
            if node[0] == "rep" and node[3] == -1 and node[4] == 1:
                node = ("rep", node[1], lo, hi, 1)   # `<x>#{1,4}`
            else:
                node = ("rep", node, lo, hi, 0)
        else:
            return node


def p_term(p):
    kind, text = p.take()
    if kind == "open":
        inner = parse(p)
        k2, _ = p.take()
        if k2 != "close":
            raise SyntaxError("unclosed [")
        return ("group", inner)
    if kind == "func":
        p.depth += 1
        inner = ("seq", []) if p.peek()[1] == ")" else parse(p)
        k2, t2 = p.take()
        p.depth -= 1
        if t2 != ")":
            raise SyntaxError(f"unclosed function {text}")
        return ("func", text[:-1], inner)
    if kind == "punct" and text == "(":
        # A PARENTHESISED BLOCK in the value, which the notation writes with
        # bare parentheses: `( <calc-sum> )`. Not the same as `[ ]`, which
        # groups the notation and matches nothing of its own.
        p.depth += 1
        inner = ("seq", []) if p.peek()[1] == ")" else parse(p)
        k2, t2 = p.take()
        p.depth -= 1
        if t2 != ")":
            raise SyntaxError("unclosed (")
        return ("block", inner)
    if kind == "lbr":
        # A QUOTED BRACKET IS A LITERAL BRACKET BLOCK in the value (D991):
        # `<line-names> = '[' <custom-ident>* ']'`. Lexed as punctuation it
        # was four `'` delimiters around a group, which no value has, so
        # every track list that named a line was dropped as invalid. A value
        # holds `[a b]` as ONE component, so this is a block like `( )`.
        inner = ("seq", []) if p.peek()[0] == "rbr" else parse(p)
        k2, _ = p.take()
        if k2 != "rbr":
            raise SyntaxError("unclosed '['")
        return ("bracket", inner)
    if kind == "type":
        return ("type", text)
    if kind == "word":
        return ("word", text)
    if kind == "punct":
        return ("punct", text)
    raise SyntaxError(f"unexpected {kind} {text!r}")


# ---------------------------------------------------------------- printing

MULT = {(0, 1, 0): "?", (0, -1, 0): "*", (1, -1, 0): "+", (1, -1, 1): "#"}


def show(n):
    k = n[0]
    if k == "alt":
        return " | ".join(show(x) for x in n[1])
    if k == "some":
        return " || ".join(show(x) for x in n[1])
    if k == "all":
        return " && ".join(show(x) for x in n[1])
    if k == "seq":
        return " ".join(show(x) for x in n[1])
    if k == "group":
        return "[ " + show(n[1]) + " ]"
    if k == "func":
        return n[1] + "( " + show(n[2]) + " )"
    if k == "block":
        return "( " + show(n[1]) + " )"
    if k == "bracket":
        return "'[' " + show(n[1]) + " ']'"
    if k == "rep":
        m = MULT.get((n[2], n[3], n[4]))
        if m is None:
            m = "{%d,%s}" % (n[2], "" if n[3] < 0 else n[3]) if n[3] != n[2] \
                else "{%d}" % n[2]
            if n[4]:
                m = "#" + m
        return show(n[1]) + m
    if k == "req":
        return show(n[1]) + "!"
    if k in ("type", "word", "punct"):
        return n[1]
    raise AssertionError(k)


# ---------------------------------------------------------------- emitting
#
# One flat array. A node is an opcode and its operands, and a child is an
# index into the same array -- the shape every compiled thing in this project
# takes, for the reason `kin.lang` cannot build a tree and a consumer with
# somewhere to put one can rebuild it from indices.

# css-properties-values-api-1 §3's closed list of data types a `syntax`
# descriptor may name. `*` is the universal syntax and is not a type.
API_TYPES = ["length", "number", "percentage", "length-percentage", "color",
             "image", "url", "integer", "angle", "time", "resolution",
             "transform-function", "transform-list", "custom-ident",
             "string"]

OPS = {"word": 1, "punct": 2, "term": 3, "ref": 4, "seq": 5, "alt": 6,
       "all": 7, "some": 8, "rep": 9, "req": 10, "func": 11, "block": 12,
       "group": 13, "bracket": 14}

# The terminals this engine can actually decide, IN A FIXED ORDER, because the
# order is the code: `nome.values` names them by number and a table that
# renumbered itself when the data changed would silently start deciding a
# different terminal. Anything not on this list is emitted with its name and
# marked UNCHECKED, so a consumer knows the difference between "this value is
# wrong" and "nome cannot say".
CHECKED = [
    "length", "number", "percentage", "integer", "angle", "time", "resolution",
    "frequency", "flex", "dimension", "string", "url", "ident", "custom-ident",
    "dashed-ident", "hex-color", "zero", "length-percentage",
    "any-value", "declaration-value",
    "ident-token", "function-token", "hash-token", "string-token",
    "number-token", "dimension-token",
]

# The range keeps the whitespace written before it, because the round trip
# compares what was WRITTEN: `<time [0s,∞]>` and `<time[0s,∞]>` are the same
# grammar and are not the same string.
TYPE_RE = re.compile(r"^<\s*(?:'([^']+)'|([a-zA-Z0-9_()-]+))(\s*\[[^\]]*\])?\s*>$")


def webref(dir):
    """Every grammar w3c/webref publishes, merged across the specs.

    WEBREF IS GENERATED FROM THE SPECS and mdn/data is curated by hand, so
    where they disagree webref is the one that is current: `<line-width>`
    carries its `[0,\u221e]` bound there and not here, `rgb()` brackets its
    comma with the alpha there and not here, and `align-items` knows about
    `flow-start`. mdn keeps the two jobs webref cannot do -- saying which
    properties there are, and which longhands a shorthand expands into.

    A DEFINITION THAT IS ITS OWN NAME IS A STUB. Several specs re-export a
    type they do not define -- `<color> = <color>` -- and taking one of those
    as the definition would make the grammar refer to itself and match
    nothing at all.
    """
    vals, props, news = {}, {}, {}

    def walk(entries):
        for v in entries or []:
            nm, val = v.get("name"), v.get("value")
            # ONLY A `type` OR A `function` IS A GRAMMAR. webref also lists
            # every KEYWORD a property accepts, as an entry whose `type` is
            # "value" -- and `mix-blend-mode` accepts one called `color`,
            # whose value is the word `color`. Taking that as the definition
            # of `<color>` made every colour in the corpus invalid.
            if nm and val and v.get("type") in ("type", "function"):
                key = nm[1:-1] if nm.startswith("<") and nm.endswith(">") else nm
                if val.strip() != "<" + key + ">":
                    vals.setdefault(key, val)
            walk(v.get("values"))

    for f in sorted(pathlib.Path(dir).glob("*.json")):
        # CSS 2 IS SUPERSEDED BY THE MODULES and webref publishes it too, so
        # `display` is defined twice -- once as `inline | block | ... |
        # inherit` and once as `[ <display-outside> || <display-inside> ] |
        # ...`. First-one-wins took the older of the two for a hundred and
        # fifty properties, which is how a merge picked up a 1998 grammar.
        if f.name == "CSS.json":
            continue
        d = json.loads(f.read_text())
        for pr in d.get("properties", []):
            if pr.get("value") and pr["value"].strip() != "<'" + pr["name"] + "'>":
                props.setdefault(pr["name"], pr["value"])
            # AND A SPEC THAT EXTENDS A PROPERTY WRITES `newValues`, which is
            # how every `New values:` line in a module reaches this data:
            # `position` gains `<running()>` in css-gcpm-3 and nowhere else,
            # and the property's own `value` stays whatever the defining spec
            # said. A merge that read `value` alone dropped all 33 of them.
            if pr.get("newValues"):
                news.setdefault(pr["name"], []).append(pr["newValues"])
            walk(pr.get("values"))
        walk(d.get("values"))
        for a in d.get("atrules", []):
            walk(a.get("values"))
            for dd in a.get("descriptors", []):
                walk(dd.get("values"))
    # `circle()` AND `ellipse()` ARE css-shapes-1's OLDER GRAMMAR (D1031).
    # The current draft writes both as `<radial-size>`, which css-images-4
    # widened to `<length-percentage>{1,2}` -- but css-images-4 publishes
    # that only as a WARNING ("Missing definition"), so the merge took
    # css-images-3's `<length [0,inf]> | <length-percentage>{2}` and
    # `circle(50%)`, the commonest shape there is, was INVALID and dropped by
    # the cascade. Chrome implements `<shape-radius>` -- one length-percentage
    # or `closest-side` / `farthest-side` per axis, `test/clip/README.md`
    # records it drawing `ellipse(closest-side farthest-side)` -- and so does
    # this, until a published `<radial-size>` says the same.
    vals["shape-radius"] = ("<length-percentage [0,\u221e]> | closest-side"
                            " | farthest-side")
    vals["circle()"] = "circle( <shape-radius>? [ at <position> ]? )"
    vals["ellipse()"] = "ellipse( [ <shape-radius>{2} ]? [ at <position> ]? )"
    return props, vals, news


class Emitter:
    def __init__(self, props, syntaxes, wprops=None, wvals=None, wnews=None):
        self.props, self.syntaxes = props, syntaxes
        self.wprops = wprops or {}
        self.wvals = wvals or {}
        self.wnews = wnews or {}
        self.from_webref = 0
        self.from_mdn = 0
        self.src_of = {}
        self.g = []
        self.names = bytearray()
        self.entries = []          # [name-off, name-len, kind, node]
        self.entry_of = {}         # ("syntax"|"prop", name) -> entry index
        self.terms = []            # [name-off, name-len, checked]
        self.ranges = []           # [text-off, text-len, lo, hi]
        self.range_of = {}
        self.term_of = {}
        self.unchecked = set()
        self.seed_terms()

    def text(self, s):
        at = len(self.names)
        self.names.extend(s.encode("utf-8"))
        return at, len(s.encode("utf-8"))

    def seed_terms(self):
        for name in CHECKED:
            at, n = self.text(name)
            self.term_of[name] = len(self.terms)
            self.terms.append((at, n, 1))

    NEG_INF = -2147483648
    POS_INF = 2147483647

    def bound(self, text, default):
        # A BOUND IS AT THE SAME SCALE AS A VALUE, a millionth, so the
        # matcher compares it with what `number-value` reads and nothing has
        # to agree about units -- every bound in the data is either zero or
        # an infinity or a plain count.
        t = text.strip()
        if t in ("\u221e", "+\u221e"):
            return self.POS_INF
        if t == "-\u221e":
            return self.NEG_INF
        t = re.sub(r"[a-zA-Z%]+$", "", t)
        if t == "":
            return default
        return int(round(float(t) * 1000000))

    def range(self, text):
        if not text:
            return -1
        if text not in self.range_of:
            inner = text.strip()[1:-1]
            lo, _, hi = inner.partition(",")
            at, n = self.text(text)
            self.range_of[text] = len(self.ranges)
            self.ranges.append((at, n, self.bound(lo, self.NEG_INF),
                                self.bound(hi, self.POS_INF)))
        return self.range_of[text]

    def term(self, name):
        if name not in self.term_of:
            at, n = self.text(name)
            self.term_of[name] = len(self.terms)
            self.terms.append((at, n, 0))
            self.unchecked.add(name)
        return self.term_of[name]

    def entry(self, kind, name):
        key = (kind, name)
        if key in self.entry_of:
            return self.entry_of[key]
        at, n = self.text(name)
        idx = len(self.entries)
        self.entry_of[key] = idx
        self.entries.append([at, n, 0 if kind == "syntax" else 1, -1])
        src = self.source(kind, name)
        p = P(lex(src))
        node = self.emit(parse(p))
        assert p.done(), (name, "trailing notation")
        self.entries[idx][3] = node
        return idx

    def source(self, kind, name):
        """webref's grammar where there is one, mdn's otherwise. Counted
        once per grammar, not once per lookup -- the round trip asks again
        and a count that grew with it would be a count of questions."""
        key = (kind, name)
        if key in self.src_of:
            return self.src_of[key]
        w = self.wvals.get(name) if kind == "syntax" else self.wprops.get(name)
        if w:
            self.from_webref += 1
        else:
            self.from_mdn += 1
            w = self.syntaxes[name]["syntax"] if kind == "syntax" \
                else self.props[name]["syntax"]
        # A `New values:` LINE IS AN ALTERNATIVE AND NOT A COMPONENT, which is
        # what makes this one line: `position: running(header)` is a whole
        # value, so §1.2.2's `cannot be combined with other possible values`
        # is the `|` and needs no rule of its own. The extension is joined on
        # whichever source gave the base grammar, because a spec extends the
        # property and not the snapshot.
        if kind == "prop":
            for extra in self.wnews.get(name, []):
                w = w + " | " + extra
        self.src_of[key] = w
        return w

    def node(self, op, *rest):
        at = len(self.g)
        self.g.append(OPS[op])
        self.g.extend(rest)
        return at

    def kids(self, op, xs):
        ns = [self.emit(x) for x in xs]
        at = len(self.g)
        self.g.append(OPS[op])
        self.g.append(len(ns))
        self.g.extend(ns)
        return at

    def emit(self, n):
        k = n[0]
        if k in ("seq", "alt", "all", "some"):
            return self.kids(k, n[1])
        if k == "group":
            return self.node("group", self.emit(n[1]))
        if k == "block":
            return self.node("block", self.emit(n[1]))
        if k == "bracket":
            return self.node("bracket", self.emit(n[1]))
        if k == "req":
            return self.node("req", self.emit(n[1]))
        if k == "rep":
            return self.node("rep", self.emit(n[1]), n[2], n[3], n[4])
        if k == "func":
            at, ln = self.text(n[1])
            return self.node("func", at, ln, self.emit(n[2]))
        if k == "word":
            at, ln = self.text(n[1])
            return self.node("word", at, ln)
        if k == "punct":
            at, ln = self.text(n[1])
            return self.node("punct", at, ln)
        if k == "type":
            m = TYPE_RE.match(n[1])
            assert m, n[1]
            r = self.range(m.group(3) or "")
            if m.group(1):
                # `<'name'>` IS THE VALUE OF THAT PROPERTY, and webref writes
                # one whose name is a type -- `@property`'s `syntax`
                # descriptor is `<'<syntax-type-name>'>`. A name that is not
                # a property is a terminal this engine does not decide.
                pn = m.group(1).strip()
                if pn in self.wprops or pn in self.props:
                    return self.node("ref", self.entry("prop", pn), r)
                return self.node("term", self.term(pn), r)
            name = m.group(2)
            # A PRIMITIVE IS ALWAYS A TERMINAL, whatever a data file says it
            # is. mdn defines `<integer>` as `<number-token>`, which accepts
            # `1.2`; `nome.values` decides an integer by the tokenizer's own
            # integer flag. Letting the data override that would replace a
            # decision the engine makes correctly with one it does not.
            if name in CHECKED:
                return self.node("term", self.term(name), r)
            if name in self.wvals or name in self.syntaxes:
                return self.node("ref", self.entry("syntax", name), r)
            return self.node("term", self.term(name), r)
        raise AssertionError(k)

    # ---- reading the flat array back, which is what proves it lossless

    def s(self, at, n):
        return self.names[at:at + n].decode("utf-8")

    def rtext(self, r):
        if r < 0:
            return ""
        return self.s(self.ranges[r][0], self.ranges[r][1])

    def show_at(self, i):
        op = self.g[i]
        if op == OPS["word"] or op == OPS["punct"]:
            return self.s(self.g[i + 1], self.g[i + 2])
        if op == OPS["term"]:
            t = self.terms[self.g[i + 1]]
            return "<" + self.s(t[0], t[1]) + self.rtext(self.g[i + 2]) + ">"
        if op == OPS["ref"]:
            e = self.entries[self.g[i + 1]]
            nm = self.s(e[0], e[1])
            nm = f"'{nm}'" if e[2] == 1 else nm
            return "<" + nm + self.rtext(self.g[i + 2]) + ">"
        if op in (OPS["seq"], OPS["alt"], OPS["all"], OPS["some"]):
            n = self.g[i + 1]
            xs = [self.show_at(self.g[i + 2 + k]) for k in range(n)]
            join = {OPS["seq"]: " ", OPS["alt"]: " | ",
                    OPS["all"]: " && ", OPS["some"]: " || "}[op]
            return join.join(xs)
        if op == OPS["group"]:
            return "[ " + self.show_at(self.g[i + 1]) + " ]"
        if op == OPS["block"]:
            return "( " + self.show_at(self.g[i + 1]) + " )"
        if op == OPS["bracket"]:
            return "'[' " + self.show_at(self.g[i + 1]) + " ']'"
        if op == OPS["req"]:
            return self.show_at(self.g[i + 1]) + "!"
        if op == OPS["func"]:
            return self.s(self.g[i + 1], self.g[i + 2]) + "( " \
                + self.show_at(self.g[i + 3]) + " )"
        if op == OPS["rep"]:
            lo, hi, comma = self.g[i + 2], self.g[i + 3], self.g[i + 4]
            m = MULT.get((lo, hi, comma))
            if m is None:
                m = "{%d,%s}" % (lo, "" if hi < 0 else hi) if hi != lo else "{%d}" % lo
                if comma:
                    m = "#" + m
            return self.show_at(self.g[i + 1]) + m
        raise AssertionError(op)


# ---------------------------------------------------------------- the file

def draft_names(dirname):
    """The draft properties `kin/scripts/draftprops.txt` names, with the
    specification each one's grammar comes from.

    THE SET IS mdn's AND THESE ARE NOT IN IT, which is `kin/props.kin`'s own
    reason read backwards: mdn says which properties there are because it says
    which longhands a shorthand expands into, and a Working Draft's property
    is in neither list. The file says which module reads each one.
    """
    here = pathlib.Path(__file__).resolve().parent
    out = {}
    with open(here / "draftprops.txt") as f:
        for line in f:
            line = line.split("#")[0].strip()
            if not line:
                continue
            bits = line.split()
            out[bits[0]] = bits[1]
    return out


def draft_grammars(dirname, drafts):
    """Each draft property's grammar, from THE SPECIFICATION THE LIST NAMES.

    Not from the merge: `string-set` is defined by css-content-3 and by
    css-gcpm-3 and the two disagree -- `<string>+` there, `<content-list>`
    here -- and `webref()` above picks by file name, which is not a reason.
    """
    out = {}
    for name, spec in drafts.items():
        # `mdn` IS mdn's OWN ROW (D887), whose grammar is the fallback the
        # merge already takes where webref has none -- the legacy
        # `page-break-*`, which webref does not carry.
        if spec == "mdn":
            continue
        d = json.loads((pathlib.Path(dirname) / "webref" /
                        (spec + ".json")).read_text())
        for pr in d.get("properties", []):
            if pr["name"] == name and pr.get("value"):
                out[name] = pr["value"]
        if name not in out:
            raise SystemExit(f"{name}: {spec} has no grammar for it")
    return out


def property_order(props, drafts=None):
    """The same set and order `kin/scripts/properties.py` writes, so a row in
    one table is the same property as that row in the other. Derived the same
    way in both rather than passed between them, and the gate checks the two
    tables are the same length."""
    names = {k for k, v in props.items()
             if v.get("status") == "standard" and not k.startswith("-")}
    names.update(drafts or {})
    more = True
    while more:
        more = False
        for n in list(names):
            # A DRAFT PROPERTY IS NOT IN mdn's FILE AT ALL, so it has no
            # `initial` there and no longhands to close over: every one on the
            # list is a longhand itself.
            if n not in props:
                continue
            v = props[n]["initial"]
            if isinstance(v, list):
                for x in v:
                    if x not in names and x in props:
                        names.add(x)
                        more = True
    from nomevocab import PROPERTIES, LEGACY
    return sorted(names) + sorted(PROPERTIES) + sorted(LEGACY)


def flat(xs, per=16, ind="         "):
    out = [ind + " ".join(str(x) for x in xs[i:i + per])
           for i in range(0, len(xs), per)]
    return "\n".join(out)[len(ind):]


def main(dir):
    props = json.load(open(dir + "/properties.json"))
    from nomevocab import PROPERTIES, LEGACY
    for name, (initial, syntax) in list(PROPERTIES.items()) + list(LEGACY.items()):
        props[name] = dict(initial=initial, syntax=syntax, inherited=False)
    syn = json.load(open(dir + "/syntaxes.json"))
    wprops, wvals, wnews = webref(dir + "/webref")
    drafts = draft_names(dir)
    # THE NAMED SPECIFICATION WINS FOR A DRAFT PROPERTY, over whatever the
    # merge picked by file name -- see `draft_grammars`.
    wprops.update(draft_grammars(dir, drafts))
    # CSS Text3 6.4 requires the legacy distribute alias in prose, while the
    # formal property grammar lists only its canonical inter-character name.
    # https://www.w3.org/TR/css-text-3/#text-justify-property
    # THE COMPATIBILITY STANDARD's `-webkit-box` and `-webkit-inline-box`
    # display values (https://compat.spec.whatwg.org/#valdef-display--webkit-box),
    # which webref carries only as dangling values: the `line-clamp-N` idiom's
    # box (D1321).
    if "-webkit-box" not in (wprops.get("display") or props["display"]["syntax"]):
        wnews.setdefault("display", []).extend(["-webkit-box", "-webkit-inline-box"])
    if "distribute" not in (wprops.get("text-justify") or props["text-justify"]["syntax"]):
        wnews.setdefault("text-justify", []).append("distribute")
    # CSS Color 4 6.3 requires the deprecated system colours in prose ("User
    # agents must support these keywords", each mapped to a 6.2 colour), while
    # webref's `<color>` names only `<system-color>`; mdn's
    # `<deprecated-system-color>` lists them. HTML's own UA sheet uses one
    # (`fieldset{border:groove 2px ThreeDFace}`), so without it every
    # fieldset lost its border (D1239).
    if "deprecated-system-color" not in wvals["color"]:
        wvals["color"] = wvals["color"] + " | <deprecated-system-color>"
    # The CSS Page Floats draft uses snap as the short block-axis form.
    wnews.setdefault("float", []).append("snap")
    wvals["snap-block()"] = "snap-block( <length> [ , [ start | end | near ] ]? )"
    e = Emitter(props, syn, wprops, wvals, wnews)
    order = property_order(props, drafts)
    prop_entry = []
    for n in order:
        idx = e.entry("prop", n)
        want = show(parse(P(lex(e.source("prop", n)))))
        got = e.show_at(e.entries[idx][3])
        if want != got:
            raise SystemExit(f"{n}: the program does not read back as its "
                             f"grammar\n  in  {want}\n  out {got}")
        prop_entry.append(idx)
    # --- `@property`'s own type list ------------------------------------
    #
    # css-properties-values-api-1 §3 says what a `syntax` descriptor may
    # name, and it is a short closed list of DATA TYPES. Most of them compile
    # to a TERMINAL rather than to a named-syntax entry -- `<length>` is a
    # type `nome.values` decides directly -- so looking one up in the entry
    # table finds nothing, which is what the first draft of this did.
    #
    # So the nodes are emitted here, by name, from the notation itself. A
    # registered `syntax: "<length>"` is then the same compiled grammar any
    # property's `<length>` is, rather than a second opinion about what a
    # length is.
    api_rows = []
    for t in API_TYPES:
        at, n = e.text(t)
        api_rows.append((at, n, e.emit(parse(P(lex("<" + t + ">"))))))
    # AND EACH ONE BY NAME, because a consumer that coerces a registered
    # property's computed value has to know WHICH type it is -- a `<length>`
    # computes to an absolute length and a `<custom-ident>` computes to
    # itself. An index into a generated table is nobody's constant, so the
    # names are emitted with it.
    api_named = "\n".join(
        f"(defn ^:pub ^I32 api-ty-{t} [] (return {i}))"
        for i, t in enumerate(API_TYPES))

    # --- the ARBITRARY SUBSTITUTION functions ---------------------------
    #
    # A declaration with one of these in it is VALID AT PARSE TIME whatever
    # else it says, because what the function becomes is not known until it is
    # substituted -- so a grammar cannot answer and `nome.values` says `cannot
    # say`. It special-cased `var()` by name, which is one of seven.
    #
    # AND THE DATA SAYS WHICH SEVEN, which is why this is a table and not a
    # list typed here. css-values-5 gives every one of them a SECOND, lax
    # grammar for exactly this purpose -- `<attr-args> = attr(
    # <declaration-value>, <declaration-value>? )` beside the real
    # `attr( <attr-name> <attr-type>? , ... )` -- so a function with an
    # `<X-args>` production beside it is an arbitrary substitution function,
    # and one without is not. `var()` has `<var-args>` in css-variables and
    # `env()` has `<env-args>` in css-env, which is the check on the rule: the
    # one nome already knew about comes out of it.
    substs = sorted(k[:-5] for k in e.wvals
                    if k.endswith("-args") and k[:-5] + "()" in e.wvals)
    subst_rows = [e.text(n) for n in substs]
    subst_named = ", ".join(substs)

    unchecked = sorted(e.unchecked)
    wrapped = "\n;;   ".join(", ".join(unchecked[i:i + 6])
                             for i in range(0, len(unchecked), 6))
    print(f''';; Every CSS property's value grammar, compiled.
;;
;; Generated by `kin/scripts/valuegrammar.py` and committed. {len(order)}
;; properties and {len(e.entries) - len(order)} named syntaxes, in {len(e.g)} cells.
;;
;; TWO SOURCES, EACH FOR WHAT IT IS GOOD AT. {e.from_webref} of the grammars
;; come from w3c/webref, which is generated from the specs; {e.from_mdn} from
;; mdn/data, which is curated and covers what webref has not published a
;; definition for. Where they disagree webref is the current one: it brackets
;; `rgb()`'s comma with the alpha where mdn makes it mandatory, and it carries
;; `<line-width>`'s `[0,\u221e]` bound where mdn has none. What mdn keeps is the
;; two jobs webref cannot do -- saying which properties exist, and which
;; longhands a shorthand expands into.
;;
;; NEITHER IS ALWAYS CURRENT. `align-items: flow-start` is valid per the WPT
;; corpus and is in neither source, and `<baseline-position>` is `[first |
;; last]? && baseline` in this snapshot of webref where the spec has since
;; made it a juxtaposition. `test/values/README.md` counts what that costs.
;;
;; A NODE IS AN OPCODE AND ITS OPERANDS and a child is an index into the same
;; array -- the shape every compiled thing here takes, because `kin.lang`
;; cannot build a tree and whoever has somewhere to put one rebuilds it from
;; indices. `nome.values` is the matcher.
;;
;; The opcodes: 1 word, 2 punctuation, 3 terminal, 4 reference, 5 sequence,
;; 6 `|`, 7 `&&`, 8 `||`, 9 multiplier, 10 `!`, 11 function, 12 parenthesised
;; block, 13 `[ ]`, 14 a quoted `'[' ... ']'`, a bracket block in the value
;; (D991). A reference names a syntax or another property's value and
;; is indirected through `gram-entries`, which is what lets `<calc-sum>` reach
;; itself.
;;
;; A TERMINAL MAY BE UNCHECKED, and the table says which: `gram-terms` carries
;; a flag, and a grammar that reaches an unchecked terminal is one where nome
;; can say a value is WRONG but not that it is right. {len(unchecked)} of the
;; {len(e.terms)} terminals are unchecked:
;;
;;   {wrapped}
(ns nome.grammar
  (:require [nome.lang :refer [I32]]
            [kin.lang :refer [defdata defn return]]))

(defdata ^:pub gram-program
  :emitter kin.lang/flat-array
  :data [{flat(e.g, per=18)}]
  :accessors {{^I32 gram-size [^I32 ignored]
              ^I32 gram-at [^I32 ignored ^I32 i]}})

(defdata ^:pub gram-name-bytes
  :emitter kin.lang/flat-array
  :data [{flat(list(e.names))}]
  :accessors {{^I32 gram-name-size [^I32 ignored]
              ^I32 gram-name-byte [^I32 ignored ^I32 i]}})

(defdata ^:pub gram-entries
  :emitter kin.lang/flat-array
  :stride 4
  :data [{flat([x for r in e.entries for x in r], per=16)}]
  :accessors {{^I32 gram-entry-count [^I32 ignored]
              ^I32 gram-entry [^I32 ignored ^I32 i ^I32 f]}})

(defdata ^:pub gram-terms
  :emitter kin.lang/flat-array
  :stride 3
  :data [{flat([x for r in e.terms for x in r], per=15)}]
  :accessors {{^I32 gram-term-count [^I32 ignored]
              ^I32 gram-term [^I32 ignored ^I32 i ^I32 f]}})

(defdata ^:pub gram-ranges
  :emitter kin.lang/flat-array
  :stride 4
  :data [{flat([x for r in e.ranges for x in r], per=8)}]
  :accessors {{^I32 gram-range-count [^I32 ignored]
              ^I32 gram-range [^I32 ignored ^I32 i ^I32 f]}})

;; `@property`'s type list -- css-properties-values-api-1 §3's closed set of
;; data types a `syntax` descriptor may name, each as `[name-offset
;; name-length node]`. Most of these are TERMINALS rather than named syntaxes,
;; so the entry table has no row for them; these are the nodes, compiled from
;; the notation so that a registered `<length>` is the same grammar any
;; property's `<length>` is.
(defdata ^:pub api-types
  :emitter kin.lang/flat-array
  :stride 3
  :data [{flat([x for r in api_rows for x in r], per=15)}]
  :accessors {{^I32 api-type-count [^I32 ignored]
              ^I32 api-type [^I32 ignored ^I32 i ^I32 f]}})

;; And each of them by name, so that a consumer coercing a registered
;; property's computed value can say WHICH type it is rather than counting.
{api_named}

;; The ARBITRARY SUBSTITUTION functions, as `[name-offset name-length]`.
;; There are {len(substs)} of them: {subst_named}.
;;
;; A declaration that uses one is VALID AT PARSE TIME whatever else it says,
;; because what the function becomes is not known until it is substituted -- so
;; `nome.values` answers `cannot say` rather than reading the grammar.
;;
;; AND THE SET IS DERIVED. css-values-5 gives every one of these a SECOND, lax
;; grammar for exactly this purpose -- `<attr-args> = attr( <declaration-value>,
;; <declaration-value>? )` beside the real `attr( <attr-name> <attr-type>? ,
;; ... )` -- so a function with an `<X-args>` production beside it is an
;; arbitrary substitution function and one without is not. `var()` carries
;; `<var-args>` in css-variables and `env()` carries `<env-args>` in css-env,
;; which is the check on the rule: the one nome already knew comes out of it.
(defdata ^:pub gram-substs
  :emitter kin.lang/flat-array
  :stride 2
  :data [{flat([x for r in subst_rows for x in r], per=16)}]
  :accessors {{^I32 gram-subst-count [^I32 ignored]
              ^I32 gram-subst [^I32 ignored ^I32 i ^I32 f]}})

(defdata ^:pub prop-grammar
  :emitter kin.lang/flat-array
  :data [{flat(prop_entry)}]
  :accessors {{^I32 prop-grammar-count [^I32 ignored]
              ^I32 prop-grammar-at [^I32 ignored ^I32 i]}})''')


if __name__ == "__main__":
    main(sys.argv[1])
