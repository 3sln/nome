#!/usr/bin/env python3
# calib.py OUT.tsv [extra.html ...]: the gas of every inventory input under the
# instrumented driver: max over pages of gas/boxes and gas/(boxes+base).
import subprocess, sys, os, concurrent.futures as cf
R = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a8af19933e0913499'
D = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1620'
BASE = 4096
inp = os.path.join(D, 'calib-in'); os.makedirs(inp, exist_ok=True)
cases = []
for name in subprocess.check_output(['git', 'ls-tree', '-r', '--name-only', 'HEAD', 'test'], cwd=R, text=True).split():
    if name.endswith('.html'):
        root = R + '/test/acceptance' if name.startswith('test/acceptance/') else R + '/test'
        cases.append((name, R + '/' + name, root))
for i in range(200):
    p = f'{inp}/small-{i}.html'
    if not os.path.exists(p):
        open(p, 'w').write(subprocess.check_output(['python3', R + '/bench/path10x/smalldoc.py', str(i)], text=True))
    cases.append((f'small/{i}', p, R + '/test'))
for n in [3, 6, 12, 24, 48, 96, 192]:
    p = f'{inp}/book-{n}.html'
    if not os.path.exists(p):
        open(p, 'w').write(subprocess.check_output(['python3', R + '/kin/scripts/benchbook.py', str(n)], text=True))
    cases.append((f'book/{n}', p, R + '/test'))
t = open(R + '/test/acceptance/invoice-svg-logo.html').read()
for n in range(100):
    p = f'{inp}/svg-{n}.html'
    if not os.path.exists(p):
        open(p, 'w').write(t.replace('Invoice', 'Invoice ' + str(n), 1))
    cases.append((f'svg/{n}', p, R + '/test/acceptance'))
for x in sys.argv[2:]:
    cases.append((os.path.basename(x), x, R + '/test'))
env = dict(os.environ, NOME_LIMIT_WORK='2000000000', NOME_LIMIT_NODES='200000000', NOME_LIMIT_STAGE_MS='100000000')
def one(c):
    name, path, root = c
    try:
        r = subprocess.run([D + '/driver-probe', '--stage=render', '--base=https://example.org/d/', '--root=' + root, path],
                           stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, env=env, timeout=900)
        err = r.stderr.decode(errors='replace'); rc = r.returncode
    except subprocess.TimeoutExpired:
        return (name, 'timeout', 0, 0, 0, 0, 0, 0)
    g0 = g1 = 0.0; gmax = 0; bmax = 0; pages = 0; cells = 0
    for line in err.splitlines():
        f = line.split()
        if len(f) == 4 and f[0] == 'GAS':
            g, b, pg = int(f[1]), int(f[2]), int(f[3]); pages += 1
            g0 = max(g0, g / max(b, 1)); g1 = max(g1, g / (b + BASE + 256 * pg))
            if g > gmax: gmax, bmax = g, b
        elif len(f) == 2 and f[0] == 'CELLS':
            cells = max(cells, int(f[1]))
    return (name, rc, pages, gmax, bmax, round(g0, 3), round(g1, 4), cells)
with cf.ThreadPoolExecutor(int(os.environ.get('JOBS', '4'))) as ex, open(sys.argv[1], 'w') as out:
    out.write('name\trc\tpage_charges\tmax_gas\tboxes\tgas_per_box\tgas_per_size\tmax_cells\n')
    for row in ex.map(one, cases):
        out.write('\t'.join(map(str, row)) + '\n'); out.flush()
print('done', len(cases))
