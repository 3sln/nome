#!/usr/bin/env python3
"""benchbook.py [--realistic] [chapters] -- deterministic paged workloads.

A BOOK, because that is what nome is for: chapters of headings, paragraphs
with inline markup, lists, tables, block quotes and figures, under the UA
sheet and a modest author sheet of the kind a book's designer writes --
classes, descendant selectors, `::before`/`::marker` and a few `:nth-child`.

DETERMINISTIC (a fixed LCG, no `random`), so a timing recorded in ROADMAP
is a timing of these exact bytes. 30 chapters is ~10k elements.
"""
import sys

if len(sys.argv) == 3 and sys.argv[1] == "--pages":
    # Bounded paragraphs avoid conflating arena lifetime with per-paragraph
    # line-window scans. Every paragraph spans at most 100 pages.
    pages = int(sys.argv[2])
    if not 1 <= pages <= 100000:
        raise ValueError("pages must be between 1 and 100000")
    lines = [('<a href="#end">x</a>' if i == 0 else
              '<span id="end">x</span>' if i == pages - 1 else 'x')
             for i in range(pages)]
    content = ''.join('<pre>' + '\n'.join(lines[i:i+100]) + '</pre>'
                      for i in range(0, pages, 100))
    print('<!doctype html><html><head><title>Arena page sweep</title><style>'
          '@page { size:256px 256px; margin:0 } body { margin:0 }'
          'pre {margin:0;font-size:1px;line-height:256px}'
          'a::after {content:target-counter(attr(href),page)}'
          '</style></head><body>' + content + '</body></html>')
    sys.exit(0)

REALISTIC = sys.argv[1:2] == ["--realistic"]
args = sys.argv[2:] if REALISTIC else sys.argv[1:]
CHAPTERS = int(args[0]) if args else 30

WORDS = ("the of and a to in is was that for on with as by at from this "
         "page line box flow column margin border glyph font table cell row "
         "paragraph section chapter figure caption note quote reader print "
         "cascade selector property value inherit layout fragment break "
         "measure baseline ascent descent kerning ligature hyphen justify").split()

state = 12345


def rnd(n):
    global state
    state = (state * 1103515245 + 12345) & 0x7fffffff
    return (state >> 8) % n


def words(n):
    return " ".join(WORDS[rnd(len(WORDS))] for _ in range(n))


SHEET = """
@font-face { font-family: B; src: url(fonts/LiberationSansBold.ttf) }
body { font-family: B, serif; font-size: 11pt; line-height: 1.4; margin: 0 }
h1 { font-size: 24pt; margin: 0 0 12pt; break-before: page }
h1::before { content: "Chapter "; color: #555 }
h2 { font-size: 15pt; margin: 18pt 0 6pt; color: #222 }
h2.numbered::before { content: "\\00A7  " }
section > p { text-indent: 1.5em; margin: 0 }
section > p:first-of-type { text-indent: 0 }
p.lead { font-size: 12pt; font-style: italic }
p.note { font-size: 9pt; color: #444; border-left: 2pt solid #999; padding-left: 6pt }
em { font-style: italic }
strong { font-weight: bold }
a { color: #003366; text-decoration: underline }
a.ref::after { content: " [ref]" }
code { font-family: monospace; font-size: 0.9em; background: #f4f4f4 }
span.term { font-variant: small-caps }
blockquote { margin: 6pt 24pt; font-style: italic }
blockquote p { text-indent: 0 }
ul.tight li { margin: 0 }
ol li::marker { color: #800 }
ul li { margin: 2pt 0 }
table.data { border-collapse: collapse; width: 100%; margin: 8pt 0 }
table.data td, table.data th { border: 0.5pt solid #888; padding: 2pt 4pt }
table.data tr:nth-child(even) td { background: #eee }
table.data th { font-weight: bold; text-align: left }
figure { margin: 10pt 0; text-align: center }
figure figcaption { font-size: 9pt; color: #555 }
.aside { float: right; width: 30%; margin-left: 8pt; font-size: 9pt }
#colophon { font-size: 8pt }
article section:last-child { margin-bottom: 24pt }
"""

