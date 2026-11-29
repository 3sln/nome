#!/usr/bin/env python3
"""D1401 mutants: each must turn its gate RED (`svg b19` engine rows, or the
svgout `filters` fixture). Restores sources in finally."""
import os, subprocess, sys
from pathlib import Path
R = Path(__file__).resolve().parents[2]
ENGINE = ['kin/scripts/cap', '1800', 'kin/scripts/engine', 'svg b19', '-v']
SVGOUT = ['kin/scripts/cap', '1800', 'bb', 'svgout', '--only', 'filters']
M = [
 ('feImage not moved to the subregion', 'kin/svgpaint.kin', '(sv-matrix translation 65536 0 0 65536 sx sy)', '(sv-matrix translation 65536 0 0 65536 0 0)', ENGINE),
 ('feImage tape not rendered', 'kin/filtergraph.kin', '(if (>= (rdl-render body faces data rows bgbase dpi w h left top image budget) 0)', '(if (< (rdl-render body faces data rows bgbase dpi w h left top image budget) 0)', ENGINE),
 ('feImage href not bound in an image', 'kin/svgresolve.kin', '(return (sd-is text (node-at nodes el (nf-start)) (node-at nodes el (nf-span)) (sn-fe-image))))', '(return 0))', ENGINE),
 ('paint-server FillPaint ignored', 'kin/filtergraph.kin', '(if (and (== code -5) (== fill 1))', '(if (and (== code -5) (== fill 2))', ENGINE),
 ('pattern form refused on the island', 'kin/rasterdl.kin', '(if (< (rdl-pattern-form tape at next faces data rows bgbase matrix clips clip alpha blend depth pixels budget) 0)', '(if (> 1 0)', ENGINE),
 ('pattern cells stepped along x only', 'kin/rasterdl.kin', '(rdl-matrix paint 65536 65536 (* i cw) (* j ch))', '(rdl-matrix paint 65536 65536 (* i cw) (* i ch))', ENGINE),
 ('unused Forms kept', 'kin/svgimage.kin', '(do (cells-set rows (+ (* id stride) 1) 0) (set dropped (+ dropped 1)))', '(set dropped (+ dropped 1))', ENGINE),
 ('ancestors of a scope not candidates', 'kin/svgimage.kin', '(do (cells-set filtered id 1) (set changed 1))', '(set changed 0)', ENGINE),
 ('backdrop url() skipped', 'kin/filterpaint.kin', '            (if (== kind 10)\n              (let [^I32 size (cells-at program (+ (* i 5) 1)) ^Cells input (new-cells) ^Cells output (new-cells)', '            (if (== kind 99)\n              (let [^I32 size (cells-at program (+ (* i 5) 1)) ^Cells input (new-cells) ^Cells output (new-cells)', ENGINE),
 ('no graph exported to SVG', 'kin/svgfilter.kin', '    (if (> (cells-len offsets) 0) (return 0))\n    (while (< i (cells-at g (+ at 7)))', '    (if (>= (cells-len offsets) 0) (return 0))\n    (while (< i (cells-at g (+ at 7)))', SVGOUT),
 ('lighting exported to SVG', 'kin/svgfilter.kin', '        (if (or (< kind 1) (> kind 13)) (return 0))', '        (if (or (< kind 1) (> kind 16)) (return 0))', SVGOUT),
]
M = [m for m in M if not os.environ.get('ONLY') or m[0] == os.environ['ONLY']]
env = dict(os.environ, GOCACHE=str(R / '.cache/go-build'), NOME_REQUIRE_TOOLS='1')
lock = R / '.mutation-lock'
lock.write_text('d1401\n')
(R / 'docs/research/data/d1401').mkdir(parents=True, exist_ok=True)
out = open(R / 'docs/research/data/d1401/mutations.txt', 'a')
try:
    for name, f, old, new, gate in M:
        p = R / f; orig = p.read_text()
        assert orig.count(old) == 1, name
        try:
            p.write_text(orig.replace(old, new))
            r = subprocess.run(gate, cwd=R, env=env, capture_output=True, text=True)
            text = r.stdout + r.stderr
            fails = [l.strip() for l in text.splitlines() if 'FAIL' in l or l.startswith('    svg b19')]
            line = '%s: %s rc=%d %s' % (name, 'RED' if (r.returncode != 0 or fails) else 'SURVIVED', r.returncode, ' | '.join(fails[:3])[:400])
        finally:
            p.write_text(orig)
        print(line, flush=True); out.write(line + '\n'); out.flush()
finally:
    lock.unlink()
