#!/usr/bin/env python3
"""mutate.py <repo> <mutants.json> <out.txt>: each mutant {name, file, old, new, gate}
baked into the tree, `kin/scripts/emit`, the gate run, the file restored in finally.
Gate is a shell command run from the repo; RED = nonzero exit or FAIL in output."""
import json, os, subprocess, sys
from pathlib import Path
repo = Path(sys.argv[1]); muts = json.loads(Path(sys.argv[2]).read_text()); out = Path(sys.argv[3])
lock = repo/'.mutation-lock'
lock.mkdir()
env = os.environ | {'GOCACHE': str(repo/'.cache/go-build')}
lines = []
try:
    for m in muts:
        p = repo/m['file']; orig = p.read_text()
        assert orig.count(m['old']) == 1, m['name']
        try:
            p.write_text(orig.replace(m['old'], m['new']))
            subprocess.run(['kin/scripts/emit'], cwd=repo, env=env, capture_output=True, check=True)
            r = subprocess.run(m['gate'], shell=True, cwd=repo, env=env, capture_output=True, text=True)
            o = r.stdout + r.stderr
            red = r.returncode != 0 or 'FAIL' in o
            fails = [l for l in o.splitlines() if 'FAIL' in l or 'fail' in l.lower()][:4]
            lines.append(f"{m['name']}: {'RED' if red else 'SURVIVED'} rc={r.returncode} | " + ' / '.join(fails))
            print(lines[-1], flush=True)
        finally:
            p.write_text(orig)
finally:
    subprocess.run(['kin/scripts/emit'], cwd=repo, env=env, capture_output=True)
    lock.rmdir()
    out.write_text('\n'.join(lines) + '\n')
