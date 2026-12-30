#!/usr/bin/env python3
"""Seeded documents for the eager windows' generative differential (D1948).

    python3 kin/scripts/fuzzdoc.py SEED [--units N] [--only f,g] [--drop f,g] [--list]

`bb eagerwin --fuzz` (kin/scripts/ewfuzz.py) renders each of these whole and
windowed -- EW5's loop at 1- and 2-page windows, and `Render` at
`eager-window-pages` 0, the production route (EW5's 64-page windows, or EW2's
byte route where its screen takes the bytes) -- on the Go and Rust hosts, and
requires the same bytes or a decline. A document is a body (or a spine
element: `div.main`, an `ol`, a table's row group) of units, and FEATURES
below, each switched on at random, add their rules to the sheet and their
marks to the units: every CSS feature that touches paging or state carried
from page to page that the census reads (`ew-value-bits`) and many it does
not -- page contexts and margin boxes, counters in `@page` and in the body,
named pages, sides, blanks, `:nth()`, page groups, `string-set` and running
elements, bookmarks, links, page references, `target-text()`, leaders,
footnotes, floats and page floats, breaks, widows and orphans,
`box-decoration-break`, positioned and transformed boxes, columns, tables,
line clamps, overflow, lists, quotes, generated content -- and two that
rewrite the whole sheet: keyword case (`FLOAT: Right`) and CSS escapes
(`\\66 loat`).

DETERMINISTIC BY SEED, AND EACH FEATURE BY ITSELF: every feature draws from
its own stream (`Rng(seed, name)`), so switching one off (`--drop`) leaves
every other feature's rules and marks as they were, and a document of fewer
units (`--units`) is a prefix of the units: ewfuzz.py's minimizer cuts a
failing document down over exactly these choices. `--only` keeps the named
features of the ones the seed switched on; `--list` prints them.
"""
import hashlib
import sys

WORDS = ("lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod "
         "tempor incididunt ut labore et dolore magna aliqua").split()


class Rng:
    """A splitmix64 stream seeded from sha256(seed/tag): the same numbers on
    every Python and platform (Python's own `random` is not promised to be)."""

    def __init__(self, seed, tag):
        h = hashlib.sha256(("%s/%s" % (seed, tag)).encode()).digest()
        self.x = int.from_bytes(h[:8], "little")

    def next(self):
        self.x = (self.x + 0x9E3779B97F4A7C15) & 0xFFFFFFFFFFFFFFFF
        z = self.x
        z = ((z ^ (z >> 30)) * 0xBF58476D1CE4E5B9) & 0xFFFFFFFFFFFFFFFF
        z = ((z ^ (z >> 27)) * 0x94D049BB133111EB) & 0xFFFFFFFFFFFFFFFF
        return z ^ (z >> 31)

    def below(self, n):
        return self.next() % n

    def chance(self, p):
        return self.below(1000000) < int(p * 1000000)

    def pick(self, xs):
        return xs[self.below(len(xs))]

    def range(self, a, b):
        return a + self.below(b - a + 1)


def words(seed, n):
    out = []
    x = seed & 0x7FFFFFFF
    for _ in range(n):
        x = (x * 1103515245 + 12345) % (1 << 31)
        out.append(WORDS[x % len(WORDS)])
    return " ".join(out)


STYLES = ["decimal", "lower-roman", "upper-roman", "upper-alpha", "decimal-leading-zero", "lower-greek"]
SIZES = ["A5", "A6", "B5", "148mm 180mm"]


class Unit:
    def __init__(self, i):
        self.i = i
        self.tag = "div"
        self.cls = []
        self.style = []
        self.attrs = []
        self.pre = []
        self.post = []
        self.text = None
        self.wrap = None


class Doc:
    """What the features build: the sheet, the skeleton before and after the
    units, the units, and the document's shape."""

    def __init__(self, seed, units, shape):
        self.seed = seed
        self.n = units
        self.shape = shape
        self.css = []
        self.before = []
        self.after = []
        self.units = [Unit(i) for i in range(units)]
        self.spine_cls = []
        self.spine_style = []
        self.root_style = []
        self.html_attrs = ""
        self.headings = set()

    def target(self, r, i):
        """A unit far from i (other windows): before or after, by up to the
        whole document."""
        return r.below(self.n) if r.chance(0.3) else max(0, min(self.n - 1, i + r.pick([-1, 1]) * r.range(20, 90)))


# --------------------------------------------------------------- features
# Each is (name, probability, function(doc, r)). A function adds rules to
# doc.css and marks to doc.units through its own stream r; it must draw the
# same numbers whatever the other features do. A unit's i-th draw is made in
# unit order, so a prefix of the units is drawn alike.

def f_page_num(d, r):
    st = r.pick(STYLES)
    box = r.pick(["bottom-right", "bottom-center", "top-right", "bottom-left"])
    d.css.append("@page { @%s { content: counter(page, %s) } }" % (box, st))


def f_page_total(d, r):
    d.css.append("@page { @%s { content: 'p ' counter(page) ' of ' counter(pages) } }"
                 % r.pick(["bottom-left", "top-left", "bottom-center"]))


def f_page_first(d, r):
    parts = ["margin-top: %dmm" % r.range(20, 45)]
    if r.chance(0.5):
        parts.append("counter-reset: page %d" % r.range(-2, 12))
    if r.chance(0.3):
        parts.append("counter-increment: page %d" % r.range(2, 5))
    d.css.append("@page :first { %s; @top-center { content: 'first ' counter(page) } }" % "; ".join(parts))


