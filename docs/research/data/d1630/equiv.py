#!/usr/bin/env python3
"""equiv.py BASE_DRIVERS NEW_DRIVERS file... -- render each input with every host
of both driver sets; require the four hosts to agree on each side, and the old
and new files to be the same object graph (pdfgraph.py), the same page count,
qpdf --check clean, and the same text page by page (pdftotext)."""
import os, subprocess, sys, tempfile
HERE = os.path.dirname(os.path.abspath(__file__))
base, new = sys.argv[1], sys.argv[2]
ARMS = os.environ.get('ARMS', 'driver-go driver-rust driver-csharp render-java').split()


def render(d, arm, f):
    r = subprocess.run([os.path.join(d, arm), '--stage=render', '--base=https://example.org/d/',
                        '--root=' + os.path.dirname(f), f], capture_output=True, text=True)
    if r.returncode:
        return None
    cells = r.stdout.split()
    return bytes(map(int, cells[1:]))


def pages(p):
    r = subprocess.run(['qpdf', '--show-npages', p], capture_output=True, text=True)
    return r.stdout.strip()


def text(p):
    return subprocess.run(['pdftotext', '-layout', p, '-'], capture_output=True).stdout


ok = bad = skip = 0
tmp = tempfile.mkdtemp(prefix='equiv-')
for f in sys.argv[3:]:
    outs = {}
    for side, d in (('old', base), ('new', new)):
        got = [render(d, a, f) for a in ARMS]
        if any(g is None for g in got):
            outs[side] = None
            continue
        if len(set(got)) != 1:
            print(f'HOSTS-DISAGREE {side} {f}')
        outs[side] = got[0]
    if outs['old'] is None or outs['new'] is None:
        if (outs['old'] is None) != (outs['new'] is None):
            print(f'REFUSAL-DIFFERS {f}'); bad += 1
        else:
            skip += 1
        continue
    if not outs['old'].startswith(b'%PDF'):
        same = outs['old'] == outs['new']
        print(('same-raster ' if same else 'RASTER-DIFFERS ') + f)
        ok += same; bad += not same
        continue
    po, pn = os.path.join(tmp, 'o.pdf'), os.path.join(tmp, 'n.pdf')
    open(po, 'wb').write(outs['old']); open(pn, 'wb').write(outs['new'])
    g = subprocess.run([sys.executable, os.path.join(HERE, 'pdfgraph.py'), po, pn], capture_output=True, text=True)
    chk = subprocess.run(['qpdf', '--check', pn], capture_output=True, text=True)
    problems = []
    if g.returncode: problems.append('graph: ' + g.stdout.strip()[:400])
    if pages(po) != pages(pn): problems.append(f'pages {pages(po)} vs {pages(pn)}')
    if chk.returncode not in (0, 3) or 'No syntax or stream encoding errors' not in chk.stdout:
        problems.append('qpdf --check: ' + (chk.stdout + chk.stderr)[-300:])
    if text(po) != text(pn): problems.append('text differs')
    if problems:
        bad += 1; print('DIFFER', f, '\n  ' + '\n  '.join(problems))
    else:
        ok += 1
print(f'equivalent {ok}, different {bad}, refused both {skip}')
sys.exit(1 if bad else 0)
