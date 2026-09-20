#!/usr/bin/env python3
"""Write test/fontsubset/closures.txt -- which glyphs a subset still draws.

THE ANSWER COMES FROM HARFBUZZ (D244). A composite glyph refers to other
glyphs, transitively, and a subsetter that kept the composite and dropped
its components would write a font that parses, passes every structural
check, and draws nothing where the accent was. The set is the one thing
here that is an algorithm rather than a copy, so the expected set is
another implementation's:

    hb-subset --retain-gids --no-layout-closure --notdef-outline --gids=...

`--retain-gids` because nome does not renumber either, so the two answers
are comparable glyph for glyph. `--no-layout-closure` because HarfBuzz
otherwise also pulls in whatever GSUB could substitute, which is a
question about shaping and not about this.

What is compared is WHICH GLYPHS STILL HAVE AN OUTLINE, not which were
asked for: an empty glyph (`space`) is empty either way and says nothing,
and a glyph pulled in as a component is exactly what this is looking for.

    kin/scripts/fontsubsetclosure.py
"""
import os
import shutil
import struct
import subprocess
import sys
import tempfile

FONTS = [
    # Composites.ttf holds a chain six deep -- 121 -> 120 -> ... -> 117 -> 2 --
    # which is what tells a fixpoint from one pass of it.
    ("test/outline/Composites.ttf", [
        [121], [116, 97], [97], [110], [114], [3, 4, 5],
        [121, 120, 119], [2], [1], [0], [130], [70, 96],
        list(range(1, 131, 7)),
    ]),
    ("test/fonts/SubsetLatin.ttf", [
        [97], [102], [109], [110], [36, 37, 38], [113],
        list(range(1, 114, 11)),
    ]),
    ("test/fonts/LiberationSansBold.ttf", [
        [36], [68, 69, 70], list(range(1, 400, 37)),
    ]),
    # Composites with a TRANSFORM on them, which no real font here has --
    # see kin/scripts/fontsubsetfonts.py. 97 carries one on the first of
    # its two components.
    ("test/fontsubset/Scaled.ttf", [
        [102], [109], [116], [97], [114], [115],
        [97, 102, 109, 114, 115, 116], [121],
    ]),
    # And a font with no `cvt `, `fpgm` or `prep`, so that a directory
    # sized for nine tables regardless is a different file.
    ("test/fontsubset/Unhinted.ttf", [
        [36], [97], list(range(1, 114, 13)),
    ]),
]


def tables(d):
    n = struct.unpack(">H", d[4:6])[0]
    out = {}
    for i in range(n):
        tag, _, off, ln = struct.unpack(">4sIII", d[12 + 16 * i:28 + 16 * i])
        out[tag.decode("latin1")] = (off, ln)
    return out


def drawn(path):
    """The glyph ids with a non-empty outline. `loca` and nothing else."""
    d = open(path, "rb").read()
    t = tables(d)
    head = t["head"][0]
    fmt = struct.unpack(">h", d[head + 50:head + 52])[0]
    ng = struct.unpack(">H", d[t["maxp"][0] + 4:t["maxp"][0] + 6])[0]
    lo = t["loca"][0]
    if fmt == 0:
        offs = [2 * struct.unpack(">H", d[lo + 2 * i:lo + 2 * i + 2])[0]
                for i in range(ng + 1)]
    else:
        offs = [struct.unpack(">I", d[lo + 4 * i:lo + 4 * i + 4])[0]
                for i in range(ng + 1)]
    return [g for g in range(ng) if offs[g + 1] > offs[g]]


def main():
    if not shutil.which("hb-subset"):
        print("  SKIP hb-subset is not on PATH")
        return
    work = tempfile.mkdtemp(prefix="nome-closure")
    rows = []
    for font, asks in FONTS:
        for ask in asks:
            out = os.path.join(work, "s.ttf")
            gids = ",".join(str(g) for g in ask)
            r = subprocess.run(
                ["hb-subset", "--retain-gids", "--no-layout-closure",
                 "--notdef-outline", "--gids=" + gids, "-o", out, font],
                capture_output=True)
            if r.returncode != 0:
                print("  FAIL hb-subset %s %s: %s"
                      % (font, gids, r.stderr.decode()[:200]))
                sys.exit(1)
            rows.append((font, ask, drawn(out)))
    shutil.rmtree(work, ignore_errors=True)

    with open("test/fontsubset/closures.txt", "w") as f:
        f.write("# Which glyphs a subset still draws, answered by\n")
        f.write("# hb-subset --retain-gids --no-layout-closure\n")
        f.write("# --notdef-outline.  Written by\n")
        f.write("# kin/scripts/fontsubsetclosure.py.\n")
        f.write("#\n")
        f.write("# closure <font> <asked,...> <drawn,...>\n")
        for font, ask, has in rows:
            f.write("closure %s %s %s\n"
                    % (font, ",".join(str(g) for g in ask) or "-",
                       ",".join(str(g) for g in has) or "-"))
    print("  wrote test/fontsubset/closures.txt -- %d subsets" % len(rows))


main()
