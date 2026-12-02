#!/usr/bin/env python3
"""Collect GitHub runs that `remote-gates` pushed but could not watch (D1432:
twelve concurrent `gh run watch` loops exhausted the API rate limit). One
listing call a poll, then each finished run's artifacts once.

d1432-collect.py OUT.json LABEL=RUN_ID ...  -- per run: conclusion, and every
gate's output file's FAIL lines and last line.
"""
import json, subprocess, sys, time
from pathlib import Path

out = Path(sys.argv[1])
wanted = dict(a.split('=', 1) for a in sys.argv[2:])
ids = {v: k for k, v in wanted.items()}
result = json.loads(out.read_text()) if out.exists() else {}
while True:
    pending = [r for r in ids if ids[r] not in result]
    if not pending:
        break
    try:
        listing = json.loads(subprocess.run(['gh', 'api', 'repos/3sln/nome/actions/runs?per_page=100'],
                                            capture_output=True, text=True, check=True).stdout)
    except subprocess.CalledProcessError as e:
        print('listing failed', e.stderr[:200], flush=True)
        time.sleep(300)
        continue
    status = {str(r['id']): r for r in listing['workflow_runs']}
    for run in pending:
        r = status.get(run)
        if r is None or r['status'] != 'completed':
            continue
        d = Path('.cache/remote-gates') / run
        subprocess.run(['gh', 'run', 'download', run, '--repo', '3sln/nome', '--pattern', 'gate-*-output', '--dir', str(d)],
                       capture_output=True)
        gates = {}
        for f in sorted(d.glob('gate-*-output/gate-output.txt')):
            text = f.read_text(errors='replace').splitlines()
            gates[f.parent.name[5:-7]] = dict(fails=[l.strip() for l in text if 'FAIL' in l][:40],
                                              last=(text[-1] if text else ''))
        result[ids[run]] = dict(run=run, conclusion=r['conclusion'], gates=gates)
        out.write_text(json.dumps(result, indent=1))
        print(ids[run], r['conclusion'], {g: len(v['fails']) for g, v in gates.items()}, flush=True)
    if any(ids[r] not in result for r in ids):
        time.sleep(180)
