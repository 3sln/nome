#!/usr/bin/env python3
"""Ask a browser how it spaces dots and dashes, and commit the answer.

    kin/scripts/borderstyles.py            writes test/border/styles.txt
    kin/scripts/borderstyles.py --check    re-derives and diffs instead

SPEC §9.3 keeps Chromium out of the runtime, so this runs OFFLINE and its
output is committed.

AND THIS FILE IS CORROBORATION, NOT AUTHORITY. css-backgrounds-3 §3.2 says
outright that `there is no control over the spacing of the dots and dashes,
nor over the length of the dashes`, and encourages `a spacing that makes the
corners symmetrical`. nome's rule is made for that reason -- a mark at each
end and the rest spread evenly -- and Chrome turns out to choose the same
three numbers. Recording that keeps the agreement from being lost by
accident; it does not make Chrome the definition, and D375 is the precedent.

Only the TOP border is set, so the marks are one filled path of rectangles
along one side and nothing has to be told apart.
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT = os.path.join(REPO, "test", "border", "styles.txt")

CHROME = ("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          "/Applications/Chromium.app/Contents/MacOS/Chromium",
          "google-chrome", "chromium")

PAGE_W, PAGE_H = 496, 296
AT = 40
LU = 64

# (box width, border width, style)
CASES = []
for style in ("dashed", "dotted"):
    for w, bw in ((201, 21), (201, 20), (201, 7), (201, 1), (123, 21),
                  (301, 13), (61, 17), (97, 3), (200, 25), (153, 11)):
        CASES.append(("%s-%dx%d" % (style, w, bw), w, bw, style))


def html_for(case):
    name, w, bw, style = case
    return """<!doctype html><meta charset=utf-8><style>
@page { size: %dpx %dpx; margin: 0 }
html,body { margin:0; padding:0 }
.box { width:%dpx; height:60px; margin:%dpx; box-sizing:content-box;
  border-top:%dpx %s rgb(200,40,60) }
