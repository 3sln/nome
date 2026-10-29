#!/usr/bin/env python3
"""Reviewable release operations adapted from emon. No automatic invocations.
next/summary/archive are local; draft/attach require an explicit caller.
"""
from pathlib import Path
import argparse, hashlib, json, os, re, subprocess, tempfile
from package import ROOT, version, run
REPO='3sln/nome'
def git(*a):return subprocess.check_output(['git',*a],cwd=ROOT,text=True).strip()
def output(k,v):
    print(f'{k}={v}')
    if os.environ.get('GITHUB_OUTPUT'):
        with open(os.environ['GITHUB_OUTPUT'],'a') as f:f.write(f'{k}={v}\n')
def gh(path,method='GET',body=None,optional=False):
    r=subprocess.run(['gh','api',path,'--method',method]+(['--input','-'] if body is not None else []),input=json.dumps(body) if body is not None else None,text=True,capture_output=True)
    if r.returncode:
        if optional and 'HTTP 404' in r.stderr:return None
        raise RuntimeError(r.stderr)
    return json.loads(r.stdout) if r.stdout else None

def find_release(tag,lookup=gh):
    # Like emon, list releases: the by-tag endpoint omits draft releases.
    page=1
    while True:
        rows=lookup(f'repos/{REPO}/releases?per_page=100&page={page}')
        assert isinstance(rows,list),'invalid release list'
        for row in rows:
            if row['tag_name']==tag:return row
        if len(rows)<100:return None
        page+=1

def main():
    p=argparse.ArgumentParser(description=__doc__);sub=p.add_subparsers(dest='op',required=True)
    r=sub.add_parser('record-version');r.add_argument('--version',required=True)
    n=sub.add_parser('next');g=n.add_mutually_exclusive_group(required=True);g.add_argument('--version');g.add_argument('--bump',choices=['major','minor','patch'])
    d=sub.add_parser('draft');d.add_argument('--tag',required=True);d.add_argument('--sha',required=True);d.add_argument('--notes',required=True,type=Path)
    a=sub.add_parser('attach');a.add_argument('--tag',required=True);a.add_argument('--dir',required=True,type=Path)
    a=sub.add_parser('archive');a.add_argument('--dir',required=True,type=Path);a.add_argument('--out',required=True,type=Path)
    s=sub.add_parser('summary');s.add_argument('--results',required=True)
    a=p.parse_args()
    if a.op=='record-version':
        assert a.version==version()
        roadmap=ROOT/'ROADMAP.md';s=roadmap.read_text();d=int(re.findall(r'^\| \[x\] \| D(\d+) \|',s,re.M)[-1])+1
        roadmap.write_text(s.rstrip()+f'\n\n| [x] | D{d} | RELEASE VERSION {a.version} | All version targets set together; release verification and patch policy run before drafting. |\n')
        output('decision','D'+str(d))
    elif a.op=='next':
        current=version()
        if a.version:v=a.version
        else:
            parts=list(map(int,current.split('.')));i=['major','minor','patch'].index(a.bump);parts[i]+=1;parts[i+1:]=[0]*(2-i);v='.'.join(map(str,parts))
        assert re.fullmatch(r'(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)',v),'version must be X.Y.Z'
        assert tuple(map(int,v.split('.')))>tuple(map(int,current.split('.'))),'version must increase'
        assert not git('tag','--list','v'+v),'tag exists'
        assert not find_release('v'+v),'release exists'
        output('version',v)
    elif a.op=='draft':
        sha=git('rev-parse',a.sha+'^{commit}')
        subprocess.run(['git','merge-base','--is-ancestor',sha,'origin/main'],cwd=ROOT,check=True)
        run('bb','version','--check',a.tag)
        tag=gh(f'repos/{REPO}/git/ref/tags/{a.tag}',optional=True)
        if tag:
            obj=tag['object']
            if obj['type']=='tag':obj=gh(f'repos/{REPO}/git/tags/{obj["sha"]}')['object']
            assert obj['sha']==sha,'tag targets a different commit'
        old=find_release(a.tag)
        assert old is None or old['draft'],'version already released'
        body={'tag_name':a.tag,'target_commitish':sha,'name':'nome '+a.tag,'draft':True,'prerelease':'-' in a.tag,'body':a.notes.read_text()}
        gh(f'repos/{REPO}/releases'+(f'/{old["id"]}' if old else ''),'PATCH' if old else 'POST',body)
    elif a.op=='archive':
        import shutil
        files=sorted(p for p in a.dir.rglob('*') if p.is_file() and (p.name.endswith(('.tar.gz','.zip'))))
        expected={f'nome-{host}-{version()}-{target}'+('.zip' if 'windows' in target else '.tar.gz') for host in ['c','pod','cli'] for target in ['x86_64-unknown-linux-gnu','aarch64-unknown-linux-gnu','x86_64-pc-windows-gnu','aarch64-apple-darwin','x86_64-apple-darwin']}
        assert {f.name for f in files}==expected,'missing or extra native release archives'
        a.out.mkdir(parents=True,exist_ok=True)
        names=set()
        for f in files:
            assert f.name not in names,'duplicate archive';names.add(f.name);shutil.copyfile(f,a.out/f.name)
        (a.out/'SHA256SUMS').write_text(''.join(hashlib.sha256((a.out/n).read_bytes()).hexdigest()+'  '+n+'\n' for n in sorted(names)))
    elif a.op=='attach':
        release=gh(f'repos/{REPO}/releases/tags/{a.tag}');assert not release['draft'],'release is still draft'
        old={x['name']:x for x in release['assets']}
        files=sorted(p for p in a.dir.iterdir() if p.is_file());assert any(p.name=='SHA256SUMS' for p in files)
        for f in files:
            if f.name in old:
                data=subprocess.check_output(['gh','api',f'repos/{REPO}/releases/assets/{old[f.name]["id"]}','-H','Accept: application/octet-stream'])
                assert hashlib.sha256(data).digest()==hashlib.sha256(f.read_bytes()).digest(),'existing release asset has different bytes: '+f.name
                print('already attached',f.name)
            else:run('gh','release','upload',a.tag,f,'--repo',REPO)
    elif a.op=='summary':
        print(a.results)
        assert all(x.split('=',1)[1]=='success' for x in a.results.split(',')),'partial or failed release: inspect individual jobs before retrying'
if __name__=='__main__':main()
