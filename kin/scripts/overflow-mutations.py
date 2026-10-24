#!/usr/bin/env python3
"""D1172 compiled assertion-RED mutants; exclusive lock and byte-exact restore."""
from pathlib import Path
import subprocess,json,hashlib,os,shutil
repo=Path(__file__).resolve().parents[2];os.chdir(repo);lock=repo/'.mutation-lock';lock.mkdir()
changes=[
 ('disable-descendant-clipping','kin/dlbuild.kin','(if (> flags 0)\n          (let [^I32 q (ov-pick','(if (> flags 3)\n          (let [^I32 q (ov-pick',['engine','HTML overflow','-v']),
 ('ignore-containing-block-bypass','kin/overflowpaint.kin','(if (== pos 1)\n            (while','(if (== pos -1172099)\n            (while',['engine','HTML overflow','-v']),
 ('do-not-reserve-ellipsis-width','kin/ellipsis.kin','(> pen (- right marker))','(> pen right)',['engine','HTML overflow','-v']),
 ('replay-keeps-stale-marker-pointer','kin/textpass.kin','(if (== c 9) (if (> v 0) (set v (+ v shift))))','(if (== c 9) (if (> v 0) (set v v)))',['unit','go']),
 ('rtl-marker-at-rightmost-group','kin/ellipsis.kin','(if (< (- lo marker) marker-x) (set marker-x (- lo marker)))','(set marker-x (- lo marker))',['unit','go'])]
original={name:Path(name).read_bytes() for _,name,*_ in changes};results=[]
try:
 for label,name,old,new,gate in changes:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  src=original[name].decode();assert src.count(old)==1,(label,src.count(old));Path(name).write_text(src.replace(old,new,1))
  log=Path('/tmp')/('nome-g-d1172-mutant-'+label+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb',*gate],stdout=f,stderr=subprocess.STDOUT)
   output=log.read_text();red=r.returncode!=0 and ('want "' in output or '--- FAIL: TestEllipsisRtl' in output or '--- FAIL: TestReplayRelocatesEllipsis' in output)
   assert not any(t in output for t in ['undefined:','error CS','could not compile','panic:','panicked at','----- Error']),output[-3000:]
   results.append(dict(name=label,path=name,source_sha256=hashlib.sha256(original[name]).hexdigest(),exit=r.returncode,compiled_assertion_red=red,output=output));print(label,'compiled assertion RED',red,flush=True);assert red,output[-3000:]
  finally:Path(name).write_bytes(original[name])
finally:
 for name,src in original.items():Path(name).write_bytes(src)
 lock.rmdir()
 with Path('/tmp/nome-g-d1172-mutation-restore.txt').open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','emit'],stdout=f,stderr=subprocess.STDOUT)
 Path('docs/research/data/d1172/mutations.json').write_text(json.dumps(results,indent=2)+'\n')
 assert r.returncode==0 and all(Path(n).read_bytes()==s for n,s in original.items())
