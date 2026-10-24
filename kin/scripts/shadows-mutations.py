#!/usr/bin/env python3
"""D1174: six compiling production mutants, exclusive lock, exact restore."""
from pathlib import Path
import subprocess,json,hashlib,os,shutil,gzip
repo=Path(__file__).resolve().parents[2];os.chdir(repo);lock=repo/'.mutation-lock';lock.mkdir();out=repo/'docs/research/data/d1174'
changes=[
 ('shadow-sparse-dispatch','kin/usedtext.kin','(if (== prop (prop-box-shadow)) (return 15))','(if (== prop (prop-box-shadow)) (return 14))'),
 ('lose-horizontal-offset','kin/dlbuild.kin','(sh-box-shape shape corners sx sy sw sh dx dy spread inset)','(sh-box-shape shape corners sx sy sw sh (* dx 0) dy spread inset)'),
 ('omit-spread','kin/shadow.kin','^:mut ^I32 delta spread','^:mut ^I32 delta 0'),
 ('omit-blur-lowering','kin/emitloop.kin','(sr-expand tape faces imgbytes imgrows)','(ep-copy (new-cells) (new-cells))'),
 ('slice-clips-perpendicular-ink','kin/dlbuild.kin','(db-rect path lo -134217728 (- hi lo) 268435455)','(db-rect path lo y (- hi lo) h)'),
 ('truncate-blur-support','kin/shadow.kin','^I32 pad (lu-add (lu-add radius radius) 64)','^I32 pad (lu-add radius 64)')]
original={name:Path(name).read_bytes() for _,name,*_ in changes};results=[]
try:
 for label,name,old,new in changes:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  source=original[name].decode();assert source.count(old)==1,(label,source.count(old));Path(name).write_text(source.replace(old,new,1));log=Path('/tmp')/('nome-g-d1174-mutant-'+label+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','engine','CSS box shadows','-v'],stdout=f,stderr=subprocess.STDOUT)
   output=log.read_text();red=r.returncode!=0 and 'want "' in output and 'got  "' in output
   assert not any(t in output for t in ['undefined:','error CS','could not compile','panic:','panicked at','----- Error','# nome/']),output[-3000:]
   results.append(dict(name=label,path=name,source_sha256=hashlib.sha256(original[name]).hexdigest(),exit=r.returncode,compiled_assertion_red=red,log='mutant-'+label+'.txt.gz'))
   with gzip.open(out/('mutant-'+label+'.txt.gz'),'wb') as f:f.write(log.read_bytes())
   log.unlink();print(label,'compiled assertion RED',red,flush=True);assert red,output[-3000:]
  finally:Path(name).write_bytes(original[name])
finally:
 for name,source in original.items():Path(name).write_bytes(source)
 lock.rmdir()
 with Path('/tmp/nome-g-d1174-mutation-restore.txt').open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','emit'],stdout=f,stderr=subprocess.STDOUT)
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n')
 assert r.returncode==0 and all(Path(n).read_bytes()==s for n,s in original.items())
