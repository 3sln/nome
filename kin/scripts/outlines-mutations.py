#!/usr/bin/env python3
"""D1176: seven independently compiling RED mutants with exclusive exact restore."""
from pathlib import Path
import subprocess,json,hashlib,os,shutil,gzip
repo=Path(__file__).resolve().parents[2];os.chdir(repo);lock=repo/'.mutation-lock';lock.mkdir();out=repo/'docs/research/data/d1176'
changes=[('lose-outline-offset', 'kin/dlbuild.kin', '(db-outline-geometry x y w h width offset geo)', '(db-outline-geometry x y w h width (* offset 0) geo)'), ('lose-short-axis-clamp', 'kin/dlbuild.kin', '(if (< oy (- 0 (quot h 2))) (set oy (- 0 (quot h 2))))', '(if (and (< oy (- 0 (quot h 2))) (> oy 0)) (set oy (- 0 (quot h 2))))'), ('auto-loses-solid-ring', 'kin/shadowvalue.kin', '(if (== (ut-word t rows el (us-outline-style) (kwt-box-length)) 0) (return 4))', '(if (== (ut-word t rows el (us-outline-style) (kwt-box-length)) 0) (return 0))'), ('lose-original-corner-radius', 'kin/dlbuild.kin', '(set radius (lu-add (cells-at corners side) growth))', '(set radius (lu-add 0 growth))'), ('ambiguous-auto-not-expanded', 'kin/shorthand.kin', '(return (slot-of prop (prop-outline-style)))', '(return -1)'), ('separate-native-alpha-bands', 'kin/dlbuild.kin', '(return (db-outline-join parts color tape))', '(return (db-bands edge outer 0 (cells-at geo 0) (cells-at geo 1) (cells-at geo 2) (cells-at geo 3) path quad tape))'), ('drop-outline-phase-owner', 'kin/dlbuild.kin', '(db-css-outline radii box x y w h path quad tape)', '(db-css-outline radii -1 x y w h path quad tape)')]
original={name:Path(name).read_bytes() for _,name,*_ in changes};results=[]
try:
 for label,name,old,new in changes:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  source=original[name].decode();assert source.count(old)==1,(label,source.count(old));Path(name).write_text(source.replace(old,new,1));log=Path('/tmp')/('nome-g-d1176-mutant-'+label+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','engine','CSS outlines','-v'],stdout=f,stderr=subprocess.STDOUT)
   output=log.read_text();red=r.returncode!=0 and 'want "' in output and 'got  "' in output
   assert not any(t in output for t in ['undefined:','error CS','could not compile','panic:','panicked at','----- Error','# nome/']),output[-3000:]
   results.append(dict(name=label,path=name,source_sha256=hashlib.sha256(original[name]).hexdigest(),exit=r.returncode,compiled_assertion_red=red,log='mutant-'+label+'.txt.gz'))
   with gzip.open(out/('mutant-'+label+'.txt.gz'),'wb') as f:f.write(log.read_bytes())
   print(label,'compiled assertion RED',red,flush=True);assert red,output[-3000:]
  finally:Path(name).write_bytes(original[name])
finally:
 for name,source in original.items():Path(name).write_bytes(source)
 lock.rmdir()
 with Path('/tmp/nome-g-d1176-mutation-restore.txt').open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','emit'],stdout=f,stderr=subprocess.STDOUT)
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n')
 assert r.returncode==0 and all(Path(n).read_bytes()==s for n,s in original.items())
