#!/usr/bin/env python3
"""D1457 attribution: for each fix, bake its revert into a private copy of the
tree, build a Go driver (kin/scripts/driver.go over gen/go + host/go), render
the inventory's changed inputs, and compare with the base's (a988fed5) and
this tree's bytes. A changed PDF is tied to the fix whose revert alone gives
back the base's bytes.  usage: revert.py <changed-inputs-file>"""
import hashlib, os, pathlib, shutil, subprocess, sys
WT = pathlib.Path.cwd()
C = WT / '.cache/d1457/revert'
GOCACHE = str(WT / '.cache/go-build')
M = {}
exec((WT / 'scratchpad/d1457/mutate.py').read_text().split('group = sys.argv[1]')[0], M)
allm = {m[0].split()[0]: m for g in M['M'].values() for m in g}
FIX = {'fix1-stretched-pct': ['M1'], 'fix2-band': ['M4'], 'fix3-avoid': ['M5', 'M6', 'M7'],
       'fix5-select': ['M8', 'CSS']}

def tree(name, base=False):
    r = C / name
    shutil.rmtree(r, ignore_errors=True); r.mkdir(parents=True)
    src = WT / '.cache/d1457/basetree' if base else WT
    for d in ('kin', 'host', 'gen'):
        shutil.copytree(src / d, r / d, symlinks=True)
    shutil.copy(src / 'bb.edn', r / 'bb.edn')
    link = C / 'kin'
    if not link.exists():
        link.symlink_to(WT.parent.parent.parent.parent / 'kin')
    return r

def build(r, out, emit=True):
    env = dict(os.environ, GOCACHE=GOCACHE)
    if emit:
        subprocess.run(['./kin/scripts/emit'], cwd=r, check=True, stdout=subprocess.DEVNULL, env=env)
    work = r / 'work'
    work.mkdir()
    for m in (r / 'gen/go').iterdir():
        (work / m.name).mkdir(); shutil.copy(m / (m.name + '.go'), work / m.name)
    for h in (r / 'host/go').iterdir():
        if h.is_dir(): shutil.copytree(h, work / h.name, dirs_exist_ok=True)
    (work / 'go.mod').write_text('module nome\n\ngo 1.21\n')
    shutil.copy(r / 'kin/scripts/driver.go', work / 'main.go')
    subprocess.run(['go', 'build', '-o', str(out), '.'], cwd=work, check=True, env=env)

def render(binary, name):
    path = WT / name
    root = WT / 'test/acceptance' if name.startswith('test/acceptance/') else WT / 'test'
    data = subprocess.run([str(binary), '--stage=render', '--base=https://example.org/d/', '--root=' + str(root), str(path)],
                          check=True, stdout=subprocess.PIPE).stdout
    pdf = bytes(map(int, data.split()[1:]))
    return hashlib.sha256(pdf).hexdigest()

names = [l.strip() for l in open(sys.argv[1]) if l.strip()]
bins = {}
bins['base'] = C / 'drv-base'; build(tree('base', True), bins['base'], emit=False)
bins['new'] = C / 'drv-new'; build(tree('new'), bins['new'])
for fix, ms in FIX.items():
    r = tree(fix)
    for mid in ms:
        if mid == 'CSS':
            for f in ('kin/data/form-controls.css', 'kin/formua.kin', 'kin/sheetcachedata.kin'):
                shutil.copy(WT / '.cache/d1457/basetree' / f, r / f)
            continue
        _, f, old, new = allm[mid]
        t = (r / f).read_text(); assert t.count(old) == 1, mid
        (r / f).write_text(t.replace(old, new))
    bins[fix] = C / ('drv-' + fix); build(r, bins[fix])
out = []
for n in names:
    h = {k: render(b, n) for k, b in bins.items()}
    tied = [f for f in FIX if h[f] == h['base']]
    keeps = [f for f in FIX if h[f] == h['new']]
    out.append(f"{n}: changed={h['base'] != h['new']} base-bytes-back-with={tied} new-bytes-kept-with={keeps}")
print('\n'.join(out))
