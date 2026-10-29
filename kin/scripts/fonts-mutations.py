#!/usr/bin/env python3
"""B1 compiled policy/integrity mutants; always restore exact source bytes."""
from pathlib import Path
import gzip
import hashlib
import json
import os
import shutil
import subprocess

repo=Path(__file__).resolve().parents[2];os.chdir(repo)
out=repo/'docs/research/data/d1195';out.mkdir(parents=True,exist_ok=True)
mutants=[
 ('generic-as-literal','kin/fontpick.kin',b'(bf-family scratch 0 want 1)',b'(bf-family scratch 0 want 2)',['unit','go'],'TestBundledGenericsAndCompatibleAliases'),
 ('ignore-font-crc','kin/bundledfonts.kin',b'(== (bit-xor crc mask) expected)',b'(>= expected (i64 0))',['fonts','--probe'],'CRC rejects equal-length corruption'),
 ('changed-vendored-byte','host/go/resources/fonts/Tinos-Regular.ttf',None,None,['fonts','--pins'],'SHA-256'),
 ('forget-wasm-assets','host/wasm/src/lib.rs',b'if font >= 0 {\n        if let Some(bytes) = BUNDLED',b'if font < 0 {\n        if let Some(bytes) = BUNDLED',['wasm'],'warm raw render must use resolved bundled assets'),
]
lock=Path('.mutation-lock');lock.mkdir()
backups={Path(m[1]):Path(m[1]).read_bytes() for m in mutants}
for i,(path,raw) in enumerate(backups.items()):(lock/f'source-{i}.bin').write_bytes(raw)
(lock/'manifest.json').write_text(json.dumps({str(p):hashlib.sha256(b).hexdigest() for p,b in backups.items()},indent=2)+'\n')
records=[]
try:
 for name,path,before,after,gate,assertion in mutants:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  subprocess.run(['kin/scripts/emit'],check=True,stdout=subprocess.DEVNULL)
  source=Path(path);original=backups[source]
  if before is None:
   changed=bytearray(original);changed[len(changed)//2]^=1;source.write_bytes(changed)
  else:
   assert original.count(before)==1,name
   changed=original.replace(before,after)
   source.write_bytes(changed)
  print('START '+name,flush=True)
  log=Path('/tmp/nome-g-mut-'+name+'-b1.txt')
  try:
   with log.open('wb') as f:r=subprocess.run(['kin/scripts/cap','900','bb',*gate],stdout=f,stderr=subprocess.STDOUT)
   text=log.read_text()
   assert r.returncode!=0 and assertion in text,(name,r.returncode,text[-4000:])
   assert not any(x in text for x in ['declared and not used','could not compile','undefined:','error CS','not in scope','syntax error']),text[-4000:]
   record=dict(name=name,path=path,gate=gate,exit=r.returncode,assertion_red=True,log_sha256=hashlib.sha256(log.read_bytes()).hexdigest(),restored_source_sha256=hashlib.sha256(original).hexdigest())
   records.append(record)
   (out/(name+'.txt.gz')).write_bytes(gzip.compress(log.read_bytes(),mtime=0))
   print('ASSERTION RED '+name,flush=True)
  finally:
   source.write_bytes(original);assert source.read_bytes()==original
finally:
 for source,original in backups.items():source.write_bytes(original);assert source.read_bytes()==original
 for p in lock.iterdir():p.unlink()
 lock.rmdir()
 subprocess.run(['kin/scripts/emit'],check=True,stdout=subprocess.DEVNULL)
(out/'mutations.json').write_text(json.dumps(records,indent=2)+'\n')
assert len(records)==len(mutants)
print('All mutant sources restored byte-exactly; re-emitted. Run unit and engine on the restored tree.',flush=True)
