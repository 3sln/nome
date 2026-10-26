#!/usr/bin/env python3
"""D1175: six independently compiling RED mutants with exclusive exact restore."""
from pathlib import Path
import subprocess,json,hashlib,os,shutil,gzip
repo=Path(__file__).resolve().parents[2];os.chdir(repo);lock=repo/'.mutation-lock';lock.mkdir();out=repo/'docs/research/data/d1175'
changes=[
 ('lose-glyph-x-offset','kin/dlbuild.kin','(lu-add (dl-glyph-x src at g) dx)','(lu-add (dl-glyph-x src at g) (* dx 0))'),
 ('erase-truetype-silhouette','kin/shadowraster.kin','(gy-truetype pts ends (* upem 64) upem 0 0 edges)','(gy-truetype pts ends (* upem 0) upem 0 0 edges)'),
 ('drop-native-blur-copies','kin/shadowraster.kin','(sr-native-text tape from end out)','(sr-copy tape from from out)'),
 ('wrap-source-clip-y','kin/shadowraster.kin','(sr-clip-point fy)','(i32 fy)'),
 ('drop-transparent-original','kin/dlbuild.kin','(db-transparent-foreground texts runs windows p box x y quad tape)','(db-glyphs texts runs windows p box x y quad tape)'),
 ('inherit-own-font-instead-of-writer','kin/shadowvalue.kin','(ul-font-size sizes writer root)','(ul-font-size sizes (+ el (* writer 0)) root)')]
original={name:Path(name).read_bytes() for _,name,*_ in changes};results=[]
try:
 for label,name,old,new in changes:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  source=original[name].decode();assert source.count(old)==1,(label,source.count(old));Path(name).write_text(source.replace(old,new,1));log=Path('/tmp')/('nome-g-d1175-mutant-'+label+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','engine','CSS text shadows','-v'],stdout=f,stderr=subprocess.STDOUT)
   output=log.read_text();red=r.returncode!=0 and 'want "' in output and 'got  "' in output
   assert not any(t in output for t in ['undefined:','error CS','could not compile','panic:','panicked at','----- Error','# nome/']),output[-3000:]
   results.append(dict(name=label,path=name,source_sha256=hashlib.sha256(original[name]).hexdigest(),exit=r.returncode,compiled_assertion_red=red,log='mutant-'+label+'.txt.gz'))
   with gzip.open(out/('mutant-'+label+'.txt.gz'),'wb') as f:f.write(log.read_bytes())
   print(label,'compiled assertion RED',red,flush=True);assert red,output[-3000:]
  finally:Path(name).write_bytes(original[name])
finally:
 for name,source in original.items():Path(name).write_bytes(source)
 lock.rmdir()
 with Path('/tmp/nome-g-d1175-mutation-restore.txt').open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','emit'],stdout=f,stderr=subprocess.STDOUT)
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n')
 assert r.returncode==0 and all(Path(n).read_bytes()==s for n,s in original.items())
