#!/usr/bin/env python3
"""D1452 attribution: for each fix, bake its revert into a private copy of the
tree, build a Go driver (kin/scripts/driver.go over gen/go + host/go), and
render the changed inputs; a changed PDF is tied to the fix whose revert gives
back main's bytes.
usage: revert.py build          -- build the five revert drivers
       revert.py render         -- attribute every changed PDF of the inventory"""
import sys, subprocess, pathlib, hashlib, json, shutil, os, glob
D = pathlib.Path('/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1452')
WT = pathlib.Path('/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ae6a565e0548f2f17')
R = D / 'revtree'
GOCACHE = str(WT / '.cache/go-build')
src = (D / 'mutate.py').read_text()
M = {}
exec(src.split("group = sys.argv[1]")[0].replace('#!/usr/bin/env python3', ''), M)
allm = {m[0].split()[0]: m for g in M['M'].values() for m in g}
FIX = {'fix1-finished': ['M1'], 'fix2-col-reverse': ['M2'], 'fix3-row-margins': ['M4'],
       'fix4-placeholder': ['M5'], 'fix5-select-padding': ['CSS']}

def sync():
    subprocess.run(['rsync', '-a', '--delete', '--exclude', '.cache', '--exclude', '.git', '--exclude', 'target',
                    str(WT) + '/', str(R) + '/'], check=True)

def build(out):
    env = dict(os.environ, GOCACHE=GOCACHE)
    subprocess.run(['./kin/scripts/emit'], cwd=R, check=True, stdout=subprocess.DEVNULL, env=env)
    work = D / 'rwork'
    shutil.rmtree(work, ignore_errors=True); work.mkdir()
    for m in (R / 'gen/go').iterdir():
        (work / m.name).mkdir(); shutil.copy(m / (m.name + '.go'), work / m.name)
    for h in (R / 'host/go').iterdir():
        if h.is_dir(): shutil.copytree(h, work / h.name, dirs_exist_ok=True)
    (work / 'go.mod').write_text('module nome\n\ngo 1.21\n')
    shutil.copy(R / 'kin/scripts/driver.go', work / 'main.go')
    subprocess.run(['go', 'build', '-o', str(out), '.'], cwd=work, check=True, env=env)

def render(binary, name):
    path = WT / name
    root = WT / 'test/acceptance' if name.startswith('test/acceptance/') else WT / 'test'
    data = subprocess.run([str(binary), '--stage=render', '--base=https://example.org/d/', '--root=' + str(root), str(path)],
                          check=True, stdout=subprocess.PIPE).stdout
    cells = data.split(); pdf = bytes(map(int, cells[1:]))
    return hashlib.sha256(pdf).hexdigest()

if sys.argv[1] == 'build':
    targets = sys.argv[2:] or (list(FIX) + ['none'])
    for fix in targets:
        sync()
        if fix != 'none':
            for mid in FIX[fix]:
                if mid == 'CSS':
                    css = R / 'kin/data/form-controls.css'
                    t = css.read_text(); assert t.count('padding:0 18px 0 0') == 2
                    css.write_text(t.replace('padding:0 18px 0 0', 'padding:0 18px 0 2px'))
                    env = dict(os.environ, GOCACHE=GOCACHE)
                    subprocess.run(['python3', 'kin/scripts/formua.py'], cwd=R, check=True)
                    subprocess.run(['python3', 'kin/scripts/sheetcache.py', '--write'], cwd=R, check=True, env=env,
                                   stdout=subprocess.DEVNULL)
                    continue
                name, p, old, new = allm[mid]
                p = R / p.relative_to(D / 'muttree')
                t = p.read_text(); assert t.count(old) == 1, name; p.write_text(t.replace(old, new))
        build(D / ('rev-' + fix))
        print('built', fix, flush=True)
else:
    changed = {}
    for f in sorted(glob.glob(str(D / 'inventory-*.json'))):
        for k, v in json.load(open(f))['pdfs'].items():
            if not v.get('unchanged'):
                changed[k] = {'before': v['before']['go'], 'after': v['after']['go']}
    res = {}
    for name, row in changed.items():
        res[name] = {}
        for fix in list(FIX) + ['none']:
            h = render(D / ('rev-' + fix), name)
            res[name][fix] = 'main' if h == row['before'] else ('d1452' if h == row['after'] else 'other')
        print(name, res[name], flush=True)
    (D / 'attribution.json').write_text(json.dumps(res, indent=1))
