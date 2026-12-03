#!/usr/bin/env python3
"""Release notes from ROADMAP decision rows since the previous reachable v* tag."""
import argparse, re, subprocess
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
def git(*args,optional=False):
    p=subprocess.run(['git',*args],cwd=ROOT,text=True,capture_output=True)
    if p.returncode and not optional:raise RuntimeError(p.stderr)
    return p.stdout.strip() if not p.returncode else ''
def decisions(s):return dict(re.findall(r'^\| \[x\] \| (D\d+) \| ([^|]+) \|',s,re.M))
def main():
    p=argparse.ArgumentParser();p.add_argument('--since');p.add_argument('--until',default='HEAD');p.add_argument('--version');p.add_argument('--out',type=Path);a=p.parse_args()
    ref=a.until+'^' if git('describe','--tags','--exact-match','--match','v[0-9]*',a.until,optional=True) else a.until
    base=a.since or git('describe','--tags','--abbrev=0','--match','v[0-9]*',ref,optional=True)
    old=decisions(git('show',base+':ROADMAP.md')) if base else {}
    new=decisions(git('show',a.until+':ROADMAP.md'))
    v=a.version or re.search(r':version "([^"]+)"',(ROOT/'version.edn').read_text())[1]
    body=f'# nome v{v}\n\n'+(f'Changes since `{base}`.' if base else 'First release.')+' Generated from the ROADMAP.md decision rows (D1459: the release publishes these notes).\n\n'
    body+=''.join(f'- {d}: {title.strip()}\n' for d,title in new.items() if d not in old)
    if a.out:a.out.write_text(body)
    else:print(body,end='')
if __name__=='__main__':main()
