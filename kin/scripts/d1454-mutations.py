#!/usr/bin/env python3
"""D1454 (P5.7: black point compensation asked for) mutants: each baked into
the tree, `bb cms` (Little CMS's `transicc -b` rows) or the engine's D1454
rows run, the file restored.

    kin/scripts/d1454-mutations.py [NAME-PREFIX]

RED = the gate exits non-zero with a failure line. Results go to
docs/research/data/d1454/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

CMS = (['kin/scripts/cap', '3000', 'kin/scripts/cms'], '  FAIL')
ENGINE = (['kin/scripts/cap', '3000', 'kin/scripts/engine', 'D1454', '-v'], '    D1454')

# (name, file, old, new, gate)
MUTANTS = [
  ('M1 the relative fit window ends at a third, not a half', 'kin/cms.kin',
   '^:mut ^I64 num-hi (i64 2)', '^:mut ^I64 num-hi (i64 3)', CMS),
  ("M2 lcms2's empty-layer threshold halved", 'kin/cms.kin',
   '(if (< (* sum (i64 1000)) (* (i64 2) (i64 16777216))) (return 1))',
   '(if (< (* sum (i64 1000)) (* (i64 1) (i64 16777216))) (return 1))', CMS),
  ('M3 a straight mid range within 3, not 4', 'kin/cms.kin',
   '(>= gap (* (i64 4) (i64 unit)))', '(>= gap (* (i64 3) (i64 unit)))', CMS),
  ("M4 an output-class source's relative black is not its perceptual one", 'kin/cms.kin',
   '(if (and (== (cells-at xi 9) (cm-relative))\n           (and (== (cm-class-is p 112 114 116 114) 1) (== (cm-channels-of p) 4)))',
   '(if (and (== (cells-at xi 9) (cm-relative))\n           (and (== (cm-class-is p 112 114 116 114) 1) (== (cm-channels-of p) 5)))', CMS),
  ("M5 a negative input to a type 3 curve's linear foot is clamped", 'kin/cms.kin',
   '(if (== nt 3) (return (cm-mul nc v0)))', '(if (== nt 3) (return 0))', CMS),
  ("M6 the round trip skips a v4 table's forced compensation", 'kin/cms.kin',
   '(if (and (< (cells-at x 7) 0) (!= pcs (cm-pcs-xyz)))',
   '(if (and (< (cells-at x 7) 1000000000) (!= pcs (cm-pcs-xyz)))', CMS),
  ("M7 the fit's root for b > 0 has the wrong sign", 'kin/cms.kin',
   '(set w (- (i64 0) (cm-rat64 (* (* c (i64 2)) (i64 1048576)) (+ b sq))))',
   '(set w (cm-rat64 (* (* c (i64 2)) (i64 1048576)) (+ b sq)))', CMS),
  ('M8 the PDF writer ignores the setting for sRGB colour', 'kin/pdfdl.kin',
   '(if (== (jb-bpc-of job) 1) (cm-compensate profile (jb-intent-of job) xform))',
   '(if (== (jb-bpc-of job) 2) (cm-compensate profile (jb-intent-of job) xform))', ENGINE),
  ('M9 `on` is read as off', 'kin/pdfjob.kin',
   '(return (cw-cells job (+ at 1) (cells-at job at) (cw-on)))))\n\n(defn ^:pub ^I32 jb-intent-of',
   '(return 0)))\n\n(defn ^:pub ^I32 jb-intent-of', ENGINE),
  ('M10 any value is accepted', 'kin/pdfjob.kin',
   '(if (< (jb-word v 0 n (cw-on) 2) 0)\n        (panic "`black-point-compensation`',
   '(if (< (jb-word v 0 n (cw-on) 2) -5)\n        (panic "`black-point-compensation`', ENGINE),
]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/d1454'
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for name, path, old, new, (cmd, mark) in MUTANTS:
        if not name.startswith(only):
            continue
        p = Path(path)
        orig = p.read_bytes()
        text = orig.decode()
        assert text.count(old) == 1, name
        try:
            p.write_text(text.replace(old, new, 1))
            r = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            o = r.stdout.decode(errors='replace').splitlines()
            bad = [l.strip() for l in o if l.startswith(mark)]
            red = r.returncode != 0 and bool(bad)
            tail = ' | '.join(bad[:3]) or ' | '.join(o[-3:])
            results.append('%s: %s -- rc=%d; %s' % (name, 'RED' if red else 'SURVIVED', r.returncode, tail[:400]))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
    subprocess.run(['kin/scripts/emit'], stdout=subprocess.DEVNULL)
(out / ('mutations%s.txt' % ('-' + only.split()[0] if only else ''))).write_text('\n'.join(results) + '\n')