</style>
<div class=box></div>
""" % (PAGE_W, PAGE_H, w, AT, bw, style)


def mul(m, n):
    a, b, c, d, e, f = m
    A, B, C, D, E, F = n
    return (a * A + b * C, a * B + b * D, c * A + d * C, c * B + d * D,
            e * A + f * C + E, e * B + f * D + F)


def apply(m, x, y):
    a, b, c, d, e, f = m
    return (a * x + c * y + e, b * x + d * y + f)


def px_of(x, y):
    return (x / 0.75, (PAGE_H * 0.75 - y) / 0.75)


def marks(stream):
    """The filled subpaths, as (left, right) spans in CSS px."""
    out, cur, stack, ctm, nums = [], [], [], (1, 0, 0, 1, 0, 0), []
    subs = []
    for t in stream.split():
        try:
            nums.append(float(t))
            continue
        except ValueError:
            pass
        if t.startswith("/"):
            nums = []
            continue
        if t == "q":
            stack.append(ctm)
        elif t == "Q" and stack:
            ctm = stack.pop()
        elif t == "cm" and len(nums) >= 6:
            ctm = mul(tuple(nums[-6:]), ctm)
        elif t in ("m", "l") and len(nums) >= 2:
            if t == "m" and cur:
                subs.append(cur)
                cur = []
            cur.append(px_of(*apply(ctm, nums[-2], nums[-1])))
        elif t == "c" and len(nums) >= 6:
            cur.append(px_of(*apply(ctm, nums[-2], nums[-1])))
        elif t == "re" and len(nums) >= 4:
            x, y, w, h = nums[-4:]
            if cur:
                subs.append(cur)
            cur = [px_of(*apply(ctm, px, py))
                   for px, py in ((x, y), (x + w, y), (x + w, y + h),
                                  (x, y + h))]
        elif t in ("f", "f*", "B", "B*"):
            if cur:
                subs.append(cur)
            for s in subs:
                xs = [p[0] for p in s]
                out.append((min(xs), max(xs)))
            subs, cur = [], []
        elif t in ("n", "S", "s"):
            subs, cur = [], []
        nums = []
    return out


def read(pdf_path):
    import pypdf
    page = pypdf.PdfReader(pdf_path).pages[0]
    got = marks(page.get_contents().get_data().decode("latin1"))
    got = [m for m in got if m[1] - m[0] > 0.01]
    got.sort()
    if not got:
        return None, "nothing was filled"
    return got, None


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
        "# How a browser spaces dots and dashes -- CORROBORATION, NOT",
        "# AUTHORITY: css-backgrounds-3 §3.2 leaves the spacing undefined,",
        "# and nome's rule is chosen for the sentence that follows it.",
        "# Written by kin/scripts/borderstyles.py; see",
        "# test/border/README.md. LENGTHS ARE LAYOUT UNITS.",
        "#",
        "# run <name> side <length> width <w> style <2 dotted, 3 dashed>",
        "#   -> marks <n> mark <len> at <offset> ...",
        ""]
    work = tempfile.mkdtemp(prefix="nome-bdstyle")
    dropped = []
    for case in CASES:
        name, w, bw, style = case
        src = os.path.join(work, name + ".html")
        with open(src, "w") as f:
            f.write(html_for(case))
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
        # A DOT IS A CIRCLE AND A CIRCLE IS FLATTENED, so its painted
        # extremes fall a little inside the true ones -- a twentieth of a
        # pixel at these sizes. The marks are measured from their LEFT
        # edges, which are tangents and exact, and the length is taken
        # from the longest of them.
        lengths = sorted(round(m[1] - m[0], 3) for m in got)
        if lengths[-1] - lengths[0] > 0.1:
            dropped.append((name, "the marks are %g to %g long"
                            % (lengths[0], lengths[-1])))
            continue
        if abs(got[0][0] - AT) > 0.02:
            dropped.append((name, "the run starts at %g and not %g"
                            % (got[0][0], AT)))
            continue
        if abs(got[-1][1] - (AT + w)) > 0.15:
            dropped.append((name, "the run ends at %g and not %g"
                            % (got[-1][1], AT + w)))
            continue
        if bw <= 1:
            # A HAIRLINE BORDER IS WHERE CHROME STOPS FOLLOWING ITS OWN
            # RULE. Every other width here gets a gap of about the
            # width; a one-pixel border gets a gap of three, which is
            # what keeps a hairline dash visible on a screen. §3.2
            # defines neither, so this is recorded and not expected.
            dropped.append((name, "Chrome draws %d marks with gaps of"
                            " about %g on a %dpx border, where every"
                            " other width gets a gap of about its own"
                            % (len(got),
                               (got[1][0] - got[0][1]) if len(got) > 1
                               else 0, bw)))
            continue
        if style == "dotted":
            # THE DOTS ARE LOOKED AT AND NOT RECORDED. Chrome pins both
            # corners as nome does, but distributes what is left over at
            # the START of the run rather than evenly along it -- a 97px
            # side of 3px dots gets one gap of 5 and the rest of 6 --
            # and it sometimes counts one dot differently. §3.2 defines
            # neither, so neither is wrong, and D375's rule applies: a
            # corpus whose authority is another implementation cannot
            # settle undefined behaviour. The dashes agree exactly and
            # are recorded; the dots are checked by law instead.
            dropped.append((name, "Chrome draws %d dots at %s, spreading"
                            " the remainder at the start where nome"
                            " spreads it evenly"
                            % (len(got),
                               " ".join("%g" % (m[0] - AT) for m in got))))
            continue
        lines.append("run %s side %d width %d style %d -> marks %d mark %d"
                     " at %s"
                     % (name, w * LU, bw * LU, 3 if style == "dashed" else 2,
                        len(got), lu(round(lengths[-1])),
                        " ".join(str(lu(m[0] - AT)) for m in got)))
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
