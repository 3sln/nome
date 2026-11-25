#!/usr/bin/env python3
"""Interleave prebuilt native API batches and/or warm Chrome CDP batches.

compare.py config.json results.json [reps=10]
Config: {workload: {tag: {command: [argv...], docs: N, cdp: false}}}.
Tasks may override the timeout (seconds) and supply environment variables.
Native commands use smalldocs.rs/smalldocsgo.go's stderr totals and Darwin's
time -l instruction count. CDP commands use smalldocscdp.mjs's JSON lines.
Build costs are outside every sample.
One warm-up round, then alternating forward/reverse rounds; no parallel jobs.
Native CPU is reaped child user+system (high resolution); Chrome's is the
whole browser process tree across navigate/load/print, summed across jobs.
Raw samples retain load averages, output totals and both timing instruments.
"""
import json
from pathlib import Path
import os
import re
import resource
import shutil
import statistics
import subprocess
import sys
import time


def measure(task):
    if shutil.disk_usage(Path.cwd()).free < 10 * 1024**3:
        raise RuntimeError('Disk below 10 GiB; stop')
    load0 = os.getloadavg()
    a = resource.getrusage(resource.RUSAGE_CHILDREN)
    t = time.monotonic()
    command = task['command']
    count_instructions = sys.platform == 'darwin' and not task.get('cdp')
    if count_instructions:
        command = ['/usr/bin/time', '-l', *command]
    env = os.environ | task.get('env', {})
    p = subprocess.run(command, capture_output=True, text=True, check=True,
                       timeout=task.get('timeout', 900), env=env)
    wall = time.monotonic() - t
    b = resource.getrusage(resource.RUSAGE_CHILDREN)
    cpu = b.ru_utime + b.ru_stime - a.ru_utime - a.ru_stime
    row = dict(cpu=cpu, wall=wall, load_before=load0, load_after=os.getloadavg())
    if task.get('cdp'):
        jobs = [json.loads(line) for line in p.stdout.splitlines()]
        assert len(jobs) == task['docs'], 'incomplete Chrome batch'
        row.update(cpu=sum(j['full_cpu'] for j in jobs),
                   wall=sum(j['wall_ms'] for j in jobs)/1000,
                   pages=sum(j['pages'] for j in jobs), bytes=sum(j['bytes'] for j in jobs))
    else:
        m = re.search(r'docs (\d+) pages (\d+) bytes (\d+) (cpu|wall)-s ([\d.]+)', p.stderr)
        assert m and int(m[1]) == task['docs'], p.stderr[-4000:]
        row.update(pages=int(m[2]), bytes=int(m[3]), harness_clock=m[4], harness_seconds=float(m[5]))
        if count_instructions:
            retired = re.search(r'(\d+)\s+instructions retired', p.stderr)
            if retired and int(retired[1]) > 0:
                row['instructions'] = int(retired[1])
        if task.get('profile'):
            row['timers'] = {m[1]:dict(calls=int(m[2]),cpu=float(m[3]),wall=float(m[4]))
                             for m in re.finditer(r'PROFILE (\S+) calls=(\d+) cpu=([\d.]+) wall=([\d.]+)',p.stderr)}
            assert row['timers'], 'Missing named-function timers'
    return row


def main():
    config = json.loads(Path(sys.argv[1]).read_text())
    output = Path(sys.argv[2])
    reps = int(sys.argv[3]) if len(sys.argv) > 3 else 10
    result = {'config': config, 'samples': [], 'summary': {}}
    for workload, tasks in config.items():
        for rep in range(-1, reps):
            order = list(tasks) if rep % 2 == 0 else list(reversed(tasks))
            for tag in order:
                row = dict(workload=workload, tag=tag, rep=rep, **measure(tasks[tag]))
                result['samples'].append(row)
                output.write_text(json.dumps(result, indent=2)+'\n')
                print(workload, tag, rep, 'cpu', round(row['cpu'],6), 'wall', round(row['wall'],6), flush=True)
        summary = {}
        for tag, task in tasks.items():
            rows = [r for r in result['samples'] if r['workload'] == workload and r['tag'] == tag and r['rep'] >= 0]
            assert len(rows) == reps
            assert len({r['pages'] for r in rows}) == 1, 'page counts changed'
            if not task.get('cdp'):
                assert len({r['bytes'] for r in rows}) == 1, 'native byte counts changed'
            s = {k+'_'+agg: fn(r[k] for r in rows) for k in ['cpu','wall'] for agg,fn in [('min',min),('median',statistics.median)]}
            if all('instructions' in r for r in rows):
                s['instructions_median'] = statistics.median(r['instructions'] for r in rows)
            s.update(pages=rows[0]['pages'], docs=task['docs'],
                     pages_per_cpu=rows[0]['pages']/s['cpu_median'], docs_per_cpu=task['docs']/s['cpu_median'],
                     load_min=min(r['load_before'][0] for r in rows), load_max=max(r['load_after'][0] for r in rows))
            summary[tag] = s
        result['summary'][workload] = summary
        output.write_text(json.dumps(result, indent=2)+'\n')
        print(json.dumps(summary, indent=2), flush=True)


if __name__ == '__main__':
    main()
