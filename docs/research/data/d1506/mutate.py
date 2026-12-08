#!/usr/bin/env python3
"""D1506 mutants: each host's per-round face-table reset removed (the pre-fix append).
usage: mutate.py <repo> apply|restore"""
import sys, pathlib
repo = pathlib.Path(sys.argv[1]); mode = sys.argv[2]
M = [("host/go/nome/document.go", "\td.faces, d.derived = nil, nil\n", "\t// MUTANT d.faces, d.derived = nil, nil\n"),
     ("host/rust/src/nome.rs", "        self.faces.clear(); self.derived.clear();", "        // MUTANT self.faces.clear(); self.derived.clear();"),
     ("host/java/nome/Document.java", "        faces.clear(); derived.clear();", "        // MUTANT faces.clear(); derived.clear();"),
     ("host/csharp/Nome/Document.cs", "        faces.Clear(); derived.Clear();", "        // MUTANT faces.Clear(); derived.Clear();")]
for path, good, bad in M:
    p = repo / path; s = p.read_text()
    a, b = (good, bad) if mode == "apply" else (bad, good)
    assert s.count(a) == 1, (path, mode)
    p.write_text(s.replace(a, b))
print(mode, "ok")
