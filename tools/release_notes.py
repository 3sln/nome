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
def section(changelog,version):
    # D1533: CHANGELOG.md's `## <version>` section, written by hand, leads the notes.
    m=re.search(r'^## '+re.escape(version)+r'[ \t]*\n(.*?)(?=^## |\Z)',changelog,re.M|re.S)
    return m[1].strip()+'\n\n' if m else ''
def render(v,base,changelog,new,old):
    body=f'# nome v{v}\n\n'+section(changelog,v)
    rows=sorted(((d,t) for d,t in new.items() if d not in old),key=lambda r:int(r[0][1:]))
    if not base:
        # D1533: a first release lists no rows -- the whole log is its history, and its
        # ticked rows were a few hundred unordered titles out of ~1,500 decisions.
        return body+'First release. Its history is the decision log in ROADMAP.md.\n'
    body+=f'Decisions since `{base}` (ROADMAP.md):\n\n'
    return body+''.join(f'- {d}: {t.strip()}\n' for d,t in rows)
def main():
    p=argparse.ArgumentParser();p.add_argument('--since');p.add_argument('--until',default='HEAD');p.add_argument('--version');p.add_argument('--out',type=Path);a=p.parse_args()
    ref=a.until+'^' if git('describe','--tags','--exact-match','--match','v[0-9]*',a.until,optional=True) else a.until
    base=a.since or git('describe','--tags','--abbrev=0','--match','v[0-9]*',ref,optional=True)
    old=decisions(git('show',base+':ROADMAP.md')) if base else {}
    new=decisions(git('show',a.until+':ROADMAP.md'))
    v=a.version or re.search(r':version "([^"]+)"',(ROOT/'version.edn').read_text())[1]
    cl=ROOT/'CHANGELOG.md'
    body=render(v,base,cl.read_text() if cl.exists() else '',new,old)
    if a.out:a.out.write_text(body)
    else:print(body,end='')
if __name__=='__main__':main()
