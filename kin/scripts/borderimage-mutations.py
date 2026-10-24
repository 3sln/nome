#!/usr/bin/env python3
"""D1163 assertion-RED mutations, exclusive lock and exact restoration."""
from pathlib import Path
import json,os,shutil,subprocess
ROOT=Path(__file__).resolve().parents[2];os.chdir(ROOT)
mutants=[
 ('missing-center','kin/borderimage.kin','(== (cells-at data (+ at 7)) 1)','(== (cells-at data (+ at 7)) -1)',['engine','borderimage','-v'],'borderimage: fill adds center'),
 ('repeat-phase','kin/borderimage.kin','(set offset (be-scale (- area tile) 1 2))','(set offset 0)',['unit','go'],'--- FAIL: TestBorderImageRepeatCentersOneTile'),
 ('overlap-factor','kin/borderimage.kin','(if (> vs (i64 h))','(if (< vs (i64 0))',['unit','go'],'--- FAIL: TestBorderImageWidthOverlapShrinksAllFourSidesTogether'),
 ('inline-placement','kin/projloop.kin','(ir-image-place tstat boxes t rows frags placed windows mode)','(comment "D1163MUTANT omitted inline image placements")',['engine','borderimage','-v'],'borderimage: wrapping inline has slice placements'),
]
lock=ROOT/'.mutation-lock';lock.mkdir();backups={path:Path(path).read_bytes() for _,path,*_ in mutants};results=[]
try:
 for name,path,before,after,gate,needle in mutants:
  if shutil.disk_usage(ROOT).free<10*1024**3:raise RuntimeError('STOP below10GiB')
  source=backups[path].decode();assert source.count(before)==1,(name,source.count(before));Path(path).write_text(source.replace(before,after))
  log=Path('/tmp/nome-d1163/mutation-'+name+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb',*gate],stdout=f,stderr=subprocess.STDOUT)
   text=log.read_text();assert r.returncode!=0 and needle in text,(name,r.returncode,text[-4000:])
   assert not any(x in text for x in ('could not compile','undefined:','error CS','syntax error','----- Error','panic:','panicked at')),name+' failed before assertions'
   results.append(dict(name=name,gate=gate,exit=r.returncode,compiled_assertion_red=True,tail=text[-3000:]));print(name,'compiled assertion RED',flush=True)
  finally:Path(path).write_bytes(backups[path])
finally:
 for path,original in backups.items():Path(path).write_bytes(original)
 lock.rmdir()
 with Path('/tmp/nome-d1163/mutation-restored-emit.txt').open('w') as f:subprocess.run(['kin/scripts/emit'],check=True,stdout=f,stderr=subprocess.STDOUT)
 Path('docs/research/data/d1163/mutations.json').write_text(json.dumps(results,indent=2)+'\n')
assert len(results)==len(mutants)
