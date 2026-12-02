#!/usr/bin/env python3
"""D1432 mutants on GitHub's runners: bake each mutant of
kin/scripts/d1432-mutations.py into the tree, push it with
`kin/scripts/remote-gates engine` (in the background), restore the source
once the snapshot is pushed, and go on; then wait for every run and record
RED/SURVIVED from its `svg b19` rows. Writes docs/research/data/d1432/mutations.txt.
"""
from pathlib import Path
import importlib.util, os, re, subprocess, sys, time

repo = Path(__file__).resolve().parents[2]
os.chdir(repo)
logs = repo / '.cache/mutants'
logs.mkdir(parents=True, exist_ok=True)
text = (repo / 'kin/scripts/d1432-mutations.py').read_text()
start = text.index('mutants = [')
end = text.index('\n]\n', start) + 3
namespace = {}
exec(text[start:end], namespace)
mutants = namespace['mutants']
lock = repo / '.mutation-lock'
lock.mkdir()
runs = []
try:
    for i, (label, path, before, after) in enumerate(mutants):
        original = Path(path).read_bytes()
        source = original.decode()
        assert source.count(before) == 1, (label, before)
        Path(path).write_text(source.replace(before, after, 1))
        log = logs / f'mutant-{i}.txt'
        try:
            f = open(log, 'w')
            p = subprocess.Popen(['kin/scripts/remote-gates', 'engine'], stdout=f, stderr=subprocess.STDOUT)
            while 'pushed ci-tmp/' not in log.read_text():
                if p.poll() is not None:
                    break
                time.sleep(3)
        finally:
            Path(path).write_bytes(original)
        runs.append((label, p, log))
        print('pushed', label, flush=True)
    lines = ['D1432 mutants (kin/scripts/d1432-mutations.py, run by d1432-remote-mutants.py): `bb engine` on GitHub Linux (kin/scripts/remote-gates), NOME_REQUIRE_TOOLS as gates.yml sets it']
    for label, p, log in runs:
        p.wait()
        out = log.read_text()
        m = re.search(r'artifacts: (\S+)', out)
        gate = Path(m[1]) / 'gate-engine-output/gate-output.txt' if m else None
        body = gate.read_text() if gate and gate.exists() else ''
        failed = sorted(set(l.strip() for l in body.splitlines() if 'FAIL' in l and 'svg b19' in l))
        red = p.returncode != 0 and len(failed) > 0
        lines.append(f'{label}: {"RED" if red else "SURVIVED"} rc={p.returncode} ({len(failed)} rows: {"; ".join(failed[:4])})')
        print(lines[-1], flush=True)
    (repo / 'docs/research/data/d1432').mkdir(parents=True, exist_ok=True)
    (repo / 'docs/research/data/d1432/mutations.txt').write_text('\n'.join(lines) + '\n')
finally:
    lock.rmdir()
