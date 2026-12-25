#!/usr/bin/env python3
"""D1894: stage and build the packaged nome CLI as `bb cli` does (cargo build --release --offline)."""
from pathlib import Path
import os, shutil, subprocess, sys
ROOT = Path(sys.argv[1]).resolve(); S = Path(sys.argv[2])
sys.path.insert(0, str(ROOT / 'tools')); os.chdir(ROOT)
import package
stage = S / 'clistage'
if stage.exists(): shutil.rmtree(stage)
lib = stage / 'rust'; lib.mkdir(parents=True)
package.rust_tree(lib); package.common(lib); package.put(ROOT / 'release/pkg/rust/Cargo.toml', lib / 'Cargo.toml')
package.cli_tree(stage / 'cli')
env = dict(os.environ, CARGO_TARGET_DIR=str(ROOT / '.cache/d1901-cli-target'))
subprocess.run(['cargo', 'fetch', '--quiet'], cwd=stage / 'cli', env=env)
r = subprocess.run(['cargo', 'build', '--release', '--offline', '--quiet'], cwd=stage / 'cli', env=env)
if r.returncode: sys.exit(r.returncode)
shutil.copy(ROOT / '.cache/d1901-cli-target/release/nome', S / 'bin/nome')
shutil.rmtree(stage); print('built cli')
