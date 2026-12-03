"""D1457 mutants: bake a group into a private copy of the tree's kin, build the
probe over the generated Go, run every case (final.tsv), restore nothing in the
worktree (the copy is private). usage: mutate.py A|B|C"""
import os, pathlib, shutil, subprocess, sys
R = pathlib.Path.cwd()
W = R / '.cache/d1457/muttree'
BL, RD, FL = 'kin/blocklayout.kin', 'kin/round.kin', 'kin/formlayout.kin'
M = {
 'A': [
  ('M1 a percentage under a stretched item is never kept', BL,
   '(== (bit-and pend 5) 5)', '(== (bit-and pend 5) 99)'),
  ('M4 a band split again below r0 resumes its row as started', BL,
   '''                            (if (== wrow r0)
                              (set wsin ginside))''',
   '''                            (if (== wrow r0)
                              (set wsin ginside))
                            (if (== wrow gsplit)
                              (set wsin ginside))'''),
  ('M5 the walk ignores the at-top box', BL,
   '(if (!= (bl-top-box tokens boxes) box) (return 0))', '(return 0)'),
  ('M8 no arrow room', FL,
   '(if (== (fl-text-inset boxes nodes attrs text t rows box) 0) (return 0))) (return 768))',
   '(if (== (fl-text-inset boxes nodes attrs text t rows box) 0) (return 0))) (return 0))'),
 ],
 'B': [
  ('M2 the item does not keep its size', BL,
   '        (cells-set model (+ (* box (bm-stride)) (bm-max-block)) inner)))',
   '        (cells-set model (+ (* box (bm-stride)) (bm-max-block)) hi)))'),
  ('M6 a walk never stops before an avoid first child', BL,
   '''  (if (<= ksize pageroom) (return 0))
  (if (<= (bl-break-at brk kid (bl-inside)) -1173001) (return 0))''',
   '''  (if (<= ksize 2000000000) (return 0))
  (if (<= (bl-break-at brk kid (bl-inside)) -1173001) (return 0))'''),
  ('M9 the arrow room ignores appearance', FL,
   '(if (== (fl-text-inset boxes nodes attrs text t rows box) 0) (return 0))) (return 768))',
   '(if (== (fl-text-inset boxes nodes attrs text t rows box) 99) (return 0))) (return 768))'),
 ],
 'C': [
  ('M3 a kept percentage does not keep its children\'s', BL,
   '''          (if (== (sz-is-auto (cells-at model (+ (* box (bm-stride)) (bm-block-pct)))) 0)
            (set kpend 5)''',
   '''          (if (== (sz-is-auto (cells-at model (+ (* box (bm-stride)) (bm-block-pct)))) 99)
            (set kpend 5)'''),
  ('M7 a child that broke before its first child is not moved whole', BL,
   '''    (if (== to from)
      (if (and (== (fr-at frags to (ff-break)) 0)''',
   '''    (if (== to (- from 1))
      (if (and (== (fr-at frags to (ff-break)) 0)'''),
  ('M10 a wrapping row is not laid out again', BL,
   '''  (if (>= (bm-at model box (bm-flex-dir)) 2) (return 0))
  (return 2))''',
   '''  (if (>= (bm-at model box (bm-flex-dir)) 2) (return 0))
  (if (!= (bm-at model box (bm-flex-wrap)) 0) (return 0))
  (return 2))'''),
 ],
}
group = sys.argv[1]
if W.exists():
    shutil.rmtree(W)
W.mkdir(parents=True)
for d in ('kin', 'host', 'gen'):
    shutil.copytree(R / d, W / d, symlinks=True)
shutil.copy(R / 'bb.edn', W / 'bb.edn')
link = W.parent / 'kin'
if not link.exists():
    link.symlink_to(R.parent.parent.parent.parent / 'kin')
for name, f, old, new in M[group]:
    p = W / f
    t = p.read_text()
    assert t.count(old) == 1, name
    p.write_text(t.replace(old, new))
env = dict(os.environ, W=str(W), GOCACHE=str(R / '.cache/go-build'))
out = R / f'.cache/d1457/mut{group}'
subprocess.run(['sh', str(R / 'scratchpad/d1457/probe/build.sh'), str(out)], check=True, env=env)
print('\n'.join(n for n, *_ in M[group]))
subprocess.run([sys.executable, str(R / 'scratchpad/d1457/cmp.py'), str(out)])
