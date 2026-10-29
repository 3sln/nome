#!/usr/bin/env python3
"""Audit shipping licences and pinned font bytes. No upstream fetches."""
from pathlib import Path
import argparse, hashlib, json, re, subprocess
ROOT=Path(__file__).resolve().parents[1]
def inventory():
    rows=[]
    for line in (ROOT/'release/fonts.edn').read_text().splitlines():
        if not line.lstrip().startswith('{'):continue
        d=dict(re.findall(r':([\w-]+) "([^"]+)"',line));assert d['license'] in ['Apache-2.0','OFL-1.1']
        b=(ROOT/'host/go/resources/fonts'/d['file']).read_bytes();assert hashlib.sha256(b).hexdigest()==d['sha256'],d['file']
        rows.append(d)
    assert len(rows)==14 and len({r['file'] for r in rows})==14
    assert {p.name for p in (ROOT/'host/go/resources/fonts').glob('*.ttf')}=={r['file'] for r in rows}
    return rows
START='<!-- release-font-inventory -->'
def expected():
    rows=inventory();base=(ROOT/'THIRD_PARTY_NOTICES.md').read_text().split(START)[0].rstrip()
    return base+'\n\n'+START+'\n\nProduction font inventory (unmodified; source pins in release/fonts.edn):\n\n| File | Version | Licence | SHA-256 |\n|---|---|---|---|\n'+''.join(f'| {r["file"]} | {r["version"]} | {r["license"]} | `{r["sha256"]}` |\n' for r in rows)
def main():
    p=argparse.ArgumentParser();p.add_argument('--write',action='store_true');a=p.parse_args();want=expected()
    if a.write:(ROOT/'THIRD_PARTY_NOTICES.md').write_text(want)
    assert (ROOT/'THIRD_PARTY_NOTICES.md').read_text()==want,'stale THIRD_PARTY_NOTICES.md; bb release-audit --write'
    assert 'MIT License' in (ROOT/'LICENSE').read_text()
    for p in (ROOT/'release/licenses').iterdir():assert p.stat().st_size>20,p
    assert len(list((ROOT/'release/licenses').iterdir()))>=6
    subprocess.run([str(ROOT/'kin/scripts/font-catalog'),'--check'],cwd=ROOT,check=True)
    rust=(ROOT/'release/pkg/rust/Cargo.toml').read_text();assert '[dependencies]' not in rust,'new Rust dependency needs an inventory/licence review'
    for p in ['sdk/js/package.json','sdk/fonts/package.json']:
        d=json.loads((ROOT/p).read_text());assert not d.get('private');assert not d.get('dependencies'),'new runtime dependency needs audit'
    for path in ['release/pkg/rust/Cargo.toml','release/pkg/csharp/Nome.csproj','release/pkg/java/pom.xml']:
        s=(ROOT/path).read_text();assert 'MIT' in s and 'https://github.com/3sln/nome' in s
    print('ok release audit: MIT engine, standard-library hosts, 14 pinned fonts and full licences')
if __name__=='__main__':main()
