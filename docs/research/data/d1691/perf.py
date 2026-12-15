#!/usr/bin/env python3
# perf.py ROUNDS SET...: interleaved CPU (user+sys of children), Rust CLI
# nome-before vs nome-after; prints min/median per set and after/before.
# Sets: small (60 smalldocs, summed), book24, split (split tables, no zebra),
# sep2000, sep8000 (single separate-border table), nth (selector-heavy doc).
import os, resource, subprocess, sys, statistics, hashlib
D = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1691/perf'
R = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-acfee31924e852102'
os.makedirs(D + '/perf-in', exist_ok=True)
def gen(name, args):
    p = f'{D}/perf-in/{name}.html'
    if not os.path.exists(p):
        open(p, 'w').write(subprocess.check_output(args, text=True))
    return p
small = [gen(f'small{i}', ['python3', R + '/bench/path10x/smalldoc.py', str(i)]) for i in range(60)]
book = gen('book24', ['python3', R + '/kin/scripts/benchbook.py', '24'])
sp = f'{D}/perf-in/split.html'
if not os.path.exists(sp):
    subprocess.check_call(['python3', R + '/bench/stress/financial.py', '--pages', '150', '--variant', 'split', '--table-rows', '60', '-o', sp + '.tmp'])
    s = open(sp + '.tmp').read()
    s = '\n'.join(l for l in s.split('\n') if 'nth-child' not in l)
    open(sp, 'w').write(s); os.remove(sp + '.tmp')
sets = {'small': small, 'book24': [book], 'split': [sp],
        'sep2000': [D + '/stress/sep-s2000.html'], 'sep8000': [D + '/stress/sep-s8000.html'],
        'nth': [D + '/stress/nth.html']}
bins = {'before': '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1691/cli-base/nome', 'after': '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1691/cli-after/nome'}
L = ['--limit', 'nodes=4000000', '--limit', 'stage-ms=100000000']
def cpu(b, files, k):
    r0 = resource.getrusage(resource.RUSAGE_CHILDREN)
    for f in files:
        subprocess.run([b, f, '-o', f'{D}/perf-{k}.pdf'] + L, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True)
    r1 = resource.getrusage(resource.RUSAGE_CHILDREN)
    return (r1.ru_utime - r0.ru_utime) + (r1.ru_stime - r0.ru_stime)
rounds = int(sys.argv[1]); want = sys.argv[2:]
res = {(w, k): [] for w in want for k in bins}
same = {}
for rnd in range(rounds):
    order = list(bins) if rnd % 2 == 0 else list(reversed(bins))
    for w in want:
        for k in order:
            res[(w, k)].append(cpu(bins[k], sets[w], k))
            same.setdefault(w, {})[k] = hashlib.sha256(open(f'{D}/perf-{k}.pdf', 'rb').read()).hexdigest()
for w in want:
    for k in bins:
        v = res[(w, k)]
        print(f'{w}\t{k}\tmin {min(v):.3f}\tmedian {statistics.median(v):.3f}\t{" ".join(f"{x:.2f}" for x in v)}')
    b, a = res[(w, 'before')], res[(w, 'after')]
    print(f'{w}\tafter/before median {statistics.median(a)/statistics.median(b):.3f}  min {min(a)/min(b):.3f}  last-pdf-identical {same[w]["before"]==same[w]["after"]}', flush=True)
