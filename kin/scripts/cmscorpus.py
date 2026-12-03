#!/usr/bin/env python3
"""Ask Little CMS what each test/icc/cmyk-*.icc does, and commit the answer.

    python3 kin/scripts/cmscorpus.py     writes test/cms/<profile>.txt

SPEC 9.3's offline oracle: `transicc` (lcms2's calculator) runs HERE, once,
and `bb cms` compares nome against what it said -- so the gate needs no lcms
on the machine that runs it. Relative colorimetric (`-t1`), no black point
compensation, no precalculated device link (`-c0`), float output (`-n`).
D1454: and with black point compensation (`-b`), rows `bpc<t>` and `tob<t>`.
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
PROFILES = ['cmyk-lut16', 'cmyk-lut8', 'cmyk-mab', 'cmyk-xyz16', 'cmyk-intents', 'cmyk-toe', 'cmyk-flat']
LEVELS = [0, 17, 51, 102, 128, 153, 204, 238, 255]


def run(args, lines):
    out = subprocess.run(['transicc'] + args, input='\n'.join(lines) + '\n',
                         capture_output=True, text=True, check=True).stdout
    rows = [l.split() for l in out.splitlines() if l and l[0] in '-0123456789']
    assert len(rows) == len(lines), (len(rows), len(lines))
    return rows


# D1454: black point compensation asked for (`-b`), sRGB to each output
# profile under the three intents (rows `bpc0`..`bpc2`), weighted to the
# shadows, where it moves the most.
BPC_LEVELS = [0, 8, 17, 34, 51, 102, 153, 204, 255]
BPC_RGBS = ['%d %d %d' % (r, g, b) for r in BPC_LEVELS for g in BPC_LEVELS for b in BPC_LEVELS][::2] + \
    ['%d %d %d' % (v, v, v) for v in range(0, 64, 3)]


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
        for t in range(3):
            got = run(['-i', srgb, '-o', prof, '-t%d' % t, '-b', '-c0', '-n'], BPC_RGBS)
            text += ['bpc%d %s -> %s' % (t, i, ' '.join(o)) for i, o in zip(BPC_RGBS, got)]
        (out / (name + '.txt')).write_text('\n'.join(text) + '\n')
        print('wrote test/cms/%s.txt (%d rows)' % (name, len(a) + len(b) + len(p0) + len(p2)))
    inputs(srgb, out)


# D1405: INPUT profiles, css-color-5's `@color-profile`. Each is read data ->
# PCS -> the pinned sRGB2014 profile under all four intents (`srgb0`..`srgb3`,
# what the display list's word is) and -> each of three output intents
# (`to<t> <profile>`, what a converting job writes), v2 and v4 among them so
# the black point compensation lcms2 forces for a v4 destination is in the
# answer. Channels are transicc's: grey and RGB 0..255, CMYK 0..100.
INPUTS = ['gray', 'rgb', 'rgb-curv', 'rgb-para', 'cmyk-input', 'cmyk-lut16',
          'cmyk-mab', 'cmyk-xyz16', 'cmyk-lut8', 'cmyk-toe']
OUTPUTS = ['cmyk-lut16', 'cmyk-mab', 'cmyk-intents']
# D1454: and with black point compensation asked for (`tob<t> <profile>`),
# through the outputs above and the two raised-black presses.
BPC_OUTPUTS = OUTPUTS + ['cmyk-toe', 'cmyk-flat']


def samples(channels, few):
    if channels == 1:
        return ['%g' % v for v in range(0, 256, 15 if few else 3)]
    if channels == 3:
        lv = [0, 51, 128, 204, 255] if few else [0, 17, 64, 102, 128, 153, 200, 238, 255]
        rows = ['%d %d %d' % (r, g, b) for r in lv for g in lv for b in lv]
        if few:
            return rows[::3]
        return rows + ['12.5 200.25 99.75', '1 2 3', '254 253 252']
    rows = ['%d %d %d %d' % (c, m, y, k) for c in (0, 30, 70, 100) for m in (0, 45, 100)
            for y in (0, 20, 85, 100) for k in (0, 50, 90, 100)]
    if few:
        return rows[::4]
    return rows + ['12.5 33.3 7.25 0.5']


def inputs(srgb, out):
    for name in INPUTS:
        prof = str(ROOT / 'test' / 'icc' / (name + '.icc'))
        n = {'gray': 1, 'rgb': 3, 'rgb-curv': 3, 'rgb-para': 3}.get(name, 4)
        text = ['# transicc -i <profile> -o sRGB2014 / output intent, -t<intent> -c0 -n (LittleCMS);'
                ' kin/scripts/cmscorpus.py -- do not edit']
        for t in range(4):
            rows = samples(n, False)
            got = run(['-i', prof, '-o', srgb, '-t%d' % t, '-c0', '-n'], rows)
            text += ['srgb%d %s -> %s' % (t, i, ' '.join(o)) for i, o in zip(rows, got)]
        for o in OUTPUTS:
            dest = str(ROOT / 'test' / 'icc' / (o + '.icc'))
            for t in range(4):
                rows = samples(n, True)
                got = run(['-i', prof, '-o', dest, '-t%d' % t, '-c0', '-n'], rows)
                text += ['to%d %s %s -> %s' % (t, o, i, ' '.join(g)) for i, g in zip(rows, got)]
        for o in BPC_OUTPUTS:
            dest = str(ROOT / 'test' / 'icc' / (o + '.icc'))
            for t in range(4):
                rows = samples(n, True)
                got = run(['-i', prof, '-o', dest, '-t%d' % t, '-b', '-c0', '-n'], rows)
                text += ['tob%d %s %s -> %s' % (t, o, i, ' '.join(g)) for i, g in zip(rows, got)]
        (out / ('input-' + name + '.txt')).write_text('\n'.join(text) + '\n')
        print('wrote test/cms/input-%s.txt (%d rows)' % (name, len(text) - 1))


if __name__ == '__main__':
    sys.exit(main())
