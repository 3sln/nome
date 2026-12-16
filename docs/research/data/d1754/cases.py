import sys, subprocess, os, tempfile
# usage: cases.py DRV CASEFILE   (CASEFILE: python dict name->body, P/T/I available)
drv, cf = sys.argv[1], sys.argv[2]
R = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a4695329f0f6a7515'
S = os.path.dirname(os.path.abspath(__file__))
P = '<style>@page { size: 420px 560px; margin: 20px } body { font: 11px/1.3 sans-serif }</style>'
T = "beta eta antidisestablishment x supercalifragilistic supercalifragilistic theta beta delta theta gamma antidisestablishment y eta zeta antidisestablishment theta theta iota"
env = {'P': P, 'T': T}
exec(open(cf).read(), env)
for name, body in env['CASES']:
    fd, f = tempfile.mkstemp(suffix='.html', dir=S); os.close(fd)
    open(f, 'w').write(body if body.startswith('<!') or body.startswith('<style') else P + body)
    e = dict(os.environ, NOME_LIMIT_PAGES=os.environ.get('LIM', '60'))
    r = subprocess.run([R + '/kin/scripts/cap', '30', drv, '--base=https://example.org/d/', '--root=' + R + '/test', '--stage=render', f], env=e, capture_output=True)
    t = r.stdout.split()
    import re
    pages = len(re.findall(rb'/Type /Page[^s]', bytes(int(x) for x in t[1:]))) if t else 0
    print('%-12s rc=%d pages=%d %s' % (name, r.returncode, pages, r.stderr[:100].decode('utf8', 'replace').replace('\n', ' ')))
    os.unlink(f)
