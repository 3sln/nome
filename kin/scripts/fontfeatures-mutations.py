#!/usr/bin/env python3
"""D1171 compiled assertion-RED controls; restores every source in finally."""
from pathlib import Path
import subprocess,json,hashlib,os,shutil
repo=Path(__file__).resolve().parents[2];os.chdir(repo)
lock=repo/'.mutation-lock';lock.mkdir()
changes=[
 ('tabular-off','kin/fontfeatures.kin','(ff-set want 1886287213 0) (ff-set want 1953396077 1)','(ff-set want 1886287213 0) (ff-set want 1953396077 0)'),
 ('alternate-always-first','kin/shape.kin','(if (>= mask 512) (return (quot mask 512)))','(if (>= mask 512) (return 1))'),
 ('no-whole-run-position-fallback','kin/cssshape.kin','(if (== (cs-pos-covered font face feature-probe script rtl segment-want pos-tag pd) 0) (set pos-synth 1))','(if (== (cs-pos-covered font face feature-probe script rtl segment-want pos-tag pd) 0) (set pos-synth 0))'),
 ('split-expanded-cluster','kin/dlbuild.kin','(if (== (quot next-key 65536) packed-face) (set collecting 1))','(if (== (quot next-key 65536) packed-face) (set collecting 0))')]
original={name:Path(name).read_bytes() for _,name,_,_ in changes};rows=[]
try:
 for label,name,old,new in changes:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  src=original[name].decode();assert src.count(old)==1,(label,src.count(old))
  Path(name).write_text(src.replace(old,new,1))
  log=Path('/tmp')/('nome-g-d1171-mutant-'+label+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','engine','CSS font features','-v'],stdout=f,stderr=subprocess.STDOUT)
   text=log.read_text();red=r.returncode!=0 and 'want "' in text and 'got  "' in text and 'panic:' not in text and 'undefined:' not in text
   rows.append(dict(name=label,path=name,source_sha256=hashlib.sha256(original[name]).hexdigest(),exit=r.returncode,compiled_assertion_red=red,output=text))
   print(label,'compiled assertion RED',red,flush=True)
   assert red,(label,text[-3000:])
  finally:Path(name).write_bytes(original[name])
finally:
 for name,src in original.items():Path(name).write_bytes(src)
 lock.rmdir()
 with Path('/tmp/nome-g-d1171-mutation-restore.txt').open('w') as f:r=subprocess.run(['kin/scripts/cap','900','kin/scripts/emit'],stdout=f,stderr=subprocess.STDOUT)
 assert r.returncode==0,'restore emission failed'
 Path('docs/research/data/d1171/mutations.json').write_text(json.dumps(rows,indent=2)+'\n')
 assert all(Path(n).read_bytes()==s for n,s in original.items())
