#!/usr/bin/env python3
"""D1184 compiling RED mutants held locked through byte-exact restoration."""
from pathlib import Path
import subprocess,os,hashlib,json,gzip,shutil
repo=Path(__file__).resolve().parents[2];os.chdir(repo);out=repo/'docs/research/data/d1184';lock=repo/'.mutation-lock';lock.mkdir();results=[]
mutants=[('nearest-becomes-smooth','kin/imagerender.kin','(if (or (== n 1) (or (== n 2) (== n 4))) (return 1))','(if (or (== n 1) (or (== n 2) (== n 4))) (return 2))','unit'),('discard-html-sampling','kin/emitloop.kin','(+ value (* sampling-mode 8192))','(+ value (* sampling-mode 0))','engine'),('deduplicate-different-sampling','kin/pdfdl.kin','(if (== (pd-image-cell images j 5) (pd-image-cell images id 5)) (return j))','(if (== (quot (pd-image-cell images j 5) 8) (quot (pd-image-cell images id 5) 8)) (return j))','engine')]
original={path:Path(path).read_bytes() for _,path,*_ in mutants}
def run(label,args):
 assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
 log=Path('/tmp/nome-g-d1184-mutant-'+label+'.txt')
 with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900',*args],stdout=f,stderr=subprocess.STDOUT,env=dict(os.environ,LC_ALL='en_US.UTF-8'))
 text=log.read_text();name='mutant-'+label+'.txt.gz'
 with gzip.open(out/name,'wb') as f:f.write(log.read_bytes())
 return r.returncode,text,name
try:
 for kind,args in [('unit',['bb','unit','go']),('engine',['bb','engine','image rendering:','-v'])]:
  code,text,log=run('positive-'+kind,args);assert code==0 and 'FAIL' not in text,text[-3000:]
 for label,path,before,after,kind in mutants:
  source=original[path].decode();assert source.count(before)==1,(label,source.count(before));Path(path).write_text(source.replace(before,after,1))
  try:
   args=['bb','unit','go'] if kind=='unit' else ['bb','engine','image rendering:','-v'];code,text,log=run(label,args)
   red=code!=0 and ('--- FAIL: TestImageRendering' in text if kind=='unit' else 'want "' in text and 'got  "' in text)
   assert not any(x in text for x in ['undefined:','error CS','could not compile','panic:','panicked at','----- Error','# nome/']),text[-3000:]
   results.append(dict(name=label,path=path,source_sha256=hashlib.sha256(original[path]).hexdigest(),compiled_assertion_red=red,exit=code,log=log));print(label,'compiling assertion RED',red,flush=True);assert red,text[-3000:]
  finally:Path(path).write_bytes(original[path])
finally:
 for path,data in original.items():Path(path).write_bytes(data)
 code,text,log=run('restore',['bb','emit']);assert code==0 and 'FAIL' not in text
 assert all(Path(path).read_bytes()==data for path,data in original.items())
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n');lock.rmdir()
