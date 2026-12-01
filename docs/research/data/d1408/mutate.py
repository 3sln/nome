#!/usr/bin/env python3
"""D1408 mutants: each applied alone, its gate run, the source restored."""
import subprocess, os, sys
from pathlib import Path
R = Path(__file__).resolve().parents[4]
os.chdir(R)
env = dict(os.environ, GOCACHE=str(R / '.cache/go-build'), NOME_REQUIRE_TOOLS='1')
M = [
 ('M1 pw-channel truncates', 'kin/pdfwrite.kin', '(quot (+ (* v 20000) 255) 510)', '(quot (* v 20000) 510)', ['bb', 'unit']),
 ('M2 pw-channel three places', 'kin/pdfwrite.kin', '(set place (quot place 10)))))))', '(set place (quot place 10))\n              (if (< place 10) (set rest 0)))))))', ['bb', 'unit']),
 ('M3 pd-channel over 256', 'kin/pdfdl.kin', '  (pw-channel out b)\n  (return 0))', '  (pw-real out b 8)\n  (return 0))', ['bb', 'engine', 'D1408', '-v']),
 ('M4 svg state alpha over 256', 'kin/pdfsvgstate.kin', '(ps-word out 8) (pw-channel out a)', '(ps-word out 8) (pw-real out a 8)', ['bb', 'engine', 'D1408', '-v']),
 ('M5 gradient stop 16.16', 'kin/pdfgradient.kin', '(pw-channel out c) (pg-word out 1))', '(pw-real out (* c 257) 16) (pg-word out 1))', ['bb', 'engine', 'linearRGB', '-v']),
 ('M6 acroform DA over 256', 'kin/acroform.kin', '    (pw-channel out b)\n    (return 0)))', '    (pw-real out b 8)\n    (return 0)))', ['bb', 'engine', 'D1408', '-v']),
]
lock = R / '.mutation-lock'
assert not lock.exists(), 'mutation lock held'
lock.write_text('D1408\n')
out = open(R / 'docs/research/data/d1408/mutations-run.txt', 'w')
try:
    for name, f, old, new, gate in M:
        p = R / f; src = p.read_text()
        assert src.count(old) == 1, (name, src.count(old))
        try:
            m = src.replace(old, new)
            if 'pdfsvgstate' in f: m = m.replace('[pw-int pw-channel pw-ref]', '[pw-int pw-channel pw-real pw-ref]')
            p.write_text(m)
            r = subprocess.run(['kin/scripts/cap', '1200'] + gate, capture_output=True, text=True, env=env)
            text = r.stdout + r.stderr
            red = r.returncode != 0 or 'FAIL' in text
            fails = [l.strip() for l in text.splitlines() if l.startswith('    ') and not l.startswith('      ')][:6]
            out.write(f"{name}: {'RED' if red else 'SURVIVED'} (rc {r.returncode}) {' | '.join(fails)}\n"); out.flush()
        finally:
            p.write_text(src)
finally:
    lock.unlink()
out.write('DONE\n'); out.close()
