#!/usr/bin/env python3
"""B16 mutants: each baked into the tree, its gate run, the file restored.

    kin/scripts/b16-mutations.py [NAME-PREFIX]

RED = the gate exits non-zero and (for `engine`) a failing row's name starts
with the mutant's filter. Results go to docs/research/data/d1383/mutations.txt
(the D-row's data directory; renamed at landing if the number moves).
"""
import os, subprocess, sys
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)

# (name, gate, engine filter or None, file, old, new)
MUTANTS = [
  ('M1 L4 never substitutes a mirroring glyph', 'shape', None, 'kin/shape.kin',
   '        (if (and (>= m 0) (> (glyph-for b m) 0))',
   '        (if (and (>= m 99999999) (> (glyph-for b m) 0))'),
  ('M2 rtlm reaches every glyph, a substituted mirror too', 'shape', None, 'kin/shape.kin',
   '            (sh-add-forced b tbl ls 1920232557 0 (sh-mask-rtlm) want out where))))) ; rtlm',
   '            (sh-add-forced b tbl ls 1920232557 0 (sh-mask-global) want out where))))) ; rtlm'),
  ('M3 a mirror the font lacks is substituted anyway', 'shape', None, 'kin/shape.kin',
   '        (if (and (>= m 0) (> (glyph-for b m) 0))',
   '        (if (and (>= m 0) (> (glyph-for b m) -1))'),
  ('M4 no rtlm in a right-to-left run', 'shape', None, 'kin/shape.kin',
   '      (if (== mir 1)\n        (do (sh-add-forced b tbl ls 1920232545',
   '      (if (== mir 7)\n        (do (sh-add-forced b tbl ls 1920232545'),
  ('M5 the generator drops BEST FIT pairs', 'tables', None, 'kin/scripts/mirrorglyph.py',
   '    rows[cp] = mirror\n',
   '    if "[BEST FIT]" not in note:\n        rows[cp] = mirror\n'),
  ('M6 a CID-keyed glyph reads the Top DICT\'s Private DICT', 'cff', None, 'kin/cff.kin',
   '      (if (>= fd 0)\n        (do (set lsub (cz-fd-private b st fd 0))',
   '      (if (>= fd 9999)\n        (do (set lsub (cz-fd-private b st fd 0))'),
  ('M7 a Font DICT\'s nominal width is its default width', 'cff', None, 'kin/cff.kin',
   '            (if (== field 1) (set op 21))',
   '            (if (== field 1) (set op 20))'),
  ('M8 an FDSelect range ends one glyph late', 'cff', None, 'kin/cff.kin',
   '(< g (cz-u16 b (+ r 3))))',
   '(<= g (cz-u16 b (+ r 3))))'),
  ('M9 a scaled component offset is not scaled', 'outline', None, 'kin/outline.kin',
   '                    (if (and (!= (bit-and fl (og-scaled-offset)) 0)',
   '                    (if (and (!= (bit-and fl (og-scaled-offset)) 99)'),
  ('M10 a sheared component loses its scale01', 'outline', None, 'kin/outline.kin',
   '                          ^I32 nb (og-mul mb ka md kb)',
   '                          ^I32 nb (og-mul mb ka md 0)'),
  ('M11 a nested transform is the component\'s alone', 'outline', None, 'kin/outline.kin',
   '                          ^I32 nd (og-mul mb kc md kd)',
   '                          ^I32 nd kd'),
  ('M12 a vertical stroke is windowed by its extent again', 'engine', 'B16 vertical', 'kin/dlbuild.kin',
   '    (if (and (>= to 0) (>= bands 0))\n      (let [^I32 li (db-stroke-line',
   '    (if (and (>= to 0) (>= bands 99999999))\n      (let [^I32 li (db-stroke-line'),
  ('M13 only vertical-lr records its line bands', 'engine', 'B16 vertical', 'kin/textpass.kin',
   '  (if (== (cells-len orient) 0) (return 0))\n  (return 1))',
   '  (if (== (cells-len orient) 0) (return 0))\n  (if (== (ut-writing-mode t rows el) (wm-vertical-lr)) (return 1))\n  (return 0))'),
  ('M14 a shared cluster is not noticed', 'engine', 'B16', 'kin/textpass.kin',
   '              (if (== c last) (return 1))',
   '              (if (== c last) (return 0))'),
]

only = sys.argv[1] if len(sys.argv) > 1 else ''
out = repo / 'docs/research/data/d1383'
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for name, gate, filt, path, old, new in MUTANTS:
        if not name.startswith(only):
            continue
        p = Path(path)
        orig = p.read_bytes()
        text = orig.decode()
        assert text.count(old) == 1, name
        try:
            p.write_text(text.replace(old, new, 1))
            cmd = ['kin/scripts/cap', '1800', 'bb', gate]
            if gate == 'engine':
                cmd += ['', '-v']
            env = dict(os.environ, NOME_REQUIRE_TOOLS='1')
            r = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, env=env)
            o = r.stdout.decode(errors='replace').splitlines()
            if filt:
                bad = [l.strip() for l in o if l.startswith('    ' + filt)]
            else:
                bad = [l.strip() for l in o if 'FAIL' in l or l.startswith('    ')][:4]
            red = r.returncode != 0 and (bad or not filt)
            tail = ' | '.join(bad[:3]) or ' | '.join(o[-3:])
            results.append('%s [%s]: %s -- rc=%d; %s' % (name, gate, 'RED' if red else 'SURVIVED',
                                                     r.returncode, tail[:400]))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
(out / ('mutations%s.txt' % ('-' + only.split()[0] if only else ''))).write_text('\n'.join(results) + '\n')
