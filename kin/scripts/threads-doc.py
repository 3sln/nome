#!/usr/bin/env python3
"""PP0 (D1472): a page with six small PNGs as data URLs, whose image decodes
are a render's independent units -- the document `bb driver`'s stress stage
and `bb capi`'s executor programs render serially and on several threads.

`--pages N` (PP1, D1479) answers N short pages instead, each its own content
stream: more than one 64-page window, so the page-deflate jobs run as many
units.

`--text N` (PP4, D1496) answers N paragraphs of mixed inline content --
links, decorations, painted inline boxes, first lines -- among inline-blocks,
floats, a line-clamp run and math, so the text pass's paragraph jobs run as
many units beside what they must leave to the walk."""
import base64,struct,zlib,sys
def png(w,h,seed):
    raw=b"".join(b"\0"+bytes((seed*37+x*11+y*7+c)%256 for x in range(w) for c in range(3)) for y in range(h))
    def chunk(t,d):return struct.pack(">I",len(d))+t+d+struct.pack(">I",zlib.crc32(t+d))
    return b"\x89PNG\r\n\x1a\n"+chunk(b"IHDR",struct.pack(">IIBBBBB",w,h,8,2,0,0,0))+chunk(b"IDAT",zlib.compress(raw))+chunk(b"IEND",b"")
if len(sys.argv)>2 and sys.argv[1]=="--pages":
    n=int(sys.argv[2])
    sys.stdout.write("<!doctype html><html lang=en><title>Pages</title><style>@page{size:200px 120px;margin:10px}body{margin:0}section{break-before:page}</style>"+"".join("<section>page %d %s</section>"%(i,"words "*(i%9)) for i in range(n))+"</html>")
    sys.exit(0)
if len(sys.argv)>2 and sys.argv[1]=="--text":
    n=int(sys.argv[2]); parts=[]
    for i in range(n):
        k=i%11
        if k==0: parts.append("<div class=aside>Aside %d with a few words to wrap around.</div>"%i)
        elif k==3: parts.append("<p>Holder %d <span style=\"display:inline-block;width:70px\">inner block %d</span> after it.</p>"%(i,i))
        elif k==7: parts.append("<div class=clamp><p>Clamped %d %s</p><p>second %s</p></div>"%(i,"text "*12,"line "*9))
        elif k==9: parts.append("<p><math><mi>x</mi><mo>+</mo><mn>%d</mn></math> and words</p>"%i)
        else: parts.append("<p>Paragraph %d: <a href=\"https://example.org/%d\">a link</a>, <em>emphasis</em>, <span class=u>underlined</span> %s.</p>"%(i,i,"filler words go here "*(1+i%5)))
    sys.stdout.write("<!doctype html><html lang=en><title>Text</title><style>@page{size:300px 260px;margin:10px}body{margin:0}p::first-line{font-weight:bold}.aside{float:right;width:40%;margin:2px}.u{text-decoration:underline}em{background:#eef}.clamp{display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:3;overflow:hidden}</style>"+"".join(parts)+"</html>")
    sys.exit(0)
imgs="".join("<img src=\"data:image/png;base64,%s\">"%base64.b64encode(png(3+i,2+i,i)).decode() for i in range(6))
sys.stdout.write("<!doctype html><html lang=en><title>Threads</title><style>@page{size:200px 160px;margin:0}body{margin:0}img{width:20px}</style><p>"+imgs+"</p></html>")
