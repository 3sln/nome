#!/usr/bin/env python3
"""Ask Little CMS what each test/icc/cmyk-*.icc does, and commit the answer.

    python3 kin/scripts/cmscorpus.py     writes test/cms/<profile>.txt

SPEC 9.3's offline oracle: `transicc` (lcms2's calculator) runs HERE, once,
and `bb cms` compares nome against what it said -- so the gate needs no lcms
on the machine that runs it. Relative colorimetric (`-t1`), no black point
compensation, no precalculated device link (`-c0`), float output (`-n`).
B13: and the other two intents, perceptual (`-t0`) and saturation (`-t2`),
sRGB to CMYK, rows `perceptual` and `saturation` -- where lcms2 forces black
point compensation (a v4 profile) it is in the answer.

Two directions a profile:

  srgb  R G B (0..255) -> C M Y K (percent), from the pinned sRGB2014.icc
        through the profile's B2A1 -- what the PDF writer converts
  pcs   C M Y K (percent) -> L a b (or X Y Z times 100 for an XYZ-PCS
        profile) through A2B1, to lcms's built-in `*Lab` / `*XYZ`
"""
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PROFILES = ['cmyk-lut16', 'cmyk-lut8', 'cmyk-mab', 'cmyk-xyz16', 'cmyk-intents']
LEVELS = [0, 17, 51, 102, 128, 153, 204, 238, 255]


def run(args, lines):
    out = subprocess.run(['transicc'] + args, input='\n'.join(lines) + '\n',
                         capture_output=True, text=True, check=True).stdout
    rows = [l.split() for l in out.splitlines() if l and l[0] in '-0123456789']
    assert len(rows) == len(lines), (len(rows), len(lines))
    return rows


def main():
    srgb = str(ROOT / 'test' / 'icc' / 'sRGB2014.icc')
    rgbs = ['%d %d %d' % (r, g, b) for r in LEVELS for g in LEVELS for b in LEVELS]
    cmyks = ['%d %d %d %d' % (c, m, y, k) for c in (0, 30, 70, 100) for m in (0, 45, 100)
             for y in (0, 20, 85, 100) for k in (0, 50, 90, 100)]
    out = ROOT / 'test' / 'cms'
    out.mkdir(exist_ok=True)
    for name in PROFILES:
        prof = str(ROOT / 'test' / 'icc' / (name + '.icc'))
        pcs = '*XYZ' if 'xyz' in name else '*Lab'
        a = run(['-i', srgb, '-o', prof, '-t1', '-c0', '-n'], rgbs)
        b = run(['-i', prof, '-o', pcs, '-t1', '-c0', '-n'], cmyks)
        p0 = run(['-i', srgb, '-o', prof, '-t0', '-c0', '-n'], rgbs)
        p2 = run(['-i', srgb, '-o', prof, '-t2', '-c0', '-n'], rgbs)
        text = ['# transicc -t1 -c0 -n (LittleCMS); kin/scripts/cmscorpus.py -- do not edit']
        text += ['srgb %s -> %s' % (i, ' '.join(o)) for i, o in zip(rgbs, a)]
        text += ['pcs %s -> %s' % (i, ' '.join(o)) for i, o in zip(cmyks, b)]
        text += ['perceptual %s -> %s' % (i, ' '.join(o)) for i, o in zip(rgbs, p0)]
        text += ['saturation %s -> %s' % (i, ' '.join(o)) for i, o in zip(rgbs, p2)]
        (out / (name + '.txt')).write_text('\n'.join(text) + '\n')
        print('wrote test/cms/%s.txt (%d rows)' % (name, len(a) + len(b) + len(p0) + len(p2)))


if __name__ == '__main__':
    sys.exit(main())
