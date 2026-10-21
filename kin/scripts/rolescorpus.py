#!/usr/bin/env python3
"""Ask a browser what structure type each element gets, and commit it.

    kin/scripts/rolescorpus.py            writes test/roles/types.txt
    kin/scripts/rolescorpus.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed.

CHROME TAGS ITS PDFs BY DEFAULT -- the catalogue has a /StructTreeRoot and
/MarkInfo says /Marked true -- so the role map is readable straight out of
the file, which makes this an exact oracle rather than a convention someone
wrote down.

ONE ELEMENT PER PAGE.  A structure tree is in document order, so several
elements on one page could be zipped against it -- but an element that
produces NO structure element of its own would silently shift the pairing,
and `thead` is one of those.  A page each costs a minute and removes the
question.

THE WHOLE PATH IS RECORDED, not just the leaf: `table > tr > td` answers
`Table TR TD`, so a wrapper that contributes nothing is visible as a gap
rather than inferred from one.
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "roles", "types.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

GIF = ("data:image/gif;base64,R0lGODlhAQABAIAAAP///wAAACH5BAEAAAAALAAAAAAB"
       "AAEAAAICRAEAOw==")

# (the element asked about, the markup that puts it somewhere legal)
CASES = [
    ("h1", "<h1>x</h1>"), ("h2", "<h2>x</h2>"), ("h3", "<h3>x</h3>"),
    ("h4", "<h4>x</h4>"), ("h5", "<h5>x</h5>"), ("h6", "<h6>x</h6>"),
    ("p", "<p>x</p>"),
    ("div", "<div>x</div>"),
    ("span", "<p><span>x</span></p>"),
    ("ul", "<ul><li>x</li></ul>"),
    ("ol", "<ol><li>x</li></ol>"),
    ("li", "<ul><li>x</li></ul>"),
    ("dl", "<dl><dt>t</dt><dd>d</dd></dl>"),
    ("dt", "<dl><dt>t</dt><dd>d</dd></dl>"),
    ("dd", "<dl><dt>t</dt><dd>d</dd></dl>"),
    ("table", "<table><tr><td>x</td></tr></table>"),
    ("thead", "<table><thead><tr><th>x</th></tr></thead></table>"),
    ("tbody", "<table><tbody><tr><td>x</td></tr></tbody></table>"),
    ("tfoot", "<table><tfoot><tr><td>x</td></tr></tfoot></table>"),
    ("tr", "<table><tr><td>x</td></tr></table>"),
    ("th", "<table><tr><th>x</th></tr></table>"),
    ("td", "<table><tr><td>x</td></tr></table>"),
    ("caption", "<table><caption>c</caption><tr><td>x</td></tr></table>"),
    ("blockquote", "<blockquote>x</blockquote>"),
    ("figure", "<figure>x</figure>"),
    ("figcaption", "<figure><figcaption>c</figcaption></figure>"),
    ("img", '<img alt="a" width=20 height=20 src="%s">' % GIF),
    ("a", '<p><a href="https://e.com">x</a></p>'),
    ("strong", "<p><strong>x</strong></p>"),
    ("em", "<p><em>x</em></p>"),
    ("b", "<p><b>x</b></p>"),
    ("i", "<p><i>x</i></p>"),
    ("code", "<p><code>x</code></p>"),
    ("pre", "<pre>x</pre>"),
    ("sub", "<p><sub>x</sub></p>"),
    ("sup", "<p><sup>x</sup></p>"),
    ("article", "<article>x</article>"),
    ("section", "<section>x</section>"),
    ("nav", "<nav>x</nav>"),
    ("aside", "<aside>x</aside>"),
    ("header", "<header>x</header>"),
    ("footer", "<footer>x</footer>"),
    ("main", "<main>x</main>"),
    ("hr", "<hr>"),
    ("q", "<p><q>x</q></p>"),
    ("cite", "<p><cite>x</cite></p>"),
    ("abbr", '<p><abbr title="t">x</abbr></p>'),
    ("del", "<p><del>x</del></p>"),
    ("ins", "<p><ins>x</ins></p>"),
    ("small", "<p><small>x</small></p>"),
    ("mark", "<p><mark>x</mark></p>"),
    ("label", "<p><label>x</label></p>"),
    ("button", "<button>x</button>"),
    ("select", "<select><option>x</option></select>"),
    ("textarea", "<textarea>x</textarea>"),
    ("input", '<input value="x">'),
    ("ruby", "<p><ruby>x<rt>y</rt></ruby></p>"),
    ("rt", "<p><ruby>x<rt>y</rt></ruby></p>"),
]


def html_for(markup):
    return """<!doctype html><meta charset=utf-8><title>t</title>
