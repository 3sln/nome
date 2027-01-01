#!/usr/bin/env python3
"""Block documents for EW5's window-loop oracle (D1897, `bb eagerwin --loop`).

    python3 kin/scripts/blockdoc.py VARIANT [UNITS] > doc.html

A body (or one `div.main`) of block units -- the census's block spine and its
children -- in the shapes a block window cuts and carries: units with no start
margin (a window may end before any of them), units with start margins (EW6, D1904: cut,
the margin truncated as the whole render's unforced break truncates it),
units longer than a page (cut inside a unit) or of a definite size taller
than one, forced page breaks, sectioned units with borders,
page-margin boxes with `counter(page)` and `counter(pages)` (the count pass's
total), a margin glyph that is also a body glyph (D1898's plain verdict),
`@page` geometry, and (EW7, D1899/D1900) named strings read with every keyword
and headings at three outline levels, and (EW9, D1906/D1907) links whose
targets are in other windows and URI links, which the cuts must carry, and
(EW7 (c), D1908/D1909) in-flow floats left and right, cleared, taller than
what is left of a page or than a page, as units of their own and before
forced breaks, whose state a cut must carry, (EW7 (b), D1918/D1919)
named pages, spread breaks and their blank pages, `:left`/`:right`/`:blank`/
`:first`/`:nth()` page rules and page groups, and (EW7 (e), D1924/D1925)
footnotes deferred and split across a cut, a full footnote area, the footnote
counter reset by page contexts, the footnote policies, and footnotes on named
and sided pages, and (EW8, D1932) page references and target text across the
cuts, in content and (D1946) in bookmark labels. Deterministic: the words come from a fixed linear
congruential sequence, so the same variant is the same bytes on every run.
"""
import sys

WORDS = ("lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod "
         "tempor incididunt ut labore et dolore magna aliqua").split()


def words(seed, n):
    out = []
    x = seed
    for _ in range(n):
        x = (x * 1103515245 + 12345) % (1 << 31)
        out.append(WORDS[x % len(WORDS)])
    return " ".join(out)


PAGE = "@page { size: A5; margin: 15mm }"
PAGE_NUM = "@page { size: A5; margin: 15mm; @bottom-right { content: counter(page) } }"
PAGE_TOTAL = ('@page { size: A5; margin: 15mm; @bottom-right { content: "p " counter(page) '
              '" of " counter(pages) } }')
# The margin box's one glyph is the bold "e" that ends the title: the whole
# document's last body glyph pair (the text pass walks the units in reverse,
# so the first unit's last glyph) and its first margin pair are one glyph of
# two pairs, which D1898's verdict carries into every window.
PAGE_GLYPH = ('@page { size: A5; margin: 15mm; @bottom-right { content: "e"; '
              'font: bold 24pt serif } }')


# The margin boxes read the named strings with each of css-gcpm-3 1.1.2's
# keywords and the page number, so a value carried into a window is drawn.
STRINGS = ('@page { size: A5; margin: 15mm; @top-left { content: string(chapter) }'
           ' @top-center { content: string(part, first-except) } @top-right { content: string(part, start) }'
           ' @bottom-left { content: string(chapter, last) " / " string(sub) }'
           ' @bottom-center { content: string(title) } @bottom-right { content: counter(page) } }')


def doc(head, body):
    return ("<!DOCTYPE html><html><head><style>%s</style></head><body>%s</body></html>\n"
            % (head, body))


