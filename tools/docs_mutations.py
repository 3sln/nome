#!/usr/bin/env python3
"""D1206 negative controls over the actual docs gate; local artifacts must exist.
Every mutation restores exact original bytes in finally and records its RED reason.
"""
from pathlib import Path
import gzip
import hashlib
import json
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / 'docs/research/data/d1206/mutations'


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    lock = ROOT / '.mutation-lock'
    receipts = []
    def mutate(name, changes, command, expected):
        originals = {ROOT / p: (ROOT / p).read_bytes() for p in changes}
        with tempfile.TemporaryDirectory(prefix='nome-docs-mutation-') as tmp:
            for i, (path, data) in enumerate(originals.items()): (Path(tmp) / str(i)).write_bytes(data)
            try:
                for relative, change in changes.items():
                    path = ROOT / relative
                    before = originals[path]
                    after = change(before)
                    assert before != after, ('inactive mutation', name)
                    path.write_bytes(after)
                started = time.monotonic()
                result = subprocess.run(['kin/scripts/cap', '900', *command], cwd=ROOT,
                                        stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
                text = result.stdout.decode(errors='replace')
                (OUT / (name + '.txt.gz')).write_bytes(gzip.compress(result.stdout, mtime=0))
                assert result.returncode not in (0, 124, 137), ('survivor/timeout', name, result.returncode)
                assert expected in text, ('wrong failure', name, text[-2000:])
                receipts.append({'name': name, 'command': command, 'exit': result.returncode,
                                 'assertion': expected, 'seconds': round(time.monotonic()-started, 2)})
                print('RED', name, ':', expected, flush=True)
            finally:
                for path, data in originals.items(): path.write_bytes(data)
                assert all(path.read_bytes() == data for path, data in originals.items())
                for row in receipts:
                    if row['name'] == name:
                        row['restored_sha256'] = {str(p.relative_to(ROOT)): hashlib.sha256(b).hexdigest()
                                                  for p, b in originals.items()}
    # Never replace another session's lock.
    with lock.open('x') as f: f.write('D1206 docs mutation controls\n')
    try:
        mutate('missing-property-row', {'docs/css-support.md': lambda b: b.replace(b'| 0 | `accent-color`', b'| 0 | `missing-property`', 1)},
               ['bb', 'docs', '--lint'], 'stale CSS support')
        mutate('displayed-source-drift', {'docs/snippets/rust.rs': lambda b: b.replace(b'Config::new()', b'Config::default()', 1)},
               ['bb', 'docs', '--lint'], 'snippet differs')
        mutate('unclassified-fence', {'docs/guide/go.md': lambda b: b.replace(b'go snippet=go.go', b'go', 1)},
               ['bb', 'docs', '--lint'], 'unclassified code block')
        mutate('stale-example-pdf', {'examples/report/output.pdf': lambda b: b+b'\n% mutated\n'},
               ['bb', 'docs', '--check'], 'stale example PDF')
        mutate('compiled-wrong-invoice', {'docs/snippets/rust.rs': lambda b: b.replace(b'engine.render(&source, medium)', b'engine.render(&source.replace("Invoice 1042", "Mutation 1042"), medium)', 1)},
               ['python3', '-c', 'import sys; sys.path.insert(0,"tools"); import docs; docs.packaged_snippets(("rust",))'], 'invoice content missing')
        mutate('ci-without-check', {'ci/gate-map.edn': lambda b: b.replace(b'"docs" ["--check"]', b'"docs" []', 1)},
               ['bb', 'ci', 'coverage'], 'docs gate must run --check')
        mutate('generator-drops-last-property', {'tools/docs.py': lambda b: b.replace(b'for i in range(0, len(rows), 10):', b'for i in range(0, len(rows)-10, 10):', 1)},
               ['bb', 'docs', '--lint'], 'stale CSS support')
        mutate('ci-plan-drops-arguments', {'tools/ci.clj': lambda b: b.replace(b'(get-in (config) [:arguments g] [])', b'[]', 1)},
               ['bb', 'release-check'], 'docs plan forwards --check')
    finally:
        lock.unlink()
        (OUT / 'receipts.json').write_text(json.dumps(receipts, indent=2)+'\n')
    assert len(receipts) == 8
    print('ok eight RED docs/packaging/CI mutations; all sources restored and lock removed')


if __name__ == '__main__': main()
