#!/usr/bin/env python3
"""D1449 mutants: bake a group into kin, build the probe, run every case, restore.
usage: mutate.py A|B"""
import sys, subprocess, pathlib
W = pathlib.Path('/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a364a10c7e7ce0732')
D = pathlib.Path('/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1449')
BL, TP = W / 'kin/blocklayout.kin', W / 'kin/textpass.kin'
M = {
 'A': [
  ('M1 no forced split in a row', BL, '''  (if (== inside 1) (return 0))
  (if (== wants 1) (return 0))''', '''  (if (>= inside 0) (return 0))
  (if (== wants 1) (return 0))'''),
  ('M3 column lines never moved', BL, '''  (comment "1 where `align-content` widens or moves some line.")''', '''  (comment "1 where `align-content` widens or moves some line.")
  (if (>= total 0) (return 0))'''),
  ('M5 never at top below an edge', BL, '''  (if (>= prev 0) (return 0))
  (if (< room pageroom) (return 0))''', '''  (if (>= prev -1) (return 0))
  (if (< room pageroom) (return 0))'''),
  ('M7 no central baseline for a lineless inline-block', TP, '''            (if (!= (ut-text-orientation t rows el) 2)
              (do (set iasc''', '''            (if (== (ut-text-orientation t rows el) 99)
              (do (set iasc'''),
 ],
 'B': [
  ('M2 no split of a later line', BL, '''                          (if (== (bl-row-forced-wants boxes kids facts brk model frags
                                                       kidbuf kmark count fl room pageroom
                                                       0 0) 1)''', '''                          (if (== (bl-row-forced-wants boxes kids facts brk model frags
                                                       kidbuf kmark count fl room pageroom
                                                       0 0) 2)'''),
  ('M4 no align-content offset', BL, '''  (if (== offset 1)
    (return (ca-content-offset nlines total inner align which)))''', '''  (if (== offset 1)
    (return 0))'''),
  ('M6 author-height column still short', BL, '''          (if (!= h hown)
            (bl-tok-set tokens''', '''          (if (!= h -7)
            (bl-tok-set tokens'''),
  ('M8 a forced-only split fills the room', BL, '''                        (if (== fstopped 1)
                          (if (== fonly 0) (set ftall frowroom)))''', '''                        (if (== fstopped 1)
                          (if (>= fonly 0) (set ftall frowroom)))'''),
 ],
}
group = sys.argv[1]
lock = W / '.mutation-lock'
assert not lock.exists(), 'mutation lock held'
lock.write_text('d1449')
saved = {p: p.read_text() for p in (BL, TP)}
try:
    for name, p, old, new in M[group]:
        t = p.read_text(); assert t.count(old) == 1, name; p.write_text(t.replace(old, new))
    subprocess.run(['sh', str(D / 'probe/build.sh'), str(D / ('probe/mut' + group))], check=True)
finally:
    for p, t in saved.items(): p.write_text(t)
    lock.unlink()
cases = b''.join((D / f).read_bytes() for f in ('cases.tsv', 'c4.tsv', 'c5.tsv'))
out = subprocess.run([str(D / ('probe/mut' + group))], input=cases, stdout=subprocess.PIPE, check=True).stdout
(D / ('mut' + group + '.out')).write_bytes(out)
print('mutants', group, [m[0] for m in M[group]])
