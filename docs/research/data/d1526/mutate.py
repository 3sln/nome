#!/usr/bin/env python3
# mutate.py: D1526's mutants, each baked into the worktree, emitted and run
# through the Go arm of `bb unit` (full suite); the file is always restored.
import subprocess, sys, json, os
R = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ac61f41b1cb63fb8b'
S = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1526'
MUTANTS = [
  ('M1 su-fill writes id 0', 'kin/substitute.kin',
   '(cells-push rows (cells-at seen (+ trec 3))))', '(cells-push rows 0))'),
  ('M2 sy-copy drops the id', 'kin/styleshare.kin',
   '(cells-set rows (+ o 3) (cells-at rows (+ i 3)))', '(cells-set rows (+ o 3) 0)'),
  ('M3 kw-id does not fold', 'kin/kwtable.kin',
   """                (do (if (!= (kw-fold (blob-u8 b (+ from k)))
                            (kw-word-byte table w k))""",
   """                (do (if (!= (blob-u8 b (+ from k))
                            (kw-word-byte table w k))"""),
  ('M4 kw-of-id off by one id', 'kin/kwtable.kin',
   '(return (kw-words-at 0 (+ (kw-words-at 0 1) (+ (* table (kw-words-at 0 2)) id)))))',
   '(return (kw-words-at 0 (+ (kw-words-at 0 1) (+ (* table (kw-words-at 0 2)) (- id 1))))))'),
  ('M5 the intern record keeps a stale id', 'kin/substitute.kin',
   '(if (< (cells-at seen (+ trec 3)) 0)', '(if (< (cells-at seen (+ trec 3)) -5)'),
  ('M6 decoration-line single word as overline', 'kin/textpass.kin',
   '(if (== one 0) (return 1))', '(if (== one 0) (return 2))'),
  ('M7 ul-word reads a sparse slot as dense', 'kin/usedtext.kin',
   """  (if (>= slot 125)
    (let [^I32 at (cells-at rows i)]
      (return (kw-index t at (+ at (cells-at rows (+ i 1))) table))))
  (return (kw-of-id table (cells-at rows (+ i 3)))))""",
   """  (return (kw-of-id table (cells-at rows (+ i 3)))))"""),
  ('M8 mg-row-initial writes id 0', 'kin/margin.kin',
   '(cells-push rows (cells-at icache (+ (* slot 3) 2)))', '(cells-push rows 0)'),
]
only = sys.argv[1:]
res = []
for name, path, old, new in MUTANTS:
    if only and name.split()[0] not in only: continue
    p = os.path.join(R, path)
    orig = open(p).read()
    assert orig.count(old) == 1, name
    try:
        open(p, 'w').write(orig.replace(old, new))
        env = dict(os.environ, GOCACHE=R + '/.cache/go-build')
        e = subprocess.run(['kin/scripts/emit'], cwd=R, capture_output=True, text=True, env=env)
        if e.returncode != 0:
            res.append((name, 'EMIT-FAIL')); print(name, 'EMIT-FAIL', e.stderr[-500:], flush=True); continue
        u = subprocess.run(['sh', S + '/gounit.sh'], capture_output=True, text=True, env=env)
        fails = [l for l in u.stdout.splitlines() if l.startswith('--- FAIL') or l.startswith('FAIL\t')]
        verdict = 'RED' if (u.returncode != 0) else 'SURVIVED'
        res.append((name, verdict, fails[:6]))
        print(name, verdict, fails[:6], flush=True)
    finally:
        open(p, 'w').write(orig)
env = dict(os.environ, GOCACHE=R + '/.cache/go-build')
subprocess.run(['kin/scripts/emit'], cwd=R, capture_output=True, text=True, env=env)
json.dump(res, open(S + '/mutants.json', 'w'), indent=1)
print('done')
