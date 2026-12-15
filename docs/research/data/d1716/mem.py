#!/usr/bin/env python3
# mem.py ROUNDS LANGS INPUTS...: interleaved base/new Render-path drivers
# (NOME_RENDER_LAZY=1, --stage=render) under /usr/bin/time -l; prints per
# input/lang/build: pages, footprint MB (and a page), CPU s (user+sys),
# instructions G, and whether the files are the same.
import os, subprocess, sys, statistics, hashlib, re
S = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1715'
builds = {'base': S + '/drv-base', 'new': os.environ.get('NEW', S + '/drv-new')}
rounds = int(sys.argv[1]); langs = sys.argv[2].split(','); inputs = sys.argv[3:]
env = dict(os.environ, NOME_RENDER_LAZY=os.environ.get('LAZY', '1'))
if 'GOGC' not in env:
    env['GOGC'] = '25'
res = {}
pages = {}
def npages(out):
    # the driver prints the file as integers; count /Type /Page objects cheaply via qpdf
    data = bytes(int(x) for x in open(out).read().split()[1:])
    pdf = out + '.pdf'
    open(pdf, 'wb').write(data)
    p = subprocess.run(['qpdf', '--show-npages', pdf], capture_output=True, text=True)
    os.remove(pdf)
    return int(p.stdout.strip() or 0)
def run(b, lang, f):
    out = S + f'/mem-{b}-{lang}.out'
    with open(out, 'wb') as o:
        p = subprocess.run(['/usr/bin/time', '-l', builds[b] + '/driver-' + lang, '--stage=render', f], stdout=o, stderr=subprocess.PIPE, env=env)
    t = p.stderr.decode()
    if p.returncode != 0:
        print('FAIL', b, lang, f, t[-400:]); sys.exit(1)
    real, user, sys_ = re.search(r'([\d.]+) real\s+([\d.]+) user\s+([\d.]+) sys', t).groups()
    fp = int(re.search(r'(\d+)\s+peak memory footprint', t).group(1)) / 1048576
    ins = int(re.search(r'(\d+)\s+instructions retired', t).group(1)) / 1e9
    h = hashlib.sha256(open(out, 'rb').read()).hexdigest()[:12]
    if f not in pages:
        pages[f] = npages(out)
    os.remove(out)
    return float(user) + float(sys_), fp, ins, h
for r in range(rounds):
    for f in inputs:
        for lang in langs:
            order = ['base', 'new'] if r % 2 == 0 else ['new', 'base']
            for b in order:
                res.setdefault((f, lang, b), []).append(run(b, lang, f))
for f in inputs:
    for lang in langs:
        pg = max(pages.get(f, 1), 1)
        line = [os.path.basename(f), lang, f'{pg}p']
        for b in ['base', 'new']:
            v = res[(f, lang, b)]
            line.append(f"{b}: fp {min(x[1] for x in v):.0f}-{max(x[1] for x in v):.0f} MB ({min(x[1] for x in v)/pg:.3f}-{max(x[1] for x in v)/pg:.3f}/p) cpu min {min(x[0] for x in v):.2f} med {statistics.median([x[0] for x in v]):.2f} ins {min(x[2] for x in v):.2f}G")
        bf = statistics.median([x[1] for x in res[(f, lang, 'base')]]); nf = statistics.median([x[1] for x in res[(f, lang, 'new')]])
        bi = min(x[2] for x in res[(f, lang, 'base')]); ni = min(x[2] for x in res[(f, lang, 'new')])
        same = len({x[3] for x in res[(f, lang, 'base')] + res[(f, lang, 'new')]}) == 1
        line.append(f"fp new/base {nf/bf:.3f} ({bf-nf:.0f} MB) ins {ni/bi:.4f} same {same}")
        print('\t'.join(line), flush=True)