REALISTIC_SHEET = """
@page {
  size: 685.5px 889px; margin: 32px 24px;
  @top-center { content: string(chapter); font-size: 9pt }
  @bottom-center { content: "Page " counter(page) " of " counter(pages); font-size: 9pt }
  @footnote { border-top: .5pt solid #555; padding-top: 4pt; max-height: 25% }
}
@page chapter { size: 685.5px 889px; margin: 32px 24px }
article { page: chapter }
h1 { string-set: chapter content() }
a.ref::after { content: " (p. " target-counter(attr(href), page) ")" }
nav a { display: block }
nav a::after { content: leader(dotted) target-counter(attr(href), page) }
.footnote { float: footnote; font-size: 9pt }
.footnote::footnote-call { content: counter(footnote); vertical-align: super }
.footnote::footnote-marker { content: counter(footnote) ". " }
"""


def para(cls=None, footnote=False):
    parts = []
    for _ in range(3):
        k = rnd(6)
        if k == 0:
            parts.append("<em>%s</em>" % words(2))
        elif k == 1:
            parts.append("<strong>%s</strong>" % words(2))
        elif k == 2:
            target = rnd(30)
            if REALISTIC:
                target %= CHAPTERS
            parts.append('<a class="ref" href="#c%d">%s</a>' % (target, words(2)))
        elif k == 3:
            parts.append("<code>%s</code>" % words(1))
        elif k == 4:
            parts.append('<span class="term">%s</span>' % words(1))
        else:
            parts.append("<em><strong>%s</strong></em>" % words(2))
        parts.append(words(8 + rnd(12)))
    c = ' class="%s"' % cls if cls else ""
    note = ('<span class="footnote">The page reference follows the printed chapter.'
            ' The heading names the section used in this edition.</span>' if footnote else "")
    return "<p%s>%s %s%s</p>" % (c, words(6), " ".join(parts), note)


out = ["<!DOCTYPE html><html lang=en><head><meta charset=utf-8>",
       "<title>Bench book</title><style>", SHEET + (REALISTIC_SHEET if REALISTIC else ""),
       "</style></head><body>"]
toc = []
for c in range(CHAPTERS):
    heading = words(3)
    if REALISTIC:
        toc.append('<li><a href="#c%d">Chapter %d: %s</a></li>' % (c, c + 1, heading))
    out.append('<article id="c%d"><h1>%s</h1>' % (c, heading))
    for s in range(5):
        out.append('<section><h2 class="numbered">%s</h2>' % words(4))
        out.append(para("lead"))
        for p in range(10):
            out.append(para("note" if rnd(9) == 0 else None, REALISTIC and p in (2, 7)))
            if rnd(12) == 0:
                out.append('<div class="aside">%s</div>' % words(20))
        kind = "ol" if s % 2 else 'ul class="tight"'
        out.append("<%s>%s</%s>" % (kind, "".join(
            "<li>%s <em>%s</em></li>" % (words(6), words(2)) for _ in range(5)),
            kind.split()[0]))
        if s % 2 == 0:
            rows = ["<tr><th>%s</th><th>%s</th><th>%s</th></tr>" % (
                words(1), words(1), words(1))]
            for r in range(4):
                rows.append("<tr>%s</tr>" % "".join(
                    "<td>%s</td>" % words(2) for _ in range(3)))
            out.append('<table class="data"><tbody>%s</tbody></table>' % "".join(rows))
        else:
            out.append("<blockquote><p>%s</p></blockquote>" % words(30))
            caption = words(8)
            out.append('<figure aria-label="%s"><figcaption>%s</figcaption></figure>' % (caption, caption))
        out.append("</section>")
    out.append("</article>")
out.append('<p id="colophon">%s</p></body></html>' % words(20))
if REALISTIC:
    out.insert(4, '<nav><h2>Contents</h2><ol>' + "\n".join(toc) + '</ol></nav>')
sys.stdout.write("\n".join(out))
