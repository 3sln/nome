#!/usr/bin/env python3
"""Assemble the optional WebAssembly pattern archive locally."""
import argparse
import os
import re
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path)
    output = parser.parse_args().output.resolve()
    output.mkdir(parents=True, exist_ok=True)
    if shutil.disk_usage(output).free < 10 * 1024**3:
        raise RuntimeError('STOP: disk free below 10 GiB')
    with tempfile.TemporaryDirectory(dir=output, prefix='patterns-') as tmp:
        stage = Path(tmp)
        # The bundled dictionaries' registry blob (B15): what a native
        # default build links as `nome.hyphdefaults`.
        subprocess.run([sys.executable, str(ROOT / 'kin/scripts/hyphen.py'), str(ROOT / 'test/hyphen'),
                        '--defaults-blob', str(stage / 'patterns.bin')], check=True)
        shutil.copyfile(Path(__file__).with_name('index.mjs'), stage / 'index.mjs')
        shutil.copyfile(ROOT / 'LICENSE', stage / 'LICENSE')  # D1533: index.mjs is nome's MIT code
        shutil.copyfile(Path(__file__).with_name('README.md'), stage / 'README.md')  # D1595: its own README
        # D1486: the tracked manifest holds 0.0.0-dev; the staged one carries version.edn's version.
        version = re.fullmatch(r'\{:version "([^"]+)"\}\s*', (ROOT / 'version.edn').read_text())[1]
        (stage / 'package.json').write_text(
            Path(__file__).with_name('package.json').read_text().replace('0.0.0-dev', version))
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
