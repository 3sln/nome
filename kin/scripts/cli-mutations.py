#!/usr/bin/env python3
"""Mutants of the CLI's resource store (B15, D1366): each must turn `bb cli`
red. Writes docs/research/data/d1366/mutations.txt. Takes .mutation-lock."""
from pathlib import Path
import subprocess, sys

repo = Path(__file__).resolve().parents[2]
store = 'host/cli/src/store.rs'
main = 'host/cli/src/main.rs'
MUTANTS = [
    ('digest not compared', store, '    if got != sha256 {\n        return Err(format!("sha256 mismatch', '    if false {\n        return Err(format!("sha256 mismatch'),
    ('size not compared', store, '    if data.len() as u64 != bytes {', '    if false {'),
    ('cache read unverified', store, '        match verify(&data, bytes, sha256) {\n            Ok(()) => Some(data),', '        match Ok::<(), String>(()) {\n            Ok(()) => Some(data),'),
    ('download kept unverified', store, '        verify(&data, entry.bytes, &entry.sha256).map_err(|e| format!("fetching {} from {}: {e}", entry.id, entry.url))?;', ''),
    ('lock digest not required', store, '            Some(e) if e.sha256 == l.sha256 && e.bytes == l.bytes => self.get(e),', '            Some(e) => self.get(e),'),
    ('lock header not required', store, '            Some((_, l)) if l.trim_end() == LOCK_HEADER => {}', '            Some(_) => {}'),
    ('lockfile ignored for auto-fetch', main, '            if let Some((path, _)) = &store.lock {\n                hints.push', '            if let Some((path, _)) = None::<&(PathBuf, ())> {\n                hints.push'),
    ('lock pin keeps a second dictionary for a tag', store, '            && !(l.kind == Kind::Hyphenation && entry.kind == Kind::Hyphenation && lower(&l.tags).iter().any(|t| want.contains(t))));', ');'),
    ('http allowed', store, '    let rest = url.strip_prefix("https://")', '    let rest = url.strip_prefix("https://").or_else(|| url.strip_prefix("http://"))'),
    ('redirects followed', store, '"--max-redirs", "0",', '"--location", "--max-redirs", "5",'),
]
lock = repo / '.mutation-lock'
lock.mkdir()
results = []
try:
    for name, path, old, new in MUTANTS:
        p = repo / path
        orig = p.read_bytes(); text = orig.decode()
        assert text.count(old) == 1, name
        try:
            p.write_text(text.replace(old, new, 1))
            r = subprocess.run(['kin/scripts/cap', '1800', 'bb', 'cli'], cwd=repo, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            o = r.stdout.decode(errors='replace').splitlines()
            fails = [l.strip() for l in o if l.startswith('  FAIL')]
            red = r.returncode != 0 and fails
            results.append(f'{name}: {"RED" if red else "SURVIVED"} -- rc={r.returncode}; ' + ' | '.join(fails[:3]))
            print(results[-1], flush=True)
        finally:
            p.write_bytes(orig)
finally:
    lock.rmdir()
out = repo / 'docs/research/data/d1366'
out.mkdir(parents=True, exist_ok=True)
(out / 'mutations.txt').write_text('\n'.join(results) + '\n')
sys.exit(0 if all(' RED ' in r for r in results) else 1)
