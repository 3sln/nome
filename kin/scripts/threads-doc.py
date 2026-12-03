#!/usr/bin/env python3
"""PP0 (D1472): a page with six small PNGs as data URLs, whose image decodes
are a render's independent units -- the document `bb driver`'s stress stage
and `bb capi`'s executor programs render serially and on several threads."""
import base64,struct,zlib,sys
def png(w,h,seed):
    raw=b"".join(b"\0"+bytes((seed*37+x*11+y*7+c)%256 for x in range(w) for c in range(3)) for y in range(h))
    def chunk(t,d):return struct.pack(">I",len(d))+t+d+struct.pack(">I",zlib.crc32(t+d))
    return b"\x89PNG\r\n\x1a\n"+chunk(b"IHDR",struct.pack(">IIBBBBB",w,h,8,2,0,0,0))+chunk(b"IDAT",zlib.compress(raw))+chunk(b"IEND",b"")
imgs="".join("<img src=\"data:image/png;base64,%s\">"%base64.b64encode(png(3+i,2+i,i)).decode() for i in range(6))
sys.stdout.write("<!doctype html><html lang=en><title>Threads</title><style>@page{size:200px 160px;margin:0}body{margin:0}img{width:20px}</style><p>"+imgs+"</p></html>")
