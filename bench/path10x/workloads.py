#!/usr/bin/env python3
"""Prepare matched native/Chrome batches for compare.py (output directory argument)."""
import base64
import os
from pathlib import Path
import shutil
import subprocess
import sys

repo = Path(__file__).resolve().parents[2]
work = Path(sys.argv[1]).resolve()
work.mkdir(parents=True, exist_ok=True)
os.chdir(repo)
kinds = ['mixed', 'invoices', 'svg-invoices', 'report', 'book12', 'book48', 'book192', 'chromediff']
logo = base64.b64encode(Path('test/acceptance/assets/svg/logo.svg').read_bytes()).decode()
logo_html = '<header><img width="48" height="36" alt="Nome logo" src="data:image/svg+xml;base64,'+logo+'">'
for kind in kinds:
    folder = work/kind
    folder.mkdir(exist_ok=True)
    (folder/'fonts').mkdir(exist_ok=True)
    shutil.copy('test/fonts/LiberationSansBold.ttf', folder/'fonts')
    if kind.startswith('book'):
        (folder/'doc0.html').write_bytes(subprocess.check_output([
            'python3', 'kin/scripts/benchbook.py', kind[4:]]))
        continue
    if kind == 'chromediff':
        # bb chromediff's realistic corpus (D1229), top level only: each
        # document keeps its directory, so fonts.css and assets/ resolve as
        # they do for the driver; the batch harness's root is this folder.
        corpus = repo/'test'/'chromediff'
        shutil.copytree(corpus/'assets', folder/'assets', dirs_exist_ok=True)
        shutil.copytree(corpus/'fonts', folder/'fonts', dirs_exist_ok=True)
        shutil.copy(corpus/'fonts.css', folder/'fonts.css')
        for i, doc in enumerate(sorted(corpus.glob('*.html'))):
            shutil.copy(doc, folder/f'doc{i}.html')
        continue
    if kind == 'report':
        for i in range(10):
            (folder/f'doc{i}.html').write_text(Path('test/driver/render/table-report.html').read_text())
        continue
    for i in range(200 if kind == 'mixed' else 100):
        seed = i if kind == 'mixed' else i*2
        html = subprocess.check_output(['python3', 'bench/path10x/smalldoc.py', str(seed)]).decode()
        if kind == 'svg-invoices':
            html = html.replace('<header>', logo_html, 1)
        (folder/f'doc{i}.html').write_text(html)
for kind in kinds:
    folder = work/('chrome-'+kind)
    shutil.copytree(work/kind, folder, dirs_exist_ok=True)
    for path in folder.glob('*.html'):
        html = path.read_text()
        if kind not in ('report', 'chromediff'):
            html = html.replace('</head>', '<style>@page{size:637.5px 825px;margin:0}</style></head>', 1)
        path.write_text(html)
