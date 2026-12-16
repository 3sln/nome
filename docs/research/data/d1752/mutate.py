"""mutate.py NAME: apply mutant NAME to the worktree's kin sources (restore with
git checkout -- kin/round.kin kin/blocklayout.kin gen)."""
import sys
W = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a9cce027a93644cad/'
M = {
    # m1: a float read at its FIRST placement only (the band index's gap)
    'm1': ('kin/round.kin', '''              (let [^I32 fp fp0]''', '''              (let [^I32 fp (rd-bix-first ix f)]'''),
    # m2: a float a fresh page holds moves whole again
    'm2': ('kin/blocklayout.kin', '''        (if (== (bk-avoids (bl-break-at brk kid (bl-inside)) kind) 1)
          (return 0))
        (if (== (bk-avoids (bl-break-at brk box''', '''        (if (>= 1 0)
          (return 0))
        (if (== (bk-avoids (bl-break-at brk box'''),
    # m8: every placement of every float listed (no block-container test)
    'm8': ('kin/round.kin', '''    (if (or (== (bx-at boxes b (bf-inner)) (it-flow))
            (== (bx-at boxes b (bf-inner)) (it-flow-root)))
      (return 1))''', '''    (if (>= 1 0)
      (return 1))'''),
    # m7: a flex/grid/table float breaks too
    'm7': ('kin/blocklayout.kin', '''    (do (if (and (!= (bx-at boxes kid (bf-inner)) (it-flow))
                 (!= (bx-at boxes kid (bf-inner)) (it-flow-root)))
          (return 0))''', '''    (do (if (and (!= (bx-at boxes kid (bf-inner)) (it-flow))
                 (== 1 0))
          (return 0))'''),
    # m3: no orphans/widows test before breaking
    'm3': ('kin/blocklayout.kin', '''  (if (== (bl-illegal-within frags brk lines tokens from g kind) 1) (return 1))''', '''  (if (== (bl-illegal-within frags brk lines tokens from g kind) 9) (return 1))'''),
    # m4: no parent break-inside test
    'm4': ('kin/blocklayout.kin', '''        (if (== (bk-avoids (bl-break-at brk box (bl-inside)) kind) 1)
          (return 0))))''', '''        (if (== (bk-avoids (bl-break-at brk box (bl-inside)) kind) 9)
          (return 0))))'''),
    # m5: a float that came back complete is not deferred whole
    'm5': ('kin/blocklayout.kin', '''  (if (== (fr-at frags g (ff-break)) (fr-complete)) (return 1))''', '''  (if (== (fr-at frags g (ff-break)) 99) (return 1))'''),
    # m6: the float's rest listed on the first placement's page only
    'm6': ('kin/round.kin', '''              (if (== (rd-is-float facts model b) 1)
                (do (rd-bix-bump ix (+ (+ foff (rd-fp-at placed i (rd-fp-page))) 1))''', '''              (if (and (== (rd-is-float facts model b) 1) (== (cells-at ix (+ (cells-at ix 3) b)) i))
                (do (rd-bix-bump ix (+ (+ foff (rd-fp-at placed i (rd-fp-page))) 1))'''),
}
f, old, new = M[sys.argv[1]]
s = open(W + f).read()
assert s.count(old) == 1, (sys.argv[1], s.count(old))
open(W + f, 'w').write(s.replace(old, new))
print('applied', sys.argv[1])
