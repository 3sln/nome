#!/usr/bin/env python3
"""D1430 (B25 slice 5: atomic inlines in orthogonal flows, vertical-page
absolute pagination, perpendicular static positions, root page breaks, B2 on
the named-page path, `:blank` and fixed boxes) mutants, baked into the tree in
GROUPS whose target rows are disjoint, the engine's D14 rows run once a group,
the files restored.

    kin/scripts/d1430-mutations.py [GROUP]

A mutant is RED when the engine exits non-zero and at least one of ITS target
rows (a name substring) is among the failing rows. Results go to
docs/research/data/d1430/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

ENGINE = ['kin/scripts/cap', '3600', 'kin/scripts/engine', 'D14', '-v']

IB = ['flow under a horizontal root is laid out in its own mode', "block child starts at its block-start edge"]
BOTTOM = ['inline axis starts at the bottom', 'and its margins']
HFRAME = ['horizontal frame under a vertical root']

# (group, name, file, old, new, target row substrings)
MUTANTS = [
  ('A', 'M1 the line is turned by the fragment\'s ff-mode (main)', 'kin/round.kin',
   '    (let [^I32 mode (fr-at frags f (ff-flow))]\n      (if (== (wm-vertical mode) 0) (return 0))',
   '    (let [^I32 mode (fr-at frags f (ff-mode))]\n      (if (== (wm-vertical mode) 0) (return 0))',
   IB),
  ('B', 'M2 an inline-block is laid out in the page\'s mode (main)', 'kin/round.kin',
   '      (if (== (wm-vertical own) (wm-vertical (fr-at frags f (ff-flow))))\n        (return own))',
   '      (if (== (wm-vertical own) 7)\n        (return own))',
   IB),
  ('A', 'M3 rd-abs-move reads the placement\'s y on a vertical page', 'kin/round.kin',
   '        ^I32 off (- (rd-pl-block frags placed row mode pw) ob)',
   '        ^I32 off (- (rd-fp-at placed row (rd-fp-block)) ob)',
   ['moves an absolute box to the page its containing block reaches']),
  ('B', 'M4 rd-abs-pages returns on a vertical page (main)', 'kin/round.kin',
   '  (comment "leftward. `pw` is the page area\'s width on that page.")\n  (po-parents boxes kids parents)',
   '  (comment "leftward. `pw` is the page area\'s width on that page.")\n  (if (!= (wm-vertical mode) 0) (return 0))\n  (po-parents boxes kids parents)',
   ['reaches a later vertical page']),
  ('A', 'M5 the far-edge static offset keeps the box\'s size on', 'kin/round.kin',
   '    (if (== (bit-and (rd-fx-at fixed i (rd-fx-dir)) 2) 0)\n      (return hb))',
   '    (if (== (bit-and (rd-fx-at fixed i (rd-fx-dir)) 2) 7)\n      (return hb))',
   BOTTOM + HFRAME),
  ('B', 'M6 a frame is never read from its far edge (main)', 'kin/round.kin',
   '                                (if (!= is pbs)\n',
   '                                (if (== (+ is pbs) -7)\n',
   BOTTOM),
  ('C', 'M7 a horizontal frame under a vertical page is not turned (main)', 'kin/round.kin',
   '                          (if (!= (wm-vertical fm) (wm-vertical mode))\n',
   '                          (if (and (!= (wm-vertical fm) (wm-vertical mode)) (== (wm-vertical mode) 0))\n',
   HFRAME),
  ('A', 'M8 a page value stops below the root (main)', 'kin/round.kin',
   '              (if (and (== (bk-forces rv (bk-type-page)) 1) (< ra (cells-len brk)))',
   '              (if (and (== (bk-forces rv (bk-type-page)) 7) (< ra (cells-len brk)))',
   ['D1430 root break', 'suppressed leading pages are not blank']),
  ('B', 'M9 B2 on the ordinary path only (main)', 'kin/projloop.kin',
   '            (set reach (rd-abs-pages frags links results struts kidbuf oof oftok',
   '            (if (== flow 0) (set reach (rd-abs-pages frags links results struts kidbuf oof oftok',
   ['D1430 B2']),
  ('A', 'M10 B2 pages on the named path get no frames', 'kin/projloop.kin',
   '              (do (if (== flow 1)\n                    (fg-past-frames',
   '              (do (if (== flow 7)\n                    (fg-past-frames',
   ['an absolute box past the flow on the named-page path']),
  ('A', 'M11 a fixed box never keeps a page from :blank (main)', 'kin/footflow.kin',
   '              (if (== (fl-box-ink boxes kids nodes text imgs b 0) 1)\n                (return 1)))))',
   '              (if (== (fl-box-ink boxes kids nodes text imgs b 0) 7)\n                (return 1)))))',
   ['fixed box with printable content']),
  ('B', 'M12 white space is printable content', 'kin/footflow.kin',
   '                  (if (and (and (!= c 32) (!= c 9)) (and (and (!= c 10) (!= c 13)) (!= c 12)))',
   '                  (if (and (and (!= c 7) (!= c 9)) (and (and (!= c 10) (!= c 13)) (!= c 12)))',
   ['fixed box with printable content']),
]

# M9's replacement opens a paren the original closes once: close it again.
MUTANTS = [m if not m[1].startswith('M9') else
           (m[0], m[1], m[2], m[3] + '\n                                     cands poi pob (new-cells) boxes kids facts\n                                     model flts brk lines intr heights abs posn\n                                     psizes inline first-room next-room mode dir))',
            m[4] + '\n                                     cands poi pob (new-cells) boxes kids facts\n                                     model flts brk lines intr heights abs posn\n                                     psizes inline first-room next-room mode dir)))', m[5])
           for m in MUTANTS]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/d1430'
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
            failing = [l.strip() for l in o if l.startswith('    D14')]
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
