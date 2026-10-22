#!/usr/bin/env python3
"""Interleaved cold/warm SVG invoice CPU benchmark using a frozen driver build.

bb driver build /tmp/nome-svg-drivers
bench/path10x/svglogos.py --build /tmp/nome-svg-drivers/build/go --output /tmp/svglogos.json

Cold constructs an engine per document; warm shares one engine. Both perform
per-document resolution. Each arm is a fresh process; CPU includes startup/GC.
"""
from pathlib import Path
import argparse
import hashlib
import json
import os
import resource
import shutil
import statistics
import subprocess
import tempfile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--build', type=Path, required=True)
parser.add_argument('--output', type=Path, required=True)
parser.add_argument('--count', type=int, default=100)
parser.add_argument('--pairs', type=int, default=7)
args = parser.parse_args()
if min(args.count, args.pairs) < 1:
    parser.error('count and pairs must be positive')
repo = Path(__file__).resolve().parents[2]
if shutil.disk_usage(repo).free < 10 * 1024**3:
    raise SystemExit('Stop: less than 10 GiB free')
subprocess.run(['df', '-h', repo], check=True)
env = dict(os.environ, GOCACHE=str(repo / '.cache/go-build'), GOFLAGS='-trimpath',
           LC_ALL='en_US.UTF-8', NOME_FIXED_TIME='1700000000', NOME_FIXED_ENTROPY='12345')
rows = {mode: [] for mode in ('cold', 'warm')}
digests = set()
with tempfile.TemporaryDirectory(prefix='nome-svglogos-') as tmp:
    work = Path(tmp)
    shutil.copytree(args.build, work / 'go')
    shutil.copyfile(repo / 'bench/path10x/svglogos.go', work / 'go/main.go')
    binary = work / 'svglogos'
    subprocess.run(['go', 'build', '-o', binary, '.'], cwd=work / 'go', env=env, check=True)

    def sample(mode):
        before = resource.getrusage(resource.RUSAGE_CHILDREN)
        output = subprocess.check_output([
            binary, repo / 'test/acceptance/invoice-svg-logo.html',
            repo / 'test/acceptance', str(args.count), mode,
        ], env=env, timeout=180).decode().strip()
        after = resource.getrusage(resource.RUSAGE_CHILDREN)
        cpu = after.ru_utime + after.ru_stime - before.ru_utime - before.ru_stime
        digests.add(output.split('sha256=')[-1])
        print(mode, f'cpu={cpu:.6f}', output, flush=True)
        return cpu

    for mode in rows:
        sample(mode)
    for i in range(args.pairs):
        for mode in (('cold', 'warm') if i % 2 == 0 else ('warm', 'cold')):
            if shutil.disk_usage(repo).free < 10 * 1024**3:
                raise SystemExit('Stop: less than 10 GiB free')
            rows[mode].append(sample(mode))
if len(digests) != 1:
    raise SystemExit('Cold/warm or reordered documents changed the PDF')
result = {mode: {'min': min(v), 'median': statistics.median(v), 'samples': v}
          for mode, v in rows.items()}
result.update(count=args.count, pairs=args.pairs, digest=next(iter(digests)),
              harness_sha256=hashlib.sha256((repo / 'bench/path10x/svglogos.go').read_bytes()).hexdigest())
args.output.parent.mkdir(parents=True, exist_ok=True)
args.output.write_text(json.dumps(result, indent=2) + '\n')
print(json.dumps(result, indent=2))
