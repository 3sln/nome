# D1896 mutants: each baked into the host, `bb limits window-rss` run, restored in finally.
import pathlib, subprocess, sys, os
repo = pathlib.Path(sys.argv[1]); out = pathlib.Path(sys.argv[2])
mutants = [
  ("no-mapping", "host/rust/src/port.rs",
   "    let _ = MAPPING.try_with(|m| m.set(m.get() + 1));\n    MappedArenas(())", "    MappedArenas(())"),
  ("no-munmap", "host/rust/src/port.rs",
   "            pages::unmap(self.ptr.as_ptr(), self.cap * 4);\n", ""),
  ("eager-route-unguarded", "host/rust/src/nome.rs",
   "        if pull::pl_over(rows) == 0 { return false; }\n        // D1895: the windows' arenas are pages of their own, given back whole.\n        let _mapped = port::mapped_arenas();\n",
   "        if pull::pl_over(rows) == 0 { return false; }\n"),
]
lock = repo / '.mutation-lock'; lock.mkdir()
orig = {}
try:
    for name, f, a, b in mutants:
        p = repo / f
        orig.setdefault(p, p.read_bytes())
        s = orig[p].decode()
        assert s.count(a) == 1, name
        p.write_text(s.replace(a, b))
        env = dict(os.environ, GOCACHE=str(repo / '.cache/go-build'))
        r = subprocess.run(['kin/scripts/cap', '1500', 'bb', 'limits', 'window-rss'], cwd=repo, capture_output=True, text=True, env=env)
        text = r.stdout + r.stderr
        line = [l for l in text.splitlines() if 'window-rss' in l]
        verdict = 'RED' if (r.returncode != 0 or 'FAIL' in text) else 'GREEN(survived)'
        with open(out, 'a') as o:
            o.write('%s rc=%d %s %s\n' % (name, r.returncode, verdict, (line[-1].strip() if line else text[-300:])))
        p.write_bytes(orig[p])
finally:
    for p, b in orig.items(): p.write_bytes(b)
    lock.rmdir()
