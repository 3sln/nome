#!/usr/bin/env python3
"""filterset.py DIR [N=40]: N filter-heavy documents (D1401's filters40 shape).
Each has an inline SVG with a feImage graph (an element and a data: image),
a pattern fill under hueRotate+blur, a FillPaint gradient blur, a drop
shadow through offset/composite/morphology/blend, and a stroked path under
the hueRotate+blur graph."""
import base64, struct, sys, zlib
from pathlib import Path


def png(w, h, seed):
    rows = b''
    for y in range(h):
        rows += b'\0'
        for x in range(w):
            rows += bytes([(x * 7 + y * 3 + seed * 11) & 255, (x * y + seed) & 255, (y * 5 + seed * 3) & 255])

    def chunk(t, d):
        c = t + d
        return struct.pack('>I', len(d)) + c + struct.pack('>I', zlib.crc32(c) & 0xffffffff)
    return (b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', struct.pack('>IIBBBBB', w, h, 8, 2, 0, 0, 0))
            + chunk(b'IDAT', zlib.compress(rows)) + chunk(b'IEND', b''))


def doc(i):
    img = base64.b64encode(png(16, 16, i)).decode()
    h = (i * 37) % 360
    s = 1 + (i % 4)
    return f'''<!doctype html><html><head><meta charset="utf-8"><title>filters {i}</title>
<style>body{{font-family:sans-serif;margin:1cm}} svg{{display:block;margin:4pt 0}}</style></head><body>
<h1>Filter sheet {i}</h1>
<svg width="360" height="240" viewBox="0 0 360 240" xmlns="http://www.w3.org/2000/svg">
<defs>
<rect id="r{i}" width="30" height="30" rx="6" fill="#c33"/>
<filter id="img{i}" x="0" y="0" width="1" height="1">
 <feImage href="#r{i}" x="10" y="10" result="a"/>
 <feImage href="data:image/png;base64,{img}" x="40" y="20" width="60" height="60" result="b"/>
 <feMerge><feMergeNode in="a"/><feMergeNode in="b"/><feMergeNode in="SourceGraphic"/></feMerge>
</filter>
<pattern id="p{i}" width="12" height="12" patternUnits="userSpaceOnUse">
 <rect width="6" height="6" fill="#36c"/><circle cx="9" cy="9" r="3" fill="#fc3"/>
</pattern>
<filter id="hb{i}"><feColorMatrix type="hueRotate" values="{h}"/><feGaussianBlur stdDeviation="{s}"/></filter>
<linearGradient id="g{i}"><stop offset="0" stop-color="#0a8"/><stop offset="1" stop-color="#a08"/></linearGradient>
<filter id="fp{i}" x="-10%" y="-10%" width="120%" height="120%">
 <feFlood flood-color="#eee" result="bg"/>
 <feGaussianBlur in="SourceAlpha" stdDeviation="{s + 1}" result="sh"/>
 <feOffset in="sh" dx="3" dy="4" result="o"/>
 <feComposite in="SourceGraphic" in2="o" operator="over" result="c"/>
 <feMorphology in="c" operator="dilate" radius="1" result="m"/>
 <feBlend in="m" in2="bg" mode="multiply"/>
</filter>
<filter id="paint{i}"><feGaussianBlur in="FillPaint" stdDeviation="2"/></filter>
</defs>
<rect x="0" y="0" width="120" height="110" fill="#fafafa" filter="url(#img{i})"/>
<rect x="130" y="10" width="100" height="90" fill="url(#p{i})" filter="url(#hb{i})"/>
<ellipse cx="300" cy="55" rx="50" ry="40" fill="url(#g{i})" filter="url(#paint{i})"/>
<g filter="url(#fp{i})"><circle cx="60" cy="170" r="40" fill="#39f"/><text x="110" y="180" font-size="24">shadow {i}</text></g>
<path d="M200 130 l60 20 l-20 60 z" fill="url(#g{i})" stroke="#333" stroke-width="3" filter="url(#hb{i})"/>
</svg>
<p>Paragraph text after the drawing, number {i}.</p>
</body></html>
'''


out = Path(sys.argv[1])
(out / 'fonts').mkdir(parents=True, exist_ok=True)
n = int(sys.argv[2]) if len(sys.argv) > 2 else 40
for i in range(n):
    (out / f'doc{i}.html').write_text(doc(i))
