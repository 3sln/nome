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
many units beside what they must leave to the walk.

`--facts N` (PP5, D1501) answers N mixed blocks -- grid containers with
named lines and areas, flex containers with anonymous items, floats, tables,
multicol with spanners, absolute and vertical boxes, percentages and an
image -- past 2,048 boxes, so the layout-facts jobs run as several units and
the join makes the grid items' rows again in box order."""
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
if len(sys.argv)>2 and sys.argv[1]=="--facts":
    n=int(sys.argv[2]); parts=[]
    gif="data:image/gif;base64,R0lGODlhAQABAIAAAP///wAAACH5BAEAAAAALAAAAAABAAEAAAICRAEAOw=="
    for i in range(n):
        k=i%7
        if k==0: parts.append("<div class=g><div class=a>head %d</div><div class=b>side</div><div style=\"grid-column: c%d / span 2\">named %d</div></div>"%(i,i%3,i))
        elif k==1: parts.append("<div class=f>loose text %d<span>item</span> more loose text</div>"%i)
        elif k==2: parts.append("<p><span class=fl>float %d</span>Paragraph with <em>words</em> and <b>more</b>.</p>"%i)
        elif k==3: parts.append("<table><tr><td>cell %d</td><td style=\"width:30%%\">pct</td></tr></table>"%i)
        elif k==4: parts.append("<div class=mc><p>column text %d</p><h3 class=sp>spanner</h3><p>after</p></div>"%i)
        elif k==5: parts.append("<div class=rel><span class=abs>abs %d</span><p class=v>vertical %d</p></div>"%(i,i))
        else: parts.append("<p style=\"margin: 1em 5%%; padding: 2px; min-height: 10%%\">sized %d <img src=\"%s\" width=10 height=5></p>"%(i,gif))
    sys.stdout.write("<!doctype html><html lang=en><title>Facts</title><style>@page{size:400px 500px;margin:10px}body{margin:0}"
        ".g{display:grid;grid-template-columns:[c0] 1fr [c1] 1fr [c2] 1fr [c3];grid-template-areas:\"h h s\"}.a{grid-area:h}.b{grid-row-start:1;grid-column-end:c3}"
        ".f{display:flex;flex-wrap:wrap}.fl{float:left;width:50px}.mc{columns:2}.sp{column-span:all}"
        ".rel{position:relative}.abs{position:absolute;right:0}.v{writing-mode:vertical-rl;height:60px}</style>"+"".join(parts)+"</html>")
    sys.exit(0)
imgs="".join("<img src=\"data:image/png;base64,%s\">"%base64.b64encode(png(3+i,2+i,i)).decode() for i in range(6))
sys.stdout.write("<!doctype html><html lang=en><title>Threads</title><style>@page{size:200px 160px;margin:0}body{margin:0}img{width:20px}</style><p>"+imgs+"</p></html>")
