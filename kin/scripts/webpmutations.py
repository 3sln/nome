#!/usr/bin/env python3
"""D1162 compiling decoder/PDF mutations, one foreground gate at a time."""
from pathlib import Path
import json,os,shutil,subprocess
ROOT=Path(__file__).resolve().parents[2];os.chdir(ROOT)
lock=ROOT/'.mutation-lock';lock.mkdir()
mutants=[
 ('subtract-green','kin/webplossless.kin','(== kind 2)','(== kind -2)',['webp'],'FAIL pixel exact'),
 ('inverse-dct','kin/webpkernels.kin','v4-c1 85627','v4-c1 0',['webp'],'FAIL pixel exact'),
 ('alpha-gradient','kin/webp.kin','(wb-at (- i w 1) alpha)','(wb-at (- i w) alpha)',['webp'],'FAIL pixel exact'),
 ('background-page-offset','kin/pdfdl.kin','(cells-push patterns (+ ox left))','(cells-push patterns ox)',['engine','webp','-v'],'webp: background page offset'),
]
backups={p:Path(p).read_bytes() for _,p,*_ in mutants};results=[]
try:
 for name,path,before,after,gate,needle in mutants:
  if shutil.disk_usage(ROOT).free<10*1024**3:raise RuntimeError('disk below 10GiB')
  source=backups[path].decode();assert source.count(before)==1,(name,source.count(before))
  Path(path).write_text(source.replace(before,after))
  log=Path('/tmp/nome-g-webp-mutation-'+name+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb',*gate],stdout=f,stderr=subprocess.STDOUT)
   text=log.read_text()
   assert r.returncode!=0 and needle in text,(name,r.returncode,text[-4000:])
   assert not any(s in text for s in ['could not compile','undefined:','error CS','syntax error','----- Error','decoder panic']),name+' did not compile/assert cleanly'
   results.append({'name':name,'gate':gate,'exit':r.returncode,'assertion_red':True,'tail':text[-2200:]})
   print(name,'compiled assertion RED',flush=True)
  finally:Path(path).write_bytes(backups[path])
finally:
 for path,original in backups.items():Path(path).write_bytes(original)
 lock.rmdir()
 with Path('/tmp/nome-webp-restored-emit.txt').open('w') as f:subprocess.run(['kin/scripts/emit'],check=True,stdout=f,stderr=subprocess.STDOUT)
 Path('docs/research/data/d1162/mutations.json').write_text(json.dumps(results,indent=2)+'\n')
assert len(results)==len(mutants)