def f_named(d, r):
    run = r.range(4, 20)
    inc = r.chance(0.4)
    rst = r.chance(0.3)
    d.css.append("@page chap { margin-top: %dmm;%s @top-center { content: 'chapter ' counter(page, %s) } }"
                 % (r.range(18, 30), " counter-increment: page %d;" % r.range(0, 3) if inc else "", r.pick(STYLES)))
    d.css.append("@page app { margin-bottom: %dmm;%s @bottom-left { content: 'appendix' } }"
                 % (r.range(18, 30), " counter-reset: page %d;" % r.range(1, 200) if rst else ""))
    d.css.append(".c { page: chap } .a { page: app }")
    inner = r.chance(0.3)
    for u in d.units:
        k = (u.i // run) % 3
        if k == 1:
            u.cls.append("c")
        elif k == 2:
            u.cls.append("a")
        if inner and r.chance(0.05):
            u.pre.append("<div class=a>%s</div>" % words(u.i * 7, 12))


def f_named_size(d, r):
    d.css.append("@page wide { size: %s }" % r.pick(["A4", "A5 landscape", "B5"]))
    d.css.append(".w { page: wide }")
    for u in d.units:
        if r.chance(0.02):
            u.cls.append("w")


def f_sides(d, r):
    same = r.chance(0.9)
    a, b = r.range(8, 14), r.range(18, 26)
    if same:
        d.css.append("@page :left { margin-left: %dmm; margin-right: %dmm; @top-left { content: 'L ' counter(page) } }"
                     " @page :right { margin-left: %dmm; margin-right: %dmm; @top-right { content: 'R ' counter(page) } }"
                     % (b, a, a, b))
    else:
        d.css.append("@page :left { margin-left: %dmm } @page :right { margin-right: %dmm }" % (b, a))
    if r.chance(0.5):
        d.css.append("@page :left { margin-top: %dmm }" % r.range(18, 30))


def f_spread(d, r):
    d.css.append("@page :blank { @top-center { content: 'intentionally blank' } }")
    for u in d.units:
        if r.chance(0.04):
            u.style.append("%s: %s" % (r.pick(["break-before", "break-after", "page-break-before"]),
                                       r.pick(["right", "left", "recto", "verso"])))


def f_nth(d, r):
    d.css.append("@page :nth(%dn+%d) { @bottom-left { content: 'nth' } }" % (r.range(2, 4), r.range(0, 3)))
    d.css.append("@page :nth(%d) { margin-top: %dmm }" % (r.range(1, 12), r.range(20, 32)))
    if r.chance(0.5):
        d.css.append("@page :nth(%dn of chap) { @top-left { content: 'third of a chapter' } }" % r.range(2, 3))


def f_group(d, r):
    d.before.append("<h1 class=cover>Cover %d</h1>" % d.seed)
    d.spine_cls.append("grp")
    d.css.append(".grp { page: main; break-before: page }"
                 " @page main:nth(1) { margin-top: 30mm; @top-center { content: 'main opens' } }"
                 " @page :nth(2n of main) { @top-right { content: 'even of main ' counter(page) } }")
    if r.chance(0.5):
        d.css.append("@page main { counter-reset: page %d }" % r.range(1, 5))


def f_page_counter_custom(d, r):
    # A counter of the page context's own (css-page-3 4.5's page-based
    # counters): incremented on every page, read in a margin box.
    d.css.append("@page { counter-increment: sheet %d; @top-right { content: 'sheet ' counter(sheet) } }"
                 % r.range(1, 3))
    if r.chance(0.5):
        d.css.append("@page :first { counter-reset: sheet %d }" % r.range(0, 9))
    if r.chance(0.4):
        d.css.append("@page chap { counter-reset: sheet }")


def f_margin_doc_counter(d, r):
    # A document counter read in a margin box (css-gcpm-3 does not define
    # one; whatever nome writes, a window must write it too).
    d.css.append(".hd { counter-increment: chapter } @page { @top-left { content: 'ch ' counter(chapter) } }")
    for u in d.units:
        if r.chance(0.08):
            u.cls.append("hd")


def f_body_page_counter(d, r):
    # `counter(page)` in the body's generated content.
    d.css.append(".pc::after { content: ' [' counter(page) ']' }")
    for u in d.units:
        if r.chance(0.1):
            u.cls.append("pc")


def f_body_pages(d, r):
    d.css.append(".pp::after { content: ' of ' counter(pages) }")
    for u in d.units:
        if r.chance(0.05):
            u.cls.append("pp")


def f_body_page_reset(d, r):
    # `counter-reset: page` on an element in the body.
    d.css.append(".pr { counter-%s: page %d }" % (r.pick(["reset", "set"]), r.range(1, 50)))
    for u in d.units:
        if r.chance(0.02):
            u.cls.append("pr")


def f_strings(d, r):
    kw = [r.pick(["first", "start", "last", "first-except"]) for _ in range(3)]
    d.css.append("@page { @top-left { content: string(chapter, %s) } @top-center { content: string(part, %s) }"
                 " @bottom-left { content: string(sub, %s) } }" % tuple(kw))
    d.css.append(".sh { string-set: chapter content(), sub 'p' attr(data-k) }"
                 " .sp { string-set: part content(before) ' ' content() }"
                 " .sp::before { content: counter(sp) '. ' } .sp { counter-increment: sp }")
    if r.chance(0.4):
        d.css.append(".sf { string-set: part content(first-letter) }")
    for u in d.units:
        x = r.below(100)
        if x < 6:
            u.pre.append("<h2 class=sh data-k=%d>Chapter %d</h2>" % (u.i, u.i))
            d.headings.add(u.i)
        elif x < 14:
            u.pre.append("<h3 class=sp>Part %d</h3>" % u.i)
        elif x < 16:
            u.pre.append("<span class=sf>Fl%d</span> " % u.i)
    if r.chance(0.3):
        d.root_style.append("string-set: chapter 'The Title'")


def f_running(d, r):
    kw = r.pick(["first", "start", "last", "first-except"])
    d.css.append(".run { position: running(hdr) } @page { @top-center { content: element(hdr, %s) } }" % kw)
    where = r.pick(["skel", "skel", "skel", "units", "both"])
    if where in ("skel", "both"):
        d.before.append("<div class=run>Running head %d</div>" % d.seed)
    if where in ("units", "both"):
        for u in d.units:
            if r.chance(0.03):
                u.pre.append("<div class=run>Head %d</div>" % u.i)


def f_footnote_area(d, r):
    d.css.append("@page { @footnote { border-top: .5pt solid; padding-top: 2pt; max-height: %d%% } }"
                 % r.range(15, 40))
    if r.chance(0.3):
        d.css.append("@page { counter-reset: footnote }")
    if r.chance(0.3):
        d.css.append("@page :first { counter-reset: footnote %d }" % r.range(1, 20))


def f_footnotes(d, r):
    d.css.append(".fn { float: footnote; font-size: 8pt }"
                 " .fn::footnote-call { content: counter(footnote); vertical-align: super; font-size: 7pt }"
                 " .fn::footnote-marker { content: counter(footnote, %s) '. ' }" % r.pick(STYLES))
    if r.chance(0.3):
        d.css.append(".fn:nth-of-type(2n) { footnote-display: block }")
    if r.chance(0.3):
        d.css.append(".fn:nth-of-type(3n) { footnote-policy: %s }" % r.pick(["line", "block", "auto"]))
    if r.chance(0.05):
        d.css.append(".fn { footnote-display: %s }" % r.pick(["inline", "compact"]))
    for u in d.units:
        if r.chance(0.12):
            k = r.range(1, 3)
            for j in range(k):
                u.post.append(" <span class=fn>%s</span> %s" % (words(u.i * 11 + j, r.range(5, 70)), words(u.i + j, 3)))


def f_footnote_call_ref(d, r):
    d.css.append(".fr { float: footnote } .fr::footnote-call { content: target-counter(attr(data-to), page) }")
    for u in d.units:
        if r.chance(0.02):
            u.post.append(" <span class=fr data-to='#u%d'>%s</span>" % (d.target(r, u.i), words(u.i, 6)))


def f_headings(d, r):
    d.css.append(".h2u { counter-increment: ch } .h2u::before { content: counter(ch, %s) ' ' }" % r.pick(STYLES))
    if r.chance(0.6):
        d.css.append(".h2u { bookmark-label: counter(ch) '. ' content() }")
    if r.chance(0.3):
        d.css.append(".h3u { bookmark-state: closed }")
    if r.chance(0.3):
        d.css.append(".h3u { bookmark-level: %s }" % r.pick(["none", "1", "4"]))
    for u in d.units:
        x = r.below(100)
        if x < 5:
            u.pre.append("<h2 class=h2u id=h%d>Heading %d</h2>" % (u.i, u.i))
            d.headings.add(u.i)
        elif x < 10:
            u.pre.append("<h3 class=h3u id=h%d>Sub %d</h3>" % (u.i, u.i))
            d.headings.add(u.i)


BM_FORMS = ["'p. ' target-counter(attr(href), page)", "'p. ' target-counter(attr(href), page, lower-roman)",
            "'[' target-counters(attr(href), page, '.') ']'", "'of ' target-counter(attr(href), pages)",
            "content() ' / ' counter(pages)", "target-text(attr(href))", "target-text(attr(href), content(before))",
            "'unit ' target-counter(attr(href), u)", "string(chapter) ': ' content()", "attr(href) ' ' counter(page)"]


def f_bm_labels(d, r):
    forms = [r.pick(BM_FORMS) for _ in range(3)]
    d.css.append("a.bm { display: block; bookmark-level: 2 }")
    for k, f in enumerate(forms):
        d.css.append("a.bm%d { bookmark-label: %s }" % (k, f))
    for u in d.units:
        if r.chance(0.05):
            u.post.append(" <a class='bm bm%d' href='#u%d'>%s</a>" % (r.below(3), d.target(r, u.i), words(u.i + 1, 2)))


def f_bm_level(d, r):
    d.css.append(".bl { bookmark-level: %d; bookmark-label: '%s ' content(%s) }"
                 % (r.range(1, 3), "Mark", r.pick(["", "before", "first-letter", "after"])))
    if r.chance(0.5):
        d.css.append(".bl { bookmark-state: closed }")
    for u in d.units:
        if r.chance(0.04):
            u.cls.append("bl")


def f_links(d, r):
    for u in d.units:
        x = r.below(100)
        if x < 8:
            u.post.append(" <a href='#u%d'>to %d</a>" % (d.target(r, u.i), u.i))
        elif x < 11:
            u.post.append(" <a href='https://example.org/u%d'>uri</a>" % u.i)
        elif x < 12:
            u.post.append(" <a href='#missing'>missing</a>")


def f_tc_page(d, r):
    st = r.pick(STYLES)
    d.css.append("a.r::after { content: ' (p. ' target-counter(attr(href), page, %s) ')' }" % st)
    for u in d.units:
        if r.chance(0.07):
            u.post.append(" <a class=r href='#u%d'>%s</a>" % (d.target(r, u.i), words(u.i + 2, 2)))


def f_tc_pages(d, r):
    d.css.append("a.tp::after { content: ' of ' target-counter(attr(href), pages) }")
    for u in d.units:
        if r.chance(0.03):
            u.post.append(" <a class=tp href='#u0'>t</a>")


def f_tc_counters(d, r):
    d.css.append("a.rs::after { content: ' [' target-counters(attr(href), page, '.', %s) ']' }" % r.pick(STYLES))
    for u in d.units:
        if r.chance(0.04):
            u.post.append(" <a class=rs href='#u%d'>s</a>" % d.target(r, u.i))


def f_tc_doc_counter(d, r):
    d.css.append(".uc { counter-increment: u } a.ru::after { content: ' #' target-counter(attr(href), u) }")
    for u in d.units:
        u.cls.append("uc")
        if r.chance(0.04):
            u.post.append(" <a class=ru href='#u%d'>n</a>" % d.target(r, u.i))


def f_target_text(d, r):
    which = r.pick(["", ", content(before)", ", content(after)", ", content(first-letter)", ", content(text)"])
    d.css.append("a.tt::after { content: ' \\201C' target-text(attr(href)%s) '\\201D' }" % which)
    d.css.append(".th::before { content: 'S' counter(th) ' ' } .th { counter-increment: th }"
                 " .th::after { content: ' [' attr(id) ']' }")
    for u in d.units:
        if r.chance(0.1):
            u.pre.append("<h4 class=th id=t%d>%s</h4>" % (u.i, words(u.i * 3, 3)))
        if r.chance(0.06):
            t = d.target(r, u.i)
            u.post.append(" <a class=tt href='#t%d'>see</a>" % t)
    if r.chance(0.1):
        d.after.append("<div>the whole: <a class=tt href='#main'>all</a></div>")


def f_toc(d, r):
    d.css.append(".toc a { display: block } .toc a::after { content: leader(%s) target-counter(attr(href), page) }"
                 % r.pick(["dotted", "solid", "space", "'. '"]))
    step = r.range(8, 30)
    d.before.append("<div class=toc><h2 style='margin:0'>Contents</h2>%s</div>" % "".join(
        "<a href='#u%d'>Unit %d</a>" % (i, i) for i in range(0, d.n, step)))


def f_leader(d, r):
    d.css.append(".ld::after { content: leader(dotted) ' %d' }" % r.range(1, 999))
    for u in d.units:
        if r.chance(0.05):
            u.cls.append("ld")


def f_floats(d, r):
    d.css.append(".fr2 { float: right; width: 35%; margin-left: 4mm; border: 1px solid }"
                 " .fl2 { float: left; width: 30%; margin-right: 4mm; background: #eee }")
    for u in d.units:
        x = r.below(100)
        if x < 6:
            u.pre.append("<div class=%s style='height:%dmm'>%s</div>" % (r.pick(["fr2", "fl2"]), r.range(10, 160),
                                                                       words(u.i + 1, 10)))
        elif x < 9:
            u.style.append("clear: %s" % r.pick(["left", "right", "both"]))
        elif x < 10:
            u.cls.append(r.pick(["fr2", "fl2"]))


def f_float_inline(d, r):
    d.css.append(".fi { float: %s; width: 25%% }" % r.pick(["inline-start", "inline-end", "Left", "RIGHT"]))
    for u in d.units:
        if r.chance(0.03):
            u.pre.append("<span class=fi>%s</span>" % words(u.i, 8))


def f_float_shape(d, r):
    d.css.append(".fs { float: left; width: 30mm; height: 30mm; shape-outside: circle(50%) }")
    for u in d.units:
        if r.chance(0.01):
            u.pre.append("<div class=fs></div>")


def f_pfloat(d, r):
    d.css.append(".pt, .pb { float-reference: page; border: 1px solid; padding: 2pt; margin: 3mm 0 }"
                 " .pt { float: top } .pb { float: bottom; background: #eee }")
    defer = r.chance(0.2)
    for u in d.units:
        if r.chance(0.06):
            for j in range(r.range(1, 3)):
                ex = ";float-defer:%d" % r.range(1, 2) if defer and r.chance(0.3) else ""
                u.post.append(" <div class=%s style='height:%dmm%s'>%s</div>"
                              % (r.pick(["pt", "pb"]), r.range(10, 90), ex, words(u.i * 13 + j, 8)))


def f_pfloat_column(d, r):
    d.css.append(".pc2 { float: top; float-reference: %s }" % r.pick(["column", "inline", "page"]))
    for u in d.units:
        if r.chance(0.02):
            u.post.append(" <div class=pc2>%s</div>" % words(u.i, 6))


def f_breaks(d, r):
    for u in d.units:
        x = r.below(1000)
        if x < 40:
            u.style.append("break-before: page")
        elif x < 55:
            u.style.append("break-after: page")
        elif x < 70:
            u.style.append("page-break-before: always")
        elif x < 110:
            u.style.append("break-inside: %s" % r.pick(["avoid", "avoid-page"]))
        elif x < 130:
            u.style.append("break-after: avoid")
        elif x < 140:
            u.style.append("break-before: %s" % r.pick(["column", "avoid-page", "auto"]))


def f_widows(d, r):
    d.css.append("div, p { widows: %d; orphans: %d }" % (r.range(1, 5), r.range(1, 5)))


def f_bdb(d, r):
    d.css.append(".bd { border: %dpx solid; padding: %dpx; box-decoration-break: %s }"
                 % (r.range(1, 4), r.range(0, 8), r.pick(["clone", "slice"])))
    for u in d.units:
        if r.chance(0.1):
            u.cls.append("bd")


def f_long(d, r):
    for u in d.units:
        if r.chance(0.04):
            u.post.append("".join("<p>%s</p>" % words(u.i * 7 + k, r.range(30, 90)) for k in range(r.range(3, 14))))


def f_tall(d, r):
    for u in d.units:
        if r.chance(0.02):
            u.style.append("height: %dmm; border: 1px solid" % r.range(40, 300))


def f_margins(d, r):
    for u in d.units:
        if r.chance(0.15):
            u.style.append("margin-top: %dpx" % r.range(1, 40))
        if r.chance(0.1):
            u.style.append("margin-bottom: %dpx" % r.range(1, 40))
    if r.chance(0.2):
        d.css.append("p { margin: %dpx 0 }" % r.range(0, 20))


def f_root_margin(d, r):
    d.css.append(":root { margin-top: %dpx }" % r.range(1, 30))


def f_positioned(d, r):
    for u in d.units:
        x = r.below(100)
        if x < 3:
            u.style.append("position: relative; top: %dpx" % r.range(-5, 10))
        elif x < 5:
            u.style.append("position: relative")
            u.pre.append("<span style='position:absolute;right:0;top:0'>abs</span>")
        elif x < 6:
            u.pre.append("<span style='position:sticky;top:0'>sticky</span>")


def f_abs_page(d, r):
    for u in d.units:
        if r.chance(0.01):
            u.pre.append("<div style='position:%s;top:2mm;left:2mm'>out</div>" % r.pick(["absolute", "fixed", "ABSOLUTE"]))


def f_transform(d, r):
    for u in d.units:
        if r.chance(0.03):
            u.style.append("transform: %s" % r.pick(["rotate(1deg)", "translateX(2px)", "none", "scale(0.98)"]))


def f_multicol(d, r):
    for u in d.units:
        if r.chance(0.03):
            u.style.append("column-count: 2; column-gap: 4mm")
            if r.chance(0.3):
                u.pre.append("<h4 style='column-span:all'>Span</h4>")
    if r.chance(0.1):
        d.spine_style.append("columns: 2")


def f_tables(d, r):
    for u in d.units:
        if r.chance(0.03):
            rows = r.range(2, 60)
            u.post.append("<table border=1><thead><tr><th>A</th><th>B</th></tr></thead><tbody>%s</tbody></table>"
                          % "".join("<tr><td>%d</td><td>%s</td></tr>" % (k, words(u.i + k, 4)) for k in range(rows)))


def f_clamp(d, r):
    for u in d.units:
        if r.chance(0.01):
            u.style.append(r.pick(["line-clamp: 2", "max-lines: 3", "-webkit-line-clamp: 2; display: -webkit-box"]))


def f_overflow(d, r):
    for u in d.units:
        if r.chance(0.02):
            u.style.append("overflow: %s; height: %dmm" % (r.pick(["hidden", "clip", "auto"]), r.range(5, 40)))
    if r.chance(0.1):
        d.spine_style.append("overflow: hidden")


def f_hidden(d, r):
    for u in d.units:
        x = r.below(100)
        if x < 3:
            u.style.append("display: none")
        elif x < 5:
            u.style.append("visibility: hidden")
        elif x < 6:
            u.style.append("display: contents")


def f_quotes(d, r):
    d.css.append("q { quotes: '\\201C' '\\201D' '\\2018' '\\2019' }")
    if r.chance(0.5):
        d.css.append(".oq::before { content: open-quote } .cq::after { content: close-quote }")
    for u in d.units:
        x = r.below(100)
        if x < 5:
            u.post.append(" <q>%s <q>%s</q></q>" % (words(u.i, 3), words(u.i + 1, 2)))
        elif x < 8:
            u.cls.append(r.pick(["oq", "cq"]))


def f_counter_style(d, r):
    d.css.append("@counter-style fz { system: cyclic; symbols: '*' '+' '#'; suffix: ' ' }"
                 " @page { @bottom-center { content: counter(page, fz) } }")


def f_first_line(d, r):
    d.css.append("div::first-line { font-weight: bold }")
    if r.chance(0.4):
        d.css.append("div::first-letter { font-size: 150%%%s }" % ("; initial-letter: 2" if r.chance(0.3) else ""))


def f_text_transform(d, r):
    d.css.append("div:nth-child(%dn) { text-transform: %s }" % (r.range(2, 7), r.pick(["uppercase", "capitalize"])))


def f_rtl(d, r):
    for u in d.units:
        if r.chance(0.03):
            u.attrs.append("dir=rtl")


def f_vertical(d, r):
    for u in d.units:
        if r.chance(0.01):
            u.style.append("writing-mode: vertical-rl; height: 40mm")


def f_flexgrid(d, r):
    for u in d.units:
        if r.chance(0.03):
            u.style.append(r.pick(["display: flex; flex-wrap: wrap", "display: grid; grid-template-columns: 1fr 1fr"]))
            u.pre.append("<span>%s</span>" % words(u.i, 5))


def f_spine_flex(d, r):
    d.spine_style.append(r.pick(["display: flex; flex-direction: column", "display: grid"]))


def f_forms(d, r):
    for u in d.units:
        if r.chance(0.01):
            u.post.append(r.pick(["<input value=x>", "<details open><summary>s</summary>d</details>",
                                  "<fieldset><legend>L</legend>f</fieldset>"]))


def f_svg(d, r):
    for u in d.units:
        if r.chance(0.02):
            u.post.append(r.pick(["<svg width=20 height=10><rect width=20 height=10 fill=red /></svg>",
                                  "<svg width=20 height=10><use href='#u%d' /></svg>" % u.i]))


def f_container(d, r):
    for u in d.units:
        if r.chance(0.01):
            u.style.append("container-type: inline-size")


def f_media(d, r):
    d.css.append("@media print { .mp { margin-top: %dpx } } @supports (display: grid) { .mp { color: #333 } }"
                 % r.range(1, 20))
    for u in d.units:
        if r.chance(0.1):
            u.cls.append("mp")


def f_selectors(d, r):
    d.css.append("div:nth-child(%dn+%d) { margin-top: %dpx }" % (r.range(2, 9), r.range(0, 5), r.range(1, 12)))
    if r.chance(0.5):
        d.css.append("div:last-child { break-before: page }")
    if r.chance(0.3):
        d.css.append("div + div:nth-last-child(%d) { border-top: 2px solid }" % r.range(1, 30))
    if r.chance(0.3):
        d.css.append("div:has(a) { padding-left: 3mm }")


def f_hyphens(d, r):
    d.html_attrs = " lang=en"
    d.css.append("div { hyphens: auto; text-align: justify }")


def f_lists(d, r):
    for u in d.units:
        if r.chance(0.03):
            u.post.append("<ol%s>%s</ol>" % (r.pick(["", " start=7", " reversed"]), "".join(
                "<li>%s</li>" % words(u.i + k, 6) for k in range(r.range(2, 30)))))


def f_line_height(d, r):
    d.css.append("div { line-height: %s }" % r.pick(["1.1", "1.6", "14pt", "normal"]))


def f_counter_reset_body(d, r):
    d.css.append(".cr { counter-reset: th %d u } .ci { counter-increment: ch 3 }" % r.range(0, 9))
    for u in d.units:
        x = r.below(100)
        if x < 2:
            u.cls.append("cr")
        elif x < 4:
            u.cls.append("ci")


def f_nome_caption(d, r):
    for u in d.units:
        if r.chance(0.01):
            u.post.append("<table><caption>cap %d</caption><tr><td>x</td></tr></table>" % u.i)


def f_rows(d, r):
    # Classes a ledger's rows may carry (EW2's screen takes a row's
    # double-quoted class): zebra rows by `:nth-child(even)` (the screen's
    # one parity selector), a string set from a row, a forced break before
    # one, a bold total row with a rule.
    d.css.append("tbody tr:nth-child(even) { background: #eee }"
                 " .sa { string-set: acct content() } @page { @top-left { content: string(acct, %s) } }"
                 " .kb { break-before: page } .tt { font-weight: bold; border-top: 1px solid }"
                 % r.pick(["first", "start", "last", "first-except"]))
    for u in d.units:
        x = r.below(1000)
        if x < 30:
            u.cls.append("sa")
        elif x < 36:
            u.cls.append("kb")
        elif x < 60:
            u.cls.append("tt")


def f_shadow(d, r):
    # D1962 (plan note §37): the units in a declarative shadow root, the
    # sheet repeated inside it (outer rules do not reach a shadow tree): a
    # ledger's table, or the spine's units, as the one child of an
    # `<x-host>`'s `<template shadowrootmode>` -- the host the spine (block
    # units, the shadow root's children) or above it (a table's row group).
    d.shadow = r.pick(["open", "open", "closed"])


def f_slot(d, r):
    # D2011 (plan note §53, parking lot (q)(1)): `display: contents` on the
    # spine's path, which the census looks through. `wrap`: the units (or a
    # ledger's table, or the spine element) are an `<x-page>`'s light children
    # projected through its shadow root's one `<slot>`, a shadow heading
    # before it and a shadow paragraph after it at random (the flat tree's
    # order is then not the nodes'), the slot's own inherited styles and a
    # `::slotted()` rule; `named`: two named slots taking the units in runs,
    # so the flat order interleaves them otherwise than the source; `contents`:
    # a light `display: contents` element around a run of the units, with a
    # counter reset, a named string or inherited styles on it.
    v = r.pick(["wrap", "wrap", "named", "contents"])
    if d.shape not in ("div", "p") and v != "wrap":
        v = "wrap"
    s = {"kind": v, "head": r.chance(0.4), "tail": r.chance(0.3), "own": r.chance(0.5),
         "slotted": r.chance(0.5), "run": r.range(3, 25), "from": r.range(5, 40), "to": r.range(55, 95),
         "reset": r.chance(0.5), "string": r.chance(0.4), "color": r.chance(0.5)}
    d.slot = s
    d.css.append("x-page { display: block }")
    if v == "contents":
        rules = ["display: contents"]
        if s["reset"]:
            rules.append("counter-reset: dc %d" % r.range(0, 9))
            d.css.append("div, p, li { counter-increment: dc } .dcn::before { content: counter(dc) '. ' }")
        if s["string"]:
            rules.append("string-set: part 'wrapped'")
            d.css.append("@page { @top-left { content: string(part) } }")
        if s["color"]:
            rules.append("color: #224; line-height: 1.35")
        d.css.append(".dc { %s }" % "; ".join(rules))
        for u in d.units:
            if s["reset"] and u.i % 7 == 3:
                u.cls.append("dcn")
    elif v == "named":
        for u in d.units:
            u.attrs.append("slot=%s" % ("a" if (u.i // s["run"]) % 2 == 0 else "b"))


def slotted(d, css, inner):
    """`inner` projected through an `<x-page>` shadow root's slot (`f_slot`'s
    wrap and named), or a run of the units wrapped in a `display: contents`
    element (contents, done in `render`)."""
    s = d.slot
    own = ""
    if s["own"]:
        own += " slot { color: #222; line-height: 1.3; text-align: start }"
    if s["slotted"]:
        own += " ::slotted(:nth-child(5n)) { color: #500 } ::slotted(div) { orphans: 2 }"
    head = "<h2 class=sh>%s</h2>" % words(d.seed, 4) if s["head"] else ""
    tail = "<p class=st>%s</p>" % words(d.seed + 1, 30) if s["tail"] else ""
    slots = "<slot></slot>" if s["kind"] != "named" else "<slot name=b></slot><slot name=a></slot>"
    return ('<x-page><template shadowrootmode="open"><style>%s%s</style>%s%s%s</template>%s</x-page>'
            % (css, own, head, slots, tail, inner))


def f_case(d, r):
    d.case = r


def f_escape(d, r):
    d.escape = r


def f_html_case(d, r):
    d.html_case = True


FEATURES = [
    ("page-num", 0.6, f_page_num), ("page-total", 0.3, f_page_total), ("page-first", 0.3, f_page_first),
    ("named", 0.3, f_named), ("named-size", 0.05, f_named_size), ("sides", 0.25, f_sides),
    ("spread", 0.2, f_spread), ("nth", 0.15, f_nth), ("group", 0.1, f_group),
    ("page-counter-custom", 0.1, f_page_counter_custom), ("margin-doc-counter", 0.1, f_margin_doc_counter),
    ("body-page-counter", 0.08, f_body_page_counter), ("body-pages", 0.08, f_body_pages),
    ("body-page-reset", 0.05, f_body_page_reset), ("strings", 0.3, f_strings), ("running", 0.08, f_running),
    ("footnote-area", 0.2, f_footnote_area), ("footnotes", 0.25, f_footnotes),
    ("footnote-call-ref", 0.03, f_footnote_call_ref), ("headings", 0.3, f_headings),
    ("bm-labels", 0.2, f_bm_labels), ("bm-level", 0.15, f_bm_level), ("links", 0.3, f_links),
    ("tc-page", 0.25, f_tc_page), ("tc-pages", 0.1, f_tc_pages), ("tc-counters", 0.1, f_tc_counters),
    ("tc-doc-counter", 0.08, f_tc_doc_counter), ("target-text", 0.15, f_target_text), ("toc", 0.1, f_toc),
    ("leader", 0.1, f_leader), ("floats", 0.25, f_floats), ("float-inline", 0.04, f_float_inline),
    ("float-shape", 0.03, f_float_shape), ("pfloat", 0.15, f_pfloat), ("pfloat-column", 0.04, f_pfloat_column),
    ("breaks", 0.35, f_breaks), ("widows", 0.2, f_widows), ("bdb", 0.15, f_bdb), ("long", 0.2, f_long),
    ("tall", 0.1, f_tall), ("margins", 0.3, f_margins), ("root-margin", 0.03, f_root_margin),
    ("positioned", 0.06, f_positioned), ("abs-page", 0.03, f_abs_page), ("transform", 0.05, f_transform),
    ("multicol", 0.06, f_multicol), ("tables", 0.1, f_tables), ("clamp", 0.03, f_clamp),
    ("overflow", 0.05, f_overflow), ("hidden", 0.1, f_hidden), ("quotes", 0.1, f_quotes),
    ("counter-style", 0.05, f_counter_style), ("first-line", 0.1, f_first_line),
    ("text-transform", 0.05, f_text_transform), ("rtl", 0.05, f_rtl), ("vertical", 0.02, f_vertical),
    ("flexgrid", 0.05, f_flexgrid), ("spine-flex", 0.02, f_spine_flex), ("forms", 0.03, f_forms),
    ("svg", 0.04, f_svg), ("container", 0.02, f_container), ("media", 0.1, f_media),
    ("selectors", 0.15, f_selectors), ("hyphens", 0.05, f_hyphens), ("lists", 0.08, f_lists),
    ("line-height", 0.15, f_line_height), ("counter-reset-body", 0.08, f_counter_reset_body),
    ("caption", 0.03, f_nome_caption),
    ("rows", 0.25, f_rows), ("shadow", 0.12, f_shadow), ("slot", 0.12, f_slot), ("case", 0.25, f_case), ("escape", 0.15, f_escape), ("html-case", 0.1, f_html_case),
]
NAMES = [f[0] for f in FEATURES]
EW2_SAFE = {"page-num", "page-total", "named", "widows", "line-height", "rows", "case", "counter-style",
            "margins", "breaks", "tall", "hidden", "shadow"}

# Words the case and escape rewrites may touch: property names, keywords,
# function and at-rule names and pseudo-classes, which CSS matches ASCII
# case-insensitively. Never a counter, page, string or element name (custom
# identifiers, case-sensitive), nor `page`, `pages` and `footnote`, which are
# both.
FOLDABLE = set("""float clear position relative absolute fixed sticky running element string target-counter
target-counters target-text counter counters content leader dotted solid space break-before break-after
break-inside page-break-before avoid avoid-page always right left recto verso column auto
string-set bookmark-label bookmark-level bookmark-state closed open first start last first-except
counter-reset counter-increment counter-set margin-top margin-bottom margin-left margin-right
float-reference float-defer top bottom inline-start inline-end footnote-display footnote-policy block
inline compact line display none contents flex grid hidden visible clip overflow transform rotate
column-count columns widows orphans box-decoration-break clone slice border padding height width
before after first-letter text attr lower-roman upper-roman upper-alpha decimal lower-greek
decimal-leading-zero quotes open-quote close-quote media supports print size margin font-size
vertical-align super bottom-right bottom-left bottom-center top-left top-center top-right
nth blank text-transform uppercase capitalize line-height hyphens justify text-align
max-lines line-clamp writing-mode vertical-rl""".split())


def outside_strings(css, fn):
    """fn over the parts of css outside its quoted strings."""
    import re
    return "".join(part if k % 2 == 1 else fn(part) for k, part in enumerate(re.split(r"('[^']*')", css)))


WORD = r"(?<![\w'\\-])[A-Za-z][A-Za-z-]*(?![\w-])"


def fold_case(css, r):
    """Each foldable word in its own case, the same at every occurrence:
    upper, capitalized or alternating, chosen by the word and the stream."""
    import re
    pick = {}
    for w in sorted(FOLDABLE):
        pick[w] = r.below(4)

    def one(m):
        w = m.group(0)
        k = pick.get(w.lower())
        if k is None or k == 0:
            return w
        if k == 1:
            return w.upper()
        if k == 2:
            return w[:1].upper() + w[1:]
        return "".join(c.upper() if j % 2 else c for j, c in enumerate(w))
    return outside_strings(css, lambda part: re.sub(WORD, one, part))


def escape_words(css, r):
    """A CSS escape (`\\66 loat`) for the first letter of some foldable words
    outside strings: the same identifier to the tokenizer."""
    import re
    chosen = {w for w in sorted(FOLDABLE) if r.chance(0.3)}

    def one(m):
        w = m.group(0)
        if w.lower() not in chosen:
            return w
        return "\\%x %s" % (ord(w[0]), w[1:])
    return outside_strings(css, lambda part: re.sub(WORD, one, part))


SHAPES = ["div", "div", "div", "main", "section", "p", "ol", "table", "ledger", "ledger"]


def build(seed, units=None, only=None, drop=()):
    g = Rng(seed, "global")
    shape = g.pick(SHAPES)
    big = g.chance(0.12)
    # A ledger's rows are short (about 35 a page): EW2's byte route cuts only
    # at its 64-page windows, so a big ledger is past two of them.
    if shape == "ledger":
        dflt = g.range(2400, 3600) if big or g.chance(0.3) else g.range(500, 1200)
    else:
        dflt = g.range(900, 1600) if big else g.range(120, 420)
    n = units if units is not None else dflt
    on = [name for name, p, _ in FEATURES if Rng(seed, "on/" + name).chance(p)]
    # Most ledgers keep to what EW2's byte screen takes (`pl-safe`), so the
    # byte route, not EW5's loop, is what their production render runs.
    if shape == "ledger" and g.chance(0.6):
        on = [x for x in on if x in EW2_SAFE]
    if only is not None:
        on = [x for x in on if x in only]
    on = [x for x in on if x not in drop]
    d = Doc(seed, n, shape)
    d.case = d.escape = None
    d.html_case = False
    d.shadow = None
    d.slot = None
    size = g.pick(SIZES)
    margin = g.range(10, 22)
    font = g.pick(["10pt serif", "11pt/1.4 serif", "9pt sans-serif", "10pt/1.3 serif"])
    d.css.append("@page { size: %s; margin: %dmm }" % (size, margin))
    d.css.append("body { margin: 0 } div, p, li, td { font: %s }" % font)
    for name, _, fn in FEATURES:
        if name in on:
            fn(d, Rng(seed, "f/" + name))
    return d, on


def ledger(d, css):
    """EW2's shape (D1818's frame, `pl-document`): a `<table>` with a header
    and a footer and plain rows -- a row's only attribute a double-quoted
    class, its cells text -- so the byte route takes the document wherever
    the sheet passes its screen (`pl-safe`). The units' marks other than
    their classes are left out; their rules stay in the sheet."""
    rows = []
    for u in d.units:
        cls = ' class="%s"' % " ".join(u.cls) if u.cls else ""
        rows.append("<tr%s><td>%d</td><td>%s</td><td>%d.%02d</td></tr>\n"
                    % (cls, u.i, words(d.seed * 1009 + u.i, 3 + (u.i * 7 + d.seed) % 9), u.i * 37 % 1000, u.i % 100))
    table = ("<table><thead><tr><th>#</th><th>Item</th>"
             "<th>Amount</th></tr></thead><tfoot><tr><td>#</td><td>end</td><td>-</td></tr></tfoot><tbody>\n%s"
             "</tbody></table>" % "".join(rows))
    outer = css
    if d.shadow:
        outer, table = shadowed(d, css, table)
    if d.slot:
        table = slotted(d, css, table)
    return ("<!DOCTYPE html><html><head><style>%s</style></head><body>%s%s%s</body></html>\n"
            % (outer, "".join(d.before), table, "".join(d.after)))


def shadowed(d, css, inner):
    """The outer sheet and `inner` in an `<x-host>`'s declarative shadow root
    (`f_shadow`): the sheet is repeated inside, the host a block."""
    return (css + " x-host { display: block }",
            '<x-host><template shadowrootmode="%s"><style>%s</style>%s</template></x-host>' % (d.shadow, css, inner))


def render(d):
    css = " ".join(d.css)
    if d.case is not None:
        css = fold_case(css, d.case)
    if d.escape is not None:
        css = escape_words(css, d.escape)
    if d.shape == "ledger":
        return ledger(d, css)
    body = []
    tagname = {"div": "div", "main": "div", "section": "section", "p": "p", "ol": "li", "table": "tr"}[d.shape]
    for u in d.units:
        text = words(d.seed * 1009 + u.i, 20 + (u.i * 7 + d.seed) % 60)
        inner = "".join(u.pre) + text + "".join(u.post)
        if d.shape == "table":
            inner = "<td>%d</td><td>%s</td>" % (u.i, inner)
        if d.shape == "p" and ("<div" in inner or "<p" in inner or "<h" in inner or "<table" in inner
                               or "<ol" in inner):
            tag = "div"
        else:
            tag = tagname
        attrs = " id=u%d" % u.i
        if u.cls:
            attrs += " class='%s'" % " ".join(u.cls)
        if u.style:
            attrs += " style='%s'" % "; ".join(u.style)
        if u.attrs:
            attrs += " " + " ".join(u.attrs)
        body.append("<%s%s>%s</%s>\n" % (tag, attrs, inner, tag))
    sp = ""
    if d.spine_cls:
        sp += " class='%s'" % " ".join(d.spine_cls)
    if d.spine_style:
        sp += " style='%s'" % "; ".join(d.spine_style)
    if d.slot and d.slot["kind"] == "contents" and len(body) > 2:
        a = max(1, len(body) * d.slot["from"] // 100)
        b = max(a + 1, len(body) * d.slot["to"] // 100)
        body = body[:a] + ["<div class=dc>"] + body[a:b] + ["</div>\n"] + body[b:]
    units = "".join(body)
    if d.shape == "ol":
        units = "<ol id=main%s>\n%s</ol>" % (sp, units)
    elif d.shape == "table":
        units = ("<table id=main%s><thead><tr><th>#</th><th>Text</th></tr></thead>"
                 "<tfoot><tr><td>#</td><td>end</td></tr></tfoot><tbody>\n%s</tbody></table>" % (sp, units))
    elif d.shape in ("main", "section") or sp:
        units = "<div class='main%s' id=main%s>\n%s</div>" % (
            "" if not d.spine_cls else " " + " ".join(d.spine_cls),
            "" if not d.spine_style else " style='%s'" % "; ".join(d.spine_style), units)
    else:
        # The body is the spine: it carries the root's id for target-text(#main).
        units = units
    root = " style='%s'" % "; ".join(d.root_style) if d.root_style else ""
    if d.shadow:
        css, units = shadowed(d, css, units)
    if d.slot and d.slot["kind"] != "contents":
        units = slotted(d, css, units)
    html = ("<!DOCTYPE html><html%s><head><style>%s</style></head><body%s%s>%s%s%s</body></html>\n"
            % (d.html_attrs, css, root, "" if d.shape not in ("div", "p") else " id=main",
               "".join(d.before), units, "".join(d.after)))
    if d.html_case:
        import re
        html = re.sub(r"<(/?)(div|span|a|h2|h3|h4|p|section|li|ol)\b", lambda m: "<%s%s" % (m.group(1), m.group(2).upper()), html)
        html = html.replace(" href=", " HREF=").replace(" class=", " CLASS=")
    return html


def parse_set(s):
    return [x for x in s.split(",") if x] if s else []


def main(argv):
    if not argv or argv[0] in ("-h", "--help"):
        raise SystemExit(__doc__)
    seed = int(argv[0])
    units, only, drop, lst = None, None, [], False
    i = 1
    while i < len(argv):
        a = argv[i]
        if a == "--units":
            units = int(argv[i + 1]); i += 2
        elif a == "--only":
            only = parse_set(argv[i + 1]); i += 2
        elif a == "--drop":
            drop = parse_set(argv[i + 1]); i += 2
        elif a == "--list":
            lst = True; i += 1
        else:
            raise SystemExit("fuzzdoc: unknown argument " + a)
    for x in (only or []) + drop:
        if x not in NAMES:
            raise SystemExit("fuzzdoc: unknown feature " + x)
    d, on = build(seed, units, only, drop)
    if lst:
        print("seed %d shape %s units %d features %s" % (seed, d.shape, d.n, ",".join(on)))
        return
    sys.stdout.write(render(d))


if __name__ == "__main__":
    main(sys.argv[1:])
