#!/usr/bin/env python3
"""Ask a browser where a link's annotations are, and commit the answer.

    kin/scripts/linkcorpus.py            writes test/link/rects.txt
    kin/scripts/linkcorpus.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed.

A LINK IS AN ANNOTATION AND NOT PAINT.  It is in the file's /Annots array
with a /Rect and either an /A action or a /Dest, so this is an exact oracle
that has nothing to do with what the page looks like -- the rectangles are
numbers a reader can take out whole.

AND ONE LINK IS SEVERAL ANNOTATIONS.  An `<a>` that wraps across three lines
prints as THREE /Link entries, not one rectangle round the lot, which is the
rule this corpus exists to pin: an annotation follows the fragments, and the
fragment is what layout produced rather than what the source said.
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "link", "rects.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

PAGE_W, PAGE_H = 496, 296
LU = 64

# (name, the body, a note about what it is for)
CASES = [
    ("one-line",
     '<p style="position:absolute;left:40px;top:48px;width:300px">'
     '<a href="https://example.com/a">short link</a></p>'),
    ("wrapped",
     '<p style="position:absolute;left:40px;top:48px;width:200px">'
     '<a href="https://example.com/b">a link long enough that it has to'
     ' wrap onto a second line and then a third</a></p>'),
    ("two-links",
     '<p style="position:absolute;left:40px;top:48px;width:300px">'
     '<a href="https://example.com/c">first</a> then '
     '<a href="https://example.com/d">second</a></p>'),
    ("internal",
     '<p style="position:absolute;left:40px;top:48px;width:300px">'
     '<a href="#target">go there</a></p>'
     '<div id=target style="position:absolute;top:250px">x</div>'),
    ("block-link",
     '<a href="https://example.com/e" style="position:absolute;left:40px;'
     'top:48px;width:180px;height:60px;display:block;'
     'background:#ccc">block</a>'),
    ("padded",
     '<p style="position:absolute;left:40px;top:48px;width:300px">'
     '<a href="https://example.com/f" style="padding:6px 10px;'
     'background:#eee">padded</a></p>'),
    ("nested-inline",
     '<p style="position:absolute;left:40px;top:48px;width:300px">'
     '<a href="https://example.com/g">outer <b>bold bit</b> after</a></p>'),
    ("image-link",
     '<a href="https://example.com/h" style="position:absolute;left:40px;'
     'top:48px"><img width=64 height=48 alt="" '
     'src="data:image/gif;base64,R0lGODlhAQABAIAAAP///wAAACH5BAEAAAAALAAAAAAB'
     'AAEAAAICRAEAOw=="></a>'),
    ("empty-href",
     '<p style="position:absolute;left:40px;top:48px;width:300px">'
     '<a href="">same document</a></p>'),
    ("query-fragment",
     '<p style="position:absolute;left:40px;top:48px;width:300px">'
     '<a href="https://example.com/i?q=1#frag">with both</a></p>'),
]


def html_for(case):
    name, body = case
    return """<!doctype html><meta charset=utf-8><style>
@page { size: %dpx %dpx; margin: 0 }
html,body { margin:0; padding:0; font: 16px/24px monospace }
a { color: #00f }
</style>
%s
""" % (PAGE_W, PAGE_H, body)


def read(pdf_path, own):
    """Every /Link, as (rect in CSS px from the page top, target)."""
    import pypdf
    page = pypdf.PdfReader(pdf_path).pages[0]
    annots = page.get("/Annots")
    out = []
    for ref in (annots or []):
        o = ref.get_object()
        if o.get("/Subtype") != "/Link":
            continue
        x0, y0, x1, y1 = (float(v) for v in o["/Rect"])
        # PDF points with y up, into CSS px with y down from the top.
        px = lambda v: v / 0.75
        top, bottom = PAGE_H - px(y1), PAGE_H - px(y0)
        action = o.get("/A")
        if action is not None:
            uri = str(action.get_object().get("/URI"))
            # THE DOCUMENT'S OWN URL IS WHEREVER IT WAS WRITTEN, which on
            # this machine is a temporary directory and on the next one is
            # somewhere else. `href=""` resolves to it, so the case that
            # asks what an empty href does would put a local path into a
            # committed file. It is recorded as `<document>` instead --
            # what matters is that Chrome makes it a URI ACTION and not a
            # destination, which is the answer either way.
            if uri == own:
                uri = "<document>"
            target = "uri " + uri
        elif o.get("/Dest") is not None:
            d = o.get("/Dest")
            target = "dest " + str(d)
        else:
            target = "none"
        border = o.get("/Border")
        out.append((px(x0), top, px(x1), bottom, target,
                    " ".join(str(int(v)) for v in border) if border
                    else "-"))
    return out


def lu(v):
    return int(round(v * LU))


def main(argv):
    chrome = None
    for c in CHROME:
        if os.path.sep in c:
            if os.path.exists(c):
                chrome = c
                break
        else:
            from shutil import which
            if which(c):
                chrome = c
                break
    if chrome is None:
        print("  SKIP no Chrome on this machine")
        return 0

    rows, dropped = [], []
    with tempfile.TemporaryDirectory() as work:
        for case in CASES:
            name = case[0]
            src = os.path.join(work, name + ".html")
            pdf = os.path.join(work, name + ".pdf")
            with open(src, "w") as fh:
                fh.write(html_for(case))
            subprocess.run([chrome, "--headless", "--disable-features=MacAppCodeSignClone", "--disable-gpu",
                            "--no-pdf-header-footer", "--print-to-pdf=" + pdf,
                            "file://" + src], check=True,
                           stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL)
            got = read(pdf, "file://" + src)
            if not got:
                dropped.append((name, "no link annotation was written"))
                continue
            for i, (x0, y0, x1, y1, target, border) in enumerate(got):
                rows.append("case %s %d rect %d %d %d %d border %s -> %s"
                            % (name, i, lu(x0), lu(y0), lu(x1), lu(y1),
                               border, target))

    body = ["# Where a link's annotations are, per Chrome, printed. Written",
            "# by kin/scripts/linkcorpus.py; see test/link/README.md.",
            "#",
            "# A LINK IS AN ANNOTATION AND NOT PAINT: it is in /Annots with",
            "# a /Rect and either an /A action or a /Dest, so none of this",
            "# has anything to do with what the page looks like.",
            "#",
            "# THE RECTANGLE IS IN 64THS OF A PIXEL measured from the PAGE",
            "# TOP with y increasing downwards -- which is nome's own frame",
            "# and not the file's. The file writes y upwards from the",
            "# bottom, and turning one into the other is the arithmetic",
            "# this corpus is here to pin.",
            "#",
            "# case <name> <n> rect <x0> <y0> <x1> <y1> border <b> -> <target>",
            ""]
    body += rows
    if dropped:
        body += ["", "# Not here:"]
        body += ["#   %s: %s" % (n, w) for n, w in dropped]
    text = "\n".join(body) + "\n"

    if "--check" in argv:
        have = open(OUT).read() if os.path.exists(OUT) else ""
        if have == text:
            print("  ok   %d annotations match test/link/rects.txt"
                  % len(rows))
            return 0
        print("  FAIL test/link/rects.txt is not what Chrome says now")
        return 1
    with open(OUT, "w") as fh:
        fh.write(text)
    print("  %d annotations from %d cases, %d dropped -> test/link/rects.txt"
          % (len(rows), len(CASES) - len(dropped), len(dropped)))
    for n, w in dropped:
        print("    dropped %s: %s" % (n, w))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
