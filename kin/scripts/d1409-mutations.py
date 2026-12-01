#!/usr/bin/env python3
"""D1409 mutants (BackgroundImage, feImage loops, HTML feImage): each must turn
`bb engine "svg b19"` RED.

Takes .mutation-lock, restores every source in `finally` and re-emits.
Writes docs/research/data/d1409/mutations.txt.
"""
from pathlib import Path
import os, shutil, subprocess

repo = Path(__file__).resolve().parents[2]
os.chdir(repo)
out = repo / 'docs/research/data/d1409'
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
mutants = [
    ('an isolating group does not start the backdrop', 'kin/backdroptape.kin',
     '(if (== (bt-isolating prefix at) 1) (return (dl-next prefix at)))',
     '(if (== (bt-isolating prefix at) 2) (return (dl-next prefix at)))'),
    ('the element\'s own group taken as its isolation group', 'kin/backdroptape.kin',
     '(if (and (== (dl-op prefix top) 7) (== (dl-next prefix top) (cells-len prefix))) (set i (- i 1)))',
     '(if (and (== (dl-op prefix top) 7) (== (dl-next prefix top) -1)) (set i (- i 1)))'),
    ('the backdrop drawn in the tape\'s space, not the element\'s', 'kin/backdroptape.kin',
     '(dl-put-transform commands inverse)\n        (cells-append commands prefix start',
     '(cells-append commands prefix start'),
    ('BackgroundAlpha read as BackgroundImage', 'kin/filtergraph.kin',
     '(do (fq-copy paints (* n 3) n out) (return 0)))',
     '(do (fq-copy paints (* n 2) n out) (return 0)))'),
    ('the filter wrapper always a Form', 'kin/svgimage.kin',
     '(if (and (== packed 255) (== (si-backdrop-scope child) 1))',
     '(if (and (== packed 256) (== (si-backdrop-scope child) 1))'),
    ('the loop walk records the target, not the user', 'kin/svgpaint.kin',
     '(if (== state 1) (cells-push out user))',
     '(if (== state 1) (cells-push out (+ target (- user user))))'),
    ('a cut filter still drawn', 'kin/svgpaint.kin',
     '(if (== (sg-in loops el) 1) (return 0))))',
     '(if (== (sg-in loops el) 2) (return 0))))'),
    ('an HTML feImage tape left at the user origin', 'kin/svgfilter.kin',
     '(cells-push tapes 13) (cells-push tapes 6) (cells-append tapes place 0 6)',
     '(cells-push tapes 13) (cells-push tapes 6) (cells-push tapes 65536) (cells-push tapes 0) (cells-push tapes 0) (cells-push tapes 65536) (cells-push tapes 0) (cells-push tapes 0)'),
    ('an HTML feImage image always stretched', 'kin/htmlfilter.kin',
     '(return (- -2 (sv-aspect (bytes-blob aspect))))))',
     '(return (- -2 9))))'),
]
import sys
if len(sys.argv) > 1:
    mutants = [m for m in mutants if any(k in m[0] for k in sys.argv[1:])]
original = {path: Path(path).read_bytes() for _, path, *_ in mutants}
lines = ['D1409 mutants (kin/scripts/d1409-mutations.py): bb engine "svg b19" -v, NOME_REQUIRE_TOOLS=1']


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
            code, text = run(['bb', 'engine', 'svg b19', '-v'], '/tmp/nome-g-d1409-mutant.txt')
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
    code, text = run(['kin/scripts/emit'], '/tmp/nome-g-d1409-restore.txt')
    assert code == 0, text[-2000:]
    assert all(Path(path).read_bytes() == data for path, data in original.items())
    previous = (out / 'mutations.txt').read_text() if (out / 'mutations.txt').exists() and len(sys.argv) > 1 else ''
    (out / 'mutations.txt').write_text(previous + '\n'.join(lines) + '\n')
    lock.rmdir()
