#!/usr/bin/env python3
"""D1605/D1606 mutants: bake each into the tree, push a remote `engine` snapshot, restore.
usage: mutate.py <worktree> <outdir> [mutant ...]"""
import subprocess, sys, time, os
W, OUT = sys.argv[1], sys.argv[2]
MUTANTS = [
  ("m1-no-line-end-transparency", "kin/lines.kin",
   "            (if (and (> k start) (== (ln-hangs-at text lx css core (- k 1)) 1))\n              (set e k)",
   "            (if (and (> k start) (== (ln-hangs-at text lx css core (- k 1)) 9))\n              (set e k)"),
  ("m2-painted-unmarked", "kin/textpass.kin",
   "            (hg-index cps buf hangable lx)\n            (tp-mark-transparent facts model cps owner lx)\n            (tp-mark-transparent facts model cps owner painted)",
   "            (hg-index cps buf hangable lx)\n            (tp-mark-transparent facts model cps owner lx)"),
  ("m3-drawn-end-unmoved", "kin/lines.kin",
   "              (if (and (> k from) (== (ln-render-hangs text controls (- k 1)) 1))",
   "              (if (and (> k from) (== (ln-render-hangs text controls (- k 1)) 9))"),
  ("m4-float-not-marked", "kin/textpass.kin",
   "                   (or (== (pa-float-box facts model (cells-at owner i)) 1)",
   "                   (or (== (pa-float-box facts model (cells-at owner i)) 9)"),
  ("m5-no-drawn-anchor", "kin/textpass.kin",
   "                      (if (== known 1)\n                        (if (== rtl 1)",
   "                      (if (== known 9)\n                        (if (== rtl 1)"),
  ("m6-no-band", "kin/textpass.kin",
   "                          ^I32 lxx (+ (+ x0 (cells-at bstart aline))",
   "                          ^I32 lxx (+ (+ x0 0)"),
  ("m7-no-stretch", "kin/textpass.kin",
   "                      (if (== (pa-run-extent-v cps buf out owner ab aline lxx stretch vis ext) 1)",
   "                      (if (== (pa-run-extent-v cps buf out owner ab aline lxx -1 vis ext) 1)"),
  ("m8-rtl-as-ltr", "kin/textpass.kin",
   "                          (bm-set-anchor model ab aline (- (+ x0 avail) x))",
   "                          (bm-set-anchor model ab aline (- x x0))"),
  ("m9-no-end-fallback", "kin/textpass.kin",
   "(if (== rtl 1) (set x lxx) (set x (+ lxx drawn)))",
   "(if (== rtl 1) (set x lxx) (set x (+ lxx (- drawn drawn))))"),
]
only = sys.argv[3:]
lock = os.path.join(W, ".mutation-lock")
open(lock, "w").write("d1605\n")
try:
  for name, path, old, new in MUTANTS:
    if only and name not in only: continue
    p = os.path.join(W, path); src = open(p).read()
    assert src.count(old) == 1, name
    open(p, "w").write(src.replace(old, new))
    try:
      subprocess.run([os.path.join(W, "kin/scripts/emit")], cwd=W, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True)
      log = open(os.path.join(OUT, name + ".txt"), "w")
      subprocess.Popen([os.path.join(W, "kin/scripts/remote-gates"), "engine"], cwd=W, stdout=log, stderr=subprocess.STDOUT)
      t = time.time()
      while time.time() - t < 300:
        time.sleep(3)
        if "pushed ci-tmp" in open(os.path.join(OUT, name + ".txt")).read(): break
      print(name, "pushed", flush=True)
    finally:
      open(p, "w").write(src)
  subprocess.run([os.path.join(W, "kin/scripts/emit")], cwd=W, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True)
finally:
  os.remove(lock)
