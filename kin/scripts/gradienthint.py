#!/usr/bin/env python3
"""Ask a browser what curve a transition hint bends a gradient into.

    kin/scripts/gradienthint.py            writes test/gradient/hints.txt
    kin/scripts/gradienthint.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed.

A HINTED GRADIENT PRINTS AS A CURVE SAMPLED INTO STRAIGHT PIECES. Chrome
writes the stitching function with nine interior bounds, and each piece's two
colours are the curve's own values at its ends -- so with red at one end and
blue at the other, THE BLUE COMPONENT IS THE COLOUR WEIGHTING ITSELF, read off
at ten positions without any rendering in between.
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "gradient", "hints.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

PAGE_W, PAGE_H = 496, 296
AT = 24
BOX_W, BOX_H = 301, 203
ONE = 65536

# The hint's position between the two stops, as a percentage of the box --
# the stops are at 0% and 100%, so the two are the same number.
CASES = [5, 15, 30, 45, 50, 55, 70, 85, 95]


def html_for(hint):
    return """<!doctype html><meta charset=utf-8><style>
@page { size: %dpx %dpx; margin: 0 }
html,body { margin:0; padding:0 }
.box { width:%dpx; height:%dpx; margin:%dpx;
  background: linear-gradient(to right, rgb(255,0,0), %d%%, rgb(0,0,255)) }
</style>
<div class=box></div>
""" % (PAGE_W, PAGE_H, BOX_W, BOX_H, AT, hint)


def read(pdf_path):
    """The curve, as (position, weighting) pairs in fractions of one."""
    import pypdf
    page = pypdf.PdfReader(pdf_path).pages[0]
    pats = page["/Resources"].get("/Pattern", {})
    if len(pats) != 1:
        return None, "the page holds %d patterns" % len(pats)
    sh = list(pats.values())[0].get_object()["/Shading"]
    sh = sh.get_object() if hasattr(sh, "get_object") else sh
    fn = sh["/Function"]
    fn = fn.get_object() if hasattr(fn, "get_object") else fn
    if int(fn.get("/FunctionType", 0)) != 3:
        return None, ("Chrome writes one straight piece, which is what"
                      " §3.4.2's own note says a hint in the middle comes"
                      " to: `when the hint is exactly halfway between the"
                      " two surrounding color stops, the above"
                      " interpolation algorithm happens to produce the"
                      " ordinary linear interpolation`")
    bounds = [float(v) for v in fn.get("/Bounds", [])]
    subs = [s.get_object() for s in fn.get("/Functions", [])]
    if len(subs) != len(bounds) + 1:
        return None, "%d pieces for %d bounds" % (len(subs), len(bounds))
    out = []
    for i, b in enumerate(bounds):
        # The piece ending at this bound starts the next one; its last
        # colour is the curve's value there.
        c1 = [float(v) for v in subs[i]["/C1"]]
        out.append((b, c1[2]))
    return out, None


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
                chrome = which(c)
                break
    if chrome is None:
        print("  no Chrome; looked for:\n    " + "\n    ".join(CHROME))
        return 2
    try:
        import pypdf  # noqa: F401
    except ImportError:
        print("  needs pypdf")
        return 2

    lines = [
        "# What curve a transition hint bends a gradient into, per Chrome,",
        "# printed. Written by kin/scripts/gradienthint.py; see",
        "# test/gradient/README.md. POSITIONS AND WEIGHTINGS ARE",
        "# FRACTIONS OF 65536, which is the scale a power is taken at.",
        "#",
        "# hint <at> -> point <position> <weighting> ...",
        ""]
    work = tempfile.mkdtemp(prefix="nome-hint")
    dropped = []
    for hint in CASES:
        name = "hint-%d" % hint
        src = os.path.join(work, name + ".html")
        with open(src, "w") as f:
            f.write(html_for(hint))
        pdf = os.path.join(work, name + ".pdf")
        subprocess.run([chrome, "--headless", "--disable-features=MacAppCodeSignClone", "--disable-gpu", "--no-sandbox",
                        "--print-to-pdf=" + pdf, "--no-pdf-header-footer",
                        src], capture_output=True)
        if not os.path.exists(pdf):
            dropped.append((name, "Chrome printed nothing"))
            continue
        got, why = read(pdf)
        if got is None:
            dropped.append((name, why))
            continue
        lines.append("hint %d -> %s"
                     % (int(round(hint * ONE / 100.0)),
                        " ".join("point %d %d"
                                 % (int(round(p * ONE)),
                                    int(round(c * ONE)))
                                 for p, c in got)))
    body = "\n".join(lines) + "\n"
    if dropped:
        body += "\n# Not here:\n"
        for name, why in dropped:
            body += "#   %s: %s\n" % (name, why)
    if "--check" in argv:
        old = open(OUT).read() if os.path.exists(OUT) else ""
        print("  same" if old == body else "  DIFFERS")
        return 0 if old == body else 1
    os.makedirs(os.path.dirname(OUT), exist_ok=True)
    with open(OUT, "w") as f:
        f.write(body)
    print("  %d cases, %d dropped -> %s"
          % (len(CASES) - len(dropped), len(dropped),
             os.path.relpath(OUT, REPO)))
    for name, why in dropped:
        print("    dropped %s: %s" % (name, why))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
