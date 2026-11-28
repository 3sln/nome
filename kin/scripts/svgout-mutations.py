#!/usr/bin/env python3
"""P5.15 mutation proof: each targeted mutant of the SVG writer must turn a gate RED.

Takes `.mutation-lock`, bakes one mutant into the tree at a time, re-emits,
runs the named gate (the svgout gate over the documents that discriminate, or
an engine row) and restores the sources in `finally`. A survivor is a weak
fixture and fails this script.
"""
import re, subprocess, sys
from pathlib import Path

repo = Path(__file__).resolve().parents[2]
lock = repo/'.mutation-lock'
MUTANTS = [
    ('cmap idDelta sign', 'kin/webfont.kin',
     '(cells-push deltas (bit-and (- g c) 65535))', '(cells-push deltas (bit-and (- c g) 65535))',
     'svgout', ['--only', 'svgout/text-links']),
    ('vector crop x from the crop y', 'kin/svgout.kin',
     '(so-px out (so-scale (dl-arg source at 13) iw vrw))', '(so-px out (so-scale (dl-arg source at 14) iw vrw))',
     'svgout', ['--only', 'borderimage-vector']),
    ('link rectangle not flipped', 'kin/svgout.kin',
     '(so-lu out (- bh y1))', '(so-lu out y1)',
     'svgout', ['--only', 'svgout/text-links']),
    ('linear gradient end from the wrong cell', 'kin/svgout.kin',
     '(sw-write out (sw-x2)) (so-px out (cells-at tape (+ end 4)))', '(sw-write out (sw-x2)) (so-px out (cells-at tape (+ end 2)))',
     'svgout', ['--only', 'svgout/paint']),
    ('alpha rounds up', 'kin/svgout.kin',
     '(quot (+ (* a 2000) 255) 510)', '(quot (+ (* a 2000) 510) 510)',
     'engine', ['public SVG']),
]


def run(args, log):
    with open(log, 'wb') as out:
        return subprocess.run([str(a) for a in args], cwd=repo, stdout=out, stderr=subprocess.STDOUT).returncode


def main():
    only = sys.argv[1:]
    lock.mkdir()
    backups = {path: (repo/path).read_bytes() for _, path, *_ in MUTANTS}
    survivors = []
    try:
        for name, path, old, new, gate, args in MUTANTS:
            if only and not any(o in name for o in only): continue
            text = backups[path].decode()
            assert text.count(old) == 1, (name, text.count(old))
            (repo/path).write_text(text.replace(old, new))
            assert run(['kin/scripts/emit'], '/tmp/nome-svgout-mut-emit.txt') == 0, name
            log = '/tmp/nome-svgout-mut-' + re.sub(r'\W+', '-', name) + '.txt'
            if gate == 'svgout':
                assert run(['kin/scripts/cap', '900', 'kin/scripts/driver', 'build'], log + '.build') == 0, name
                drivers = re.search(r'(?:into|in) (\S+)\s*$', Path(log + '.build').read_text())[1]
                code = run(['kin/scripts/cap', '1800', 'kin/scripts/svgout', '--drivers', drivers] + args, log)
            else:
                code = run(['kin/scripts/cap', '900', 'bb', 'engine'] + args, log)
            red = code != 0 or 'FAIL' in Path(log).read_text()
            print(f'  {"RED " if red else "SURVIVED"} {name} ({gate} {" ".join(args)})', flush=True)
            if not red: survivors.append(name)
            (repo/path).write_bytes(backups[path])
    finally:
        for path, data in backups.items(): (repo/path).write_bytes(data)
        subprocess.run([str(repo/'kin/scripts/emit')], cwd=repo, stdout=subprocess.DEVNULL)
        lock.rmdir()
    if survivors:
        print('svgout mutations FAIL: survivors ' + ', '.join(survivors)); sys.exit(1)
    print('svgout mutations PASS')


if __name__ == '__main__':
    main()
