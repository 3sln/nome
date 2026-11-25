#!/usr/bin/env python3
"""Paired API batches versus warm Chrome, using two frozen driver builds.

bb driver build /tmp/before        # before changing kin
bb driver build /tmp/after         # after changing kin
python3 bench/path10x/rebaseline.py --before /tmp/before --after /tmp/after --output /tmp/results

The primary full-driver book comparison remains `chromebench interleave`.
This supplementary control uses ten alternating API/Chrome rounds (one
warm-up), and three rounds for book192 and both realistic books by default.
"""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time

from workloads import REPO, WORKLOADS, prepare


def realistic_scaling(summary):
    """Compare median native cost per page between the 12- and 48-chapter books."""
    if not {'realistic12', 'realistic48'} <= summary.keys():
        return {}
    report = {}
    for tag, small in summary['realistic12'].items():
        if tag == 'chrome':
            continue
        large = summary['realistic48'][tag]
        report[tag] = {}
        for metric in ('cpu', 'instructions'):
            key = metric + '_median'
            if key in small and key in large:
                small_cost = small[key] / small['pages']
                large_cost = large[key] / large['pages']
                ratio = large_cost / small_cost
                report[tag][metric] = dict(per_page_12=small_cost, per_page_48=large_cost,
                                           ratio=ratio, above_10_percent=ratio > 1.10)
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--before', type=Path, required=True)
    parser.add_argument('--after', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--reps', type=int, default=10)
    parser.add_argument('--large-reps', type=int, default=3)
    parser.add_argument('--workloads', nargs='+', choices=WORKLOADS,
                        help='Only these workloads; omitted means the complete checkpoint suite')
    args = parser.parse_args()
    assert args.reps >= 3 and args.large_reps >= 3
    before, after, output = [p.resolve() for p in [args.before, args.after, args.output]]
    os.chdir(REPO)
    if shutil.disk_usage(REPO).free < 10 * 1024**3:
        raise RuntimeError('Disk below 10 GiB; stop')
    output.mkdir(parents=True, exist_ok=True)
    chrome = shutil.which(os.environ.get('NOME_CHROME', '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'))
    assert chrome, 'Chrome missing; set NOME_CHROME'
    version = subprocess.check_output([chrome, '--disable-features=MacAppCodeSignClone', '--version'], text=True).strip()
    with tempfile.TemporaryDirectory(prefix='nome-rebaseline-') as scratch:
        work = Path(scratch)
        selected = args.workloads or WORKLOADS
        prepare(work, selected)
        for tag, drivers in [('before', before), ('after', after)]:
            subprocess.run(['bench/path10x/native.sh', drivers, work/tag], check=True)
        profile = work/'chrome-profile'
        with (work/'chrome.log').open('w') as log:
            browser = subprocess.Popen([chrome, '--disable-features=MacAppCodeSignClone', '--headless',
                '--disable-gpu', '--no-sandbox', '--remote-debugging-port=0',
                '--user-data-dir='+str(profile), 'about:blank'], stdout=log, stderr=log)
            try:
                active = profile/'DevToolsActivePort'
                for _ in range(100):
                    if active.exists(): break
                    if browser.poll() is not None: raise RuntimeError('Chrome exited')
                    time.sleep(.1)
                endpoint = 'http://127.0.0.1:'+active.read_text().splitlines()[0]
                large = ('book192', 'realistic12', 'realistic48')
                for label, workloads, reps in [
                    ('batches', [kind for kind in WORKLOADS if kind not in large], args.reps),
                    ('book192', ['book192'], args.large_reps),
                    ('realistic', ['realistic12', 'realistic48'], args.large_reps),
                ]:
                    config = {}
                    for kind in workloads:
                        if kind not in selected:
                            continue
                        count = WORKLOADS[kind]
                        tasks = {}
                        realistic = kind.startswith('realistic')
                        root = work/kind if realistic or kind == 'chromediff' else REPO/'test'
                        for tag in ['before','after']:
                            for host in ['go','rust']:
                                task = {'command': [str(work/tag/(host+'-batch')), str(work/kind),
                                                    str(root), str(count)], 'docs': count}
                                if realistic:
                                    # Allow the known super-linear baseline to finish under load.
                                    task.update(timeout=1800, env={'NOME_LIMIT_STAGE_MS': '1800000'})
                                tasks[tag+'-'+host] = task
                        tasks['chrome'] = {'command': ['node', str(REPO/'bench/path10x/smalldocscdp.mjs'),
                            endpoint, str(browser.pid), str(work/('chrome-'+kind)), str(count)],
                            'docs': count, 'cdp': True}
                        config[kind] = tasks
                    if not config:
                        continue
                    config_path = output/(label+'-config.json')
                    config_path.write_text(json.dumps(config, indent=2)+'\n')
                    result_path = output/(label+'.json')
                    subprocess.run(['python3', 'bench/path10x/compare.py', config_path, result_path, str(reps)], check=True)
                    result = json.loads(result_path.read_text())
                    result['chrome_version'] = version
                    if label == 'realistic':
                        result['native_scaling'] = realistic_scaling(result['summary'])
                    result_path.write_text(json.dumps(result, indent=2)+'\n')
            finally:
                browser.terminate()
                try: browser.wait(timeout=10)
                except subprocess.TimeoutExpired: browser.kill(); browser.wait()


if __name__ == '__main__':
    main()
