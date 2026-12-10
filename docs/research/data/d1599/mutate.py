#!/usr/bin/env python3
"""D1599 mutants: bake each into the tree, push a remote `engine` snapshot, restore.
usage: mutate.py <worktree> <outdir> [mutant ...]"""
import subprocess, sys, time, os
W, OUT = sys.argv[1], sys.argv[2]
MUTANTS = [
  ("m1-no-oof-transparency", "kin/para.kin",
   "  (if (!= cp (pa-object)) (return 0))\n  (if (== (pa-float-box facts model box) 1) (return 1))",
   "  (if (!= cp -99) (return 0))\n  (if (== (pa-float-box facts model box) 1) (return 1))"),
  ("m2-float-opaque", "kin/para.kin",
   "  (if (== (pa-float-box facts model box) 1) (return 1))\n  (return (pa-abs-box",
   "  (if (== (pa-float-box facts model box) 9) (return 1))\n  (return (pa-abs-box"),
  ("m3-abs-opaque", "kin/para.kin",
   "  (return (pa-abs-box facts model box)))",
   "  (return (- 0 (pa-abs-box facts model box))))"),
  ("m4-dispatch-on-edges-only", "kin/textpass.kin",
   "            (set transparent 1))",
   "            (set transparent marked))"),
]
only = sys.argv[3:]
lock = os.path.join(W, ".mutation-lock")
open(lock, "w").write("d1599\n")
try:
  for name, path, old, new in MUTANTS:
    if only and name not in only: continue
    p = os.path.join(W, path); src = open(p).read()
    assert src.count(old) == 1, name
    open(p, "w").write(src.replace(old, new))
    try:
      log = open(os.path.join(OUT, name + ".txt"), "w")
      subprocess.Popen([os.path.join(W, "kin/scripts/remote-gates"), "engine"], cwd=W, stdout=log, stderr=subprocess.STDOUT)
      t = time.time()
      while time.time() - t < 300:
        time.sleep(3)
        if "pushed ci-tmp" in open(os.path.join(OUT, name + ".txt")).read(): break
      print(name, "pushed", flush=True)
    finally:
      open(p, "w").write(src)
finally:
  os.remove(lock)
