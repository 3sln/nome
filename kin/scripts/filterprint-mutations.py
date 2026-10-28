#!/usr/bin/env python3
"""D1186 compiling RED mutants held locked through byte-exact restoration."""
from pathlib import Path
import subprocess,os,hashlib,json,gzip,shutil
repo=Path(__file__).resolve().parents[2];os.chdir(repo);out=repo/'docs/research/data/d1186';lock=repo/'.mutation-lock';lock.mkdir();results=[]
mutants=[('grayscale-disabled','kin/filtermath.kin','(fl-grayscale out amount)','(fl-grayscale out 0)','unit'),('descending-gradient-crossings-disabled','kin/filtergradient.kin','(set sign (i64 -1))','(set sign (i64 1))','unit'),('source-over-cleared','kin/filterraster.kin','a blend 3','a blend 0','unit'),('intermediate-channel-rounding','kin/filtermath.kin','(set b (cells-at answer 2))','(set b (fm-fraction (fm-byte (cells-at answer 2))))','unit'),('nested-blend-parent-lost','kin/filterraster.kin','(set blend (cells-at blend-stack blend-at))','(set blend 0)','unit'),('sampling-program-bits-leak','kin/pdfdl.kin','(return (rem (quot (pd-image-cell index id 5) 2) 4))','(return (quot (pd-image-cell index id 5) 2))','unit'),('inline-filter-placement-disabled','kin/inlinerect.kin','(if (and (== (fv-enabled rows) 1) (== (fv-active t rows el) 1)) (return 1))','(if (and (== (fv-enabled rows) 1) (== (fv-active t rows el) -99)) (return 1))','engine')]
original={path:Path(path).read_bytes() for _,path,*_ in mutants}
previous=json.loads((out/'mutations.json').read_text()) if (out/'mutations.json').exists() else []
def assertion_red(kind,text):
 if kind=='engine':return 'want \"' in text and 'got  \"' in text
 return '--- FAIL: TestFilters' in text or ('=== RUN   TestFiltersSamplingProjectionIgnoresProgramAndInversionBits' in text and 'assert.go:43: sampler independent of filter program and inversion' in text and 'want 0' in text and 'got  4' in text)
def run(label,args):
 assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
 log=Path('/tmp/nome-g-d1186-mutant-'+label+'.txt')
 with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900',*args],stdout=f,stderr=subprocess.STDOUT,env=dict(os.environ,LC_ALL='en_US.UTF-8'))
 text=log.read_text();name='mutant-'+label+'.txt.gz'
 with gzip.open(out/name,'wb') as f:f.write(log.read_bytes())
 return r.returncode,text,name
try:
 for kind,args in [('unit',['bb','unit','go']),('engine',['bb','engine','CSS filters:','-v'])]:
  code,text,log=run('positive-'+kind,args);assert code==0 and 'FAIL' not in text,text[-3000:]
 for label,path,before,after,kind in mutants:
  saved=next((r for r in previous if r['name']==label and r['source_sha256']==hashlib.sha256(original[path]).hexdigest()),None)
  if saved and saved['exit']!=0:
   old_text=gzip.open(out/saved['log'],'rt').read()
   if assertion_red(kind,old_text) and not any(x in old_text for x in ['build failed','declared and not used','undefined:','error CS','could not compile','panic:','panicked at','----- Error','# nome/']):
    results.append(dict(saved,compiled_assertion_red=True,resumed_evidence=True));print(label,'compiling assertion RED (retained evidence)',flush=True);continue
  source=original[path].decode();assert source.count(before)==1,(label,source.count(before));Path(path).write_text(source.replace(before,after,1))
  try:
   args=['bb','unit','go'] if kind=='unit' else ['bb','engine','CSS filters:','-v'];code,text,log=run(label,args)
   red=code!=0 and assertion_red(kind,text)
   assert not any(x in text for x in ['build failed','declared and not used','undefined:','error CS','could not compile','panic:','panicked at','----- Error','# nome/']),text[-3000:]
   results.append(dict(name=label,path=path,source_sha256=hashlib.sha256(original[path]).hexdigest(),compiled_assertion_red=red,exit=code,log=log));print(label,'compiling assertion RED',red,flush=True);assert red,text[-3000:]
  finally:Path(path).write_bytes(original[path])
finally:
 for path,data in original.items():Path(path).write_bytes(data)
 code,text,log=run('restore',['bb','emit']);assert code==0 and 'FAIL' not in text
 assert all(Path(path).read_bytes()==data for path,data in original.items())
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n');lock.rmdir()
