"""Interleaved CPU (user+sys of the child) for driver-go renders.
usage: run.py ROUNDS case=html:format:dpi ... -- name=driverdir ..."""
import os, sys, subprocess, resource, hashlib
args = sys.argv[1:]
rounds = int(args.pop(0))
sep = args.index('--')
cases = [a.split('=', 1) for a in args[:sep]]
drivers = [a.split('=', 1) for a in args[sep+1:]]
here = os.path.dirname(os.path.abspath(__file__))
res = {}
for r in range(rounds):
    for cname, spec in cases:
        html, fmt, dpi = spec.split(':')
        for dname, ddir in drivers:
            env = dict(os.environ, NOME_SETTING_OUTPUT_FORMAT=fmt, NOME_SETTING_RASTER_DPI=dpi)
            before = resource.getrusage(resource.RUSAGE_CHILDREN)
            p = subprocess.run([os.path.join(ddir, 'driver-go'), '--stage=render', '--base=https://bench.invalid/',
                                '--root=' + here, os.path.join(here, html)], env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            after = resource.getrusage(resource.RUSAGE_CHILDREN)
            cpu = (after.ru_utime - before.ru_utime) + (after.ru_stime - before.ru_stime)
            h = hashlib.sha256(p.stdout).hexdigest()[:12]
            res.setdefault((cname, dname), []).append(cpu)
            print(f'{cname} {dname} round={r} cpu={cpu:.2f} rc={p.returncode} out={len(p.stdout)} sha={h}', flush=True)
for (cname, dname), v in res.items():
    v = sorted(v)
    print(f'SUMMARY {cname} {dname} min={v[0]:.2f} median={v[len(v)//2]:.2f} n={len(v)}')
