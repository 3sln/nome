#!/usr/bin/env python3
"""D1452 mutants: bake a group into a private copy of the tree's kin, build the
probe (the engine rows' own helpers over the generated Go), run every case,
restore. usage: mutate.py A|B|C"""
import sys, subprocess, pathlib, os
D = pathlib.Path('/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1452')
W = D / 'muttree'
BL, GN, FV = W / 'kin/blocklayout.kin', W / 'kin/generated.kin', W / 'kin/formvalue.kin'
M = {
 'A': [
  ('M1 a finished item keeps its specified height', BL,
   '''            (cells-set frags (+ (* pf (fr-stride)) (ff-block-size)) 0)''',
   '''            (cells-set frags (+ (* pf (fr-stride)) (ff-block-size)) (fr-at frags pf (ff-block-size)))'''),
  ('M2 a column never mirrored', BL,
   '''        (if (== wrap 2)
          (bl-col-wrap-reverse''',
   '''        (if (== wrap 9)
          (bl-col-wrap-reverse'''),
  ('M5 no placeholder generated', GN,
   '''                (if (and (> n 0) (< (+ at 2) (cells-len pgen)))''',
   '''                (if (and (> n 99) (< (+ at 2) (cells-len pgen)))'''),
 ],
 'B': [
  ('M3 a column mirrors border boxes', BL,
   '''                                                    right)))
                                 left))))''',
   '''                                                    (* 0 right))))
                                 (* 0 left)))))'''),
  ('M4 a row mirrors border boxes', BL,
   '''                                                              rfoot)))
                                         rhead))))''',
   '''                                                              (* 0 rfoot))))
                                         (* 0 rhead)))))'''),
  ('M6 no ::placeholder declarations', GN,
   '''                          (do (if (== (sv-at pp r (vf-el)) el)''',
   '''                          (do (if (== (sv-at pp r (vf-el)) -5)'''),
  ('M8 a number input takes none', FV,
   '''(and (!= kind 15) (!= kind 16))''', '''(and (!= kind 15) (!= kind 99))'''),
 ],
 'C': [
  ('M7 line breaks kept', FV,
   '''(if (and (!= ch 10) (!= ch 13)) (cells-push out ch))''', '''(cells-push out ch)'''),
  ('M9 a textarea with text still shows it', FV,
   '''         (if (> (node-at nodes c (nf-span)) 0) (return 0))''', ''''''),
 ],
}
group = sys.argv[1]
lock = W / '.mutation-lock'
assert not lock.exists(), 'mutation lock held'
lock.write_text('d1452')
files = (BL, GN, FV)
saved = {p: p.read_text() for p in files}
try:
    for name, p, old, new in M[group]:
        t = p.read_text(); assert t.count(old) == 1, name; p.write_text(t.replace(old, new))
    env = dict(os.environ, W=str(W))
    subprocess.run(['sh', str(D / 'probe/build2.sh'), str(D / ('probe/mut' + group))], check=True, env=env)
finally:
    for p, t in saved.items(): p.write_text(t)
    lock.unlink()
out = subprocess.run([str(D / ('probe/mut' + group))], stdin=open(D / 'final.tsv'), capture_output=True, text=True).stdout
(D / ('mut' + group + '.out')).write_text(out)
print('built and ran', group)
