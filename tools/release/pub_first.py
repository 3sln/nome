#!/usr/bin/env python3
"""The FIRST pub.dev publish of the Dart package, by the owner, once (D1486; emon tools/release/pub_first.clj).

pub.dev enables automated publishing only on a package that exists, so the first version is published by hand from the
release's own asset; every later version comes from pub.yml.

    python3 tools/release/pub_first.py --version X.Y.Z[-pre] [--dir DIR]

Downloads nome-dart-<version>.tar.gz and SHA256SUMS from the GitHub release v<version>, refuses a hash mismatch, unpacks it
(default ~/nome-dart-<version>), then for each package not yet on pub.dev runs `dart pub publish --dry-run`, asks, and runs
`dart pub publish` (which asks pub.dev for the owner's login). It never runs in CI and never stores a credential.
"""
from pathlib import Path
import argparse, hashlib, subprocess, sys, tarfile, urllib.error, urllib.request

REPO = '3sln/nome'
PACKAGES = ['nome']


def on_pub(pkg, v):
    try:
        with urllib.request.urlopen(f'https://pub.dev/api/packages/{pkg}/versions/{v}', timeout=30) as r: return r.status == 200
    except urllib.error.HTTPError as e:
        if e.code == 404: return False
        raise


def main():
    a = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    a.add_argument('--version', required=True); a.add_argument('--dir', type=Path)
    o = a.parse_args()
    v = o.version.removeprefix('v'); asset = f'nome-dart-{v}.tar.gz'
    d = (o.dir or Path.home() / f'nome-dart-{v}').expanduser(); d.mkdir(parents=True, exist_ok=True)
    subprocess.run(['gh', 'release', 'download', f'v{v}', '--repo', REPO, '--pattern', asset, '--pattern', 'SHA256SUMS', '--dir', d, '--clobber'], check=True)
    listed = next((l.split()[0] for l in (d / 'SHA256SUMS').read_text().splitlines() if l.strip().endswith('  ' + asset)), None)
    got = hashlib.sha256((d / asset).read_bytes()).hexdigest()
    if listed != got: sys.exit(f'{asset} is {got}, SHA256SUMS lists {listed}: refusing it')
    with tarfile.open(d / asset) as t: t.extractall(d, filter='data')
    for pkg in PACKAGES:
        pdir = d / f'nome-dart-{v}' / pkg
        if on_pub(pkg, v): print(f'{pkg} {v} is already on pub.dev: skipped'); continue
        subprocess.run(['dart', 'pub', 'publish', '--dry-run'], cwd=pdir, check=True)
        if input(f'publish {pkg} {v} to pub.dev now? [y/N] ').strip().lower() != 'y': sys.exit('stopped; nothing published')
        subprocess.run(['dart', 'pub', 'publish'], cwd=pdir, check=True)
    print('done: now enable automated publishing on each package (docs/releasing.md, "Dart: pub.dev", step 5)')


if __name__ == '__main__':
    main()
