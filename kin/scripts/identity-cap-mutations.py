#!/usr/bin/env python3
"""D1319: an identity arm that hangs is a FAIL, not a hang.

Each mutant makes one arm hang: two spin (the CPU cap must fire), one waits
(only the wall cap can fire). Each is baked into the tree, `bb identity` is run
under `cap 1800`, the file is restored in `finally`. A mutant is RED when the
gate exits non-zero AND prints the arm's `did not finish` FAIL line -- a hang
ending at the outer cap would print `capped after 1800s` instead, which is the
D1315 shape this guards against.
"""
import os, subprocess, time
from pathlib import Path
repo = Path(__file__).resolve().parents[2]
os.chdir(repo)
out = repo / 'docs/research/data/d1319'
out.mkdir(parents=True, exist_ok=True)
mutants = [
    ('M1 rust sink drops a minus sign (D1315 M1: the Rust arm reads its bundle back for ever)',
     'host/rust/src/port.rs', '    if v < 0 {\n        at -= 1;\n        buf[at] = b\'-\';',
     '    if v < -2147483647 {\n        at -= 1;\n        buf[at] = b\'-\';', {'NOME_IDENTITY_ARM_CPU': '60'}),
    ('M2 go marshal spins', 'host/go/nome/document.go',
     'func (d *Document) Marshal() string {\n',
     'func (d *Document) Marshal() string {\n\tfor spin := 1; spin != 0; spin |= 1 {\n\t}\n', {'NOME_IDENTITY_ARM_CPU': '60'}),
    ('M3 java marshal waits (no CPU)', 'host/java/nome/Document.java',
     '    public String marshal() {\n',
     '    public String marshal() {\n        try { Thread.sleep(3600000L); } catch (InterruptedException e) { }\n',
     {'NOME_IDENTITY_ARM_WALL': '120'}),
]
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for name, path, old, new, env in mutants:
        p = Path(path)
        orig = p.read_bytes()
        text = orig.decode()
        assert text.count(old) == 1, name
        try:
            p.write_text(text.replace(old, new))
            t = time.time()
            r = subprocess.run(['kin/scripts/cap', '1800', 'bb', 'identity'],
                               env=dict(os.environ, **env), stdout=subprocess.PIPE,
                               stderr=subprocess.STDOUT)
            o = r.stdout.decode(errors='replace')
            fails = [l.strip() for l in o.splitlines() if 'FAIL' in l]
            red = r.returncode != 0 and any('did not finish' in l for l in fails)
            results.append('%s: %s -- rc=%d in %.0fs (env %s) %s' % (
                name, 'RED' if red else 'SURVIVED', r.returncode, time.time() - t,
                env, ' | '.join(fails[:3])))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
(out / 'identity-mutations.txt').write_text('\n'.join(results) + '\n')
