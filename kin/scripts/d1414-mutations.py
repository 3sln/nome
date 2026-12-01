#!/usr/bin/env python3
"""D1414 (B25 correctness) mutants, baked into the tree in GROUPS whose
target rows are disjoint, the engine's D1414 rows run once a group, the
files restored.

    kin/scripts/d1414-mutations.py [GROUP]

A mutant is RED when the engine exits non-zero and at least one of ITS
target rows (a name prefix) is among the failing D1414 rows, so one engine
run judges every mutant of a group separately. Results go to
docs/research/data/d1414/mutations.txt.
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

ENGINE = ['kin/scripts/cap', '3600', 'kin/scripts/engine', 'D1414', '-v']

# (group, name, file, old, new, target row prefixes)
MUTANTS = [
  ('A', 'M1 a wrapping column stretches every stretch item (D972 as it was)', 'kin/blocklayout.kin',
   '                       (or (== (bm-col-stretch model kq) 1)\n',
   '                       (or (== 1 1)\n',
   ['D1414 wrapping column: an item with a definite width', 'D1414 wrapping column: a percentage width']),
  ('A', 'M2 grid block-axis auto margins ignored', 'kin/blocklayout.kin',
   '    (if (== (+ s e) 2) (return (ca-center)))\n    (if (== s 1) (return (ca-flex-end)))',
   '    (if (== (+ s e) 7) (return (ca-center)))\n    (if (== s 7) (return (ca-flex-end)))',
   ['D1414 grid auto margins']),
  ('A', 'M3 no stretched item is definite', 'kin/blocklayout.kin',
   '  (if (!= (bm-at model box (bm-flex-wrap)) 0) (return (sz-auto)))\n  (return inner))',
   '  (if (!= (bm-at model box (bm-flex-wrap)) 0) (return (sz-auto)))\n  (return (sz-auto)))',
   ['D1414 stretched flex item: a percentage', 'D1414 stretched flex item: less', 'D1414 stretched flex item: nested']),
  ('A', 'M4 no forced break between column items', 'kin/blocklayout.kin',
   '            (if (== (bk-forces v kind) 1)\n              (return i)))',
   '            (if (== (bk-forces v kind) 7)\n              (return i)))',
   ['D1414 column flex breaks: a forced', 'D1414 column flex breaks: and a break-after', 'D1414 column flex breaks: and in one']),
  ('A', 'M5 a flex container takes none of its items\' breaks', 'kin/round.kin',
   '  (if (!= (bx-at boxes b (bf-inner)) (it-flex)) (return 0))\n  (let [^I32 fdir',
   '  (if (!= (bx-at boxes b (bf-inner)) (it-flex)) (return 0))\n  (if (== b b) (return 0))\n  (let [^I32 fdir',
   ['D1414 flex break propagation']),
  ('B', 'M6 the round never marks a column stretch item', 'kin/round.kin',
   '                    (if (and (== (rd-is-stretch model kid) 1)\n',
   '                    (if (and (== (rd-is-stretch model kid) 7)\n',
   ['D1414 wrapping column: (control)']),
  ('B', 'M7 grid row-axis auto margins ignored', 'kin/round.kin',
   '                            (if (== (+ am-s am-e) 2)\n                              (set js (ca-center))',
   '                            (if (== (+ am-s am-e) 7)\n                              (set js (ca-center))',
   ['D1414 grid auto margins: margin auto', 'D1414 grid auto margins: a negative']),
  ('B', 'M8 the stretched size keeps the margins and edges', 'kin/blocklayout.kin',
   '          ^:mut ^I32 v (- stretch (+ (+ ms me)',
   '          ^:mut ^I32 v (- stretch (* 0 (+ ms me)',
   ['D1414 stretched flex item: less']),
  ('B', 'M9 a single-line row takes only its first and last item\'s', 'kin/round.kin',
   '    (if (== fwrap 0) (return 2))\n    (return 1)))',
   '    (if (== fwrap 0) (return 1))\n    (return 1)))',
   ['D1414 flex break propagation: a single-line']),
  ('B', 'M10 a column continuation keeps its block-start edge', 'kin/blocklayout.kin',
   '        ^I32 ebs (bl-edge-start model brk box cresumed)',
   '        ^I32 ebs (bl-edge-start model brk box 0)',
   ['D1414 column flex breaks: a forced']),
  ('B', 'M11 a negative spare still centres', 'kin/blocklayout.kin',
   '              (sz-is-auto (bm-at model kq (bm-margin-block-end)))) 0)\n      (return 0)))',
   '              (sz-is-auto (bm-at model kq (bm-margin-block-end)))) 7)\n      (return 0)))',
   ['D1414 grid auto margins: a negative']),
  ('B', 'M12 the forced cut fills the room (a block-end edge kept)', 'kin/blocklayout.kin',
   '                                  (bl-edge-end model brk box fstop))))))))',
   '                                  (bl-edge-end model brk box (fr-complete)))))))))',
   ['D1414 column flex breaks: a forced']),
  ('A', 'M13 no forced break inside an item that fits', 'kin/blocklayout.kin',
   '  (comment "(propagated, css-break-3 3.1.1).")\n  (if (> depth 16) (return 0))',
   '  (comment "(propagated, css-break-3 3.1.1).")\n  (if (> depth -1) (return 0))',
   ['D1414 column flex breaks: inside', 'D1414 column flex breaks: and between the lines', 'D1414 column flex breaks: and inside a block']),
]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/d1414'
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
            failing = [l.strip() for l in o if l.startswith('    D1414')]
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
