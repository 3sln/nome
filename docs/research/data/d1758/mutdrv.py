import subprocess, sys, os, glob, hashlib, shutil
# mutdrv.py: D1758's kin mutants on the Rust driver -- each mutant applied to kin, emitted
# (stamp deleted, the mutant confirmed in gen/rust), compiled into a copy of the new driver
# tree, run over the inputs and compared with the unmutated driver; gen and kin restored.
R = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ae00c34952e6085fe/'
S = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1758/'
env = dict(os.environ, GOCACHE=R + '.cache/go-build', NOME_RENDER_LAZY='1')
INPUTS = [S + 'in/single300.html', S + 'in/split200.html'] + sorted(glob.glob(R + 'test/driver/render/*.html'))
MUTS = [
    ('model-released-at-the-loop-end', 'kin/projloop.kin',
     '    (cells-release history) (cells-release state) (cells-release pages)',
     '    (cells-release history) (cells-release state) (cells-release pages) (cells-release model)',
     'cells_release(model)'),
    ('frags-released-not-trimmed', 'kin/projloop.kin',
     '    (cells-trim texts) (cells-trim runs) (cells-trim uni) (cells-trim frags)',
     '    (cells-trim texts) (cells-trim runs) (cells-trim uni) (cells-release frags)',
     'cells_release(frags)'),
    ('lines-released-before-the-placements', 'kin/projloop.kin',
     '    (cells-trim texts) (cells-trim runs) (cells-trim uni) (cells-trim frags)',
     '    (cells-trim texts) (cells-trim runs) (cells-trim uni) (cells-trim frags) (cells-release lines)',
     'cells_release(lines)'),
    ('paint-arenas-dropped-not-trimmed', 'kin/emitloop.kin',
     '  (cells-trim steps) (cells-trim colours) (cells-trim borders) (cells-trim radii)',
     '  (cells-trim steps) (cells-trim colours) (cells-drop borders 0) (cells-trim radii)',
     'cells_drop(borders, 0)'),
]

def sha(path):
    return hashlib.sha1(open(path, 'rb').read()).hexdigest()[:12]

def run(drv, tag):
    out = {}
    for f in INPUTS:
        o = S + 'md-%s.txt' % tag
        with open(o, 'wb') as fh:
            r = subprocess.run([drv, '--stage=render', f], stdout=fh, stderr=subprocess.PIPE, env=env)
        out[os.path.basename(f)] = 'rc%d' % r.returncode if r.returncode else sha(o)
        os.remove(o)
    return out

base = run(S + 'new/build/driver-rust', 'ref')
print('reference', len(base), flush=True)
for name, path, old, new, probe in MUTS:
    p = R + path
    s = open(p).read()
    assert s.count(old) == 1, name
    open(p, 'w').write(s.replace(old, new))
    try:
        if os.path.exists(R + '.emit-stamp'):
            os.remove(R + '.emit-stamp')
        subprocess.run(['kin/scripts/emit'], cwd=R, env=env, capture_output=True)
        mod = os.path.splitext(os.path.basename(path))[0]
        g = open(R + 'gen/rust/nome/%s.rs' % mod).read()
        if probe not in g:
            print(name, 'NOT-EMITTED', flush=True); continue
        T = S + 'mut-src'
        shutil.rmtree(T, ignore_errors=True)
        shutil.copytree(S + 'new/build/build/rust', T)
        shutil.copy(R + 'gen/rust/nome/%s.rs' % mod, T + '/nome/%s.rs' % mod)
        r = subprocess.run(['rustc', '--edition', '2021', '-C', 'opt-level=3', '-C', 'codegen-units=1',
                            '-A', 'warnings', '-o', S + 'mut-drv', 'main.rs'], cwd=T, capture_output=True, text=True)
        if r.returncode != 0:
            print(name, 'COMPILE-FAIL (not counted)', r.stderr[-300:], flush=True); continue
        got = run(S + 'mut-drv', 'mut')
        diff = [k for k in base if base[k] != got[k]]
        print(name, 'RED' if diff else 'SURVIVED', diff, [got[k] for k in diff][:3], flush=True)
    finally:
        subprocess.run(['git', 'checkout', '--', path, 'gen'], cwd=R)
        shutil.rmtree(S + 'mut-src', ignore_errors=True)
        if os.path.exists(S + 'mut-drv'):
            os.remove(S + 'mut-drv')
print('MUTDRV-DONE')
