#!/usr/bin/env python3
# small.py ROUNDS: 60 small documents, interleaved base/new2, Render path; sums of CPU and instructions.
import os, subprocess, sys, re, statistics, hashlib
S = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1702'
builds = {'base': S + '/drv-base', 'new': S + '/drv-new2'}
env = dict(os.environ, NOME_RENDER_LAZY='1')
files = [f'{S}/in/small{i}.html' for i in range(60)]
res = {}
same = True
for r in range(int(sys.argv[1])):
    for lang in ['rust', 'go']:
        for b in (['base', 'new'] if r % 2 == 0 else ['new', 'base']):
            cpu = ins = 0
            hs = []
            for f in files:
                p = subprocess.run(['/usr/bin/time', '-l', builds[b] + '/driver-' + lang, '--stage=render', f], capture_output=True, env=env)
                t = p.stderr.decode()
                _, u, s_ = re.search(r'([\d.]+) real\s+([\d.]+) user\s+([\d.]+) sys', t).groups()
                cpu += float(u) + float(s_)
                ins += int(re.search(r'(\d+)\s+instructions retired', t).group(1)) / 1e9
                hs.append(hashlib.sha256(p.stdout).hexdigest())
            res.setdefault((lang, b), []).append((cpu, ins, hs))
for lang in ['rust', 'go']:
    b, n = res[(lang, 'base')], res[(lang, 'new')]
    print(lang, f"base cpu min {min(x[0] for x in b):.2f} ins {min(x[1] for x in b):.3f}G  new cpu min {min(x[0] for x in n):.2f} ins {min(x[1] for x in n):.3f}G  ins ratio {min(x[1] for x in n)/min(x[1] for x in b):.4f} cpu ratio {min(x[0] for x in n)/min(x[0] for x in b):.3f} identical {b[-1][2]==n[-1][2]}")
