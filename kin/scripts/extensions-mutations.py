#!/usr/bin/env python3
"""D1198: compiled extension mutants with exact restoration in finally."""
from pathlib import Path
import gzip,hashlib,json,os,shutil,subprocess
repo=Path(__file__).resolve().parents[2];os.chdir(repo)
out=repo/'docs/research/data/d1198';out.mkdir(parents=True,exist_ok=True)
mutants=[
 ('ignore-extension-flag','kin/propname.kin',b'(if (== (sk-extensions-on) 0) (return -1))',b'(if (== (sk-extensions-on) 7) (return -1))','TestExtensionPropertiesAndCatalogMetadataAreUnknownByDefault'),
 ('drop-true-viewer-preference','kin/extensionpdf.kin',b'(if (== c 116) (set value 1))',b'(if (== c 116) (set value 0))','TestExtensionPdfBooleansDecodeCssAndRetainFalse'),
 ('keep-disabled-descriptors','kin/values.kin',b'(if (!= (xn-name-of (sk-extensions-on) b at-start at-end) 0) (return 0))',b'(if (!= (xn-name-of 1 b at-start at-end) 0) (return 0))','TestResolveSheetExtensionsOffPrunesPropertiesAndDescriptors'),
 ('truncate-copy-count-range','kin/extensionpdf.kin',b'(if (or (> v 214748364) (and (== v 214748364) (> digit 7))) (return -1))',b'(if (> v 214748363) (return -1))','TestExtensionPdfCopyCountIsAPositiveBoundedInteger'),
]
# Descriptor lookup itself also has a flag. Bypass both locks in the same mutant.
lock=Path('.mutation-lock');lock.mkdir()
backups={Path(m[1]):Path(m[1]).read_bytes() for m in mutants}
for i,(p,b) in enumerate(backups.items()):(lock/f'source-{i}.bin').write_bytes(b)
records=[]
try:
 for name,path,before,after,assertion in mutants:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  source=Path(path);original=backups[source];assert original.count(before)==1,name
  changed=original.replace(before,after)
  if name=='keep-disabled-descriptors':changed=changed.replace(b'(xn-descriptor-of (sk-extensions-on) b name-start name-end)',b'(xn-descriptor-of 1 b name-start name-end)')
  source.write_bytes(changed)
  print('START '+name,flush=True)
  log=Path('/tmp/nome-g-mut-'+name+'-a.txt')
  try:
   with log.open('wb') as f:r=subprocess.run(['kin/scripts/cap','900','bb','unit','go'],stdout=f,stderr=subprocess.STDOUT)
   text=log.read_text()
   assert r.returncode!=0 and assertion in text,(name,r.returncode,text[-6000:])
   assert not any(x in text for x in ['could not compile','undefined:','syntax error','----- Error','not in scope']),text[-6000:]
   (out/(name+'.txt.gz')).write_bytes(gzip.compress(log.read_bytes(),mtime=0))
   records.append(dict(name=name,path=path,gate=['unit','go'],exit=r.returncode,assertion_red=True,assertion=assertion,restored_sha256=hashlib.sha256(original).hexdigest()))
   print('ASSERTION RED '+name,flush=True)
  finally:source.write_bytes(original);assert source.read_bytes()==original
finally:
 for p,b in backups.items():p.write_bytes(b);assert p.read_bytes()==b
 for p in lock.iterdir():p.unlink()
 lock.rmdir()
 subprocess.run(['kin/scripts/emit'],check=True,stdout=subprocess.DEVNULL)
(out/'mutations.json').write_text(json.dumps(records,indent=2)+'\n')
assert len(records)==len(mutants)
print('Restored and re-emitted; full unit and engine must follow.',flush=True)
