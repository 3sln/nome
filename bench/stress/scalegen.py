#!/usr/bin/env python3
"""bench/stress/scalegen.py -- one feature taken to scale, per kind (B21 ST17, D1650).

Each kind writes a deterministic HTML document whose work should grow
linearly in its size argument `--n` (the "unit" named below). `scale.py`
renders each kind at N, 2N, 4N and 8N and reports the growth exponents; this
script only writes documents.

    scalegen.py --kind K --n N [--seed S] [-o out.html]
    scalegen.py --list            # kinds, units, default N, job settings

Same arguments, same bytes (one seeded PRNG, no clock; images and fonts are
generated or read from test/fonts and inlined as data: URLs, so every host
renders the file alone, with no resolver). The kinds (ST17 (b)):

  paragraph     ONE <p> of n words (line breaking, bidi-free Latin)
  footnotes     a book with n footnotes (`float: footnote`), ~3 a page
  toc           a contents list of n entries, each `target-counter(attr(href url), page)`
                with a leader, before n short sections (projection rounds x references)
  headings      n nested headings h1-h4 (bookmarks, outline) with PDF/UA on (tagged structure)
  running       n table rows, each one setting `string-set` and a `position: running()` element
  breaks        n sections, each `break-before: page`, alternating three named pages
  multicol      n paragraphs in one 3-column multicol, a `column-span: all` head every 12
  floats        n floats left/right with `shape-outside` (circle, ellipse, polygon, inset)
  grid          one grid of n auto-placed items (6 columns, some spanning 2)
  widetable     a 200-row table of n columns (auto layout, 6pt text; ST17's 500 columns at 8N=512)
  deep          100 copies of a nest n levels deep (ol/li, blockquote, div, inline spans); n <= ~240
                (rendered with tree-depth 256): the work is 100 x n boxes, each at depth up to n
  selectors     a fixed ~60-page document and n rules (class, attribute, :nth-child, :nth-of-type,
                :has, :not, descendant/child combinators)
  img-reused    n <img> of ONE 24x24 PNG (the same data: URL each time)
  img-distinct  n distinct generated images, alternating 24x24 PNG and 32x32 baseline JPEG
  svg           n inline <svg> (a few shapes each) and n `<use>` of a 20-symbol sprite sheet
  svg-shapes    n inline <svg> of one rectangle each, each its own fill (n distinct pictures;
                D1671: picture variants, `si-variants-budget`)
  fonts         n paragraphs mixing Latin, Greek, Cyrillic, Hebrew, Arabic, Devanagari, Bengali,
                Tamil and Thai, 7 @font-face files (test/fonts) behind fallback chains
  links         n paragraphs, each with internal links (`#id`) to targets everywhere,
                an external link, and a `target-counter` cross-reference
  positioned    n absolutely positioned boxes in `position: relative` sections and 12 fixed boxes
  pdfa          a mixed book (headings, lists, tables, images, links) of n sections, PDF/A-2a
"""
import argparse
import base64
import random
import struct
import sys
import zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]

WORDS = ('the of and to in that is was he for it with as his on be at by had are but from or have an they which '
         'one you were her all she there would their we him been has when who will more no if out so said what '
         'up its about into than them can only other new some could time these two may then do first any my now '
         'such like our over man me even most made after also did many before must through back years where much '
         'your way well down should because each just those people how too little state good very make world '
         'still own see men work long get here between both life being under never day same another know while '
         'last might us great old year off come since against go came right used take three ledger account '
         'balance quarter forecast budget variance revenue expense margin capital reserve liability asset accrual '
         'deferral audit statement entity holding subsidiary dividend interest principal provision impairment '
         'goodwill amortisation depreciation payable receivable paragraph hyphenation justification').split()


def words(rng, n):
    return ' '.join(rng.choice(WORDS) for _ in range(n))


def sentence(rng, lo=8, hi=20):
    return words(rng, rng.randint(lo, hi)).capitalize() + '.'


def para_text(rng, lo=3, hi=6):
    return ' '.join(sentence(rng) for _ in range(rng.randint(lo, hi)))


