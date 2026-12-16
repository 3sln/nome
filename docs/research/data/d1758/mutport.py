import subprocess, sys, os
# mutport.py: the D1758 port mutants, each applied, `kin/scripts/unit ARM` run, the file restored.
R = '/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-ae00c34952e6085fe/'
MUTS = [
    ('rust-trim-drops-a-cell', 'host/rust/src/port.rs', 'rust',
     'pub fn cells_trim(c: &mut Cells) {\n    c.v.shrink_to_fit();',
     'pub fn cells_trim(c: &mut Cells) {\n    let k = c.v.len().saturating_sub(1); c.v.truncate(k);\n    c.v.shrink_to_fit();'),
    ('go-trim-short-copy', 'host/go/port/scratch.go', 'go',
     '\tnext := make([]int32, n)\n\tcopy(next, c.V)\n\tc.V = next\n}',
     '\tnext := make([]int32, n-1)\n\tcopy(next, c.V)\n\tc.V = next\n}'),
    ('csharp-reserve-unguarded', 'host/csharp/Nome/Port.cs', 'csharp',
     '        if (want > c.V.Length) {\n            System.Array.Resize(ref c.V, want);',
     '        if (want != c.V.Length) {\n            System.Array.Resize(ref c.V, want);'),
]
env = dict(os.environ, GOCACHE=R + '.cache/go-build')
for name, path, arm, old, new in MUTS:
    p = R + path
    s = open(p).read()
    assert s.count(old) == 1, name
    open(p, 'w').write(s.replace(old, new))
    try:
        r = subprocess.run(['kin/scripts/cap', '1500', 'kin/scripts/unit', arm], cwd=R, env=env,
                           capture_output=True, text=True)
        out = r.stdout + r.stderr
        fails = [l for l in out.splitlines() if 'FAIL' in l][:3]
        verdict = 'RED' if (r.returncode != 0 or fails) else 'SURVIVED'
        print(name, verdict, 'rc=%d' % r.returncode, fails, flush=True)
    finally:
        subprocess.run(['git', 'checkout', '--', path], cwd=R)
print('MUTPORT-DONE')
