#!/usr/bin/env python3
# D1882/D1883 mutants: each applied alone, run through its gate, restored.
import os, subprocess, sys, pathlib
repo = pathlib.Path('/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-aa38fbb8911f147c4')
os.chdir(repo)
env = dict(os.environ, GOCACHE=str(repo / '.cache/go-build'))
out = pathlib.Path(sys.argv[1])
only = sys.argv[2:]

M = [
  ('L1-byel-kept', 'kin/substitute.kin',
   '(do (cells-drop byel 0) (cells-trim byel))', '(do (cells-trim byel))', ['bb', 'limits', 'memory']),
  ('L2-key-copies', 'kin/substitute.kin',
   '(if (== (bytes-at table b) (ut-mixed-mark)) (set mixed 1))', '(set mixed 1)', ['bb', 'limits', 'memory']),
  ('L3-disp-kept', 'host/go/nome/document.go',
   'if d.lazyMarks == nil || d.xr == nil {', 'if false && (d.lazyMarks == nil || d.xr == nil) {', ['bb', 'limits', 'memory']),
  ('L4-index-chains', 'kin/computed.kin',
   '(if (or (== covered 0) (> (+ last 2) covered))', '(if (>= covered 0)', ['bb', 'limits', 'memory']),
  ('U1-step-past-range', 'kin/computed.kin',
   '(do (if (< (+ r 1) (cells-at index (+ (+ (sv-ix-head) el) 1)))', '(do (if (<= (+ r 1) (cells-at index (+ (+ (sv-ix-head) el) 1)))', ['kin/scripts/unit', 'go']),
  ('U2-first-ignores-range', 'kin/computed.kin',
   '(if (< from (cells-at index (+ at 1)))\n              (return from))', '(if (< from -1)\n              (return from))', ['kin/scripts/unit', 'go']),
]
lock = repo / '.mutation-lock'
lock.mkdir()
try:
    for name, path, old, new, gate in M:
        if only and name not in only:
            continue
        p = repo / path
        s = p.read_text()
        assert s.count(old) == 1, (name, s.count(old))
        p.write_text(s.replace(old, new))
        if path.startswith('kin/'):
            (repo / '.emit-stamp').unlink(missing_ok=True)
        try:
            r = subprocess.run(['kin/scripts/cap', '2400'] + gate, env=env, capture_output=True, text=True)
            txt = r.stdout + r.stderr
            keep = [l for l in txt.splitlines() if 'memory' in l or 'FAIL' in l or 'want' in l or 'got' in l or 'assert' in l][:12]
            verdict = 'RED' if (r.returncode != 0 or 'FAIL' in txt) else 'SURVIVED'
            with out.open('a') as f:
                f.write(f'== {name} rc={r.returncode} {verdict}\n' + '\n'.join(keep) + '\n')
        finally:
            subprocess.run(['git', 'checkout', '--', path, 'gen'], check=True)
            (repo / '.emit-stamp').unlink(missing_ok=True)
finally:
    lock.rmdir()
