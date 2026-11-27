#!/usr/bin/env python3
"""Assemble the optional WebAssembly pattern archive locally."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'tools'))
from wasm_hyphenation import split


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path)
    output = parser.parse_args().output.resolve()
    output.mkdir(parents=True, exist_ok=True)
    if shutil.disk_usage(output).free < 10 * 1024**3:
        raise RuntimeError('STOP: disk free below 10 GiB')
    with tempfile.TemporaryDirectory(dir=output, prefix='patterns-') as tmp:
        stage = Path(tmp)
        source = stage / 'source'
        source.mkdir()
        for name in ('hyphen.rs', 'hyphtable.rs'):
            shutil.copyfile(ROOT / 'gen/rust/nome' / name, source / name)
        split(source / 'hyphtable.rs', stage / 'patterns.bin')
        for name in ('package.json', 'index.mjs'):
            shutil.copyfile(Path(__file__).with_name(name), stage / name)
        notices = [ROOT / f'release/hyphenation/Hyphenation-{group}.txt'
                   for group in ('MIT', 'Portuguese', 'Swedish', 'Hungarian', 'Turkish')]
        (stage / 'THIRD_PARTY_NOTICES.md').write_text(
            '# Hyphenation pattern notices\n\n' +
            '\n'.join(path.read_text() for path in notices))
        env = dict(os.environ, npm_config_cache=str(output / '.npm-cache'),
                   npm_config_update_notifier='false')
        subprocess.run(['npm', 'pack', '--ignore-scripts', '--pack-destination', str(output)],
                       cwd=stage, env=env, check=True)


if __name__ == '__main__':
    main()
