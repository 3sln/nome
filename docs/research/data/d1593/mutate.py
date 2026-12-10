#!/usr/bin/env python3
"""D1593/D1594 mutants: bake each into the tree, push a remote `engine` snapshot, restore.
usage: mutate.py <worktree> <outdir>"""
import subprocess, sys, time, os
W, OUT = sys.argv[1], sys.argv[2]
MUTANTS = [
  ("m1-extra-ignores-annotations", "kin/ruby.kin",
   "  (if (<= annotations 0) (return half))\n  (if (> half annotations) (return (- half annotations)))\n  (return 0))",
   "  (return half))"),
  ("m2-base-keeps-leading", "kin/ruby.kin",
   "(cells-set metrics (+ at 2) (+ (cells-at metrics at) (cells-at metrics (+ at 1))))",
   "(cells-set metrics (+ at 2) (cells-at metrics (+ at 2)))"),
  ("m3-no-inlinify", "kin/layoutfill.kin",
   "(or (== pin (it-ruby)) (== (it-ruby-internal pin) 1))",
   "(== pin -99)"),
  ("m4-column-page-mode", "kin/ruby.kin",
   "  (if (== (rb-segment boxes b) 0) (return -1))\n  (let [^I32 n (bx-at boxes b (bf-count))",
   "  (if (== (rb-segment boxes b) 1) (return -1))\n  (let [^I32 n (bx-at boxes b (bf-count))"),
  ("m5-paragraph-lh-kept", "kin/textpass.kin",
   "      (if (== (rb-base-block boxes up b) 1)\n        (set lh",
   "      (if (== (rb-base-block boxes up b) 9)\n        (set lh"),
]
only = sys.argv[3:]
lock = os.path.join(W, ".mutation-lock")
open(lock, "w").write("d1593\n")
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