def variant(name, units):
    if name == "div":
        body = "<h1 style='margin:0'>Title</h1>\n" + "".join(
            "<div>%s</div>\n" % words(i, 40 + i % 50) for i in range(units))
        return doc("body{margin:0} div{font:10pt serif}", body)
    if name == "div-page":
        body = "".join("<div>%s</div>\n" % words(i, 30 + i % 70) for i in range(units))
        return doc(PAGE_NUM + " body{margin:0} div{font:10pt serif}", body)
    if name == "div-total":
        body = "<h1 style='margin:0'>Title</h1>\n" + "".join(
            "<div>%s</div>\n" % words(i, 40 + i % 50) for i in range(units))
        return doc(PAGE_TOTAL + " h1 { bookmark-level: none } body{margin:0} div{font:10pt serif}", body)
    if name == "div-glyph":
        body = "<h1 style='margin:0'>Title</h1>\n" + "".join(
            "<div>%s</div>\n" % words(i, 40 + i % 50) for i in range(units))
        return doc(PAGE_GLYPH + " h1 { bookmark-level: none; font: bold 24pt serif } "
                   "body{margin:0} div{font:10pt serif}", body)
    if name == "div-end-margin":
        body = "".join("<div style='margin-bottom:%dpx'>%s</div>\n" % (i % 3 * 6, words(i, 50))
                       for i in range(units))
        return doc(PAGE + " body{margin:0} div{font:10pt serif}", body)
    if name == "p":
        body = "".join("<p>%s</p>\n" % words(i, 40 + i % 60) for i in range(units))
        return doc("p{font:10pt serif}", body)
    if name == "section":
        body = "<div class=main>" + "".join(
            "<section style='border-top:1px solid red;padding:2px'><h2 style='margin:0'>S%d</h2>"
            "<p style='margin:0 0 4px'>%s</p><p style='margin:0'>%s</p></section>\n"
            % (i, words(i, 60), words(i + 7, 30)) for i in range(units)) + "</div>"
        return doc(PAGE + " body{margin:10px}", body)
    if name == "forced":
        body = "".join(
            "<div%s>%s</div>\n" % (" style='break-before:page'" if i % 9 == 4 else "", words(i, 60))
            for i in range(units))
        return doc(PAGE_NUM + " body{margin:0}", body)
    # EW7 (D1899, D1900): named strings, running heads and the outline across
    # the cuts. Every unit starts with zero margins, so a window may end
    # before any of them; headings carry the UA's `bookmark-level`.
    if name == "strings":
        # A chapter head every eleventh unit, read by all four keywords, so
        # pages with none, one and two assignments meet a cut.
        body = "".join(
            ("<div><h2 class=c>Chapter %d</h2>%s</div>\n" % (i // 11, words(i, 50))) if i % 11 == 0
            else ("<div><h3 class=s>Part %d.%d</h3>%s</div>\n" % (i // 11, i % 11, words(i, 40)))
            if i % 4 == 1 else "<div>%s</div>\n" % words(i, 30 + i % 60)
            for i in range(units))
        return doc(STRINGS + " h2, h3 { margin: 0; font: bold 11pt serif } h2 { string-set: chapter content() }"
                   " h3 { string-set: part content(), sub 'p' attr(class) } body{margin:0} div{font:10pt serif}",
                   body)
    if name == "strings-sparse":
        # One assignment every 37 units: windows with none carry the value
        # through; a hidden setter rides with the unit before it; the body's
        # own string is the skeleton's, set before any unit.
        body = "".join(
            ("<div><h2 class=c>Book %d</h2>%s</div>\n" % (i // 37, words(i, 40))) if i % 37 == 5
            else ("<div style='display:none' class=h>%d</div>\n" % i) if i % 37 == 20
            else "<div>%s</div>\n" % words(i, 30 + i % 50)
            for i in range(units))
        return doc(STRINGS + " body { margin: 0; string-set: title 'The Title' }"
                   " h2 { margin: 0; font: bold 11pt serif; string-set: chapter content(), part '' }"
                   " .h { string-set: part 'hidden ' content() } div{font:10pt serif}", body)
    if name == "outline":
        # Three heading levels as units of their own, a closed one, labels
        # from content(), counters and a named string, the counter numbering
        # the chapters.
        out = []
        for i in range(units):
            if i % 13 == 0:
                out.append("<h1>Chapter %d</h1>\n" % (i // 13))
            elif i % 5 == 2:
                out.append("<h2 class=%s>Section %d</h2>\n" % ("closed" if i % 3 == 0 else "open", i))
            elif i % 7 == 3:
                out.append("<h3>Point %d</h3>\n" % i)
            else:
                out.append("<div>%s</div>\n" % words(i, 30 + i % 50))
        return doc(STRINGS + " h1, h2, h3 { margin: 0; font: bold 11pt serif }"
                   " body { margin: 0; counter-reset: ch } h1 { counter-increment: ch;"
                   " string-set: chapter content(); bookmark-label: counter(ch) '. ' content() }"
                   " h2.closed { bookmark-state: closed } h3 { bookmark-label: string(chapter) ': ' content() }"
                   " div{font:10pt serif}", "".join(out))
    # EW9 (D1906, D1907): links across the cuts. Every unit has an id; links
    # go forward and back by up to 90 units (several windows), to an inline
    # span's id, to a heading in the skeleton, to an id given twice (the first
    # wins), to no element and to an empty name; and URI links, so the
    # annotations' order and the URIs' bytes are the whole render's.
    if name == "links":
        out = ["<h1 id=top style='margin:0'>Links <a href='#u%d'>to the end</a></h1>\n" % (units - 1)]
        for i in range(units):
            t = ""
            if i % 7 == 3:
                t = " <a href='#u%d'>forward %d</a>" % (min(i + 41 + i % 50, units - 1), i)
            elif i % 11 == 5:
                t = " <a href=' #u%d '>back %d</a>" % (max(i - 90 + i % 13, 0), i)
            elif i % 13 == 6:
                t = " <a href='#s%d'>span %d</a> <a href='#top'>top</a>" % ((i * 3) % units, i)
            elif i % 17 == 8:
                t = " <a href='#dup'>dup</a> <a href='#missing'>missing</a> <a href='#'>empty</a>"
            elif i % 5 == 1:
                t = " <a href='https://example.org/u%d?q=%d'>uri %d</a>" % (i, i * 7, i)
            elif i % 19 == 9:
                t = " <a href='page%d.html#u%d'>relative %d</a>" % (i, i, i)
            dup = " <span id=dup>first</span>" if i in (units // 3, units // 2) else ""
            out.append("<div id='u%d'>%s <span id='s%d'>here</span>%s%s</div>\n"
                       % (i, words(i, 30 + i % 45), i, t, dup))
        # `counter(pages)` in a margin box: the held pages (D1902) carry the
        # links' windows too.
        return doc(PAGE_TOTAL + " h1 { font: bold 14pt serif } body{margin:0} div{font:10pt serif}",
                   "".join(out))
    # EW6 (D1904): units longer than a page (a window cut inside a unit, its
    # token two levels deep: the div, then a paragraph's line), units of a
    # definite block size taller than a page (the consumed size), and units
    # with start margins after forced breaks (the forced kind keeps them).
    if name == "long":
        body = "".join(
            "<div class=u>%s</div>\n" % "".join("<p>%s</p>" % words(i * 7 + k, 50 + (i + k) % 40)
                                               for k in range(3 + i % 9))
            for i in range(units // 4))
        return doc(PAGE_NUM + " body{margin:0} .u{font:10pt serif;border-top:1px solid}"
                   " p{margin:6px 0 4px}", body)
    if name == "tall":
        body = "".join(
            "<div style='height:%dmm;border:1px solid;margin-top:%dpx'>%s</div>\n"
            % (90 + i % 5 * 70, i % 4 * 5, words(i, 200)) for i in range(units // 3))
        return doc(PAGE + " body{margin:0} div{font:10pt serif}", body)
    if name == "forced-margin":
        body = "".join(
            "<p%s>%s</p>\n" % (" style='break-before:page;margin-top:%dpx'" % (8 + i % 3 * 10)
                               if i % 7 == 3 else "", words(i, 30 + i % 50))
            for i in range(units))
        return doc(PAGE_NUM + " p{font:10pt serif;margin:12px 0}", body)
    # EW9 by the token (D1909): `long` with links in its paragraphs, so a
    # cut inside a paragraph would write its links in two windows' order.
    if name == "long-links":
        body = "".join(
            "<div class=u>%s</div>\n" % "".join(
                "<p>%s <a href='https://example.org/%d/%d'>a %d</a> %s <a href='#u%d'>back</a> %s</p>"
                % (words(i * 7 + k, 20 + (i + k) % 20), i, k, k, words(i * 5 + k, 20), max(i - 3, 0),
                   words(i * 3 + k, 20)) for k in range(3 + i % 5))
            .replace("<p>", "<p id=u%d>" % i, 1)
            for i in range(units // 4))
        return doc(PAGE_NUM + " body{margin:0} .u{font:10pt serif;border-top:1px solid}"
                   " p{margin:6px 0 4px}", body)
    # EW7 (c) (D1908, D1909): in-flow floats across the cuts. The documents
    # declare a page (`body{page}`): a float in a unit is carried only where
    # the whole render is on the named-page flow too (`ew-reasons`). Floats left
    # and right inside units, some taller than what is left of a page (the
    # whole render defers them to the next page or breaks them), units that
    # clear them, floats as units of their own, and floats before forced
    # breaks, so a cut meets a page whose top a float from an earlier unit
    # still holds and one where none does.
    if name == "floats":
        out = []
        for i in range(units):
            k = i % 10
            if k == 2:
                out.append("<div><div class=fr style='height:%dmm'>%s</div>%s</div>\n"
                           % (20 + i % 7 * 15, words(i + 1, 12), words(i, 60 + i % 40)))
            elif k == 5:
                out.append("<div><div class=fl style='height:%dmm'>%s</div>%s</div>\n"
                           % (30 + i % 5 * 25, words(i + 3, 10), words(i, 40)))
            elif k == 6:
                out.append("<div style='clear:%s'>%s</div>\n"
                           % ("both" if i % 20 == 6 else "left", words(i, 30 + i % 30)))
            elif k == 8:
                out.append("<div class=fr style='height:%dmm'>%s</div>\n" % (15 + i % 4 * 20, words(i, 8)))
            elif i % 23 == 9:
                out.append("<div style='break-before:page'><div class=fl style='height:40mm'>%s</div>%s</div>\n"
                           % (words(i + 5, 6), words(i, 50)))
            else:
                out.append("<div>%s</div>\n" % words(i, 30 + i % 60))
        return doc(PAGE_NUM + " body{margin:0;page:flow} div{font:10pt serif}"
                   " .fr{float:right;width:35%;margin-left:4mm;border:1px solid}"
                   " .fl{float:left;width:30%;margin-right:4mm;background:#eee}", "".join(out))
    # D1981: a carried predecessor's float laid out from another place. A
    # skeleton block (laid out by every window) before the spine, and every
    # ninth unit a long one with a float after its text, then a unit after a
    # forced break: a window anchored at that unit lays its predecessor out
    # after the skeleton block, where the float no longer fits its page and
    # waits for the next -- the anchored unit's, whose lines it narrowed --
    # where the whole render had placed it on the page before (fuzz seed
    # 20586; `pl-pred-floats-end`). The float waits at the end of the
    # predecessor's second page or later, so the drop reaches the arena the
    # next page reads (`current-tokens`) as well as the accepted one.
    if name == "floats-pred":
        out = []
        for i in range(units):
            k = i % 9
            if k == 6:
                out.append("<div>%s<div class=fr style='height:%dmm'>%s</div>%s</div>\n"
                           % (words(i, 700 + i % 5 * 40), 100 + i % 3 * 20, words(i + 1, 10), words(i + 2, 20)))
            elif k == 7:
                out.append("<div style='break-before:page'>%s</div>\n" % words(i, 40 + i % 30))
            else:
                out.append("<div>%s</div>\n" % words(i, 20 + (i * 7) % 60))
        return doc(PAGE_NUM + " body{margin:0} div{font:10pt serif}"
                   " .fr{float:right;width:35%;margin-left:4mm;border:1px solid}",
                   "<div style='height:100mm'>%s</div><div class=main id=main>" % words(1, 8)
                   + "".join(out) + "</div>")
    if name == "floats-tall":
        # Floats taller than a page beside short units, and floats of a
        # definite height that a page breaks (D1801), so a float continues
        # past the page a unit starts on.
        out = []
        for i in range(units // 2):
            if i % 6 == 1:
                out.append("<div><div class=fr style='height:%dmm'>%s</div>%s</div>\n"
                           % (120 + i % 3 * 60, words(i + 2, 20), words(i, 40)))
            elif i % 6 == 4:
                out.append("<div style='clear:right'>%s</div>\n" % words(i, 50))
            else:
                out.append("<div>%s</div>\n" % words(i, 30 + i % 50))
        return doc(PAGE_NUM + " body{margin:0;page:flow} div{font:10pt serif}"
                   " .fr{float:right;width:40%;margin-left:3mm;border:1px solid}", "".join(out))
    if name == "floats-aside":
        # The bench book's `.aside` (D1908): a narrow right float of small
        # type in a section of indented paragraphs, so a paragraph beside a
        # float that ends near a page's foot breaks there (widows).
        out = []
        for i in range(units // 3):
            ps = "".join("<p>%s</p>" % words(i * 5 + k, 40 + (i + k) % 50) for k in range(3 + i % 4))
            if i % 2 == 1:
                ps = ("<p>%s</p><div class=aside>%s</div>" % (words(i, 30), words(i + 9, 25 + i % 30))) + ps
            out.append("<section><h2>%s</h2>%s</section>\n" % (words(i, 3), ps))
        return doc(PAGE_NUM + " body{margin:0;page:flow;font:11pt/1.4 serif} h2{font-size:15pt;margin:18pt 0 6pt}"
                   " section>p{text-indent:1.5em;margin:0}"
                   " .aside{float:right;width:30%;margin-left:8pt;font-size:9pt}", "".join(out))
    # EW7 (b) (D1918, D1919): page names, sides, blank pages and `:nth()`
    # across the cuts. Every `@page` keeps the content width (a window whose
    # page widths vary declines, `pj-text-final-ok`'s 52), and varies the
    # heights, the side margins and the margin boxes, so a page selected by
    # the window's number instead of the document's moves the bytes.
    if name == "named":
        # Runs of units on three page names (a change of name forces a page,
        # css-page-3 5.1), and units whose middle box names another page, so
        # a cut falls between names and inside a unit across a name change.
        out = []
        for i in range(units):
            cls = ["", "c", "a"][(i // 9) % 3]
            if i % 17 == 8:
                out.append("<div class='%s'><div>%s</div><div class=a>%s</div><div>%s</div></div>\n"
                           % (cls, words(i, 40), words(i + 1, 30 + i % 40), words(i + 2, 20)))
            else:
                out.append("<div class='%s'>%s</div>\n" % (cls, words(i, 30 + i % 60)))
        return doc("@page { size: A5; margin: 15mm; @bottom-right { content: counter(page) } }"
                   " @page :first { margin-top: 40mm; @top-center { content: 'first' } }"
                   " @page chap { margin-top: 25mm; @top-center { content: 'chapter ' counter(page) } }"
                   " @page app { margin-bottom: 30mm; @bottom-left { content: 'appendix' } }"
                   " .c { page: chap } .a { page: app } body{margin:0} div{font:10pt serif}", "".join(out))
    if name == "sides":
        # Spread breaks (`right`, `left`, `recto`, a `verso` after), so blank
        # pages fall before and after cuts; left and right pages of mirrored
        # side margins and their own heights and margin boxes, `:blank`'s
        # and `:first`'s.
        out = []
        for i in range(units):
            st = ""
            if i % 8 == 3:
                st = "break-before:right"
            elif i % 13 == 7:
                st = "break-before:left"
            elif i % 29 == 11:
                st = "break-before:recto"
            elif i % 31 == 20:
                st = "break-after:verso"
            out.append("<div style='%s'>%s</div>\n" % (st, words(i, 30 + i % 70)))
        return doc("@page { size: A5; margin: 15mm; @bottom-center { content: counter(page) } }"
                   " @page :left { margin-left: 22mm; margin-right: 8mm; margin-top: 24mm;"
                   " @top-left { content: 'L ' counter(page) } }"
                   " @page :right { margin-left: 8mm; margin-right: 22mm; @top-right { content: 'R ' counter(page) } }"
                   " @page :blank { @top-center { content: 'intentionally blank' } }"
                   " @page :first { margin-top: 35mm }"
                   " body{margin:0} div{font:10pt serif}", "".join(out))
    if name == "nth":
        # `:nth()` of the document and of chapter groups (sections with a
        # page and a forced break, css-gcpm-3 3.2) longer than a page, so a
        # window anchors at a chapter's start and replays into it.
        out = []
        for i in range(units // 3):
            if i % 6 == 0:
                out.append("<section class=ch>%s</section>\n" % "".join(
                    "<p>%s</p>" % words(i * 5 + k, 40 + (i + k) % 50) for k in range(3 + i % 6)))
            else:
                out.append("<div>%s</div>\n" % words(i, 30 + i % 60))
        return doc("@page { size: A5; margin: 15mm; @bottom-right { content: counter(page) } }"
                   " @page :nth(2n+1) { @bottom-left { content: 'odd' } }"
                   " @page :nth(7) { margin-top: 30mm }"
                   " @page :nth(3n of chap) { @top-center { content: 'third of a chapter' } }"
                   " @page chap:nth(1) { margin-top: 28mm; @top-left { content: 'chapter opens' } }"
                   " section.ch { page: chap; break-before: page } body{margin:0}"
                   " div, p {font:10pt serif} p{margin:4px 0}", "".join(out))
    if name == "groups":
        # D1919: a page group the skeleton opens (the spine, `div.main`,
        # with a page and a forced break) after a cover; short units with a
        # spread break, each followed by a unit after a forced page (an edge
        # a window anchors at), so the window's carried predecessor's
        # `right` reaches the spine (css-break-3 3.1.1) and the window
        # would open the group a page later than the document did.
        out = []
        for i in range(units):
            if i % 10 == 4:
                out.append("<div style='break-before:right'>%s</div>\n" % words(i, 20))
            elif i % 10 == 5:
                out.append("<div style='break-before:page'>%s</div>\n" % words(i, 30 + i % 60))
            else:
                out.append("<div>%s</div>\n" % words(i, 30 + i % 60))
        return doc("@page { size: A5; margin: 15mm; @bottom-right { content: counter(page) } }"
                   " @page main:nth(1) { margin-top: 30mm; @top-center { content: 'main opens' } }"
                   " @page :nth(2n of main) { @top-right { content: 'even of main ' counter(page) } }"
                   " @page :nth(4n+1 of main) { margin-bottom: 25mm }"
                   " body{margin:0} h1{margin:0;font:bold 20pt serif}"
                   " .main { page: main; break-before: page } div{font:10pt serif}",
                   "<h1>Cover</h1><div class=main>" + "".join(out) + "</div>")
    # EW7 (e) (D1924, D1925): footnotes across the cuts. Notes of one to six
    # lines, some long enough that the area (a quarter of the page at most)
    # is full and a note is deferred to the next page or split over two, so a
    # cut meets a page whose top a note from an earlier page still holds and
    # one where none does; runs of notes in one unit; notes in units after
    # forced breaks.
    if name in ("footnotes", "footnotes-full", "footnotes-reset", "footnotes-first", "footnotes-policy",
                "footnotes-pages"):
        out = []
        full = name == "footnotes-full"
        for i in range(units):
            k = i % 7
            notes = ""
            # `footnotes-full`: every 31 units, a run of three with two to four
            # long notes each (the area full, notes deferred and split over
            # several pages), then units with none, which drain the queue.
            if (k in (1, 4) and not full) or (full and i % 31 < 3):
                n = 1 + (i % 3 if not full else 1 + i % 3)
                notes = "".join(
                    "<span class=fn%s>%s</span> %s" % (
                        " id=b%d" % i if name == "footnotes-policy" and j == 1 else "",
                        words(i * 11 + j, 8 + (i * 7 + j * 13) % (60 if not full else 120)),
                        words(i + j, 4))
                    for j in range(n))
            brk = " style='break-before:page'" if i % 29 == 17 else ""
            if name == "footnotes-pages":
                # Both carries at one cut: runs of units on a named page, and
                # spread breaks whose blank pages fall before and after cuts.
                brk = " class=c" if (i // 9) % 3 == 1 else ""
                if i % 8 == 3:
                    brk += " style='break-before:right'"
                elif i % 13 == 7:
                    brk += " style='break-before:left'"
            out.append("<div%s>%s %s %s</div>\n" % (brk, words(i, 20 + i % 40), notes, words(i + 3, 10 + i % 20)))
        # The full one reads `counter(pages)` in a margin box: its pages are
        # held (D1902) with the notes' areas in them.
        head = ((PAGE_TOTAL if full else PAGE_NUM).replace(
                    "} }", "} @footnote { border-top: .5pt solid; padding-top: 2pt; max-height: 25% } }", 1)
                + " body{margin:0} div{font:10pt serif}"
                " .fn{float:footnote;font-size:8pt}"
                " .fn::footnote-call{content:counter(footnote);vertical-align:super;font-size:7pt}"
                " .fn::footnote-marker{content:counter(footnote) '. '}")
        if name == "footnotes-reset":
            # css-gcpm-3 2.5.2: the footnote counter restarts on every page.
            head = head.replace("@page {", "@page { counter-reset: footnote;", 1)
        if name == "footnotes-first":
            # Only the first page resets it (to 10), so the count runs on
            # through every later page and across every cut (D1925).
            head += " @page :first { counter-reset: footnote 10 }"
        if name == "footnotes-pages":
            # EW7 (b) and (e) together (D1918, D1924): the footnote queue and
            # counter cross the same cuts as the page name, side and blank
            # pages. Each page keeps the content width (D1918) and varies its
            # height, so the area's room is the page's.
            head += (" @page :left { margin-top: 24mm; @top-left { content: 'L ' counter(page) } }"
                     " @page :right { @top-right { content: 'R ' counter(page) } }"
                     " @page :blank { @top-center { content: 'intentionally blank' } }"
                     " @page chap { margin-bottom: 30mm; counter-reset: footnote;"
                     " @top-center { content: 'chapter ' counter(page) } }"
                     " @page :first { margin-top: 35mm } .c { page: chap }")
        if name == "footnotes-policy":
            # css-gcpm-3 2.8: the `line` and `block` policies keep a call's
            # line or paragraph on the page of its note, `auto` neither; and
            # 2.7's `footnote-display: block` given. (An inline or compact note
            # shares the area's paragraph, which a window does not lay out as
            # one render does yet: `pj-window-ok` -5.)
            head += (" div:nth-child(3n+1) .fn{footnote-display:block}"
                     " div:nth-child(4n) .fn{footnote-policy:line}"
                     " div:nth-child(4n+2) .fn{footnote-policy:block}")
        return doc(head, "".join(out))
    # D1954: fuzz seed 21135 as `bb eagerwin --fuzz` minimized it (a
    # hand-made document of the same parts did not fail before the fix): a
    # page context's `counter-reset: footnote 6`, block-displayed notes, and
    # a carried predecessor of three dropped notes whose calls showed the
    # counter carried in (one number, three times) where the whole draws
    # three, so the merge took a digit's first use from another call.
    if name == "fuzz-21135":
        import fuzzdoc
        return fuzzdoc.render(fuzzdoc.build(21135, 202, ["footnote-area", "footnotes", "breaks"])[0])
    # D1981: fuzz seed 5756 as `bb eagerwin --fuzz` minimized it: page floats
    # anchored before footnote calls. A page's layout takes as many notes as
    # the calls its trial at the whole room places, and a page float that no
    # longer fits beside them waits for the next page; a window's trial that
    # reached the window's last unit placed fewer calls than the whole's, so
    # its page kept the float where the whole deferred it (`pl-token-ahead`).
    if name == "fuzz-5756":
        import fuzzdoc
        return fuzzdoc.render(fuzzdoc.build(5756, 137, ["footnotes", "headings", "pfloat", "breaks", "widows"])[0])
    # D2041 (plan note §63): fuzz seed 108527 (176 units, `headings, floats,
    # pfloat, breaks`). The last, u174, opens with a 62 mm left float
    # at the foot of page 3 (two lines' room): the sequential answer keeps its
    # two lines full width there and defers the float to page 4; the frame
    # path used to settle with the lines narrowed beside the float on page 4,
    # three lines that its widows push whole (`rd-push-owner`).
    if name == "fuzz-108527":
        import fuzzdoc
        d = fuzzdoc.build(108527, 176, ["headings", "floats", "pfloat", "breaks"])[0]
        return fuzzdoc.render(d)
    # D2073 (plan note §72): fuzz seed 131284 (240 units, `named, floats,
    # long`). u214, a right float of several paragraphs on `chap` pages,
    # breaks over them and ends on the page u224 (`app`, a larger bottom
    # margin) starts; each page draws the float's whole box cut, so a window
    # that cut inside the float's run drew its first page's box 7.6pt short;
    # such a window declines (`pl-float-run`, `pj-float-run-check`).
    if name == "fuzz-131284-refused":
        import fuzzdoc
        return fuzzdoc.render(fuzzdoc.build(131284, 240, ["named", "floats", "long"])[0])
    # D2029 (plan note §59): fuzz seed 4581 (192 units, `tc-page, floats,
    # breaks`) with its page references written as the whole render gives
    # them, plain `attr()` text: no page reference is left, and the census
    # admits it. Its `break-inside: avoid-page` u151, after u150's 60 mm
    # float, is pinned narrow by the whole render and by the 1-page window
    # anchored at u116, which cuts before its page (D1991), but the window
    # anchored at u150 settles it wide, unpinned: a pinned paragraph's page
    # committed by a window that does not pin it declines (`pl-pin-lost`).
    if name == "pin-lost-refused":
        import fuzzdoc
        import re
        d = fuzzdoc.render(fuzzdoc.build(4581, 192, ["tc-page", "floats", "breaks"])[0])
        pages = iter("A O K L D Y U O A G H F Y AB Y O Q F P".split())
        d = re.sub(r"<a class=r", lambda m: m.group(0) + " data-p='%s'" % next(pages), d)
        return d.replace("target-counter(attr(href), page, upper-alpha)", "attr(data-p)")
    # D1954: footnotes whose glyphs only the windows' merge names. The
    # ToUnicode map and the plain-glyph verdict (D1920) read the windows'
    # body pairs merged as the writer merges them (`ef-merge-map`), each
    # window's up to the text pass's step past its first live unit (cell 14).
    # footnotes-glyphs: sectioned units, headings and notes, the notes'
    # digits and the late headings' `Z` drawn nowhere else, so a window
    # whose walk takes the boxes' tree order (a note's body) and cut its
    # pairs at the box before its first unit by rank -- none -- drew them
    # under ActualText and left them out of the map (fuzz seed 5255).
    # footnotes-carried: a page context's `counter-reset: footnote` and one
    # note in every few units, so a window's only note is often its carried
    # predecessor's, dropped (`pj-notes-from`): laid out showing the counter
    # carried in, which round 0 did not read -- a `0` no page draws named in
    # the map (fuzz seed 5448).
    # footnotes-first-late: `@page :first { counter-reset: footnote 17 }`
    # read by the first note, pages after the first window: a window with
    # no note still carries the page context's reset to the next (seed 3507).
    if name in ("footnotes-glyphs", "footnotes-carried", "footnotes-first-late"):
        out = []
        for i in range(units):
            notes = ""
            head = ""
            if name == "footnotes-glyphs":
                # A heading before the unit's text and its notes: the text is
                # an anonymous block, numbered after the call it wraps, so the
                # walk takes the tree order (`tp-needs-postorder`).
                if i % 3 == 1:
                    head = "<h3>%s %s</h3>" % ("Zone" if i > units // 2 else "Part", words(i * 5, 2))
                if i % 9 == 4:
                    notes = "".join("<span class=fn>%s</span> %s" % (words(i * 11 + j, 6 + (i + j) % 30), words(i + j, 3))
                                    for j in range(1 + i % 2))
            elif name == "footnotes-carried":
                # A note in the unit before each forced break (below), none
                # in the last run of units: the last window's only note is
                # its carried predecessor's, which no round after round 0
                # numbers.
                if i % 7 == 4 and i < units - 7:
                    notes = "<span class=fn>%s</span> " % words(i * 7, 8 + i % 25)
            else:
                if i >= 40 and i % 6 == 1:
                    notes = "<span class=fn>%s</span> " % words(i * 7, 8 + i % 25)
            tag = "section" if name == "footnotes-glyphs" else "div"
            # Forced breaks, edges a window cuts at (EW5): footnotes-first-late's
            # windows before the first note commit their pages.
            brk = " style='break-before:page'" if name != "footnotes-glyphs" and i % 7 == 5 else ""
            out.append("<%s%s>%s%s %s%s</%s>\n" % (tag, brk, head, words(i, 20 + i % 40), notes, words(i + 3, 6 + i % 10), tag))
        head = (PAGE.replace("}", "; @footnote { border-top: .5pt solid; padding-top: 2pt; max-height: 30% } }", 1)
                + " body{margin:0} div, section{font:10pt serif} h3{font:bold 11pt serif;margin:4pt 0}"
                " .fn{float:footnote;font-size:8pt}"
                " .fn::footnote-call{content:counter(footnote);vertical-align:super;font-size:7pt}"
                " .fn::footnote-marker{content:counter(footnote) '. '}")
        if name == "footnotes-glyphs":
            head += " .fn:nth-of-type(2n){footnote-display:block}"
        if name == "footnotes-carried":
            head += " @page { counter-reset: footnote }"
        if name == "footnotes-first-late":
            head += " @page :first { counter-reset: footnote 17 }"
        # The white space before the first unit is a box of its own, the one
        # before every unit by rank and a leaf the tree-order walk reaches
        # first (seed 5255's).
        return doc(head, "<div class=main id=main>\n" + "".join(out) + "</div>")
    # EW7 (d) (D1934): page floats across the cuts (css-page-floats-3). Figures
    # floated to a page's top or bottom (`float-reference: page`), some tall
    # enough that the page their anchor is on cannot take them and they are
    # deferred to the next (8, `fr-pf-deferred-*`), runs of two and three in
    # one unit so that one page's floats push the rest on, `float-defer` of one
    # and two (5.1: the float waits that many pages, `fr-pf-wait`), and floats
    # in units after forced breaks, so a cut meets a page whose top a float an
    # earlier page anchored still waits for and one where none does.
    # pfloat-defer-refused: the hosts refuse an authored `float-defer`
    # (`eb-flow`; plan note §29.5), so `bb eagerwin --loop` requires its
    # windows to decline.
    if name in ("pfloat", "pfloat-defer-refused", "pfloat-links", "pfloat-notes"):
        out = []
        for i in range(units):
            k = i % 6
            figs = ""
            if k in (1, 4):
                n = 1 + (i * 5) % 3 if k == 1 else 1
                parts = []
                for j in range(n):
                    side = "pt" if (i + j) % 2 == 0 else "pb"
                    h = 18 + ((i * 7 + j * 11) % 9) * 9
                    extra = ""
                    if name == "pfloat-defer-refused" and (i + j) % 5 == 2:
                        extra = ";float-defer:%d" % (1 + (i + j) % 2)
                    body = words(i * 13 + j, 6 + (i + j) % 8)
                    if name == "pfloat-links" and j == 0:
                        body = "<a href='#u%d'>%s</a> %s" % ((i + 17) % units, words(i, 3), body)
                    parts.append("<div class=%s style='height:%dmm%s'>%s</div>" % (side, h, extra, body))
                figs = "".join(parts)
            note = ""
            if name == "pfloat-notes" and i % 5 == 2:
                note = "<span class=fn>%s</span> " % words(i * 3, 10 + i % 40)
            brk = " style='break-before:page'" if i % 31 == 20 else ""
            uid = " id=u%d" % i if name == "pfloat-links" else ""
            out.append("<div%s%s>%s %s%s %s</div>\n" % (uid, brk, words(i, 20 + i % 40), figs, note,
                                                       words(i + 3, 10 + i % 30)))
        head = (PAGE_NUM + " body{margin:0} div{font:10pt serif}"
                " .pt,.pb{float-reference:page;border:1px solid;padding:2pt;margin:3mm 0}"
                " .pt{float:top} .pb{float:bottom;background:#eee}")
        if name == "pfloat-notes":
            # EW7 (d) and (e) at the same cuts: page floats and footnotes take
            # one page's room together.
            head = (head.replace("} }", "} @footnote { border-top: .5pt solid; max-height: 25% } }", 1)
                    + " .fn{float:footnote;font-size:8pt}"
                    " .fn::footnote-call{content:counter(footnote);vertical-align:super;font-size:7pt}")
        return doc(head, "".join(out))
    # EW8 (D1932): page references across the cuts. A contents unit first
    # whose entries name every twelfth unit's page with a leader, and
    # references in units to units far before and after them (other
    # windows), in four counter styles and `target-counters()`, so a number
    # gains a digit across a cut and moves a line; `counter(pages)` in a
    # margin box and `target-counter(url, pages)` in content.
    if name == "target-toc":
        styles = ["decimal", "lower-roman", "upper-alpha", "decimal-leading-zero"]
        toc = "<div class=toc><h2 style='margin:0'>Contents</h2>%s</div>\n" % "".join(
            "<a href='#u%d'>Unit %d</a>" % (i, i) for i in range(0, units, 12))
        out = [toc]
        for i in range(units):
            refs = ""
            if i % 5 == 2:
                to = (i * 37 + 11) % units
                refs = " <a class='ref r%d' href='#u%d'>%s</a>" % (i % 4, to, words(i + 1, 2))
            if i % 17 == 9:
                refs += " <a class=tot href='#u0'>of</a>"
            brk = " style='break-before:page'" if i % 41 == 30 else ""
            out.append("<div id=u%d%s>%s%s %s</div>\n" % (i, brk, words(i, 25 + i % 45), refs, words(i + 5, 8)))
        head = (PAGE_TOTAL + " body{margin:0} div{font:10pt serif} h2{bookmark-level:none}"
                " .toc a{display:block}"
                " .toc a::after{content:leader(dotted) target-counter(attr(href), page)}"
                " .tot::after{content:' ' target-counter(attr(href), pages) ' pages'}"
                + "".join(" .r%d::after{content:' (p. ' target-counter(attr(href), page, %s) ')'}" % (k, st)
                          for k, st in enumerate(styles[:3]))
                + " .r3::after{content:' [' target-counters(attr(href), page, '.', %s) ']'}" % styles[3])
        return doc(head, "".join(out))
    # EW8 (D1932): `target-text()` of an element in the reference's own unit
    # (every window that writes it holds the target), beside a page number.
    if name == "target-text":
        out = []
        for i in range(units):
            if i % 3 == 0:
                out.append("<div id=u%d><h3 id=h%d style='margin:0'>%s</h3>%s"
                           " <a class=t href='#h%d'>see</a> <a class=b href='#h%d'>and</a>"
                           " <a class=p href='#u%d'>page</a> %s</div>\n"
                           % (i, i, words(i * 3, 3), words(i, 30 + i % 30), i, i,
                              (i * 53 + 7) % units, words(i + 2, 6)))
            else:
                out.append("<div id=u%d>%s</div>\n" % (i, words(i, 20 + i % 50)))
        head = (PAGE_NUM + " body{margin:0} div{font:10pt serif} h3{bookmark-level:none}"
                " h3::before{content:'S' counter(u) ' '} div{counter-increment:u}"
                " .t::after{content:' \\201C' target-text(attr(href)) '\\201D'}"
                " .b::after{content:' ' target-text(attr(href), content(before))}"
                " .p::after{content:' p. ' target-counter(attr(href), page)}")
        return doc(head, "".join(out))
    # EW8 (D1944): `target-text()` of elements in other windows, far before and
    # after the reference: a heading's own text, its `::before` (a counter)
    # and `::after`, and `content(first-letter)` (nothing, as the whole
    # render writes); some headings hold a page reference, so a carried text
    # changes as the pages settle. `-spine-refused`: the text of the spine,
    # whose content no window holds whole, is declined. `-plain`: the same
    # with no page reference anywhere, so the texts alone decide how many
    # count passes run (a reference to a heading the window before laid out
    # is known only from the second pass's record).
    if name in ("target-text-far", "target-text-spine-refused", "target-text-plain"):
        plain = name == "target-text-plain"
        out = []
        for i in range(units):
            refs = ""
            if i % 4 == 1:
                to = ((i * 53 + 7) % units) // 3 * 3
                refs = (" <a class=t href='#h%d'>see</a> <a class=b href='#h%d'>and</a>"
                        " <a class=a href='#h%d'>then</a> <a class=f href='#h%d'>or</a>" % (to, to, to, to))
            if i % 3 == 0:
                inner = words(i * 3, 2 + i % 4)
                if i % 9 == 6 and not plain:
                    inner += " <a class=p href='#u%d'>at</a>" % ((i * 31 + 5) % units)
                out.append("<div id=u%d><h3 id=h%d style='margin:0'>%s</h3>%s%s %s</div>\n"
                           % (i, i, inner, words(i, 25 + i % 35), refs, words(i + 2, 5)))
            else:
                out.append("<div id=u%d>%s%s</div>\n" % (i, words(i, 20 + i % 50), refs))
        if name == "target-text-spine-refused":
            out.append("<div>the whole: <a class=t href='#main'>all</a></div>\n")
        head = (PAGE_NUM + " body{margin:0} div{font:10pt serif} h3{bookmark-level:none}"
                " h3::before{content:'S' counter(u) ' '} h3::after{content:' [' attr(id) ']'}"
                " div{counter-increment:u}"
                " .t::after{content:' \\201C' target-text(attr(href)) '\\201D'}"
                " .b::after{content:' ' target-text(attr(href), content(before))}"
                " .a::after{content:' ' target-text(attr(href), content(after))}"
                " .f::after{content:' <' target-text(attr(href), content(first-letter)) '>'}"
                " .p::after{content:' p. ' target-counter(attr(href), page)}")
        return doc(head, "<div class=main id=main>" + "".join(out) + "</div>")
    # EW8 (D1945): page contexts that reset and increment the `page` counter --
    # `:first` resets it, a named page increments it by two, an appendix page
    # resets it to 100 -- read in the margins and by page references in
    # other windows, so a window's counter is carried in and a reference
    # reads the counter on the target's page, not its place.
    if name == "target-paged":
        out = []
        for i in range(units):
            cls = ["", "c", "a"][(i // 11) % 3]
            ref = ""
            if i % 6 == 2:
                to = (i * 41 + 13) % units
                ref = " <a class=p href='#u%d'>%s</a>" % (to, words(i + 3, 2))
            out.append("<div id=u%d class='%s'>%s%s</div>\n" % (i, cls, words(i, 30 + i % 60), ref))
        head = ("@page { size: A5; margin: 15mm; @bottom-right { content: counter(page) } }"
                " @page :first { counter-reset: page 3 }"
                " @page chap { counter-increment: page 2; @top-center { content: 'chapter ' counter(page, upper-roman) } }"
                " @page app { counter-reset: page 100; @bottom-left { content: 'appendix' } }"
                " .c { page: chap } .a { page: app } body{margin:0} div{font:10pt serif}"
                " .p::after{content:' (p. ' target-counter(attr(href), page) ')'}")
        return doc(head, "".join(out))
    # EW8 (D1946): bookmark labels naming targets in other windows -- a
    # `bookmark-label` is a content list written with the file, so its
    # `target-counter(url, page)` (in two styles), `target-counters()`,
    # `target-counter(url, pages)`, `counter(pages)` (the document counter,
    # 0) and `target-text()` (the target's own text and its `::before`, a
    # counter) are carried by the forward table as content's are. `-mixed`:
    # the same beside page references in content, so the labels read pages
    # the count passes move. `-counter-refused`: `target-counter()` of a
    # counter other than `page`, which a window's counter tree cannot give
    # for a target it does not hold (`pl-fwd-label`, declined);
    # `-spine-refused`: the text of the spine (`pl-fwd-outside`).
    if name.startswith("target-bm-"):
        kinds = {"target-bm-labels": "crsxntb", "target-bm-mixed": "crsxntb",
                 "target-bm-counter-refused": "cu", "target-bm-spine-refused": "c"}[name]
        out = []
        for i in range(units):
            ref = ""
            if i % 5 == 2:
                k = kinds[(i // 5) % len(kinds)]
                to = (i * 53 + 7) % units
                if k in ("t", "b"):
                    to = to // 3 * 3
                    ref = " <a class=%s href='#h%d'>%s</a>" % (k, to, words(i + 1, 2))
                else:
                    ref = " <a class=%s href='#u%d'>%s</a>" % (k, to, words(i + 1, 2))
                if name == "target-bm-mixed" and i % 3 == 1:
                    ref += " <a class=p href='#u%d'>at</a>" % ((i * 31 + 5) % units)
            if i % 3 == 0:
                out.append("<div id=u%d><h3 id=h%d style='margin:0'>%s</h3>%s%s %s</div>\n"
                           % (i, i, words(i * 3, 3), words(i, 25 + i % 35), ref, words(i + 2, 5)))
            else:
                out.append("<div id=u%d>%s%s</div>\n" % (i, words(i, 20 + i % 50), ref))
        if name == "target-bm-spine-refused":
            out.append("<div>the whole: <a class=t href='#main'>all</a></div>\n")
        head = (PAGE_TOTAL + " body{margin:0} div{font:10pt serif;counter-increment:u}"
                " h3{bookmark-level:none} h3::before{content:'S' counter(u) ' '}"
                " a{display:block;bookmark-level:2}"
                " .c{bookmark-label:'p. ' target-counter(attr(href), page)}"
                " .r{bookmark-label:'p. ' target-counter(attr(href), page, lower-roman)}"
                " .s{bookmark-label:'[' target-counters(attr(href), page, '.') ']'}"
                " .x{bookmark-label:'of ' target-counter(attr(href), pages)}"
                " .n{bookmark-label:content() ' / ' counter(pages)}"
                " .u{bookmark-label:'unit ' target-counter(attr(href), u)}"
                " .t{bookmark-label:'\\201C' target-text(attr(href)) '\\201D'}"
                " .b{bookmark-label:target-text(attr(href), content(before))}"
                " .p{display:inline;bookmark-level:none}"
                " .p::after{content:' (p. ' target-counter(attr(href), page) ')'}")
        return doc(head, "<div class=main id=main>" + "".join(out) + "</div>")
    # D2035 (parking lot (ah), the fuzz's 100336): `target-text(url, before)`
    # in a bookmark label whose target has a block child -- the label's `a`
    # is `display: block`, so the target's inline run, its `::before` box
    # among it, is an anonymous block's (CSS 2.1 9.2.1.1). The whole render
    # reads the label from the generated node; a window's forward table
    # recorded it from the box, which `mg-pseudo-child` did not find under
    # the anonymous block (an empty label). Odd units label their own
    # `::before`, even ones a far unit's, in another window.
    if name == "bm-target-before":
        out = []
        for i in range(units):
            to = i if i % 2 == 1 else (i * 37 + 11) % units
            out.append("<div id=u%d class=q>%s <a class=b href='#u%d'>%s</a></div>\n"
                       % (i, words(i, 20 + i % 50), to, words(i + 1, 2)))
        head = (PAGE_TOTAL + " body{margin:0} div{font:10pt serif;counter-increment:u}"
                " .q::before{content:'Q' counter(u) '. '}"
                " a{display:block;bookmark-level:2}"
                " .b{bookmark-label:'[' target-text(attr(href), before) ']'}")
        return doc(head, "<div class=main id=main>" + "".join(out) + "</div>")
    # D2011 (plan note §53, parking lot (q)(1)): `display: contents` on the
    # spine's path, which the census looks through so that what a slot
    # projects is the units. `slot`: the units are an `<x-page>`'s light
    # children through its declarative shadow root's `<slot>`, a shadow
    # heading before it, the slot's inherited styles, a `::slotted()` rule, a
    # counter the slot resets and every unit counts, and chapter strings in
    # the units read by the margin boxes; `contents`: two light `display:
    # contents` elements around runs of the units, one resetting the counter,
    # one setting a named string, and a page reference to each. Each must
    # window and equal the whole. D2012: `slot-named-refused` has two named
    # slots taking the units in runs of nine and a shadow paragraph after
    # them, so the flat order is not the nodes' (declined 93,
    # `pl-units-order`: the whole render's named strings read node order);
    # `contents-target-refused` names the target text of a contents element
    # (`ew-spans`: no window holds it whole, declined 17); `loose-refused` has
    # loose words between two units (an anonymous block no unit owns,
    # declined 92, `pl-loose-check`).
    if name in ("slot", "slot-named-refused"):
        named = name == "slot-named-refused"
        light = []
        for i in range(units):
            attr = " slot=%s" % ("a" if (i // 9) % 2 == 0 else "b") if named else ""
            if i % 13 == 0:
                light.append("<div id=u%d%s><h2 class=c>Chapter %d</h2>%s</div>\n" % (i, attr, i // 13, words(i, 30)))
            else:
                light.append("<div id=u%d%s>%s</div>\n" % (i, attr, words(i, 20 + i % 50)))
        slots = "<slot name=b></slot><slot name=a></slot>" if named else "<slot></slot>"
        shadow = ("<style>slot { color: #123; line-height: 1.4; counter-reset: u 100 }"
                  " ::slotted(:nth-child(4n)) { color: #600 } h1 { font: bold 14pt serif; margin: 0 }"
                  " p { font: 10pt serif; margin: 0 }</style>"
                  "<h1>Shadow heading</h1>%s%s" % (slots, "<p>%s</p>" % words(7, 80) if named else ""))
        head = (STRINGS + " body{margin:0} x-page{display:block} div{font:10pt serif; counter-increment: u}"
                " div::before{content: counter(u) ' '} h2 { margin: 0; font: bold 11pt serif;"
                " string-set: chapter content() }")
        return doc(head, "<x-page><template shadowrootmode=\"open\">%s</template>\n%s</x-page>" % (shadow, "".join(light)))
    if name in ("contents", "contents-target-refused"):
        out = []
        a, b = units // 5, units // 2
        for i in range(units):
            if i == a:
                out.append("<section class=w1 id=w1>")
            if i == b:
                out.append("</section>\n<section class=w2 id=w2>")
            ref = ""
            if i % 17 == 4:
                ref = " <a class=p href='#w%d'>at</a>" % (1 + i % 2)
            if i % 11 == 0:
                out.append("<div id=u%d><h2>Part %d</h2>%s%s</div>\n" % (i, i // 11, words(i, 30), ref))
            else:
                out.append("<div id=u%d>%s%s</div>\n" % (i, words(i, 20 + i % 50), ref))
        out.append("</section>\n")
        if name == "contents-target-refused":
            out.append("<div>the second part: <a class=t href='#w2'>all</a></div>\n")
        head = (STRINGS + " body{margin:0} div{font:10pt serif; counter-increment: u}"
                " .w1 { display: contents; counter-reset: u 40; color: #222 }"
                " .w2 { display: contents; string-set: part 'second'; line-height: 1.4 }"
                " div::before{content: counter(u) ' '} h2 { margin: 0; font: bold 11pt serif;"
                " string-set: chapter content() }"
                " .p::after{content:' (p. ' target-counter(attr(href), page) ')'}"
                " .t::after{content:' \\201C' target-text(attr(href)) '\\201D'}")
        return doc(head, "".join(out))
    # D2017 (plan note §55): a contents element's `::before` and `::after` are
    # boxes of its parent's run (css-display-3 2.5). `contents-pseudo`: the
    # first contents element opens the spine with a block `::before` and the
    # second closes it with a block `::after`, outside every unit (skeleton:
    # each window keeps both elements); `contents-pseudo-mid-refused`: the second's
    # `::before`, between two units, is ink no unit owns (declined 92,
    # `pl-loose-check`; no page reference, so nothing else declines it).
    # The first must window equal to the whole.
    if name in ("contents-pseudo", "contents-pseudo-mid-refused"):
        out = ["<section class=w1 id=w1>"]
        b = units // 2
        for i in range(units):
            if i == b:
                out.append("</section>\n<section class=w2 id=w2>")
            ref = ""
            if i % 17 == 4 and name == "contents-pseudo":
                ref = " <a class=p href='#w%d'>at</a>" % (1 + i % 2)
            out.append("<div id=u%d>%s%s</div>\n" % (i, words(i, 20 + i % 50), ref))
        out.append("</section>\n")
        mid = name == "contents-pseudo-mid-refused"
        head = (STRINGS + " body{margin:0} div{font:10pt serif; counter-increment: u}"
                " .w1, .w2 { display: contents }"
                " .w1::before { display: block; content: 'Part one ' counter(u); font: bold 12pt serif }"
                " .w2::%s { display: block; content: 'Part two'; font: bold 12pt serif }"
                " .p::after{content:' (p. ' target-counter(attr(href), page) ')'}" % ("before" if mid else "after"))
        return doc(head, "".join(out))
    # D2047 (plan note §65, parking lot (ai)): `start` behind a block
    # continued onto the page. Every sixth unit is a paragraph longer than a
    # page, then, in the same unit, a boxless span setting `part` and a short
    # paragraph: on the page the long paragraph ends, the span stands behind
    # its continued fragment, so `string(part, start)` is the entry value
    # there. Other units set `part` from a heading, some after a forced
    # break, where it leads its page. (A running element in a unit is a
    # census reason, so the running elements' reading is the engine gate's.)
    if name == "strings-continued":
        out = []
        for i in range(units):
            if i % 6 == 0:
                out.append("<div><p>%s</p><span class=sp>Span %d</span><p>%s</p></div>\n"
                           % (words(i, 650 + i * 37 % 500), i, words(i + 1, 12)))
            elif i % 3 == 1:
                brk = " style='break-before:page'" if i % 4 == 1 else ""
                out.append("<div%s><h3>Part %d</h3>%s</div>\n" % (brk, i, words(i, 30 + i % 40)))
            else:
                out.append("<div>%s</div>\n" % words(i, 40 + i % 60))
        head = ("@page { size: A5; margin: 15mm; @top-left { content: string(part, start) }"
                " @top-center { content: string(part, first) } @bottom-right { content: counter(page) } }"
                " body{margin:0} div{font:10pt serif} h3{margin:0;font:bold 11pt serif;string-set:part content()}"
                " .sp{string-set:part content()}")
        return doc(head, "".join(out))
    if name == "loose-refused":
        out = []
        for i in range(units):
            if i == units // 2:
                out.append("Loose words between two units\n")
            out.append("<div id=u%d>%s</div>\n" % (i, words(i, 20 + i % 50)))
        return doc(PAGE_NUM + " body{margin:0} div{font:10pt serif}", "".join(out))
    raise SystemExit("blockdoc: unknown variant " + name)


VARIANTS = ["div", "div-page", "div-total", "div-glyph", "div-end-margin", "p", "section", "forced",
            "strings", "strings-sparse", "outline", "links", "long", "tall", "forced-margin",
            "long-links", "floats", "floats-pred", "floats-tall", "floats-aside", "named", "sides", "nth", "groups",
            "footnotes", "footnotes-full", "footnotes-reset", "footnotes-first", "footnotes-policy",
            "footnotes-pages", "footnotes-glyphs", "footnotes-carried", "footnotes-first-late", "fuzz-21135", "fuzz-5756", "fuzz-108527", "fuzz-131284-refused", "pfloat", "pfloat-defer-refused", "pfloat-links", "pfloat-notes",
            "target-toc", "target-text", "target-text-far", "target-text-spine-refused", "target-text-plain", "target-paged",
            "target-bm-labels", "target-bm-mixed", "target-bm-counter-refused", "target-bm-spine-refused",
            "bm-target-before", "slot", "slot-named-refused", "contents", "contents-target-refused", "loose-refused",
            "contents-pseudo", "contents-pseudo-mid-refused", "pin-lost-refused", "strings-continued"]

if __name__ == "__main__":
    if len(sys.argv) < 2 or sys.argv[1] not in VARIANTS:
        raise SystemExit("usage: blockdoc.py {%s} [units]" % ",".join(VARIANTS))
    sys.stdout.write(variant(sys.argv[1], int(sys.argv[2]) if len(sys.argv) > 2 else 300))
