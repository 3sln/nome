#!/usr/bin/env python3
"""Paired API batches versus warm Chrome, using two frozen driver builds.

bb driver build /tmp/before        # before changing kin
bb driver build /tmp/after         # after changing kin
python3 bench/path10x/rebaseline.py --before /tmp/before --after /tmp/after --output /tmp/results

The primary full-driver book comparison remains `chromebench interleave`.
This supplementary control uses ten alternating API/Chrome rounds (one
warm-up), and three large-book rounds by default. No gates run here.
"""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time

REPO = Path(__file__).resolve().parents[2]
CHROMEDIFF = len(list((REPO/'test'/'chromediff').glob('*.html')))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--before', type=Path, required=True)
    parser.add_argument('--after', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--reps', type=int, default=10)
    parser.add_argument('--large-reps', type=int, default=3)
    parser.add_argument('--workloads', nargs='+', choices=['mixed','invoices','svg-invoices','report','book12','book48','book192','chromediff'],
                        help='Only these workloads; omitted means the complete historical suite')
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
        subprocess.run(['python3', 'bench/path10x/workloads.py', work], check=True)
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
                for label, workloads, reps in [
                    ('batches', [('mixed',200), ('invoices',100), ('svg-invoices',100),
                                 ('report',10), ('chromediff',CHROMEDIFF), ('book12',1), ('book48',1)], args.reps),
                    ('book192', [('book192',1)], args.large_reps),
                ]:
                    if args.workloads:
                        workloads = [(kind,count) for kind,count in workloads if kind in args.workloads]
                    if not workloads:
                        continue
                    config = {}
                    for kind, count in workloads:
                        tasks = {}
                        for tag in ['before','after']:
                            for host in ['go','rust']:
                                tasks[tag+'-'+host] = {'command': [str(work/tag/(host+'-batch')),
                                    str(work/kind), str(work/kind if kind == 'chromediff' else REPO/'test'),
                                    str(count)], 'docs': count}
                        tasks['chrome'] = {'command': ['node', str(REPO/'bench/path10x/smalldocscdp.mjs'),
                            endpoint, str(browser.pid), str(work/('chrome-'+kind)), str(count)],
                            'docs': count, 'cdp': True}
                        config[kind] = tasks
                    config_path = output/(label+'-config.json')
                    config_path.write_text(json.dumps(config, indent=2)+'\n')
                    result_path = output/(label+'.json')
                    subprocess.run(['python3', 'bench/path10x/compare.py', config_path, result_path, str(reps)], check=True)
                    result = json.loads(result_path.read_text())
                    result['chrome_version'] = version
                    result_path.write_text(json.dumps(result, indent=2)+'\n')
            finally:
                browser.terminate()
                try: browser.wait(timeout=10)
                except subprocess.TimeoutExpired: browser.kill(); browser.wait()


if __name__ == '__main__':
    main()
