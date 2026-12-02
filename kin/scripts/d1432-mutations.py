#!/usr/bin/env python3
"""D1432 mutants (an element's own group around its filter, fetched and
lettered feImages on HTML graphs, color(--name) in SVG content): each must
turn `bb engine "svg b19"` RED.

Takes .mutation-lock, restores every source in `finally` and re-emits.
Writes docs/research/data/d1432/mutations.txt.
"""
from pathlib import Path
import os, shutil, subprocess

repo = Path(__file__).resolve().parents[2]
os.chdir(repo)
out = repo / 'docs/research/data/d1432'
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
mutants = [
    ('an own group never given its parent\'s backdrop', 'kin/filterpaint.kin',
     '(if (== op 47) (return (fc-scope-reads data p)))',
     '(if (== op 47) (return 0))'),
    ('a parent <g>\'s group taken for the element\'s own', 'kin/filterpaint.kin',
     '(if (and (!= op 22) (and (!= op 4) (and (!= op 12) (and (!= op 18) (and (!= op 43) (!= op 45)))))) (return 0))',
     '(if (and (!= op 13) (and (!= op 22) (and (!= op 4) (and (!= op 12) (and (!= op 18) (and (!= op 43) (!= op 45))))))) (return 0))'),
    ('the parent\'s paint before the group left out', 'kin/filterpaint.kin',
     '(fc-copy outer 0 (cells-len outer) result) (fc-copy out 0 at result)',
     '(fc-copy outer 0 (cells-len outer) result)'),
    ('a mask\'s child not threaded', 'kin/filterpaint.kin',
     '(if (or (== op 3) (== op 21)) (let [^I32 placed (dl-arg data p 0)]',
     '(if (== op 3) (let [^I32 placed (dl-arg data p 0)]'),
    ('a fetched feImage not drawn', 'kin/htmlfilter.kin',
     '(if (> (sf-catalog-find catalog (bytes-blob wanted) found) 0)',
     '(if (> (sf-catalog-find catalog (bytes-blob wanted) found) 99999)'),
    ('the fetch key keeps its fragment', 'kin/htmlfilter.kin',
     '(while (and (< i (cells-len result)) (!= (cells-at result i) 35))',
     '(while (and (< i (cells-len result)) (!= (cells-at result i) -35))'),
    ('an HTML feImage drawn without fonts', 'kin/htmlfilter.kin',
     '(if (> (blobs-len faces) 0)\n        (do (tf-face-set',
     '(if (> (blobs-len faces) 99999)\n        (do (tf-face-set'),
    ('a profile colour in SVG dropped as unparseable', 'kin/svgstyle.kin',
     '(if (and (== named 1) (and (== (blob-u8 b i) 45) (== (blob-u8 b (- i 1)) 45))) (return 1))',
     '(if (and (== named 2) (and (== (blob-u8 b i) 45) (== (blob-u8 b (- i 1)) 45))) (return 1))'),
    ('stop-color not rewritten', 'kin/svgimage.kin',
     '(if (or (or (== p 1) (== p 2)) (or (== p 22) (or (== p 65) (== p 66)))) (return 1))',
     '(if (or (or (== p 1) (== p 2)) (or (== p 65) (== p 66))) (return 1))'),
    ('the profile an SVG attribute names not fetched', 'kin/cpplan.kin',
     '(== (cp-mentioned svgtext names nameat span) 1)',
     '(== (cp-mentioned svgtext names nameat span) 2)'),
    ('the attribute\'s profile colour kept over a document rule', 'kin/svginline.kin',
     '(== (su-value style index nodes cnames ctext cdt cdx cdb source prop 0 (new-bytes) (new-cells)) 1)))',
     '(== (su-value style index nodes cnames ctext cdt cdx cdb source prop 0 (new-bytes) (new-cells)) 2)))'),
]
import sys
if len(sys.argv) > 1:
    mutants = [m for m in mutants if any(k in m[0] for k in sys.argv[1:])]
original = {path: Path(path).read_bytes() for _, path, *_ in mutants}
lines = ['D1432 mutants (kin/scripts/d1432-mutations.py): bb engine "svg b19" -v, NOME_REQUIRE_TOOLS=1']


def run(args, log):
    assert shutil.disk_usage(repo).free >= 10 * 1024 ** 3, 'STOP disk floor'
    with open(log, 'w') as f:
        r = subprocess.run(['kin/scripts/cap', '1800', *args], stdout=f, stderr=subprocess.STDOUT,
                           env=dict(os.environ, NOME_REQUIRE_TOOLS='1'))
    return r.returncode, Path(log).read_text()


try:
    for label, path, before, after in mutants:
        source = original[path].decode()
        assert source.count(before) == 1, (label, before)
        Path(path).write_text(source.replace(before, after, 1))
        try:
            code, text = run(['bb', 'engine', 'svg b19', '-v'], str(repo / '.cache/d1432-mutant.txt'))
            assert not any(x in text for x in ['undefined:', 'could not compile', '----- Error', '# nome/']), text[-3000:]
            failed = [l.strip() for l in text.splitlines() if l.startswith('    svg b19')]
            red = code != 0 and len(failed) > 0
            lines.append(f'{label}: {"RED" if red else "SURVIVED"} rc={code} ({len(failed)} rows: {"; ".join(failed[:4])})')
            print(lines[-1], flush=True)
        finally:
            Path(path).write_bytes(original[path])
finally:
    for path, data in original.items():
        Path(path).write_bytes(data)
    code, text = run(['kin/scripts/emit'], str(repo / '.cache/d1432-restore.txt'))
    assert code == 0, text[-2000:]
    assert all(Path(path).read_bytes() == data for path, data in original.items())
    lock.rmdir()
    if len(sys.argv) == 1:
        (out / 'mutations.txt').write_text('\n'.join(lines) + '\n')
