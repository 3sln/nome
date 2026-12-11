#!/usr/bin/env python3
"""D1626/D1627 mutants: bake each into the tree, push a remote `engine` snapshot, restore.
usage: mutate.py <worktree> <outdir> [mutant ...]"""
import subprocess, sys, time, os
W, OUT = sys.argv[1], sys.argv[2]
MUTANTS = [
  ("m1-no-wrapper-breaks", "kin/layoutbreak.kin",
   "            (if (>= g 0)\n              (let [^I32 gel (bx-at boxes g (bf-el))]",
   "            (if (>= g 1000000000)\n              (let [^I32 gel (bx-at boxes g (bf-el))]"),
  ("m2-grid-keeps-breaks", "kin/layoutbreak.kin",
   "                    (cells-set out gb (bk-auto))\n                    (cells-set out (+ gb 1) (bk-auto))",
   "                    (cells-set out gb (cells-at out gb))"),
  ("m3-no-wrapper-inside", "kin/layoutbreak.kin",
   "                    (cells-set out (+ wb 2) ginside)",
   "                    (cells-set out (+ wb 2) (+ (bk-auto) (- ginside ginside)))"),
  ("m4-no-wrapper-page", "kin/flowpage.kin",
   "    (if (>= g 0) (return (bx-at boxes g (bf-el)))))",
   "    (if (>= g 1000000000) (return (bx-at boxes g (bf-el)))))"),
  ("m5-line-first-kept", "kin/round.kin",
   "        (do (if (and (== fp f0) (== fpage cbpage))\n              (return 0))",
   "        (do (if (== fp f0)\n              (return 0))"),
  ("m6-no-first-child", "kin/round.kin",
   "      (if (!= f0page cbpage)\n        (do (set fp f0)",
   "      (if (== f0page -100)\n        (do (set fp f0)"),
  ("m7-resumed-edge", "kin/round.kin",
   "            (set sb (+ (bl-edge-start model brk pbox (rd-sl-resumed fp f0))",
   "            (set sb (+ (bl-edge-start model brk pbox 1)"),
  ("m8-no-stretch-tables", "kin/projloop.kin",
   "    (rd-stretch-tables model facts boxes kids brk lines intr heights broot inline mode dir)\n",
   "\n"),
  ("m9-no-max-clamp", "kin/round.kin",
   "      (if (and (>= hi 0) (> want hi)) (set want hi))",
   "      (if (and (>= hi 0) (> want (* hi 1000))) (set want hi))"),
  ("m10-no-align-self", "kin/layoutfill.kin",
   "                  (if (>= tel 0)\n                    (cells-set model",
   "                  (if (>= tel 1000000000)\n                    (cells-set model"),
]
only = sys.argv[3:]
lock = os.path.join(W, ".mutation-lock")
open(lock, "w").write("d1626\n")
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
