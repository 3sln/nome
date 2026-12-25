#!/usr/bin/env python3
"""Block documents for EW5's window-loop oracle (D1897, `bb eagerwin --loop`).

    python3 kin/scripts/blockdoc.py VARIANT [UNITS] > doc.html

A body (or one `div.main`) of block units -- the census's block spine and its
children -- in the shapes a block window cuts and carries: units with no start
margin (a window may end before any of them), units with start margins (no
cut: the window grows), forced page breaks, sectioned units with borders,
page-margin boxes with `counter(page)` and `counter(pages)` (the count pass's
total), a margin glyph that is also a body glyph (D1898's plain verdict), and
`@page` geometry. Deterministic: the words come from a fixed linear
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
    raise SystemExit("blockdoc: unknown variant " + name)


VARIANTS = ["div", "div-page", "div-total", "div-glyph", "div-end-margin", "p", "section", "forced"]

if __name__ == "__main__":
    if len(sys.argv) < 2 or sys.argv[1] not in VARIANTS:
        raise SystemExit("usage: blockdoc.py {%s} [units]" % ",".join(VARIANTS))
    sys.stdout.write(variant(sys.argv[1], int(sys.argv[2]) if len(sys.argv) > 2 else 300))
