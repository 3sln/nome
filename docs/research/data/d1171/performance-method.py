#!/usr/bin/env python3
"""Recompute paired CPU median intervals from the retained 21-pair samples."""
from pathlib import Path
import json,random,statistics,re
root=Path(__file__).resolve().parent
samples=json.loads((root/'performance.json').read_text());rng=random.Random(1171)
for host,v in samples.items():
 before=[x['cpu'] for x in v['before']['samples']];after=[x['cpu'] for x in v['after']['samples']]
 assert len(before)==len(after)==21
 assert all(re.search(r'docs 100 pages 107 bytes 2210652\b',x['output']) for q in v.values() for x in q['samples'])
 delta=[a-b for a,b in zip(after,before)]
 boot=sorted(statistics.median(rng.choices(delta,k=len(delta))) for _ in range(20000))
 print(host,'median CPU',statistics.median(before),statistics.median(after),'paired delta',statistics.median(delta),'95% interval',[boot[500],boot[19499]])