<style>@page { size: 496px 296px; margin: 8px } body { margin:0 }</style>
%s
""" % markup


def walk(o, out, depth, seen):
    import pypdf
    o = o.get_object()
    if isinstance(o, pypdf.generic.ArrayObject):
        for x in o:
            walk(x, out, depth, seen)
        return
    if not hasattr(o, "get"):
        return
    s = o.get("/S")
    here = depth
    if s is not None:
        out.append((depth, str(s)))
        here = depth + 1
    k = o.get("/K")
    if k is not None:
        walk(k, out, here, seen)


def read(pdf_path):
    import pypdf
    r = pypdf.PdfReader(pdf_path)
    root = r.trailer["/Root"]
    if "/StructTreeRoot" not in root:
        return None, "the file has no structure tree"
    got = []
    walk(root["/StructTreeRoot"].get_object().get("/K"), got, 0, set())
    if not got:
        return None, "the structure tree is empty"
    return got, None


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
        for name, markup in CASES:
            src = os.path.join(work, name + ".html")
            pdf = os.path.join(work, name + ".pdf")
            with open(src, "w") as fh:
                fh.write(html_for(markup))
            subprocess.run([chrome, "--headless", "--disable-features=MacAppCodeSignClone", "--disable-gpu",
                            "--no-pdf-header-footer", "--print-to-pdf=" + pdf,
                            "file://" + src], check=True,
                           stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL)
            got, why = read(pdf)
            if got is None:
                dropped.append((name, why))
                continue
            # The path with the leaf text wrappers left off: /NonStruct is
            # what Chrome puts round a run of text, and it says nothing
            # about the element that produced it.
            path = [t for _, t in got if t != "/NonStruct"]
            rows.append("case %s -> %s" % (name, " ".join(
                t[1:] for t in path) if path else "none"))

    body = ["# What structure type each element gets, per Chrome, printed.",
            "# Written by kin/scripts/rolescorpus.py; see",
            "# test/roles/README.md.",
            "#",
            "# CHROME TAGS ITS PDFs BY DEFAULT, so this is read straight",
            "# out of the catalogue's /StructTreeRoot rather than taken",
            "# from a convention someone wrote down.",
            "#",
            "# THE WHOLE PATH IS RECORDED and not just the leaf, so an",
            "# element that contributes NO structure element of its own is",
            "# visible as a gap rather than inferred from one.",
            "#",
            "# /NonStruct is left off: it is what Chrome wraps a run of",
            "# text in, and it says nothing about the element above it.",
            "#",
            "# case <element> -> <type> ...",
            ""]
    body += rows
    if dropped:
        body += ["", "# Not here:"]
        body += ["#   %s: %s" % (n, w) for n, w in dropped]
    text = "\n".join(body) + "\n"

    if "--check" in argv:
        have = open(OUT).read() if os.path.exists(OUT) else ""
        if have == text:
            print("  ok   %d elements match test/roles/types.txt" % len(rows))
            return 0
        print("  FAIL test/roles/types.txt is not what Chrome says now")
        return 1
    with open(OUT, "w") as fh:
        fh.write(text)
    print("  %d elements, %d dropped -> test/roles/types.txt"
          % (len(rows), len(dropped)))
    for n, w in dropped:
        print("    dropped %s: %s" % (n, w))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
