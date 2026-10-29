#!/usr/bin/env python3
"""Four compiling stock-policy mutants, restored byte-for-byte in finally."""
from pathlib import Path
import subprocess,shutil,json,os,hashlib,sys
repo=Path(__file__).resolve().parents[2];os.chdir(repo)
lock=Path('.mutation-lock')
out=Path('docs/research/data/d1193');out.mkdir(parents=True,exist_ok=True)
mutants=[
 ('only-first-dns-address','kin/resolverpolicy.kin','(set j (+ j 16))','(set j (blob-len text))',['unit','go']),
 ('trust-symlink-target','kin/resolverpolicy.kin','(sp-confined (bytes-blob root) text)','(sp-confined (bytes-blob root) (bytes-blob root))',['unit','go']),
 ('timeout-is-absent','kin/resolverpolicy.kin','(if (== status 7) (return (sp-end s 3 7)))','(if (== status 7) (return (sp-end s 1 7)))',['unit','go']),
 ('default-private-address-allowed','host/go/resources/resources.go','resolverpolicy.SpDefault(3), ""','int32(0), ""',['resolver-policy']),
]
selected=[m for m in mutants if not sys.argv[1:] or m[0] in sys.argv[1:]]
assert selected
backups={Path(m[1]):Path(m[1]).read_bytes() for m in selected}
results=json.loads((out/'mutations.json').read_text()) if sys.argv[1:] and (out/'mutations.json').exists() else []
lock.mkdir()
try:
 for name,path,before,after,gate in selected:
  source=Path(path);original=backups[source]
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  text=original.decode();assert text.count(before)==1,(name,text.count(before));source.write_text(text.replace(before,after))
  log=Path('/tmp/nome-g-mut-'+name+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb',*gate],stdout=f,stderr=subprocess.STDOUT)
   text=log.read_text();assert r.returncode!=0 and 'FAIL' in text,(name,r.returncode,text[-3000:])
   assert not any(v in text for v in ['could not compile','undefined:','error CS','syntax error','----- Error']),text[-3000:]
   results=[row for row in results if row['name']!=name]
   if name=='default-private-address-allowed':assert 'go answers differently' in text
   results.append(dict(name=name,exit=r.returncode,gate=gate,assertion_red=True,log_sha256=hashlib.sha256(log.read_bytes()).hexdigest(),tail=text[-3500:]))
   print(name,'assertion RED',flush=True)
  finally:source.write_bytes(original)
finally:
 for source,original in backups.items():source.write_bytes(original);assert source.read_bytes()==original
 lock.rmdir()
 subprocess.run(['kin/scripts/emit'],check=True,stdout=subprocess.DEVNULL)
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n')
assert all(any(row['name']==m[0] for row in results) for m in selected)
