#!/usr/bin/env python3
"""Targeted, compiling decoder/resolver mutations; restore in finally."""
from pathlib import Path
import json, os, shutil, subprocess
ROOT=Path(__file__).resolve().parents[2]
os.chdir(ROOT)
lock=ROOT/'.mutation-lock'
lock.mkdir()
mutants=[
 ('brotli-distance-history','kin/brotli.kin','(cells-push distances 4)','(cells-push distances 5)',['brotli'],'FAIL'),
 ('triplet-vertical-sign','kin/woff2.kin','(cells-push point (w2-sign f y))','(cells-push point (w2-sign (quot f 2) y))',['unit','go'],'TestWoff2Triplet'),
 ('hmtx-omitted-lsb','kin/woff2.kin','(set omitted (bit-and flags 1))','(set omitted 0)',['woff2'],'FAIL SubsetLatin-hmtx'),
 ('woff2-format-candidate','kin/resolvefont.kin','(== fmt (fmt-woff2))','(== fmt (fmt-none))',['engine','WOFF2','-v'],'WOFF2 format hint'),
]
backups={p:Path(p).read_bytes() for _,p,_,_,_,_ in mutants}
results=[]
try:
 for name,p,before,after,gate,needle in mutants:
  if shutil.disk_usage(ROOT).free<10*1024**3:raise RuntimeError('disk below 10 GiB')
  source=backups[p].decode();assert source.count(before)==1,(name,source.count(before))
  Path(p).write_text(source.replace(before,after))
  log=Path('/tmp/nome-g-mut-'+name+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb',*gate],stdout=f,stderr=subprocess.STDOUT)
   text=log.read_text();assert r.returncode!=0 and needle in text,(name,r.returncode,text[-4000:])
   assert not any(x in text for x in ['could not compile','undefined:','error CS','syntax error','----- Error']),name+' did not compile'
   row={'name':name,'gate':gate,'exit':r.returncode,'assertion_red':True,'tail':text[-2500:]};results.append(row);print(name,'assertion RED',flush=True)
  finally:Path(p).write_bytes(backups[p])
finally:
 for p,original in backups.items():Path(p).write_bytes(original)
 lock.rmdir()
 subprocess.run(['kin/scripts/emit'],check=True,stdout=subprocess.DEVNULL)
 Path('docs/research/data/d1161/mutations.json').write_text(json.dumps(results,indent=2)+'\n')
assert len(results)==len(mutants)
