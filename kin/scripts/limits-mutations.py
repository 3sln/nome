#!/usr/bin/env python3
"""Compiled production-limit mutants; every source restores byte-for-byte."""
from pathlib import Path
import subprocess,shutil,json,os,hashlib,sys,gzip
repo=Path(__file__).resolve().parents[2];os.chdir(repo)
mutants=[
 ('png-bit-width-overflow','kin/pngread.kin','^I64 bits (* (i64 width) (* (i64 channels) (i64 depth)))','^I64 bits (i64 (* width (* channels depth)))',['unit','go']),
 ('reset-total-pixels','kin/limits.kin','(+ (lk-budget-value budget 2) area)','area',['unit','go']),
 ('only-found-fetches','kin/resourcepolicy.kin','(and (>= outcome 0) (<= outcome 3))','(== outcome 0)',['unit','go']),
 ('unbounded-tree-grant','kin/limits.kin','(return (lk-tree-ceiling))','(return value)',['unit','go']),
 ('zero-host-clock','host/go/nome/document.go','time.Since(started).Nanoseconds()','(time.Since(started).Nanoseconds()*0)',['limits','prod-stage-ms']),
 ('woff-unbounded-inflate','kin/woff.kin','(iz-zlib-limit tmp plain st a b c e f orig)','(iz-zlib-limit tmp plain st a b c e f -1)',['woff','','-v']),
 ('png-unbounded-inflate','kin/pngread.kin','(iz-zlib-limit z raw st a b c d e filtered)','(iz-zlib-limit z raw st a b c d e -1)',['pngread','','-v']),
]
selected=[m for m in mutants if not sys.argv[1:] or m[0] in sys.argv[1:]];assert selected
out=Path('docs/research/data/d1194');out.mkdir(parents=True,exist_ok=True)
records=json.loads((out/'mutations.json').read_text()) if (out/'mutations.json').exists() else []
backups={Path(m[1]):Path(m[1]).read_bytes() for m in selected}
lock=Path('.mutation-lock');lock.mkdir()
manifest=[]
for i,(source,raw) in enumerate(backups.items()):
 backup='source-'+str(i)+'.bin';(lock/backup).write_bytes(raw)
 manifest.append(dict(source=str(source),backup=backup,sha256=hashlib.sha256(raw).hexdigest()))
(lock/'manifest.json').write_text(json.dumps(manifest,indent=2)+'\n')
try:
 for name,path,before,after,gate in selected:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  source=Path(path);original=backups[source];text=original.decode();assert before in text,name
  if name!='zero-host-clock':assert text.count(before)==1,(name,text.count(before))
  source.write_text(text.replace(before,after));log=Path('/tmp/nome-g-mut-'+name+'-c2.txt')
  print('START '+name,flush=True)
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb',*gate],stdout=f,stderr=subprocess.STDOUT)
   text=log.read_text();assert r.returncode!=0,(name,r.returncode,text[-4000:])
   if not name.endswith('unbounded-inflate'):assert 'FAIL' in text,(name,text[-4000:])
   assert not any(v in text for v in ['could not compile','cannot use ','undefined:','error CS','syntax error','----- Error','refused the limits harness','not in scope']),text[-4000:]
   if name=='png-bit-width-overflow':assert '50Mpx RGBA16' in text
   if name=='reset-total-pixels':assert 'sum of admitted images' in text
   if name=='only-found-fetches':assert 'all final resolver outcomes' in text
   if name=='unbounded-tree-grant':assert 'deep input never reaches the host stack' in text
   if name=='zero-host-clock':assert 'go says a different thing' in text
   if name=='woff-unbounded-inflate':assert 'inflater allocated' in text
   if name=='png-unbounded-inflate':assert 'IHDR output bound' in text and 'Adam7 overrun' in text
   record=dict(name=name,path=path,gate=gate,exit=r.returncode,assertion_red=True,log_sha256=hashlib.sha256(log.read_bytes()).hexdigest(),tail=text[-5000:])
   records=[x for x in records if x['name']!=name]+[record]
   (out/(name+'.txt.gz')).write_bytes(gzip.compress(log.read_bytes(),mtime=0))
   (out/'mutations.json').write_text(json.dumps(records,indent=2)+'\n')
   print('ASSERTION RED '+name,flush=True)
  finally:source.write_bytes(original)
finally:
 for source,original in backups.items():source.write_bytes(original);assert source.read_bytes()==original
 for backup in lock.iterdir():backup.unlink()
 lock.rmdir()
 subprocess.run(['kin/scripts/emit'],check=True,stdout=subprocess.DEVNULL)
assert all(any(x['name']==m[0] for x in records) for m in selected)
