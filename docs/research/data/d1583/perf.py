#!/usr/bin/env python3
"""Interleaved child CPU (user+sys) of driver-go base vs cur: 60 small docs, book 24."""
import subprocess, sys, os, resource, pathlib
repo = pathlib.Path(sys.argv[1]); s = pathlib.Path(sys.argv[2])
work = s / 'perf'; work.mkdir(exist_ok=True)
docs = []
for seed in range(1, 61):
    p = work / f'small-{seed}.html'
    if not p.exists():
        p.write_bytes(subprocess.run(['python3', str(repo / 'bench/path10x/smalldoc.py'), str(seed)], capture_output=True, check=True).stdout)
    docs.append(p)
book = work / 'book-24.html'
if not book.exists():
    book.write_bytes(subprocess.run(['python3', str(repo / 'kin/scripts/benchbook.py'), '24'], capture_output=True, check=True, cwd=repo).stdout)

def cpu(driver, inputs):
    before = resource.getrusage(resource.RUSAGE_CHILDREN)
    for i in inputs:
        subprocess.run([str(driver), '--stage=render', '--base=https://example.org/d/', '--root=' + str(repo / 'test'), str(i)], stdout=subprocess.DEVNULL, check=True)
    after = resource.getrusage(resource.RUSAGE_CHILDREN)
    return (after.ru_utime - before.ru_utime) + (after.ru_stime - before.ru_stime)

res = {('base', 'small'): [], ('cur', 'small'): [], ('base', 'book'): [], ('cur', 'book'): []}
for r in range(3):
    for arm in ('base', 'cur'):
        res[(arm, 'small')].append(cpu(s / arm / 'driver-go', docs))
    for k in range(2):
        for arm in ('cur', 'base'):
            res[(arm, 'book')].append(cpu(s / arm / 'driver-go', [book]))
for k, v in res.items():
    v.sort(); print(k, 'min %.3f median %.3f' % (v[0], v[len(v) // 2]), ['%.3f' % x for x in v], flush=True)
