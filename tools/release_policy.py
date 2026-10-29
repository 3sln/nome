#!/usr/bin/env python3
"""0.x patch = no API change and byte-identical complete four-host inventory.
Minor releases may change API and bytes. The first release has no predecessor.
"""
from pathlib import Path
import argparse, json, os, shutil, subprocess, tempfile
from package import ROOT, run, version
from api_diff import surface, difference, git

def transition(current,old):
    import re
    def parts(v):
        assert re.fullmatch(r'(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)',v),'release versions must be numeric X.Y.Z'
        return tuple(map(int,v.split('.')))
    new,previous=parts(current),parts(old)
    assert new>previous,'release version must increase'
    return 'minor' if new[:2]!=previous[:2] else 'patch'

def main():
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--base');p.add_argument('--out',type=Path,default=ROOT/'dist/policy');a=p.parse_args()
    current=version();base=a.base
    if not base:
        r=subprocess.run(['git','describe','--tags','--abbrev=0','--match','v[0-9]*','HEAD^'],cwd=ROOT,text=True,capture_output=True)
        base=r.stdout.strip() if not r.returncode else None
    if not base:print('ok first release: no previous tag; patch constraints do not apply');return
    old=json.loads(subprocess.check_output(['bb','-e',f'(require \'[clojure.edn :as e] \'[cheshire.core :as j]) (println (j/generate-string (e/read-string (slurp *in*))))'],input=git('show',base+':version.edn').encode(),cwd=ROOT))['version']
    if transition(current,old)=='minor':print('ok major/minor release: API and bytes may change');return
    assert not difference(surface(base),surface()),'patch changed API, including declared host exceptions'
    a.out.mkdir(parents=True,exist_ok=True)
    # A sibling checkout finds ../kin just like the actual repository. No ref or
    # index is mutated, and no untracked working files enter the baseline.
    with tempfile.TemporaryDirectory(prefix='.nome-patch-',dir=ROOT.parent) as tmp:
        tree=Path(tmp)
        archive=subprocess.Popen(['git','archive',base],cwd=ROOT,stdout=subprocess.PIPE)
        subprocess.run(['tar','-x','-C',tree],stdin=archive.stdout,check=True);archive.stdout.close();assert archive.wait()==0
        generated={p.relative_to(tree):p.read_bytes() for p in (tree/'gen').rglob('*') if p.is_file()}
        run('bb','emit',cwd=tree)
        assert all((tree/p).read_bytes()==data for p,data in generated.items()),'current Kin changes tagged generated code; a patch needs the original release toolchain'
        before=tree/'drivers';run('bb','driver','build',before,cwd=tree)
        run('bb','emit');build=run('bb','driver','build',capture=True)
        after=Path(build.strip().splitlines()[-1].split(' into ')[-1].split(' in ')[-1])
        for cohort in range(4):run('python3','kin/scripts/overflow-inventory','--before',before,'--after',after,'--baseline',base,'--expect-after-identical','--cohort',str(cohort),'--output',a.out/f'inventory-{cohort}.json')
    print('ok patch: unchanged API and complete byte-identical corpus across four hosts')
if __name__=='__main__':main()
