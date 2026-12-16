#!/usr/bin/env python3
"""D1768/D1769 mutants: each applied to kin/*.kin, emitted (stamp deleted, confirmed in gen/go),
the oracle Go driver built, then the kin and gen restored with `git checkout`.
    mutants.py apply NAME     apply one mutant to the kin source
    mutants.py list
"""
import sys, pathlib
R = pathlib.Path('/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a13e8d70c7f6e2e1a')
M = {
  # D1768: each carried piece of lowering state dropped at the split
  'owner': ('kin/pdfdl.kin',
            '^:mut ^I32 owner (cells-at st (pd-lower-owner))',
            '^:mut ^I32 owner (- (cells-at st (pd-lower-owner)) (+ 1 (cells-at st (pd-lower-owner))))'),
  'pagination': ('kin/pdfdl.kin',
            '^:mut ^I32 pagination (cells-at st (pd-lower-pagination))',
            '^:mut ^I32 pagination (- (cells-at st (pd-lower-pagination)) (cells-at st (pd-lower-pagination)))'),
  'wrote': ('kin/pdfdl.kin',
            '^:mut ^I32 wrote (cells-at st (pd-lower-wrote))\n        ^:mut ^I32 owner',
            '^:mut ^I32 wrote (- (cells-at st (pd-lower-wrote)) (cells-at st (pd-lower-wrote)))\n        ^:mut ^I32 owner'),
  'ctm': ('kin/emitloop.kin',
            '''    (pd-lower-run tape split (cells-len tape) height images tbase page patterns out forms
                  gbytes left widths tags xform pics st ctm)
    (let [^I32 wrote (pd-lower-end forms gbytes out st)]''',
            '''    (let [^Cells c2 (new-cells) ^Cells s2 (new-cells)]
      (pd-lower-begin s2 c2 left)
      (pd-lower-run tape split (cells-len tape) height images tbase page patterns out forms
                    gbytes left widths tags xform pics st c2))
    (let [^I32 wrote (pd-lower-end forms gbytes out st)]'''),
  'groups': ('kin/emitloop.kin',
            '''  (let [^I32 olen (cells-len out) ^:mut ^I32 open 0]
    (if (>= (pd-open-form forms) 0) (set open 1))''',
            '''  (pd-lower-end forms gbytes out st)
  (let [^I32 olen (cells-len out) ^:mut ^I32 open 0]
    (if (>= (pd-open-form forms) 0) (set open 1))'''),
  'out': ('kin/emitloop.kin',
            '''    (if (and (== hold 1) (== open 0)) (ep-hold-body head out held))
    (pd-lower-run tape split''',
            '''    (if (and (== hold 1) (== open 0)) (ep-hold-body head out held))
    (cells-drop out (quot olen 2))
    (pd-lower-run tape split'''),
  # D1769
  'hold-suffix': ('kin/emitloop.kin',
            '(cells-append suffix ops olen (- (cells-len ops) olen))',
            '(cells-append suffix ops (+ olen 1) (- (- (cells-len ops) olen) 1))'),
  'hold-head': ('kin/emitloop.kin',
            '''    (ep-copy head src)
    (ep-copy ops src)
    (return (dz-hold src''',
            '''    (ep-copy ops src)
    (return (dz-hold src'''),
  'hold-settled': ('kin/emitloop.kin',
            '(if (and (== hold 1) (== open 0)) (ep-hold-body head out held))',
            '(if (and (== hold 1) (>= open 0)) (ep-hold-body head out held))'),
}
if sys.argv[1] == 'list':
    print(' '.join(M)); sys.exit(0)
name = sys.argv[2]
f, old, new = M[name]
p = R / f
s = p.read_text()
assert s.count(old) == 1, (name, s.count(old))
p.write_text(s.replace(old, new))
print('applied', name, f)
