#!/usr/bin/env python3
"""D1424 (B25 positioned boxes in vertical containing blocks) mutants, baked
into the tree in GROUPS whose target rows are disjoint, the engine's D1424
rows run once a group, the files restored.

    kin/scripts/d1424-mutations.py [GROUP]

A mutant is RED when the engine exits non-zero and at least one of ITS
target rows (a name substring) is among the failing D1424 rows. Results go
to docs/research/data/d1424/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

ENGINE = ['kin/scripts/cap', '3600', 'kin/scripts/engine', 'D1424', '-v']

# (group, name, file, old, new, target row substrings)
MUTANTS = [
  ('A', 'M1 an out-of-flow box is orthogonal to its parent, not the root (main)', 'kin/layoutfill.kin',
   '        (if (== cell 2) (set up root-box))\n',
   '        (if (== cell 7) (set up root-box))\n',
   ['box in a vertical-rl containing block under a horizontal root',
    'box in a vertical-lr containing block under a horizontal root',
    'under a vertical-rl root', 'a vertical fixed box']),
  ('A', 'M2 the static position is not turned', 'kin/round.kin',
   '                                    (== (wm-vertical mode) 0)))\n',
   '                                    (== (wm-vertical mode) 7)))\n',
   ['auto inset in a vertical-rl', 'auto inset in a vertical-lr',
    "sideways-rl containing block's static", 'over-constrained']),
  ('A', 'M3 the placement drops the margin (main), rd-fx-one', 'kin/round.kin',
   '            ^I32 li (+ oi (+ (po-start poi) (po-margin-start poi)))\n'
   '            ^I32 lb (+ ob (+ (po-start pob) (po-margin-start pob)))]\n'
   '        (cells-push placed page)\n        (cells-push placed box)\n'
   '        (cells-push placed frag)\n        (cells-push placed (gm-x li lb mode (wm-ltr) pw ph cw ch))\n'
   '        (cells-push placed (gm-y li lb mode (wm-ltr) pw ph cw ch)))\n      (return frag))))\n\n(defn ^:pub ^I32 rd-fixed-from',
   '            ^I32 li (+ oi (po-start poi))\n'
   '            ^I32 lb (+ ob (po-start pob))]\n'
   '        (cells-push placed page)\n        (cells-push placed box)\n'
   '        (cells-push placed frag)\n        (cells-push placed (gm-x li lb mode (wm-ltr) pw ph cw ch))\n'
   '        (cells-push placed (gm-y li lb mode (wm-ltr) pw ph cw ch)))\n      (return frag))))\n\n(defn ^:pub ^I32 rd-fixed-from',
   ["an absolute box's margins move it from its insets", "a fixed box's margins"]),
  ('B', 'M4 a vertical-rl frame is not read rtl', 'kin/round.kin',
   '                                  (set hd (wm-rtl)))))))\n',
   '                                  (set hd (wm-ltr)))))))\n',
   ['auto inset in a vertical-rl', "sideways-rl containing block's static", 'over-constrained']),
  ('B', 'M5 the placement drops the margin, rd-fx-ortho', 'kin/round.kin',
   '            ^I32 li (+ oi (+ (po-start poi) (po-margin-start poi)))\n'
   '            ^I32 lb (+ ob (+ (po-start pob) (po-margin-start pob)))]\n'
   '        (cells-push placed page)\n        (cells-push placed box)\n'
   '        (cells-push placed frag)\n        (cells-push placed (gm-x li lb mode (wm-ltr) pw ph cw ch))\n'
   '        (cells-push placed (gm-y li lb mode (wm-ltr) pw ph cw ch)))\n      (return frag))))\n\n(defn ^I32 rd-fx-one',
   '            ^I32 li (+ oi (po-start poi))\n'
   '            ^I32 lb (+ ob (po-start pob))]\n'
   '        (cells-push placed page)\n        (cells-push placed box)\n'
   '        (cells-push placed frag)\n        (cells-push placed (gm-x li lb mode (wm-ltr) pw ph cw ch))\n'
   '        (cells-push placed (gm-y li lb mode (wm-ltr) pw ph cw ch)))\n      (return frag))))\n\n(defn ^I32 rd-fx-one',
   ["a vertical box's margins move it from its insets"]),
  ('C', 'M6 the static block offset keeps the margin rd-static-in added', 'kin/round.kin',
   '                          ^:mut ^I32 hb (- sb (bl-margin (bm-at model box (bm-margin-block-start))))\n',
   '                          ^:mut ^I32 hb sb\n',
   ['and from its static position']),
  ('C', 'M7 the point is turned within the containing block\'s width, not the page area\'s (main)', 'kin/round.kin',
   '      (let [^I32 pw (gm-width pga pgr mode)\n            ^I32 ph (gm-height pga pgr mode)\n            ^I32 cw (gm-width (fr-at',
   '      (let [^I32 pw (gm-width avail room mode)\n            ^I32 ph (gm-height pga pgr mode)\n            ^I32 cw (gm-width (fr-at',
   ['placed in the page area']),
]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/d1424'
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for group in sorted(set(m[0] for m in MUTANTS)):
        if only and group != only:
            continue
        ms = [m for m in MUTANTS if m[0] == group]
        saved = {}
        try:
            for _, name, path, old, new, _t in ms:
                p = Path(path)
                if path not in saved:
                    saved[path] = p.read_bytes()
                text = p.read_text()
                assert text.count(old) == 1, (name, text.count(old))
                p.write_text(text.replace(old, new, 1))
            r = subprocess.run(ENGINE, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            o = r.stdout.decode(errors='replace').splitlines()
            failing = [l.strip() for l in o if l.startswith('    D1424')]
            (out / ('engine-group-%s.txt' % group)).write_text('\n'.join(o[-80:]) + '\n')
            for _, name, path, old, new, targets in ms:
                hit = [f for f in failing if any(t in f for t in targets)]
                red = r.returncode != 0 and bool(hit)
                results.append('group %s %s: %s -- rc=%d; %s' % (group, name, 'RED' if red else 'SURVIVED',
                               r.returncode, ' | '.join(hit[:2])[:400]))
                print(results[-1], flush=True)
        finally:
            for path, b in saved.items():
                Path(path).write_bytes(b)
finally:
    lock.rmdir()
    subprocess.run(['kin/scripts/emit'], stdout=subprocess.DEVNULL)
(out / ('mutations%s.txt' % ('-' + only if only else ''))).write_text('\n'.join(results) + '\n')
