#!/usr/bin/env python3
"""D1408 sample: render inputs with before/after driver-go, run colourdiff."""
import subprocess, sys, json, tempfile, importlib.util
from pathlib import Path
repo = Path(sys.argv[1]); d = Path(sys.argv[2]); step = int(sys.argv[3]); out = Path(sys.argv[4])
spec = importlib.util.spec_from_file_location('cd', Path(__file__).with_name('colourdiff.py'))
cd = importlib.util.module_from_spec(spec); spec.loader.exec_module(cd)
names = [x for x in subprocess.run(['git', 'ls-tree', '-r', '--name-only', 'HEAD', 'test'], cwd=repo, capture_output=True, text=True).stdout.splitlines() if x.endswith('.html')]
cases = []
for name in names[::step]:
    root = repo / ('test/acceptance' if name.startswith('test/acceptance/') else 'test')
    cases.append((name, repo / name, root))
w = Path(tempfile.mkdtemp(prefix='d1408-sample-'))
for i in range(0, 200, 10):
    p = w / f'small-{i}.html'; p.write_bytes(subprocess.run(['python3', repo / 'bench/path10x/smalldoc.py', str(i)], capture_output=True).stdout); cases.append((f'small/{i}', p, repo / 'test'))
for n in [3, 12]:
    p = w / f'book-{n}.html'; p.write_bytes(subprocess.run(['python3', repo / 'kin/scripts/benchbook.py', str(n)], capture_output=True).stdout); cases.append((f'book/{n}', p, repo / 'test'))
cases.append(('svg/0', repo / 'test/acceptance/invoice-svg-logo.html', repo / 'test/acceptance'))
def render(arm, path, root):
    r = subprocess.run([str(d / arm / 'driver-go'), '--stage=render', '--base=https://example.org/d/', '--root=' + str(root), str(path)], capture_output=True, timeout=300)
    cells = r.stdout.split()
    return bytes(map(int, cells[1:]))
res = {'compared': 0, 'identical': 0, 'colour_only': 0, 'other': {}}
for name, path, root in cases:
    try:
        a = render('before', path, root); b = render('after', path, root)
    except Exception as e:
        res['other'][name] = 'render: ' + repr(e)[:200]; continue
    res['compared'] += 1
    if a == b:
        res['identical'] += 1; continue
    diffs = cd.compare(a, b)
    if diffs:
        res['other'][name] = [repr(x)[:400] for x in diffs[:3]]
    else:
        res['colour_only'] += 1
    out.write_text(json.dumps(res, indent=1))
out.write_text(json.dumps(res, indent=1))
print(json.dumps({k: (v if k != 'other' else len(v)) for k, v in res.items()}))