def doc(css, body, title='scale', lang='en'):
    return (f'<!DOCTYPE html>\n<html lang="{lang}"><head><meta charset="utf-8"><title>{title}</title>\n'
            f'<style>{css}</style></head>\n<body>\n{body}\n</body></html>\n')


BASE_CSS = """@page { size: A4; margin: 20mm 18mm;
  @bottom-center { content: counter(page) " / " counter(pages); font-size: 8pt; } }
body { font: 10pt/1.4 serif; margin: 0; }
"""

# ---------------------------------------------------------------------------
# images, generated (no PIL): PNG through zlib, JPEG through a DC-only
# baseline encoder (each 8x8 block flat; standard DC luminance table, a
# one-code AC table holding EOB).


def png(w, h, seed):
    rng = random.Random(seed)
    c0 = [rng.randrange(256) for _ in range(3)]
    c1 = [rng.randrange(256) for _ in range(3)]
    raw = bytearray()
    for y in range(h):
        raw.append(0)
        for x in range(w):
            c = c0 if ((x // 6) + (y // 6)) % 2 else c1
            raw += bytes(c)

    def chunk(t, d):
        return struct.pack('>I', len(d)) + t + d + struct.pack('>I', zlib.crc32(t + d) & 0xffffffff)
    return (b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', struct.pack('>IIBBBBB', w, h, 8, 2, 0, 0, 0))
            + chunk(b'IDAT', zlib.compress(bytes(raw), 9)) + chunk(b'IEND', b''))


DC_BITS = [0, 1, 5, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0]


def _dc_codes():
    codes, code, k = {}, 0, 0
    for length, count in enumerate(DC_BITS, 1):
        for _ in range(count):
            codes[k] = (code, length)
            code += 1
            k += 1
        code <<= 1
    return codes


DC_CODES = _dc_codes()


def jpeg(w, h, seed):
    """A grayscale baseline JPEG, w and h multiples of 8, each block one flat value."""
    rng = random.Random(seed)
    out = bytearray(b'\xff\xd8')
    out += b'\xff\xe0' + struct.pack('>H', 16) + b'JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00'
    out += b'\xff\xdb' + struct.pack('>H', 67) + b'\x00' + bytes([1] * 64)
    out += b'\xff\xc0' + struct.pack('>HBHHB', 11, 8, h, w, 1) + b'\x01\x11\x00'
    out += b'\xff\xc4' + struct.pack('>H', 3 + 16 + 12) + b'\x00' + bytes(DC_BITS) + bytes(range(12))
    out += b'\xff\xc4' + struct.pack('>H', 3 + 16 + 1) + b'\x10' + bytes([1] + [0] * 15) + b'\x00'
    out += b'\xff\xda' + struct.pack('>HB', 8, 1) + b'\x01\x00' + b'\x00\x3f\x00'
    bits, nbits, data, prev = 0, 0, bytearray(), 0

    def put(v, n):
        nonlocal bits, nbits
        bits = (bits << n) | (v & ((1 << n) - 1))
        nbits += n
        while nbits >= 8:
            b = (bits >> (nbits - 8)) & 0xff
            data.append(b)
            if b == 0xff:
                data.append(0)
            nbits -= 8
        bits &= (1 << nbits) - 1
    for _ in range((w // 8) * (h // 8)):
        dc = 8 * (rng.randrange(256) - 128)
        diff, prev = dc - prev, dc
        cat = abs(diff).bit_length()
        code, length = DC_CODES[cat]
        put(code, length)
        if cat:
            put(diff if diff > 0 else diff + (1 << cat) - 1, cat)
        put(0, 1)  # EOB
    if nbits:
        put((1 << (8 - nbits)) - 1, 8 - nbits)
    out += data + b'\xff\xd9'
    return bytes(out)


def data_url(mime, b):
    return f'data:{mime};base64,' + base64.b64encode(b).decode()


# ---------------------------------------------------------------------------
# kinds: name -> (function(n, rng) -> html, unit, default N, settings, limits)

def k_paragraph(n, rng):
    css = BASE_CSS + 'p { text-align: justify; hyphens: manual; }\n'
    return doc(css, '<p>' + ' '.join(sentence(rng) for _ in range(n // 14 + 1)) + '</p>')


def k_footnotes(n, rng):
    css = BASE_CSS + """.fn { float: footnote; font-size: 8pt; }
::footnote-call { content: counter(footnote); vertical-align: super; font-size: 7pt; }
::footnote-marker { content: counter(footnote) ". "; }
@page { @footnote { border-top: 0.5pt solid #888; } }
h2 { font-size: 13pt; break-before: auto; }
"""
    out = []
    for i in range(n):
        if i % 40 == 0:
            out.append(f'<h2>Chapter {i // 40 + 1}</h2>')
        out.append(f'<p>{sentence(rng)} {sentence(rng)}<span class="fn">{sentence(rng, 6, 18)}</span> {sentence(rng)}</p>')
    return doc(css, '\n'.join(out))


def k_toc(n, rng):
    css = BASE_CSS + """nav ol { list-style: none; padding: 0; }
nav a { text-decoration: none; color: black; }
nav a::after { content: leader('.') target-counter(attr(href url), page); }
section h2 { font-size: 11pt; margin: 6pt 0 2pt; }
nav { break-after: page; }
"""
    toc = ['<nav><h1>Contents</h1><ol>']
    secs = []
    for i in range(n):
        t = words(rng, 3).capitalize()
        toc.append(f'<li><a href="#s{i}">{i + 1}. {t}</a></li>')
        secs.append(f'<section id="s{i}"><h2>{i + 1}. {t}</h2><p>{para_text(rng, 1, 3)}</p></section>')
    toc.append('</ol></nav>')
    return doc(css, '\n'.join(toc + secs))


def k_headings(n, rng):
    css = BASE_CSS + """h1 { font-size: 16pt; } h2 { font-size: 14pt; } h3 { font-size: 12pt; } h4 { font-size: 11pt; }
h1, h2, h3, h4 { margin: 6pt 0 2pt; }
"""
    out, lv = [], 1
    for i in range(n):
        lv = 1 if i % 50 == 0 else max(2, min(4, lv + rng.choice((-1, 0, 1))))
        out.append(f'<h{lv} id="h{i}">{i + 1} {words(rng, 4).capitalize()}</h{lv}><p>{sentence(rng)}</p>')
    return doc(css, '\n'.join(out), title='Headings at scale')


def k_running(n, rng):
    css = BASE_CSS + """@page { @top-left { content: element(rowhead); font-size: 8pt; }
  @top-right { content: string(acct, first) " - " string(acct, last); font-size: 8pt; }
  @bottom-left { content: string(acct, start); font-size: 8pt; } }
table { border-collapse: collapse; width: 100%; font-size: 9pt; }
td { border-bottom: 0.5pt solid #ccc; padding: 1pt 3pt; }
td.a { string-set: acct content(); }
.rh { position: running(rowhead); }
"""
    rows = []
    for i in range(n):
        rows.append(f'<tr><td class="a">{1000 + i:06d}</td><td>{words(rng, 5)}<span class="rh">Row {i}: '
                    f'{words(rng, 2)}</span></td><td>{rng.randint(-99999, 99999):,}</td></tr>')
    return doc(css, '<table><tbody>' + '\n'.join(rows) + '</tbody></table>')


def k_breaks(n, rng):
    css = BASE_CSS + """@page wide { size: A4 landscape; margin: 15mm; @top-center { content: "wide"; } }
@page narrow { size: A5; margin: 12mm; @top-center { content: "narrow"; } }
@page plain { margin: 25mm; }
section { break-before: page; }
.w { page: wide; } .n { page: narrow; } .p { page: plain; }
"""
    cls = ('w', 'n', 'p')
    out = [f'<section class="{cls[i % 3]}"><h2>Part {i + 1}</h2><p>{para_text(rng, 1, 2)}</p></section>' for i in range(n)]
    return doc(css, '\n'.join(out))


def k_multicol(n, rng):
    css = BASE_CSS + """.mc { columns: 3; column-gap: 6mm; column-rule: 0.5pt solid #aaa; column-fill: balance; }
.mc h2 { column-span: all; font-size: 12pt; margin: 6pt 0; }
"""
    out = ['<div class="mc">']
    for i in range(n):
        if i % 12 == 0:
            out.append(f'<h2>Span {i // 12 + 1}</h2>')
        out.append(f'<p>{para_text(rng, 1, 3)}</p>')
    out.append('</div>')
    return doc(css, '\n'.join(out))


def k_floats(n, rng):
    css = BASE_CSS + """.f { width: 28mm; height: 22mm; margin: 2mm; background: #dde; }
.l { float: left; } .r { float: right; }
.c { shape-outside: circle(50%); border-radius: 50%; }
.e { shape-outside: ellipse(45% 40%); }
.p { shape-outside: polygon(0 0, 100% 0, 50% 100%); }
.i { shape-outside: inset(10% 5% 10% 5% round 4mm); }
"""
    shapes = ('c', 'e', 'p', 'i')
    out = []
    for i in range(n):
        side = 'l' if i % 2 == 0 else 'r'
        out.append(f'<div class="f {side} {shapes[i % 4]}"></div><p>{para_text(rng, 1, 2)}</p>')
    return doc(css, '\n'.join(out))


def k_grid(n, rng):
    css = BASE_CSS + """.g { display: grid; grid-template-columns: repeat(6, 1fr); gap: 2mm; grid-auto-flow: row dense; }
.g div { border: 0.5pt solid #999; padding: 1mm; font-size: 8pt; }
.g .s { grid-column: span 2; }
"""
    span = ' class="s"'
    items = [f'<div{span if rng.random() < 0.15 else ""}>{i} {words(rng, rng.randint(2, 8))}</div>' for i in range(n)]
    return doc(css, '<div class="g">' + '\n'.join(items) + '</div>')


def k_widetable(n, rng):
    css = BASE_CSS.replace('size: A4;', 'size: 1200mm 600mm;') + """table { border-collapse: collapse; font-size: 6pt; }
td, th { border: 0.25pt solid #aaa; padding: 0.5pt; }
"""
    head = '<thead><tr>' + ''.join(f'<th>C{j}</th>' for j in range(n)) + '</tr></thead>'
    rows = ['<tr>' + ''.join(f'<td>{rng.randint(0, 9999)}</td>' for _ in range(n)) + '</tr>' for _ in range(200)]
    return doc(css, '<table>' + head + '<tbody>' + '\n'.join(rows) + '</tbody></table>')


def k_deep(n, rng):
    css = BASE_CSS + """blockquote { margin: 0 0 0 2pt; border-left: 0.5pt solid #ccc; padding-left: 1pt; }
ol { margin: 0; padding-left: 3pt; } div.d { margin-left: 1pt; } span.s { font-style: italic; }
p { margin: 0; font-size: 7pt; }
"""
    # body + html are two levels; every opened element is one level
    def nest(depth):
        opens, closes, d = [], [], 0
        tags = (('<ol><li>', '</li></ol>', 2), ('<blockquote>', '</blockquote>', 1), ('<div class="d">', '</div>', 1))
        k = 0
        while d < depth:
            o, c, cost = tags[k % 3]
            if d + cost > depth:
                o, c, cost = tags[1]
            opens.append(o + f'<p>{d}: {words(rng, 3)}</p>')
            closes.append(c)
            d += cost
            k += 1
        inner = '<p>' + '<span class="s">' * 6 + words(rng, 4) + '</span>' * 6 + '</p>'
        return ''.join(opens) + inner + ''.join(reversed(closes))
    return doc(css, '\n'.join(nest(n) for _ in range(100)))


def k_selectors(n, rng):
    rules = []
    for i in range(n):
        k = i % 8
        c = rng.randrange(400)
        col = f'#{rng.randrange(0x1000000):06x}'
        if k == 0:
            rules.append(f'.c{c} {{ color: {col}; }}')
        elif k == 1:
            rules.append(f'[data-k="{c}"] {{ background: {col}; }}')
        elif k == 2:
            rules.append(f'section > p:nth-child({rng.randint(1, 9)}n+{rng.randint(0, 8)}) .c{c} {{ letter-spacing: 0.{rng.randint(1, 9)}pt; }}')
        elif k == 3:
            rules.append(f'div:has(> .c{c}) {{ border-left: 0.5pt solid {col}; }}')
        elif k == 4:
            rules.append(f'li:nth-of-type({rng.randint(2, 7)}n) span.c{c} {{ text-decoration: underline; }}')
        elif k == 5:
            rules.append(f'article section:not(.x{c}) em.c{c} {{ font-weight: bold; }}')
        elif k == 6:
            rules.append(f'[data-k^="{c}"][title] {{ word-spacing: 0.{rng.randint(1, 9)}pt; }}')
        else:
            rules.append(f'section:nth-child({rng.randint(1, 30)}) h2 ~ p .c{c} {{ color: {col}; }}')
    rng2 = random.Random(7)  # the document is the same at every n
    body = ['<article>']
    for s in range(60):
        body.append(f'<section class="x{s}"><h2>Section {s}</h2>')
        for p in range(8):
            spans = ' '.join(f'<span class="c{rng2.randrange(400)}" data-k="{rng2.randrange(400)}" title="t">{words(rng2, 3)}</span> '
                             f'<em class="c{rng2.randrange(400)}">{words(rng2, 2)}</em>' for _ in range(4))
            body.append(f'<p>{spans} {words(rng2, 12)}</p>')
        body.append('<div><ul>' + ''.join(f'<li><span class="c{rng2.randrange(400)}">{words(rng2, 4)}</span></li>'
                                          for _ in range(8)) + '</ul></div></section>')
    body.append('</article>')
    return doc(BASE_CSS + '\n'.join(rules) + '\n', '\n'.join(body))


def k_img_reused(n, rng):
    u = data_url('image/png', png(24, 24, 1))
    css = BASE_CSS + 'img { width: 8mm; height: 8mm; margin: 0.5mm; }\n'
    out = []
    for i in range(0, n, 20):
        out.append('<p>' + ' '.join(f'<img src="{u}" alt="i{j}">' for j in range(i, min(n, i + 20))) + f' {words(rng, 6)}</p>')
    return doc(css, '\n'.join(out))


def k_img_distinct(n, rng):
    css = BASE_CSS + 'img { width: 8mm; height: 8mm; margin: 0.5mm; }\n'
    out = []
    for i in range(0, n, 20):
        imgs = []
        for j in range(i, min(n, i + 20)):
            u = data_url('image/png', png(24, 24, 1000 + j)) if j % 2 == 0 else data_url('image/jpeg', jpeg(32, 32, 1000 + j))
            imgs.append(f'<img src="{u}" alt="i{j}">')
        out.append('<p>' + ' '.join(imgs) + f' {words(rng, 6)}</p>')
    return doc(css, '\n'.join(out))


def k_svg(n, rng):
    css = BASE_CSS + 'svg.i { width: 9mm; height: 9mm; margin: 0.5mm; } .sprite { display: none; }\n'
    sym = ['<svg class="sprite" xmlns="http://www.w3.org/2000/svg">']
    for s in range(20):
        sym.append(f'<symbol id="ic{s}" viewBox="0 0 24 24"><circle cx="12" cy="12" r="{4 + s % 8}" fill="#{rng.randrange(0x1000000):06x}"/>'
                   f'<path d="M2 {s} L22 {24 - s} L12 22 Z" fill="none" stroke="#333"/></symbol>')
    sym.append('</svg>')
    out = sym
    for i in range(0, n, 20):
        row = []
        for j in range(i, min(n, i + 20)):
            row.append(f'<svg class="i" viewBox="0 0 24 24"><rect x="2" y="2" width="20" height="{4 + j % 16}" rx="3" '
                       f'fill="#{rng.randrange(0x1000000):06x}"/><polyline points="0,24 8,{j % 24} 16,12 24,0" fill="none" stroke="black"/>'
                       f'<text x="2" y="20" font-size="6">{j}</text></svg>'
                       f'<svg class="i" viewBox="0 0 24 24"><use href="#ic{j % 20}"/></svg>')
        out.append('<p>' + ''.join(row) + f' {words(rng, 5)}</p>')
    return doc(css, '\n'.join(out))


def k_svg_shapes(n, rng):
    css = BASE_CSS + 'svg { width: 6mm; height: 6mm; margin: 0.5mm; }\n'
    out = []
    for i in range(0, n, 20):
        row = [f'<svg viewBox="0 0 4 4"><rect width="4" height="{1 + j % 3}" fill="#{(j * 7919) % 0x1000000:06x}"/></svg>'
               for j in range(i, min(n, i + 20))]
        out.append('<p>' + ''.join(row) + f' {words(rng, 4)}</p>')
    return doc(css, '\n'.join(out))


FONT_FILES = [('Inter', 'InterVariable.ttf'), ('NArabic', 'NotoSansArabicSubset.ttf'),
              ('NDeva', 'NotoSansDevanagari-Regular.ttf'), ('NBeng', 'NotoSansBengali-Regular.ttf'),
              ('NTamil', 'NotoSansTamil-Regular.ttf'), ('NThai', 'NotoSansThaiSubset.ttf'),
              ('NCJK', 'NotoSansCJKjpVertical.otf')]
SCRIPT_TEXT = [
    ('en', 'Quarterly results improved across every region'),
    ('el', 'Τα τριμηνιαία αποτελέσματα βελτιώθηκαν'),
    ('ru', 'Квартальные результаты улучшились во всех регионах'),
    ('he', 'התוצאות הרבעוניות השתפרו בכל האזורים'),
    ('ar', 'تحسنت النتائج الفصلية في جميع المناطق'),
    ('hi', 'सभी क्षेत्रों में तिमाही परिणामों में सुधार हुआ'),
    ('bn', 'সব অঞ্চলে ত্রৈমাসিক ফলাফল উন্নত হয়েছে'),
    ('ta', 'அனைத்து பகுதிகளிலும் காலாண்டு முடிவுகள் மேம்பட்டன'),
    ('th', 'ผลประกอบการรายไตรมาสดีขึ้นในทุกภูมิภาค'),
    ('ja', '四半期の業績は全地域で改善した'),
]


def k_fonts(n, rng):
    faces = ''.join(f'@font-face {{ font-family: "{fam}"; src: url({data_url("font/ttf", (ROOT / "test/fonts" / f).read_bytes())}); }}\n'
                    for fam, f in FONT_FILES)
    chains = ['"Inter", "NArabic", "NDeva", sans-serif', 'serif', '"NBeng", "NTamil", "Inter", serif',
              'monospace', '"NThai", "NCJK", "Inter", sans-serif', '"NArabic", serif', '"Inter", sans-serif']
    css = faces + BASE_CSS + ''.join(f'.f{i} {{ font-family: {c}; }}\n' for i, c in enumerate(chains)) + \
        '.v1 { font-variation-settings: "wght" 650; } .t { font-feature-settings: "tnum"; } .b { font-weight: bold; } .it { font-style: italic; }\n'
    out = []
    mods = ('', 'v1', 't', 'b', 'it')
    for i in range(n):
        parts = []
        for _ in range(6):
            lang, txt = rng.choice(SCRIPT_TEXT)
            parts.append(f'<span lang="{lang}" class="f{rng.randrange(len(chains))} {rng.choice(mods)}">{txt}</span>')
        parts.append(f'{rng.randint(0, 99999):,}')
        out.append(f'<p class="f{i % len(chains)}">' + ' '.join(parts) + '</p>')
    return doc(css, '\n'.join(out))


def k_links(n, rng):
    css = BASE_CSS + """a.x::after { content: " (p. " target-counter(attr(href url), page) ")"; }
a { color: #036; }
"""
    out = []
    for i in range(n):
        refs = ' '.join(f'<a href="#p{rng.randrange(n)}">see {rng.randrange(n)}</a>' for _ in range(3))
        out.append(f'<p id="p{i}">{sentence(rng)} {refs} <a class="x" href="#p{rng.randrange(n)}">ref</a> '
                   f'<a href="https://example.com/doc/{i}">ext {i}</a> {sentence(rng)}</p>')
    return doc(css, '\n'.join(out))


def k_positioned(n, rng):
    css = BASE_CSS + """.rel { position: relative; }
.abs { position: absolute; width: 20mm; font-size: 6pt; background: #eef; border: 0.25pt solid #99c; }
.fx { position: fixed; width: 12mm; font-size: 5pt; background: #ffe; }
"""
    out = [f'<div class="fx" style="top: {i * 20}mm; right: -15mm">F{i}</div>' for i in range(12)]
    for i in range(0, n, 6):
        out.append('<div class="rel">')
        for j in range(i, min(n, i + 6)):
            out.append(f'<div class="abs" style="top: {rng.randint(0, 30)}mm; left: {rng.randint(0, 150)}mm">A{j}</div>')
        out.append(f'<p>{para_text(rng, 2, 3)}</p></div>')
    return doc(css, '\n'.join(out))


def k_pdfa(n, rng):
    u = data_url('image/png', png(24, 24, 3))
    css = BASE_CSS + """table { border-collapse: collapse; } td, th { border: 0.5pt solid #999; padding: 1pt 3pt; }
img { width: 10mm; height: 10mm; }
"""
    out = []
    for i in range(n):
        out.append(f'<section><h2 id="s{i}">Section {i + 1}</h2><p>{para_text(rng, 2, 3)} <a href="#s{rng.randrange(n)}">link</a></p>'
                   f'<ul>' + ''.join(f'<li>{words(rng, 6)}</li>' for _ in range(3)) + '</ul>'
                   f'<table><caption>Table {i + 1}</caption><thead><tr><th scope="col">Item</th><th scope="col">Value</th></tr></thead>'
                   f'<tbody>' + ''.join(f'<tr><td>{words(rng, 2)}</td><td>{rng.randint(0, 9999)}</td></tr>' for _ in range(4)) +
                   f'</tbody></table><p><img src="{u}" alt="figure {i}"> {sentence(rng)}</p></section>')
    return doc(css, '\n'.join(out), title='PDF/A at scale')


# kind: (fn, unit, default N, settings, limits)
KINDS = {
    'paragraph': (k_paragraph, 'words', 25000, {}, {}),
    'footnotes': (k_footnotes, 'footnotes', 2000, {}, {}),
    'toc': (k_toc, 'entries', 1000, {}, {}),
    'headings': (k_headings, 'headings', 1000, {'pdf-ua': 'yes'}, {}),
    'running': (k_running, 'rows', 8000, {}, {}),
    'breaks': (k_breaks, 'sections', 500, {}, {}),
    'multicol': (k_multicol, 'paragraphs', 2000, {}, {}),
    'floats': (k_floats, 'floats', 500, {}, {}),
    'grid': (k_grid, 'items', 6000, {}, {}),
    'widetable': (k_widetable, 'columns', 64, {}, {}),
    'deep': (k_deep, 'levels', 15, {}, {'tree-depth': '256'}),
    'selectors': (k_selectors, 'rules', 1250, {}, {}),
    'img-reused': (k_img_reused, 'images', 8000, {}, {}),
    'img-distinct': (k_img_distinct, 'images', 2000, {}, {}),
    'svg': (k_svg, 'svg pairs', 250, {}, {}),
    'svg-shapes': (k_svg_shapes, 'svgs', 1000, {}, {}),
    'fonts': (k_fonts, 'paragraphs', 300, {}, {}),
    'links': (k_links, 'paragraphs', 2000, {}, {}),
    'positioned': (k_positioned, 'abs boxes', 4000, {}, {}),
    'pdfa': (k_pdfa, 'sections', 400, {'conformance': 'PDF/A-2a'}, {}),
}


def generate(kind, n, seed=1):
    return KINDS[kind][0](n, random.Random(f'{kind}:{seed}'))


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('--kind', choices=sorted(KINDS))
    ap.add_argument('--n', type=int)
    ap.add_argument('--seed', type=int, default=1)
    ap.add_argument('-o', '--output')
    ap.add_argument('--list', action='store_true')
    a = ap.parse_args()
    if a.list or not a.kind:
        for k, (_, unit, n0, st, lim) in KINDS.items():
            print(f'{k:13} N={n0:<6} unit={unit:11} settings={st} limits={lim}')
        return
    html = generate(a.kind, a.n or KINDS[a.kind][2], a.seed)
    if a.output:
        Path(a.output).write_text(html)
    else:
        sys.stdout.write(html)


if __name__ == '__main__':
    main()
