#!/usr/bin/env python3
"""D1185 compiling RED mutants held locked through byte-exact restoration."""
from pathlib import Path
import subprocess,os,hashlib,json,gzip,shutil
repo=Path(__file__).resolve().parents[2];os.chdir(repo);out=repo/'docs/research/data/d1185';lock=repo/'.mutation-lock';lock.mkdir();results=[]
mutants=[('start-constraint-disabled','kin/stickyposition.kin','(set move (- (+ port0 start) pos))','(set move 0)','unit'),('containing-block-cap-disabled','kin/stickyposition.kin','(return (sp-max low (sp-min high move)))','(return (+ move (* 0 (+ low high))))','unit'),('scrollport-disabled','kin/stickyposition.kin','(if (>= scroll 0)\n       (let','(if (< scroll -1)\n       (let','engine'),('stacking-context-disabled','kin/paintfill.kin','(or (== (ut-word t rows el (us-position) (kwt-positioned)) 3)','(or (== (ut-word t rows el (us-position) (kwt-positioned)) -99)','engine')]
original={path:Path(path).read_bytes() for _,path,*_ in mutants}
def run(label,args):
 assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
 log=Path('/tmp/nome-g-d1185-mutant-'+label+'.txt')
 with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900',*args],stdout=f,stderr=subprocess.STDOUT,env=dict(os.environ,LC_ALL='en_US.UTF-8'))
 text=log.read_text();name='mutant-'+label+'.txt.gz'
 with gzip.open(out/name,'wb') as f:f.write(log.read_bytes())
 return r.returncode,text,name
try:
 for kind,args in [('unit',['bb','unit','go']),('engine',['bb','engine','sticky print:','-v'])]:
  code,text,log=run('positive-'+kind,args);assert code==0 and 'FAIL' not in text,text[-3000:]
 for label,path,before,after,kind in mutants:
  source=original[path].decode();assert source.count(before)==1,(label,source.count(before));Path(path).write_text(source.replace(before,after,1))
  try:
   args=['bb','unit','go'] if kind=='unit' else ['bb','engine','sticky print:','-v'];code,text,log=run(label,args)
   red=code!=0 and ('--- FAIL: TestSticky' in text if kind=='unit' else 'want "' in text and 'got  "' in text)
   assert not any(x in text for x in ['build failed','declared and not used','undefined:','error CS','could not compile','panic:','panicked at','----- Error','# nome/']),text[-3000:]
   results.append(dict(name=label,path=path,source_sha256=hashlib.sha256(original[path]).hexdigest(),compiled_assertion_red=red,exit=code,log=log));print(label,'compiling assertion RED',red,flush=True);assert red,text[-3000:]
  finally:Path(path).write_bytes(original[path])
finally:
 for path,data in original.items():Path(path).write_bytes(data)
 code,text,log=run('restore',['bb','emit']);assert code==0 and 'FAIL' not in text
 assert all(Path(path).read_bytes()==data for path,data in original.items())
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n');lock.rmdir()
