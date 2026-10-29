#!/usr/bin/env python3
"""D1197: targeted assertion-RED release mutations; exact restoration in finally."""
from pathlib import Path
import gzip,hashlib,json,subprocess
ROOT=Path(__file__).resolve().parents[1]
OUT=ROOT/'docs/research/data/d1197/mutations'
MUTANTS=[
 ('patch-increments-minor','tools/version.clj','"patch" (str a "." b "." (inc c))','"patch" (str a "." (inc b) ".0")',['bb','version','--self-test'],'bump patch'),
 ('ignore-c-types','tools/api_diff.py',"if path.endswith(('.h','.hpp','.d.ts')):return [norm(s)]","if path.endswith(('.h','.hpp','.d.ts')):return []",['bb','release-check'],'type changes alter surface'),
 ('font-pin-drift','release/fonts.edn','5b8031323becc9b8392735e58cd308655001e986c51bd54f7a05299315a370a8','0b8031323becc9b8392735e58cd308655001e986c51bd54f7a05299315a370a8',['bb','release-audit'],'Tinos-Regular.ttf'),
 ('draft-stops-page-one','tools/release_ops.py','if len(rows)<100:return None','if len(rows)>=0:return None',['bb','release-check'],'draft pagination'),
 ('cli-limit-ignored','host/cli/src/main.rs','cfg.limit(name, val.parse().map_err(|_| "--limit requires an i32 integer")?);','let _: i32 = val.parse().map_err(|_| "--limit requires an i32 integer")?;',['bb','package-check','--host','cli'],'CLI refusal'),
]
def main():
 OUT.mkdir(parents=True,exist_ok=True);lock=ROOT/'.mutation-lock'
 with lock.open('x') as f:f.write('D1197 release mutations\n')
 receipts=[]
 try:
  for label,name,before,after,cmd,expected in MUTANTS:
   path=ROOT/name;original=path.read_bytes();assert path.read_text().count(before)==1,(label,'mutation anchor')
   try:
    path.write_text(path.read_text().replace(before,after,1))
    r=subprocess.run([str(ROOT/'kin/scripts/cap'),'900',*cmd],cwd=ROOT,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
    with gzip.open(OUT/(label+'.txt.gz'),'wb') as f:f.write(r.stdout)
    assert r.returncode!=0 and expected.encode() in r.stdout,(label,r.returncode,r.stdout[-2500:])
    receipts.append({'name':label,'command':cmd,'exit':r.returncode,'assertion':expected,'original_sha256':hashlib.sha256(original).hexdigest()})
    print('RED',label,r.returncode,flush=True)
   finally:
    path.write_bytes(original);assert path.read_bytes()==original
  (OUT/'receipts.json').write_text(json.dumps(receipts,indent=2)+'\n')
 finally:lock.unlink()
if __name__=='__main__':main()
