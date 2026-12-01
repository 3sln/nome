#!/usr/bin/env python3
"""D1406 mask-border mutants: each must turn `bb engine "b19 mask-border"` RED.

Takes .mutation-lock, restores every source in `finally` and re-emits.
Writes docs/research/data/d1406/mutations.txt.
"""
from pathlib import Path
import os, shutil, subprocess

repo = Path(__file__).resolve().parents[2]
os.chdir(repo)
out = repo / 'docs/research/data/d1406'
out.mkdir(parents=True, exist_ok=True)
lock = repo / '.mutation-lock'
lock.mkdir()
mutants = [
    ('middle not white without fill', 'kin/borderimage.kin',
     '(if (and (== (cells-at data (+ at 7)) 2) (and (> dw 0) (> dh 0)))',
     '(if (and (== (cells-at data (+ at 7)) 3) (and (> dw 0) (> dh 0)))'),
    ('luminance read as alpha', 'kin/htmlmask.kin',
     '(if (== (mv-key t rows el (us-mask-border-mode) 0) 1) (set bmode 0))',
     '(if (== (mv-key t rows el (us-mask-border-mode) 0) 1) (set bmode 1))'),
    ('border added to the layers, not multiplied', 'kin/htmlmask.kin',
     '(hm-group 1 bgray bnext)', '(hm-group 2 bgray bnext)'),
    ('slice offset added, not subtracted', 'kin/htmlmask.kin',
     '^I32 px (- tx dx) ^I32 py (- ty dy)', '^I32 px (+ tx dx) ^I32 py (- ty dy)'),
    ('one scale for both axes', 'kin/htmlmask.kin',
     '^I32 scale-y (be-scale 65536 th ch)', '^I32 scale-y (be-scale 65536 tw cw)'),
    ('mask does not reset mask-border', 'kin/shorthand.kin',
     '(while (< mask-side 6)', '(while (< mask-side 0)'),
    ('mask slice initial is border-image\'s', 'kin/borderimagevalue.kin',
     '(if (and (== mask 1) (>= sf st))', '(if (and (== mask 2) (>= sf st))'),
    ('mask border picture ids not after the background pictures', 'kin/paintfill.kin',
     '(cells-set ml (+ mb 1) (+ normal (cells-at ml (+ mb 1))))', '(cells-set ml (+ mb 1) (+ 0 (cells-at ml (+ mb 1))))'),
    ('clone read as slice', 'kin/htmlmask.kin',
     '(db-image-border ml record placed frags p box x y w h bpath pieces)',
     '(cells-set ml (+ record 6) 0) (db-image-border ml record placed frags p box x y w h bpath pieces)'),
    ('mask-image layers drawn for a mask border alone', 'kin/htmlmask.kin',
     '(if (== (ut-mask-image-active t rows el) 1)\n        (while', '(if (>= (ut-mask-image-active t rows el) 0)\n        (while'),
]
original = {path: Path(path).read_bytes() for _, path, *_ in mutants}
lines = ['D1406 mutants (kin/scripts/d1406-mutations.py): bb engine "b19 mask-border" -v, NOME_REQUIRE_TOOLS=1']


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
            code, text = run(['bb', 'engine', 'b19 mask-border', '-v'], '/tmp/nome-g-d1406-mutant.txt')
            assert not any(x in text for x in ['undefined:', 'could not compile', '----- Error', '# nome/']), text[-3000:]
            failed = [l.strip() for l in text.splitlines() if l.startswith('    b19 mask-border')]
            red = code != 0 and len(failed) > 0
            lines.append(f'{label}: {"RED" if red else "SURVIVED"} rc={code} ({len(failed)} rows: {"; ".join(failed[:4])})')
            print(lines[-1], flush=True)
        finally:
            Path(path).write_bytes(original[path])
finally:
    for path, data in original.items():
        Path(path).write_bytes(data)
    code, text = run(['kin/scripts/emit'], '/tmp/nome-g-d1406-restore.txt')
    assert code == 0, text[-2000:]
    assert all(Path(path).read_bytes() == data for path, data in original.items())
    (out / 'mutations.txt').write_text('\n'.join(lines) + '\n')
    lock.rmdir()
