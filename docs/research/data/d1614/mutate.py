#!/usr/bin/env python3
"""D1605/D1606 mutants: bake each into the tree, push a remote `engine` snapshot, restore.
usage: mutate.py <worktree> <outdir> [mutant ...]"""
import subprocess, sys, time, os
W, OUT = sys.argv[1], sys.argv[2]
MUTANTS = [
  ("m1-overflow-only-justify", "kin/para.kin",
   "      (if (> (ln-line-width out i) room) (set a (ln-start))))",
   "      (if (or (== a (ln-justify)) (> (rem (quot align 4) 8) 0))\n        (if (> (ln-line-width out i) room) (set a (ln-start)))))"),
  ("m2-no-climb", "kin/round.kin",
   "        (do (if (>= (fr-first-of frags p) 0) (return p))",
   "        (do (if (>= (fr-first-of frags p) 0) (return own))"),
  ("m3-climb-past-cb", "kin/round.kin",
   "            (if (== p cb) (return own))",
   "            (if (== p (- cb 100000)) (return own))"),
  ("m4-drawn-horizontal-only", "kin/textpass.kin",
   "        (tp-abs-anchors-drawn facts model cps buf out owner levels x0 align prtl\n                              avail indent bstart bavail)",
   "        (if (== (ut-writing-mode t rows el) (wm-horizontal-tb)) (tp-abs-anchors-drawn facts model cps buf out owner levels x0 align prtl\n                              avail indent bstart bavail))"),
  ("m5-no-frame-y", "kin/round.kin",
   "                                  (set hb (+ fy fib))",
   "                                  (set hb fib)"),
  ("m6-lr-from-right", "kin/round.kin",
   "                                    (do (set hi (+ fx fbb)) (set hd (wm-ltr)))",
   "                                    (do (set hi (+ (- pw (+ fx fw)) fbb)) (set hd (wm-rtl)))"),
]
only = sys.argv[3:]
lock = os.path.join(W, ".mutation-lock")
open(lock, "w").write("d1614\n")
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
