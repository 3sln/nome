#!/usr/bin/env python3
"""Prepare matched native/Chrome batches for compare.py."""
import argparse
import base64
from pathlib import Path
import shutil
import subprocess
import sys

REPO = Path(__file__).resolve().parents[2]
WORKLOADS = {
    'mixed': 200, 'invoices': 100, 'svg-invoices': 100, 'report': 10,
    'chromediff': len(list((REPO/'test/chromediff').glob('*.html'))),
    'book12': 1, 'book48': 1, 'book192': 1, 'realistic12': 1, 'realistic48': 1,
    'colbook12': 1, 'gridbook12': 1,
}
# D1427/D1429: book12 with the body's content inside one column flex container
# or one single-column grid, the workload that showed D1298's per-page relayout.
WRAPPED = {'colbook': 'display:flex;flex-direction:column', 'gridbook': 'display:grid'}


def prepare(work, kinds):
    work.mkdir(parents=True, exist_ok=True)
    for kind in kinds:
        folder = work/kind
        (folder/'fonts').mkdir(parents=True, exist_ok=True)
        shutil.copy(REPO/'test/fonts/LiberationSansBold.ttf', folder/'fonts')
        wrap = next((w for w in WRAPPED if kind.startswith(w)), None)
        if wrap:
            html = subprocess.check_output([
                sys.executable, REPO/'kin/scripts/benchbook.py', kind[len(wrap):]], text=True)
            html = html.replace('<body>', '<body><div style="'+WRAPPED[wrap]+'">', 1)
            (folder/'doc0.html').write_text(html.replace('</body>', '</div></body>', 1))
        elif kind.startswith(('book', 'realistic')):
            args = (['--realistic', kind[9:]] if kind.startswith('realistic')
                    else [kind[4:]])
            (folder/'doc0.html').write_bytes(subprocess.check_output([
                sys.executable, REPO/'kin/scripts/benchbook.py', *args]))
        elif kind == 'chromediff':
            # Keep fonts.css and asset resolution the same as the driver.
            corpus = REPO/'test/chromediff'
            shutil.copytree(corpus/'assets', folder/'assets', dirs_exist_ok=True)
            shutil.copytree(corpus/'fonts', folder/'fonts', dirs_exist_ok=True)
            shutil.copy(corpus/'fonts.css', folder/'fonts.css')
            for i, doc in enumerate(sorted(corpus.glob('*.html'))):
                shutil.copy(doc, folder/f'doc{i}.html')
        elif kind == 'report':
            for i in range(WORKLOADS[kind]):
                shutil.copy(REPO/'test/driver/render/table-report.html', folder/f'doc{i}.html')
        else:
            logo = base64.b64encode((REPO/'test/acceptance/assets/svg/logo.svg').read_bytes()).decode()
            logo_html = ('<header><img width="48" height="36" alt="Nome logo" '
                         'src="data:image/svg+xml;base64,' + logo + '">')
            for i in range(WORKLOADS[kind]):
                seed = i if kind == 'mixed' else i*2
                html = subprocess.check_output(
                    [sys.executable, REPO/'bench/path10x/smalldoc.py', str(seed)], text=True)
                if kind == 'svg-invoices':
                    html = html.replace('<header>', logo_html, 1)
                (folder/f'doc{i}.html').write_text(html)

        chrome = work/('chrome-'+kind)
        shutil.copytree(folder, chrome, dirs_exist_ok=True)
        if kind not in ('report', 'chromediff') and not kind.startswith('realistic'):
            for path in chrome.glob('*.html'):
                html = path.read_text()
                path.write_text(html.replace(
                    '</head>', '<style>@page{size:637.5px 825px;margin:0}</style></head>', 1))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('directory', type=Path)
    parser.add_argument('workloads', nargs='*', metavar='WORKLOAD')
    args = parser.parse_args()
    if set(args.workloads) - WORKLOADS.keys():
        parser.error('workload must be one of ' + ', '.join(WORKLOADS))
    prepare(args.directory, args.workloads or WORKLOADS)
